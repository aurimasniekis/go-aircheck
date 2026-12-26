package sources

import (
	"context"

	"github.com/aurimasniekis/go-x/apperr"

	"github.com/aurimasniekis/terraform-provider-terralink/sdk/link"
	"github.com/aurimasniekis/terraform-provider-terralink/sdk/schema"

	"github.com/aurimasniekis/go-aircheck/internal/terralink"
)

type linkState struct {
	ID              string   `json:"id"`
	Slug            string   `json:"slug"`
	Name            string   `json:"name"`
	Type            string   `json:"type"`
	Enabled         bool     `json:"enabled"`
	Endpoint        string   `json:"endpoint"`
	Regions         []string `json:"regions"`
	IntervalSeconds int64    `json:"interval_seconds"`
	Secret          *string  `json:"secret"`
}

func linkOf(p Provider, prior linkState) linkState {
	return linkState{ID: p.ID, Slug: p.Slug, Name: p.Name, Type: p.Type, Enabled: p.Enabled, Endpoint: p.Endpoint, Regions: terralink.OptionalList(p.Regions, prior.Regions), IntervalSeconds: int64(p.IntervalSeconds), Secret: prior.Secret}
}

func (c linkState) input() Input {
	in := Input{Slug: c.Slug, Name: c.Name, Type: c.Type, Enabled: c.Enabled, Endpoint: c.Endpoint, Regions: c.Regions, IntervalSeconds: int(c.IntervalSeconds), Secret: terralink.Deref(c.Secret)}
	return in
}

func (s *Service) terralink(l *link.Link) error {
	text := schema.TypeString
	r := terralink.Resource[linkState]{
		Name: "a provider", See: Read, Change: Manage, Log: s.log,
		Schema: schema.Resource{
			Docs: schema.Docs{
				Summary: "A source of broadcasts or of metadata.", Category: "Collection",
				DescriptionMD: "Broadcast providers say what channels play and schedule; metadata providers know films, series and music. The token needs `terralink:manage` and `providers:manage`.",
				Examples: []schema.Example{{Title: "Television schedules", HCL: `resource "` + terralink.TypeName("provider") + `" "tv24" {
  type    = "tv24"
  regions = ["LT"]
  secret  = var.tv24_key
}`}},
				Notes: []schema.Note{{Kind: "warning", MD: "A provider whose channels have history is turned off when it is destroyed, not deleted. Creating it again turns it back on. The `secret` is kept in Terraform state."}},
			},
			Identity:  schema.Identity{Attributes: []string{"id"}, ImportIDDescription: "the provider's ID or slug"},
			Lifecycle: schema.Lifecycle{Update: true, Import: true},
			Attributes: map[string]*schema.Attribute{
				"id":               {Type: text, Computed: true, Stable: true, Description: "The provider's ID."},
				"type":             {Type: text, Required: true, ReplaceOnChange: true, Description: "power_hit_radio, tv24, tmdb, tvdb, musicbrainz or cover_art_archive."},
				"slug":             {Type: text, Optional: true, Computed: true, Description: "A unique short name; default: the type."},
				"name":             {Type: text, Optional: true, Computed: true, Description: "A name for people; default: the type's."},
				"enabled":          {Type: schema.TypeBool, Optional: true, Computed: true, Default: true, Description: "A provider that is off is not asked."},
				"endpoint":         {Type: text, Optional: true, Computed: true, Default: "", Description: "Another address than the provider's own."},
				"regions":          {Type: schema.TypeList, Element: &schema.TypeSpec{Type: text}, Optional: true, Description: "Regions to look for channels in, where the type has them."},
				"interval_seconds": {Type: schema.TypeInt64, Optional: true, Computed: true, Default: int64(0), Description: "How often to ask what is on; 0: the type's default."},
				"secret":           {Type: text, Optional: true, Sensitive: true, Description: "The API key. Null after an import; the stored one stays."},
			},
		},
		Create: func(ctx context.Context, c linkState) (linkState, error) {
			in := c.input()
			p, err := s.Create(ctx, in)
			if apperr.CodeOf(err) == apperr.CodeAlreadyExists {
				// One that a destroy only turned off.
				ref := in.Slug
				if ref == "" {
					ref = in.Type
				}
				if old, e := s.Get(ctx, ref); e == nil && old.Type == in.Type && !old.Enabled {
					if in.Slug == "" {
						in.Slug = old.Slug
					}
					p, err = s.Update(ctx, old.ID, in, nil)
				}
			}
			return linkOf(p, c), err
		},
		Read: func(ctx context.Context, c linkState) (linkState, error) {
			p, err := s.Get(ctx, c.ID)
			return linkOf(p, c), err
		},
		Update: func(ctx context.Context, c, prior linkState) (linkState, error) {
			in := c.input()
			in.ClearSecret = c.Secret == nil && prior.Secret != nil
			p, err := s.Update(ctx, prior.ID, in, nil)
			return linkOf(p, c), err
		},
		Delete: func(ctx context.Context, c linkState) error {
			err := s.Delete(ctx, c.ID)
			if apperr.CodeOf(err) != apperr.CodeConflict {
				return err
			}
			in := c.input()
			in.Enabled, in.Secret = false, ""
			_, err = s.Update(ctx, c.ID, in, nil)
			return err
		},
		Import: func(ctx context.Context, id string) (linkState, error) {
			p, err := s.Get(ctx, id)
			return linkOf(p, linkState{}), err
		},
	}
	return r.Add(l, "provider")
}
