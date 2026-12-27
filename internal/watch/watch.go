package watch

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"log/slog"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"
	"github.com/aurimasniekis/go-x/ulid"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/radio"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

const kind = "watchlist"

// Watchlist is a rule with a name.
type Watchlist struct {
	ID        string    `json:"id"`
	Slug      string    `json:"slug"`
	Name      string    `json:"name"`
	Enabled   bool      `json:"enabled"`
	Rule      Rule      `json:"rule"`
	Upcoming  int       `json:"upcoming" doc:"Matched airings that are still to come"`
	Pending   int       `json:"pending" doc:"Airings that may match once their metadata is known"`
	LastAt    time.Time `json:"last_match_at,omitzero"`
	CreatedAt time.Time `json:"created_at"`
	UpdatedAt time.Time `json:"updated_at"`
	Version   int64     `json:"version"`
	humakit.ETagField
}

// VersionOf is the source of the entity tag.
func (w Watchlist) VersionOf() any { return w.Version }

// Input creates or changes a watchlist.
type Input struct {
	Slug    string `json:"slug,omitempty" maxLength:"64" pattern:"^[a-z0-9-]*$" doc:"Unique; default: from the name"`
	Name    string `json:"name" minLength:"1" maxLength:"100"`
	Enabled bool   `json:"enabled"`
	Rule    Rule   `json:"rule"`
}

// Service keeps watchlists and what they matched.
type Service struct {
	st       *store.Store
	channels *channels.Service
	guide    *guide.Service
	radio    *radio.Service
	log      *slog.Logger
	now      func() time.Time
}

// New returns the service.
func New(st *store.Store, ch *channels.Service, g *guide.Service, r *radio.Service, log *slog.Logger) *Service {
	return &Service{st: st, channels: ch, guide: g, radio: r, log: log, now: time.Now}
}

// SetClock replaces the clock, for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

const columns = `w.id, w.slug, w.name, w.enabled, w.rule, w.created_at, w.updated_at, w.version,
	(SELECT count(*) FROM watch_matches m JOIN airings a ON a.id = m.airing_id WHERE m.watchlist_id = w.id AND m.state = 'matched' AND a.start_at > ?1),
	(SELECT count(*) FROM watch_matches m JOIN airings a ON a.id = m.airing_id WHERE m.watchlist_id = w.id AND m.state = 'pending_metadata' AND a.start_at > ?1),
	coalesce((SELECT max(m.matched_at) FROM watch_matches m WHERE m.watchlist_id = w.id AND m.state = 'matched'), 0)`

func scan(row func(...any) error) (w Watchlist, err error) {
	var rule string
	var created, updated, last int64
	if err := row(&w.ID, &w.Slug, &w.Name, &w.Enabled, &rule, &created, &updated, &w.Version, &w.Upcoming, &w.Pending, &last); err != nil {
		return w, err
	}
	w.CreatedAt, w.UpdatedAt = sqlitedb.FromMillis(created), sqlitedb.FromMillis(updated)
	if last > 0 {
		w.LastAt = sqlitedb.FromMillis(last)
	}
	return w, json.Unmarshal([]byte(rule), &w.Rule)
}

func (s *Service) list(ctx context.Context, q sqlq.Querier, tail string) ([]Watchlist, error) {
	rows, err := q.QueryContext(ctx, `SELECT `+columns+` FROM watchlists w`+tail, s.now().UnixMilli())
	return store.Collect(rows, err, func(r *sql.Rows) (Watchlist, error) { return scan(r.Scan) })
}

// List returns every watchlist by name.
func (s *Service) List(ctx context.Context) ([]Watchlist, error) {
	return s.list(ctx, s.st.Read(), ` ORDER BY w.name COLLATE NOCASE, w.id`)
}

// Get returns one by ID or slug.
func (s *Service) Get(ctx context.Context, ref string) (Watchlist, error) {
	return s.get(ctx, s.st.Read(), ref)
}

func (s *Service) get(ctx context.Context, q sqlq.Querier, ref string) (Watchlist, error) {
	w, err := scan(q.QueryRowContext(ctx, `SELECT `+columns+` FROM watchlists w WHERE w.id = ?2 OR w.slug = ?2`, s.now().UnixMilli(), ref).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return w, apperr.New(apperr.CodeNotFound, "no such watchlist")
	}
	return w, err
}

func (s *Service) prepare(ctx context.Context, in *Input) error {
	if in.Slug == "" {
		in.Slug = normalize.Slug(in.Name)
	}
	if in.Slug == "" {
		return apperr.New(apperr.CodeInvalid, "the name needs a letter or digit")
	}
	if err := in.Rule.Validate(); err != nil {
		return err
	}
	_, err := s.resolve(ctx, in.Rule)
	return err
}

// resolve turns the channels of a rule into IDs.
func (s *Service) resolve(ctx context.Context, r Rule) ([]string, error) {
	if len(r.Channels) == 0 {
		return nil, nil
	}
	sc, err := s.channels.Scope(ctx, r.Channels, r.Target)
	return sc.IDs, err
}

func taken(err error, slug string) error {
	if sqlitedb.IsConstraint(err) {
		return apperr.New(apperr.CodeAlreadyExists, "another watchlist has the slug %q", slug)
	}
	return err
}

// Create adds a watchlist and matches what is scheduled already, quietly.
func (s *Service) Create(ctx context.Context, in Input) (Watchlist, error) {
	if err := s.prepare(ctx, &in); err != nil {
		return Watchlist{}, err
	}
	id, err := ulid.NewPrefixed("wat")
	if err != nil {
		return Watchlist{}, err
	}
	now := s.now().UnixMilli()
	err = s.st.Tx(ctx, "watchlist.create", func(tx *sqlitedb.Tx) error {
		if _, err := tx.ExecContext(ctx, `INSERT INTO watchlists (id, slug, name, enabled, rule, created_at, updated_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?6)`, id, in.Slug, in.Name, in.Enabled, encode(in.Rule), now); err != nil {
			return taken(err, in.Slug)
		}
		return s.saved(ctx, tx, "create", id)
	})
	if err != nil {
		return Watchlist{}, err
	}
	return s.Get(ctx, id)
}

func encode(r Rule) string {
	b, err := json.Marshal(r)
	if err != nil {
		panic(err) // plain fields
	}
	return string(b)
}

// Update replaces a watchlist.
func (s *Service) Update(ctx context.Context, ref string, in Input, check func(Watchlist) error) (Watchlist, error) {
	if err := s.prepare(ctx, &in); err != nil {
		return Watchlist{}, err
	}
	var id string
	err := s.st.Tx(ctx, "watchlist.update", func(tx *sqlitedb.Tx) error {
		cur, err := s.get(ctx, tx, ref)
		if err == nil && check != nil {
			err = check(cur)
		}
		if err != nil {
			return err
		}
		id = cur.ID
		if _, err := tx.ExecContext(ctx, `UPDATE watchlists SET slug = ?, name = ?, enabled = ?, rule = ?, updated_at = ?, version = version + 1 WHERE id = ?`, in.Slug, in.Name, in.Enabled, encode(in.Rule), s.now().UnixMilli(), id); err != nil {
			return taken(err, in.Slug)
		}
		return s.saved(ctx, tx, "update", id)
	})
	if err != nil {
		return Watchlist{}, err
	}
	return s.Get(ctx, id)
}

func (s *Service) saved(ctx context.Context, tx *sqlitedb.Tx, action, id string) error {
	w, err := s.get(ctx, tx, id)
	if err != nil {
		return err
	}
	if err := s.st.Record(ctx, tx, store.Change{Kind: kind, Action: action, ID: w.ID, Name: w.Name, Version: w.Version, Details: map[string]any{"rule": w.Rule, "enabled": w.Enabled}}); err != nil {
		return err
	}
	return s.rematch(ctx, tx, w)
}

// Delete removes a watchlist with its matches.
func (s *Service) Delete(ctx context.Context, ref string) error {
	return s.st.Tx(ctx, "watchlist.delete", func(tx *sqlitedb.Tx) error {
		w, err := s.get(ctx, tx, ref)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM watchlists WHERE id = ?`, w.ID); err != nil {
			return err
		}
		return s.st.Record(ctx, tx, store.Change{Kind: kind, Action: "delete", ID: w.ID, Name: w.Name})
	})
}

const factColumns = `a.channel_id, c.tags, c.timezone, a.start_at, a.title, l.title, l.original_title, a.category, a.genre, l.detail_genres, a.directors, a.actors, a.year, a.live, a.premiere, a.status,
	a.media_pinned = 0 AND l.match_status = 'pending', a.listing_id, m.id, m.title, m.original_title, m.genres, m.year, (SELECT r.value * 10 / r.scale FROM media_ratings r WHERE r.media_id = m.id ORDER BY coalesce(r.votes, 0) DESC, r.source LIMIT 1)`

const factFrom = ` FROM airings a JOIN channels c ON c.id = a.channel_id JOIN listings l ON l.id = a.listing_id LEFT JOIN media m ON m.id = a.media_id`

type airingFacts struct {
	Facts
	listing   int64
	scheduled bool
}

func scanFacts(row func(...any) error) (f airingFacts, err error) {
	var tags, zone, title, name, original, genre, detail, directors, actors, status string
	var start int64
	var media, year sql.NullInt64
	var mTitle, mOriginal, mGenres sql.NullString
	if err := row(&f.ChannelID, &tags, &zone, &start, &title, &name, &original, &f.Category, &genre, &detail, &directors, &actors, &f.Year, &f.Live, &f.Premiere, &status,
		&f.Waiting, &f.listing, &media, &mTitle, &mOriginal, &mGenres, &year, &f.Rating); err != nil {
		return f, err
	}
	f.Tags, f.scheduled = sqlq.List[string](tags), status == "scheduled"
	loc, err := time.LoadLocation(zone)
	if err != nil {
		loc = time.UTC
	}
	f.StartAt = time.UnixMilli(start).In(loc)
	f.Titles = []string{title, name, original}
	f.Genres = append([]string{genre}, sqlq.List[string](detail)...)
	f.People = append(sqlq.List[string](directors), sqlq.List[string](actors)...)
	if media.Valid {
		f.MediaID, f.HasDetails = media.Int64, true
		f.Titles = append(f.Titles, mTitle.String, mOriginal.String)
		f.Genres = append(f.Genres, sqlq.List[string](mGenres.String)...)
		if year.Int64 > 0 {
			f.Year = int(year.Int64)
		}
	}
	return f, nil
}

// complete adds what is in other tables, only when a rule asks for it.
func (f *airingFacts) complete(ctx context.Context, q sqlq.Querier, r Rule) error {
	if f.MediaID == 0 {
		return nil
	}
	names := func(query string) ([]string, error) {
		rows, err := q.QueryContext(ctx, query, f.MediaID)
		return store.Collect(rows, err, func(r *sql.Rows) (s string, err error) { return s, r.Scan(&s) })
	}
	for _, c := range r.Conditions {
		switch c.Field {
		case "person":
			list, err := names(`SELECT DISTINCT p.name FROM credits c JOIN people p ON p.id = c.person_id WHERE c.media_id = ?`)
			if err != nil {
				return err
			}
			f.People = append(f.People, list...)
		case "title":
			list, err := names(`SELECT DISTINCT title FROM media_titles WHERE media_id = ?`)
			if err != nil {
				return err
			}
			f.Titles = append(f.Titles, list...)
		}
	}
	return nil
}

// Airing is the hook for an airing that is new, changed, or whose film or
// series became known.
func (s *Service) Airing(ctx context.Context, tx *sqlitedb.Tx, id int64) error {
	lists, err := s.list(ctx, tx, ` WHERE w.enabled = 1 AND json_extract(w.rule, '$.target') = 'television'`)
	if err != nil || len(lists) == 0 {
		return err
	}
	f, err := scanFacts(tx.QueryRowContext(ctx, `SELECT `+factColumns+factFrom+` WHERE a.id = ?`, id).Scan)
	if err != nil {
		return err
	}
	for _, w := range lists {
		if err := s.consider(ctx, tx, w, id, f, true); err != nil {
			return err
		}
	}
	return nil
}

// Airings is Airing for several.
func (s *Service) Airings(ctx context.Context, tx *sqlitedb.Tx, ids []int64) error {
	for _, id := range ids {
		if err := s.Airing(ctx, tx, id); err != nil {
			return err
		}
	}
	return nil
}

type match struct {
	id        int64
	state     string
	announced bool
}

// consider brings the match of a watchlist and an airing up to date. loud:
// tell about it.
func (s *Service) consider(ctx context.Context, tx *sqlitedb.Tx, w Watchlist, airing int64, f airingFacts, loud bool) error {
	now := s.now()
	if !f.StartAt.After(now) {
		return nil // too late to be of use, and history never triggers
	}
	var m match
	err := tx.QueryRowContext(ctx, `SELECT id, state, announced FROM watch_matches WHERE watchlist_id = ? AND subject = ?`, w.ID, subject("airing", airing)).Scan(&m.id, &m.state, &m.announced)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	ids, err := s.resolve(ctx, w.Rule)
	if err != nil {
		if apperr.CodeOf(err) == apperr.CodeNotFound {
			return nil // a channel of the rule is gone
		}
		return err
	}
	verdict := NoMatch
	if f.scheduled && f.Category != "off_air" {
		if err := f.complete(ctx, tx, w.Rule); err != nil {
			return err
		}
		verdict = w.Rule.Evaluate(f.Facts, ids)
	}
	switch verdict {
	case Matched:
		return s.matched(ctx, tx, w, airing, f, m, loud)
	case Pending:
		if m.id == 0 {
			_, err := tx.ExecContext(ctx, `INSERT INTO watch_matches (watchlist_id, subject, airing_id, state, matched_at) VALUES (?, ?, ?, 'pending_metadata', ?)`, w.ID, subject("airing", airing), airing, now.UnixMilli())
			return err
		}
		return nil
	case NoMatch, Insufficient:
	}
	if m.id == 0 || m.state == "withdrawn" {
		return nil
	}
	if m.state == "pending_metadata" {
		_, err := tx.ExecContext(ctx, `DELETE FROM watch_matches WHERE id = ?`, m.id)
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE watch_matches SET state = 'withdrawn' WHERE id = ?`, m.id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE reminders SET state = 'obsolete', done_at = ? WHERE match_id = ? AND state = 'waiting'`, now.UnixMilli(), m.id); err != nil {
		return err
	}
	reason := "no_longer_matches"
	if !f.scheduled {
		reason = "cancelled"
	}
	if !m.announced || !loud {
		return nil
	}
	return s.tell(ctx, tx, "updated", w, airing, map[string]any{"reason": reason})
}

func subject(what string, id int64) string { return what + ":" + strconv.FormatInt(id, 10) }

func (s *Service) matched(ctx context.Context, tx *sqlitedb.Tx, w Watchlist, airing int64, f airingFacts, m match, loud bool) error {
	now := s.now()
	announce := loud && !m.announced
	if m.id == 0 || m.state != "matched" {
		if announce && w.Rule.CooldownMinutes > 0 {
			var recent bool
			if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM watch_matches x JOIN airings a ON a.id = x.airing_id WHERE x.watchlist_id = ? AND x.announced = 1 AND x.matched_at > ? AND (a.listing_id = ? OR a.media_id = ?))`,
				w.ID, now.Add(-time.Duration(w.Rule.CooldownMinutes)*time.Minute).UnixMilli(), f.listing, sqlq.Null(f.MediaID)).Scan(&recent); err != nil {
				return err
			}
			announce = !recent
		}
		if err := tx.QueryRowContext(ctx, `INSERT INTO watch_matches (watchlist_id, subject, airing_id, state, announced, matched_at) VALUES (?1, ?2, ?3, 'matched', ?4, ?5)
			ON CONFLICT (watchlist_id, subject) DO UPDATE SET state = 'matched', announced = max(announced, ?4), matched_at = ?5 RETURNING id`, w.ID, subject("airing", airing), airing, announce, now.UnixMilli()).Scan(&m.id); err != nil {
			return err
		}
	} else {
		announce = false
	}
	moved, err := s.remind(ctx, tx, w, m.id, f.StartAt)
	if err != nil {
		return err
	}
	switch {
	case announce:
		return s.tell(ctx, tx, "matched", w, airing, nil)
	case moved && m.announced && loud:
		return s.tell(ctx, tx, "updated", w, airing, map[string]any{"reason": "rescheduled"})
	}
	return s.st.Notify(ctx, tx, store.Change{Kind: kind, Action: "update", ID: w.ID, Name: w.Name})
}

// remind plans the reminders of a match, and plans them again when the start
// moved: one that was sent for the former time is sent again for the new one.
func (s *Service) remind(ctx context.Context, tx *sqlitedb.Tx, w Watchlist, id int64, start time.Time) (moved bool, err error) {
	now := s.now()
	if _, err := tx.ExecContext(ctx, `DELETE FROM reminders WHERE match_id = ? AND lead_min NOT IN (SELECT value FROM json_each(?))`, id, sqlq.JSON(w.Rule.LeadMinutes)); err != nil {
		return false, err
	}
	for _, lead := range w.Rule.LeadMinutes {
		due := start.Add(-time.Duration(lead) * time.Minute)
		state := "waiting"
		if !due.After(now) {
			state = "missed" // the match itself is the news then
		}
		var before int64
		err := tx.QueryRowContext(ctx, `SELECT due_at FROM reminders WHERE match_id = ? AND lead_min = ?`, id, lead).Scan(&before)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			_, err = tx.ExecContext(ctx, `INSERT INTO reminders (match_id, lead_min, due_at, state) VALUES (?, ?, ?, ?)`, id, lead, due.UnixMilli(), state)
		case err == nil && before != due.UnixMilli():
			moved = true
			_, err = tx.ExecContext(ctx, `UPDATE reminders SET due_at = ?1, state = CASE WHEN ?2 = 'waiting' THEN 'waiting' WHEN state = 'waiting' AND ?3 > ?4 THEN 'waiting' ELSE state END, done_at = 0 WHERE match_id = ?5 AND lead_min = ?6`,
				due.UnixMilli(), state, start.UnixMilli(), now.UnixMilli(), id, lead)
		}
		if err != nil {
			return moved, err
		}
	}
	return moved, nil
}

func (s *Service) tell(ctx context.Context, tx *sqlitedb.Tx, action string, w Watchlist, airing int64, more map[string]any) error {
	e, _, err := guide.EventOf(ctx, tx, airing)
	if err != nil {
		return err
	}
	event := map[string]any{"watchlist": map[string]any{"id": w.ID, "slug": w.Slug, "name": w.Name}, "airing": e}
	for k, v := range more {
		event[k] = v
	}
	return s.st.Announce(ctx, tx, store.Change{Kind: kind, Action: action, ID: w.ID, Name: w.Name, Event: event})
}

// rematch evaluates a watchlist that is new or changed on what is scheduled.
// It is quiet: whoever saved it sees the result.
func (s *Service) rematch(ctx context.Context, tx *sqlitedb.Tx, w Watchlist) error {
	now := s.now().UnixMilli()
	if !w.Enabled || w.Rule.Target != Television {
		_, err := tx.ExecContext(ctx, `DELETE FROM watch_matches WHERE watchlist_id = ? AND airing_id IN (SELECT id FROM airings WHERE start_at > ?)`, w.ID, now)
		return err
	}
	type found struct {
		id int64
		f  airingFacts
	}
	rows, err := tx.QueryContext(ctx, `SELECT a.id, `+factColumns+factFrom+` WHERE a.start_at > ?`, now)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (x found, err error) {
		x.f, err = scanFacts(func(dest ...any) error { return r.Scan(append([]any{&x.id}, dest...)...) })
		return x, err
	})
	if err != nil {
		return err
	}
	for _, x := range list {
		if err := s.consider(ctx, tx, w, x.id, x.f, false); err != nil {
			return err
		}
	}
	return nil
}

// Playback is the hook of the radio for a new playback. An import does not
// call it.
func (s *Service) Playback(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, playback, track int64) error {
	lists, err := s.list(ctx, tx, ` WHERE w.enabled = 1 AND json_extract(w.rule, '$.target') = 'radio'`)
	if err != nil || len(lists) == 0 {
		return err
	}
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		loc = time.UTC
	}
	now := s.now()
	f := Facts{ChannelID: c.ID, Tags: c.Tags, StartAt: now.In(loc)}
	if err := tx.QueryRowContext(ctx, `SELECT coalesce(a.name, ''), t.title FROM tracks t LEFT JOIN artists a ON a.id = t.artist_id WHERE t.id = ?`, track).Scan(&f.Artist, &f.Track); err != nil {
		return err
	}
	for _, w := range lists {
		ids, err := s.resolve(ctx, w.Rule)
		if err != nil || w.Rule.Evaluate(f, ids) != Matched {
			continue
		}
		var recent bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM watch_matches x JOIN playbacks p ON p.id = x.playback_id WHERE x.watchlist_id = ? AND x.announced = 1 AND x.matched_at > ? AND p.track_id = ?)`,
			w.ID, now.Add(-time.Duration(w.Rule.CooldownMinutes)*time.Minute).UnixMilli(), track).Scan(&recent); err != nil {
			return err
		}
		if w.Rule.CooldownMinutes == 0 {
			recent = false
		}
		res, err := tx.ExecContext(ctx, `INSERT INTO watch_matches (watchlist_id, subject, playback_id, state, announced, matched_at) VALUES (?, ?, ?, 'matched', ?, ?) ON CONFLICT DO NOTHING`, w.ID, subject("playback", playback), playback, !recent, now.UnixMilli())
		if err != nil {
			return err
		}
		if n, err := res.RowsAffected(); err != nil || n == 0 || recent {
			if err != nil {
				return err
			}
			continue
		}
		if err := s.st.Announce(ctx, tx, store.Change{Kind: kind, Action: "matched", ID: w.ID, Name: w.Name, Event: map[string]any{"watchlist": map[string]any{"id": w.ID, "slug": w.Slug, "name": w.Name},
			"playback": map[string]any{"id": playback, "channel": c.Ref(), "artist": f.Artist, "title": f.Track, "at": now.UTC()}}}); err != nil {
			return err
		}
	}
	return nil
}

const remindEvery = 15 * time.Second

// Remind sends reminders when they are due, until ctx ends.
func (s *Service) Remind(ctx context.Context) {
	for {
		if err := s.RemindDue(ctx); err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "reminders", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(remindEvery):
		}
	}
}

// RemindDue sends what is due. After a pause of the server, a reminder of
// something that has not started is still sent; a later one is not.
func (s *Service) RemindDue(ctx context.Context) error {
	now := s.now()
	return s.st.Tx(ctx, "watch.remind", func(tx *sqlitedb.Tx) error {
		type due struct {
			match, airing, start int64
			lead                 int
			watchlist            string
		}
		rows, err := tx.QueryContext(ctx, `SELECT r.match_id, m.airing_id, a.start_at, r.lead_min, m.watchlist_id FROM reminders r JOIN watch_matches m ON m.id = r.match_id JOIN airings a ON a.id = m.airing_id WHERE r.state = 'waiting' AND r.due_at <= ? ORDER BY r.due_at LIMIT 200`, now.UnixMilli())
		list, err := store.Collect(rows, err, func(r *sql.Rows) (d due, err error) {
			return d, r.Scan(&d.match, &d.airing, &d.start, &d.lead, &d.watchlist)
		})
		if err != nil {
			return err
		}
		for _, d := range list {
			state := "sent"
			if d.start <= now.UnixMilli() {
				state = "missed"
			}
			if _, err := tx.ExecContext(ctx, `UPDATE reminders SET state = ?, done_at = ? WHERE match_id = ? AND lead_min = ?`, state, now.UnixMilli(), d.match, d.lead); err != nil {
				return err
			}
			if state == "missed" {
				continue
			}
			w, err := s.get(ctx, tx, d.watchlist)
			if err != nil {
				return err
			}
			if err := s.tell(ctx, tx, "upcoming", w, d.airing, map[string]any{"starts_in_minutes": int(time.UnixMilli(d.start).Sub(now).Round(time.Minute).Minutes()), "lead_minutes": d.lead}); err != nil {
				return err
			}
		}
		return nil
	})
}

// Match is something a watchlist matched.
type Match struct {
	ID        int64           `json:"id"`
	Watchlist Ref             `json:"watchlist"`
	State     string          `json:"state" enum:"matched,pending_metadata,withdrawn" doc:"withdrawn: it was moved or changed and no longer matches"`
	MatchedAt time.Time       `json:"matched_at"`
	Airing    *guide.Airing   `json:"airing,omitempty"`
	Playback  *radio.Playback `json:"playback,omitempty"`
	Reminders []Reminder      `json:"reminders"`
}

// Ref names a watchlist.
type Ref struct {
	ID   string `json:"id"`
	Slug string `json:"slug"`
	Name string `json:"name"`
}

// Reminder is one before a start.
type Reminder struct {
	LeadMinutes int       `json:"lead_minutes"`
	DueAt       time.Time `json:"due_at"`
	State       string    `json:"state" enum:"waiting,sent,missed,obsolete"`
}

// MatchQuery selects matches.
type MatchQuery struct {
	Watchlist string
	State     string
	Upcoming  bool // soonest first; otherwise the latest matched first
}

// Matches returns what watchlists matched on channels of the scope.
func (s *Service) Matches(ctx context.Context, sc channels.Scope, q MatchQuery, page humakit.PageParams) (humakit.Page[Match], error) {
	none := humakit.Page[Match]{Items: []Match{}}
	var w sqlq.Where
	if q.Watchlist != "" {
		wl, err := s.Get(ctx, q.Watchlist)
		if err != nil {
			return none, err
		}
		w.Add("m.watchlist_id = ?", wl.ID)
	}
	if q.State != "" {
		w.Add("m.state = ?", q.State)
	}
	sc.Filter(&w, "coalesce(a.channel_id, p.channel_id)", "coalesce(a.start_at, p.start_at)")
	k, order, compare := "m.matched_at", " DESC", "<"
	if q.Upcoming {
		w.Add("a.start_at > ?", s.now().UnixMilli())
		k, order, compare = "a.start_at", "", ">"
	}
	key, id, err := page.After()
	if err != nil {
		return none, err
	}
	if key != "" {
		at, err1 := strconv.ParseInt(key, 10, 64)
		n, err2 := strconv.ParseInt(id, 10, 64)
		if err1 != nil || err2 != nil {
			return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
		}
		w.Add("("+k+", m.id) "+compare+" (?, ?)", at, n)
	}
	type row struct {
		Match
		airing, playback sql.NullInt64
		key              int64
	}
	size := page.Size()
	rows, err := s.st.Read().QueryContext(ctx, `SELECT m.id, w.id, w.slug, w.name, m.state, m.matched_at, m.airing_id, m.playback_id, `+k+` FROM watch_matches m JOIN watchlists w ON w.id = m.watchlist_id LEFT JOIN airings a ON a.id = m.airing_id LEFT JOIN playbacks p ON p.id = m.playback_id`+w.SQL()+` ORDER BY `+k+order+`, m.id`+order+` LIMIT ?`, w.With(size+1)...)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (x row, err error) {
		var at int64
		err = r.Scan(&x.ID, &x.Watchlist.ID, &x.Watchlist.Slug, &x.Watchlist.Name, &x.State, &at, &x.airing, &x.playback, &x.key)
		x.MatchedAt, x.Reminders = sqlitedb.FromMillis(at), []Reminder{}
		return x, err
	})
	if err != nil {
		return none, err
	}
	keys, items := map[int64]int64{}, make([]Match, len(list))
	for i, x := range list {
		if x.airing.Valid {
			d, err := s.guide.Airing(ctx, sc, x.airing.Int64)
			if err != nil {
				return none, err
			}
			x.Airing = &d.Airing
			rows, err := s.st.Read().QueryContext(ctx, `SELECT lead_min, due_at, state FROM reminders WHERE match_id = ? ORDER BY lead_min DESC`, x.ID)
			if x.Reminders, err = store.Collect(rows, err, func(r *sql.Rows) (m Reminder, err error) {
				var at int64
				err = r.Scan(&m.LeadMinutes, &at, &m.State)
				m.DueAt = sqlitedb.FromMillis(at)
				return m, err
			}); err != nil {
				return none, err
			}
			if x.Reminders == nil {
				x.Reminders = []Reminder{}
			}
		}
		if x.playback.Valid {
			p, err := s.radio.Playback(ctx, sc, x.playback.Int64)
			if err != nil {
				return none, err
			}
			x.Playback = &p
		}
		items[i], keys[x.ID] = x.Match, x.key
	}
	return humakit.Paginate(items, size, func(m Match) (string, string) {
		return strconv.FormatInt(keys[m.ID], 10), strconv.FormatInt(m.ID, 10)
	}), nil
}

// Trial is what a rule would match.
type Trial struct {
	Considered   int              `json:"considered" doc:"Airings to come, or tracks played in the last 7 days"`
	Matched      int              `json:"matched"`
	Pending      int              `json:"pending_metadata"`
	Insufficient int              `json:"insufficient_information" doc:"Nobody can say: no source knows what the rule asks for"`
	Airings      []guide.Airing   `json:"airings" doc:"The first that match"`
	Playbacks    []radio.Playback `json:"playbacks"`
}

const maxTrial = 20

// Try evaluates a rule without saving anything or telling anyone.
func (s *Service) Try(ctx context.Context, r Rule) (t Trial, err error) {
	t.Airings, t.Playbacks = []guide.Airing{}, []radio.Playback{}
	if err := r.Validate(); err != nil {
		return t, err
	}
	sc, err := s.channels.Scope(ctx, r.Channels, r.Target)
	if err != nil {
		return t, err
	}
	count := func(v Verdict) bool {
		t.Considered++
		switch v {
		case Matched:
			t.Matched++
		case Pending:
			t.Pending++
		case Insufficient:
			t.Insufficient++
		case NoMatch:
		}
		return v == Matched
	}
	now := s.now()
	if r.Target == Radio {
		var w sqlq.Where
		sc.Filter(&w, "p.channel_id", "p.start_at")
		w.Add("p.start_at > ?", now.AddDate(0, 0, -7).UnixMilli())
		type played struct {
			id   int64
			f    Facts
			zone string
			at   int64
		}
		rows, err := s.st.Read().QueryContext(ctx, `SELECT p.id, p.channel_id, c.tags, c.timezone, p.start_at, coalesce(a.name, ''), t.title FROM playbacks p JOIN channels c ON c.id = p.channel_id JOIN tracks t ON t.id = p.track_id LEFT JOIN artists a ON a.id = t.artist_id`+w.SQL()+` ORDER BY p.start_at DESC`, w.Args...)
		list, err := store.Collect(rows, err, func(r *sql.Rows) (x played, err error) {
			var tags string
			err = r.Scan(&x.id, &x.f.ChannelID, &tags, &x.zone, &x.at, &x.f.Artist, &x.f.Track)
			x.f.Tags = sqlq.List[string](tags)
			return x, err
		})
		if err != nil {
			return t, err
		}
		zones := map[string]*time.Location{}
		for _, x := range list {
			if zones[x.zone] == nil {
				if zones[x.zone], err = time.LoadLocation(x.zone); err != nil {
					zones[x.zone] = time.UTC
				}
			}
			x.f.StartAt = time.UnixMilli(x.at).In(zones[x.zone])
			if count(r.Evaluate(x.f, nil)) && len(t.Playbacks) < maxTrial {
				p, err := s.radio.Playback(ctx, sc, x.id)
				if err != nil {
					return t, err
				}
				t.Playbacks = append(t.Playbacks, p)
			}
		}
		return t, nil
	}
	var w sqlq.Where
	sc.Filter(&w, "a.channel_id", "a.end_at")
	w.Add("a.start_at > ? AND a.status = 'scheduled' AND a.category <> 'off_air'", now.UnixMilli())
	type found struct {
		id int64
		f  airingFacts
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT a.id, `+factColumns+factFrom+w.SQL()+` ORDER BY a.start_at`, w.Args...)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (x found, err error) {
		x.f, err = scanFacts(func(dest ...any) error { return r.Scan(append([]any{&x.id}, dest...)...) })
		return x, err
	})
	if err != nil {
		return t, err
	}
	for _, x := range list {
		if err := x.f.complete(ctx, s.st.Read(), r); err != nil {
			return t, err
		}
		if count(r.Evaluate(x.f.Facts, nil)) && len(t.Airings) < maxTrial {
			d, err := s.guide.Airing(ctx, sc, x.id)
			if err != nil {
				return t, err
			}
			t.Airings = append(t.Airings, d.Airing)
		}
	}
	return t, nil
}
