package sources_test

import (
	"net/http"
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
)

// TestKey: a provider that needs a key is not turned on without one, and never
// gives it back.
func TestKey(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	in := map[string]any{"type": "tmdb", "enabled": true}
	admin.Want(http.StatusUnprocessableEntity, "POST", "/api/v1/providers", in, nil)
	in["enabled"] = false
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", in, nil)

	path := "/api/v1/providers/tmdb"
	in["enabled"], in["slug"], in["name"] = true, "tmdb", "TMDB"
	admin.Put(http.StatusUnprocessableEntity, path, in, nil)
	in["secret"] = "a.b.c"
	var p sources.Provider
	admin.Put(http.StatusOK, path, in, &p)
	if !p.HasSecret || !p.Enabled {
		t.Errorf("with a key: %+v", p)
	}
	delete(in, "secret") // the stored one stays
	admin.Put(http.StatusOK, path, in, nil)
	var raw map[string]any
	admin.Want(http.StatusOK, "GET", path, nil, &raw)
	if raw["has_secret"] != true || raw["secret"] != nil {
		t.Errorf("reading it: %v", raw)
	}
	in["clear_secret"] = true
	admin.Put(http.StatusUnprocessableEntity, path, in, nil)
}
