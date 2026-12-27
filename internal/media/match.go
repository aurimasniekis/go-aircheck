package media

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

var tag = regexp.MustCompile(`^[a-z]{2}(-[A-Z]{2})?$`)

func days(n int) time.Duration { return time.Duration(n) * 24 * time.Hour }

func sqlqPrefix(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s) + "%"
}

func ignoreMissing(err error) error {
	if errors.Is(err, provider.ErrNotFound) {
		return nil
	}
	return err
}

type listing struct {
	id                         int64
	providerID, title          string
	category, extKind, extID   string
	year                       int
	original                   string
	detailYear                 int
	detailed                   int64
	status                     string
	media                      sql.NullInt64
	countries, directors, cast []string
}

func (l listing) kind() string { return kindOf(l.category, l.extKind) }

func (l listing) subject() Subject {
	sub := Subject{Kind: l.kind(), Title: l.title, OriginalTitle: l.original, Year: l.year, Countries: l.countries, Directors: l.directors, Actors: l.cast}
	if sub.Year == 0 {
		sub.Year = l.detailYear
	}
	return sub
}

func readListing(ctx context.Context, q sqlq.Querier, id int64) (l listing, err error) {
	l.id = id
	err = q.QueryRowContext(ctx, `SELECT provider_id, title, category, external_kind, external_id, year, original_title, detail_year, detailed_at, match_status, media_id FROM listings WHERE id = ?`, id).
		Scan(&l.providerID, &l.title, &l.category, &l.extKind, &l.extID, &l.year, &l.original, &l.detailYear, &l.detailed, &l.status, &l.media)
	if err != nil {
		return l, err
	}
	// What the airings say about people and origin, together.
	rows, err := q.QueryContext(ctx, `SELECT DISTINCT countries, directors, actors FROM airings WHERE listing_id = ? LIMIT 20`, id)
	_, err = store.Collect(rows, err, func(r *sql.Rows) (x struct{}, err error) {
		var a, b, c string
		if err := r.Scan(&a, &b, &c); err != nil {
			return x, err
		}
		l.countries, l.directors, l.cast = union(l.countries, sqlq.List[string](a)), union(l.directors, sqlq.List[string](b)), union(l.cast, sqlq.List[string](c))
		return x, nil
	})
	return l, err
}

func union(a, b []string) []string {
	for _, x := range b {
		if !slices.Contains(a, x) {
			a = append(a, x)
		}
	}
	return a
}

// describe asks the broadcaster's own source about the entry once. Failing
// is fine: it only helps.
func (s *Service) describe(ctx context.Context, l *listing) error {
	if l.extID == "" || l.detailed > 0 {
		return nil
	}
	p, err := s.sources.Get(ctx, l.providerID)
	if err != nil || !p.Enabled || p.Health.RetryAt.After(s.now()) {
		return err
	}
	c, err := s.sources.Client(ctx, p)
	if err != nil {
		return nil //nolint:nilerr // reported by the collector
	}
	src, ok := c.(provider.DetailSource)
	if !ok {
		return nil
	}
	d, err := src.Details(ctx, l.extKind, l.extID)
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		return ctx.Err()
	}
	l.original, l.detailYear = d.Title, d.Year
	return s.st.Tx(ctx, "media.describe", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE listings SET original_title = ?, detail_year = ?, detail_genres = ?, detail_overview = ?, detailed_at = ? WHERE id = ?`, d.Title, d.Year, sqlq.JSON(d.Genres), d.Overview, s.now().UnixMilli(), l.id)
		return err
	})
}

// detailed is how many candidates are looked at closely.
const detailedCandidates = 3

// identify looks for the film or series of a listing.
func (s *Service) identify(ctx context.Context, cfg Values, id int64) error {
	l, err := readListing(ctx, s.st.Read(), id)
	if err != nil {
		return err
	}
	if slices.Contains([]string{"manual", "ignored", "rejected", "automatic"}, l.status) || l.kind() == "" {
		return nil
	}
	list, err := s.usable(ctx, cfg.typesFor(l.kind()))
	if err != nil {
		return err
	}
	if err := s.describe(ctx, &l); err != nil {
		return err
	}
	refused, err := s.refused(ctx, id)
	if err != nil {
		return err
	}
	var all []Scored
	var failed error
	result := decision{status: "unmatched"}
	var from source
	for _, p := range list {
		found, err := s.candidates(ctx, cfg, p, l.subject())
		if err != nil {
			failed = err
			continue
		}
		found = slices.DeleteFunc(found, func(c Scored) bool { return refused[c.Provider+"|"+c.Kind+"|"+c.ID] })
		d := decide(found, cfg.Accept, cfg.Separation)
		all = append(all, found...)
		if d.status == "automatic" || d.status == "ambiguous" && result.status == "unmatched" {
			result, from = d, p
		}
		if d.status == "automatic" {
			break
		}
	}
	if result.status == "unmatched" && failed != nil {
		return failed
	}
	var details metadata.Details
	var providerType string
	if result.status == "automatic" {
		if details, providerType, err = s.details(ctx, cfg, from, result.best.Kind, result.best.ID); err != nil {
			return err
		}
	}
	return s.st.Tx(ctx, "media.identify", func(tx *sqlitedb.Tx) error {
		// A person may have decided while the providers were asked.
		var status string
		if err := tx.QueryRowContext(ctx, `SELECT match_status FROM listings WHERE id = ?`, id).Scan(&status); err != nil {
			return err
		}
		if status == "manual" || status == "ignored" || status == "rejected" {
			return nil
		}
		if err := saveCandidates(ctx, tx, id, all); err != nil {
			return err
		}
		if result.status != "automatic" {
			confidence, evidence := 0.0, []Evidence{}
			if result.best != nil {
				confidence, evidence = result.best.Confidence, result.best.Evidence
			}
			_, err := tx.ExecContext(ctx, `UPDATE listings SET match_status = ?, confidence = ?, evidence = ?, match_provider = '', matched_at = ?, version = version + 1 WHERE id = ?`, result.status, confidence, sqlq.JSON(evidence), s.now().UnixMilli(), id)
			if err != nil {
				return err
			}
			return s.settled(ctx, tx, id)
		}
		media, created, err := s.save(ctx, tx, cfg, providerType, details)
		if err != nil {
			return err
		}
		if created {
			if err := s.st.Announce(ctx, tx, store.Change{Kind: "media", Action: "discovered", ID: strconv.FormatInt(media, 10), Name: details.Title, Event: mediaEvent(media, details)}); err != nil {
				return err
			}
		}
		if err := s.assign(ctx, tx, l, media, "automatic", from.Type, result.best.Confidence, result.best.Evidence); err != nil {
			return err
		}
		e := mediaEvent(media, details)
		e["listing_id"], e["listing_title"], e["confidence"] = id, l.title, result.best.Confidence
		return s.st.Announce(ctx, tx, store.Change{Kind: "metadata", Action: "matched", ID: strconv.FormatInt(id, 10), Name: details.Title, Event: e})
	})
}

func mediaEvent(id int64, d metadata.Details) map[string]any {
	return map[string]any{"media_id": id, "kind": d.Kind, "title": d.Title, "original_title": d.OriginalTitle, "year": d.Year}
}

func (s *Service) refused(ctx context.Context, listing int64) (map[string]bool, error) {
	out := map[string]bool{}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT provider || '|' || kind || '|' || external_id FROM match_candidates WHERE listing_id = ? AND rejected = 1`, listing)
	_, err = store.Collect(rows, err, func(r *sql.Rows) (x struct{}, err error) {
		var key string
		err = r.Scan(&key)
		out[key] = true
		return x, err
	})
	return out, err
}

// candidates searches a provider by every title, and looks closely at the
// best results.
func (s *Service) candidates(ctx context.Context, cfg Values, p source, sub Subject) ([]Scored, error) {
	src, ok := p.client.(metadata.VideoSource)
	if !ok {
		return nil, errNone
	}
	var found []metadata.Candidate
	titles := []string{sub.Title}
	if sub.OriginalTitle != "" && normalize.Search(sub.OriginalTitle) != normalize.Search(sub.Title) {
		titles = []string{sub.OriginalTitle, sub.Title}
	}
	for _, title := range titles {
		// A series' year is of the season, and a film's can be off by one. So
		// the year ranks results; it does not filter them.
		q := metadata.Query{Kind: sub.Kind, Title: title, Language: cfg.Languages[0]}
		list, err := ask(ctx, s, p, "search|"+sub.Kind+"|"+normalize.Key(title)+"|"+q.Language, days(cfg.RetryDays)-time.Hour, func() ([]metadata.Candidate, error) { return src.Search(ctx, q) })
		if err != nil {
			return nil, err
		}
		for _, c := range list {
			if !slices.ContainsFunc(found, func(x metadata.Candidate) bool { return x.ID == c.ID }) {
				found = append(found, c)
			}
		}
	}
	list := make([]Scored, 0, len(found))
	for _, c := range found {
		list = append(list, score(sub, c, p.Type, nil))
	}
	decide(list, cfg.Accept, cfg.Separation) // sorts
	for i := range min(len(list), detailedCandidates) {
		c := &list[i]
		// The broadcaster's translation is often only among the details.
		if c.Confidence == 0 && len(c.Conflicts) == 0 {
			continue
		}
		d, err := s.detailsOf(ctx, cfg, p, c.Kind, c.ID)
		if errors.Is(err, provider.ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		*c = score(sub, c.Candidate, p.Type, &d)
	}
	// Nothing alike is no candidate.
	return slices.DeleteFunc(list, func(c Scored) bool { return c.Confidence < 0.3 }), nil
}

const maxCandidates = 10

func saveCandidates(ctx context.Context, tx *sqlitedb.Tx, listing int64, list []Scored) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM match_candidates WHERE listing_id = ? AND rejected = 0`, listing); err != nil {
		return err
	}
	for i, c := range list {
		if i == maxCandidates {
			break
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO match_candidates (listing_id, provider, kind, external_id, title, original_title, year, overview, poster_url, confidence, evidence, conflicts) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			listing, c.Provider, c.Kind, c.ID, c.Title, c.OriginalTitle, c.Year, c.Overview, c.PosterURL, c.Confidence, sqlq.JSON(c.Evidence), sqlq.JSON(c.Conflicts)); err != nil {
			return err
		}
	}
	return nil
}

// assign gives a listing its film or series, and with it every airing that
// has none of its own. media 0 takes it away.
func (s *Service) assign(ctx context.Context, tx *sqlitedb.Tx, l listing, media int64, status, providerType string, confidence float64, evidence []Evidence) error {
	if evidence == nil {
		evidence = []Evidence{}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE listings SET media_id = ?, match_status = ?, match_provider = ?, confidence = ?, evidence = ?, matched_at = ?, version = version + 1 WHERE id = ?`,
		sqlq.Null(media), status, providerType, confidence, sqlq.JSON(evidence), s.now().UnixMilli(), l.id); err != nil {
		return err
	}
	if media != 0 {
		if err := addTitle(ctx, tx, media, metadata.Title{Text: l.title, Kind: "broadcast"}); err != nil {
			return err
		}
	}
	return s.point(ctx, tx, `listing_id = ?2 AND media_pinned = 0`, media, 0, l.id)
}

// settled tells those who waited for the metadata of a listing that there is
// none to wait for.
func (s *Service) settled(ctx context.Context, tx *sqlitedb.Tx, listing int64) error {
	if s.OnMedia == nil {
		return nil
	}
	rows, err := tx.QueryContext(ctx, `SELECT id FROM airings WHERE listing_id = ? AND end_at > ?`, listing, s.now().UnixMilli())
	ids, err := store.Collect(rows, err, func(r *sql.Rows) (id int64, err error) { return id, r.Scan(&id) })
	if err != nil || len(ids) == 0 {
		return err
	}
	return s.OnMedia(ctx, tx, ids)
}

// point sets the film or series of the airings where, which has ?2 and on
// for args.
func (s *Service) point(ctx context.Context, tx *sqlitedb.Tx, where string, media int64, pinned int, args ...any) error {
	rows, err := tx.QueryContext(ctx, `UPDATE airings SET media_id = ?1, media_pinned = `+strconv.Itoa(pinned)+`, episode_id = NULL WHERE `+where+` RETURNING id`, append([]any{sqlq.Null(media)}, args...)...)
	ids, err := store.Collect(rows, err, func(r *sql.Rows) (id int64, err error) { return id, r.Scan(&id) })
	if err != nil {
		return err
	}
	for _, id := range ids {
		if err := s.Airing(ctx, tx, id); err != nil {
			return err
		}
	}
	if err := s.st.Notify(ctx, tx, store.Change{Kind: "schedule", Action: "update", ID: "media"}); err != nil {
		return err
	}
	if s.OnMedia != nil && len(ids) > 0 {
		return s.OnMedia(ctx, tx, ids)
	}
	return nil
}

// Decision is what a person says about a match.
type Decision struct {
	Action     string `json:"action" enum:"set,reject,ignore,reset" doc:"set: it is this one. reject: it is not the one that was found; look no further. ignore: it needs none. reset: forget all that and look again"`
	Scope      string `json:"scope,omitempty" enum:"airing,channel,listing,equivalent" doc:"What it is for: airing, one broadcast (needs airing_id); channel, this programme on one channel (needs airing_id); listing, the programme everywhere at this provider; equivalent, also programmes of the same title and category at other providers. Default: listing"`
	AiringID   int64  `json:"airing_id,omitempty"`
	Provider   string `json:"provider,omitempty" enum:"tmdb,tvdb" doc:"For set: whose number external_id is"`
	Kind       string `json:"kind,omitempty" enum:"movie,series"`
	ExternalID string `json:"external_id,omitempty" maxLength:"30" pattern:"^[0-9]*$"`
	MediaID    int64  `json:"media_id,omitempty" doc:"For set: an entry of the catalogue instead"`
}

// Decide applies a person's decision about a listing.
func (s *Service) Decide(ctx context.Context, id int64, in Decision) (Listing, error) {
	l, err := readListing(ctx, s.st.Read(), id)
	if errors.Is(err, sql.ErrNoRows) {
		return Listing{}, apperr.New(apperr.CodeNotFound, "no such programme")
	}
	if err != nil {
		return Listing{}, err
	}
	if in.Scope == "" {
		in.Scope = "listing"
	}
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return Listing{}, err
	}
	narrow := in.Scope == "airing" || in.Scope == "channel"
	var channel string
	if narrow {
		err := s.st.Read().QueryRowContext(ctx, `SELECT channel_id FROM airings WHERE id = ? AND listing_id = ?`, in.AiringID, id).Scan(&channel)
		if errors.Is(err, sql.ErrNoRows) {
			return Listing{}, apperr.New(apperr.CodeInvalid, "airing_id must be an airing of this programme")
		}
		if err != nil {
			return Listing{}, err
		}
	}
	// The network comes before the transaction.
	var details metadata.Details
	providerType := in.Provider
	if in.Action == "set" && in.MediaID == 0 {
		if in.Provider == "" || in.Kind == "" || in.ExternalID == "" {
			return Listing{}, apperr.New(apperr.CodeInvalid, "set needs media_id, or provider, kind and external_id")
		}
		list, err := s.usable(ctx, []string{in.Provider})
		if err != nil {
			return Listing{}, apperr.New(apperr.CodeConflict, "%s cannot be asked now: %s. Check it in the settings.", in.Provider, err)
		}
		if details, providerType, err = s.details(ctx, cfg, list[0], in.Kind, in.ExternalID); err != nil {
			if errors.Is(err, provider.ErrNotFound) {
				return Listing{}, apperr.New(apperr.CodeInvalid, "%s has no %s with the number %s", in.Provider, in.Kind, in.ExternalID)
			}
			return Listing{}, apperr.New(apperr.CodeConflict, "%s could not be asked: %s", in.Provider, err)
		}
	}
	action := map[string]string{"set": "corrected", "reject": "unmatched", "ignore": "unmatched", "reset": "reset"}[in.Action]
	err = s.st.Tx(ctx, "metadata."+action, func(tx *sqlitedb.Tx) error {
		media := in.MediaID
		switch {
		case in.Action == "set" && media == 0:
			var err error
			if media, _, err = s.save(ctx, tx, cfg, providerType, details); err != nil {
				return err
			}
		case in.Action == "set":
			var known bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM media WHERE id = ?)`, media).Scan(&known); err != nil {
				return err
			}
			if !known {
				return apperr.New(apperr.CodeInvalid, "the catalogue has no entry %d", media)
			}
		default:
			media = 0
		}
		if err := s.apply(ctx, tx, l, in, media, channel); err != nil {
			return err
		}
		return s.st.Record(ctx, tx, store.Change{Kind: "metadata", Action: action, ID: strconv.FormatInt(id, 10), Name: l.title, Details: map[string]any{"action": in.Action, "scope": in.Scope, "media_id": media, "airing_id": in.AiringID},
			Event: map[string]any{"listing_id": id, "listing_title": l.title, "media_id": sqlq.Null(media), "scope": in.Scope}})
	})
	if err != nil {
		return Listing{}, err
	}
	return s.listing(ctx, s.st.Read(), id)
}

func (s *Service) apply(ctx context.Context, tx *sqlitedb.Tx, l listing, in Decision, media int64, channel string) error {
	if in.Scope == "airing" || in.Scope == "channel" {
		where, pinned, args := `id = ?2`, 1, []any{in.AiringID}
		if in.Scope == "channel" {
			where, pinned, args = `listing_id = ?2 AND channel_id = ?3 AND media_pinned <> 1`, 2, []any{l.id, channel}
		}
		if in.Action == "reset" {
			// Back to what the listing says.
			pinned, media = 0, l.media.Int64
		}
		return s.point(ctx, tx, where, media, pinned, args...)
	}
	list := []listing{l}
	if in.Scope == "equivalent" {
		rows, err := tx.QueryContext(ctx, `SELECT id FROM listings WHERE search_key = ? AND category = ? AND (year = 0 OR ?3 = 0 OR year = ?3) AND id <> ?`, normalize.Search(l.title), l.category, l.year, l.id)
		ids, err := store.Collect(rows, err, func(r *sql.Rows) (id int64, err error) { return id, r.Scan(&id) })
		if err != nil {
			return err
		}
		for _, id := range ids {
			o, err := readListing(ctx, tx, id)
			if err != nil {
				return err
			}
			list = append(list, o)
		}
	}
	for _, x := range list {
		status := map[string]string{"set": "manual", "reject": "rejected", "ignore": "ignored", "reset": "pending"}[in.Action]
		switch in.Action {
		case "reject":
			// The next search leaves out what was rejected.
			if _, err := tx.ExecContext(ctx, `UPDATE match_candidates SET rejected = 1 WHERE listing_id = ?1 AND (provider, kind, external_id) IN (SELECT namespace, entity, external_id FROM external_ids WHERE owner_kind = 'media' AND owner_id = ?2)`, x.id, x.media.Int64); err != nil {
				return err
			}
		case "reset":
			if _, err := tx.ExecContext(ctx, `DELETE FROM match_candidates WHERE listing_id = ? AND rejected = 0`, x.id); err != nil {
				return err
			}
			if x.kind() == "" {
				status = "unmatched"
			} else if err := s.enqueue(ctx, tx, jobListing, strconv.FormatInt(x.id, 10), PriorityNow); err != nil {
				return err
			}
		}
		var evidence []Evidence
		confidence := 0.0
		if in.Action == "set" {
			evidence, confidence = []Evidence{{Signal: "person", Detail: "Someone chose it", Weight: 1}}, 1
		}
		if err := s.assign(ctx, tx, x, media, status, in.Provider, confidence, evidence); err != nil {
			return err
		}
	}
	return nil
}
