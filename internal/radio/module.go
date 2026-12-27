package radio

import (
	"context"
	"database/sql"
	"encoding/csv"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/auth/rbac"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/mcpserver"

	"github.com/aurimasniekis/go-aircheck/internal/analytics"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
	"github.com/aurimasniekis/go-aircheck/internal/modules"
	"github.com/aurimasniekis/go-aircheck/internal/publish"
	"github.com/aurimasniekis/go-aircheck/internal/storage"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Module returns the feature.
func (s *Service) Module() modules.Module {
	return modules.Module{
		ID:         "radio",
		Operations: s.operations,
		Kinds:      map[string]rbac.Permission{"track": channels.HistoryRead, "artist": channels.HistoryRead, "playback": channels.HistoryRead},
		Workers:    []func(context.Context){s.Collect},
		Events: []publish.EventType{
			{Name: "track.started", Description: "A station began to play something, music or not."},
			{Name: "track.ended", Description: "A station moved on from what it played."},
			{Name: "track.discovered", Description: "A track was played for the first time on record."},
			{Name: "artist.discovered", Description: "An artist was played for the first time on record."},
		},
		Storage: []storage.Category{
			playbackStorage(s),
			storage.Table{Name: "observations", Time: "observed_at", Bytes: "length(coalesce(upstream_uid, '')) + length(coalesce(program, '')) + 60"}.
				Category(s.st, "observations", "Radio observations", "Every answer of a station. Playbacks stay when these are deleted."),
		},
	}
}

func playbackStorage(s *Service) storage.Category {
	c := storage.Table{Name: "playbacks", Time: "start_at", Bytes: "120"}.Category(s.st, "playbacks", "Playbacks", "What stations played. Kept until the history of a channel is deleted.")
	c.Due, c.Clean = nil, nil
	return c
}

// Scoped selects stations.
type Scoped struct {
	Channel []string `query:"channel" maxItems:"50" doc:"Stations by slug or ID; leave out for every one"`
}

// PeriodInput selects a time.
type PeriodInput struct {
	From string `query:"from" doc:"A local date such as 2026-12-01, or a time with its offset such as 2026-12-01T18:00:00+02:00"`
	To   string `query:"to" doc:"Not included. The same forms as from"`
	TZ   string `query:"tz" doc:"Time zone of dates and hours, such as Europe/Vilnius; default: the station's"`
}

// StatsInput selects what a statistic is about.
type StatsInput struct {
	Scoped
	PeriodInput
	TrackID   int64 `query:"track_id"`
	ArtistID  int64 `query:"artist_id"`
	ProgramID int64 `query:"program_id"`
}

func (in StatsInput) query() StatsQuery {
	return StatsQuery{From: in.From, To: in.To, Timezone: in.TZ, TrackID: in.TrackID, ArtistID: in.ArtistID, ProgramID: in.ProgramID}
}

// PlaybackInput selects playbacks.
type PlaybackInput struct {
	Scoped
	PeriodInput
	Q         string `query:"q" maxLength:"200" doc:"Words of the artist or title; accents do not matter"`
	TrackID   int64  `query:"track_id"`
	ArtistID  int64  `query:"artist_id"`
	ProgramID int64  `query:"program_id"`
	Segments  bool   `query:"include_segments" doc:"Also jingles, shows and breaks"`
	Order     string `query:"order" enum:"newest,oldest" default:"newest"`
}

func (in PlaybackInput) query(sc channels.Scope) (q PlaybackQuery, err error) {
	loc, err := sc.ZoneOf(in.TZ)
	if err != nil {
		return q, err
	}
	q = PlaybackQuery{TrackID: in.TrackID, ArtistID: in.ArtistID, ProgramID: in.ProgramID, Search: in.Q, Segments: in.Segments, Oldest: in.Order == "oldest"}
	if in.From != "" {
		if q.From, err = analytics.ParseTime(in.From, loc); err != nil {
			return q, apperr.New(apperr.CodeInvalid, "%s", err)
		}
	}
	if in.To != "" {
		if q.To, err = analytics.ParseTime(in.To, loc); err != nil {
			return q, apperr.New(apperr.CodeInvalid, "%s", err)
		}
		if !q.From.Before(q.To) {
			return q, apperr.New(apperr.CodeInvalid, "from must be before to")
		}
	}
	return q, nil
}

// ByNumber names one thing by its number.
type ByNumber struct {
	ID int64 `path:"id"`
}

// CatalogInput selects tracks or artists.
type CatalogInput struct {
	Scoped
	humakit.PageParams
	Q        string `query:"q" maxLength:"200" doc:"Words of the name; accents do not matter"`
	ArtistID int64  `query:"artist_id"`
	Segments bool   `query:"include_segments"`
	Sort     string `query:"sort" enum:"recent,plays,name,first" default:"recent" doc:"first: latest newcomers"`
}

func (in CatalogInput) query() CatalogQuery {
	return CatalogQuery{Search: in.Q, ArtistID: in.ArtistID, Segments: in.Segments, Sort: in.Sort}
}

// scoped adapts a method that needs a scope.
func scoped[I any, O any](s *Service, refs func(*I) []string, f func(context.Context, channels.Scope, *I) (O, error)) func(context.Context, *I) (*httpapi.Body[O], error) {
	return func(ctx context.Context, in *I) (*httpapi.Body[O], error) {
		sc, err := s.channels.Scope(ctx, refs(in), channels.Radio)
		if err != nil {
			return nil, err
		}
		return httpapi.BodyOf(f(ctx, sc, in))
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	read, tags := httpapi.Can(channels.HistoryRead), []string{"Radio"}
	op := func(id, path, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: http.MethodGet, Path: path, Summary: summary, Description: description, Tags: tags}
	}
	httpapi.Add(ops, op("get-now-playing", "/now-playing", "What radio stations play now",
		"freshness says whether the answer is current. With status stale or failing, current is the latest known item, not what is on air."), read,
		func(ctx context.Context, in *struct{ Scoped }) (*httpapi.List[NowPlaying], error) {
			sc, err := s.channels.Scope(ctx, in.Channel, channels.Radio)
			if err != nil {
				return nil, err
			}
			return httpapi.ListOf(s.Now(ctx, sc))
		})
	httpapi.Add(ops, op("list-playbacks", "/playbacks", "What radio stations played", "Filter by time, artist, track or programme. For one moment, get_playback_at is better."), read,
		scoped(s, func(in *struct {
			PlaybackInput
			humakit.PageParams
		}) []string {
			return in.Channel
		}, func(ctx context.Context, sc channels.Scope, in *struct {
			PlaybackInput
			humakit.PageParams
		}) (humakit.Page[Playback], error) {
			q, err := in.query(sc)
			if err != nil {
				return humakit.Page[Playback]{}, err
			}
			return s.Playbacks(ctx, sc, q, in.PageParams)
		}))
	type atInput struct {
		Channel string `query:"channel" required:"true" doc:"Slug or ID"`
		At      string `query:"at" required:"true" doc:"A time with its offset, such as 2026-12-24T18:35:00+02:00, or a local one such as 2026-12-24T18:35"`
		TZ      string `query:"tz" doc:"Time zone of a local time; default: the station's"`
	}
	httpapi.Add(ops, op("get-playback-at", "/playbacks/at", "What a radio station played at a moment", "Also what came before and after. certainty says how sure the match is."), read,
		scoped(s, func(in *atInput) []string { return []string{in.Channel} }, func(ctx context.Context, sc channels.Scope, in *atInput) (AtTime, error) {
			loc, err := sc.ZoneOf(in.TZ)
			if err != nil {
				return AtTime{}, err
			}
			at, err := parseMoment(in.At, loc)
			if err != nil {
				return AtTime{}, err
			}
			return s.At(ctx, sc, at)
		}))
	type oneInput struct {
		ByNumber
		Scoped
	}
	refs := func(in *oneInput) []string { return in.Channel }
	httpapi.Add(ops, op("get-playback", "/playbacks/{id}", "Get one playback", ""), read,
		scoped(s, refs, func(ctx context.Context, sc channels.Scope, in *oneInput) (Playback, error) {
			return s.Playback(ctx, sc, in.ID)
		}))
	catalog := func(in *CatalogInput) []string { return in.Channel }
	httpapi.Add(ops, op("list-tracks", "/tracks", "List or search played tracks", ""), read,
		scoped(s, catalog, func(ctx context.Context, sc channels.Scope, in *CatalogInput) (humakit.Page[Track], error) {
			return s.Tracks(ctx, sc, in.query(), in.PageParams)
		}))
	httpapi.Add(ops, op("get-track", "/tracks/{id}", "Get a track with how often it was played", ""), read,
		scoped(s, refs, func(ctx context.Context, sc channels.Scope, in *oneInput) (Track, error) {
			return s.Track(ctx, sc, in.ID)
		}))
	httpapi.Add(ops, op("list-artists", "/artists", "List or search played artists", ""), read,
		scoped(s, catalog, func(ctx context.Context, sc channels.Scope, in *CatalogInput) (humakit.Page[Artist], error) {
			return s.Artists(ctx, sc, in.query(), in.PageParams)
		}))
	httpapi.Add(ops, op("get-artist", "/artists/{id}", "Get an artist with how often they were played", ""), read,
		scoped(s, refs, func(ctx context.Context, sc channels.Scope, in *oneInput) (Artist, error) {
			return s.Artist(ctx, sc, in.ID)
		}))
	httpapi.Add(ops, op("list-radio-programs", "/radio-programs", "List the shows of radio stations", "Weekdays and times are what the station announces."), read,
		func(ctx context.Context, in *struct{ Scoped }) (*httpapi.List[Program], error) {
			sc, err := s.channels.Scope(ctx, in.Channel, channels.Radio)
			if err != nil {
				return nil, err
			}
			return httpapi.ListOf(s.Programs(ctx, sc, 0))
		})
	httpapi.Add(ops, op("get-radio-program", "/radio-programs/{id}", "Get a show of a radio station", ""), read,
		scoped(s, refs, func(ctx context.Context, sc channels.Scope, in *oneInput) (Program, error) {
			return one(s.Programs(ctx, sc, in.ID))
		}))

	stats := func(in *StatsInput) []string { return in.Channel }
	note := "Without from and to, the last 7 days. Jingles and shows are not counted."
	httpapi.Add(ops, op("get-radio-summary", "/stats/radio/summary", "Count what stations played in a period, with a comparison and coverage", note), read,
		scoped(s, stats, func(ctx context.Context, sc channels.Scope, in *StatsInput) (Summary, error) {
			return s.Summary(ctx, sc, in.query())
		}))
	type topInput struct {
		StatsInput
		By    string `query:"by" enum:"track,artist,program" default:"track"`
		Limit int    `query:"limit" minimum:"1" maximum:"200" default:"20"`
	}
	httpapi.Add(ops, op("get-radio-top", "/stats/radio/top", "Most played tracks, artists or shows of a period", note+" change compares with the equally long time before."), read,
		scoped(s, func(in *topInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *topInput) (Top, error) {
			return s.Top(ctx, sc, in.query(), in.By, in.Limit)
		}))
	type airplayInput struct {
		StatsInput
		Bucket string `query:"bucket" enum:"hour,day,week" doc:"Default: what fits the period"`
	}
	httpapi.Add(ops, op("get-radio-airplay", "/stats/radio/airplay", "Plays over time, of everything or of one track, artist or show", note+" A partial bucket is not comparable with a complete one."), read,
		scoped(s, func(in *airplayInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *airplayInput) (Airplay, error) {
			return s.Airplay(ctx, sc, in.query(), in.Bucket)
		}))
	httpapi.Add(ops, op("get-radio-distribution", "/stats/radio/distribution", "Plays by hour of the day and weekday", note), read,
		scoped(s, stats, func(ctx context.Context, sc channels.Scope, in *StatsInput) (Distribution, error) {
			return s.Distribution(ctx, sc, in.query())
		}))
	httpapi.Add(ops, op("get-radio-rotation", "/stats/radio/rotation", "How stations repeat music, what is new and what they stopped playing", note), read,
		scoped(s, stats, func(ctx context.Context, sc channels.Scope, in *StatsInput) (Rotation, error) {
			return s.Rotation(ctx, sc, in.query())
		}))

	export := op("export-playbacks", "/exports/playbacks", "Download playbacks as CSV or JSON", "At most a million rows, oldest first.")
	export.Extensions = map[string]any{mcpserver.ExtClass: "excluded"} // a file, not an answer for a model
	httpapi.Add(ops, export, read, func(ctx context.Context, in *struct {
		PlaybackInput
		Format string `query:"format" enum:"csv,json" default:"csv"`
	}) (*huma.StreamResponse, error) {
		sc, err := s.channels.Scope(ctx, in.Channel, channels.Radio)
		if err != nil {
			return nil, err
		}
		q, err := in.query(sc)
		if err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", map[string]string{"csv": "text/csv; charset=utf-8", "json": "application/json"}[in.Format])
			hc.SetHeader("Content-Disposition", `attachment; filename="playbacks.`+in.Format+`"`)
			if err := s.export(hc.Context(), hc.BodyWriter(), sc, q, in.Format); err != nil {
				httpapi.BreakOff(hc.Context(), s.log, "export playbacks", err)
			}
		}}, nil
	})
}

func parseMoment(text string, loc *time.Location) (time.Time, error) {
	if t, err := time.Parse(time.RFC3339, text); err == nil {
		return t, nil
	}
	for _, layout := range []string{"2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04"} {
		if t, err := time.ParseInLocation(layout, text, loc); err == nil {
			return t, nil
		}
	}
	return time.Time{}, apperr.New(apperr.CodeInvalid, "%q is not a time such as 2026-12-24T18:35", text)
}

const maxExport = 1_000_000

// exportPage is how many rows a download reads at a time. A page is read whole
// before any of it is written, so that no database reader waits for the client.
const exportPage = 1000

func (s *Service) export(ctx context.Context, out io.Writer, sc channels.Scope, q PlaybackQuery, format string) error {
	table := csv.NewWriter(out)
	enc := json.NewEncoder(out)
	if format == "json" {
		if _, err := io.WriteString(out, "["); err != nil {
			return err
		}
	} else if err := table.Write([]string{"id", "channel", "started_at", "start_reported", "kind", "artist", "title", "program", "first_observed_at", "last_observed_at", "uncertain"}); err != nil {
		return err
	}
	q.paged = true
	// The cursor starts before the first row that the period and the scope allow.
	at, id := int64(math.MinInt64), int64(math.MinInt64)
	for _, from := range []time.Time{q.From, sc.Since} {
		if !from.IsZero() {
			at = max(at, from.UnixMilli())
		}
	}
	var page []Playback
	for n := 0; n < maxExport; n++ {
		// A write may have waited for the client. The page read before it must
		// not go out after the session or token has ended.
		if err := ctx.Err(); err != nil {
			return err
		}
		i := n % exportPage
		if i == 0 {
			w := q.where(sc)
			w.Add("(p.start_at, p.id) > (?, ?)", at, id)
			rows, err := s.st.Read().QueryContext(ctx, `SELECT `+playbackColumns+exportFrom+w.SQL()+` ORDER BY p.start_at, p.id LIMIT ?`, w.With(exportPage)...)
			if page, err = store.Collect(rows, err, func(r *sql.Rows) (Playback, error) { return scanPlayback(r.Scan) }); err != nil {
				return err
			}
		}
		if i >= len(page) {
			break
		}
		p := page[i]
		at, id = p.StartedAt.UnixMilli(), p.ID
		if format == "json" {
			if n > 0 {
				if _, err := io.WriteString(out, ","); err != nil {
					return err
				}
			}
			if err := enc.Encode(p); err != nil {
				return err
			}
			continue
		}
		artist, program := "", ""
		if p.Track.Artist != nil {
			artist = p.Track.Artist.Name
		}
		if p.Program != nil {
			program = p.Program.Name
		}
		if err := table.Write([]string{strconv.FormatInt(p.ID, 10), p.Channel.Slug, p.StartedAt.Format(time.RFC3339), strconv.FormatBool(p.StartReported), p.Track.Kind,
			cell(artist), cell(p.Track.Title), cell(program), p.FirstObservedAt.Format(time.RFC3339), p.LastObservedAt.Format(time.RFC3339), strconv.FormatBool(p.Uncertain)}); err != nil {
			return err
		}
	}
	if format == "json" {
		_, err := io.WriteString(out, "]\n")
		return err
	}
	table.Flush()
	return table.Error()
}

// cell keeps a spreadsheet from running a name as a formula.
func cell(s string) string {
	if s != "" && (s[0] == '=' || s[0] == '+' || s[0] == '-' || s[0] == '@') {
		return "'" + s
	}
	return s
}
