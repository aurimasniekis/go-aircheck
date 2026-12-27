package watch_test

import (
	"net/http"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/store"
	"github.com/aurimasniekis/go-aircheck/internal/watch"
)

func rating(v float64) *float64 { return &v }

func TestEvaluate(t *testing.T) {
	evening := time.Date(2026, 12, 20, 21, 30, 0, 0, time.UTC) // a Sunday
	known := watch.Facts{ChannelID: "c1", StartAt: evening, Titles: []string{"Kopa", "Dune"}, Category: "movie", Genres: []string{"Science Fiction"}, People: []string{"Denis Villeneuve"}, MediaID: 5, Rating: rating(7.8), Year: 2021, HasDetails: true}
	waiting := watch.Facts{ChannelID: "c1", StartAt: evening, Titles: []string{"Kopa"}, Category: "movie", Waiting: true}
	unknown := watch.Facts{ChannelID: "c1", StartAt: evening, Titles: []string{"Kopa"}, Category: "movie"}
	is := func(field string, v ...string) watch.Condition {
		return watch.Condition{Field: field, Op: "is", Values: v}
	}
	atLeast := func(field, v string) watch.Condition {
		return watch.Condition{Field: field, Op: "at_least", Values: []string{v}}
	}
	not := func(c watch.Condition) watch.Condition { c.Not = true; return c }
	for _, c := range []struct {
		name  string
		match string
		facts watch.Facts
		want  watch.Verdict
		conds []watch.Condition
	}{
		{"title in another language", "all", known, watch.Matched, []watch.Condition{is("title", "DUNE")}},
		{"whole words", "all", known, watch.NoMatch, []watch.Condition{{Field: "title", Op: "contains", Values: []string{"un"}}}},
		{"all", "all", known, watch.Matched, []watch.Condition{is("genre", "science fiction"), atLeast("rating", "7.5"), is("time", "18:00-23:00"), is("weekday", "7")}},
		{"one fails", "all", known, watch.NoMatch, []watch.Condition{is("genre", "science fiction"), atLeast("rating", "8")}},
		{"any", "any", known, watch.Matched, []watch.Condition{is("genre", "western"), atLeast("rating", "7")}},
		{"over midnight", "all", known, watch.Matched, []watch.Condition{is("time", "20:00-02:00")}},
		{"waits for the rating", "all", waiting, watch.Pending, []watch.Condition{is("category", "movie"), atLeast("rating", "7")}},
		{"does not wait when it fails anyway", "all", waiting, watch.NoMatch, []watch.Condition{is("category", "news"), atLeast("rating", "7")}},
		{"no rating is not a bad one", "all", unknown, watch.Insufficient, []watch.Condition{atLeast("rating", "7")}},
		{"nor a good one", "all", unknown, watch.Insufficient, []watch.Condition{not(atLeast("rating", "7"))}},
		{"not", "all", known, watch.Matched, []watch.Condition{not(is("genre", "western"))}},
		{"person", "all", known, watch.Matched, []watch.Condition{is("person", "denis villeneuve")}},
	} {
		r := watch.Rule{Target: "television", Match: c.match, Conditions: c.conds}
		if err := r.Validate(); err != nil {
			t.Fatal(c.name, err)
		}
		if got := r.Evaluate(c.facts, nil); got != c.want {
			t.Errorf("%s: %s, want %s", c.name, got, c.want)
		}
	}
	if got := (watch.Rule{Conditions: []watch.Condition{is("category", "movie")}}).Evaluate(known, []string{"c2"}); got != watch.NoMatch {
		t.Errorf("another channel: %s", got)
	}
}

var now = time.Date(2026, 12, 20, 8, 0, 0, 0, time.UTC)

type world struct {
	t     *testing.T
	s     *apptest.Server
	admin *apptest.Client
	at    time.Time
}

func setup(t *testing.T) *world {
	t.Helper()
	w := &world{t: t, s: apptest.New(t), at: now}
	for _, q := range []string{
		`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0)`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES
			('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 1, 0, 0, 0), ('chn_r', 'radio', 'prv_1', 'r', 'R', 'R', 'radio', 'Europe/Vilnius', 1, 0, 0, 0)`,
	} {
		if _, err := w.s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	w.clocks()
	w.admin = w.s.Admin()
	w.admin.Want(http.StatusCreated, "POST", "/api/v1/webhooks", map[string]any{"name": "all", "url": "https://hooks.example.com/x", "enabled": true, "event_types": []string{"watchlist.*"}}, nil)
	return w
}

func (w *world) clocks() {
	clock := func() time.Time { return w.at }
	w.s.Guide.SetClock(clock)
	w.s.Media.SetClock(clock)
	w.s.Watch.SetClock(clock)
}

func (w *world) schedule(list ...provider.Airing) {
	w.t.Helper()
	c, err := w.s.Channels.Get(w.t.Context(), "one")
	if err != nil {
		w.t.Fatal(err)
	}
	day := now.Truncate(24 * time.Hour)
	if _, err := w.s.Guide.Apply(store.System(w.t.Context(), "test"), c, "2026-12-20", day, day.AddDate(0, 0, 1), list); err != nil {
		w.t.Fatal(err)
	}
}

// sent lists the events since the last call.
func (w *world) sent(want ...string) {
	w.t.Helper()
	rows, err := w.s.Store.Write().QueryContext(w.t.Context(), `DELETE FROM webhook_deliveries RETURNING event_type`)
	if err != nil {
		w.t.Fatal(err)
	}
	defer func() { _ = rows.Close() }()
	var got []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			w.t.Fatal(err)
		}
		got = append(got, n)
	}
	if rows.Err() != nil || len(got) != len(want) {
		w.t.Errorf("sent %v, want %v", got, want)
		return
	}
	for i := range want {
		if got[i] != want[i] {
			w.t.Errorf("sent %v, want %v", got, want)
		}
	}
}

func (w *world) tick(at time.Time) {
	w.t.Helper()
	w.at = at
	if err := w.s.Watch.RemindDue(store.System(w.t.Context(), "test")); err != nil {
		w.t.Fatal(err)
	}
}

func film(title string, at time.Time) provider.Airing {
	return provider.Airing{Title: title, Name: title, Start: at, End: at.Add(time.Hour), Category: provider.Sports}
}

func (w *world) matches(query string) []watch.Match {
	var p struct{ Items []watch.Match }
	w.admin.Want(http.StatusOK, "GET", "/api/v1/watchlist-matches?"+query, nil, &p)
	return p.Items
}

func TestLifeOfAMatch(t *testing.T) {
	w := setup(t)
	other := film("Other", now.Add(2*time.Hour))
	w.schedule(film("Finals", now.Add(10*time.Hour)), other)
	rule := map[string]any{"target": "television", "conditions": []map[string]any{{"field": "title", "values": []string{"Finals"}}}, "lead_minutes": []int{60, 10}}
	var trial watch.Trial
	w.admin.Want(http.StatusOK, "POST", "/api/v1/watchlists/try", map[string]any{"rule": rule}, &trial)
	if trial.Considered != 2 || trial.Matched != 1 || len(trial.Airings) != 1 {
		t.Errorf("trial %+v", trial)
	}
	var wl watch.Watchlist
	w.admin.Want(http.StatusCreated, "POST", "/api/v1/watchlists", map[string]any{"name": "Finals", "enabled": true, "rule": rule}, &wl)
	if wl.Upcoming != 1 {
		t.Errorf("what is scheduled already: %+v", wl)
	}
	w.sent()

	w.tick(now.Add(9 * time.Hour)) // an hour before
	w.sent("watchlist.upcoming")
	w.tick(now.Add(9 * time.Hour))
	w.sent()
	// It moves two hours later: remind again, for the new time.
	w.schedule(film("Finals", now.Add(12*time.Hour)), other)
	w.sent() // nobody was told of the match itself, as it was there before
	w.tick(now.Add(10 * time.Hour))
	w.sent()
	w.s.Restart()
	w.clocks()
	w.tick(now.Add(11 * time.Hour))
	w.sent("watchlist.upcoming")
	w.tick(now.Add(11*time.Hour + 55*time.Minute)) // down at the ten minutes, still in time
	w.sent("watchlist.upcoming")
	w.tick(now.Add(13 * time.Hour))
	w.sent()
}

func TestNewAndCancelled(t *testing.T) {
	w := setup(t)
	w.admin.Want(http.StatusCreated, "POST", "/api/v1/watchlists", map[string]any{"name": "Finals", "enabled": true,
		"rule": map[string]any{"target": "television", "conditions": []map[string]any{{"field": "title", "values": []string{"Finals"}}}, "cooldown_minutes": 600, "lead_minutes": []int{30}}}, nil)
	w.schedule(film("Finals", now.Add(6*time.Hour)), film("Finals", now.Add(10*time.Hour)), film("Finals", now.Add(-2*time.Hour)))
	w.sent("watchlist.matched") // the repeat is quiet, the past does not count
	if got := w.matches("upcoming=true"); len(got) != 2 || got[0].Airing == nil || len(got[0].Reminders) != 1 {
		t.Fatalf("matches %+v", got)
	}
	w.schedule(film("Replaced", now.Add(6*time.Hour)), film("Finals", now.Add(10*time.Hour)))
	w.sent("watchlist.updated")
	w.tick(now.Add(5*time.Hour + 30*time.Minute))
	w.sent()
	if got := w.matches("state=withdrawn"); len(got) != 1 || got[0].Reminders[0].State != "obsolete" {
		t.Errorf("withdrawn %+v", got)
	}
}

func TestPendingMetadata(t *testing.T) {
	w := setup(t)
	w.admin.Want(http.StatusCreated, "POST", "/api/v1/watchlists", map[string]any{"name": "Good", "enabled": true,
		"rule": map[string]any{"target": "television", "conditions": []map[string]any{{"field": "rating", "op": "at_least", "values": []string{"7"}}}}}, nil)
	a := film("Film", now.Add(6*time.Hour))
	a.Category = provider.Movie
	w.schedule(a, film("Sport", now.Add(8*time.Hour)))
	w.sent()
	if got := w.matches("state=pending_metadata"); len(got) != 1 || got[0].Airing.Title != "Film" {
		t.Errorf("waiting %+v", got)
	}
}

func TestRadio(t *testing.T) {
	w := setup(t)
	w.admin.Want(http.StatusCreated, "POST", "/api/v1/watchlists", map[string]any{"name": "Artist", "enabled": true,
		"rule": map[string]any{"target": "radio", "conditions": []map[string]any{{"field": "artist", "values": []string{"zinomas"}}}, "cooldown_minutes": 60}}, nil)
	c, err := w.s.Channels.Get(t.Context(), "radio")
	if err != nil {
		t.Fatal(err)
	}
	play := func(uid, artist string, at time.Time) {
		t.Helper()
		w.at = at
		if _, err := w.s.Radio.Record(store.System(t.Context(), "test"), c, provider.Track{UID: uid, Artist: artist, Title: "Daina", Kind: "music"}, at, time.Hour); err != nil {
			t.Fatal(err)
		}
	}
	play("1", "Žinomas", now)
	w.sent("watchlist.matched")
	play("2", "Kitas", now.Add(5*time.Minute))
	play("3", "Žinomas", now.Add(30*time.Minute))
	w.sent()
	play("4", "Žinomas", now.Add(90*time.Minute))
	w.sent("watchlist.matched")
	if got := w.matches(""); len(got) != 3 || got[0].Playback == nil {
		t.Errorf("matches %+v", got)
	}
}

func TestRefusedRules(t *testing.T) {
	w := setup(t)
	for name, rule := range map[string]map[string]any{
		"unknown field":  {"target": "television", "conditions": []map[string]any{{"field": "artist", "values": []string{"x"}}}},
		"no value":       {"target": "television", "conditions": []map[string]any{{"field": "title"}}},
		"no letters":     {"target": "television", "conditions": []map[string]any{{"field": "title", "values": []string{"!"}}}},
		"not a number":   {"target": "television", "conditions": []map[string]any{{"field": "rating", "op": "at_least", "values": []string{"good"}}}},
		"radio reminder": {"target": "radio", "conditions": []map[string]any{{"field": "track", "values": []string{"x"}}}, "lead_minutes": []int{5}},
	} {
		if s := w.admin.Do(t.Context(), "POST", "/api/v1/watchlists", map[string]any{"name": "X", "enabled": true, "rule": rule}, nil); s.StatusCode != http.StatusUnprocessableEntity {
			t.Errorf("%s: %d", name, s.StatusCode)
		} else {
			_ = s.Body.Close()
		}
	}
}
