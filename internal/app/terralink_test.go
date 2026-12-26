package app_test

import (
	"net/http"
	"testing"

	"github.com/aurimasniekis/terraform-provider-terralink/sdk/conformance"
	"github.com/aurimasniekis/terraform-provider-terralink/sdk/linktest"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/httpapi"
)

func TestTerraLink(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	for _, q := range []string{
		`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0)`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, discovered_at, created_at, updated_at) VALUES ('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 0, 0, 0)`,
	} {
		if _, err := s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	admin.Token("history:read")
	var tokens []struct{ ID string }
	admin.Want(http.StatusOK, "GET", "/api/v1/auth/tokens", nil, &tokens)
	conditions := []any{map[string]any{"field": "genre", "values": []any{"Drama"}}, map[string]any{"field": "live", "not": true}}
	fixtures := conformance.Fixtures{Resources: map[string]conformance.ResourceFixture{
		"settings": {
			Create: map[string]any{"section": "general", "values": `{"instance_name":"Terraform"}`},
			Update: map[string]any{"section": "general", "values": `{"instance_name":"Terraform", "timezone":"Europe/Vilnius"}`},
		},
		"provider": {
			Create: map[string]any{"type": "tmdb", "secret": "key-1", "enabled": false},
			Update: map[string]any{"type": "tmdb", "secret": "key-2", "enabled": false, "name": "Films"},
		},
		"channel": {
			Create: map[string]any{"provider_ref": "tv", "external_id": "1", "tags": []any{"news"}},
			Update: map[string]any{"provider_ref": "tv", "external_id": "1", "favorite": true, "name": "First"},
		},
		"token_limit": {
			Create: map[string]any{"token_id": tokens[0].ID, "channels": []any{"chn_1"}},
			Update: map[string]any{"token_id": tokens[0].ID, "channels": []any{"chn_1"}, "history_days": 30},
		},
		"watchlist": {
			Create: map[string]any{"name": "Drama", "target": "television", "conditions": conditions},
			Update: map[string]any{"name": "Drama", "target": "television", "conditions": conditions[:1], "lead_minutes": []any{10, 60}, "channels": []any{"one"}, "match": "any"},
		},
		"webhook": {
			Create: map[string]any{"name": "Hook", "url": "https://hooks.example.com/a"},
			Update: map[string]any{"name": "Hook", "url": "https://hooks.example.com/b", "event_types": []any{"user.*"}, "secret_version": 2},
		},
	}}
	token := admin.Token("terralink:manage", "settings:read", "settings:manage", "webhooks:read", "webhooks:manage",
		"providers:read", "providers:manage", "channels:read", "channels:manage", "tokens:limit", "watchlists:read", "watchlists:manage")
	rep := linktest.Conformance(t, s.Handler(), "", s.Link(), fixtures, map[string]string{"Authorization": "Bearer " + token})
	passed := map[string]bool{}
	for _, r := range rep.Results {
		passed[r.Name] = passed[r.Name] || r.Status == conformance.Pass
	}
	for typ := range fixtures.Resources {
		for _, check := range []string{"create returns a conforming state that keeps planned values", "read returns the created instance",
			"update returns a conforming state that keeps planned values", "import by identity returns the instance"} {
			if !passed["resource "+typ+": "+check] {
				t.Errorf("%s: %q did not pass\n%s", typ, check, rep)
			}
		}
	}
	var info httpapi.TerraLinkInfo
	admin.Want(http.StatusOK, "GET", "/api/v1/terralink", nil, &info)
	if len(info.Resources) != len(fixtures.Resources) || info.Endpoint != s.URL {
		t.Errorf("%d resources are described, %d are tested", len(info.Resources), len(fixtures.Resources))
	}
	for _, r := range info.Resources {
		if len(r.Attributes) == 0 || r.Example == "" || r.ImportID == "" {
			t.Errorf("%s is not described: %+v", r.Name, r)
		}
	}

	// Destroying a channel turns it off and keeps it.
	var ch struct{ Enabled bool }
	admin.Want(http.StatusOK, "GET", "/api/v1/channels/one", nil, &ch)
	if ch.Enabled {
		t.Error("the destroyed channel is still collected")
	}

	// Without terralink:manage, or the resource's own permission, nothing runs.
	path := "/terralink/v1/links/" + s.Link().ID() + "/resources/settings/read"
	body := map[string]any{"protocol": "1", "contract": s.Link().Contract(), "prior": map[string]any{"section": "general"}}
	s.Anonymous().Want(http.StatusUnauthorized, "POST", path, body, nil)
	s.WithToken(admin.Token("settings:read", "settings:manage")).Want(http.StatusForbidden, "POST", path, body, nil)
	s.WithToken(admin.Token("terralink:manage")).Want(http.StatusForbidden, "POST", path, body, nil)
}
