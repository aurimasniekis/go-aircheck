package musicbrainz

import (
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// The shapes of real answers, with made-up music.
const recordings = `{"recordings":[{"id":"r1","score":100,"title":"Tide of Light","length":201000,"isrcs":["LTABC2100001"],
	"artist-credit":[{"name":"Neon Harbour","joinphrase":" feat. ","artist":{"id":"a1","name":"Neon Harbour"}},{"name":"Mira Vale","artist":{"id":"a2","name":"Mira Vale"}}],
	"releases":[{"status":"Official","date":"2019","release-group":{"id":"g1","title":"Hits 2019","primary-type":"Album","secondary-types":["Compilation"]}},
		{"status":"Bootleg","date":"2017","release-group":{"id":"g2","title":"Live somewhere","primary-type":"Album"}},
		{"status":"Official","date":"2020","release-group":{"id":"g4","title":"Again","primary-type":"Album"}},
		{"status":"Official","date":"2018-05-04","release-group":{"id":"g3","title":"Tide of Light","primary-type":"Single"}}]},
	{"id":"r2","score":60,"title":"Tide of Light","artist-credit":[]}]}`

func client(t *testing.T, h http.HandlerFunc) *Client {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	c, err := New(provider.Config{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestRecordings(t *testing.T) {
	var query, agent string
	c := client(t, func(w http.ResponseWriter, r *http.Request) {
		query, agent = r.URL.Query().Get("query"), r.Header.Get("User-Agent")
		_, _ = fmt.Fprint(w, recordings)
	})
	list, err := c.SearchRecordings(t.Context(), `AC\DC`, `Say "hi" OR 1`)
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v, %v", list, err)
	}
	if query != `recording:"Say \"hi\" OR 1" AND artist:"AC\\DC"` {
		t.Errorf("query %s", query)
	}
	// MusicBrainz blocks clients that do not say what they are.
	if !strings.HasPrefix(agent, "AirCheck/") {
		t.Errorf("user agent %q", agent)
	}
	if r := list[0]; r.Artist != "Neon Harbour feat. Mira Vale" || r.ArtistID != "a1" || r.Album != "Tide of Light" || r.AlbumID != "g3" || r.AlbumType != "Single" || r.ReleasedOn != "2018-05-04" || r.ISRC != "LTABC2100001" {
		t.Errorf("recording %+v", r)
	}
	if r := list[1]; r.AlbumID != "" || r.ArtistID != "" {
		t.Errorf("without releases %+v", r)
	}
}

func TestArtistsAndErrors(t *testing.T) {
	status := http.StatusOK
	body := `{"artists":[{"id":"a1","score":100,"name":"Saulė Ray","country":"LT","disambiguation":"singer","aliases":[{"name":"Saule Ray"}]}]}`
	c := client(t, func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(status)
		_, _ = fmt.Fprint(w, body)
	})
	list, err := c.SearchArtists(t.Context(), "Saule Ray")
	if err != nil || len(list) != 1 || list[0].Aliases[0] != "Saule Ray" || list[0].Note != "singer" {
		t.Errorf("%+v, %v", list, err)
	}
	// It says 503 when it is asked too often or is busy: worth another try.
	status = http.StatusServiceUnavailable
	if _, err := c.SearchArtists(t.Context(), "x"); err == nil || errors.Is(err, provider.ErrNotFound) || errors.Is(err, provider.ErrInvalid) {
		t.Errorf("busy: %v", err)
	}
}

// TestBusy: while it is busy for everybody, a second later is often enough.
func TestBusy(t *testing.T) {
	asked := 0
	c := client(t, func(w http.ResponseWriter, _ *http.Request) {
		if asked++; asked < 3 {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		_, _ = fmt.Fprint(w, recordings)
	})
	if list, err := c.SearchRecordings(t.Context(), "Neon Harbour", "Tide of Light"); err != nil || len(list) != 2 || asked != 3 {
		t.Errorf("%d results after %d requests, %v", len(list), asked, err)
	}
}
