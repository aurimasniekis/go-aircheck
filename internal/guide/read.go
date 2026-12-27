package guide

import (
	"cmp"
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"math"
	"slices"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/analytics"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// MediaRef names a film or series of the catalogue.
type MediaRef struct {
	ID            int64   `json:"id"`
	Kind          string  `json:"kind" enum:"movie,series"`
	Title         string  `json:"title"`
	OriginalTitle string  `json:"original_title,omitempty"`
	Year          int     `json:"year,omitempty"`
	PosterURL     string  `json:"poster_url,omitempty"`
	Rating        *Rating `json:"rating,omitempty" doc:"Absent: no source has one"`
}

// Rating is a score and who gave it.
type Rating struct {
	Source string  `json:"source" doc:"Such as tmdb or tvdb. Scores of different sources do not compare"`
	Value  float64 `json:"value"`
	Scale  float64 `json:"scale"`
	Votes  *int    `json:"votes,omitempty"`
}

// Airing is a programme in a channel's schedule.
type Airing struct {
	ID          int64        `json:"id"`
	Channel     channels.Ref `json:"channel"`
	ListingID   int64        `json:"listing_id" doc:"The same for every airing of one programme"`
	Title       string       `json:"title"`
	SourceTitle string       `json:"source_title,omitempty" doc:"As the broadcaster wrote it, when that differs"`
	Description string       `json:"description,omitempty"`
	StartAt     time.Time    `json:"start_at"`
	EndAt       time.Time    `json:"end_at"`
	Category    string       `json:"category" enum:"movie,series,news,sports,documentary,entertainment,music,children,off_air,unknown"`
	Genre       string       `json:"genre,omitempty"`
	Year        int          `json:"year,omitempty"`
	Season      *int         `json:"season,omitempty" doc:"The broadcaster's numbering"`
	Episode     *int         `json:"episode,omitempty"`
	EpisodeName string       `json:"episode_name,omitempty"`
	AgeRating   string       `json:"age_rating,omitempty"`
	Live        bool         `json:"live,omitempty"`
	Repeat      bool         `json:"repeat,omitempty"`
	Premiere    bool         `json:"premiere,omitempty"`
	Removed     bool         `json:"removed,omitempty" doc:"No longer in the schedule"`
	Revision    int          `json:"revision" doc:"1: never changed since it was first seen"`
	Match       string       `json:"match" enum:"unmatched,pending,automatic,ambiguous,manual,rejected,ignored,failed" doc:"Whether its film or series is known"`
	Media       *MediaRef    `json:"media,omitempty"`
}

const airingColumns = `a.id, a.listing_id, l.title, a.title, a.description, a.start_at, a.end_at, a.category, a.genre, a.year, a.season, a.episode, coalesce(e.title, ''), a.age_rating, a.live, a.repeat, a.premiere,
	a.status = 'removed', a.revision, CASE WHEN a.media_pinned > 0 THEN 'manual' ELSE l.match_status END, m.id, m.kind, m.title, m.original_title, m.year, m.poster_url, r.source, r.value, r.scale, r.votes, ` + channels.RefColumns

const airingFrom = ` FROM airings a JOIN channels c ON c.id = a.channel_id JOIN listings l ON l.id = a.listing_id` + airingJoins

// exportFrom names the index and keeps the airings first: every page of a
// download starts where the last one ended and needs no sorting, whatever the
// filters.
const exportFrom = ` FROM airings a INDEXED BY airings_time CROSS JOIN channels c ON c.id = a.channel_id CROSS JOIN listings l ON l.id = a.listing_id` + airingJoins

const airingJoins = ` LEFT JOIN episodes e ON e.id = a.episode_id
	LEFT JOIN media m ON m.id = a.media_id LEFT JOIN media_ratings r ON r.media_id = m.id AND r.source = (SELECT source FROM media_ratings WHERE media_id = m.id ORDER BY coalesce(votes, 0) DESC, source LIMIT 1)`

func scanAiring(row func(...any) error) (Airing, error) {
	var a Airing
	var start, end int64
	var id, year, votes sql.NullInt64
	var kind, title, original, poster, source sql.NullString
	var value, scale sql.NullFloat64
	if err := row(append([]any{&a.ID, &a.ListingID, &a.Title, &a.SourceTitle, &a.Description, &start, &end, &a.Category, &a.Genre, &a.Year, &a.Season, &a.Episode, &a.EpisodeName, &a.AgeRating, &a.Live, &a.Repeat, &a.Premiere,
		&a.Removed, &a.Revision, &a.Match, &id, &kind, &title, &original, &year, &poster, &source, &value, &scale, &votes}, a.Channel.Scan()...)...); err != nil {
		return a, err
	}
	a.StartAt, a.EndAt = sqlitedb.FromMillis(start), sqlitedb.FromMillis(end)
	if a.SourceTitle == a.Title {
		a.SourceTitle = ""
	}
	if id.Valid {
		a.Media = &MediaRef{ID: id.Int64, Kind: kind.String, Title: title.String, OriginalTitle: original.String, Year: int(year.Int64), PosterURL: poster.String}
		if source.Valid {
			a.Media.Rating = &Rating{Source: source.String, Value: value.Float64, Scale: scale.Float64}
			if votes.Valid {
				n := int(votes.Int64)
				a.Media.Rating.Votes = &n
			}
		}
	}
	return a, nil
}

func (s *Service) airings(ctx context.Context, w *sqlq.Where, tail string, args ...any) ([]Airing, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+airingColumns+airingFrom+w.SQL()+tail, w.With(args...)...)
	return store.Collect(rows, err, func(r *sql.Rows) (Airing, error) { return scanAiring(r.Scan) })
}

// Query selects airings.
type Query struct {
	From, To           time.Time // zero: open
	Search             string
	Category, Genre    string
	MediaID, ListingID int64
	PersonID           int64
	Matched            string // true, false or ""
	Match              string // a status
	MinRating          float64
	Year               int
	Live, Premiere     bool
	Removed            bool // also those no longer in the schedule
	Latest             bool // latest first
	paged              bool // read by a cursor, which bounds the start
}

func (q Query) where(sc channels.Scope) *sqlq.Where {
	var w sqlq.Where
	sc.Filter(&w, "a.channel_id", "a.end_at")
	if !q.Removed {
		w.Add("a.status = 'scheduled'")
	}
	if !q.From.IsZero() {
		// Bounding the start too lets the index of start times help.
		start := "a.start_at"
		if q.paged {
			start = "+a.start_at" // or the index starts here on every page
		}
		w.Add("a.end_at > ? AND "+start+" > ?", q.From.UnixMilli(), q.From.Add(-24*time.Hour).UnixMilli())
	}
	if !q.To.IsZero() {
		w.Add("a.start_at < ?", q.To.UnixMilli())
	}
	if q.Category != "" {
		w.Add("a.category = ?", q.Category)
	}
	if q.Genre != "" {
		w.Add("(EXISTS (SELECT 1 FROM json_each(m.genres) WHERE value = ? COLLATE NOCASE) OR a.genre LIKE ? ESCAPE '\\')", q.Genre, sqlq.Like(q.Genre))
	}
	if q.MediaID != 0 {
		w.Add("a.media_id = ?", q.MediaID)
	}
	if q.ListingID != 0 {
		w.Add("a.listing_id = ?", q.ListingID)
	}
	if q.PersonID != 0 {
		w.Add("a.media_id IN (SELECT media_id FROM credits WHERE person_id = ?)", q.PersonID)
	}
	if q.Matched != "" {
		w.Add("(a.media_id IS NOT NULL) = ?", q.Matched == "true")
	}
	if q.Match != "" {
		w.Add("CASE WHEN a.media_pinned > 0 THEN 'manual' ELSE l.match_status END = ?", q.Match)
	}
	if q.MinRating > 0 {
		w.Add("r.value * 10 / r.scale >= ?", q.MinRating)
	}
	if q.Year != 0 {
		w.Add("coalesce(nullif(m.year, 0), a.year) = ?", q.Year)
	}
	if q.Live {
		w.Add("a.live = 1")
	}
	if q.Premiere {
		w.Add("a.premiere = 1")
	}
	if key := normalize.Search(q.Search); key != "" {
		var title, other sqlq.Where
		title.Words("search_key", key)
		other.Words("search_key", key)
		// Few listings, many airings: search the few. Known titles in any
		// language count too, so "Oppenheimer" finds "Openheimeris".
		w.Add("(a.listing_id IN (SELECT id FROM listings"+title.SQL()+") OR a.media_id IN (SELECT media_id FROM media_titles"+other.SQL()+"))", append(title.Args, other.Args...)...)
	}
	return &w
}

// Airings returns a page of airings by start.
func (s *Service) Airings(ctx context.Context, sc channels.Scope, q Query, page humakit.PageParams) (humakit.Page[Airing], error) {
	none := humakit.Page[Airing]{Items: []Airing{}}
	w := q.where(sc)
	key, id, err := page.After()
	if err != nil {
		return none, err
	}
	order, compare := " ASC", ">"
	if q.Latest {
		order, compare = " DESC", "<"
	}
	if key != "" {
		at, err1 := strconv.ParseInt(key, 10, 64)
		n, err2 := strconv.ParseInt(id, 10, 64)
		if err1 != nil || err2 != nil {
			return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
		}
		w.Add("(a.start_at, a.id) "+compare+" (?, ?)", at, n)
	}
	size := page.Size()
	items, err := s.airings(ctx, w, ` ORDER BY a.start_at`+order+`, a.id`+order+` LIMIT ?`, size+1)
	if err != nil {
		return none, err
	}
	return humakit.Paginate(items, size, func(a Airing) (string, string) {
		return strconv.FormatInt(a.StartAt.UnixMilli(), 10), strconv.FormatInt(a.ID, 10)
	}), nil
}

// Row is the schedule of one channel.
type Row struct {
	Channel   channels.Ref `json:"channel"`
	Favorite  bool         `json:"favorite"`
	Airings   []Airing     `json:"airings"`
	UpdatedAt time.Time    `json:"updated_at,omitzero" doc:"When the schedule was last fetched"`
	Status    string       `json:"status" enum:"off,waiting,current,stale,failing"`
}

// Grid is the schedule of several channels.
type Grid struct {
	From time.Time `json:"from"`
	To   time.Time `json:"to"`
	Rows []Row     `json:"rows"`
}

// maxGrid is the longest time of a grid, and maxGridAirings the most in it.
const (
	maxGrid        = 72 * time.Hour
	maxGridAirings = 20000
)

func (s *Service) rows(ctx context.Context, sc channels.Scope, group string, favorites bool) ([]Row, error) {
	q := channels.Query{Type: channels.Television, Tag: group}
	if favorites {
		q.Favorite = "true"
	}
	list, err := s.channels.List(ctx, q)
	if err != nil {
		return nil, err
	}
	out := []Row{}
	for _, c := range list {
		if len(sc.Channels) > 0 && !slices.Contains(sc.IDs, c.ID) || len(sc.Channels) == 0 && !c.Enabled {
			continue
		}
		out = append(out, Row{Channel: c.Ref(), Favorite: c.Favorite, Airings: []Airing{}, UpdatedAt: c.State.LastSuccessAt, Status: c.State.Status})
	}
	return out, nil
}

// Grid returns everything between two times, channel by channel. A programme
// that began before from and is still on is part of it.
func (s *Service) Grid(ctx context.Context, sc channels.Scope, from, to time.Time, group string, favorites bool, category string) (Grid, error) {
	out := Grid{From: from.UTC(), To: to.UTC(), Rows: []Row{}}
	if !from.Before(to) || to.Sub(from) > maxGrid {
		return out, apperr.New(apperr.CodeInvalid, "to must be after from, and at most three days later")
	}
	rows, err := s.rows(ctx, sc, group, favorites)
	if err != nil || len(rows) == 0 {
		return out, err
	}
	at, ids := map[string]int{}, make([]string, len(rows))
	for i, r := range rows {
		at[r.Channel.ID], ids[i] = i, r.Channel.ID
	}
	w := Query{From: from, To: to, Category: category}.where(channels.Scope{IDs: ids, Since: sc.Since})
	list, err := s.airings(ctx, w, ` ORDER BY a.start_at, a.id LIMIT ?`, maxGridAirings)
	if err != nil {
		return out, err
	}
	for _, a := range list {
		a.Description = "" // the grid has no room for it; get_airing has it
		r := &rows[at[a.Channel.ID]]
		r.Airings = append(r.Airings, a)
	}
	out.Rows = rows
	return out, nil
}

// NowNext is what a channel's schedule has at a moment.
type NowNext struct {
	Channel   channels.Ref `json:"channel"`
	Favorite  bool         `json:"favorite"`
	Now       *Airing      `json:"now,omitempty" doc:"Scheduled at that moment; whether it was really on is not known"`
	Next      []Airing     `json:"next"`
	UpdatedAt time.Time    `json:"updated_at,omitzero" doc:"When the schedule was last fetched"`
	Status    string       `json:"status" enum:"off,waiting,current,stale,failing"`
}

// At returns what is scheduled at a moment and what follows.
func (s *Service) At(ctx context.Context, sc channels.Scope, at time.Time, next int, group string, favorites bool) ([]NowNext, error) {
	if at.Before(sc.Since) {
		return nil, apperr.New(apperr.CodeNotFound, "this token reads only the latest history")
	}
	grid, err := s.Grid(ctx, sc, at, at.Add(24*time.Hour), group, favorites, "")
	if err != nil {
		return nil, err
	}
	out := []NowNext{}
	for _, r := range grid.Rows {
		n := NowNext{Channel: r.Channel, Favorite: r.Favorite, Next: []Airing{}, UpdatedAt: r.UpdatedAt, Status: r.Status}
		for _, a := range r.Airings {
			switch {
			case !a.StartAt.After(at):
				// Overlaps happen; the later one is on.
				n.Now = &a
			case len(n.Next) < next:
				n.Next = append(n.Next, a)
			}
		}
		out = append(out, n)
	}
	return out, nil
}

// Revision is a change of a schedule.
type Revision struct {
	ID         int64     `json:"id"`
	DetectedAt time.Time `json:"detected_at"`
	Kind       string    `json:"kind" enum:"rescheduled,updated,removed,restored"`
	Changes    []Change  `json:"changes"`
	Airing     *Airing   `json:"airing,omitempty"`
}

// Detail is an airing with what is known about it.
type Detail struct {
	Airing
	Countries   []string   `json:"countries"`
	Directors   []string   `json:"directors" doc:"As the broadcaster says"`
	Actors      []string   `json:"actors"`
	URL         string     `json:"url,omitempty" doc:"The provider's page"`
	FirstSeenAt time.Time  `json:"first_seen_at"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	Revisions   []Revision `json:"revisions"`
	Others      []Airing   `json:"others" doc:"Other airings of the same programme or film, the nearest first"`
}

const maxOthers = 20

// Airing returns one airing.
func (s *Service) Airing(ctx context.Context, sc channels.Scope, id int64) (d Detail, err error) {
	var w sqlq.Where
	sc.Filter(&w, "a.channel_id", "a.end_at")
	w.Add("a.id = ?", id)
	list, err := s.airings(ctx, &w, "")
	if err != nil {
		return d, err
	}
	if len(list) == 0 {
		return d, apperr.New(apperr.CodeNotFound, "no such airing")
	}
	d.Airing = list[0]
	var countries, directors, actors string
	var first, last int64
	if err := s.st.Read().QueryRowContext(ctx, `SELECT countries, directors, actors, url, first_seen_at, last_seen_at FROM airings WHERE id = ?`, id).Scan(&countries, &directors, &actors, &d.URL, &first, &last); err != nil {
		return d, err
	}
	d.Countries, d.Directors, d.Actors = sqlq.List[string](countries), sqlq.List[string](directors), sqlq.List[string](actors)
	d.FirstSeenAt, d.LastSeenAt = sqlitedb.FromMillis(first), sqlitedb.FromMillis(last)
	rows, err := s.st.Read().QueryContext(ctx, `SELECT id, detected_at, kind, changes FROM schedule_revisions WHERE airing_id = ? ORDER BY detected_at DESC, id DESC LIMIT 100`, id)
	if d.Revisions, err = store.Collect(rows, err, func(r *sql.Rows) (Revision, error) { return scanRevision(r.Scan) }); err != nil {
		return d, err
	}
	if d.Revisions == nil {
		d.Revisions = []Revision{}
	}
	var o sqlq.Where
	sc.Filter(&o, "a.channel_id", "a.end_at")
	o.Add("a.status = 'scheduled' AND a.id <> ?", id)
	if d.Media != nil {
		o.Add("a.media_id = ?", d.Media.ID)
	} else {
		o.Add("a.listing_id = ?", d.ListingID)
	}
	d.Others, err = s.airings(ctx, &o, ` ORDER BY abs(a.start_at - ?), a.id LIMIT ?`, d.StartAt.UnixMilli(), maxOthers)
	if d.Others == nil {
		d.Others = []Airing{}
	}
	return d, err
}

func scanRevision(row func(...any) error, more ...any) (r Revision, err error) {
	var at int64
	var changes string
	err = row(append([]any{&r.ID, &at, &r.Kind, &changes}, more...)...)
	r.DetectedAt, r.Changes = sqlitedb.FromMillis(at), sqlq.List[Change](changes)
	return r, err
}

// Changes returns a page of schedule changes, latest first.
func (s *Service) Changes(ctx context.Context, sc channels.Scope, from, to time.Time, kind string, page humakit.PageParams) (humakit.Page[Revision], error) {
	none := humakit.Page[Revision]{Items: []Revision{}}
	var w sqlq.Where
	sc.Filter(&w, "v.channel_id", "v.detected_at")
	if !from.IsZero() {
		w.Add("v.detected_at >= ?", from.UnixMilli())
	}
	if !to.IsZero() {
		w.Add("v.detected_at < ?", to.UnixMilli())
	}
	if kind != "" {
		w.Add("v.kind = ?", kind)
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
		w.Add("(v.detected_at, v.id) < (?, ?)", at, n)
	}
	size := page.Size()
	type found struct {
		Revision
		airing int64
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT v.id, v.detected_at, v.kind, v.changes, v.airing_id FROM schedule_revisions v`+w.SQL()+` ORDER BY v.detected_at DESC, v.id DESC LIMIT ?`, w.With(size+1)...)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (f found, err error) {
		f.Revision, err = scanRevision(r.Scan, &f.airing)
		return f, err
	})
	if err != nil {
		return none, err
	}
	ids := make([]int64, len(list))
	for i, f := range list {
		ids[i] = f.airing
	}
	var by sqlq.Where
	sqlq.In(&by, "a.id", ids)
	airings, err := s.airings(ctx, &by, "")
	if err != nil {
		return none, err
	}
	items := make([]Revision, len(list))
	for i, f := range list {
		items[i] = f.Revision
		if j := slices.IndexFunc(airings, func(a Airing) bool { return a.ID == f.airing }); j >= 0 {
			items[i].Airing = &airings[j]
		}
	}
	return humakit.Paginate(items, size, func(r Revision) (string, string) {
		return strconv.FormatInt(r.DetectedAt.UnixMilli(), 10), strconv.FormatInt(r.ID, 10)
	}), nil
}

// Share is a part of the scheduled time.
type Share struct {
	Category string  `json:"category"`
	Airings  int     `json:"airings"`
	Hours    float64 `json:"hours"`
}

// ChannelStats describes one channel's schedule.
type ChannelStats struct {
	Channel  channels.Ref `json:"channel"`
	Airings  int          `json:"airings"`
	Hours    float64      `json:"hours"`
	Programs int          `json:"programs" doc:"Different programmes"`
	Changes  int          `json:"changes" doc:"Schedule changes noticed in the period"`
	Shares   []Share      `json:"shares"`
}

// Repeated is a programme with how often it was scheduled.
type Repeated struct {
	ListingID int64     `json:"listing_id"`
	Title     string    `json:"title"`
	Category  string    `json:"category"`
	Airings   int       `json:"airings"`
	Channels  int       `json:"channels"`
	Hours     float64   `json:"hours"`
	Media     *MediaRef `json:"media,omitempty"`
}

// Television is a statistic of schedules, not of what was watched or really
// broadcast.
type Television struct {
	From        time.Time      `json:"from"`
	To          time.Time      `json:"to"`
	Timezone    string         `json:"timezone"`
	Airings     int            `json:"airings"`
	Hours       float64        `json:"hours"`
	Programs    int            `json:"programs"`
	Movies      int            `json:"movies" doc:"Different films, as far as they were recognized"`
	Matched     int            `json:"matched" doc:"Airings of films and series whose identity is known"`
	Matchable   int            `json:"matchable" doc:"Airings of films and series"`
	Categories  []Share        `json:"categories"`
	Channels    []ChannelStats `json:"channels"`
	MostAired   []Repeated     `json:"most_aired"`
	Hourly      [24]float64    `json:"hourly" doc:"Films and series by local hour of the start"`
	DaysMissing int            `json:"days_missing" doc:"Days of channels in the period without a collected schedule"`
}

func hours(ms int64) float64 { return math.Round(float64(ms)/360000) / 10 }

// Stats describes the schedules of a period.
func (s *Service) Stats(ctx context.Context, sc channels.Scope, fromText, toText, tz string) (out Television, err error) {
	loc, err := sc.ZoneOf(tz)
	if err != nil {
		return out, err
	}
	r, err := analytics.ParseRange(fromText, toText, loc, s.now(), 7)
	if err != nil {
		return out, apperr.New(apperr.CodeInvalid, "%s", err)
	}
	out = Television{From: r.From.UTC(), To: r.To.UTC(), Timezone: loc.String(), Categories: []Share{}, Channels: []ChannelStats{}, MostAired: []Repeated{}}
	var w sqlq.Where
	sc.Filter(&w, "a.channel_id", "a.start_at")
	w.Add("a.status = 'scheduled' AND a.start_at >= ? AND a.start_at < ?", r.From.UnixMilli(), r.To.UnixMilli())

	type cell struct {
		channel, category string
		n                 int
		ms                int64
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT a.channel_id, a.category, count(*), sum(a.end_at - a.start_at) FROM airings a`+w.SQL()+` GROUP BY 1, 2`, w.Args...)
	cells, err := store.Collect(rows, err, func(r *sql.Rows) (c cell, err error) { return c, r.Scan(&c.channel, &c.category, &c.n, &c.ms) })
	if err != nil {
		return out, err
	}
	if err := s.st.Read().QueryRowContext(ctx, `SELECT count(*), coalesce(sum(a.end_at - a.start_at), 0) / 360000 / 10.0, count(DISTINCT a.listing_id), count(DISTINCT CASE WHEN a.category = 'movie' THEN coalesce(a.media_id, -a.listing_id) END),
		coalesce(sum(a.media_id IS NOT NULL AND a.category IN ('movie', 'series')), 0), coalesce(sum(a.category IN ('movie', 'series')), 0) FROM airings a`+w.SQL(), w.Args...).
		Scan(&out.Airings, &out.Hours, &out.Programs, &out.Movies, &out.Matched, &out.Matchable); err != nil {
		return out, err
	}
	total, byChannel, sums := map[string]*Share{}, map[string][]Share{}, map[string]int64{}
	for _, c := range cells {
		if total[c.category] == nil {
			total[c.category] = &Share{Category: c.category}
		}
		total[c.category].Airings += c.n
		sums[c.category] += c.ms
		byChannel[c.channel] = append(byChannel[c.channel], Share{c.category, c.n, hours(c.ms)})
	}
	most := func(a, b Share) int {
		return cmp.Or(cmp.Compare(b.Hours, a.Hours), cmp.Compare(a.Category, b.Category))
	}
	for k, v := range total {
		v.Hours = hours(sums[k])
		out.Categories = append(out.Categories, *v)
	}
	slices.SortFunc(out.Categories, most)

	list, err := s.channels.List(ctx, channels.Query{Type: channels.Television})
	if err != nil {
		return out, err
	}
	for _, c := range list {
		shares := byChannel[c.ID]
		if len(shares) == 0 {
			continue
		}
		slices.SortFunc(shares, most)
		cs := ChannelStats{Channel: c.Ref(), Shares: shares}
		for _, sh := range shares {
			cs.Airings += sh.Airings
			cs.Hours += sh.Hours
		}
		cs.Hours = math.Round(cs.Hours*10) / 10
		if err := s.st.Read().QueryRowContext(ctx, `SELECT count(DISTINCT listing_id), (SELECT count(*) FROM schedule_revisions WHERE channel_id = ?1 AND detected_at >= ?2 AND detected_at < ?3)
			FROM airings WHERE channel_id = ?1 AND status = 'scheduled' AND start_at >= ?2 AND start_at < ?3`, c.ID, r.From.UnixMilli(), r.To.UnixMilli()).Scan(&cs.Programs, &cs.Changes); err != nil {
			return out, err
		}
		out.Channels = append(out.Channels, cs)
	}

	rows, err = s.st.Read().QueryContext(ctx, `SELECT x.listing_id, l.title, l.category, x.n, x.channels, x.ms, m.id, m.kind, m.title, m.year, m.poster_url FROM
		(SELECT a.listing_id, count(*) n, count(DISTINCT a.channel_id) channels, sum(a.end_at - a.start_at) ms FROM airings a`+w.SQL()+` AND a.category IN ('movie', 'series', 'documentary', 'entertainment', 'children') GROUP BY 1 ORDER BY n DESC, 1 LIMIT 25) x
		JOIN listings l ON l.id = x.listing_id LEFT JOIN media m ON m.id = l.media_id ORDER BY x.n DESC, x.listing_id`, w.Args...)
	if out.MostAired, err = store.Collect(rows, err, func(r *sql.Rows) (Repeated, error) {
		var p Repeated
		var ms int64
		var id, year sql.NullInt64
		var kind, title, poster sql.NullString
		err := r.Scan(&p.ListingID, &p.Title, &p.Category, &p.Airings, &p.Channels, &ms, &id, &kind, &title, &year, &poster)
		if p.Hours = hours(ms); id.Valid {
			p.Media = &MediaRef{ID: id.Int64, Kind: kind.String, Title: title.String, Year: int(year.Int64), PosterURL: poster.String}
		}
		return p, err
	}); err != nil {
		return out, err
	}
	if out.MostAired == nil {
		out.MostAired = []Repeated{}
	}

	rows, err = s.st.Read().QueryContext(ctx, `SELECT a.start_at FROM airings a`+w.SQL()+` AND a.category IN ('movie', 'series')`, w.Args...)
	starts, err := store.Collect(rows, err, func(r *sql.Rows) (ms int64, err error) { return ms, r.Scan(&ms) })
	if err != nil {
		return out, err
	}
	for _, ms := range starts {
		out.Hourly[time.UnixMilli(ms).In(loc).Hour()]++
	}
	var d sqlq.Where
	sqlq.In(&d, "d.channel_id", sc.IDs)
	d.Add("d.collected_at = 0 AND d.day >= ? AND d.day < ?", r.From.In(loc).Format(time.DateOnly), r.To.In(loc).Format(time.DateOnly))
	err = s.st.Read().QueryRowContext(ctx, `SELECT count(*) FROM schedule_days d`+d.SQL(), d.Args...).Scan(&out.DaysMissing)
	return out, err
}

// DayStatus is how collecting one day of a channel went.
type DayStatus struct {
	Channel     channels.Ref `json:"channel"`
	Day         string       `json:"day"`
	CollectedAt time.Time    `json:"collected_at,omitzero" doc:"Absent: never"`
	AttemptedAt time.Time    `json:"attempted_at"`
	Airings     int          `json:"airings"`
	Error       string       `json:"error,omitempty"`
}

// Coverage lists the days collected of the scope.
func (s *Service) Coverage(ctx context.Context, sc channels.Scope, from, to string) ([]DayStatus, error) {
	now := s.now()
	if from == "" {
		from = now.AddDate(0, 0, -14).Format(time.DateOnly)
	}
	if to == "" {
		to = now.AddDate(0, 0, 14).Format(time.DateOnly)
	}
	var w sqlq.Where
	sqlq.In(&w, "d.channel_id", sc.IDs)
	w.Add("d.day >= ? AND d.day <= ?", from, to)
	rows, err := s.st.Read().QueryContext(ctx, `SELECT d.day, d.collected_at, d.attempted_at, d.airings, d.error, `+channels.RefColumns+` FROM schedule_days d JOIN channels c ON c.id = d.channel_id`+w.SQL()+` ORDER BY c.name COLLATE NOCASE, d.day LIMIT 20000`, w.Args...)
	return store.Collect(rows, err, func(r *sql.Rows) (DayStatus, error) {
		var d DayStatus
		var collected, attempted int64
		err := r.Scan(append([]any{&d.Day, &collected, &attempted, &d.Airings, &d.Error}, d.Channel.Scan()...)...)
		if collected > 0 {
			d.CollectedAt = sqlitedb.FromMillis(collected)
		}
		d.AttemptedAt = sqlitedb.FromMillis(attempted)
		return d, err
	})
}

const maxExport = 1_000_000

// exportPage is how many rows a download reads at a time. A page is read whole
// before any of it is written, so that no database reader waits for the client.
const exportPage = 1000

func (s *Service) export(ctx context.Context, out io.Writer, sc channels.Scope, q Query, format string) error {
	table := csv.NewWriter(out)
	enc := json.NewEncoder(out)
	open := "["
	if format == "csv" {
		if err := table.Write([]string{"id", "channel", "start_at", "end_at", "title", "category", "year", "season", "episode", "removed", "media_id", "media_title"}); err != nil {
			return err
		}
	}
	q.paged = true
	// The cursor starts before the first row that the period allows.
	at, id := int64(math.MinInt64), int64(math.MinInt64)
	if !q.From.IsZero() {
		at = q.From.Add(-24 * time.Hour).UnixMilli()
	}
	var page []Airing
	for n := 0; n < maxExport; n++ {
		// A write may have waited for the client. The page read before it must
		// not go out after the session or token has ended.
		if err := ctx.Err(); err != nil {
			return err
		}
		i := n % exportPage
		if i == 0 {
			w := q.where(sc)
			w.Add("(a.start_at, a.id) > (?, ?)", at, id)
			rows, err := s.st.Read().QueryContext(ctx, `SELECT `+airingColumns+exportFrom+w.SQL()+` ORDER BY a.start_at, a.id LIMIT ?`, w.With(exportPage)...)
			if page, err = store.Collect(rows, err, func(r *sql.Rows) (Airing, error) { return scanAiring(r.Scan) }); err != nil {
				return err
			}
		}
		if i >= len(page) {
			break
		}
		a := page[i]
		at, id = a.StartAt.UnixMilli(), a.ID
		if format == "json" {
			if _, err := io.WriteString(out, open); err != nil {
				return err
			}
			if open = ","; enc.Encode(a) != nil {
				return io.ErrShortWrite
			}
			continue
		}
		number := func(n *int) string {
			if n == nil {
				return ""
			}
			return strconv.Itoa(*n)
		}
		id, title := "", ""
		if a.Media != nil {
			id, title = strconv.FormatInt(a.Media.ID, 10), a.Media.Title
		}
		if err := table.Write([]string{strconv.FormatInt(a.ID, 10), a.Channel.Slug, a.StartAt.Format(time.RFC3339), a.EndAt.Format(time.RFC3339), Cell(a.Title), a.Category, strconv.Itoa(a.Year),
			number(a.Season), number(a.Episode), strconv.FormatBool(a.Removed), id, Cell(title)}); err != nil {
			return err
		}
	}
	if format == "json" {
		if open == "[" {
			if _, err := io.WriteString(out, "["); err != nil {
				return err
			}
		}
		_, err := io.WriteString(out, "]\n")
		return err
	}
	table.Flush()
	return table.Error()
}

// Cell keeps a spreadsheet from running a title as a formula.
func Cell(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
		return "'" + s
	}
	return s
}
