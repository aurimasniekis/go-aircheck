package app_test

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"io"
	"net/http"
	"runtime"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/app"
	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-x/sqlitedb"
)

// addChannels adds what the airings and playbacks of a download test refer to:
// seven television channels, two radio stations, a listing and a track.
func addChannels(t *testing.T, s *apptest.Server) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'p', 'P', 'broadcast', 'tv24', 0, 0)",
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at)
			WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < 9)
			SELECT 'chn_' || i, 'c' || i, 'prv_1', i, 'Channel ' || i, 'Channel ' || i, iif(i < 8, 'television', 'radio'), 'Europe/Vilnius', 1, 0, 0, 0 FROM n`,
		"INSERT INTO listings (id, provider_id, key, title, search_key, category, match_status, first_seen_at, last_seen_at) VALUES (1, 'prv_1', 'film', 'Film', 'film', 'movie', 'automatic', 0, 0)",
		"INSERT INTO tracks (id, identity_key, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (1, 'song', 'Song', 'song', 'song', 'music', 0, 0)",
	} {
		execSQL(t, s, q)
	}
}

const downloadStart = 1766188800000 // 2025-12-20

// A download that nobody reads holds no database reader: more of them than
// there are readers all complete, and other requests are answered meanwhile.
func TestPausedDownloads(t *testing.T) {
	const rows = 60_000 // more than the connection holds while nobody reads
	const recheck = 50 * time.Millisecond
	s := apptest.NewWith(t, func(o *app.Options) { o.StreamRecheck = recheck })
	admin := s.Admin()
	addChannels(t, s)
	const numbers = "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?) "
	const start = "? + i * 1000"
	execSQL(t, s, `INSERT INTO playbacks (channel_id, track_id, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain) `+
		numbers+`SELECT 'chn_8', 1, `+start+`, 0, 0, 0, 'initial_observation', 0 FROM n`, rows, downloadStart)
	execSQL(t, s, `INSERT INTO airings (channel_id, listing_id, start_at, end_at, title, category, first_seen_at, last_seen_at) `+
		numbers+`SELECT 'chn_1', 1, `+start+`, `+start+` + 1000, 'Film', 'movie', 0, 0 FROM n`, rows, downloadStart, downloadStart)

	// As many readers as sqlitedb opens, and more downloads than that.
	downloads := max(4, runtime.GOMAXPROCS(0)) + 2
	var paused []*http.Response
	for i := range downloads {
		path := []string{"/api/v1/exports/playbacks", "/api/v1/exports/airings?from=2025-12-19"}[i%2]
		res := admin.Do(t.Context(), "GET", path, nil, nil)
		defer func() { _ = res.Body.Close() }()
		if _, err := io.ReadFull(res.Body, make([]byte, 1000)); err != nil {
			t.Fatalf("download %d: %v", i, err)
		}
		paused = append(paused, res)
	}
	// Their sessions are checked meanwhile, and other requests are answered.
	time.Sleep(10 * recheck)
	admin.Want(http.StatusOK, "GET", "/api/v1/channels", nil, nil)
	for i, res := range paused {
		b, err := io.ReadAll(res.Body)
		if err != nil || len(b) < rows*50 {
			t.Errorf("download %d: %d more bytes, %v", i, len(b), err)
		}
	}
}

// A download reads in pages. Rows that start at the same time on both sides of
// a page border are all in it, once, in the order of start and number.
func TestDownloadPages(t *testing.T) {
	s := apptest.New(t)
	admin := s.Admin()
	addChannels(t, s)
	const rows = 3500
	// Numbers do not follow the start times. Three playbacks start at each
	// time, and an airing on each of seven channels, so ties cross the borders
	// of pages of a thousand.
	const numbers = "WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM n WHERE i + 1 < ?) "
	execSQL(t, s, `INSERT INTO playbacks (channel_id, track_id, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain) `+
		numbers+`SELECT iif(i % 2, 'chn_8', 'chn_9'), 1, ? + (i * 11 % ?) / 3 * 1000, 0, 0, 0, 'initial_observation', 0 FROM n`, rows, downloadStart, rows)
	execSQL(t, s, `INSERT INTO airings (channel_id, listing_id, start_at, end_at, title, category, first_seen_at, last_seen_at) `+
		numbers+`SELECT 'chn_' || (i % 7 + 1), 1, ? + (i * 11 % ?) / 7 * 1000, ? + (i * 11 % ?) / 7 * 1000 + 1000, 'Film', 'movie', 0, 0 FROM n`,
		rows, downloadStart, rows, downloadStart, rows)

	// ordered is what a query of the database gives.
	ordered := func(table, where string) (ids []int64) {
		err := s.Store.DB.Tx(t.Context(), "test", func(tx *sqlitedb.Tx) error {
			res, err := tx.QueryContext(t.Context(), "SELECT id FROM "+table+" WHERE "+where+" ORDER BY start_at, id")
			if err != nil {
				return err
			}
			defer func() { _ = res.Close() }()
			for res.Next() {
				var id int64
				if err := res.Scan(&id); err != nil {
					return err
				}
				ids = append(ids, id)
			}
			return res.Err()
		})
		if err != nil {
			t.Fatal(err)
		}
		return ids
	}
	limited := issue(t, admin, "*", "*")
	admin.Want(http.StatusOK, "PUT", "/api/v1/token-limits/"+limited.ID, map[string]any{"channels": []string{"chn_9", "chn_2"}, "history_days": 0}, nil)
	token := s.WithToken(limited.Token)

	// The period starts at a time that several rows share.
	from := int64(downloadStart + 100_000)
	since := "&from=" + time.UnixMilli(from).UTC().Format(time.RFC3339)
	for _, tc := range []struct {
		name    string
		who     *apptest.Client
		query   string
		table   string
		where   string
		atLeast int
	}{
		{"playbacks", admin, "playbacks?", "playbacks", "1", rows},
		{"playbacks of a period", admin, "playbacks?" + since, "playbacks", "start_at >= " + strconv.FormatInt(from, 10), 3000},
		{"playbacks of two stations", admin, "playbacks?channel=c8,c9", "playbacks", "1", rows},
		{"playbacks of a limited token", token, "playbacks?", "playbacks", "channel_id = 'chn_9'", 1500},
		{"airings", admin, "airings?from=2025-12-19", "airings", "1", rows},
		{"airings of a period", admin, "airings?" + since, "airings", "end_at > " + strconv.FormatInt(from, 10), 2500},
		{"airings of two channels", admin, "airings?channel=c1,c2&from=2025-12-19", "airings", "channel_id IN ('chn_1', 'chn_2')", 1000},
		{"airings of a limited token", token, "airings?from=2025-12-19", "airings", "channel_id = 'chn_2'", 500},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := ordered(tc.table, tc.where)
			if len(want) < tc.atLeast {
				t.Fatalf("only %d rows to download", len(want))
			}
			get := func(format string) []byte {
				res := tc.who.Do(t.Context(), "GET", "/api/v1/exports/"+tc.query+"&format="+format, nil, nil)
				defer func() { _ = res.Body.Close() }()
				b, err := io.ReadAll(res.Body)
				if res.StatusCode != http.StatusOK || err != nil {
					t.Fatalf("%s: %s, %v", format, res.Status, err)
				}
				return b
			}
			var items []struct{ ID int64 }
			if err := json.Unmarshal(get("json"), &items); err != nil {
				t.Fatal(err)
			}
			var inJSON []int64
			for _, item := range items {
				inJSON = append(inJSON, item.ID)
			}
			records, err := csv.NewReader(bytes.NewReader(get("csv"))).ReadAll()
			if err != nil {
				t.Fatal(err)
			}
			var inCSV []int64
			for _, r := range records[1:] {
				id, _ := strconv.ParseInt(r[0], 10, 64)
				inCSV = append(inCSV, id)
			}
			if !slices.Equal(inJSON, want) || !slices.Equal(inCSV, want) {
				t.Errorf("%d rows in JSON and %d in CSV, want %d in order", len(inJSON), len(inCSV), len(want))
			}
		})
	}
}
