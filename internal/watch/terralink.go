package watch

import (
	"context"

	"github.com/aurimasniekis/terraform-provider-terralink/sdk/link"
	"github.com/aurimasniekis/terraform-provider-terralink/sdk/schema"

	"github.com/aurimasniekis/go-aircheck/internal/terralink"
)

type linkCondition struct {
	Field  string   `json:"field"`
	Op     string   `json:"op"`
	Values []string `json:"values"`
	Not    bool     `json:"not"`
}

type linkState struct {
	ID              string          `json:"id"`
	Slug            string          `json:"slug"`
	Name            string          `json:"name"`
	Enabled         bool            `json:"enabled"`
	Target          string          `json:"target"`
	Match           string          `json:"match"`
	Conditions      []linkCondition `json:"conditions"`
	Channels        []string        `json:"channels"`
	LeadMinutes     []int64         `json:"lead_minutes"`
	CooldownMinutes int64           `json:"cooldown_minutes"`
}

func linkOf(w Watchlist, prior linkState) linkState {
	out := linkState{ID: w.ID, Slug: w.Slug, Name: w.Name, Enabled: w.Enabled, Target: w.Rule.Target, Match: w.Rule.Match, Channels: terralink.OptionalList(w.Rule.Channels, prior.Channels), CooldownMinutes: int64(w.Rule.CooldownMinutes)}
	for i, c := range w.Rule.Conditions {
		var before []string
		if i < len(prior.Conditions) {
			before = prior.Conditions[i].Values
		}
		out.Conditions = append(out.Conditions, linkCondition{c.Field, c.Op, terralink.OptionalList(c.Values, before), c.Not})
	}
	var leads []int64
	for _, m := range w.Rule.LeadMinutes {
		leads = append(leads, int64(m))
	}
	out.LeadMinutes = terralink.OptionalList(leads, prior.LeadMinutes)
	return out
}

func (c linkState) input() Input {
	in := Input{Slug: c.Slug, Name: c.Name, Enabled: c.Enabled, Rule: Rule{Target: c.Target, Match: c.Match, Channels: c.Channels, CooldownMinutes: int(c.CooldownMinutes)}}
	for _, x := range c.Conditions {
		in.Rule.Conditions = append(in.Rule.Conditions, Condition(x))
	}
	for _, m := range c.LeadMinutes {
		in.Rule.LeadMinutes = append(in.Rule.LeadMinutes, int(m))
	}
	return in
}

func (s *Service) terralink(l *link.Link) error {
	text := schema.TypeString
	words := &schema.TypeSpec{Type: text}
	r := terralink.Resource[linkState]{
		Name: "a watchlist", See: Read, Change: Manage, Log: s.log,
		Schema: schema.Resource{
			Docs: schema.Docs{
				Summary: "Tells when something is scheduled or played.", Category: "Events",
				DescriptionMD: "Matches are published as `watchlist.matched`, `watchlist.upcoming` and `watchlist.updated`. The token needs `terralink:manage` and `watchlists:manage`.",
				Examples: []schema.Example{{Title: "Good science fiction in the evening", HCL: `resource "` + terralink.TypeName("watchlist") + `" "scifi" {
  name   = "Science fiction"
  target = "television"
  conditions = [
    { field = "genre", values = ["Science Fiction"] },
    { field = "rating", op = "at_least", values = ["7"] },
    { field = "time", values = ["18:00-23:59"] },
  ]
  lead_minutes = [60]
}`}},
			},
			Identity:  schema.Identity{Attributes: []string{"id"}, ImportIDDescription: "the watchlist's ID or slug"},
			Lifecycle: schema.Lifecycle{Update: true, Import: true},
			Attributes: map[string]*schema.Attribute{
				"id":      {Type: text, Computed: true, Stable: true, Description: "The watchlist's ID."},
				"slug":    {Type: text, Optional: true, Computed: true, Description: "A unique short name; default: from the name."},
				"name":    {Type: text, Required: true, Description: "A name for people."},
				"enabled": {Type: schema.TypeBool, Optional: true, Computed: true, Default: true, Description: "One that is off matches nothing."},
				"target":  {Type: text, Required: true, Validators: &schema.Validators{OneOf: []string{Television, Radio}}, Description: "What it looks at."},
				"match":   {Type: text, Optional: true, Computed: true, Default: "all", Validators: &schema.Validators{OneOf: []string{"all", "any"}}, Description: "Whether all conditions must hold, or one is enough."},
				"conditions": {Type: schema.TypeNested, Nesting: "list", Required: true, Description: "What to look for.", Attributes: map[string]*schema.Attribute{
					"field":  {Type: text, Required: true, Description: "title, category, genre, person, media, rating, year, live, premiere, time, weekday, tag, artist or track."},
					"op":     {Type: text, Optional: true, Computed: true, Default: "is", Validators: &schema.Validators{OneOf: []string{"is", "contains", "at_least", "at_most"}}, Description: "How to compare. rating needs at_least or at_most."},
					"values": {Type: schema.TypeList, Element: words, Optional: true, Description: "Any of these."},
					"not":    {Type: schema.TypeBool, Optional: true, Computed: true, Default: false, Description: "The opposite."},
				}},
				"channels":         {Type: schema.TypeSet, Element: words, Optional: true, Description: "Only these channels, by slug or ID."},
				"lead_minutes":     {Type: schema.TypeSet, Element: &schema.TypeSpec{Type: schema.TypeInt64}, Optional: true, Description: "Reminders this long before the start."},
				"cooldown_minutes": {Type: schema.TypeInt64, Optional: true, Computed: true, Default: int64(0), Description: "Stay quiet about the same programme or track this long."},
			},
		},
		Create: func(ctx context.Context, c linkState) (linkState, error) {
			w, err := s.Create(ctx, c.input())
			return linkOf(w, c), err
		},
		Read: func(ctx context.Context, c linkState) (linkState, error) {
			w, err := s.Get(ctx, c.ID)
			return linkOf(w, c), err
		},
		Update: func(ctx context.Context, c, prior linkState) (linkState, error) {
			w, err := s.Update(ctx, prior.ID, c.input(), nil)
			return linkOf(w, c), err
		},
		Delete: func(ctx context.Context, c linkState) error { return s.Delete(ctx, c.ID) },
		Import: func(ctx context.Context, id string) (linkState, error) {
			w, err := s.Get(ctx, id)
			return linkOf(w, linkState{}), err
		},
	}
	return r.Add(l, "watchlist")
}
