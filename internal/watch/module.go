package watch

import (
	"context"
	"net/http"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aurimasniekis/go-x/auth/rbac"
	"github.com/aurimasniekis/go-x/humakit"

	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
	"github.com/aurimasniekis/go-aircheck/internal/identity"
	"github.com/aurimasniekis/go-aircheck/internal/modules"
	"github.com/aurimasniekis/go-aircheck/internal/publish"
	"github.com/aurimasniekis/go-aircheck/internal/storage"
)

// Permissions of the module.
//
//nolint:gochecknoglobals // read-only definitions
var (
	Read   = rbac.Permission{Object: "watchlists", Action: "read"}
	Manage = rbac.Permission{Object: "watchlists", Action: "manage"}
)

// Module returns the feature.
func (s *Service) Module() modules.Module {
	return modules.Module{
		ID: "watchlists",
		Permissions: []identity.Permission{
			{Permission: Read, Label: "See watchlists and what they matched", From: identity.RoleViewer},
			{Permission: Manage, Label: "Create and change watchlists", From: identity.RoleEditor},
		},
		Operations: s.operations,
		TerraLink:  s.terralink,
		Kinds:      map[string]rbac.Permission{kind: Read},
		Workers:    []func(context.Context){s.Remind},
		Events: []publish.EventType{
			{Name: "watchlist.matched", Description: "Something a watchlist waits for was scheduled or played."},
			{Name: "watchlist.upcoming", Description: "A matched programme starts soon: a reminder of the watchlist."},
			{Name: "watchlist.updated", Description: "A matched programme moved, was cancelled, or no longer matches."},
		},
		Storage: []storage.Category{storage.Table{Name: "watch_matches", Time: "matched_at", Bytes: "80"}.Category(s.st, "watch_matches", "Watchlist matches", "What watchlists matched.")},
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	read, manage := httpapi.Can(Read), httpapi.Can(Manage)
	op := func(method, id, path, summary, description string) huma.Operation {
		return huma.Operation{OperationID: id, Method: method, Path: path, Summary: summary, Description: description, Tags: []string{"Watchlists"}}
	}
	httpapi.Add(ops, op(http.MethodGet, "list-watchlists", "/watchlists", "List watchlists", ""), read,
		func(ctx context.Context, _ *struct{}) (*httpapi.List[Watchlist], error) {
			return httpapi.ListOf(s.List(ctx))
		})
	httpapi.Add(ops, op(http.MethodGet, "get-watchlist", "/watchlists/{id}", "Get a watchlist", ""), read,
		func(ctx context.Context, in *httpapi.ByID) (*httpapi.Versioned[Watchlist], error) {
			return httpapi.VersionedOf(s.Get(ctx, in.ID))
		})
	create := op(http.MethodPost, "create-watchlist", "/watchlists", "Create a watchlist", "What is scheduled already is matched at once, without events. Try the rule first with try_watchlist.")
	create.DefaultStatus = http.StatusCreated
	httpapi.Add(ops, create, manage, func(ctx context.Context, in *struct{ Body Input }) (*httpapi.Versioned[Watchlist], error) {
		return httpapi.VersionedOf(s.Create(ctx, in.Body))
	})
	httpapi.Add(ops, op(http.MethodPut, "update-watchlist", "/watchlists/{id}", "Change a watchlist", ""), manage,
		func(ctx context.Context, in *struct {
			httpapi.ByID
			humakit.IfMatchInput
			Body Input
		}) (*httpapi.Versioned[Watchlist], error) {
			return httpapi.VersionedOf(s.Update(ctx, in.ID, in.Body, httpapi.Matches[Watchlist](in.IfMatchInput)))
		})
	httpapi.Add(ops, op(http.MethodDelete, "delete-watchlist", "/watchlists/{id}", "Delete a watchlist with its matches", ""), manage,
		func(ctx context.Context, in *httpapi.ByID) (*struct{}, error) { return nil, s.Delete(ctx, in.ID) })
	httpapi.Add(ops, op(http.MethodPost, "try-watchlist", "/watchlists/try", "See what a rule would match", "Nothing is saved and nobody is told."), read,
		func(ctx context.Context, in *struct {
			Body struct {
				Rule Rule `json:"rule"`
			}
		}) (*httpapi.Body[Trial], error) {
			return httpapi.BodyOf(s.Try(ctx, in.Body.Rule))
		})
	httpapi.Add(ops, op(http.MethodGet, "list-watchlist-matches", "/watchlist-matches", "What watchlists matched", "Upcoming airings soonest first, or everything, latest first."), read,
		func(ctx context.Context, in *struct {
			humakit.PageParams
			Watchlist string `query:"watchlist" doc:"ID or slug"`
			State     string `query:"state" enum:"matched,pending_metadata,withdrawn"`
			Upcoming  bool   `query:"upcoming" doc:"Only what has not started"`
		}) (*httpapi.Body[humakit.Page[Match]], error) {
			sc, err := s.channels.Scope(ctx, nil, "")
			if err != nil {
				return nil, err
			}
			return httpapi.BodyOf(s.Matches(ctx, sc, MatchQuery{in.Watchlist, in.State, in.Upcoming}, in.PageParams))
		})
}
