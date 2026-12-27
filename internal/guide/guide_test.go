package guide_test

import (
	"io"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

var day = time.Date(2026, 12, 20, 0, 0, 0, 0, time.UTC)

func at(h, m int) time.Time {
	return day.Add(time.Duration(h)*time.Hour + time.Duration(m)*time.Minute)
}

func show(title string, from, to time.Time) provider.Airing {
	return provider.Airing{Title: title, Name: title, Start: from, End: to, Category: provider.Series}
}

func setup(t *testing.T) (*apptest.Server, *apptest.Client, channels.Channel) {
	t.Helper()
	s := apptest.New(t)
	for _, q := range []string{
		`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0)`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, favorite, discovered_at, created_at, updated_at) VALUES
			('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 1, 1, 0, 0, 0), ('chn_2', 'two', 'prv_1', '2', 'Two', 'Two', 'television', 'Europe/Vilnius', 1, 0, 0, 0, 0)`,
	} {
		if _, err := s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
	s.Guide.SetClock(func() time.Time { return at(0, 0) })
	c, err := s.Channels.Get(t.Context(), "one")
	if err != nil {
		t.Fatal(err)
	}
	return s, s.Admin(), c
}

func apply(t *testing.T, s *apptest.Server, c channels.Channel, list ...provider.Airing) guide.Applied {
	t.Helper()
	r, err := s.Guide.Apply(store.System(t.Context(), "test"), c, "2026-12-20", day, day.AddDate(0, 0, 1), list)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func airings(admin *apptest.Client, query string) []guide.Airing {
	var p struct{ Items []guide.Airing }
	admin.Want(http.StatusOK, "GET", "/api/v1/airings?from=2026-12-19&"+query, nil, &p)
	return p.Items
}

func titles(list []guide.Airing) string {
	var out []string
	for _, a := range list {
		out = append(out, a.Title+"@"+a.StartAt.Format("15:04"))
	}
	return strings.Join(out, " ")
}

func TestApply(t *testing.T) {
	s, admin, c := setup(t)
	a, b, d := show("A", at(10, 0), at(11, 0)), show("B", at(11, 0), at(12, 0)), show("D", at(12, 0), at(13, 0))
	if r := apply(t, s, c, a, b, d); r.Added != 3 {
		t.Fatalf("first %+v", r)
	}
	if r := apply(t, s, c, a, b, d); r != (guide.Applied{}) {
		t.Errorf("the same again changed %+v", r)
	}
	ids := map[string]int64{}
	for _, x := range airings(admin, "") {
		ids[x.Title] = x.ID
	}
	// A and B trade places and keep who they are.
	a2, b2 := show("A", at(11, 0), at(12, 0)), show("B", at(10, 0), at(11, 0))
	if r := apply(t, s, c, b2, a2, d); r.Moved != 2 || r.Added+r.Removed != 0 {
		t.Errorf("trading places %+v", r)
	}
	for _, x := range airings(admin, "") {
		if ids[x.Title] != x.ID {
			t.Errorf("%s became another airing", x.Title)
		}
	}
	// Another programme takes the place of D at once.
	if r := apply(t, s, c, b2, a2, show("E", at(12, 0), at(13, 0))); r.Added != 1 || r.Removed != 1 {
		t.Errorf("a replacement %+v", r)
	}
	// D comes back.
	if r := apply(t, s, c, b2, a2, d); r.Restored != 1 || r.Removed != 1 {
		t.Errorf("a return %+v", r)
	}
	var detail guide.Detail
	admin.Want(http.StatusOK, "GET", "/api/v1/airings/"+itoa(ids["D"]), nil, &detail)
	if len(detail.Revisions) != 2 || detail.Revisions[0].Kind != "restored" || detail.Revision != 3 {
		t.Errorf("history of D: %+v", detail.Revisions)
	}
	var changes struct{ Items []guide.Revision }
	admin.Want(http.StatusOK, "GET", "/api/v1/schedule-changes?kind=rescheduled", nil, &changes)
	if len(changes.Items) != 2 || changes.Items[0].Airing == nil {
		t.Errorf("changes %+v", changes.Items)
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func TestMissingIsNotGone(t *testing.T) {
	s, admin, c := setup(t)
	var all []provider.Airing
	for h := range 10 {
		all = append(all, show(string(rune('A'+h)), at(10+h, 0), at(11+h, 0)))
	}
	apply(t, s, c, all...)
	// Cut short: nothing is removed, however often it happens.
	for range 3 {
		if r := apply(t, s, c, all[:3]...); !r.Partial || r.Removed != 0 {
			t.Fatalf("a short answer %+v", r)
		}
	}
	if r := apply(t, s, c); r.Removed != 0 {
		t.Fatalf("an empty answer %+v", r)
	}
	if got := airings(admin, ""); len(got) != 10 {
		t.Fatalf("%d are left", len(got))
	}
	// One hole must be seen twice.
	hole := append(append([]provider.Airing{}, all[:5]...), all[6:]...)
	if r := apply(t, s, c, hole...); r.Removed != 0 {
		t.Errorf("removed at once %+v", r)
	}
	if r := apply(t, s, c, hole...); r.Removed != 1 {
		t.Errorf("still not removed %+v", r)
	}
	// What was on already stays when the source forgets it.
	s.Guide.SetClock(func() time.Time { return at(14, 30) })
	for range 3 {
		apply(t, s, c, hole[5:]...)
	}
	if got := airings(admin, ""); len(got) != 9 {
		t.Errorf("the past was cut to %s", titles(got))
	}
}

func TestGuide(t *testing.T) {
	s, admin, c := setup(t)
	film := provider.Airing{Title: "Žiemos pasaka (subtitruota)", Name: "Žiemos pasaka", Description: "Drama", Start: at(20, 0), End: at(22, 30), Category: provider.Movie, Year: 2020}
	apply(t, s, c, show("Morning", at(5, 0), at(9, 0)), film, show("Late", at(23, 0), at(25, 0)))
	// Crossing midnight, a programme stays one.
	for _, q := range []string{"from=2026-12-21&to=2026-12-22", "from=2026-12-20&to=2026-12-22"} {
		var p struct{ Items []guide.Airing }
		admin.Want(http.StatusOK, "GET", "/api/v1/airings?"+q, nil, &p)
		n := 0
		for _, a := range p.Items {
			if a.Title == "Late" {
				n++
			}
		}
		if n != 1 {
			t.Errorf("%s has Late %d times", q, n)
		}
	}
	if got := airings(admin, "q=ziemos"); len(got) != 1 || got[0].SourceTitle == "" || got[0].Match != "pending" {
		t.Errorf("search %+v", got)
	}
	var now struct{ Items []guide.NowNext }
	admin.Want(http.StatusOK, "GET", "/api/v1/guide/now?at=2026-12-20T07:00:00Z&channel=one", nil, &now)
	if len(now.Items) != 1 || now.Items[0].Now == nil || now.Items[0].Now.Title != "Morning" || len(now.Items[0].Next) != 1 {
		t.Errorf("now %+v", now.Items)
	}
	var grid guide.Grid
	admin.Want(http.StatusOK, "GET", "/api/v1/guide/grid?from=2026-12-20T06:00:00Z&to=2026-12-20T21:00:00Z", nil, &grid)
	if len(grid.Rows) != 2 || len(grid.Rows[0].Airings) != 2 || len(grid.Rows[1].Airings) != 0 {
		t.Errorf("grid %+v", grid)
	}
	admin.Want(http.StatusUnprocessableEntity, "GET", "/api/v1/guide/grid?from=2026-12-20T06:00:00Z&to=2026-12-30T21:00:00Z", nil, nil)
	var st guide.Television
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/television?from=2026-12-20&to=2026-12-22", nil, &st)
	if st.Airings != 3 || st.Movies != 1 || st.Hours != 8.5 || len(st.Channels) != 1 {
		t.Errorf("stats %+v", st)
	}
	res := admin.Do(t.Context(), "GET", "/api/v1/exports/airings?format=csv&from=2026-12-20&to=2026-12-22", nil, nil)
	defer func() { _ = res.Body.Close() }()
	if b, _ := io.ReadAll(res.Body); strings.Count(string(b), "\n") != 4 {
		t.Errorf("export %s", b)
	}
}

func events(t *testing.T, s *apptest.Server) (n int) {
	t.Helper()
	if err := s.Store.Read().QueryRowContext(t.Context(), `SELECT count(*) FROM webhook_deliveries`).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAnnounce(t *testing.T) {
	s, admin, c := setup(t)
	admin.Want(http.StatusCreated, "POST", "/api/v1/webhooks", map[string]any{"name": "all", "url": "https://hooks.example.com/x", "enabled": true, "event_types": []string{"program.*"}}, nil)
	apply(t, s, c, show("A", at(10, 0), at(11, 0)), show("B", at(11, 0), at(12, 0)))
	if n := events(t, s); n != 0 {
		t.Fatalf("a first schedule sent %d events", n)
	}
	tick := func(h, m int) int {
		t.Helper()
		before := events(t, s)
		s.Guide.SetClock(func() time.Time { return at(h, m) })
		if err := s.Guide.AnnounceDue(store.System(t.Context(), "test")); err != nil {
			t.Fatal(err)
		}
		return events(t, s) - before
	}
	for _, step := range []struct{ h, m, want int }{
		{9, 49, 0},
		{9, 50, 1}, // A soon
		{9, 50, 0}, // not twice
		{10, 0, 1}, // A starts
		{10, 30, 0},
		{10, 50, 1}, // B soon
		{11, 0, 2},  // A ends, B starts
	} {
		if got := tick(step.h, step.m); got != step.want {
			t.Errorf("at %d:%02d %d events, want %d", step.h, step.m, got, step.want)
		}
	}
	// A restart repeats nothing.
	s.Restart()
	if got := tick(11, 0); got != 0 {
		t.Errorf("%d events again after a restart", got)
	}
}
