package sources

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
)

// Permissions of the module.
//
//nolint:gochecknoglobals // read-only definitions
var (
	Read   = rbac.Permission{Object: "providers", Action: "read"}
	Manage = rbac.Permission{Object: "providers", Action: "manage"}
)

// Module returns the feature.
func (s *Service) Module() modules.Module {
	return modules.Module{
		ID: "providers",
		Permissions: []identity.Permission{
			{Permission: Read, Label: "See providers and whether they work", From: identity.RoleViewer},
			{Permission: Manage, Label: "Add, change and test providers", From: identity.RoleAdmin},
		},
		Operations: s.operations,
		TerraLink:  s.terralink,
		Kinds:      map[string]rbac.Permission{kind: Read},
		Events: []publish.EventType{
			{Name: "provider.created", Description: "A provider was added."},
			{Name: "provider.updated", Description: "A provider was changed."},
			{Name: "provider.deleted", Description: "A provider was removed."},
			{Name: "provider.degraded", Description: "A provider failed several times in a row."},
			{Name: "provider.recovered", Description: "A provider that failed answers again."},
		},
	}
}

func (s *Service) operations(ops *httpapi.Operations) {
	read, manage, tags := httpapi.Can(Read), httpapi.Can(Manage), []string{"Providers"}
	httpapi.Add(ops, huma.Operation{OperationID: "list-provider-types", Method: http.MethodGet, Path: "/provider-types", Summary: "List the types of providers that can be added", Tags: tags}, read,
		func(context.Context, *struct{}) (*httpapi.List[Type], error) { return httpapi.ListOf(s.types, nil) })
	httpapi.Add(ops, huma.Operation{OperationID: "list-providers", Method: http.MethodGet, Path: "/providers", Summary: "List providers and whether they work", Tags: tags}, read,
		func(ctx context.Context, in *struct {
			Family string `query:"family" enum:"broadcast,metadata" doc:"Leave out for both"`
		}) (*httpapi.List[Provider], error) {
			return httpapi.ListOf(s.List(ctx, in.Family))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "get-provider", Method: http.MethodGet, Path: "/providers/{id}", Summary: "Get a provider by ID or slug", Tags: tags}, read,
		func(ctx context.Context, in *httpapi.ByID) (*httpapi.Versioned[Provider], error) {
			return httpapi.VersionedOf(s.Get(ctx, in.ID))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "create-provider", Method: http.MethodPost, Path: "/providers", Summary: "Add a provider", Tags: tags, DefaultStatus: http.StatusCreated}, manage,
		func(ctx context.Context, in *struct{ Body Input }) (*httpapi.Versioned[Provider], error) {
			return httpapi.VersionedOf(s.Create(ctx, in.Body))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "update-provider", Method: http.MethodPut, Path: "/providers/{id}", Summary: "Replace a provider's configuration",
		Description: "Without a secret, the stored key stays.", Tags: tags}, manage,
		func(ctx context.Context, in *struct {
			httpapi.ByID
			humakit.IfMatchInput
			Body Input
		}) (*httpapi.Versioned[Provider], error) {
			return httpapi.VersionedOf(s.Update(ctx, in.ID, in.Body, httpapi.Matches[Provider](in.IfMatchInput)))
		})
	httpapi.Add(ops, huma.Operation{OperationID: "delete-provider", Method: http.MethodDelete, Path: "/providers/{id}", Summary: "Remove a provider",
		Description: "Refused while its channels have history: disable it instead.", Tags: tags}, manage,
		func(ctx context.Context, in *httpapi.ByID) (*struct{}, error) { return nil, s.Delete(ctx, in.ID) })
	httpapi.Add(ops, huma.Operation{OperationID: "test-provider", Method: http.MethodPost, Path: "/providers/{id}/test", Summary: "Check that a provider can be reached with its key", Tags: tags}, manage,
		func(ctx context.Context, in *httpapi.ByID) (*httpapi.Body[TestResult], error) {
			return httpapi.BodyOf(s.Test(ctx, in.ID))
		})
}
