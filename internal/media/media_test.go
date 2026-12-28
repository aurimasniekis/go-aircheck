package media_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/media"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// tmdb is a fake with invented films in the shape of TMDB's answers.
type tmdb struct {
	down     atomic.Bool
	searches atomic.Int64
	title    atomic.Value // of film 603, when it has changed
}

func (f *tmdb) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	answer := func(v any) { _ = json.NewEncoder(w).Encode(v) }
	type m = map[string]any
	if r.Header.Get("Authorization") != "Bearer a.b.c" {
		w.WriteHeader(http.StatusUnauthorized)
		return
	}
	if f.down.Load() {
		w.WriteHeader(http.StatusServiceUnavailable)
		return
	}
	switch r.URL.Path {
	case "/configuration":
		answer(m{"images": m{"secure_base_url": "https://image.tmdb.org/t/p/"}})
	case "/search/movie":
		f.searches.Add(1)
		if strings.Contains(r.URL.Query().Get("query"), "iemos") {
			answer(m{"results": []m{
				{"id": 603, "title": "Winter Tale", "original_title": "Žiemos pasaka", "release_date": "2020-01-05", "poster_path": "/w.jpg", "popularity": 5},
				{"id": 604, "title": "Žiemos pasaka", "original_title": "Žiemos pasaka", "release_date": "1996-01-05", "popularity": 50},
			}})
			return
		}
		answer(m{"results": []m{}})
	case "/movie/603":
		title, ok := f.title.Load().(string)
		if !ok {
			title = "Winter Tale"
		}
		answer(m{"id": 603, "title": title, "original_title": "Žiemos pasaka", "original_language": "lt", "release_date": "2020-01-05", "overview": "Snow.", "poster_path": "/w.jpg", "vote_count": 0, "vote_average": 0.0,
			"genres": []m{{"id": 1, "name": "Drama"}}, "credits": m{"cast": []m{{"id": 7, "name": "Ona Onaitė", "character": "Queen", "order": 0}}, "crew": []m{{"id": 8, "name": "Jonas Jonaitis", "job": "Director"}}},
			"external_ids": m{"imdb_id": "tt0000603"}})
	case "/movie/604":
		answer(m{"id": 604, "title": "Žiemos pasaka", "original_title": "Žiemos pasaka", "release_date": "1996-01-05", "vote_count": 10, "vote_average": 7.5})
	case "/search/tv":
		answer(m{"results": []m{{"id": 603, "name": "Family Tree", "original_name": "Šeimos medis", "first_air_date": "2023-01-05"}}})
	case "/tv/603":
		answer(m{"id": 603, "name": "Family Tree", "original_name": "Šeimos medis", "original_language": "lt", "first_air_date": "2023-01-05", "vote_count": 12, "vote_average": 8.1, "seasons": []m{{"season_number": 1, "name": "Season 1", "episode_count": 2}}})
	case "/tv/603/season/1":
		answer(m{"episodes": []m{{"id": 1, "season_number": 1, "episode_number": 1, "name": "Pilot"}, {"id": 2, "season_number": 1, "episode_number": 2, "name": "Second"}}})
	default:
		w.WriteHeader(http.StatusNotFound)
	}
}

var now = time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)

func setup(t *testing.T) (*apptest.Server, *apptest.Client, *tmdb) {
	t.Helper()
	f := &tmdb{}
	up := httptest.NewServer(f)
	t.Cleanup(up.Close)
	s := apptest.New(t)
	for _, q := range []string{
		`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0), ('prv_2', 'tv2', 'TV 2', 'broadcast', 'tv24', 0, 0)`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES
			('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 1, 0, 0, 0), ('chn_2', 'two', 'prv_1', '2', 'Two', 'Two', 'television', 'Europe/Vilnius', 1, 0, 0, 0),
			('chn_3', 'three', 'prv_2', '1', 'Three', 'Three', 'television', 'Europe/Vilnius', 1, 0, 0, 0)`,
	} {
		if _, err := s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	s.Guide.SetClock(func() time.Time { return now })
	s.Media.SetClock(func() time.Time { return now })
	s.Sources.SetClock(func() time.Time { return now })
	admin := s.Admin()
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", map[string]any{"type": "tmdb", "enabled": true, "endpoint": up.URL, "secret": "a.b.c"}, nil)
	return s, admin, f
}

func schedule(t *testing.T, s *apptest.Server, slug string, list ...provider.Airing) {
	t.Helper()
	c, err := s.Channels.Get(t.Context(), slug)
	if err != nil {
		t.Fatal(err)
	}
	day := now.Truncate(24 * time.Hour)
	if _, err := s.Guide.Apply(store.System(t.Context(), "test"), c, "2026-12-20", day, day.AddDate(0, 0, 1), list); err != nil {
		t.Fatal(err)
	}
}

func drain(t *testing.T, s *apptest.Server) {
	t.Helper()
	if err := s.Media.Drain(store.System(t.Context(), "test")); err != nil {
		t.Fatal(err)
	}
}

func n(v int) *int { return &v }

func winter(hour int) provider.Airing {
	at := now.Truncate(24 * time.Hour).Add(time.Duration(hour) * time.Hour)
	return provider.Airing{Title: "Žiemos pasaka (subtitruota)", Name: "Žiemos pasaka", Start: at, End: at.Add(time.Hour), Category: provider.Movie, Year: 2020, Directors: []string{"Jonas Jonaitis"}}
}

func tree(hour, season, episode int) provider.Airing {
	at := now.Truncate(24 * time.Hour).Add(time.Duration(hour) * time.Hour)
	return provider.Airing{Title: "Šeimos medis", Name: "Šeimos medis", Start: at, End: at.Add(time.Hour), Category: provider.Series, Year: 2023, Season: n(season), Episode: n(episode)}
}

func airings(admin *apptest.Client) map[string]guide.Airing {
	var p struct{ Items []guide.Airing }
	admin.Want(http.StatusOK, "GET", "/api/v1/airings?from=2026-12-20", nil, &p)
	out := map[string]guide.Airing{}
	for _, a := range p.Items {
		out[a.Channel.Slug+a.StartAt.Format("15")] = a
	}
	return out
}

func TestIdentify(t *testing.T) {
	s, admin, _ := setup(t)
	news := provider.Airing{Title: "Žinios", Name: "Žinios", Start: now.Add(time.Hour), End: now.Add(2 * time.Hour), Category: provider.News}
	schedule(t, s, "one", winter(20), tree(18, 1, 2), tree(19, 7, 1), news)
	drain(t, s)
	got := airings(admin)
	film := got["one20"]
	if film.Match != "automatic" || film.Media == nil || film.Media.Title != "Winter Tale" || film.Media.Rating != nil {
		t.Fatalf("film %+v %+v", film, film.Media)
	}
	show := got["one18"]
	if show.Media == nil || show.Media.ID == film.Media.ID || show.Media.Kind != "series" || show.EpisodeName != "Second" {
		t.Errorf("the series 603 is not the film 603: %+v %+v", show, show.Media)
	}
	if got["one19"].EpisodeName != "" {
		t.Error("an episode TMDB does not have was invented")
	}
	if got["one09"].Match != "unmatched" {
		t.Errorf("news %+v", got["one09"])
	}
	var m media.Media
	admin.Want(http.StatusOK, "GET", "/api/v1/media/"+strconv.FormatInt(film.Media.ID, 10), nil, &m)
	if len(m.Ratings) != 0 || len(m.Credits) != 2 || len(m.ExternalIDs) != 2 || m.Genres[0] != "Drama" {
		t.Errorf("media %+v", m)
	}
	var why media.Listing
	admin.Want(http.StatusOK, "GET", "/api/v1/matches/"+strconv.FormatInt(film.ListingID, 10), nil, &why)
	if why.Confidence < 0.85 || len(why.Evidence) < 3 || len(why.Candidates) != 2 || len(why.Candidates[1].Conflicts) == 0 {
		t.Errorf("explanation %+v", why)
	}
	var list struct{ Items []media.Entry }
	for q, want := range map[string]int{"": 2, "?kind=movie": 1, "?q=winter": 1, "?q=ziemos": 1, "?min_rating=8": 1, "?genre=drama": 1, "?when=tonight&kind=movie": 1, "?sort=rating": 2, "?external_id=tmdb:603": 2, "?external_id=tmdb:603&kind=movie": 1, "?external_id=imdb:tt0000603": 1, "?min_votes=1000000": 0} {
		admin.Want(http.StatusOK, "GET", "/api/v1/media"+q, nil, &list)
		if len(list.Items) != want {
			t.Errorf("media%s has %d, want %d", q, len(list.Items), want)
		}
	}
	for _, sort := range []string{"soonest", "rating", "title", "year"} {
		var p struct {
			Items []media.Entry
			Next  string `json:"next_cursor"`
		}
		admin.Want(http.StatusOK, "GET", "/api/v1/media?limit=1&sort="+sort, nil, &p)
		first := p.Items[0].ID
		admin.Want(http.StatusOK, "GET", "/api/v1/media?limit=1&sort="+sort+"&cursor="+p.Next, nil, &p)
		if len(p.Items) != 1 || p.Items[0].ID == first {
			t.Errorf("second page by %s: %+v", sort, p.Items)
		}
	}
	var people struct{ Items []media.Person }
	admin.Want(http.StatusOK, "GET", "/api/v1/people?q=onaite", nil, &people)
	if len(people.Items) != 1 {
		t.Fatalf("people %+v", people.Items)
	}
	var person media.PersonDetail
	admin.Want(http.StatusOK, "GET", "/api/v1/people/"+strconv.FormatInt(people.Items[0].ID, 10), nil, &person)
	if len(person.Parts) != 1 || person.Parts[0].NextAt.IsZero() {
		t.Errorf("person %+v", person)
	}
}

func TestOutage(t *testing.T) {
	s, admin, f := setup(t)
	f.down.Store(true)
	schedule(t, s, "one", winter(20))
	drain(t, s)
	if a := airings(admin)["one20"]; a.Match != "pending" || a.Media != nil {
		t.Fatalf("while TMDB is down: %+v", a)
	}
	f.down.Store(false)
	s.Media.SetClock(func() time.Time { return now.Add(5 * time.Minute) })
	s.Sources.SetClock(func() time.Time { return now.Add(5 * time.Minute) })
	drain(t, s)
	if a := airings(admin)["one20"]; a.Match != "automatic" {
		t.Errorf("afterwards: %+v", a)
	}
}

// A title may have two numbers in one database. Which comes first must not
// change from one answer to the next.
func TestExternalIDsOrder(t *testing.T) {
	s, admin, _ := setup(t)
	schedule(t, s, "one", winter(12))
	drain(t, s)
	id := airings(admin)["one12"].Media.ID
	for _, v := range []string{"tt9", "tt0000001"} {
		if _, err := s.Store.Write().ExecContext(t.Context(), `INSERT INTO external_ids (namespace, entity, external_id, owner_kind, owner_id) VALUES ('imdb', 'movie', ?, 'media', ?)`, v, id); err != nil {
			t.Fatal(err)
		}
	}
	var m media.Media
	admin.Want(http.StatusOK, "GET", "/api/v1/media/"+strconv.FormatInt(id, 10), nil, &m)
	var got []string
	for _, x := range m.ExternalIDs {
		got = append(got, x.Namespace+" "+x.Value)
	}
	if want := []string{"imdb tt0000001", "imdb tt0000603", "imdb tt9", "tmdb 603"}; !slices.Equal(got, want) {
		t.Errorf("numbers %q, want %q", got, want)
	}
}

func TestDecisions(t *testing.T) {
	s, admin, f := setup(t)
	schedule(t, s, "one", winter(12), winter(20))
	schedule(t, s, "two", winter(20))
	schedule(t, s, "three", winter(20))
	drain(t, s)
	all := airings(admin)
	id := all["one20"].ListingID
	right := all["one20"].Media.ID
	path := "/api/v1/matches/" + strconv.FormatInt(id, 10) + "/decision"
	decide := func(body map[string]any) media.Listing {
		t.Helper()
		var l media.Listing
		admin.Want(http.StatusOK, "POST", path, body, &l)
		return l
	}
	ids := func(want ...bool) {
		t.Helper()
		got := airings(admin)
		for i, k := range []string{"one12", "one20", "two20", "three20"} {
			if other := got[k].Media != nil && got[k].Media.ID != right; other != want[i] {
				t.Errorf("%s has %+v, want another: %v", k, got[k].Media, want[i])
			}
		}
	}
	other := map[string]any{"action": "set", "provider": "tmdb", "kind": "movie", "external_id": "604"}
	with := func(more map[string]any) map[string]any {
		out := map[string]any{}
		for k, v := range other {
			out[k] = v
		}
		for k, v := range more {
			out[k] = v
		}
		return out
	}
	decide(with(map[string]any{"scope": "airing", "airing_id": all["one12"].ID}))
	ids(true, false, false, false)
	decide(with(map[string]any{"scope": "channel", "airing_id": all["two20"].ID}))
	ids(true, false, true, false)
	decide(map[string]any{"action": "reset", "scope": "airing", "airing_id": all["one12"].ID})
	decide(map[string]any{"action": "reset", "scope": "channel", "airing_id": all["two20"].ID})
	ids(false, false, false, false)
	if l := decide(other); l.Status != "manual" {
		t.Errorf("manual %+v", l)
	}
	ids(true, true, true, false)
	decide(with(map[string]any{"scope": "equivalent"}))
	ids(true, true, true, true)

	// A new airing takes what was decided, and nothing asks TMDB again.
	before := f.searches.Load()
	schedule(t, s, "one", winter(12), winter(20), winter(22))
	drain(t, s)
	if a := airings(admin)["one22"]; a.Media == nil || a.Media.ID == right || a.Match != "manual" || f.searches.Load() != before {
		t.Errorf("a later airing %+v", a)
	}
	// Looking again finds the right one; rejecting it stays.
	decide(map[string]any{"action": "reset"})
	drain(t, s)
	if a := airings(admin)["one22"]; a.Media == nil || a.Media.ID != right || a.Match != "automatic" {
		t.Errorf("after a reset %+v", a)
	}
	if l := decide(map[string]any{"action": "reject"}); l.Status != "rejected" || l.Media != nil {
		t.Errorf("rejected %+v", l)
	}
	decide(map[string]any{"action": "reset"})
	drain(t, s)
	if a := airings(admin)["one22"]; a.Media != nil {
		t.Errorf("what was rejected came back: %+v", a.Media)
	}
	admin.Want(http.StatusUnprocessableEntity, "POST", path, map[string]any{"action": "set", "provider": "tmdb", "kind": "movie", "external_id": "999"}, nil)
}

func TestOverrides(t *testing.T) {
	s, admin, _ := setup(t)
	schedule(t, s, "one", winter(20))
	drain(t, s)
	path := "/api/v1/media/" + strconv.FormatInt(airings(admin)["one20"].Media.ID, 10)
	var m media.Media
	admin.Put(http.StatusOK, path, map[string]any{"title": "A Winter's Tale"}, &m)
	drain(t, s) // the refresh
	admin.Want(http.StatusOK, "GET", path, nil, &m)
	if m.Title != "A Winter's Tale" || m.Overview != "Snow." {
		t.Errorf("after a refresh %q %q", m.Title, m.Overview)
	}
	admin.PutCompressed(http.StatusOK, path, map[string]any{}, nil)
	drain(t, s)
	admin.Want(http.StatusOK, "GET", path, nil, &m)
	if m.Title != "Winter Tale" {
		t.Errorf("without the override %q", m.Title)
	}
}

// A correction is refused when another one was made meanwhile, not when the
// provider was asked again.
func TestCorrectionAfterRefresh(t *testing.T) {
	s, admin, f := setup(t)
	schedule(t, s, "one", winter(20))
	drain(t, s)
	path := "/api/v1/media/" + strconv.FormatInt(airings(admin)["one20"].Media.ID, 10)
	var m media.Media
	etag := admin.Want(http.StatusOK, "GET", path, nil, &m).Get("ETag")

	f.title.Store("Winter's Tale")
	s.Media.SetClock(func() time.Time { return now.Add(time.Hour) })
	admin.Want(http.StatusNoContent, "POST", path+"/refresh", nil, nil)
	drain(t, s)
	// The tag is the same, and the new title is still answered.
	was := m.Version
	h := admin.Want(http.StatusOK, "GET", path, nil, &m, http.Header{"If-None-Match": {etag}})
	if m.Title != "Winter's Tale" || m.Version == was || h.Get("ETag") != etag {
		t.Fatalf("after a refresh: %q, version %d was %d, tag %s was %s", m.Title, m.Version, was, h.Get("ETag"), etag)
	}
	admin.Want(http.StatusOK, "PUT", path, map[string]any{"overview": "Ice."}, nil, http.Header{"If-Match": {etag}})
	admin.Want(http.StatusPreconditionFailed, "PUT", path, map[string]any{"overview": "Sleet."}, nil, http.Header{"If-Match": {etag}})
	admin.Want(http.StatusOK, "GET", path, nil, &m)
	if m.Overview != "Ice." {
		t.Errorf("overview %q", m.Overview)
	}
}

func TestMusic(t *testing.T) {
	s, admin, _ := setup(t)
	const album = "f5093c06-23e3-404f-aeaa-40f72885ee3a"
	mb := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/recording") {
			_, _ = w.Write([]byte(`{"recordings":[{"id":"rec-1","score":100,"title":"Nauja daina","length":200000,"first-release-date":"2024-05-01","artist-credit":[{"name":"Žinomas","artist":{"id":"art-1","name":"Žinomas"}}],
				"releases":[{"status":"Official","date":"2024-05-01","release-group":{"id":"` + album + `","title":"Albumas","primary-type":"Album"}}]}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"artists":[{"id":"art-0","name":"Žinomas","country":"LV"},{"id":"art-1","name":"Žinomas","country":"LT"}]}`))
	}))
	defer mb.Close()
	caa := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.WriteHeader(http.StatusTemporaryRedirect) }))
	defer caa.Close()
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", map[string]any{"type": "musicbrainz", "enabled": true, "endpoint": mb.URL}, nil)
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", map[string]any{"type": "cover_art_archive", "enabled": true, "endpoint": caa.URL}, nil)
	if _, err := s.Store.Write().ExecContext(t.Context(), `INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES ('chn_r', 'radio', 'prv_1', 'r', 'R', 'R', 'radio', 'Europe/Vilnius', 1, 0, 0, 0)`); err != nil {
		t.Fatal(err)
	}
	c, err := s.Channels.Get(t.Context(), "radio")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Radio.Record(store.System(t.Context(), "test"), channels.Channel(c), provider.Track{UID: "1", Artist: "Žinomas", Title: "Nauja daina", Kind: "music"}, now, time.Minute); err != nil {
		t.Fatal(err)
	}
	drain(t, s)
	var m media.MusicMatch
	admin.Want(http.StatusOK, "GET", "/api/v1/music/track/1", nil, &m)
	if m.Status != "automatic" || m.Album != "Albumas" || !strings.HasSuffix(m.ArtworkURL, album+"/front-250") {
		t.Errorf("track %+v", m)
	}
	m = media.MusicMatch{}
	admin.Want(http.StatusOK, "GET", "/api/v1/music/artist/1", nil, &m)
	if m.Status != "automatic" || m.ExternalID != "art-1" || m.Country != "LT" {
		t.Errorf("the recording says which artist: %+v", m)
	}
	m = media.MusicMatch{}
	admin.Want(http.StatusOK, "POST", "/api/v1/music/track/1/decision", map[string]any{"action": "reject"}, &m)
	if m.Status != "rejected" || m.Album != "" {
		t.Errorf("rejected %+v", m)
	}
	admin.Want(http.StatusNotFound, "GET", "/api/v1/music/track/99", nil, nil)
}

// A watchlist waits for metadata only while it can still come.
func TestWaitingEnds(t *testing.T) {
	for _, down := range []bool{false, true} {
		s, admin, f := setup(t)
		s.Watch.SetClock(func() time.Time { return now })
		admin.Want(http.StatusCreated, "POST", "/api/v1/watchlists", map[string]any{"name": "Good", "enabled": true,
			"rule": map[string]any{"target": "television", "conditions": []map[string]any{{"field": "rating", "op": "at_least", "values": []string{"7"}}}}}, nil)
		waiting := func() int {
			var p struct{ Items []any }
			admin.Want(http.StatusOK, "GET", "/api/v1/watchlist-matches?state=pending_metadata", nil, &p)
			return len(p.Items)
		}
		f.down.Store(down)
		a := winter(20)
		a.Title, a.Name = "Niekam nežinomas", "Niekam nežinomas"
		schedule(t, s, "one", a)
		if waiting() != 1 {
			t.Fatal("it does not wait")
		}
		for try := range 20 { // past the last attempt, and before it is on
			s.Media.SetClock(func() time.Time { return now.Add(time.Duration(try) * 30 * time.Minute) })
			s.Sources.SetClock(func() time.Time { return now.Add(time.Duration(try) * 30 * time.Minute) })
			drain(t, s)
		}
		if n := waiting(); n != 0 {
			t.Errorf("down %v: %d still wait", down, n)
		}
	}
}

// TestWake: work for either worker is taken up at once, not at its next look.
func TestWake(t *testing.T) {
	s, _, _ := setup(t)
	ctx, stop := context.WithCancel(store.System(t.Context(), "test"))
	done := make(chan struct{})
	go func() { defer close(done); s.Media.Work(ctx) }()
	defer func() { stop(); <-done }()
	for i := 1; i <= 8; i++ {
		if _, err := s.Store.Write().ExecContext(t.Context(), `INSERT INTO tracks (id, identity_key, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (?1, 'k' || ?1, 'Song', 'song', 'song', 'music', 0, 0)`, i); err != nil {
			t.Fatal(err)
		}
		if _, err := s.Media.Backfill(store.System(t.Context(), "test"), "track"); err != nil {
			t.Fatal(err)
		}
		for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(5 * time.Millisecond) {
			var waiting int
			if err := s.Store.Read().QueryRowContext(t.Context(), `SELECT count(*) FROM enrich_jobs WHERE kind = 'track' AND last_error = ''`).Scan(&waiting); err != nil {
				t.Fatal(err)
			}
			if waiting == 0 { // done, or put off because there is no music provider
				break
			}
			if time.Now().After(deadline) {
				t.Fatalf("track %d still waits", i)
			}
		}
	}
}

// TestWaitingWorkIsDueAgain: work put off because no provider could do it is
// due as soon as a provider or the choice of providers changes.
func TestWaitingWorkIsDueAgain(t *testing.T) {
	s, admin, _ := setup(t)
	for _, q := range []string{
		`INSERT INTO artists (id, name_key, search_key, name, created_at) VALUES (1, 'artist', 'artist', 'Artist', 0)`,
		`INSERT INTO tracks (id, identity_key, artist_id, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (1, 'k', 1, 'Song', 'song', 'song', 'music', 0, 0)`,
	} {
		if _, err := s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	admin.Want(http.StatusOK, "POST", "/api/v1/metadata/backfill", map[string]any{"kind": "track"}, nil)
	due := func() bool {
		t.Helper()
		var at int64
		if err := s.Store.Read().QueryRowContext(t.Context(), `SELECT next_at FROM enrich_jobs WHERE kind = 'track' AND state = 'queued'`).Scan(&at); err != nil {
			t.Fatal(err)
		}
		return at <= now.UnixMilli()
	}
	for _, change := range []struct {
		name string
		make func()
	}{
		{"the provider", func() {
			admin.Put(http.StatusOK, "/api/v1/providers/tmdb", map[string]any{"type": "tmdb", "name": "Films", "enabled": false}, nil)
		}},
		{"the settings", func() {
			var v media.Values
			admin.Want(http.StatusOK, "GET", "/api/v1/settings/metadata", nil, &v)
			v.RetryDays++
			admin.Put(http.StatusOK, "/api/v1/settings/metadata", v, nil)
		}},
		{"the providers there are", func() {
			admin.Want(http.StatusNoContent, "DELETE", "/api/v1/providers/tmdb", nil, nil)
		}},
	} {
		drain(t, s) // nothing is set up for music
		if due() {
			t.Fatal("it does not wait for a provider")
		}
		change.make()
		if !due() {
			t.Errorf("it still waits after a change of %s", change.name)
		}
	}
}
