package channels

import (
	"context"
	"net/http"
	"time"

	"github.com/danielgtaylor/huma/v2"

	"github.com/aurimasniekis/go-x/auth/rbac"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/mcpserver"

	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
	"github.com/aurimasniekis/go-aircheck/internal/identity"
	"github.com/aurimasniekis/go-aircheck/internal/modules"
	"github.com/aurimasniekis/go-aircheck/internal/publish"
	"github.com/aurimasniekis/go-aircheck/internal/scheduler"
)

// Permissions of the module.
//
//nolint:gochecknoglobals // read-only definitions
var (
	Read          = rbac.Permission{Object: "channels", Action: "read"}
	Manage        = rbac.Permission{Object: "channels", Action: "manage"}
	HistoryRead   = rbac.Permission{Object: "history", Action: "read"}
	HistoryDelete = rbac.Permission{Object: "history", Action: "delete"}
	LimitTokens   = rbac.Permission{Object: "tokens", Action: "limit"}
)

// Module returns the feature.
func (s *Service) Module() modules.Module {
	return modules.Module{
		ID: "channels",
		Permissions: []identity.Permission{
			{Permission: Read, Label: "See channels", From: identity.RoleViewer},
			{Permission: Manage, Label: "Turn channels on and off, and change them", From: identity.RoleEditor},
			{Permission: HistoryRead, Label: "See what channels played and schedule", From: identity.RoleViewer},
			{Permission: HistoryDelete, Label: "Delete the history of a channel", From: identity.RoleAdmin},
			{Permission: LimitTokens, Label: "Limit API tokens and MCP clients to channels", From: identity.RoleAdmin},
		},
		Operations: s.operations,
		TerraLink:  s.terralink,
		Kinds:      map[string]rbac.Permission{kind: Read, "collection": Read, "token_limit": LimitTokens},
		Jobs:       []scheduler.Job{{Name: "discover-channels", Description: "Asks broadcast providers which channels they have. New channels stay off.", Every: 12 * time.Hour, Run: s.DiscoverAll}},
		Events: []publish.EventType{
			{Name: "channel.discovered", Description: "A provider lists a channel it did not have before."},
			{Name: "channel.updated", Description: "A channel was changed."},
			{Name: "channel.unavailable", Description: "A provider no longer lists a channel."},
			{Name: "channel.recovered", Description: "A provider lists a channel again."},
			{Name: "channel.history_deleted", Description: "Everything collected for a channel was deleted."},
			{Name: "collection.failed", Description: "Collecting a channel failed several times in a row."},
			{Name: "collection.recovered", Description: "Collecting a channel works again."},
		},
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	read, manage, tags := httpapi.Can(Read), httpapi.Can(Manage), []string{"Channels"}
	httpapi.Add(ops, huma.Operation{OperationID: "list-channels", Method: http.MethodGet, Path: "/channels", Summary: "List channels",
		Description: "Channels are known by slug, such as power-hit-radio. Only those that are enabled are collected; state says how fresh their data is.", Tags: tags}, read,
		func(ctx context.Context, in *struct {
			Q         string `query:"q" maxLength:"200" doc:"Part of the name; accents do not matter"`
			Type      string `query:"type" enum:"radio,television"`
			Provider  string `query:"provider" doc:"ID or slug"`
			Region    string `query:"region"`
			Country   string `query:"country"`
			Language  string `query:"language"`
			Category  string `query:"category"`
			Tag       string `query:"tag"`
			Enabled   string `query:"enabled" enum:"true,false" doc:"Leave out for both"`
			Favorite  string `query:"favorite" enum:"true,false"`
			Available string `query:"available" enum:"true,false"`
		}) (*httpapi.List[Channel], error) {
			return httpapi.ListOf(s.List(ctx, Query{Search: in.Q, Type: in.Type, Provider: in.Provider, Region: in.Region, Country: in.Country, Language: in.Language,
				Category: in.Category, Tag: in.Tag, Enabled: in.Enabled, Favorite: in.Favorite, Available: in.Available}))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "get-channel", Method: http.MethodGet, Path: "/channels/{id}", Summary: "Get a channel by ID, slug or alias", Tags: tags}, read,
		func(ctx context.Context, in *httpapi.ByID) (*httpapi.Versioned[Channel], error) {
			return httpapi.VersionedOf(s.Get(ctx, in.ID))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "update-channel", Method: http.MethodPut, Path: "/channels/{id}", Summary: "Change a channel",
		Description: "Turning it off stops collection and keeps its history.", Tags: tags}, manage,
		func(ctx context.Context, in *struct {
			httpapi.ByID
			humakit.IfMatchInput
			Body Input
		}) (*httpapi.Versioned[Channel], error) {
			return httpapi.VersionedOf(s.Update(ctx, in.ID, in.Body, httpapi.Matches[Channel](in.IfMatchInput)))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "update-channels", Method: http.MethodPost, Path: "/channels/bulk", Summary: "Turn several channels on or off, or tag them", Tags: tags}, manage,
		func(ctx context.Context, in *struct{ Body Bulk }) (*httpapi.List[Channel], error) {
			return httpapi.ListOf(s.UpdateMany(ctx, in.Body))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "discover-channels", Method: http.MethodPost, Path: "/providers/{id}/discover", Summary: "Ask a provider which channels it has",
		Description: "New channels are listed and stay off.", Tags: tags}, manage,
		func(ctx context.Context, in *httpapi.ByID) (*httpapi.Body[Discovery], error) {
			return httpapi.BodyOf(s.Discover(ctx, in.ID))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "delete-channel-history", Method: http.MethodDelete, Path: "/channels/{id}/history", Summary: "Delete everything collected for a channel",
		Description: "This cannot be undone. It also turns the channel off.", Tags: tags, DefaultStatus: http.StatusOK}, httpapi.Can(HistoryDelete),
		func(ctx context.Context, in *struct {
			httpapi.ByID
			Confirm string `query:"confirm" required:"true" doc:"The channel's slug"`
		}) (*httpapi.Versioned[Channel], error) {
			return httpapi.VersionedOf(s.DeleteHistory(ctx, in.ID, in.Confirm))
		})

	// Not tools: what limits MCP clients is not for them to change.
	limits, notTools := httpapi.Can(LimitTokens), map[string]any{mcpserver.ExtClass: "excluded"}
	httpapi.Add(ops, huma.Operation{OperationID: "list-token-limits", Method: http.MethodGet, Path: "/token-limits", Summary: "List which API tokens are limited to channels", Tags: tags, Extensions: notTools}, limits,
		func(ctx context.Context, _ *struct{}) (*httpapi.List[Limit], error) {
			return httpapi.ListOf(s.Limits(ctx))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "set-token-limit", Method: http.MethodPut, Path: "/token-limits/{token_id}", Summary: "Limit an API token, and so an MCP client, to channels",
		Description: "No channels and no days lift the limit. A token cannot change its own.", Tags: tags, Extensions: notTools}, limits,
		func(ctx context.Context, in *struct {
			TokenID string `path:"token_id"`
			Body    struct {
				Channels    []string `json:"channels" maxItems:"1000" doc:"IDs or slugs; empty: every channel"`
				HistoryDays int      `json:"history_days" minimum:"0" maximum:"36500" doc:"How many days back; 0: all"`
			}
		}) (*httpapi.Body[Limit], error) {
			return httpapi.BodyOf(s.SetLimit(ctx, in.TokenID, in.Body.Channels, in.Body.HistoryDays))
		})
}
