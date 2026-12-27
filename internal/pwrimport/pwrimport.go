// Package pwrimport brings the history of the Power Hit Radio tracker
// (go-pwr-tracker) into AirCheck. The source is only read. Running it again
// adds what is new; nothing is published and no watchlist hears of it.
package pwrimport

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider/pwr"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Source names the tracker in legacy_mappings.
const Source = "pwr-tracker"

// schemaVersion is the version of the tracker's schema this reads.
const schemaVersion = 1

const batch = 5000

// Options of an import.
type Options struct {
	Path string
	// Provider and Channel are slugs or IDs. The provider is added when there
	// is none.
	Provider, Channel string
	DryRun            bool
	// Gap is the pause between observations that counts as one.
	Gap time.Duration
}

// Count compares one kind of row.
type Count struct {
	Source  int `json:"source"`
	Added   int `json:"added"`
	Merged  int `json:"merged"` // AirCheck had it already, from its own collection
	Known   int `json:"known"`  // imported before
	Updated int `json:"updated"`
}

// Report says what an import did, or would do.
type Report struct {
	File             string    `json:"file"`
	SHA256           string    `json:"sha256"`
	DryRun           bool      `json:"dry_run"`
	Provider         string    `json:"provider"`
	Channel          string    `json:"channel"`
	StartedAt        time.Time `json:"started_at"`
	Duration         string    `json:"duration"`
	Artists          Count     `json:"artists"`
	Tracks           Count     `json:"tracks"`
	Playbacks        Count     `json:"playbacks"`
	Observations     Count     `json:"observations"`
	Programs         int       `json:"programs"`
	Gaps             int       `json:"gaps"`
	FirstPlayback    time.Time `json:"first_playback"`
	LastPlayback     time.Time `json:"last_playback"`
	RawPayloads      int       `json:"raw_payloads_left_out"`
	ChangedKeys      int       `json:"changed_keys"` // names whose key AirCheck computes differently
	Checked          int       `json:"checked"`      // playbacks compared field by field after the import
	Mismatches       int       `json:"mismatches"`
	MismatchExamples []string  `json:"mismatch_examples"`
}

// OK reports whether everything of the source is in AirCheck as it was.
func (r Report) OK() bool {
	return r.Mismatches == 0 && r.Checked == r.Playbacks.Source && r.Observations.Source == r.Observations.Added+r.Observations.Known
}

type importer struct {
	st      *store.Store
	src     *sql.DB
	log     *slog.Logger
	opt     Options
	channel channels.Channel
	rep     *Report
	// tx is the one transaction of a dry run; nil: each step has its own.
	tx *sqlitedb.Tx
}

var errDryRun = errors.New("dry run")

// Run imports a database of the tracker.
func Run(ctx context.Context, st *store.Store, src *sources.Service, ch *channels.Service, log *slog.Logger, opt Options) (rep Report, err error) {
	started := time.Now()
	ctx = store.Quiet(ctx) // also the provider and channel it may add
	if opt.Gap <= 0 {
		opt.Gap = 5 * time.Minute
	}
	rep = Report{File: filepath.Base(opt.Path), DryRun: opt.DryRun, StartedAt: started.UTC(), MismatchExamples: []string{}}
	if rep.SHA256, err = hash(opt.Path); err != nil {
		return rep, err
	}
	db, err := openSource(ctx, opt.Path)
	if err != nil {
		return rep, err
	}
	defer func() { _ = db.Close() }()

	im := &importer{st: st, src: db, log: log, opt: opt, rep: &rep}
	find := func(tx *sqlitedb.Tx) error {
		if im.channel, err = target(ctx, src, ch, tx, opt); err != nil {
			return err
		}
		rep.Provider, rep.Channel = im.channel.ProviderSlug, im.channel.Slug
		return nil
	}

	steps := []struct {
		name string
		run  func(context.Context) error
	}{{"tracks", im.tracks}, {"playbacks", im.playbacks}, {"observations", im.observations}, {"state", im.state}, {"check", im.check}}
	all := func() error {
		for _, s := range steps {
			if err := s.run(ctx); err != nil {
				return fmt.Errorf("import %s: %w", s.name, err)
			}
			log.InfoContext(ctx, "import", "step", s.name, "elapsed", time.Since(started).Round(time.Millisecond).String())
		}
		return nil
	}
	if opt.DryRun {
		err = st.Tx(ctx, "import.dry_run", func(tx *sqlitedb.Tx) error {
			im.tx = tx
			if err := find(tx); err != nil {
				return err
			}
			if err := all(); err != nil {
				return err
			}
			return errDryRun // roll back
		})
		if errors.Is(err, errDryRun) {
			err = nil
		}
		rep.Duration = time.Since(started).Round(time.Millisecond).String()
		return rep, err
	}
	if err := find(nil); err != nil {
		return rep, err
	}
	if err := all(); err != nil {
		return rep, err
	}
	rep.Duration = time.Since(started).Round(time.Millisecond).String()
	return rep, im.finish(ctx, started)
}

func hash(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the operator names it
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// tables is what is read, and so what must exist.
var tables = map[string][]string{
	"artists":         {"id", "name_key", "name", "created_at"},
	"tracks":          {"id", "identity_key", "artist_id", "title", "title_key", "kind", "first_observed_at", "last_observed_at"},
	"plays":           {"id", "track_id", "upstream_uid", "upstream_start_at", "start_at", "start_authoritative", "first_observed_at", "last_observed_at", "observation_count", "reason", "uncertain"},
	"observations":    {"id", "observed_at", "track_id", "play_id", "upstream_uid", "upstream_date", "program", "fetch_mode", "raw_payload"},
	"collector_state": {"current_play_id", "first_success_at", "last_success_at"},
}

func openSource(ctx context.Context, path string) (*sql.DB, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	u := url.URL{Scheme: "file", Path: abs, RawQuery: "mode=ro&_pragma=query_only(1)&_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	bad := func(format string, args ...any) (*sql.DB, error) {
		_ = db.Close()
		return nil, fmt.Errorf("%s is not a database of the tracker this can read: %s", filepath.Base(path), fmt.Sprintf(format, args...))
	}
	var version int
	if err := db.QueryRowContext(ctx, `SELECT max(version) FROM schema_migrations`).Scan(&version); err != nil {
		return bad("%v", err)
	}
	if version != schemaVersion {
		return bad("its schema version is %d, not %d", version, schemaVersion)
	}
	for table, want := range tables {
		rows, err := db.QueryContext(ctx, `SELECT name FROM pragma_table_info(?)`, table)
		have, err := store.Collect(rows, err, func(r *sql.Rows) (s string, err error) { return s, r.Scan(&s) })
		if err != nil {
			return bad("%v", err)
		}
		for _, c := range want {
			if !slices.Contains(have, c) {
				return bad("%s.%s is missing", table, c)
			}
		}
	}
	var ok string
	if err := db.QueryRowContext(ctx, `PRAGMA quick_check(1)`).Scan(&ok); err != nil || ok != "ok" {
		return bad("it is damaged (%s)", ok)
	}
	return db, nil
}

// target finds the channel that gets the history, and adds it and its provider
// when there is none: in tx, the dry run's, or for good when tx is nil.
func target(ctx context.Context, src *sources.Service, ch *channels.Service, tx *sqlitedb.Tx, opt Options) (channels.Channel, error) {
	want := opt.Channel
	if want == "" {
		want = pwr.ChannelID
	}
	if c, err := ch.Get(ctx, want); err == nil {
		if c.Type != channels.Radio {
			return c, fmt.Errorf("%s is not a radio station", c.Name)
		}
		return c, nil
	}
	if opt.Channel != "" {
		return channels.Channel{}, fmt.Errorf("there is no channel %q", opt.Channel)
	}
	name := opt.Provider
	if name == "" {
		name = "power_hit_radio"
	}
	p, err := src.Get(ctx, name)
	if err != nil {
		if opt.Provider != "" {
			return channels.Channel{}, fmt.Errorf("there is no provider %q", opt.Provider)
		}
		in := sources.Input{Type: "power_hit_radio", Enabled: true}
		if tx == nil {
			p, err = src.Create(ctx, in)
		} else {
			p, err = src.CreateTx(ctx, tx, in)
		}
		if err != nil {
			return channels.Channel{}, err
		}
	}
	if tx == nil {
		if _, err := ch.Discover(ctx, p.ID); err != nil {
			return channels.Channel{}, err
		}
		return ch.Get(ctx, want)
	}
	if _, err := ch.DiscoverTx(ctx, tx, p); err != nil {
		return channels.Channel{}, err
	}
	return ch.GetTx(ctx, tx, want)
}

func (im *importer) in(ctx context.Context, f func(*sqlitedb.Tx) error) error {
	if im.tx != nil {
		return f(im.tx)
	}
	return im.st.Tx(ctx, "import", f)
}

func millis(s string) (int64, error) {
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return 0, fmt.Errorf("time %q: %w", s, err)
	}
	return t.UnixMilli(), nil
}

// times parses several times at once.
func times(to map[*int64]string) error {
	for dst, text := range to {
		ms, err := millis(text)
		if err != nil {
			return err
		}
		*dst = ms
	}
	return nil
}

func mapped(ctx context.Context, tx *sqlitedb.Tx, entity string, legacy int64) (id int64, err error) {
	err = tx.QueryRowContext(ctx, `SELECT id FROM legacy_mappings WHERE source = ? AND entity = ? AND legacy_id = ?`, Source, entity, legacy).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

func remember(ctx context.Context, tx *sqlitedb.Tx, entity string, legacy, id int64) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO legacy_mappings (source, entity, legacy_id, id, imported_at) VALUES (?, ?, ?, ?, ?)`, Source, entity, legacy, id, tx.NowMillis())
	return err
}

func (im *importer) tracks(ctx context.Context) error {
	type artist struct {
		id                 int64
		key, name, created string
	}
	rows, err := im.src.QueryContext(ctx, `SELECT id, name_key, name, created_at FROM artists ORDER BY id`)
	artists, err := store.Collect(rows, err, func(r *sql.Rows) (a artist, err error) { return a, r.Scan(&a.id, &a.key, &a.name, &a.created) })
	if err != nil {
		return err
	}
	type track struct {
		id                            int64
		artist                        sql.NullInt64
		key, title, kind, first, last string
		artistName                    sql.NullString
	}
	rows, err = im.src.QueryContext(ctx, `SELECT t.id, t.artist_id, t.identity_key, t.title, t.kind, t.first_observed_at, t.last_observed_at, a.name FROM tracks t LEFT JOIN artists a ON a.id = t.artist_id ORDER BY t.id`)
	tracks, err := store.Collect(rows, err, func(r *sql.Rows) (t track, err error) {
		return t, r.Scan(&t.id, &t.artist, &t.key, &t.title, &t.kind, &t.first, &t.last, &t.artistName)
	})
	if err != nil {
		return err
	}
	im.rep.Artists.Source, im.rep.Tracks.Source = len(artists), len(tracks)
	return im.in(ctx, func(tx *sqlitedb.Tx) error {
		for _, a := range artists {
			if id, err := mapped(ctx, tx, "artist", a.id); err != nil {
				return err
			} else if id != 0 {
				im.rep.Artists.Known++
				continue
			}
			created, err := millis(a.created)
			if err != nil {
				return err
			}
			key := normalize.Key(a.name)
			if key != a.key {
				im.rep.ChangedKeys++
			}
			id, added, err := upsert(ctx, tx, `SELECT id FROM artists WHERE name_key = ?`, []any{key},
				`INSERT INTO artists (name_key, search_key, name, created_at) VALUES (?, ?, ?, ?)`, key, normalize.Search(a.name), a.name, created)
			if err != nil {
				return err
			}
			count(&im.rep.Artists, added)
			if err := remember(ctx, tx, "artist", a.id, id); err != nil {
				return err
			}
		}
		for _, t := range tracks {
			var first, last, artistID int64
			if err := times(map[*int64]string{&first: t.first, &last: t.last}); err != nil {
				return err
			}
			id, err := mapped(ctx, tx, "track", t.id)
			if err != nil {
				return err
			}
			if id == 0 {
				if t.artist.Valid {
					if artistID, err = mapped(ctx, tx, "artist", t.artist.Int64); err != nil {
						return err
					}
				}
				key := normalize.TrackKey(t.artistName.String, t.title)
				if key != t.key {
					im.rep.ChangedKeys++
				}
				var added bool
				if id, added, err = upsert(ctx, tx, `SELECT id FROM tracks WHERE identity_key = ?`, []any{key},
					`INSERT INTO tracks (identity_key, artist_id, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
					key, sqlq.Null(artistID), t.title, normalize.Key(t.title), normalize.Search(t.artistName.String+" "+t.title), t.kind, first, last); err != nil {
					return err
				}
				count(&im.rep.Tracks, added)
				if err := remember(ctx, tx, "track", t.id, id); err != nil {
					return err
				}
			} else {
				im.rep.Tracks.Known++
			}
			if _, err := tx.ExecContext(ctx, `UPDATE tracks SET first_observed_at = min(first_observed_at, ?), last_observed_at = max(last_observed_at, ?) WHERE id = ?`, first, last, id); err != nil {
				return err
			}
		}
		return nil
	})
}

func count(c *Count, added bool) {
	if added {
		c.Added++
	} else {
		c.Merged++
	}
}

func upsert(ctx context.Context, tx *sqlitedb.Tx, find string, by []any, insert string, args ...any) (id int64, added bool, err error) {
	err = tx.QueryRowContext(ctx, find, by...).Scan(&id)
	if !errors.Is(err, sql.ErrNoRows) {
		return id, false, err
	}
	res, err := tx.ExecContext(ctx, insert, args...)
	if err != nil {
		return 0, false, err
	}
	id, err = res.LastInsertId()
	return id, true, err
}

type play struct {
	id, track                          int64
	uid, upstreamStart                 sql.NullString
	start, firstSeen, lastSeen, reason string
	reported, uncertain                bool
	count                              int
	program                            sql.NullString
	artist                             sql.NullString
	title                              string
}

func (im *importer) readPlays(ctx context.Context, after int64) ([]play, error) {
	rows, err := im.src.QueryContext(ctx, `SELECT p.id, p.track_id, p.upstream_uid, p.upstream_start_at, p.start_at, p.start_authoritative, p.first_observed_at, p.last_observed_at, p.observation_count, p.reason, p.uncertain,
		(SELECT o.program FROM observations o WHERE o.play_id = p.id AND o.program IS NOT NULL ORDER BY o.id LIMIT 1), a.name, t.title
		FROM plays p JOIN tracks t ON t.id = p.track_id LEFT JOIN artists a ON a.id = t.artist_id WHERE p.id > ? ORDER BY p.id LIMIT ?`, after, batch)
	return store.Collect(rows, err, func(r *sql.Rows) (p play, err error) {
		return p, r.Scan(&p.id, &p.track, &p.uid, &p.upstreamStart, &p.start, &p.reported, &p.firstSeen, &p.lastSeen, &p.count, &p.reason, &p.uncertain, &p.program, &p.artist, &p.title)
	})
}

func (im *importer) playbacks(ctx context.Context) error {
	if err := im.programs(ctx); err != nil {
		return err
	}
	for after := int64(0); ; {
		plays, err := im.readPlays(ctx, after)
		if err != nil || len(plays) == 0 {
			return err
		}
		after = plays[len(plays)-1].id
		if err := im.in(ctx, func(tx *sqlitedb.Tx) error {
			for _, p := range plays {
				if err := im.playback(ctx, tx, p); err != nil {
					return fmt.Errorf("play %d: %w", p.id, err)
				}
			}
			return nil
		}); err != nil {
			return err
		}
	}
}

func (im *importer) programs(ctx context.Context) error {
	type program struct{ name, first, last string }
	rows, err := im.src.QueryContext(ctx, `SELECT program, min(observed_at), max(observed_at) FROM observations WHERE program IS NOT NULL AND program <> '' GROUP BY program`)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (p program, err error) { return p, r.Scan(&p.name, &p.first, &p.last) })
	if err != nil {
		return err
	}
	return im.in(ctx, func(tx *sqlitedb.Tx) error {
		for _, p := range list {
			var first, last int64
			if err := times(map[*int64]string{&first: p.first, &last: p.last}); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO radio_programs (channel_id, name_key, name, first_at, last_at) VALUES (?, ?, ?, ?, ?)
				ON CONFLICT (channel_id, name_key) DO UPDATE SET first_at = min(first_at, excluded.first_at), last_at = max(last_at, excluded.last_at)`,
				im.channel.ID, normalize.Key(p.name), p.name, first, last); err != nil {
				return err
			}
			im.rep.Programs++
		}
		return nil
	})
}

func (im *importer) playback(ctx context.Context, tx *sqlitedb.Tx, p play) error {
	im.rep.Playbacks.Source++
	var start, first, last int64
	if err := times(map[*int64]string{&start: p.start, &first: p.firstSeen, &last: p.lastSeen}); err != nil {
		return err
	}
	if at := sqlitedb.FromMillis(start); true {
		if im.rep.FirstPlayback.IsZero() || at.Before(im.rep.FirstPlayback) {
			im.rep.FirstPlayback = at
		}
		if at.After(im.rep.LastPlayback) {
			im.rep.LastPlayback = at
		}
	}
	id, err := mapped(ctx, tx, "playback", p.id)
	if err != nil {
		return err
	}
	if id != 0 {
		// It can have been on air when it was imported.
		res, err := tx.ExecContext(ctx, `UPDATE playbacks SET last_observed_at = ?1, observation_count = max(observation_count, ?2) WHERE id = ?3 AND last_observed_at < ?1`, last, p.count, id)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n > 0 {
			im.rep.Playbacks.Updated++
		}
		im.rep.Playbacks.Known++
		return nil
	}
	if p.uid.Valid {
		// AirCheck ran beside the tracker and saw the same playing.
		err := tx.QueryRowContext(ctx, `UPDATE playbacks SET first_observed_at = min(first_observed_at, ?), last_observed_at = max(last_observed_at, ?),
			observation_count = observation_count + ? WHERE channel_id = ? AND upstream_uid = ? RETURNING id`, first, last, p.count, im.channel.ID, p.uid.String).Scan(&id)
		if err == nil {
			im.rep.Playbacks.Merged++
			return remember(ctx, tx, "playback", p.id, id)
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return err
		}
	}
	track, err := mapped(ctx, tx, "track", p.track)
	if err != nil {
		return err
	}
	var upstream any
	if p.upstreamStart.Valid {
		if upstream, err = millis(p.upstreamStart.String); err != nil {
			return err
		}
	}
	res, err := tx.ExecContext(ctx, `INSERT INTO playbacks (channel_id, track_id, program_id, upstream_uid, provider_start_at, start_at, start_authoritative, first_observed_at, last_observed_at, observation_count, reason, uncertain)
		VALUES (?1, ?, (SELECT id FROM radio_programs WHERE channel_id = ?1 AND name_key = ?), ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		im.channel.ID, track, normalize.Key(p.program.String), p.uid, upstream, start, p.reported, first, last, p.count, p.reason, p.uncertain)
	if err != nil {
		return err
	}
	if id, err = res.LastInsertId(); err != nil {
		return err
	}
	im.rep.Playbacks.Added++
	return remember(ctx, tx, "playback", p.id, id)
}

func (im *importer) observations(ctx context.Context) error {
	c := &im.rep.Observations
	if err := im.src.QueryRowContext(ctx, `SELECT count(*), count(raw_payload) FROM observations`).Scan(&c.Source, &im.rep.RawPayloads); err != nil {
		return err
	}
	// Observations are only ever added, so the latest one imported says where
	// to go on. One mapping is enough.
	var after int64
	if err := im.in(ctx, func(tx *sqlitedb.Tx) error {
		return tx.QueryRowContext(ctx, `SELECT coalesce(max(id), 0) FROM legacy_mappings WHERE source = ? AND entity = 'observations' AND legacy_id = 0`, Source).Scan(&after)
	}); err != nil {
		return err
	}
	if err := im.src.QueryRowContext(ctx, `SELECT count(*) FROM observations WHERE id <= ?`, after).Scan(&c.Known); err != nil {
		return err
	}
	type observation struct {
		id, track          int64
		play               sql.NullInt64
		at, mode           string
		uid, date, program sql.NullString
	}
	for {
		rows, err := im.src.QueryContext(ctx, `SELECT id, observed_at, track_id, play_id, upstream_uid, upstream_date, program, fetch_mode FROM observations WHERE id > ? ORDER BY id LIMIT ?`, after, batch)
		list, err := store.Collect(rows, err, func(r *sql.Rows) (o observation, err error) {
			return o, r.Scan(&o.id, &o.at, &o.track, &o.play, &o.uid, &o.date, &o.program, &o.mode)
		})
		if err != nil || len(list) == 0 {
			return err
		}
		after = list[len(list)-1].id
		if err := im.in(ctx, func(tx *sqlitedb.Tx) error {
			for _, o := range list {
				at, err := millis(o.at)
				if err != nil {
					return err
				}
				if _, err := tx.ExecContext(ctx, `INSERT INTO observations (channel_id, observed_at, track_id, playback_id, upstream_uid, upstream_date, program, fetch_mode)
					SELECT ?, ?, t.id, (SELECT id FROM legacy_mappings WHERE source = ?3 AND entity = 'playback' AND legacy_id = ?), ?, ?, ?, ? FROM legacy_mappings t WHERE t.source = ?3 AND t.entity = 'track' AND t.legacy_id = ?`,
					im.channel.ID, at, Source, o.play, o.uid, o.date, o.program, o.mode, o.track); err != nil {
					return fmt.Errorf("observation %d: %w", o.id, err)
				}
				c.Added++
			}
			_, err := tx.ExecContext(ctx, `INSERT INTO legacy_mappings (source, entity, legacy_id, id, imported_at) VALUES (?, 'observations', 0, ?, ?)
				ON CONFLICT (source, entity, legacy_id) DO UPDATE SET id = excluded.id, imported_at = excluded.imported_at`, Source, after, tx.NowMillis())
			return err
		}); err != nil {
			return err
		}
	}
}

// state moves the start of the coverage back, goes on from the tracker's
// current playback, and finds the pauses.
func (im *importer) state(ctx context.Context) error {
	var firstText, lastText sql.NullString
	var playing sql.NullInt64
	if err := im.src.QueryRowContext(ctx, `SELECT first_success_at, last_success_at, current_play_id FROM collector_state`).Scan(&firstText, &lastText, &playing); err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if !firstText.Valid || !lastText.Valid {
		return nil
	}
	var first, last int64
	if err := times(map[*int64]string{&first: firstText.String, &last: lastText.String}); err != nil {
		return err
	}
	id := im.channel.ID
	return im.in(ctx, func(tx *sqlitedb.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel_state (channel_id) VALUES (?) ON CONFLICT DO NOTHING`, id); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel_state SET first_success_at = CASE first_success_at WHEN 0 THEN ?1 ELSE min(first_success_at, ?1) END,
			current_playback_id = CASE WHEN last_success_at < ?2 THEN (SELECT id FROM legacy_mappings WHERE source = ?3 AND entity = 'playback' AND legacy_id = ?4) ELSE current_playback_id END,
			last_success_at = max(last_success_at, ?2) WHERE channel_id = ?5`, first, last, Source, playing, id); err != nil {
			return err
		}
		// Pauses either of the two recorders covered are none.
		if _, err := tx.ExecContext(ctx, `DELETE FROM collection_gaps WHERE channel_id = ?1 AND (reason = 'imported' OR EXISTS
			(SELECT 1 FROM observations o WHERE o.channel_id = ?1 AND o.observed_at > from_at AND o.observed_at < to_at))`, id); err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO collection_gaps (channel_id, from_at, to_at, reason)
			SELECT ?1, before, observed_at, 'imported' FROM (SELECT observed_at, lag(observed_at) OVER (ORDER BY observed_at) before FROM observations WHERE channel_id = ?1)
			WHERE observed_at - before > ?2 AND before <= ?3 ON CONFLICT DO NOTHING`, id, im.opt.Gap.Milliseconds(), last)
		if err != nil {
			return err
		}
		n, err := res.RowsAffected()
		im.rep.Gaps = int(n)
		return err
	})
}

// check compares every playback of the source with the one it became.
func (im *importer) check(ctx context.Context) error {
	for after := int64(0); ; {
		plays, err := im.readPlays(ctx, after)
		if err != nil || len(plays) == 0 {
			return err
		}
		after = plays[len(plays)-1].id
		if err := im.in(ctx, func(tx *sqlitedb.Tx) error {
			for _, p := range plays {
				var channel, title, reason string
				var uid, artist sql.NullString
				var start, first, last int64
				var reported, uncertain bool
				err := tx.QueryRowContext(ctx, `SELECT b.channel_id, b.upstream_uid, b.start_at, b.start_authoritative, b.first_observed_at, b.last_observed_at, b.reason, b.uncertain, t.title, a.name
					FROM legacy_mappings m JOIN playbacks b ON b.id = m.id JOIN tracks t ON t.id = b.track_id LEFT JOIN artists a ON a.id = t.artist_id
					WHERE m.source = ? AND m.entity = 'playback' AND m.legacy_id = ?`, Source, p.id).Scan(&channel, &uid, &start, &reported, &first, &last, &reason, &uncertain, &title, &artist)
				var wantStart, wantFirst, wantLast int64
				if terr := times(map[*int64]string{&wantStart: p.start, &wantFirst: p.firstSeen, &wantLast: p.lastSeen}); terr != nil {
					return terr
				}
				switch {
				case errors.Is(err, sql.ErrNoRows):
					im.mismatch(p, "it is missing")
				case err != nil:
					return err
				case channel != im.channel.ID || uid != p.uid || start != wantStart || reported != p.reported || reason != p.reason || uncertain != p.uncertain ||
					first > wantFirst || last < wantLast || normalize.TrackKey(artist.String, title) != normalize.TrackKey(p.artist.String, p.title):
					im.mismatch(p, "it differs")
				}
				im.rep.Checked++
			}
			return nil
		}); err != nil {
			return err
		}
	}
}

func (im *importer) mismatch(p play, what string) {
	if im.rep.Mismatches++; len(im.rep.MismatchExamples) < 10 {
		im.rep.MismatchExamples = append(im.rep.MismatchExamples, fmt.Sprintf("play %d at %s: %s", p.id, p.start, what))
	}
}

func (im *importer) finish(ctx context.Context, started time.Time) error {
	report, err := json.Marshal(im.rep)
	if err != nil {
		return err
	}
	return im.st.Tx(ctx, "import.finish", func(tx *sqlitedb.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO imports (source, file, sha256, started_at, finished_at, report) VALUES (?, ?, ?, ?, ?, ?)`,
			Source, im.rep.File, im.rep.SHA256, started.UnixMilli(), tx.NowMillis(), string(report)); err != nil {
			return err
		}
		return im.st.Record(ctx, tx, store.Change{Kind: "import", Action: "finished", ID: im.channel.ID, Name: im.channel.Name,
			Details: map[string]any{"source": Source, "sha256": im.rep.SHA256, "playbacks_added": im.rep.Playbacks.Added, "mismatches": im.rep.Mismatches}})
	})
}

// Print writes the report for people.
func (r Report) Print(w io.Writer) {
	line := func(format string, args ...any) { _, _ = fmt.Fprintf(w, format+"\n", args...) }
	if r.DryRun {
		line("Dry run: nothing was saved.")
	}
	line("Source     %s (SHA-256 %s)", r.File, r.SHA256)
	line("Channel    %s, provider %s", r.Channel, r.Provider)
	line("History    %s to %s", r.FirstPlayback.Format(time.RFC3339), r.LastPlayback.Format(time.RFC3339))
	line("%-13s %9s %9s %9s %9s", "", "source", "added", "merged", "known")
	for _, c := range []struct {
		name string
		Count
	}{{"Artists", r.Artists}, {"Tracks", r.Tracks}, {"Playbacks", r.Playbacks}, {"Observations", r.Observations}} {
		line("%-13s %9d %9d %9d %9d", c.name, c.Source, c.Added, c.Merged, c.Known)
	}
	line("Shows %d, pauses in collection %d, names with another key %d", r.Programs, r.Gaps, r.ChangedKeys)
	if r.RawPayloads > 0 {
		line("Left out: %d raw answers. AirCheck does not keep them.", r.RawPayloads)
	}
	line("Checked    %d of %d playbacks, %d differ", r.Checked, r.Playbacks.Source, r.Mismatches)
	if len(r.MismatchExamples) > 0 {
		line("  %s", strings.Join(r.MismatchExamples, "\n  "))
	}
	if r.OK() {
		line("Everything in the source is in AirCheck. (%s)", r.Duration)
	} else {
		line("NOT COMPLETE: look at the lines above. (%s)", r.Duration)
	}
}
