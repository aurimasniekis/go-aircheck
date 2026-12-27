package terralink

import (
	"context"
	"log/slog"

	"github.com/aurimasniekis/go-x/auth/rbac"

	"github.com/aurimasniekis/terraform-provider-terralink/sdk/link"
	"github.com/aurimasniekis/terraform-provider-terralink/sdk/schema"
)

// Resource is a resource whose Terraform state is an S. The functions call
// the module's service, which checks and records like the API does.
type Resource[S any] struct {
	Name   string // for messages: "a channel"
	Schema schema.Resource
	See    rbac.Permission
	Change rbac.Permission
	Log    *slog.Logger

	Create func(ctx context.Context, planned S) (S, error)
	Read   func(ctx context.Context, prior S) (S, error)
	Update func(ctx context.Context, planned, prior S) (S, error)
	Delete func(ctx context.Context, prior S) error
	Import func(ctx context.Context, id string) (S, error)
}

// Add puts the resource on the Link under id.
func (r Resource[S]) Add(l *link.Link, id string) error {
	return l.Resource(id, r.Schema, handler[S]{r})
}

// TypeName is what the resource id is called in Terraform, for examples.
func TypeName(id string) string { return typeName(id) }

type handler[S any] struct{ r Resource[S] }

func (h handler[S]) state(ctx context.Context, what string, s S, err error) (S, error) {
	return s, Fail(ctx, h.r.Log, what+" "+h.r.Name, err, h.r.Schema.Attributes)
}

func (h handler[S]) Create(ctx context.Context, req *link.CreateRequest) (*link.CreateResponse, error) {
	ctx, err := Allow(ctx, h.r.Change)
	if err != nil {
		return nil, err
	}
	var planned S
	if err := req.Planned.Decode(&planned); err != nil {
		return nil, err
	}
	s, err := h.r.Create(ctx, planned)
	if s, err = h.state(ctx, "create", s, err); err != nil {
		return nil, err
	}
	return &link.CreateResponse{State: s}, nil
}

func (h handler[S]) Read(ctx context.Context, req *link.ReadRequest) (*link.ReadResponse, error) {
	ctx, err := Allow(ctx, h.r.See)
	if err != nil {
		return nil, err
	}
	var prior S
	if err := req.Prior.Decode(&prior); err != nil {
		return nil, err
	}
	s, err := h.r.Read(ctx, prior)
	if s, err = h.state(ctx, "read", s, err); err != nil {
		return nil, err
	}
	return &link.ReadResponse{State: s}, nil
}

func (h handler[S]) Update(ctx context.Context, req *link.UpdateRequest) (*link.UpdateResponse, error) {
	ctx, err := Allow(ctx, h.r.Change)
	if err != nil {
		return nil, err
	}
	var planned, prior S
	if err := req.Planned.Decode(&planned); err != nil {
		return nil, err
	}
	if err := req.Prior.Decode(&prior); err != nil {
		return nil, err
	}
	s, err := h.r.Update(ctx, planned, prior)
	if s, err = h.state(ctx, "change", s, err); err != nil {
		return nil, err
	}
	return &link.UpdateResponse{State: s}, nil
}

func (h handler[S]) Delete(ctx context.Context, req *link.DeleteRequest) error {
	ctx, err := Allow(ctx, h.r.Change)
	if err != nil {
		return err
	}
	var prior S
	if err := req.Prior.Decode(&prior); err != nil {
		return err
	}
	return Fail(ctx, h.r.Log, "remove "+h.r.Name, h.r.Delete(ctx, prior), h.r.Schema.Attributes)
}

func (h handler[S]) Import(ctx context.Context, req *link.ImportRequest) (*link.ImportResponse, error) {
	ctx, err := Allow(ctx, h.r.See)
	if err != nil {
		return nil, err
	}
	s, err := h.r.Import(ctx, req.ID)
	if s, err = h.state(ctx, "import", s, err); err != nil {
		return nil, err
	}
	return &link.ImportResponse{State: s}, nil
}
