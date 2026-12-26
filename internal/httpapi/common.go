package httpapi

import (
	"regexp"
	"strings"

	"github.com/aurimasniekis/go-x/humakit"
)

// List is a complete, unpaged collection.
type List[T any] struct {
	Body struct {
		Items []T `json:"items"`
	}
}

// ListOf wraps the result of a service that lists.
func ListOf[T any](items []T, err error) (*List[T], error) {
	if err != nil {
		return nil, err
	}
	if items == nil {
		items = []T{}
	}
	out := &List[T]{}
	out.Body.Items = items
	return out, nil
}

// Body is an answer that is only a JSON document.
type Body[T any] struct{ Body T }

// BodyOf wraps the result of a service.
func BodyOf[T any](v T, err error) (*Body[T], error) {
	if err != nil {
		return nil, err
	}
	return &Body[T]{Body: v}, nil
}

// Versioned is a resource with the entity tag a later update must name.
type Versioned[T any] struct {
	ETag string `header:"ETag"`
	Body T
}

// VersionedOf wraps the result of a service that returns a resource.
func VersionedOf[T any](v T, err error) (*Versioned[T], error) {
	if err != nil {
		return nil, err
	}
	return &Versioned[T]{ETag: ETag(v), Body: v}, nil
}

// ETag is the entity tag of a resource: of its VersionOf when it has one,
// which covers less than all of it, and of the whole resource otherwise.
func ETag(v any) string {
	if o, ok := v.(interface{ VersionOf() any }); ok {
		return humakit.ETag(o.VersionOf())
	}
	return humakit.ETag(v)
}

// Matches returns the check that the stored resource is the one the caller
// based its update on.
func Matches[T any](in humakit.IfMatchInput) func(T) error {
	return func(cur T) error { return humakit.IfMatch(strongTags(in.IfMatch), ETag(cur)) }
}

// codedTag is a tag of ours, as humakit.ETag makes it, with the coding that
// Caddy appends when it compresses.
var codedTag = regexp.MustCompile(`^"([0-9a-f]{32})-(?:gzip|br|zstd|deflate)"$`)

// strongTags undoes what a compressing proxy did to the tags in an If-Match
// header. Cloudflare and nginx gzip weaken our ETag to W/"…", Caddy encode
// turns it into "…-gzip", -br or -zstd, and the browser sends that back. Our
// tags name a version of a resource, not the bytes sent, so an older one is
// still refused. This can go once humakit.IfMatch does it.
func strongTags(header string) string {
	tags := strings.Split(header, ",")
	for i, t := range tags {
		if t = strings.TrimSpace(t); strings.HasPrefix(t, `W/"`) {
			t = t[2:]
		}
		if m := codedTag.FindStringSubmatch(t); m != nil {
			t = `"` + m[1] + `"`
		}
		tags[i] = t
	}
	return strings.Join(tags, ",")
}

// ByID is the input of an operation on one resource.
type ByID struct {
	ID string `path:"id"`
}
