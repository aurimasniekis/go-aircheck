package pwrimport_test

import (
	"database/sql"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/nats-io/jwt/v2"
	"github.com/nats-io/nkeys"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/pwrimport"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// tracker is an artificial database with the tracker's schema.
type tracker struct {
	t    *testing.T
	path string
	db   *sql.DB
}

const schema = `
CREATE TABLE schema_migrations (version INTEGER PRIMARY KEY, name TEXT NOT NULL, applied_at TEXT NOT NULL);
INSERT INTO schema_migrations VALUES (1, '0001_init.sql', '2026-10-01T00:00:00Z');
CREATE TABLE artists (id INTEGER PRIMARY KEY, name_key TEXT NOT NULL UNIQUE, name TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE tracks (id INTEGER PRIMARY KEY, identity_key TEXT NOT NULL UNIQUE, artist_id INTEGER, title TEXT NOT NULL, title_key TEXT NOT NULL, kind TEXT NOT NULL, first_observed_at TEXT NOT NULL, last_observed_at TEXT NOT NULL);
CREATE TABLE plays (id INTEGER PRIMARY KEY, track_id INTEGER NOT NULL, upstream_uid TEXT, upstream_start_at TEXT, start_at TEXT NOT NULL, start_authoritative INTEGER NOT NULL, first_observed_at TEXT NOT NULL,
  last_observed_at TEXT NOT NULL, observation_count INTEGER NOT NULL DEFAULT 1, reason TEXT NOT NULL, uncertain INTEGER NOT NULL);
CREATE TABLE observations (id INTEGER PRIMARY KEY, observed_at TEXT NOT NULL, track_id INTEGER NOT NULL, play_id INTEGER, upstream_uid TEXT, upstream_date TEXT, program TEXT, fetch_mode TEXT NOT NULL, raw_payload TEXT);
CREATE TABLE collector_state (id INTEGER PRIMARY KEY, current_play_id INTEGER, first_success_at TEXT, last_success_at TEXT);
INSERT INTO artists VALUES (1, 'artist', 'Artist', '2026-11-01T10:00:00.000Z');`

func newTracker(t *testing.T) *tracker {
	t.Helper()
	tr := &tracker{t: t, path: filepath.Join(t.TempDir(), "pwr.db")}
	var err error
	if tr.db, err = sql.Open("sqlite", tr.path); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tr.db.Close() })
	tr.exec(schema)
	for i := 1; i <= 3; i++ {
		title := fmt.Sprintf("Song %d", i)
		tr.exec(`INSERT INTO tracks VALUES (?, ?, 1, ?, ?, 'music', '2026-11-01T10:00:00.000Z', '2026-11-01T12:00:00.000Z')`, i, normalize.TrackKey("Artist", title), title, normalize.Key(title))
	}
	return tr
}

func (tr *tracker) exec(q string, args ...any) {
	tr.t.Helper()
	if _, err := tr.db.ExecContext(tr.t.Context(), q, args...); err != nil {
		tr.t.Fatal(err)
	}
}

func text(t time.Time) string { return t.UTC().Format("2006-01-02T15:04:05.000Z") }

var start = time.Date(2026, 11, 1, 10, 0, 0, 0, time.UTC)

// play adds a play with an observation each minute for three minutes.
func (tr *tracker) play(id int, at time.Time) {
	tr.exec(`INSERT INTO plays VALUES (?, ?, ?, ?, ?, 1, ?, ?, 3, 'upstream_event', 0)`, id, id%3+1, fmt.Sprint("u", id), text(at), text(at), text(at.Add(time.Second)), text(at.Add(2*time.Minute+time.Second)))
	for m := range 3 {
		tr.exec(`INSERT INTO observations (observed_at, track_id, play_id, upstream_uid, program, fetch_mode) VALUES (?, ?, ?, ?, 'Morning', 'direct')`,
			text(at.Add(time.Duration(m)*time.Minute+time.Second)), id%3+1, id, fmt.Sprint("u", id))
	}
	tr.exec(`INSERT OR REPLACE INTO collector_state VALUES (1, ?, ?, ?)`, id, text(start), text(at.Add(2*time.Minute+time.Second)))
}

func run(t *testing.T, s *apptest.Server, tr *tracker, dry bool) pwrimport.Report {
	t.Helper()
	rep, err := pwrimport.Run(store.System(t.Context(), "test"), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: tr.path, DryRun: dry})
	if err != nil {
		t.Fatal(err)
	}
	return rep
}

func count(t *testing.T, s *apptest.Server, table string) (n int) {
	t.Helper()
	if err := s.Store.Read().QueryRowContext(t.Context(), `SELECT count(*) FROM `+table).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestImport(t *testing.T) {
	tr := newTracker(t)
	for i := 1; i <= 10; i++ {
		tr.play(i, start.Add(time.Duration(i)*3*time.Minute))
	}
	tr.play(11, start.Add(2*time.Hour)) // after a pause
	s := apptest.New(t)

	if rep := run(t, s, tr, true); !rep.OK() || rep.Playbacks.Added != 11 || count(t, s, "playbacks") != 0 {
		t.Fatalf("dry run %+v", rep)
	}
	rep := run(t, s, tr, false)
	if !rep.OK() || rep.Playbacks.Added != 11 || rep.Observations.Added != 33 || rep.Gaps != 1 || rep.Programs != 1 {
		t.Fatalf("import %+v", rep)
	}
	if n := count(t, s, "event_outbox") + count(t, s, "webhook_deliveries"); n != 0 {
		t.Errorf("an import published %d events", n)
	}
	// Again: nothing is new. Then the tracker went on.
	if rep = run(t, s, tr, false); !rep.OK() || rep.Playbacks.Known != 11 || count(t, s, "playbacks") != 11 || count(t, s, "observations") != 33 {
		t.Fatalf("again %+v", rep)
	}
	tr.play(12, start.Add(2*time.Hour+3*time.Minute))
	tr.exec(`UPDATE plays SET last_observed_at = ?, observation_count = 4 WHERE id = 11`, text(start.Add(2*time.Hour+150*time.Second)))
	if rep = run(t, s, tr, false); !rep.OK() || rep.Playbacks.Added != 1 || rep.Playbacks.Updated != 1 || rep.Observations.Added != 3 {
		t.Fatalf("incremental %+v", rep)
	}
	ch, err := s.Channels.Get(t.Context(), "power-hit-radio")
	if err != nil || !ch.State.FirstAt.Equal(start) {
		t.Errorf("coverage begins %v, %v", ch.State.FirstAt, err)
	}
}

// rows counts the rows of every table.
func rows(t *testing.T, s *apptest.Server) map[string]int {
	t.Helper()
	q, err := s.Store.Read().QueryContext(t.Context(), `SELECT name FROM sqlite_schema WHERE type = 'table' AND sql NOT LIKE 'CREATE VIRTUAL%'`)
	tables, err := store.Collect(q, err, func(r *sql.Rows) (name string, err error) { return name, r.Scan(&name) })
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]int{}
	for _, table := range tables {
		out[table] = count(t, s, table)
	}
	return out
}

// publishTo turns on Pulse and a webhook for every event. Nothing runs that
// would send, so what is published stays queued.
func publishTo(t *testing.T, s *apptest.Server) {
	t.Helper()
	admin := s.Admin()
	account, err := nkeys.CreateAccount()
	if err != nil {
		t.Fatal(err)
	}
	user, err := nkeys.CreateUser()
	if err != nil {
		t.Fatal(err)
	}
	pub, _ := user.PublicKey()
	claims := jwt.NewUserClaims(pub)
	claims.Tags.Add("pulse-client:app")
	token, err := claims.Encode(account)
	if err != nil {
		t.Fatal(err)
	}
	seed, _ := user.Seed()
	creds, err := jwt.FormatUserConfig(token, seed)
	if err != nil {
		t.Fatal(err)
	}
	admin.Put(http.StatusOK, "/api/v1/settings/pulse", map[string]any{"enabled": true, "url": "nats://127.0.0.1:1", "prefix": "evt.aircheck", "credentials": string(creds)}, nil)
	admin.Put(http.StatusOK, "/api/v1/settings/webhooks", map[string]any{"allow_http": true, "allowed_networks": []string{"127.0.0.0/8"}}, nil)
	admin.Want(http.StatusCreated, "POST", "/api/v1/webhooks", map[string]any{"name": "All", "url": "http://127.0.0.1:1/", "enabled": true, "event_types": []string{}}, nil)
}

// queued counts the events waiting for Pulse and for webhooks.
func queued(t *testing.T, s *apptest.Server) int {
	t.Helper()
	return count(t, s, "event_outbox") + count(t, s, "webhook_deliveries")
}

// A dry run on a database without the station, or without its channel, changes
// nothing, and says what the import then does. Neither publishes anything.
func TestImportDryRunSavesNothing(t *testing.T) {
	for name, prepare := range map[string]func(*testing.T, *apptest.Server){
		"no provider": func(*testing.T, *apptest.Server) {},
		"a provider without its channel": func(t *testing.T, s *apptest.Server) {
			if _, err := s.Sources.Create(store.System(t.Context(), "test"), sources.Input{Type: "power_hit_radio", Enabled: true}); err != nil {
				t.Fatal(err)
			}
		},
	} {
		t.Run(name, func(t *testing.T) {
			tr := newTracker(t)
			tr.play(1, start)
			s := apptest.New(t)
			publishTo(t, s)
			prepare(t, s)
			events := queued(t, s)
			before := rows(t, s)
			dry := run(t, s, tr, true)
			if after := rows(t, s); !maps.Equal(before, after) {
				for table, n := range after {
					if n != before[table] {
						t.Errorf("%s: %d rows before the dry run, %d after", table, before[table], n)
					}
				}
			}
			rep := run(t, s, tr, false)
			if !dry.OK() || dry.Provider != rep.Provider || dry.Channel != rep.Channel || dry.Playbacks != rep.Playbacks || dry.Observations != rep.Observations {
				t.Errorf("dry run %+v, import %+v", dry, rep)
			}
			if n := queued(t, s) - events; n != 0 {
				t.Errorf("the import published %d events", n)
			}
		})
	}
}

// Both ran for a while: what both saw stays one playback.
func TestImportBesideCollection(t *testing.T) {
	tr := newTracker(t)
	tr.play(1, start)
	s := apptest.New(t)
	run(t, s, tr, false)
	if _, err := s.Store.Write().ExecContext(t.Context(), `INSERT INTO playbacks (channel_id, track_id, upstream_uid, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain)
		SELECT channel_id, (SELECT id FROM tracks WHERE title = 'Song 3'), 'u2', ?1, 1, ?1 + 5000, ?1 + 5000, 'upstream_event', 0 FROM playbacks`, start.Add(3*time.Minute).UnixMilli()); err != nil {
		t.Fatal(err)
	}
	tr.play(2, start.Add(3*time.Minute))
	if rep := run(t, s, tr, false); !rep.OK() || rep.Playbacks.Merged != 1 || count(t, s, "playbacks") != 2 {
		t.Errorf("report %+v", rep)
	}
}

func TestImportRefuses(t *testing.T) {
	s := apptest.New(t)
	for name, change := range map[string]string{
		"a newer schema":   `INSERT INTO schema_migrations VALUES (2, 'x', 'x')`,
		"a missing column": `ALTER TABLE observations DROP COLUMN program`,
	} {
		tr := newTracker(t)
		tr.exec(change)
		if _, err := pwrimport.Run(store.System(t.Context(), "test"), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: tr.path}); err == nil {
			t.Errorf("%s was accepted", name)
		}
	}
}

// TestProductionCopy imports a real copy. It is not part of the repository:
// AIRCHECK_PWR_COPY=/path/to/copy.db go test ./internal/pwrimport -run Copy
func TestProductionCopy(t *testing.T) {
	path := os.Getenv("AIRCHECK_PWR_COPY")
	if path == "" {
		t.Skip("set AIRCHECK_PWR_COPY to the path of a copy")
	}
	s := apptest.New(t)
	rep, err := pwrimport.Run(store.System(t.Context(), "test"), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: path})
	if err != nil || !rep.OK() {
		t.Fatalf("%+v, %v", rep, err)
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = db.Close() }()
	for _, p := range [][2]string{
		{"2026-10-18T00:00:00+03:00", "2027-01-01T00:00:00+02:00"}, // everything
		{"2026-10-24T00:00:00+03:00", "2026-10-31T00:00:00+02:00"}, // the week clocks went back
		{"2026-12-14T00:00:00+02:00", "2026-12-21T00:00:00+02:00"},
	} {
		sameStatistics(t, s, db, p[0], p[1])
	}
}

// sameStatistics asks the tracker's own questions of its database, and
// compares the answers with AirCheck's.
func sameStatistics(t *testing.T, s *apptest.Server, db *sql.DB, from, to string) {
	t.Helper()
	utc := func(v string) string {
		at, err := time.Parse(time.RFC3339, v)
		if err != nil {
			t.Fatal(err)
		}
		return text(at)
	}
	const tables = ` FROM plays p JOIN tracks t ON t.id = p.track_id LEFT JOIN artists a ON a.id = t.artist_id WHERE t.kind = 'music' AND p.start_at >= ? AND p.start_at < ?`
	query := "from=" + url.QueryEscape(from) + "&to=" + url.QueryEscape(to)
	admin := s.Admin()

	var want, got struct {
		Plays   int `json:"plays"`
		Tracks  int `json:"tracks"`
		Artists int `json:"artists"`
	}
	if err := db.QueryRowContext(t.Context(), `SELECT count(*), count(DISTINCT p.track_id), count(DISTINCT t.artist_id)`+tables, utc(from), utc(to)).Scan(&want.Plays, &want.Tracks, &want.Artists); err != nil {
		t.Fatal(err)
	}
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/summary?"+query, nil, &got)
	if got != want || got.Plays == 0 {
		t.Errorf("%s: summary %+v, the tracker has %+v", from, got, want)
	}

	// Ties can be in another order, so counts are compared by name.
	for by, column := range map[string]string{"track": "a.name || ' - ' || t.title", "artist": "a.name"} {
		rows, err := db.QueryContext(t.Context(), `SELECT `+column+`, count(*)`+tables+` GROUP BY 1`, utc(from), utc(to))
		counts := map[string]int{}
		if _, err := store.Collect(rows, err, func(r *sql.Rows) (x struct{}, err error) {
			var name string
			var n int
			err = r.Scan(&name, &n)
			counts[name] = n
			return x, err
		}); err != nil {
			t.Fatal(err)
		}
		ordered := slices.Sorted(maps.Values(counts))
		slices.Reverse(ordered)
		var top struct {
			Items []struct {
				Plays  int `json:"plays"`
				Artist struct {
					Name string `json:"name"`
				} `json:"artist"`
				Track struct {
					Title  string `json:"title"`
					Artist struct {
						Name string `json:"name"`
					} `json:"artist"`
				} `json:"track"`
			} `json:"items"`
		}
		admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/top?limit=100&by="+by+"&"+query, nil, &top)
		if len(top.Items) != 100 {
			t.Errorf("%s: %d in the top of %s", from, len(top.Items), by)
		}
		for i, r := range top.Items {
			name := r.Artist.Name
			if by == "track" {
				name = r.Track.Artist.Name + " - " + r.Track.Title
			}
			if r.Plays != ordered[i] || r.Plays != counts[name] {
				t.Errorf("%s: number %d of %s has %d plays; the tracker has %d for it, and %d at that place", from, i+1, by, r.Plays, counts[name], ordered[i])
			}
		}
	}

	var hours struct {
		Hours [24]int `json:"hours"`
	}
	admin.Want(http.StatusOK, "GET", "/api/v1/stats/radio/distribution?tz=Europe/Vilnius&"+query, nil, &hours)
	zone, err := time.LoadLocation("Europe/Vilnius")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := db.QueryContext(t.Context(), `SELECT p.start_at`+tables, utc(from), utc(to))
	var byHour [24]int
	if _, err := store.Collect(rows, err, func(r *sql.Rows) (x struct{}, err error) {
		var at string
		if err := r.Scan(&at); err != nil {
			return x, err
		}
		v, err := time.Parse(time.RFC3339, at)
		byHour[v.In(zone).Hour()]++
		return x, err
	}); err != nil {
		t.Fatal(err)
	}
	if hours.Hours != byHour {
		t.Errorf("%s: by hour %v, the tracker has %v", from, hours.Hours, byHour)
	}
}
