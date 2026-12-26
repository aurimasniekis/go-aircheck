package coverart

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	known   = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
	unknown = "00000000-0000-0000-0000-000000000000"
)

func TestCover(t *testing.T) {
	followed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/picture":
			followed = true
		case strings.Contains(r.URL.Path, known):
			http.Redirect(w, r, "/picture", http.StatusTemporaryRedirect)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	c, err := New(provider.Config{Endpoint: srv.URL + "/"})
	if err != nil {
		t.Fatal(err)
	}
	if err := c.Validate(t.Context()); err != nil {
		t.Error(err)
	}
	if got, err := c.Cover(t.Context(), known); err != nil || got != srv.URL+"/release-group/"+known+"/front-250" {
		t.Errorf("%q, %v", got, err)
	}
	if followed {
		t.Error("the picture was downloaded only to see whether there is one")
	}
	if _, err := c.Cover(t.Context(), unknown); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("without a cover: %v", err)
	}
	if _, err := c.Cover(t.Context(), "../../admin"); !errors.Is(err, provider.ErrInvalid) {
		t.Errorf("not an ID: %v", err)
	}
}
