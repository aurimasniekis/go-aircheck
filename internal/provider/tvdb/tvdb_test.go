package tvdb

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// upstream answers in the shapes of the API's documentation, with made-up
// titles. Tokens before the last one it gave are refused.
type upstream struct {
	logins int
	pin    string
}

func (u *upstream) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path == "/login" {
		var in struct{ APIKey, PIN string }
		_ = json.NewDecoder(r.Body).Decode(&in)
		if in.APIKey != "key" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		u.logins++
		u.pin = in.PIN
		_, _ = fmt.Fprintf(w, `{"status":"success","data":{"token":%q}}`, u.token())
		return
	}
	if r.Header.Get("Authorization") != "Bearer "+u.token() {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	switch r.URL.Path {
	case "/search":
		_, _ = fmt.Fprint(w, `{"data":[{"tvdb_id":"71","name":"Harbour Street","year":"2022","overview":"Four families.","image_url":"https://artworks.thetvdb.com/banners/a.jpg",
			"aliases":["Harbor St."],"translations":{"lit":"Uosto gatvė","eng":"Harbour Street"},"overviews":{"lit":"Keturios šeimos."}},
			{"tvdb_id":"72","name":"Elsewhere","year":"","image_url":"https://example.com/tracker.gif"}]}`)
	case "/series/71/extended":
		_, _ = fmt.Fprint(w, `{"data":{"name":"Harbour Street","image":"/banners/a.jpg","firstAired":"2022-03-14","originalLanguage":"eng","originalCountry":"usa","averageRuntime":50,"status":{"name":"Continuing"},
			"genres":[{"name":"Drama"},{"name":"Anime"}],"remoteIds":[{"id":"tt123","sourceName":"IMDB"},{"id":"9","sourceName":"TheMovieDB.com"},{"id":"x","sourceName":"Facebook"}],"contentRatings":[{"name":"TV-14","country":"usa"}],
			"characters":[{"name":"Edda","peopleId":5,"personName":"Mia Strand","peopleType":"Actor","sort":1},{"peopleId":6,"personName":"Ana Holt","peopleType":"Director"},{"peopleId":7,"personName":"Somebody","peopleType":"Guest Star"}],
			"seasons":[{"number":1,"type":{"type":"official"}},{"number":1,"type":{"type":"dvd"}}],
			"translations":{"nameTranslations":[{"language":"lit","name":"Uosto gatvė"}],"overviewTranslations":[{"language":"eng","overview":"Four families."}]}}}`)
	case "/series/71/episodes/default":
		next := ""
		if r.URL.Query().Get("page") == "0" {
			next = "more"
		}
		_, _ = fmt.Fprintf(w, `{"data":{"episodes":[{"id":%s1,"name":"Chapter","number":%s,"seasonNumber":1,"absoluteNumber":0},{"id":99,"name":"Special","number":1,"seasonNumber":0}]},"links":{"next":%q}}`,
			"1"+r.URL.Query().Get("page"), "1"+r.URL.Query().Get("page"), next)
	case "/series/71/episodes/default/lit":
		_, _ = fmt.Fprint(w, `{"data":{"episodes":[{"id":101,"name":"Pirmas"}]}}`)
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

func (u *upstream) token() string {
	return fmt.Sprintf("h.%s.%d", base64.RawURLEncoding.EncodeToString([]byte(`{"exp":4102444800}`)), u.logins)
}

func client(t *testing.T, secret string) (*Client, *upstream) {
	t.Helper()
	u := &upstream{}
	srv := httptest.NewServer(u)
	t.Cleanup(srv.Close)
	c, err := New(provider.Config{Endpoint: srv.URL, Secret: secret})
	if err != nil {
		t.Fatal(err)
	}
	return c, u
}

func TestLogin(t *testing.T) {
	c, u := client(t, "key:1234")
	if err := c.Validate(t.Context()); err != nil || u.pin != "1234" {
		t.Fatalf("pin %q, %v", u.pin, err)
	}
	for range 3 {
		if _, err := c.Search(t.Context(), metadata.Query{Kind: metadata.Show, Title: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	if u.logins != 1 {
		t.Errorf("%d logins, want the token to be kept", u.logins)
	}
	u.logins++ // the server forgets the token
	if _, err := c.Search(t.Context(), metadata.Query{Kind: metadata.Show, Title: "x"}); err != nil {
		t.Errorf("after the token was revoked: %v", err)
	}
	if bad, _ := client(t, "wrong"); bad.Validate(t.Context()) == nil {
		t.Error("a wrong key was accepted")
	}
}

func TestSearchAndDetails(t *testing.T) {
	c, _ := client(t, "key")
	list, err := c.Search(t.Context(), metadata.Query{Kind: metadata.Show, Title: "Uosto gatvė", Language: "lt-LT"})
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v, %v", list, err)
	}
	if a := list[0]; a.Title != "Uosto gatvė" || a.OriginalTitle != "Harbour Street" || a.Year != 2022 || a.Overview != "Keturios šeimos." || !slices.Contains(a.Titles, "Harbor St.") {
		t.Errorf("first %+v", a)
	}
	if list[1].PosterURL != "" {
		t.Errorf("a picture of another host: %s", list[1].PosterURL)
	}
	d, err := c.Details(t.Context(), metadata.Show, "71", []string{"lt-LT", "en-US"})
	if err != nil {
		t.Fatal(err)
	}
	if d.Title != "Uosto gatvė" || d.OriginalTitle != "Harbour Street" || d.Overview != "Four families." || d.Year != 2022 || d.Runtime != 50 || !d.Anime || d.Certification != "TV-14" || d.PosterURL != "https://artworks.thetvdb.com/banners/a.jpg" {
		t.Errorf("details %+v", d)
	}
	if len(d.IDs) != 3 || len(d.Credits) != 2 || len(d.Seasons) != 1 || len(d.Ratings) != 0 {
		t.Errorf("%d ids, %d credits, %d seasons, %d ratings", len(d.IDs), len(d.Credits), len(d.Seasons), len(d.Ratings))
	}
	if _, err := c.Details(t.Context(), metadata.Show, "../login", nil); err == nil {
		t.Error("a path was taken for a number")
	}
}

func TestEpisodes(t *testing.T) {
	c, _ := client(t, "key")
	list, err := c.Episodes(t.Context(), "71", 1, []string{"lt-LT"})
	if err != nil || len(list) != 2 {
		t.Fatalf("%+v, %v", list, err)
	}
	if list[0].Title != "Pirmas" || list[1].Title != "Chapter" || list[0].Absolute != nil {
		t.Errorf("episodes %+v", list)
	}
}
