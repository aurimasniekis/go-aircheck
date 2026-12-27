// Package media identifies the films, series and recordings behind what
// channels broadcast, and keeps the catalogue of them. It works on its own
// queue: schedules and playbacks are collected whether or not a metadata
// provider answers.
package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/settings"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Values choose which provider answers for what.
type Values struct {
	Movies     []string `json:"movies" maxItems:"5" doc:"Provider types to ask about films, the first one first; empty: none"`
	Series     []string `json:"series" maxItems:"5" doc:"Provider types to ask about series"`
	Anime      []string `json:"anime" maxItems:"5" doc:"Provider types for the details of anime, once a series is known to be one"`
	People     []string `json:"people" maxItems:"5" doc:"Provider types whose credits are kept"`
	Artists    []string `json:"artists" maxItems:"5" doc:"Provider types to ask about artists"`
	Recordings []string `json:"recordings" maxItems:"5" doc:"Provider types to ask about tracks"`
	Artwork    []string `json:"artwork" maxItems:"5" doc:"Provider types whose pictures are used"`
	Languages  []string `json:"languages" minItems:"1" maxItems:"5" doc:"Languages of titles and texts such as lt-LT, the first one first"`

	Accept      float64 `json:"accept" minimum:"0.5" maximum:"1" doc:"The least confidence to accept a match without asking"`
	Separation  float64 `json:"separation" minimum:"0" maximum:"0.5" doc:"How far the best match must be ahead of the next"`
	RefreshDays int     `json:"refresh_days" minimum:"1" maximum:"365" doc:"How long details of what is still scheduled are good for"`
	RetryDays   int     `json:"retry_days" minimum:"1" maximum:"365" doc:"When to ask again about what was not found"`
}

// Settings is the section of Values.
//
//nolint:gochecknoglobals // read-only definition
var Settings = settings.Define("metadata", "Metadata",
	func() Values {
		return Values{Movies: []string{"tmdb", "tvdb"}, Series: []string{"tmdb", "tvdb"}, Anime: []string{"tvdb", "tmdb"}, People: []string{"tmdb", "tvdb"}, Artists: []string{"musicbrainz"}, Recordings: []string{"musicbrainz"},
			Artwork: []string{"tmdb", "tvdb", "cover_art_archive"}, Languages: []string{"en-US"}, Accept: 0.85, Separation: 0.1, RefreshDays: 30, RetryDays: 14}
	},
	func(v *Values, check *apperr.Validation) {
		known := func(field string, list *[]string, types ...string) {
			if *list == nil {
				*list = []string{}
			}
			for _, t := range *list {
				check.Check(slices.Contains(types, t), field, "can have %s", strings.Join(types, " and "))
			}
		}
		known("movies", &v.Movies, "tmdb", "tvdb")
		known("series", &v.Series, "tmdb", "tvdb")
		known("anime", &v.Anime, "tmdb", "tvdb")
		known("people", &v.People, "tmdb", "tvdb")
		known("artists", &v.Artists, "musicbrainz")
		known("recordings", &v.Recordings, "musicbrainz")
		known("artwork", &v.Artwork, "tmdb", "tvdb", "cover_art_archive")
		check.Check(len(v.Languages) > 0, "languages", "needs at least one")
		for _, l := range v.Languages {
			check.Check(tag.MatchString(l), "languages", "must be like lt-LT")
		}
		check.Check(v.Accept >= 0.5 && v.Accept <= 1, "accept", "must be 0.5 to 1")
		check.Check(v.Separation >= 0 && v.Separation <= 0.5, "separation", "must be 0 to 0.5")
		check.Check(v.RefreshDays >= 1, "refresh_days", "must be at least 1")
		check.Check(v.RetryDays >= 1, "retry_days", "must be at least 1")
	}, nil)

// Service identifies media and keeps the catalogue.
type Service struct {
	st       *store.Store
	sources  *sources.Service
	channels *channels.Service
	log      *slog.Logger
	now      func() time.Time
	// Each worker has its own: with one for both, one takes the other's.
	wakeVideo, wakeMusic chan struct{}
	art                  *artwork

	// OnMedia, when set, runs in the transaction that gives airings their
	// film or series, or takes it away. OnMusic is the same for a track.
	OnMedia func(ctx context.Context, tx *sqlitedb.Tx, airingIDs []int64) error
	OnMusic func(ctx context.Context, tx *sqlitedb.Tx, trackID int64) error
}

// New returns the service. Pictures are kept below dir.
func New(st *store.Store, src *sources.Service, ch *channels.Service, dir string, log *slog.Logger) *Service {
	return &Service{st: st, sources: src, channels: ch, log: log, now: time.Now, wakeVideo: make(chan struct{}, 1), wakeMusic: make(chan struct{}, 1), art: newArtwork(dir)}
}

// SetClock replaces the clock, for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Wake makes the workers look for work now.
func (s *Service) Wake() {
	for _, c := range []chan struct{}{s.wakeVideo, s.wakeMusic} {
		select {
		case c <- struct{}{}:
		default:
		}
	}
}

// source is a provider ready to be asked.
type source struct {
	sources.Provider
	client provider.Provider
}

// errWait says that no provider can be asked before a time.
type errWait struct{ until time.Time }

func (errWait) Error() string { return "every provider for this is waiting or failing" }

// errNone says that nothing is configured for a kind of content.
var errNone = errors.New("no provider is set up for this")

// askAgain is when a provider that failed may be asked again: when it said, but
// later each time. So an outage costs a few requests, and not a try of every
// job that waits.
func askAgain(h sources.Health) time.Time {
	if h.Failures == 0 {
		return h.RetryAt
	}
	at := h.LastErrorAt.Add(min(2*time.Second<<min(h.Failures-1, 10), 5*time.Minute))
	if h.RetryAt.After(at) {
		return h.RetryAt
	}
	return at
}

// usable opens the enabled providers of the chosen types, in that order.
func (s *Service) usable(ctx context.Context, types []string) ([]source, error) {
	list, err := s.sources.List(ctx, sources.Metadata)
	if err != nil {
		return nil, err
	}
	var out []source
	var until time.Time
	for _, t := range types {
		for _, p := range list {
			if p.Type != t || !p.Enabled {
				continue
			}
			if at := askAgain(p.Health); at.After(s.now()) {
				if until.IsZero() || at.Before(until) {
					until = at
				}
				continue
			}
			c, err := s.sources.Client(ctx, p)
			if err != nil {
				if err := s.sources.Report(ctx, p, s.now(), err); err != nil {
					return nil, err
				}
				continue
			}
			out = append(out, source{p, c})
		}
	}
	if len(out) == 0 {
		if !until.IsZero() {
			return nil, errWait{until}
		}
		return nil, errNone
	}
	return out, nil
}

// ask calls a provider through the cache and reports how it went. An answer
// that there is nothing is an answer too.
func ask[T any](ctx context.Context, s *Service, p source, key string, keep time.Duration, call func() (T, error)) (v T, err error) {
	key = p.ID + "|" + key
	var body []byte
	err = s.st.Read().QueryRowContext(ctx, `SELECT body FROM metadata_cache WHERE key = ? AND expires_at > ?`, key, s.now().UnixMilli()).Scan(&body)
	if err == nil && json.Unmarshal(body, &v) == nil {
		return v, nil
	}
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return v, err
	}
	started := s.now()
	v, err = call()
	if errors.Is(err, context.Canceled) {
		return v, err
	}
	reported := err
	if errors.Is(err, provider.ErrNotFound) {
		reported = nil
	}
	if e := s.sources.Report(ctx, p.Provider, started, reported); e != nil {
		return v, e
	}
	if err != nil {
		return v, err
	}
	if body, err = json.Marshal(v); err != nil {
		return v, err
	}
	ctx = store.Unconfirmed(ctx) // the answer is here, whoever asked
	return v, s.st.Tx(ctx, "media.cache", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO metadata_cache (key, provider, body, fetched_at, expires_at) VALUES (?1, ?2, ?3, ?4, ?5) ON CONFLICT (key) DO UPDATE SET body = ?3, fetched_at = ?4, expires_at = ?5`,
			key, p.ID, body, s.now().UnixMilli(), s.now().Add(keep).UnixMilli())
		return err
	})
}

// forget removes cached answers, so that a refresh asks again.
func (s *Service) forget(ctx context.Context, like string) error {
	return s.st.Tx(ctx, "media.forget", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM metadata_cache WHERE key LIKE ? ESCAPE '\'`, like)
		return err
	})
}

// clean removes what the cache no longer needs.
func (s *Service) clean(ctx context.Context) error {
	return s.st.Tx(ctx, "media.clean", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `DELETE FROM metadata_cache WHERE expires_at < ?`, s.now().UnixMilli())
		return err
	})
}

func (v Values) typesFor(kind string) []string {
	if kind == metadata.Show {
		return v.Series
	}
	return v.Movies
}
