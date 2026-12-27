package radio

import (
	"context"
	"database/sql"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// ArtistRef names an artist.
type ArtistRef struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// TrackRef names a track.
type TrackRef struct {
	ID         int64      `json:"id"`
	Title      string     `json:"title"`
	Kind       string     `json:"kind" enum:"music,segment" doc:"segment: a jingle, show or break, not counted as music"`
	Artist     *ArtistRef `json:"artist,omitempty"`
	Album      string     `json:"album,omitempty"`
	ArtworkURL string     `json:"artwork_url,omitempty"`
}

// ProgramRef names a radio programme.
type ProgramRef struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Presenter string `json:"presenter,omitempty"`
}

// Playback is one playing of a track.
type Playback struct {
	ID              int64        `json:"id"`
	Channel         channels.Ref `json:"channel"`
	Track           TrackRef     `json:"track"`
	Program         *ProgramRef  `json:"program,omitempty"`
	StartedAt       time.Time    `json:"started_at" doc:"The station's start when it gave one; otherwise when it was first seen"`
	StartReported   bool         `json:"start_reported" doc:"Whether the start is the station's own"`
	FirstObservedAt time.Time    `json:"first_observed_at"`
	LastObservedAt  time.Time    `json:"last_observed_at" doc:"Still on air then; when it ended is not known exactly"`
	Observations    int          `json:"observations"`
	Uncertain       bool         `json:"uncertain" doc:"Seen first after a gap: it can be the rest of an earlier playback"`
	Reason          string       `json:"reason" enum:"upstream_event,observed_transition,initial_observation,continuity_gap"`
	ProviderUID     string       `json:"provider_uid,omitempty"`
}

const trackColumns = `t.id, t.title, t.kind, a.id, a.name, coalesce(m.album, ''), coalesce(m.artwork_url, '')`

const trackJoins = ` LEFT JOIN artists a ON a.id = t.artist_id LEFT JOIN music_matches m ON m.owner_kind = 'track' AND m.owner_id = t.id AND m.status IN ('automatic', 'manual')`

type trackScan struct {
	ref    *TrackRef
	artist sql.NullInt64
	name   sql.NullString
}

func (t *trackScan) dest() []any {
	return []any{&t.ref.ID, &t.ref.Title, &t.ref.Kind, &t.artist, &t.name, &t.ref.Album, &t.ref.ArtworkURL}
}

func (t *trackScan) done() {
	if t.artist.Valid {
		t.ref.Artist = &ArtistRef{ID: t.artist.Int64, Name: t.name.String}
	}
}

const playbackColumns = `p.id, p.start_at, p.start_authoritative, p.first_observed_at, p.last_observed_at, p.observation_count, p.uncertain, p.reason, coalesce(p.upstream_uid, ''),
	r.id, r.name, r.presenter, ` + channels.RefColumns + `, ` + trackColumns

// CROSS JOIN keeps SQLite from starting with the tracks: it would sort the
// whole history to show one page of it.
const playbackFrom = ` FROM playbacks p` + playbackJoins

const playbackJoins = ` CROSS JOIN channels c ON c.id = p.channel_id CROSS JOIN tracks t ON t.id = p.track_id LEFT JOIN radio_programs r ON r.id = p.program_id` + trackJoins

// exportFrom names the index: every page of a download starts where the last
// one ended and needs no sorting, whatever the filters.
const exportFrom = ` FROM playbacks p INDEXED BY playbacks_start` + playbackJoins

func scanPlayback(row func(...any) error) (Playback, error) {
	var p Playback
	var start, first, last int64
	var programID sql.NullInt64
	var program, presenter sql.NullString
	t := trackScan{ref: &p.Track}
	dest := append([]any{&p.ID, &start, &p.StartReported, &first, &last, &p.Observations, &p.Uncertain, &p.Reason, &p.ProviderUID, &programID, &program, &presenter}, p.Channel.Scan()...)
	if err := row(append(dest, t.dest()...)...); err != nil {
		return p, err
	}
	t.done()
	p.StartedAt, p.FirstObservedAt, p.LastObservedAt = sqlitedb.FromMillis(start), sqlitedb.FromMillis(first), sqlitedb.FromMillis(last)
	if programID.Valid {
		p.Program = &ProgramRef{ID: programID.Int64, Name: program.String, Presenter: presenter.String}
	}
	return p, nil
}

func (s *Service) playbacks(ctx context.Context, w *sqlq.Where, tail string, args ...any) ([]Playback, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+playbackColumns+playbackFrom+w.SQL()+tail, w.With(args...)...)
	return store.Collect(rows, err, func(r *sql.Rows) (Playback, error) { return scanPlayback(r.Scan) })
}

// PlaybackQuery selects playbacks.
type PlaybackQuery struct {
	From, To                     time.Time // zero: open
	TrackID, ArtistID, ProgramID int64
	Search                       string
	Segments                     bool // also what is not music
	Oldest                       bool // oldest first
	paged                        bool // read by a cursor, which bounds the start
}

func (q PlaybackQuery) where(sc channels.Scope) *sqlq.Where {
	var w sqlq.Where
	start := "p.start_at"
	if q.paged {
		start = "+p.start_at" // or the index starts here on every page
	}
	sc.Filter(&w, "p.channel_id", start)
	if !q.From.IsZero() {
		w.Add(start+" >= ?", q.From.UnixMilli())
	}
	if !q.To.IsZero() {
		w.Add("p.start_at < ?", q.To.UnixMilli())
	}
	if q.TrackID != 0 {
		w.Add("p.track_id = ?", q.TrackID)
	}
	if q.ArtistID != 0 {
		w.Add("p.track_id IN (SELECT id FROM tracks WHERE artist_id = ?)", q.ArtistID)
	}
	if q.ProgramID != 0 {
		w.Add("p.program_id = ?", q.ProgramID)
	}
	if !q.Segments {
		w.Add("t.kind = 'music'")
	}
	if key := normalize.Search(q.Search); key != "" {
		var found sqlq.Where
		found.Words("search_key", key)
		w.Add("p.track_id IN (SELECT id FROM tracks"+found.SQL()+")", found.Args...)
	}
	return &w
}

// Playbacks returns a page of playbacks, newest first unless asked otherwise.
func (s *Service) Playbacks(ctx context.Context, sc channels.Scope, q PlaybackQuery, page humakit.PageParams) (humakit.Page[Playback], error) {
	none := humakit.Page[Playback]{Items: []Playback{}}
	w := q.where(sc)
	key, id, err := page.After()
	if err != nil {
		return none, err
	}
	order, compare := " DESC", "<"
	if q.Oldest {
		order, compare = " ASC", ">"
	}
	if key != "" {
		at, err1 := strconv.ParseInt(key, 10, 64)
		n, err2 := strconv.ParseInt(id, 10, 64)
		if err1 != nil || err2 != nil {
			return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
		}
		w.Add("(p.start_at, p.id) "+compare+" (?, ?)", at, n)
	}
	size := page.Size()
	items, err := s.playbacks(ctx, w, ` ORDER BY p.start_at`+order+`, p.id`+order+` LIMIT ?`, size+1)
	if err != nil {
		return none, err
	}
	return humakit.Paginate(items, size, func(p Playback) (string, string) {
		return strconv.FormatInt(p.StartedAt.UnixMilli(), 10), strconv.FormatInt(p.ID, 10)
	}), nil
}

// Playback returns one playback.
func (s *Service) Playback(ctx context.Context, sc channels.Scope, id int64) (Playback, error) {
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Add("p.id = ?", id)
	return one(s.playbacks(ctx, &w, ""))
}

func one[T any](list []T, err error) (v T, _ error) {
	if err == nil && len(list) == 0 {
		err = apperr.New(apperr.CodeNotFound, "nothing has this ID")
	}
	if err != nil {
		return v, err
	}
	return list[0], nil
}

// Freshness says how far to trust what a channel shows now.
type Freshness struct {
	Status        string    `json:"status" enum:"off,waiting,current,stale,failing"`
	LastSuccessAt time.Time `json:"last_success_at,omitzero"`
	NextAt        time.Time `json:"next_at,omitzero"`
	Error         string    `json:"error,omitempty"`
}

// NowPlaying is what a station plays.
type NowPlaying struct {
	Channel   channels.Ref `json:"channel"`
	Current   *Playback    `json:"current,omitempty" doc:"Absent: nothing is known. The latest known item; look at freshness before saying it is on air now"`
	Previous  *Playback    `json:"previous,omitempty"`
	Freshness Freshness    `json:"freshness"`
}

// Now returns what the stations of the scope play.
func (s *Service) Now(ctx context.Context, sc channels.Scope) ([]NowPlaying, error) {
	list, err := s.channels.List(ctx, channels.Query{Type: channels.Radio})
	if err != nil {
		return nil, err
	}
	out := []NowPlaying{}
	for _, c := range list {
		// Everything that is on, or exactly what was asked for.
		if !sc.Allows(c.ID, s.now()) || len(sc.Channels) == 0 && !c.Enabled {
			continue
		}
		n := NowPlaying{Channel: c.Ref(), Freshness: Freshness{Status: c.State.Status, LastSuccessAt: c.State.LastSuccessAt, NextAt: c.State.NextAt, Error: c.State.LastError}}
		var w sqlq.Where
		w.Add("p.channel_id = ?", c.ID)
		two, err := s.playbacks(ctx, &w, ` ORDER BY p.start_at DESC, p.id DESC LIMIT 2`)
		if err != nil {
			return nil, err
		}
		if len(two) > 0 {
			n.Current = &two[0]
		}
		if len(two) > 1 {
			n.Previous = &two[1]
		}
		out = append(out, n)
	}
	return out, nil
}

// AtTime is what a station played at a moment.
type AtTime struct {
	Channel  channels.Ref `json:"channel"`
	At       time.Time    `json:"at"`
	Match    *Playback    `json:"match,omitempty" doc:"Absent: nothing is known. What was on air, as far as known"`
	Previous *Playback    `json:"previous,omitempty"`
	Next     *Playback    `json:"next,omitempty"`
	// Certainty says why Match is or is not to be trusted.
	Certainty string `json:"certainty" enum:"observed,likely,unknown" doc:"observed: seen on air around then; likely: the latest to start before then; unknown: nothing was collected then"`
	Gap       *Gap   `json:"gap,omitempty" doc:"The pause in collection this moment is in"`
}

// At finds what a station played at a moment, and what came before and after.
func (s *Service) At(ctx context.Context, sc channels.Scope, at time.Time) (AtTime, error) {
	out := AtTime{At: at.UTC(), Certainty: "unknown"}
	if len(sc.Channels) != 1 {
		return out, apperr.New(apperr.CodeInvalid, "name exactly one channel")
	}
	c := sc.Channels[0]
	if out.Channel = c.Ref(); at.Before(sc.Since) {
		return out, apperr.New(apperr.CodeNotFound, "this token reads only the latest history")
	}
	var before, after sqlq.Where
	sc.Filter(&before, "p.channel_id", "p.start_at")
	before.Add("p.start_at <= ?", at.UnixMilli())
	past, err := s.playbacks(ctx, &before, ` ORDER BY p.start_at DESC, p.id DESC LIMIT 2`)
	if err != nil {
		return out, err
	}
	after.Add("p.channel_id = ?", c.ID)
	after.Add("p.start_at > ?", at.UnixMilli())
	later, err := s.playbacks(ctx, &after, ` ORDER BY p.start_at, p.id LIMIT 1`)
	if err != nil {
		return out, err
	}
	if len(later) > 0 {
		out.Next = &later[0]
	}
	gaps, err := s.gaps(ctx, c.ID, at, at.Add(time.Millisecond))
	if err != nil {
		return out, err
	}
	if len(gaps) > 0 {
		out.Gap = &gaps[0]
	}
	if len(past) == 0 {
		return out, nil
	}
	// Beyond the end of the collected time nothing is known.
	known := !at.After(past[0].LastObservedAt.Add(channels.StaleAfter(channels.Radio))) || out.Next != nil
	if out.Gap != nil || !known {
		out.Previous = &past[0]
		return out, nil
	}
	out.Match, out.Certainty = &past[0], "likely"
	if !at.After(past[0].LastObservedAt) {
		out.Certainty = "observed"
	}
	if len(past) > 1 {
		out.Previous = &past[1]
	}
	return out, nil
}

// Gap is a time without successful collection.
type Gap struct {
	From   time.Time `json:"from"`
	To     time.Time `json:"to"`
	Reason string    `json:"reason" enum:"provider_outage,collector_down,imported" doc:"imported: found in imported history, cause not known"`
}

func (s *Service) gaps(ctx context.Context, channelID string, from, to time.Time) ([]Gap, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT from_at, to_at, reason FROM collection_gaps WHERE channel_id = ? AND to_at > ? AND from_at < ? ORDER BY from_at`, channelID, from.UnixMilli(), to.UnixMilli())
	return store.Collect(rows, err, func(r *sql.Rows) (g Gap, err error) {
		var a, b int64
		err = r.Scan(&a, &b, &g.Reason)
		g.From, g.To = sqlitedb.FromMillis(a), sqlitedb.FromMillis(b)
		return g, err
	})
}

// Track is a track with how often it was played.
type Track struct {
	TrackRef
	Plays       int       `json:"plays"`
	FirstPlayAt time.Time `json:"first_play_at,omitzero"`
	LastPlayAt  time.Time `json:"last_play_at,omitzero"`
}

// CatalogQuery selects tracks or artists.
type CatalogQuery struct {
	Search   string
	ArtistID int64
	Segments bool
	Sort     string // recent, plays, name or first
}

// offset is a cursor for lists ordered by a count that changes: a position.
func offset(page humakit.PageParams) (int, error) {
	key, _, err := page.After()
	if err != nil || key == "" {
		return 0, err
	}
	n, err := strconv.Atoi(key)
	if err != nil || n < 0 {
		return 0, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
	}
	return n, nil
}

func pageOf[T any](items []T, start, size int) humakit.Page[T] {
	return humakit.Paginate(items, size, func(T) (string, string) { return strconv.Itoa(start + size), "-" })
}

// Tracks returns a page of tracks played in the scope.
func (s *Service) Tracks(ctx context.Context, sc channels.Scope, q CatalogQuery, page humakit.PageParams) (humakit.Page[Track], error) {
	start, err := offset(page)
	if err != nil {
		return humakit.Page[Track]{Items: []Track{}}, err
	}
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Words("t.search_key", normalize.Search(q.Search))
	if q.ArtistID != 0 {
		w.Add("t.artist_id = ?", q.ArtistID)
	}
	if !q.Segments {
		w.Add("t.kind = 'music'")
	}
	order := map[string]string{"plays": "n DESC, last DESC", "name": "t.title_key", "first": "first DESC"}[q.Sort]
	if order == "" {
		order = "last DESC"
	}
	size := page.Size()
	items, err := s.tracks(ctx, &w, ` ORDER BY `+order+`, t.id LIMIT ? OFFSET ?`, size+1, start)
	return pageOf(items, start, size), err
}

func (s *Service) tracks(ctx context.Context, w *sqlq.Where, tail string, args ...any) ([]Track, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+trackColumns+`, n, first, last
		FROM (SELECT p.track_id, count(*) n, min(p.start_at) first, max(p.start_at) last FROM playbacks p JOIN tracks t ON t.id = p.track_id`+w.SQL()+
		` GROUP BY p.track_id) x JOIN tracks t ON t.id = x.track_id`+trackJoins+tail, w.With(args...)...)
	return store.Collect(rows, err, func(r *sql.Rows) (Track, error) {
		var t Track
		var first, last int64
		ts := trackScan{ref: &t.TrackRef}
		err := r.Scan(append(ts.dest(), &t.Plays, &first, &last)...)
		ts.done()
		t.FirstPlayAt, t.LastPlayAt = sqlitedb.FromMillis(first), sqlitedb.FromMillis(last)
		return t, err
	})
}

// Track returns one track played in the scope.
func (s *Service) Track(ctx context.Context, sc channels.Scope, id int64) (Track, error) {
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Add("p.track_id = ?", id)
	return one(s.tracks(ctx, &w, ""))
}

// Artist is an artist with how often they were played.
type Artist struct {
	ArtistRef
	Plays       int       `json:"plays"`
	Tracks      int       `json:"tracks" doc:"Different tracks"`
	FirstPlayAt time.Time `json:"first_play_at,omitzero"`
	LastPlayAt  time.Time `json:"last_play_at,omitzero"`
	Country     string    `json:"country,omitempty"`
}

func (s *Service) artists(ctx context.Context, w *sqlq.Where, tail string, args ...any) ([]Artist, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT a.id, a.name, coalesce(m.country, ''), n, tracks, first, last
		FROM (SELECT t.artist_id, count(*) n, count(DISTINCT t.id) tracks, min(p.start_at) first, max(p.start_at) last FROM playbacks p JOIN tracks t ON t.id = p.track_id`+w.SQL()+
		` GROUP BY t.artist_id) x JOIN artists a ON a.id = x.artist_id LEFT JOIN music_matches m ON m.owner_kind = 'artist' AND m.owner_id = a.id AND m.status IN ('automatic', 'manual')`+tail, w.With(args...)...)
	return store.Collect(rows, err, func(r *sql.Rows) (Artist, error) {
		var a Artist
		var first, last int64
		err := r.Scan(&a.ID, &a.Name, &a.Country, &a.Plays, &a.Tracks, &first, &last)
		a.FirstPlayAt, a.LastPlayAt = sqlitedb.FromMillis(first), sqlitedb.FromMillis(last)
		return a, err
	})
}

// Artists returns a page of artists played in the scope.
func (s *Service) Artists(ctx context.Context, sc channels.Scope, q CatalogQuery, page humakit.PageParams) (humakit.Page[Artist], error) {
	start, err := offset(page)
	if err != nil {
		return humakit.Page[Artist]{Items: []Artist{}}, err
	}
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Add("t.artist_id IS NOT NULL")
	if q.Search != "" {
		var words sqlq.Where
		words.Words("search_key", normalize.Search(q.Search))
		w.Add("t.artist_id IN (SELECT id FROM artists"+words.SQL()+")", words.Args...)
	}
	order := map[string]string{"plays": "n DESC, last DESC", "name": "a.name_key", "first": "first DESC"}[q.Sort]
	if order == "" {
		order = "last DESC"
	}
	size := page.Size()
	items, err := s.artists(ctx, &w, ` ORDER BY `+order+`, a.id LIMIT ? OFFSET ?`, size+1, start)
	return pageOf(items, start, size), err
}

// Artist returns one artist played in the scope.
func (s *Service) Artist(ctx context.Context, sc channels.Scope, id int64) (Artist, error) {
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Add("t.artist_id = ?", id)
	return one(s.artists(ctx, &w, ""))
}

// Program is a show on a station.
type Program struct {
	ProgramRef
	Channel  channels.Ref `json:"channel"`
	URL      string       `json:"url,omitempty"`
	Weekdays []int        `json:"weekdays" doc:"Announced days, 1 is Monday"`
	Starts   string       `json:"starts,omitempty" doc:"Announced local time, HH:MM"`
	Ends     string       `json:"ends,omitempty"`
	FirstAt  time.Time    `json:"first_at"`
	LastAt   time.Time    `json:"last_at"`
	Plays    int          `json:"plays" doc:"Music played during it"`
	Tracks   int          `json:"tracks" doc:"Different tracks"`
}

// Programs lists the shows of the scope, the latest on air first. id 0 is
// all of them.
func (s *Service) Programs(ctx context.Context, sc channels.Scope, id int64) ([]Program, error) {
	var w sqlq.Where
	sc.Filter(&w, "r.channel_id", "r.last_at")
	if id != 0 {
		w.Add("r.id = ?", id)
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT r.id, r.name, r.presenter, r.url, r.weekdays, r.starts, r.ends, r.first_at, r.last_at,
		(SELECT count(*) FROM playbacks p JOIN tracks t ON t.id = p.track_id WHERE p.program_id = r.id AND t.kind = 'music'),
		(SELECT count(DISTINCT p.track_id) FROM playbacks p JOIN tracks t ON t.id = p.track_id WHERE p.program_id = r.id AND t.kind = 'music'), `+channels.RefColumns+`
		FROM radio_programs r JOIN channels c ON c.id = r.channel_id`+w.SQL()+` ORDER BY r.last_at DESC, r.id LIMIT 500`, w.Args...)
	return store.Collect(rows, err, func(r *sql.Rows) (Program, error) {
		var p Program
		var days string
		var first, last int64
		err := r.Scan(append([]any{&p.ID, &p.Name, &p.Presenter, &p.URL, &days, &p.Starts, &p.Ends, &first, &last, &p.Plays, &p.Tracks}, p.Channel.Scan()...)...)
		p.Weekdays, p.FirstAt, p.LastAt = sqlq.List[int](days), sqlitedb.FromMillis(first), sqlitedb.FromMillis(last)
		return p, err
	})
}
