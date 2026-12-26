package channels

import (
	"context"

	"github.com/aurimasniekis/go-x/apperr"

	"github.com/aurimasniekis/terraform-provider-terralink/sdk/link"
	"github.com/aurimasniekis/terraform-provider-terralink/sdk/schema"

	"github.com/aurimasniekis/go-aircheck/internal/terralink"
)

type channelState struct {
	ID         string   `json:"id"`
	Provider   string   `json:"provider_ref"`
	ExternalID string   `json:"external_id"`
	Slug       string   `json:"slug"`
	Name       string   `json:"name"`
	Timezone   string   `json:"timezone"`
	Favorite   bool     `json:"favorite"`
	Tags       []string `json:"tags"`
	Enrich     bool     `json:"enrich"`
	Publish    bool     `json:"publish"`
}

func channelOf(c Channel, prior channelState) channelState {
	return channelState{ID: c.ID, Provider: prior.Provider, ExternalID: c.ExternalID, Slug: c.Slug, Name: c.Name, Timezone: c.Timezone, Favorite: c.Favorite, Tags: terralink.OptionalList(c.Tags, prior.Tags), Enrich: c.Enrich, Publish: c.Publish}
}

func (c channelState) merge(cur Channel) Input {
	in := cur.Input()
	in.Enabled, in.Favorite, in.Tags, in.Enrich, in.Publish = true, c.Favorite, c.Tags, c.Enrich, c.Publish
	if c.Slug != "" {
		in.Slug = c.Slug
	}
	if c.Name != "" {
		in.Name = c.Name
	}
	if c.Timezone != "" {
		in.Timezone = c.Timezone
	}
	return in
}

func (s *Service) terralink(l *link.Link) error {
	text := schema.TypeString
	words := &schema.TypeSpec{Type: text}
	channel := terralink.Resource[channelState]{
		Name: "a channel", See: Read, Change: Manage, Log: s.log,
		Schema: schema.Resource{
			Docs: schema.Docs{
				Summary: "A channel that is collected.", Category: "Collection",
				DescriptionMD: "Providers list the channels; this resource takes over one of them. It asks the provider when the channel is not known yet. The token needs `terralink:manage` and `channels:manage`.",
				Examples: []schema.Example{{Title: "A television channel", HCL: `resource "` + terralink.TypeName("channel") + `" "news" {
  provider_ref = ` + terralink.TypeName("provider") + `.tv24.slug
  external_id  = "123"
  favorite     = true
  tags         = ["news"]
}`}},
				Notes: []schema.Note{{Kind: "note", MD: "Destroying it turns collection off. The history stays: only a person can delete that, in the web interface."}},
			},
			Identity:  schema.Identity{Attributes: []string{"id"}, ImportIDDescription: "the channel's ID or slug"},
			Lifecycle: schema.Lifecycle{Update: true, Import: true},
			Attributes: map[string]*schema.Attribute{
				"id":           {Type: text, Computed: true, Stable: true, Description: "The channel's ID."},
				"provider_ref": {Type: text, Required: true, ReplaceOnChange: true, Description: "ID or slug of its provider."},
				"external_id":  {Type: text, Required: true, ReplaceOnChange: true, Description: "What the provider calls it."},
				"slug":         {Type: text, Optional: true, Computed: true, Description: "A short name for addresses. A former one keeps working."},
				"name":         {Type: text, Optional: true, Computed: true, Description: "A name for people; default: the provider's."},
				"timezone":     {Type: text, Optional: true, Computed: true, Description: "Such as Europe/Vilnius; default: the region's."},
				"favorite":     {Type: schema.TypeBool, Optional: true, Computed: true, Default: false, Description: "Shown first, and announced when programmes start."},
				"tags":         {Type: schema.TypeSet, Element: words, Optional: true, Description: "Labels to filter by."},
				"enrich":       {Type: schema.TypeBool, Optional: true, Computed: true, Default: true, Description: "Whether to look for metadata of what it broadcasts."},
				"publish":      {Type: schema.TypeBool, Optional: true, Computed: true, Default: true, Description: "Whether its broadcasts are published as events."},
			},
		},
		Create: func(ctx context.Context, c channelState) (channelState, error) {
			cur, err := s.byExternal(ctx, c.Provider, c.ExternalID)
			if apperr.CodeOf(err) == apperr.CodeNotFound {
				if _, err := s.Discover(ctx, c.Provider); err != nil {
					return c, err
				}
				cur, err = s.byExternal(ctx, c.Provider, c.ExternalID)
			}
			if err != nil {
				return c, err
			}
			out, err := s.Update(ctx, cur.ID, c.merge(cur), nil)
			return channelOf(out, c), err
		},
		Read: func(ctx context.Context, c channelState) (channelState, error) {
			cur, err := s.Get(ctx, c.ID)
			if err == nil && !cur.Enabled {
				// The resource is the collecting, not the channel.
				err = apperr.New(apperr.CodeNotFound, "%s is not collected", cur.Name)
			}
			return channelOf(cur, c), err
		},
		Update: func(ctx context.Context, c, prior channelState) (channelState, error) {
			cur, err := s.Get(ctx, prior.ID)
			if err != nil {
				return c, err
			}
			out, err := s.Update(ctx, cur.ID, c.merge(cur), nil)
			return channelOf(out, c), err
		},
		Delete: func(ctx context.Context, c channelState) error {
			cur, err := s.Get(ctx, c.ID)
			if err != nil {
				return err
			}
			in := cur.Input()
			in.Enabled = false
			_, err = s.Update(ctx, cur.ID, in, nil)
			return err
		},
		Import: func(ctx context.Context, id string) (channelState, error) {
			cur, err := s.Get(ctx, id)
			return channelOf(cur, channelState{Provider: cur.ProviderID}), err
		},
	}
	if err := channel.Add(l, "channel"); err != nil {
		return err
	}
	limit := terralink.Resource[limitState]{
		Name: "a token limit", See: LimitTokens, Change: LimitTokens, Log: s.log,
		Schema: schema.Resource{
			Docs: schema.Docs{
				Summary: "Limits an API token, and so an MCP client, to channels and recent history.", Category: "Access",
				DescriptionMD: "The token itself is created in the web interface. The token Terraform uses needs `terralink:manage` and `tokens:limit`, and cannot limit itself.",
				Examples: []schema.Example{{Title: "An assistant that sees one station", HCL: `resource "` + terralink.TypeName("token_limit") + `" "assistant" {
  token_id     = "tok_..."
  channels     = [` + terralink.TypeName("channel") + `.radio.id]
  history_days = 30
}`}},
			},
			Identity:  schema.Identity{Attributes: []string{"token_id"}, ImportIDDescription: "the token's ID"},
			Lifecycle: schema.Lifecycle{Update: true, Import: true},
			Attributes: map[string]*schema.Attribute{
				"token_id":     {Type: text, Required: true, ReplaceOnChange: true, Description: "The API token."},
				"channels":     {Type: schema.TypeSet, Element: words, Optional: true, Description: "IDs of the channels it may read; unset: every one."},
				"history_days": {Type: schema.TypeInt64, Optional: true, Computed: true, Default: int64(0), Description: "How far back it may read; 0: everything."},
			},
		},
		Create: func(ctx context.Context, c limitState) (limitState, error) { return s.applyLimit(ctx, c) },
		Read: func(ctx context.Context, c limitState) (limitState, error) {
			return s.readLimit(ctx, c)
		},
		Update: func(ctx context.Context, c, _ limitState) (limitState, error) { return s.applyLimit(ctx, c) },
		Delete: func(ctx context.Context, c limitState) error {
			_, err := s.SetLimit(ctx, c.TokenID, nil, 0)
			return err
		},
		Import: func(ctx context.Context, id string) (limitState, error) {
			return s.readLimit(ctx, limitState{TokenID: id})
		},
	}
	return limit.Add(l, "token_limit")
}

type limitState struct {
	TokenID     string   `json:"token_id"`
	Channels    []string `json:"channels"`
	HistoryDays int64    `json:"history_days"`
}

func (s *Service) applyLimit(ctx context.Context, c limitState) (limitState, error) {
	if len(c.Channels) == 0 && c.HistoryDays == 0 {
		return c, apperr.New(apperr.CodeInvalid, "set channels or history_days: without both there is no limit")
	}
	l, err := s.SetLimit(ctx, c.TokenID, c.Channels, int(c.HistoryDays))
	return limitState{c.TokenID, terralink.OptionalList(l.Channels, c.Channels), int64(l.HistoryDays)}, err
}

func (s *Service) readLimit(ctx context.Context, c limitState) (limitState, error) {
	l, err := limit(ctx, s.st.Read(), c.TokenID)
	if err == nil && len(l.Channels) == 0 && l.HistoryDays == 0 {
		err = apperr.New(apperr.CodeNotFound, "the token has no limit")
	}
	return limitState{c.TokenID, terralink.OptionalList(l.Channels, c.Channels), int64(l.HistoryDays)}, err
}

// byExternal finds a channel by what its provider calls it.
func (s *Service) byExternal(ctx context.Context, providerRef, externalID string) (Channel, error) {
	p, err := s.sources.Get(ctx, providerRef)
	if err != nil {
		return Channel{}, err
	}
	var id string
	err = s.st.Read().QueryRowContext(ctx, `SELECT coalesce((SELECT id FROM channels WHERE provider_id = ? AND external_id = ?), '')`, p.ID, externalID).Scan(&id)
	if err == nil && id == "" {
		err = apperr.New(apperr.CodeNotFound, "%s has no channel %q", p.Name, externalID)
	}
	if err != nil {
		return Channel{}, err
	}
	return s.Get(ctx, id)
}
