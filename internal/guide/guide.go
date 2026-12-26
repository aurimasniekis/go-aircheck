// Package guide keeps television schedules: what channels announced, how it
// changed, and what is on. A schedule says what was planned. Nothing here
// knows what was really broadcast.
package guide

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/settings"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Values say which days are collected, how often, and what is announced.
type Values struct {
	PastDays        int    `json:"past_days" minimum:"0" maximum:"30" doc:"Days back to fetch once for a channel, as far as the provider has them"`
	FutureDays      int    `json:"future_days" minimum:"0" maximum:"30" doc:"Days ahead to keep up to date, as far as the provider has them"`
	TodayMinutes    int    `json:"today_minutes" minimum:"15" maximum:"1440" doc:"How often to refresh today"`
	TomorrowMinutes int    `json:"tomorrow_minutes" minimum:"15" maximum:"2880" doc:"How often to refresh tomorrow"`
	LaterHours      int    `json:"later_hours" minimum:"1" maximum:"168" doc:"How often to refresh later days"`
	Announce        string `json:"announce" enum:"off,favorites,all" doc:"For which channels to publish that a programme is about to start, starts and ends"`
	SoonMinutes     int    `json:"soon_minutes" minimum:"1" maximum:"120" doc:"How long before the start a programme counts as starting soon"`
}

// Settings is the section of Values.
//
//nolint:gochecknoglobals // read-only definition
var Settings = settings.Define("collection", "Television schedules",
	func() Values {
		return Values{PastDays: 2, FutureDays: 7, TodayMinutes: 60, TomorrowMinutes: 180, LaterHours: 12, Announce: "favorites", SoonMinutes: 10}
	},
	func(v *Values, check *apperr.Validation) {
		check.Check(v.PastDays >= 0 && v.PastDays <= 30, "past_days", "must be 0 to 30")
		check.Check(v.FutureDays >= 0 && v.FutureDays <= 30, "future_days", "must be 0 to 30")
		check.Check(v.TodayMinutes >= 15, "today_minutes", "must be at least 15")
		check.Check(v.TomorrowMinutes >= 15, "tomorrow_minutes", "must be at least 15")
		check.Check(v.LaterHours >= 1, "later_hours", "must be at least 1")
		check.Check(v.SoonMinutes >= 1 && v.SoonMinutes <= 120, "soon_minutes", "must be 1 to 120")
		check.Check(slices.Contains([]string{"off", "favorites", "all"}, v.Announce), "announce", "must be off, favorites or all")
	}, nil)

// Service collects and reads schedules.
type Service struct {
	st       *store.Store
	sources  *sources.Service
	channels *channels.Service
	log      *slog.Logger
	now      func() time.Time
	wake     chan struct{}

	// OnListing, when set, runs in the transaction that adds a listing or
	// schedules it again; startAt is its next airing.
	OnListing func(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, listingID int64, startAt time.Time) error
	// OnAiring, when set, runs in the transaction that adds or changes an
	// airing that has not started. first: the day was never collected before.
	OnAiring func(ctx context.Context, tx *sqlitedb.Tx, airingID int64, first bool) error
}

// New returns the service.
func New(st *store.Store, src *sources.Service, ch *channels.Service, log *slog.Logger) *Service {
	s := &Service{st: st, sources: src, channels: ch, log: log, now: time.Now, wake: make(chan struct{}, 1)}
	ch.OnChange(s.Wake)
	return s
}

// SetClock replaces the clock, for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Wake makes the collector look for work now.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// ListingKey identifies what is broadcast within one provider: the provider's
// own entry, or the title. Films also need the year, as titles repeat.
func ListingKey(a provider.Airing) string {
	if a.ExternalID != "" {
		return a.ExternalKind + ":" + a.ExternalID
	}
	key := "title:" + normalize.Search(a.Name)
	if key == "title:" {
		key += normalize.Key(a.Title) // only signs
	}
	if a.Category == provider.Movie && a.Year > 0 {
		key += ":" + strconv.Itoa(a.Year)
	}
	return key
}

// stored is an airing as it was collected before.
type stored struct {
	id, listing            int64
	start, end             int64
	title, description     string
	category, genre, age   string
	key                    string
	year                   int
	season, episode        sql.NullInt64
	live, repeat, premiere bool
	url                    string
	status                 string
	missing, revision      int
	externalID             string
}

func (o stored) sameEpisode(a provider.Airing) bool {
	same := func(old sql.NullInt64, now *int) bool { return !old.Valid || now == nil || int(old.Int64) == *now }
	return same(o.season, a.Season) && same(o.episode, a.Episode)
}

// Change is one field of an airing that changed.
type Change struct {
	Field  string `json:"field"`
	Before string `json:"before"`
	After  string `json:"after"`
}

// Applied counts what a collected day changed.
type Applied struct {
	Added, Updated, Moved, Removed, Restored int
	Partial                                  bool // too short to believe what is missing
}

const (
	// maxMove is how far an airing can move within a day and still be the
	// same one.
	maxMove = 6 * time.Hour
	// missingAfter schedules in a row without it, an airing is removed.
	missingAfter = 2
)

// Apply brings the stored schedule of a channel's day in line with what the
// provider published for it. from and to bound the day.
//
// It is careful with what is missing: an answer can be cut short. What was on
// already stays, a gap must be seen twice, and an answer with less than half
// of the known programmes removes nothing.
func (s *Service) Apply(ctx context.Context, c channels.Channel, day string, from, to time.Time, list []provider.Airing) (res Applied, err error) {
	now := s.now()
	err = s.st.Tx(ctx, "guide.apply", func(tx *sqlitedb.Tx) error {
		res = Applied{}
		old, err := readDay(ctx, tx, c.ID, from, to)
		if err != nil {
			return err
		}
		var collected int64
		err = tx.QueryRowContext(ctx, `SELECT collected_at FROM schedule_days WHERE channel_id = ? AND day = ?`, c.ID, day).Scan(&collected)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		first := collected == 0

		var fresh []provider.Airing
		for _, a := range list {
			if !a.Start.Before(from) && a.Start.Before(to) {
				fresh = append(fresh, a)
			}
		}
		if len(fresh) == 0 {
			return nil // nothing was said about this day
		}
		pairs, gone := match(old, fresh)
		res.Partial = len(fresh)*2 < countScheduled(old)

		// Free the slots first: airings can trade places.
		for i, o := range pairs {
			if o != nil && o.start != fresh[i].Start.UnixMilli() {
				if _, err := tx.ExecContext(ctx, `UPDATE airings SET start_at = -id WHERE id = ?`, o.id); err != nil {
					return err
				}
			}
		}
		for _, o := range gone {
			if err := s.miss(ctx, tx, c, o, fresh, now, &res); err != nil {
				return err
			}
		}
		for i, a := range fresh {
			if err := s.put(ctx, tx, c, pairs[i], a, first, now, &res); err != nil {
				return fmt.Errorf("%s at %s: %w", a.Title, a.Start, err)
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schedule_days (channel_id, day, collected_at, attempted_at, airings) VALUES (?1, ?2, ?3, ?3, ?4)
			ON CONFLICT (channel_id, day) DO UPDATE SET collected_at = ?3, attempted_at = ?3, airings = ?4, error = ''`, c.ID, day, now.UnixMilli(), len(fresh)); err != nil {
			return err
		}
		if res.Added+res.Updated+res.Moved+res.Removed+res.Restored == 0 {
			return nil
		}
		return s.st.Notify(ctx, tx, store.Change{Kind: "schedule", Action: "update", ID: c.ID, Name: c.Name})
	})
	return res, err
}

func countScheduled(list []stored) (n int) {
	for _, o := range list {
		if o.status == "scheduled" {
			n++
		}
	}
	return n
}

func readDay(ctx context.Context, tx *sqlitedb.Tx, channelID string, from, to time.Time) ([]stored, error) {
	rows, err := tx.QueryContext(ctx, `SELECT a.id, a.listing_id, a.start_at, a.end_at, a.title, a.description, a.category, a.genre, a.age_rating, l.key, a.year, a.season, a.episode, a.live, a.repeat, a.premiere,
		a.url, a.status, a.missing, a.revision FROM airings a JOIN listings l ON l.id = a.listing_id WHERE a.channel_id = ? AND a.start_at >= ? AND a.start_at < ? ORDER BY a.start_at, a.id`,
		channelID, from.UnixMilli(), to.UnixMilli())
	return store.Collect(rows, err, func(r *sql.Rows) (o stored, err error) {
		return o, r.Scan(&o.id, &o.listing, &o.start, &o.end, &o.title, &o.description, &o.category, &o.genre, &o.age, &o.key, &o.year, &o.season, &o.episode, &o.live, &o.repeat, &o.premiere,
			&o.url, &o.status, &o.missing, &o.revision)
	})
}

// match pairs each fresh airing with the stored one it is, if any, and
// returns the scheduled ones left over.
func match(old []stored, fresh []provider.Airing) (pairs []*stored, gone []*stored) {
	pairs = make([]*stored, len(fresh))
	used := map[int64]bool{}
	take := func(i int, o *stored) { pairs[i], used[o.id] = o, true }
	keys := make([]string, len(fresh))
	for i, a := range fresh {
		keys[i] = ListingKey(a)
	}
	same := func(o *stored, i int) bool { return o.key == keys[i] || o.title == fresh[i].Title }
	// At the same time first, scheduled ones before removed ones.
	for _, status := range []string{"scheduled", "removed"} {
		for i, a := range fresh {
			for j := range old {
				if o := &old[j]; pairs[i] == nil && !used[o.id] && o.status == status && o.start == a.Start.UnixMilli() && same(o, i) {
					take(i, o)
				}
			}
		}
	}
	// Then the same programme at another time, the nearest first.
	type move struct {
		i    int
		o    *stored
		dist time.Duration
	}
	var moves []move
	for i, a := range fresh {
		for j := range old {
			o := &old[j]
			if dist := time.Duration(a.Start.UnixMilli()-o.start) * time.Millisecond; pairs[i] == nil && !used[o.id] && o.status == "scheduled" && same(o, i) && o.sameEpisode(a) && dist.Abs() <= maxMove {
				moves = append(moves, move{i, o, dist.Abs()})
			}
		}
	}
	slices.SortStableFunc(moves, func(a, b move) int { return int(a.dist/time.Second) - int(b.dist/time.Second) })
	for _, m := range moves {
		if pairs[m.i] == nil && !used[m.o.id] {
			take(m.i, m.o)
		}
	}
	for j := range old {
		if o := &old[j]; !used[o.id] && o.status == "scheduled" {
			gone = append(gone, o)
		}
	}
	return pairs, gone
}

func (s *Service) miss(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, o *stored, fresh []provider.Airing, now time.Time, res *Applied) error {
	if o.start <= now.UnixMilli() {
		// It was on, or over: a source that trims the past does not change it.
		// Only another programme at the very same time takes its place.
		if !slices.ContainsFunc(fresh, func(a provider.Airing) bool { return a.Start.UnixMilli() == o.start }) {
			return nil
		}
	} else if res.Partial {
		return nil
	}
	replaced := slices.ContainsFunc(fresh, func(a provider.Airing) bool { return a.Start.UnixMilli() < o.end && a.End.UnixMilli() > o.start })
	if !replaced && o.missing+1 < missingAfter {
		_, err := tx.ExecContext(ctx, `UPDATE airings SET missing = missing + 1 WHERE id = ?`, o.id)
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE airings SET status = 'removed', revision = revision + 1, missing = missing + 1 WHERE id = ?`, o.id); err != nil {
		return err
	}
	res.Removed++
	if err := revise(ctx, tx, c, o.id, "removed", []Change{}, now); err != nil {
		return err
	}
	return s.changed(ctx, tx, c, "cancelled", o.id, now, false, nil)
}

func revise(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, airingID int64, kind string, changes []Change, now time.Time) error {
	b, err := json.Marshal(changes)
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO schedule_revisions (airing_id, channel_id, detected_at, kind, changes) VALUES (?, ?, ?, ?, ?)`, airingID, c.ID, now.UnixMilli(), kind, string(b))
	return err
}

func null(n *int) any {
	if n == nil {
		return nil
	}
	return *n
}

func (s *Service) put(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, o *stored, a provider.Airing, first bool, now time.Time, res *Applied) error {
	listing, err := s.listing(ctx, tx, c, a, now)
	if err != nil {
		return err
	}
	if o == nil {
		// A pinned identity of the channel's earlier airings holds for new ones.
		row, err := tx.ExecContext(ctx, `INSERT INTO airings (channel_id, listing_id, start_at, end_at, title, description, category, genre, year, countries, season, episode, directors, actors, age_rating,
			live, repeat, premiere, url, media_id, media_pinned, first_seen_at, last_seen_at)
			SELECT ?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10, ?11, ?12, ?13, ?14, ?15, ?16, ?17, ?18, ?19, CASE WHEN p.id IS NULL THEN l.media_id ELSE p.media_id END, CASE WHEN p.id IS NULL THEN 0 ELSE 2 END, ?20, ?20
			FROM listings l LEFT JOIN airings p ON p.id = (SELECT max(id) FROM airings WHERE channel_id = ?1 AND listing_id = ?2 AND media_pinned = 2) WHERE l.id = ?2`,
			c.ID, listing, a.Start.UnixMilli(), a.End.UnixMilli(), a.Title, a.Description, a.Category, a.Genre, a.Year, sqlq.JSON(a.Countries), null(a.Season), null(a.Episode), sqlq.JSON(a.Directors), sqlq.JSON(a.Actors),
			a.AgeRating, a.Live, a.Repeat, a.Premiere, a.URL, now.UnixMilli())
		if err != nil {
			return err
		}
		id, err := row.LastInsertId()
		if err != nil {
			return err
		}
		res.Added++
		return s.changed(ctx, tx, c, "scheduled", id, now, first, nil)
	}

	var changes []Change
	differ := func(field, before, after string) {
		if before != after {
			changes = append(changes, Change{field, before, after})
		}
	}
	clock := func(ms int64) string { return time.UnixMilli(ms).UTC().Format(time.RFC3339) }
	differ("start_at", clock(o.start), clock(a.Start.UnixMilli()))
	differ("end_at", clock(o.end), clock(a.End.UnixMilli()))
	moved := len(changes) > 0
	differ("title", o.title, a.Title)
	differ("description", o.description, a.Description)
	differ("category", o.category, a.Category)
	restored := o.status == "removed"
	if _, err := tx.ExecContext(ctx, `UPDATE airings SET listing_id = ?, start_at = ?, end_at = ?, title = ?, description = ?, category = ?, genre = ?, year = ?, countries = ?, season = ?, episode = ?, directors = ?, actors = ?,
		age_rating = ?, live = ?, repeat = ?, premiere = ?, url = ?, status = 'scheduled', missing = 0, last_seen_at = ?, revision = revision + ?,
		media_id = CASE WHEN media_pinned > 0 THEN media_id ELSE (SELECT media_id FROM listings WHERE id = ?) END,
		episode_id = CASE WHEN listing_id = ? AND season IS ? AND episode IS ? THEN episode_id ELSE NULL END WHERE id = ?`,
		listing, a.Start.UnixMilli(), a.End.UnixMilli(), a.Title, a.Description, a.Category, a.Genre, a.Year, sqlq.JSON(a.Countries), null(a.Season), null(a.Episode), sqlq.JSON(a.Directors), sqlq.JSON(a.Actors),
		a.AgeRating, a.Live, a.Repeat, a.Premiere, a.URL, now.UnixMilli(), len(changes) > 0 || restored, listing, listing, null(a.Season), null(a.Episode), o.id); err != nil {
		return err
	}
	switch {
	case restored:
		res.Restored++
		if err := revise(ctx, tx, c, o.id, "restored", changes, now); err != nil {
			return err
		}
		return s.changed(ctx, tx, c, "scheduled", o.id, now, false, changes)
	case moved:
		res.Moved++
		if err := revise(ctx, tx, c, o.id, "rescheduled", changes, now); err != nil {
			return err
		}
		return s.changed(ctx, tx, c, "rescheduled", o.id, now, false, changes)
	case len(changes) > 0:
		res.Updated++
		if err := revise(ctx, tx, c, o.id, "updated", changes, now); err != nil {
			return err
		}
		return s.changed(ctx, tx, c, "updated", o.id, now, false, changes)
	}
	return nil
}

func (s *Service) listing(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, a provider.Airing, now time.Time) (id int64, err error) {
	key := ListingKey(a)
	var category, status string
	var year int
	var seen int64
	err = tx.QueryRowContext(ctx, `SELECT id, category, year, match_status, last_seen_at FROM listings WHERE provider_id = ? AND key = ?`, c.ProviderID, key).Scan(&id, &category, &year, &status, &seen)
	if errors.Is(err, sql.ErrNoRows) {
		if err := tx.QueryRowContext(ctx, `INSERT INTO listings (provider_id, key, title, search_key, category, year, external_id, external_kind, first_seen_at, last_seen_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?9, ?9) RETURNING id`,
			c.ProviderID, key, a.Name, normalize.Search(a.Name), a.Category, a.Year, a.ExternalID, a.ExternalKind, now.UnixMilli()).Scan(&id); err != nil {
			return 0, err
		}
		if s.OnListing != nil {
			err = s.OnListing(ctx, tx, c, id, a.Start)
			return id, err
		}
		return id, nil
	}
	if err != nil {
		return 0, err
	}
	// Fill in what the first airing did not say.
	better := category == provider.Unknown && a.Category != provider.Unknown || year == 0 && a.Year > 0
	if better || now.UnixMilli()-seen > (6*time.Hour).Milliseconds() {
		if category == provider.Unknown {
			category = a.Category
		}
		if year == 0 {
			year = a.Year
		}
		if _, err := tx.ExecContext(ctx, `UPDATE listings SET category = ?, year = ?, last_seen_at = ? WHERE id = ?`, category, year, now.UnixMilli(), id); err != nil {
			return 0, err
		}
	}
	if better && s.OnListing != nil && (status == "pending" || status == "unmatched" || status == "ambiguous") {
		return id, s.OnListing(ctx, tx, c, id, a.Start)
	}
	return id, nil
}

// Event is what events about airings say.
type Event struct {
	AiringID    int64        `json:"airing_id"`
	Channel     channels.Ref `json:"channel"`
	Title       string       `json:"title"`
	Category    string       `json:"category"`
	StartAt     time.Time    `json:"start_at"`
	EndAt       time.Time    `json:"end_at"`
	Season      *int         `json:"season,omitempty"`
	Episode     *int         `json:"episode,omitempty"`
	MediaID     *int64       `json:"media_id,omitempty"`
	MediaTitle  string       `json:"media_title,omitempty"`
	Changes     []Change     `json:"changes,omitempty"`
	StartsInMin int          `json:"starts_in_minutes,omitempty"`
}

// EventOf describes an airing for an event.
func EventOf(ctx context.Context, q sqlq.Querier, id int64) (e Event, status string, err error) {
	e.AiringID = id
	var start, end int64
	var media sql.NullInt64
	var title sql.NullString
	err = q.QueryRowContext(ctx, `SELECT l.title, a.category, a.start_at, a.end_at, a.season, a.episode, a.media_id, m.title, a.status, `+channels.RefColumns+`
		FROM airings a JOIN listings l ON l.id = a.listing_id JOIN channels c ON c.id = a.channel_id LEFT JOIN media m ON m.id = a.media_id WHERE a.id = ?`, id).
		Scan(append([]any{&e.Title, &e.Category, &start, &end, &e.Season, &e.Episode, &media, &title, &status}, e.Channel.Scan()...)...)
	e.StartAt, e.EndAt, e.MediaTitle = sqlitedb.FromMillis(start), sqlitedb.FromMillis(end), title.String
	if media.Valid {
		e.MediaID = &media.Int64
	}
	return e, status, err
}

// changed tells whoever follows the schedule. The first schedule of a day is
// no news, and neither is a change of the past.
func (s *Service) changed(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, action string, id int64, now time.Time, first bool, changes []Change) error {
	e, _, err := EventOf(ctx, tx, id)
	if err != nil || !e.StartAt.After(now) {
		return err
	}
	e.Changes = changes
	if c.Publish && !first {
		if err := s.st.Announce(ctx, tx, store.Change{Kind: "program", Action: action, ID: strconv.FormatInt(id, 10), Name: e.Title, Event: e}); err != nil {
			return err
		}
	}
	if s.OnAiring != nil {
		return s.OnAiring(ctx, tx, id, first)
	}
	return nil
}
