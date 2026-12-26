package radio

import (
	"cmp"
	"context"
	"database/sql"
	"math"
	"slices"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/analytics"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Statistics count music. A playback belongs to the period it started in;
// the first moment of a period is part of it, the last is not. Days and hours
// are those of a time zone, never of UTC.

// StatsQuery selects what a statistic is about.
type StatsQuery struct {
	From, To  string // RFC 3339 or a local date
	Timezone  string
	TrackID   int64
	ArtistID  int64
	ProgramID int64
}

// Period is the time a statistic covers.
type Period struct {
	From     time.Time `json:"from"`
	To       time.Time `json:"to" doc:"Not included"`
	Timezone string    `json:"timezone"`
}

// Coverage says how much of a period was collected.
type Coverage struct {
	Since      *time.Time `json:"since" nullable:"true" doc:"When collection began"`
	Gaps       []Gap      `json:"gaps" doc:"Pauses in the period, when it is about one channel"`
	GapSeconds int64      `json:"gap_seconds" doc:"Of all channels together"`
	Percent    float64    `json:"percent" doc:"Part of the elapsed period that was collected"`
	Complete   bool       `json:"complete"`
}

type window struct {
	scope   channels.Scope
	q       StatsQuery
	r       analytics.Range
	loc     *time.Location
	since   *time.Time // start of collection
	elapsed analytics.Range
	before  analytics.Range
	compare bool
}

// defaultDays is the period when none is given.
const defaultDays = 7

func (s *Service) window(ctx context.Context, sc channels.Scope, q StatsQuery) (window, error) {
	w := window{scope: sc, q: q}
	var err error
	if w.loc, err = sc.ZoneOf(q.Timezone); err != nil {
		return w, err
	}
	now := s.now()
	if w.r, err = analytics.ParseRange(q.From, q.To, w.loc, now, defaultDays); err != nil {
		return w, apperr.New(apperr.CodeInvalid, "%s", err)
	}
	if w.r.From.Before(sc.Since) {
		w.r.From = sc.Since
		if !w.r.From.Before(w.r.To) {
			return w, apperr.New(apperr.CodeNotFound, "this token reads only the latest history")
		}
	}
	var where sqlq.Where
	sqlq.In(&where, "s.channel_id", sc.IDs)
	where.Add("s.first_success_at > 0")
	var first sql.NullInt64
	// With several channels, only the time all of them were collected can be
	// compared.
	if err := s.st.Read().QueryRowContext(ctx, `SELECT max(s.first_success_at) FROM channel_state s JOIN channels c ON c.id = s.channel_id AND c.type = 'radio'`+where.SQL(), where.Args...).Scan(&first); err != nil {
		return w, err
	}
	if first.Valid {
		t := sqlitedb.FromMillis(first.Int64)
		w.since = &t
	}
	var ok bool
	if w.elapsed, w.before, ok = analytics.Periods(w.r, now); ok {
		w.compare = analytics.Covered(w.before.From, w.since) && !w.before.From.Before(sc.Since)
	}
	return w, nil
}

func (w window) period() Period {
	return Period{From: w.r.From.UTC(), To: w.r.To.UTC(), Timezone: w.loc.String()}
}

func (w window) where(r analytics.Range) *sqlq.Where {
	var c sqlq.Where
	w.scope.Filter(&c, "p.channel_id", "p.start_at")
	c.Add("p.start_at >= ? AND p.start_at < ?", r.From.UnixMilli(), r.To.UnixMilli())
	c.Add("t.kind = 'music'")
	if w.q.TrackID != 0 {
		c.Add("p.track_id = ?", w.q.TrackID)
	}
	if w.q.ArtistID != 0 {
		c.Add("t.artist_id = ?", w.q.ArtistID)
	}
	if w.q.ProgramID != 0 {
		c.Add("p.program_id = ?", w.q.ProgramID)
	}
	return &c
}

const plays = ` FROM playbacks p JOIN tracks t ON t.id = p.track_id`

// Totals are counts of a period.
type Totals struct {
	Plays     int `json:"plays"`
	Uncertain int `json:"uncertain_plays" doc:"Part of plays; seen first after a gap"`
	Tracks    int `json:"tracks" doc:"Different tracks"`
	Artists   int `json:"artists" doc:"Different artists"`
}

func (s *Service) totals(ctx context.Context, w *sqlq.Where) (t Totals, err error) {
	err = s.st.Read().QueryRowContext(ctx, `SELECT count(*), coalesce(sum(p.uncertain), 0), count(DISTINCT p.track_id), count(DISTINCT t.artist_id)`+plays+w.SQL(), w.Args...).
		Scan(&t.Plays, &t.Uncertain, &t.Tracks, &t.Artists)
	return t, err
}

// Summary describes a period.
type Summary struct {
	Period
	Totals
	PreviousFrom time.Time        `json:"previous_from,omitzero" doc:"Start of the equally long time before, that change compares with"`
	Change       analytics.Change `json:"change"`
	NewTracks    int              `json:"new_tracks" doc:"Tracks never played before the period"`
	FirstPlayAt  time.Time        `json:"first_play_at,omitzero"`
	LastPlayAt   time.Time        `json:"last_play_at,omitzero"`
	Coverage     Coverage         `json:"coverage"`
}

// Summary counts a period and compares it with the one before.
func (s *Service) Summary(ctx context.Context, sc channels.Scope, q StatsQuery) (out Summary, err error) {
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return out, err
	}
	out.Period = w.period()
	cond := w.where(w.r)
	if out.Totals, err = s.totals(ctx, cond); err != nil {
		return out, err
	}
	var first, last sql.NullInt64
	if err := s.st.Read().QueryRowContext(ctx, `SELECT min(p.start_at), max(p.start_at)`+plays+cond.SQL(), cond.Args...).Scan(&first, &last); err != nil {
		return out, err
	}
	if first.Valid {
		out.FirstPlayAt, out.LastPlayAt = sqlitedb.FromMillis(first.Int64), sqlitedb.FromMillis(last.Int64)
	}
	var channel sqlq.Where
	sc.Filter(&channel, "o.channel_id", "o.start_at")
	channel.Add("o.track_id = p.track_id AND o.start_at < ?", w.r.From.UnixMilli())
	if err := s.st.Read().QueryRowContext(ctx, `SELECT count(DISTINCT p.track_id)`+plays+cond.SQL()+` AND NOT EXISTS (SELECT 1 FROM playbacks o`+channel.SQL()+`)`,
		cond.With(channel.Args...)...).Scan(&out.NewTracks); err != nil {
		return out, err
	}
	previous := 0
	if w.compare {
		before, err := s.totals(ctx, w.where(w.before))
		if err != nil {
			return out, err
		}
		previous, out.PreviousFrom = before.Plays, w.before.From.UTC()
	}
	out.Change = analytics.Compare(out.Plays, previous, w.compare)
	out.Coverage, err = s.coverage(ctx, w)
	return out, err
}

// coverage is the average over the channels of the scope that were ever
// collected.
func (s *Service) coverage(ctx context.Context, w window) (Coverage, error) {
	c := Coverage{Since: w.since, Gaps: []Gap{}}
	total := w.elapsed.Duration()
	if w.since == nil || total <= 0 {
		return c, nil
	}
	var where sqlq.Where
	sqlq.In(&where, "s.channel_id", w.scope.IDs)
	where.Add("s.first_success_at > 0")
	rows, err := s.st.Read().QueryContext(ctx, `SELECT s.channel_id, s.first_success_at FROM channel_state s JOIN channels c ON c.id = s.channel_id AND c.type = 'radio'`+where.SQL(), where.Args...)
	type channel struct {
		id    string
		since int64
	}
	list, err := store.Collect(rows, err, func(r *sql.Rows) (ch channel, err error) { return ch, r.Scan(&ch.id, &ch.since) })
	if err != nil {
		return c, err
	}
	var missing time.Duration
	for _, ch := range list {
		if since := sqlitedb.FromMillis(ch.since); since.After(w.elapsed.From) {
			missing += min(since.Sub(w.elapsed.From), total)
		}
		gaps, err := s.gaps(ctx, ch.id, w.elapsed.From, w.elapsed.To)
		if err != nil {
			return c, err
		}
		if len(list) == 1 && gaps != nil {
			c.Gaps = gaps
		}
		for _, g := range gaps {
			from, to := g.From, g.To
			if from.Before(w.elapsed.From) {
				from = w.elapsed.From
			}
			if to.After(w.elapsed.To) {
				to = w.elapsed.To
			}
			c.GapSeconds += int64(to.Sub(from).Seconds())
		}
	}
	missing += time.Duration(c.GapSeconds) * time.Second
	c.Percent = math.Round(max(0, 1-float64(missing)/(float64(total)*float64(len(list))))*1000) / 10
	c.Complete = missing == 0
	return c, nil
}

// Ranked is an entry of a top list.
type Ranked struct {
	Rank         int              `json:"rank"`
	Track        *TrackRef        `json:"track,omitempty"`
	Artist       *ArtistRef       `json:"artist,omitempty"`
	Program      *ProgramRef      `json:"program,omitempty"`
	Plays        int              `json:"plays"`
	Uncertain    int              `json:"uncertain_plays"`
	Tracks       int              `json:"tracks" doc:"Different tracks"`
	Share        float64          `json:"share" doc:"Percent of all plays of the period"`
	Change       analytics.Change `json:"change"`
	PreviousRank int              `json:"previous_rank,omitempty" doc:"Absent: not among those played before, or no comparison is possible"`
}

// Top is a top list.
type Top struct {
	Period
	By    string   `json:"by" enum:"track,artist,program"`
	Total int      `json:"total" doc:"All plays of the period"`
	Items []Ranked `json:"items"`
}

type counted struct {
	id                       int64
	plays, uncertain, tracks int
}

func (s *Service) counts(ctx context.Context, w *sqlq.Where, column string) ([]counted, error) {
	w.Add(column + " IS NOT NULL")
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+column+`, count(*) n, sum(p.uncertain), count(DISTINCT p.track_id)`+plays+w.SQL()+` GROUP BY `+column+` ORDER BY n DESC, `+column, w.Args...)
	return store.Collect(rows, err, func(r *sql.Rows) (c counted, err error) {
		return c, r.Scan(&c.id, &c.plays, &c.uncertain, &c.tracks)
	})
}

// Top ranks tracks, artists or programmes by plays. Equal counts share a
// rank.
func (s *Service) Top(ctx context.Context, sc channels.Scope, q StatsQuery, by string, limit int) (Top, error) {
	out := Top{By: by, Items: []Ranked{}}
	column := map[string]string{"track": "p.track_id", "artist": "t.artist_id", "program": "p.program_id"}[by]
	if column == "" {
		return out, apperr.New(apperr.CodeInvalid, "by must be track, artist or program")
	}
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return out, err
	}
	out.Period = w.period()
	all, err := s.counts(ctx, w.where(w.r), column)
	if err != nil {
		return out, err
	}
	for _, c := range all {
		out.Total += c.plays
	}
	ranks := func(list []counted) map[int64][2]int { // rank, plays
		m, rank := map[int64][2]int{}, 0
		for i, c := range list {
			if i == 0 || c.plays != list[i-1].plays {
				rank = i + 1
			}
			m[c.id] = [2]int{rank, c.plays}
		}
		return m
	}
	now, before := ranks(all), map[int64][2]int{}
	if w.compare {
		old, err := s.counts(ctx, w.where(w.before), column)
		if err != nil {
			return out, err
		}
		before = ranks(old)
	}
	for _, c := range all[:min(limit, len(all))] {
		r := Ranked{Rank: now[c.id][0], Plays: c.plays, Uncertain: c.uncertain, Tracks: c.tracks, Share: math.Round(float64(c.plays)/float64(out.Total)*1000) / 10,
			PreviousRank: before[c.id][0], Change: analytics.Compare(c.plays, before[c.id][1], w.compare)}
		if err := s.name(ctx, &r, by, c.id); err != nil {
			return out, err
		}
		out.Items = append(out.Items, r)
	}
	return out, nil
}

func (s *Service) name(ctx context.Context, r *Ranked, by string, id int64) error {
	switch by {
	case "artist":
		r.Artist = &ArtistRef{ID: id}
		return s.st.Read().QueryRowContext(ctx, `SELECT name FROM artists WHERE id = ?`, id).Scan(&r.Artist.Name)
	case "program":
		r.Program = &ProgramRef{ID: id}
		return s.st.Read().QueryRowContext(ctx, `SELECT name, presenter FROM radio_programs WHERE id = ?`, id).Scan(&r.Program.Name, &r.Program.Presenter)
	}
	ref, err := s.trackRef(ctx, id)
	r.Track = &ref
	return err
}

func (s *Service) trackRef(ctx context.Context, id int64) (ref TrackRef, err error) {
	t := trackScan{ref: &ref}
	err = s.st.Read().QueryRowContext(ctx, `SELECT `+trackColumns+` FROM tracks t`+trackJoins+` WHERE t.id = ?`, id).Scan(t.dest()...)
	t.done()
	return ref, err
}

// maxStarts bounds the memory of statistics made here instead of in SQL. It
// is years of one station.
const maxStarts = 2_000_000

func (s *Service) starts(ctx context.Context, w window) ([]analytics.PlayTime, error) {
	c := w.where(w.r)
	rows, err := s.st.Read().QueryContext(ctx, `SELECT p.start_at, p.uncertain`+plays+c.SQL()+` ORDER BY p.start_at LIMIT ?`, c.With(maxStarts)...)
	return store.Collect(rows, err, func(r *sql.Rows) (p analytics.PlayTime, err error) {
		var at int64
		err = r.Scan(&at, &p.Uncertain)
		p.At = time.UnixMilli(at)
		return p, err
	})
}

// Airplay is a number of plays over time.
type Airplay struct {
	Period
	Bucket analytics.Bucket  `json:"bucket" enum:"hour,day,week"`
	Points []analytics.Point `json:"points"`
}

// Airplay counts plays by hour, day or week.
func (s *Service) Airplay(ctx context.Context, sc channels.Scope, q StatsQuery, bucket string) (out Airplay, err error) {
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return out, err
	}
	if out.Bucket, err = analytics.ParseBucket(bucket, w.r); err != nil {
		return out, apperr.New(apperr.CodeInvalid, "%s", err)
	}
	list, err := s.starts(ctx, w)
	out.Period, out.Points = w.period(), analytics.Series(list, w.r, out.Bucket, w.loc, s.now(), w.since)
	return out, err
}

// Distribution is when in the day and the week plays fall.
type Distribution struct {
	Period
	Hours        [24]int    `json:"hours" doc:"Plays by local hour"`
	WeekdayHours [7][24]int `json:"weekday_hours" doc:"Plays by weekday, Monday first, and local hour"`
}

// Distribution counts plays by hour of the day and weekday.
func (s *Service) Distribution(ctx context.Context, sc channels.Scope, q StatsQuery) (out Distribution, err error) {
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return out, err
	}
	list, err := s.starts(ctx, w)
	d := analytics.Distribute(list, w.loc)
	out.Period, out.Hours, out.WeekdayHours = w.period(), d.Hours, d.WeekdayHours
	return out, err
}

// Rotation says how a station repeats its music.
type Rotation struct {
	Period
	Plays            int             `json:"plays"`
	Tracks           int             `json:"tracks"`
	PlaysPerTrack    float64         `json:"plays_per_track"`
	RepeatShare      float64         `json:"repeat_share" doc:"Percent of plays that repeat a track of the period"`
	MedianRepeatMins int             `json:"median_repeat_minutes" doc:"Median time between two plays of one track; 0: nothing repeated"`
	Fastest          []RotationTrack `json:"fastest" doc:"Tracks with at least three plays, the shortest typical repeat first"`
	New              []RotationTrack `json:"new" doc:"First ever played in the period, most played first"`
	Gone             []RotationTrack `json:"gone" doc:"Played at least three times in the period before, and not in this one; empty when that time was not collected"`
	OnceOnly         int             `json:"once_only" doc:"Tracks played exactly once"`
}

// RotationTrack is a track in a rotation.
type RotationTrack struct {
	Track            TrackRef  `json:"track"`
	Plays            int       `json:"plays"`
	MedianRepeatMins int       `json:"median_repeat_minutes,omitempty"`
	ShortestMins     int       `json:"shortest_repeat_minutes,omitempty"`
	FirstPlayAt      time.Time `json:"first_play_at"`
	LastPlayAt       time.Time `json:"last_play_at"`
}

const rotationSize = 20

// Rotation analyses repeats. Repeats are counted on each channel by itself.
func (s *Service) Rotation(ctx context.Context, sc channels.Scope, q StatsQuery) (Rotation, error) {
	out := Rotation{Fastest: []RotationTrack{}, New: []RotationTrack{}, Gone: []RotationTrack{}}
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return out, err
	}
	out.Period = w.period()
	now, err := s.repeats(ctx, w.where(w.r))
	if err != nil {
		return out, err
	}
	var all []time.Duration
	list := make([]repeated, 0, len(now))
	for _, r := range now {
		out.Plays += r.plays
		if r.plays == 1 {
			out.OnceOnly++
		}
		all = append(all, r.gaps...)
		list = append(list, r)
	}
	if out.Tracks = len(now); out.Tracks > 0 {
		out.PlaysPerTrack = math.Round(float64(out.Plays)/float64(out.Tracks)*10) / 10
		out.RepeatShare = math.Round(float64(out.Plays-out.Tracks)/float64(out.Plays)*1000) / 10
	}
	out.MedianRepeatMins = minutes(median(all))

	slices.SortFunc(list, func(a, b repeated) int {
		return cmp.Or(cmp.Compare(median(a.gaps), median(b.gaps)), cmp.Compare(b.plays, a.plays), cmp.Compare(a.track, b.track))
	})
	for _, r := range list {
		if r.plays >= 3 && len(r.gaps) >= 2 && len(out.Fastest) < rotationSize {
			if err := s.addRotation(ctx, &out.Fastest, r); err != nil {
				return out, err
			}
		}
	}
	mostPlayed := func(a, b repeated) int { return cmp.Or(cmp.Compare(b.plays, a.plays), cmp.Compare(a.track, b.track)) }
	slices.SortFunc(list, mostPlayed)
	for _, r := range list {
		if len(out.New) == rotationSize {
			break
		}
		var known bool
		var c sqlq.Where
		sc.Filter(&c, "p.channel_id", "p.start_at")
		c.Add("p.track_id = ? AND p.start_at < ?", r.track, w.r.From.UnixMilli())
		if err := s.st.Read().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM playbacks p`+c.SQL()+`)`, c.Args...).Scan(&known); err != nil {
			return out, err
		}
		// Right after collection began everything is new, which says nothing.
		if !known && w.since != nil && w.since.Before(w.r.From) {
			if err := s.addRotation(ctx, &out.New, r); err != nil {
				return out, err
			}
		}
	}
	if !w.compare {
		return out, nil
	}
	before, err := s.repeats(ctx, w.where(w.before))
	if err != nil {
		return out, err
	}
	var gone []repeated
	for id, r := range before {
		if _, still := now[id]; !still && r.plays >= 3 {
			gone = append(gone, r)
		}
	}
	slices.SortFunc(gone, mostPlayed)
	for _, r := range gone[:min(len(gone), rotationSize)] {
		if err := s.addRotation(ctx, &out.Gone, r); err != nil {
			return out, err
		}
	}
	return out, nil
}

type repeated struct {
	track       int64
	plays       int
	gaps        []time.Duration
	first, last time.Time
}

func (s *Service) repeats(ctx context.Context, w *sqlq.Where) (map[int64]repeated, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT p.track_id, p.start_at, lag(p.start_at) OVER (PARTITION BY p.channel_id, p.track_id ORDER BY p.start_at)`+plays+w.SQL()+` LIMIT ?`, w.With(maxStarts)...)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()
	out := map[int64]repeated{}
	for rows.Next() {
		var id, at int64
		var prev sql.NullInt64
		if err := rows.Scan(&id, &at, &prev); err != nil {
			return nil, err
		}
		r, t := out[id], sqlitedb.FromMillis(at)
		r.track = id
		if r.plays++; prev.Valid {
			r.gaps = append(r.gaps, time.Duration(at-prev.Int64)*time.Millisecond)
		}
		if r.first.IsZero() || t.Before(r.first) {
			r.first = t
		}
		if t.After(r.last) {
			r.last = t
		}
		out[id] = r
	}
	return out, rows.Err()
}

func (s *Service) addRotation(ctx context.Context, to *[]RotationTrack, r repeated) error {
	ref, err := s.trackRef(ctx, r.track)
	t := RotationTrack{Track: ref, Plays: r.plays, MedianRepeatMins: minutes(median(r.gaps)), FirstPlayAt: r.first, LastPlayAt: r.last}
	if len(r.gaps) > 0 {
		t.ShortestMins = minutes(slices.Min(r.gaps))
	}
	*to = append(*to, t)
	return err
}

func minutes(d time.Duration) int { return int(math.Round(d.Minutes())) }

func median(d []time.Duration) time.Duration {
	if len(d) == 0 {
		return 0
	}
	d = slices.Clone(d)
	slices.Sort(d)
	if n := len(d); n%2 == 0 {
		return (d[n/2-1] + d[n/2]) / 2
	}
	return d[len(d)/2]
}

// Coverage returns how much of a period was collected.
func (s *Service) Coverage(ctx context.Context, sc channels.Scope, q StatsQuery) (Coverage, error) {
	w, err := s.window(ctx, sc, q)
	if err != nil {
		return Coverage{}, err
	}
	return s.coverage(ctx, w)
}
