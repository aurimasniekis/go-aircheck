package guide

import (
	"context"
	"net/http"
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
	"github.com/aurimasniekis/go-aircheck/internal/settings"
	"github.com/aurimasniekis/go-aircheck/internal/storage"
)

// Module returns the feature.
func (s *Service) Module() modules.Module {
	airings := storage.Table{Name: "airings", Time: "start_at", Bytes: "length(title) + length(description) + length(directors) + length(actors) + 160"}.
		Category(s.st, "airings", "Television schedules", "What channels scheduled. Kept until the history of a channel is deleted.")
	airings.Due, airings.Clean = nil, nil
	return modules.Module{
		ID:         "guide",
		Operations: s.operations,
		Kinds:      map[string]rbac.Permission{"schedule": channels.HistoryRead, "program": channels.HistoryRead},
		Settings:   []settings.Raw{Settings},
		Workers:    []func(context.Context){s.Collect, s.Announce},
		Events: []publish.EventType{
			{Name: "program.scheduled", Description: "A programme was added to a schedule that was already known. A day collected for the first time sends none."},
			{Name: "program.updated", Description: "The text of a scheduled programme changed."},
			{Name: "program.rescheduled", Description: "A programme moved, or its end did."},
			{Name: "program.cancelled", Description: "A programme that had not started left the schedule."},
			{Name: "program.starting_soon", Description: "A programme starts in a few minutes, by the schedule."},
			{Name: "program.scheduled_start", Description: "A programme starts now, by the schedule."},
			{Name: "program.scheduled_end", Description: "A programme ends now, by the schedule."},
		},
		Storage: []storage.Category{airings,
			storage.Table{Name: "schedule_revisions", Time: "detected_at", Bytes: "length(changes) + 60"}.
				Category(s.st, "schedule_revisions", "Schedule changes", "How schedules changed before they were final."),
		},
	}
}

// Scoped selects channels.
type Scoped struct {
	Channel []string `query:"channel" maxItems:"200" doc:"Channels by slug or ID; leave out for every one"`
}

// Grouped selects channels by what people set on them.
type Grouped struct {
	Scoped
	Tag       string `query:"tag" doc:"Only channels with this tag"`
	Favorites bool   `query:"favorites" doc:"Only favorite channels"`
}

// AiringInput selects airings.
type AiringInput struct {
	Scoped
	From      string  `query:"from" doc:"Still on or later: a local date such as 2026-12-24, or a time with its offset. Leave out from and to for what is on now and later"`
	To        string  `query:"to" doc:"Starts before; the same forms as from"`
	TZ        string  `query:"tz" doc:"Time zone of dates; default: the channel's"`
	Q         string  `query:"q" maxLength:"200" doc:"Words of the title, also of its original or translated title; accents do not matter"`
	Category  string  `query:"category" enum:"movie,series,news,sports,documentary,entertainment,music,children,off_air,unknown"`
	Genre     string  `query:"genre" maxLength:"100"`
	MediaID   int64   `query:"media_id" doc:"Airings of one film or series"`
	PersonID  int64   `query:"person_id" doc:"Airings with one person in the credits"`
	ListingID int64   `query:"listing_id" doc:"Airings of one programme"`
	Matched   string  `query:"matched" enum:"true,false" doc:"Whether the film or series is known"`
	Match     string  `query:"match" enum:"unmatched,pending,automatic,ambiguous,manual,rejected,ignored,failed"`
	MinRating float64 `query:"min_rating" minimum:"0" maximum:"10" doc:"Of 10. Leaves out what has no rating"`
	Year      int     `query:"year"`
	Live      bool    `query:"live"`
	Premiere  bool    `query:"premiere"`
	Removed   bool    `query:"include_removed" doc:"Also what left the schedule"`
	Order     string  `query:"order" enum:"soonest,latest" default:"soonest"`
}

func (in AiringInput) query(sc channels.Scope, now time.Time) (q Query, err error) {
	q = Query{Search: in.Q, Category: in.Category, Genre: in.Genre, MediaID: in.MediaID, PersonID: in.PersonID, ListingID: in.ListingID, Matched: in.Matched, Match: in.Match, MinRating: in.MinRating, Year: in.Year,
		Live: in.Live, Premiere: in.Premiere, Removed: in.Removed, Latest: in.Order == "latest"}
	if q.From, q.To, err = between(sc, in.From, in.To, in.TZ); err == nil && in.From == "" && in.To == "" {
		q.From = now
	}
	return q, err
}

func between(sc channels.Scope, fromText, toText, tz string) (from, to time.Time, err error) {
	loc, err := sc.ZoneOf(tz)
	if err != nil {
		return from, to, err
	}
	if fromText != "" {
		if from, err = analytics.ParseTime(fromText, loc); err != nil {
			return from, to, apperr.New(apperr.CodeInvalid, "%s", err)
		}
	}
	if toText != "" {
		if to, err = analytics.ParseTime(toText, loc); err != nil {
			return from, to, apperr.New(apperr.CodeInvalid, "%s", err)
		}
		if !from.Before(to) {
			return from, to, apperr.New(apperr.CodeInvalid, "from must be before to")
		}
	}
	return from, to, nil
}

func scoped[I any, O any](s *Service, refs func(*I) []string, f func(context.Context, channels.Scope, *I) (O, error)) func(context.Context, *I) (*httpapi.Body[O], error) {
	return func(ctx context.Context, in *I) (*httpapi.Body[O], error) {
		sc, err := s.channels.Scope(ctx, refs(in), channels.Television)
		if err != nil {
			return nil, err
		}
		return httpapi.BodyOf(f(ctx, sc, in))
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	httpapi.AddSettings(ops, s.st, Settings, s.Wake)
	read, tags := httpapi.Can(channels.HistoryRead), []string{"Television"}
	op := func(id, path, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: http.MethodGet, Path: path, Summary: summary, Description: description, Tags: tags}
	}
	httpapi.Add(ops, op("get-tv-now", "/guide/now", "What television channels have on now, and what is next",
		"By the schedule: it does not say what was really broadcast. With at, for another moment, past or future."), read,
		func(ctx context.Context, in *struct {
			Grouped
			At   string `query:"at" doc:"A time with its offset; default: now"`
			Next int    `query:"next" minimum:"0" maximum:"10" default:"1" doc:"How many following programmes"`
		}) (*httpapi.List[NowNext], error) {
			sc, err := s.channels.Scope(ctx, in.Channel, channels.Television)
			if err != nil {
				return nil, err
			}
			at := s.now()
			if in.At != "" {
				if at, err = analytics.ParseTime(in.At, sc.Location); err != nil {
					return nil, apperr.New(apperr.CodeInvalid, "%s", err)
				}
			}
			return httpapi.ListOf(s.At(ctx, sc, at, in.Next, in.Tag, in.Favorites))
		})
	type gridInput struct {
		Grouped
		From     time.Time `query:"from" required:"true"`
		To       time.Time `query:"to" required:"true" doc:"At most three days after from"`
		Category string    `query:"category" enum:"movie,series,news,sports,documentary,entertainment,music,children,off_air,unknown"`
	}
	grid := op("get-tv-grid", "/guide/grid", "The schedule of several channels between two times", "Without descriptions. A programme that is on at from is part of it.")
	grid.Extensions = map[string]any{mcpserver.ExtClass: "excluded"} // much text for a model; list_airings answers better
	httpapi.Add(ops, grid, read,
		scoped(s, func(in *gridInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *gridInput) (Grid, error) {
			return s.Grid(ctx, sc, in.From, in.To, in.Tag, in.Favorites, in.Category)
		}))
	type listInput struct {
		AiringInput
		humakit.PageParams
	}
	httpapi.Add(ops, op("list-airings", "/airings", "Search television schedules", "What is scheduled, soonest first: by title, category, genre, person, rating or time. Past schedules are kept too."), read,
		scoped(s, func(in *listInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *listInput) (humakit.Page[Airing], error) {
			q, err := in.query(sc, s.now())
			if err != nil {
				return humakit.Page[Airing]{}, err
			}
			return s.Airings(ctx, sc, q, in.PageParams)
		}))
	type oneInput struct {
		ID int64 `path:"id"`
	}
	httpapi.Add(ops, op("get-airing", "/airings/{id}", "Get a scheduled programme with its changes and other airings", ""), read,
		scoped(s, func(*oneInput) []string { return nil }, func(ctx context.Context, sc channels.Scope, in *oneInput) (Detail, error) {
			return s.Airing(ctx, sc, in.ID)
		}))
	type changesInput struct {
		Scoped
		humakit.PageParams
		From string `query:"from" doc:"Noticed since: a local date, or a time with its offset"`
		To   string `query:"to"`
		TZ   string `query:"tz"`
		Kind string `query:"kind" enum:"rescheduled,updated,removed,restored"`
	}
	httpapi.Add(ops, op("list-schedule-changes", "/schedule-changes", "How television schedules changed", "Latest first."), read,
		scoped(s, func(in *changesInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *changesInput) (humakit.Page[Revision], error) {
			from, to, err := between(sc, in.From, in.To, in.TZ)
			if err != nil {
				return humakit.Page[Revision]{}, err
			}
			return s.Changes(ctx, sc, from, to, in.Kind, in.PageParams)
		}))
	type statsInput struct {
		Scoped
		From string `query:"from" doc:"A local date, or a time with its offset; default: the last 7 days"`
		To   string `query:"to" doc:"Not included"`
		TZ   string `query:"tz"`
	}
	httpapi.Add(ops, op("get-tv-stats", "/stats/television", "What television channels schedule: categories, hours, most aired", "About schedules, not about viewers."), read,
		scoped(s, func(in *statsInput) []string { return in.Channel }, func(ctx context.Context, sc channels.Scope, in *statsInput) (Television, error) {
			return s.Stats(ctx, sc, in.From, in.To, in.TZ)
		}))
	httpapi.Add(ops, op("list-schedule-coverage", "/guide/coverage", "Which days of which channels were collected", ""), read,
		func(ctx context.Context, in *struct {
			Scoped
			From string `query:"from" format:"date" doc:"Default: two weeks ago"`
			To   string `query:"to" format:"date"`
		}) (*httpapi.List[DayStatus], error) {
			sc, err := s.channels.Scope(ctx, in.Channel, channels.Television)
			if err != nil {
				return nil, err
			}
			return httpapi.ListOf(s.Coverage(ctx, sc, in.From, in.To))
		})
	export := op("export-airings", "/exports/airings", "Download schedules as CSV or JSON", "At most a million rows.")
	export.Extensions = map[string]any{mcpserver.ExtClass: "excluded"}
	httpapi.Add(ops, export, read, func(ctx context.Context, in *struct {
		AiringInput
		Format string `query:"format" enum:"csv,json" default:"csv"`
	}) (*huma.StreamResponse, error) {
		sc, err := s.channels.Scope(ctx, in.Channel, channels.Television)
		if err != nil {
			return nil, err
		}
		q, err := in.query(sc, s.now())
		if err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", map[string]string{"csv": "text/csv; charset=utf-8", "json": "application/json"}[in.Format])
			hc.SetHeader("Content-Disposition", `attachment; filename="airings.`+in.Format+`"`)
			if err := s.export(hc.Context(), hc.BodyWriter(), sc, q, in.Format); err != nil {
				s.log.WarnContext(hc.Context(), "export airings", "error", err)
			}
		}}, nil
	})
}
