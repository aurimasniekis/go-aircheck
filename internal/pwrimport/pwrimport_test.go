package pwrimport_test

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/pwrimport"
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
	rep, err := pwrimport.Run(t.Context(), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: tr.path, DryRun: dry})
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
		if _, err := pwrimport.Run(t.Context(), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: tr.path}); err == nil {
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
	rep, err := pwrimport.Run(t.Context(), s.Store, s.Sources, s.Channels, testLog(), pwrimport.Options{Path: path})
	if err != nil || !rep.OK() {
		t.Fatalf("%+v, %v", rep, err)
	}
}
