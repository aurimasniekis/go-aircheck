package radio_test

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/radio"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// station is a fake of Power Hit Radio's endpoint.
type station struct {
	mu     sync.Mutex
	body   string
	status int
}

func (s *station) set(status int, body string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.status, s.body = status, body
}

func (s *station) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	w.WriteHeader(s.status)
	_, _ = io.WriteString(w, s.body)
}

func song(uid, artist, title, date string) string {
	b, _ := json.Marshal(map[string]any{"uid": uid, "artistName": artist, "songTitle": title, "date": date, "dj": map[string]string{"program": "Morning", "djname": "Host"}})
	return string(b)
}

// setup is a server with one station that is on.
func setup(t *testing.T) (*apptest.Server, *apptest.Client, *station, channels.Channel) {
	t.Helper()
	st := &station{status: http.StatusOK}
	up := httptest.NewServer(st)
	t.Cleanup(up.Close)
	s := apptest.New(t)
	admin := s.Admin()
	var p sources.Provider
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", map[string]any{"type": "power_hit_radio", "enabled": true, "endpoint": up.URL}, &p)
	var d channels.Discovery
	admin.Want(http.StatusOK, "POST", "/api/v1/providers/"+p.Slug+"/discover", nil, &d)
	if len(d.Added) != 1 || d.Added[0].Enabled {
		t.Fatalf("a discovered channel must be off: %+v", d)
	}
	return s, admin, st, enable(admin, d.Added[0], true)
}

func enable(admin *apptest.Client, c channels.Channel, on bool) channels.Channel {
	in := c.Input()
	in.Enabled = on
	admin.PutCompressed(http.StatusOK, "/api/v1/channels/"+c.ID, in, &c)
	return c
}

type clock struct{ t time.Time }

func (c *clock) now() time.Time { return c.t }

func poll(t *testing.T, s *apptest.Server, c *clock) {
	t.Helper()
	if _, err := s.Radio.CollectDue(store.System(t.Context(), "test")); err != nil {
		t.Fatal(err)
	}
	c.t = c.t.Add(time.Minute)
}

func playbacks(admin *apptest.Client, query string) []radio.Playback {
	var p struct{ Items []radio.Playback }
	admin.Want(http.StatusOK, "GET", "/api/v1/playbacks?include_segments=true&"+query, nil, &p)
	return p.Items
}

func TestCollect(t *testing.T) {
	s, _, st, _ := setup(t)
	c := &clock{time.Date(2026, 12, 20, 10, 0, 30, 0, time.UTC)}
	s.Radio.SetClock(c.now)

	st.set(200, song("1", "Artist A", "One", "2026-12-20 12:00:00"))
	poll(t, s, c)
	poll(t, s, c)
	// A restart in the middle of a track goes on with the same playback.
	s.Restart()
	s.Radio.SetClock(c.now)
	admin := s.Admin()
	poll(t, s, c)
	if got := playbacks(admin, ""); len(got) != 1 || got[0].Observations != 3 || !got[0].StartReported || got[0].Uncertain || got[0].Program.Presenter != "Host" {
		t.Fatalf("one track seen three times: %+v", got)
	}
	// The same track with a new UID is a new playback.
	st.set(200, song("2", "Artist A", "One", "2026-12-20 12:03:00"))
	poll(t, s, c)
	if got := playbacks(admin, ""); len(got) != 2 {
		t.Fatalf("a repeat: %+v", got)
	}
	// A UID that names another track is not believed.
	st.set(200, song("2", "Artist B", "Two", "2026-12-20 12:04:00"))
	poll(t, s, c)
	got := playbacks(admin, "")
	if len(got) != 3 || got[0].StartReported || got[0].Reason != radio.ReasonObservedTransition {
		t.Fatalf("a reused UID: %+v", got)
	}
}

func TestFailuresAndGaps(t *testing.T) {
	s, admin, st, ch := setup(t)
	c := &clock{time.Date(2026, 12, 20, 10, 0, 30, 0, time.UTC)}
	s.Radio.SetClock(c.now)
	st.set(200, song("1", "A", "One", "2026-12-20 12:00:00"))
	poll(t, s, c)
	st.set(503, "")
	for range 4 {
		poll(t, s, c)
		c.t = c.t.Add(20 * time.Minute) // past any backoff
	}
	var state channels.Channel
	admin.Want(http.StatusOK, "GET", "/api/v1/channels/"+ch.Slug, nil, &state)
	if state.State.Status != "failing" || state.State.LastError == "" {
		t.Errorf("state %+v", state.State)
	}
	// What was known stays, marked as old.
	var now struct{ Items []radio.NowPlaying }
	admin.Want(http.StatusOK, "GET", "/api/v1/now-playing", nil, &now)
	if len(now.Items) != 1 || now.Items[0].Current == nil || now.Items[0].Freshness.Status != "failing" {
		t.Errorf("now %+v", now.Items)
	}
	st.set(200, song("9", "A", "Later", "2026-12-20 13:23:00"))
	poll(t, s, c)
	var sum radio.Summary
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/summary?from=2026-12-20&to=2026-12-21", nil, &sum)
	if len(sum.Coverage.Gaps) != 1 || sum.Coverage.Gaps[0].Reason != "provider_outage" || sum.Coverage.Complete {
		t.Errorf("coverage %+v", sum.Coverage)
	}
	var at radio.AtTime
	admin.Want(http.StatusOK, "GET", "/api/v1/playbacks/at?channel="+ch.Slug+"&at=2026-12-20T12:40", nil, &at)
	if at.Match != nil || at.Certainty != "unknown" || at.Gap == nil || at.Previous == nil || at.Next == nil {
		t.Errorf("in a gap nothing is known: %+v", at)
	}
	admin.Want(http.StatusOK, "GET", "/api/v1/playbacks/at?channel="+ch.Slug+"&at=2026-12-20T12:00:20", nil, &at)
	if at.Match == nil || at.Certainty != "observed" || at.Match.Track.Title != "One" {
		t.Errorf("at %+v", at)
	}
}

func TestWithoutUID(t *testing.T) {
	s, admin, _, ch := setup(t)
	at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
	record := func(after time.Duration, title string) radio.Result {
		t.Helper()
		cur, err := s.Channels.Get(t.Context(), ch.ID)
		if err != nil {
			t.Fatal(err)
		}
		r, err := s.Radio.Record(store.System(t.Context(), "test"), cur, provider.Track{Artist: "A", Title: title, Kind: "music"}, at.Add(after), time.Minute)
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	for _, step := range []struct {
		after  time.Duration
		title  string
		reason string // "" extends
	}{
		{0, "One", radio.ReasonInitialObservation},
		{4 * time.Minute, "One", ""},
		{5 * time.Minute, "Two", radio.ReasonObservedTransition},
		{6 * time.Minute, "One", radio.ReasonObservedTransition},
		{12 * time.Minute, "One", radio.ReasonContinuityGap},
	} {
		if r := record(step.after, step.title); r.Reason != step.reason || r.New != (step.reason != "") {
			t.Errorf("after %v %s: %+v, want %q", step.after, step.title, r, step.reason)
		}
	}
	if got := playbacks(admin, ""); !got[0].Uncertain || got[1].Uncertain {
		t.Errorf("only what follows a gap is uncertain: %+v", got)
	}
}

func TestStatistics(t *testing.T) {
	s, admin, _, ch := setup(t)
	day := time.Date(2026, 12, 1, 22, 0, 0, 0, time.UTC) // midnight in Vilnius
	n := 0
	play := func(at time.Time, artist, title string) {
		t.Helper()
		n++
		cur, err := s.Channels.Get(t.Context(), ch.ID)
		if err != nil {
			t.Fatal(err)
		}
		kind := "music"
		if artist == "" {
			kind = "segment"
		}
		if _, err := s.Radio.Record(store.System(t.Context(), "test"), cur, provider.Track{UID: fmt.Sprint(n), Artist: artist, Title: title, Kind: kind, StartAt: &at}, at, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	for h := range 48 {
		at := day.Add(time.Duration(h) * time.Hour)
		play(at, "Rihana", "Old")
		if h >= 24 {
			play(at.Add(10*time.Minute), "Žinomas", "Nauja daina")
			play(at.Add(20*time.Minute), "", "News")
		} else if h < 4 {
			play(at.Add(10*time.Minute), "Gone", "Missing")
		}
	}
	s.Radio.SetClock(func() time.Time { return day.Add(48 * time.Hour) })
	const period = "from=2026-12-03&to=2026-12-04"
	var sum radio.Summary
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/summary?"+period, nil, &sum)
	if sum.Plays != 48 || sum.Tracks != 2 || sum.NewTracks != 1 || sum.Change.State != "up" || sum.Change.Previous != 28 || sum.Timezone != "Europe/Vilnius" {
		t.Errorf("summary %+v", sum)
	}
	var top radio.Top
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/top?by=track&"+period, nil, &top)
	if len(top.Items) != 2 || top.Items[0].Rank != 1 || top.Items[1].Rank != 1 || top.Items[0].Change.State != "flat" || top.Items[1].Change.State != "new" || top.Items[0].Share != 50 {
		t.Errorf("top %+v", top)
	}
	var air radio.Airplay
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/airplay?bucket=hour&"+period, nil, &air)
	if len(air.Points) != 24 || air.Points[0].Plays != 2 {
		t.Errorf("airplay %+v", air)
	}
	var rot radio.Rotation
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/rotation?"+period, nil, &rot)
	if rot.MedianRepeatMins != 60 || len(rot.New) != 1 || rot.New[0].Track.Title != "Nauja daina" || len(rot.Gone) != 1 || rot.Gone[0].Track.Title != "Missing" {
		t.Errorf("rotation %+v", rot)
	}
	var tracks struct{ Items []radio.Track }
	admin.Want(http.StatusOK, "GET", "/api/v1/tracks?q=zinomas", nil, &tracks)
	if len(tracks.Items) != 1 || tracks.Items[0].Plays != 24 {
		t.Errorf("a search without accents: %+v", tracks.Items)
	}

	// Pages cover everything once.
	seen, cursor := map[int64]bool{}, ""
	for {
		var p struct {
			Items []radio.Playback
			Next  string `json:"next_cursor"`
		}
		admin.Want(http.StatusOK, "GET", "/api/v1/playbacks?limit=7&cursor="+cursor, nil, &p)
		for _, b := range p.Items {
			if seen[b.ID] {
				t.Fatalf("%d twice", b.ID)
			}
			seen[b.ID] = true
		}
		if cursor = p.Next; cursor == "" {
			break
		}
	}
	if len(seen) != 76 {
		t.Errorf("%d playbacks of music in pages, want 76", len(seen))
	}

	res := admin.Do(t.Context(), "GET", "/api/v1/exports/playbacks?format=csv&"+period, nil, nil)
	defer func() { _ = res.Body.Close() }()
	b, _ := io.ReadAll(res.Body)
	if lines := strings.Count(string(b), "\n"); lines != 49 || !strings.Contains(string(b), "Žinomas,Nauja daina") {
		t.Errorf("export has %d lines", lines)
	}
}

func TestLimitedToken(t *testing.T) {
	s, admin, st, ch := setup(t)
	st.set(200, song("1", "A", "One", ""))
	if _, err := s.Radio.CollectDue(store.System(t.Context(), "test")); err != nil {
		t.Fatal(err)
	}
	raw := admin.Token("history:read", "channels:read", "tokens:limit")
	client := s.WithToken(raw)
	if got := playbacks(client, ""); len(got) != 1 {
		t.Fatalf("an unlimited token reads everything: %+v", got)
	}
	var tokens []struct{ ID string }
	admin.Want(http.StatusOK, "GET", "/api/v1/auth/tokens", nil, &tokens)
	limit := "/api/v1/token-limits/" + tokens[0].ID
	client.Want(http.StatusForbidden, "PUT", limit, map[string]any{"channels": []string{}, "history_days": 0}, nil)

	// Limit it to another channel.
	other := insertChannel(t, s)
	admin.Want(http.StatusOK, "PUT", limit, map[string]any{"channels": []string{other}, "history_days": 30}, nil)
	if got := playbacks(client, ""); len(got) != 0 {
		t.Errorf("a limited token read %+v", got)
	}
	client.Want(http.StatusNotFound, "GET", "/api/v1/playbacks?channel="+ch.Slug, nil, nil)
	client.Want(http.StatusNotFound, "GET", "/api/v1/channels/"+ch.ID, nil, nil)
	client.Want(http.StatusNotFound, "GET", "/api/v1/tracks/1", nil, nil)
	client.Want(http.StatusNotFound, "GET", "/api/v1/playbacks/1", nil, nil)
	var now struct{ Items []radio.NowPlaying }
	client.Want(http.StatusOK, "GET", "/api/v1/now-playing", nil, &now)
	if len(now.Items) != 0 {
		t.Errorf("now playing of a channel it may not see: %+v", now.Items)
	}
	client.Want(http.StatusForbidden, "PUT", limit, map[string]any{"channels": []string{}, "history_days": 0}, nil)
	admin.Want(http.StatusOK, "PUT", limit, map[string]any{"channels": []string{}, "history_days": 0}, nil)
	if got := playbacks(client, ""); len(got) != 1 {
		t.Errorf("the limit was not lifted")
	}
}

func insertChannel(t *testing.T, s *apptest.Server) string {
	t.Helper()
	_, err := s.Store.Write().ExecContext(t.Context(), `INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, discovered_at, created_at, updated_at)
		SELECT 'chn_other', 'other', id, 'other', 'Other', 'Other', 'radio', 'Europe/Vilnius', 0, 0, 0 FROM providers LIMIT 1`)
	if err != nil {
		t.Fatal(err)
	}
	return "other"
}

func TestHistoryOutlivesTheChannel(t *testing.T) {
	s, admin, st, ch := setup(t)
	st.set(200, song("1", "A", "One", ""))
	if _, err := s.Radio.CollectDue(store.System(t.Context(), "test")); err != nil {
		t.Fatal(err)
	}
	enable(admin, ch, false)
	if got := playbacks(admin, ""); len(got) != 1 {
		t.Error("turning a channel off lost its history")
	}
	admin.Want(http.StatusConflict, "DELETE", "/api/v1/providers/power_hit_radio", nil, nil)
	admin.Want(http.StatusUnprocessableEntity, "DELETE", "/api/v1/channels/"+ch.ID+"/history?confirm=nope", nil, nil)
	admin.Want(http.StatusOK, "DELETE", "/api/v1/channels/"+ch.ID+"/history?confirm="+ch.Slug, nil, nil)
	if got := playbacks(admin, ""); len(got) != 0 {
		t.Error("the history is still there")
	}
	admin.Want(http.StatusNoContent, "DELETE", "/api/v1/providers/power_hit_radio", nil, nil)
}

func TestSlugsAndProviders(t *testing.T) {
	_, admin, _, ch := setup(t)
	in := ch.Input()
	in.Slug = "phr"
	admin.Put(http.StatusOK, "/api/v1/channels/"+ch.ID, in, nil)
	var got channels.Channel
	admin.Want(http.StatusOK, "GET", "/api/v1/channels/"+ch.Slug, nil, &got)
	if got.ID != ch.ID || got.Slug != "phr" {
		t.Errorf("the former slug gives %+v", got)
	}
	admin.Want(http.StatusUnprocessableEntity, "POST", "/api/v1/providers", map[string]any{"type": "tv24", "enabled": true}, nil)
	admin.Want(http.StatusUnprocessableEntity, "POST", "/api/v1/providers", map[string]any{"type": "nope", "enabled": true}, nil)
	var p sources.Provider
	admin.Want(http.StatusCreated, "POST", "/api/v1/providers", map[string]any{"type": "tv24", "enabled": false, "regions": []string{"lt"}, "secret": "very-secret"}, &p)
	b, _ := json.Marshal(p)
	if !p.HasSecret || strings.Contains(string(b), "very-secret") {
		t.Errorf("provider %s", b)
	}
	admin.Put(http.StatusOK, "/api/v1/providers/tv24", map[string]any{"type": "tv24", "enabled": false, "regions": []string{"LT"}}, &p)
	if !p.HasSecret {
		t.Error("an update without a key lost the stored one")
	}
	admin.Put(http.StatusOK, "/api/v1/providers/tv24", map[string]any{"type": "tv24", "enabled": false, "regions": []string{"LT"}, "clear_secret": true}, &p)
	if p.HasSecret {
		t.Error("the key is still stored")
	}
}
