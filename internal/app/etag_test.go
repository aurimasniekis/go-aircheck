package app_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
)

// A compressing proxy weakens the entity tag. Saving must work all the same.
func TestSaveBehindCompressingProxy(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	created := func(path string, body map[string]any) string {
		t.Helper()
		var r struct{ ID string }
		admin.Want(http.StatusCreated, "POST", path, body, &r)
		return path + "/" + r.ID
	}

	provider := map[string]any{"type": "tv24", "enabled": false, "regions": []string{"lt"}}
	admin.PutCompressed(http.StatusOK, created("/api/v1/providers", provider), provider, nil)
	watchlist := map[string]any{"name": "Finals", "enabled": true, "rule": map[string]any{"target": "television", "conditions": []map[string]any{{"field": "title", "op": "contains", "values": []string{"final"}}}}}
	admin.PutCompressed(http.StatusOK, created("/api/v1/watchlists", watchlist), watchlist, nil)
	webhook := map[string]any{"name": "all", "url": "https://hooks.example.com/x", "enabled": true, "event_types": []string{"user.*"}}
	admin.PutCompressed(http.StatusOK, created("/api/v1/webhooks", webhook), webhook, nil)
	user := newUser("bob", "viewer")
	admin.PutCompressed(http.StatusOK, created("/api/v1/users", user), user, nil)

	// Channels and media need collected data: their packages test them.
	want := []string{"/channels/{id}", "/media/{id}", "/providers/{id}", "/users/{id}", "/watchlists/{id}", "/webhooks/{id}"}
	var got []string
	for path, item := range s.API.OpenAPI().Paths {
		if item.Put == nil {
			continue
		}
		for _, p := range item.Put.Parameters {
			switch {
			case p.Name != "If-Match":
			case strings.HasPrefix(path, "/settings/"):
				path = "/api/v1" + path
				var current map[string]any
				admin.Want(http.StatusOK, "GET", path, nil, &current)
				admin.PutCompressed(http.StatusOK, path, current, nil)
			default:
				got = append(got, path)
			}
		}
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("versioned resources: %v; add a PutCompressed test for a new one and list it here", got)
	}
}

// Dropping the W/ must not let an update overwrite a newer version.
func TestIfMatch(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	var u user
	old := admin.Want(http.StatusCreated, "POST", "/api/v1/users", newUser("bob", "viewer"), &u).Get("ETag")
	path, change := "/api/v1/users/"+u.ID, map[string]any{"username": "bob", "roles": []string{"editor"}}
	put := func(status int, ifMatch string) string {
		t.Helper()
		return admin.Want(status, "PUT", path, change, nil, http.Header{"If-Match": {ifMatch}}).Get("ETag")
	}
	current := put(http.StatusOK, old)

	put(http.StatusPreconditionFailed, old)
	put(http.StatusPreconditionFailed, "W/"+old)
	put(http.StatusPreconditionFailed, `W/"other", `+old)
	put(http.StatusPreconditionRequired, "")
	put(http.StatusOK, `"other", W/`+current)
	put(http.StatusOK, "*")
}
