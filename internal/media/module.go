package media

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/auth/rbac"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/mcpserver"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
	"github.com/aurimasniekis/go-aircheck/internal/identity"
	"github.com/aurimasniekis/go-aircheck/internal/modules"
	"github.com/aurimasniekis/go-aircheck/internal/publish"
	"github.com/aurimasniekis/go-aircheck/internal/scheduler"
	"github.com/aurimasniekis/go-aircheck/internal/settings"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/storage"
)

// Correct is the permission to decide about matches.
//
//nolint:gochecknoglobals // read-only definition
var Correct = rbac.Permission{Object: "metadata", Action: "correct"}

// Module returns the feature.
func (s *Service) Module() modules.Module {
	cache := storage.Table{Name: "metadata_cache", Time: "fetched_at", Bytes: "length(body) + length(key)"}.
		Category(s.st, "metadata_cache", "Answers of metadata providers", "Kept to ask less often. What is removed is asked for again when needed.")
	return modules.Module{
		ID:          "media",
		Permissions: []identity.Permission{{Permission: Correct, Label: "Correct which film, series or recording something is", From: identity.RoleEditor}},
		Operations:  s.operations,
		Kinds:       map[string]rbac.Permission{"media": channels.HistoryRead, "metadata": channels.HistoryRead},
		Settings:    []settings.Raw{Settings},
		Workers:     []func(context.Context){s.Work},
		Jobs: []scheduler.Job{
			{Name: "plan-metadata", Description: "Brings what is on soon forward, and asks again about what is old or was not found.", Every: 15 * time.Minute, Run: s.plan},
			{Name: "clean-metadata", Description: "Removes answers of metadata providers that are too old to use.", Every: 24 * time.Hour, Run: s.clean},
		},
		Events: []publish.EventType{
			{Name: "media.discovered", Description: "A film or series is scheduled for the first time since it is known."},
			{Name: "metadata.matched", Description: "A programme was identified as a film or series."},
			{Name: "metadata.updated", Description: "The details of a film or series were fetched again."},
			{Name: "metadata.unmatched", Description: "Someone said a match was wrong, or that none is needed."},
			{Name: "metadata.corrected", Description: "Someone chose the film or series of a programme."},
			{Name: "metadata.enrichment_failed", Description: "Metadata could not be fetched after several tries."},
		},
		Storage: []storage.Category{cache, storage.Files(s.art.dir, pictureFile, "artwork", "Pictures", "Copies of posters and covers. What is removed is fetched again when it is shown.")},
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	httpapi.AddSettings(ops, s.st, Settings, s.Reset)
	read, correct := httpapi.Can(channels.HistoryRead), httpapi.Can(Correct)
	excluded := map[string]any{mcpserver.ExtClass: "excluded"}
	op := func(method, id, path, tag, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description, Tags: []string{tag}}
	}
	const catalog, matching = "Films and series", "Metadata"

	httpapi.Add(ops, op(http.MethodGet, "list-media", "/media", catalog, "Films and series on the tracked channels", "Each once, with its first airing in the time asked for. Only what was identified; list_airings has everything."), read,
		func(ctx context.Context, in *struct {
			humakit.PageParams
			Channel   []string `query:"channel" maxItems:"200" doc:"Channels by slug or ID; leave out for every one"`
			Kind      string   `query:"kind" enum:"movie,series"`
			Q         string   `query:"q" maxLength:"200" doc:"Words of a title in any language"`
			Genre     string   `query:"genre" maxLength:"100"`
			Year      int      `query:"year"`
			MinRating float64  `query:"min_rating" minimum:"0" maximum:"10" doc:"Of 10. Leaves out what has no rating"`
			MinVotes  int      `query:"min_votes" minimum:"0" doc:"Leaves out ratings that few people gave"`
			External  string   `query:"external_id" pattern:"^(tmdb|tvdb|imdb):[a-z0-9]+$" doc:"The number of another database, such as tmdb:603 or imdb:tt0133093. With when=any it finds every title it was broadcast under"`
			PersonID  int64    `query:"person_id"`
			When      string   `query:"when" enum:"upcoming,today,tonight,week,any" default:"upcoming" doc:"When it is scheduled; tonight is 18:00 to 02:00"`
			TZ        string   `query:"tz"`
			Sort      string   `query:"sort" enum:"soonest,rating,title,year" default:"soonest"`
		}) (*httpapi.Body[humakit.Page[Entry]], error) {
			sc, err := s.channels.Scope(ctx, in.Channel, channels.Television)
			if err != nil {
				return nil, err
			}
			loc, err := sc.ZoneOf(in.TZ)
			if err != nil {
				return nil, err
			}
			q := CatalogQuery{Kind: in.Kind, Search: in.Q, Genre: in.Genre, Year: in.Year, MinRating: in.MinRating, MinVotes: in.MinVotes, External: in.External, PersonID: in.PersonID, Sort: in.Sort}
			q.From, q.To = window(in.When, s.now(), loc)
			return httpapi.BodyOf(s.Catalog(ctx, sc, q, in.PageParams))
		})
	type byNumber struct {
		ID int64 `path:"id"`
	}
	httpapi.Add(ops, op(http.MethodGet, "get-media", "/media/{id}", catalog, "Get a film or series", "Its airings: list_airings with media_id."), read,
		func(ctx context.Context, in *byNumber) (*httpapi.Versioned[Media], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			return httpapi.VersionedOf(s.Get(ctx, sc, in.ID))
		})
	type episodes struct {
		Items []Episode `json:"items"`
		Ready bool      `json:"ready" doc:"false: the episodes are being fetched; ask again in a moment"`
	}
	httpapi.Add(ops, op(http.MethodGet, "list-episodes", "/media/{id}/seasons/{season}", catalog, "List the episodes of a season", ""), read,
		func(ctx context.Context, in *struct {
			ID     int64 `path:"id"`
			Season int   `path:"season" minimum:"0" maximum:"5000"`
		}) (*httpapi.Body[episodes], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			list, ready, err := s.Episodes(ctx, sc, in.ID, in.Season)
			return httpapi.BodyOf(episodes{list, ready}, err)
		})
	httpapi.Add(ops, op(http.MethodGet, "list-genres", "/genres", catalog, "List the genres of the films and series", ""), read,
		func(ctx context.Context, _ *struct{}) (*httpapi.List[string], error) {
			return httpapi.ListOf(s.Genres(ctx))
		})
	httpapi.Add(ops, op(http.MethodGet, "search-people", "/people", catalog, "Find actors, directors and writers", "Then list_airings with person_id says when they are on."), read,
		func(ctx context.Context, in *struct {
			Q string `query:"q" required:"true" minLength:"1" maxLength:"200"`
		}) (*httpapi.List[Person], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			return httpapi.ListOf(s.People(ctx, sc, in.Q))
		})
	httpapi.Add(ops, op(http.MethodGet, "get-person", "/people/{id}", catalog, "Get a person with their films and series", ""), read,
		func(ctx context.Context, in *byNumber) (*httpapi.Body[PersonDetail], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			return httpapi.BodyOf(s.Person(ctx, sc, in.ID))
		})
	httpapi.Add(ops, op(http.MethodPut, "override-media", "/media/{id}", catalog, "Correct the title, text, year or poster of a film or series", "A refresh leaves these alone. A field left out goes back to the provider's."), correct,
		func(ctx context.Context, in *struct {
			humakit.IfMatchInput
			ID   int64 `path:"id"`
			Body Overrides
		}) (*httpapi.Versioned[Media], error) {
			return httpapi.VersionedOf(s.Override(ctx, in.ID, in.Body, httpapi.Matches[Media](in.IfMatchInput)))
		})
	httpapi.Add(ops, op(http.MethodPost, "refresh-media", "/media/{id}/refresh", catalog, "Fetch a film or series again", "Queued; the answer does not wait for it."), correct,
		func(ctx context.Context, in *byNumber) (*struct{}, error) {
			if _, err := s.Get(ctx, channels.Scope{}, in.ID); err != nil {
				return nil, err
			}
			return nil, s.st.Tx(ctx, "media.ask_refresh", func(tx *sqlitedb.Tx) error {
				return s.enqueue(ctx, tx, jobMedia, itoa(in.ID), PriorityNow)
			})
		})

	httpapi.Add(ops, op(http.MethodGet, "list-matches", "/matches", matching, "List programmes with how they were identified", "Ambiguous ones with their candidates."), read,
		func(ctx context.Context, in *struct {
			humakit.PageParams
			Status   string `query:"status" enum:"unmatched,pending,automatic,ambiguous,manual,rejected,ignored,failed"`
			Q        string `query:"q" maxLength:"200"`
			Category string `query:"category" enum:"movie,series,documentary,entertainment,children,unknown"`
		}) (*httpapi.Body[humakit.Page[Listing]], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			return httpapi.BodyOf(s.Listings(ctx, sc, in.Status, in.Q, in.Category, in.PageParams))
		})
	httpapi.Add(ops, op(http.MethodGet, "get-match", "/matches/{id}", matching, "Explain how a programme was identified", "The evidence, what speaks against it, and the other candidates. id is the listing_id of an airing."), read,
		func(ctx context.Context, in *byNumber) (*httpapi.Versioned[Listing], error) {
			sc, err := s.channels.Scope(ctx, nil, channels.Television)
			if err != nil {
				return nil, err
			}
			l, err := s.listing(ctx, s.st.Read(), in.ID)
			if err == nil {
				err = s.mayRead(ctx, sc, in.ID)
			}
			return httpapi.VersionedOf(l, err)
		})
	httpapi.Add(ops, op(http.MethodPost, "decide-match", "/matches/{id}/decision", matching, "Say what a programme is, or that a match is wrong", "Every decision can be undone with reset."), correct,
		func(ctx context.Context, in *struct {
			ID   int64 `path:"id"`
			Body Decision
		}) (*httpapi.Versioned[Listing], error) {
			return httpapi.VersionedOf(s.Decide(ctx, in.ID, in.Body))
		})
	httpapi.Add(ops, op(http.MethodGet, "find-candidates", "/metadata/search", matching, "Search the metadata providers for a film or series", "For decide_match."), correct,
		func(ctx context.Context, in *struct {
			Q        string `query:"q" required:"true" minLength:"1" maxLength:"200"`
			Kind     string `query:"kind" required:"true" enum:"movie,series"`
			Year     int    `query:"year" minimum:"0" maximum:"2200"`
			Provider string `query:"provider" enum:"tmdb,tvdb" doc:"Default: the first one set up"`
		}) (*httpapi.List[Candidate], error) {
			return httpapi.ListOf(s.Find(ctx, in.Provider, in.Kind, in.Q, in.Year))
		})
	httpapi.Add(ops, op(http.MethodGet, "get-metadata-queue", "/metadata/queue", matching, "How far identifying films, series and music is", ""), httpapi.Can(identity.SettingsRead),
		func(ctx context.Context, _ *struct{}) (*httpapi.Body[Queue], error) {
			return httpapi.BodyOf(s.QueueStatus(ctx))
		})
	backfill := op(http.MethodPost, "backfill-metadata", "/metadata/backfill", matching, "Look up everything that never was", "For what an import brought, or after setting up a provider. It runs after everything else.")
	backfill.Extensions = excluded
	httpapi.Add(ops, backfill, correct, func(ctx context.Context, in *struct {
		Body struct {
			Kind string `json:"kind" enum:"listing,track,artist"`
		}
	}) (*httpapi.Body[Queued], error) {
		n, err := s.Backfill(ctx, in.Body.Kind)
		return httpapi.BodyOf(Queued{n}, err)
	})

	type musicInput struct {
		Kind string `path:"kind" enum:"track,artist"`
		ID   int64  `path:"id"`
	}
	httpapi.Add(ops, op(http.MethodGet, "get-music-match", "/music/{kind}/{id}", matching, "What MusicBrainz knows about a track or artist", "Album, release date, length, country and how sure that is."), read,
		func(ctx context.Context, in *musicInput) (*httpapi.Body[MusicMatch], error) {
			if err := s.mayHear(ctx, in.Kind, in.ID); err != nil {
				return nil, err
			}
			return httpapi.BodyOf(s.Music(ctx, in.Kind, in.ID))
		})
	httpapi.Add(ops, op(http.MethodPost, "decide-music-match", "/music/{kind}/{id}/decision", matching, "Accept or refuse what was found for a track or artist", "The name and the history stay as they were played."), correct,
		func(ctx context.Context, in *struct {
			Kind string `path:"kind" enum:"track,artist"`
			ID   int64  `path:"id"`
			Body struct {
				Action string `json:"action" enum:"accept,reject,ignore,reset"`
			}
		}) (*httpapi.Body[MusicMatch], error) {
			if err := s.mayHear(ctx, in.Kind, in.ID); err != nil {
				return nil, err
			}
			return httpapi.BodyOf(s.DecideMusic(ctx, in.Kind, in.ID, in.Body.Action))
		})

	picture := op(http.MethodGet, "get-artwork", "/artwork", matching, "Get a poster or cover", "Only of the metadata providers' own picture hosts. A copy is kept.")
	picture.Extensions = excluded
	httpapi.Add(ops, picture, read, func(ctx context.Context, in *struct {
		URL string `query:"url" required:"true" maxLength:"1000"`
	}) (*huma.StreamResponse, error) {
		b, kind, err := s.art.Get(ctx, in.URL)
		if err != nil {
			return nil, err
		}
		return &huma.StreamResponse{Body: func(hc huma.Context) {
			hc.SetHeader("Content-Type", kind)
			hc.SetHeader("Cache-Control", "private, max-age=604800, immutable")
			hc.SetHeader("X-Content-Type-Options", "nosniff")
			hc.SetHeader("Content-Security-Policy", "default-src 'none'")
			if _, err := hc.BodyWriter().Write(b); err != nil {
				s.log.DebugContext(hc.Context(), "send picture", "error", err)
			}
		}}, nil
	})
}

func (s *Service) mayRead(ctx context.Context, sc channels.Scope, listing int64) error {
	w := whereListing(sc, listing)
	var ok bool
	err := s.st.Read().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM listings l`+w.SQL()+`)`, w.Args...).Scan(&ok)
	if err == nil && !ok {
		err = apperr.New(apperr.CodeNotFound, "no such programme")
	}
	return err
}

// mayHear checks that the track or artist exists, and was played on a
// channel the caller may read.
func (s *Service) mayHear(ctx context.Context, kind string, id int64) error {
	sc, err := s.channels.Scope(ctx, nil, channels.Radio)
	if err != nil {
		return err
	}
	w := wherePlayed(sc, kind, id)
	var ok bool
	err = s.st.Read().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM playbacks p JOIN tracks t ON t.id = p.track_id`+w.SQL()+`)`, w.Args...).Scan(&ok)
	if err == nil && !ok {
		err = apperr.New(apperr.CodeNotFound, "no such %s", kind)
	}
	return err
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func whereListing(sc channels.Scope, id int64) *sqlq.Where {
	var w sqlq.Where
	w.Add("l.id = ?", id)
	visible(&w, sc, "a.listing_id = l.id")
	return &w
}

func wherePlayed(sc channels.Scope, kind string, id int64) *sqlq.Where {
	var w sqlq.Where
	sc.Filter(&w, "p.channel_id", "p.start_at")
	w.Add(map[string]string{"track": "t.id = ?", "artist": "t.artist_id = ?"}[kind], id)
	return &w
}

// window is the time a choice of the catalogue means.
func window(when string, now time.Time, loc *time.Location) (from, to time.Time) {
	y, m, d := now.In(loc).Date()
	day := func(add, hour int) time.Time { return time.Date(y, m, d+add, hour, 0, 0, 0, loc) }
	switch when {
	case "today":
		return now, day(1, 0)
	case "tonight":
		if now.In(loc).Hour() < 2 {
			return now, day(0, 2)
		}
		if evening := day(0, 18); evening.After(now) {
			return evening, day(1, 2)
		}
		return now, day(1, 2)
	case "week":
		return now, day(7, 0)
	case "any":
		return from, to
	}
	return now, to
}
