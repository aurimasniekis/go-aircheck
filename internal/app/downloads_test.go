package app_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/app"
	"github.com/aurimasniekis/go-aircheck/internal/apptest"
)

// fillDownload adds so many playbacks and airings that a download of them
// waits for its client.
func fillDownload(t *testing.T, s *apptest.Server, rows int) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'p', 'P', 'broadcast', 'tv24', 0, 0)",
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES
			('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 1, 0, 0, 0),
			('chn_2', 'two', 'prv_1', '2', 'Two', 'Two', 'radio', 'Europe/Vilnius', 1, 0, 0, 0)`,
		"INSERT INTO listings (id, provider_id, key, title, search_key, category, match_status, first_seen_at, last_seen_at) VALUES (1, 'prv_1', 'film', 'Film', 'film', 'movie', 'automatic', 0, 0)",
		"INSERT INTO tracks (id, identity_key, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (1, 'song', 'Song', 'song', 'song', 'music', 0, 0)",
	} {
		execSQL(t, s, q)
	}
	const numbers = "WITH RECURSIVE n(i) AS (SELECT 1 UNION ALL SELECT i + 1 FROM n WHERE i < ?) "
	const start = "1766188800000 + i * 1000" // 2025-12-20
	execSQL(t, s, `INSERT INTO playbacks (channel_id, track_id, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain) `+
		numbers+`SELECT 'chn_2', 1, `+start+`, 0, 0, 0, 'initial_observation', 0 FROM n`, rows)
	execSQL(t, s, `INSERT INTO airings (channel_id, listing_id, start_at, end_at, title, category, first_seen_at, last_seen_at) `+
		numbers+`SELECT 'chn_1', 1, `+start+`, `+start+` + 1000, 'Film', 'movie', 0, 0 FROM n`, rows)
}

// The log of a download that broke off says why, and has no error.
func TestBrokenDownloadLog(t *testing.T) {
	s, _ := apptest.Serve(t)
	fillDownload(t, s, 60_000)
	for _, path := range []string{"/api/v1/exports/playbacks?from=2025-12-19", "/api/v1/exports/airings?from=2025-12-19"} {
		for _, reason := range []string{"the client went away", "the session or token ended"} {
			c := s.Admin()
			before := len(s.Logs())
			res := c.Do(t.Context(), "GET", path, nil, nil)
			if _, err := io.ReadFull(res.Body, make([]byte, 1000)); err != nil {
				t.Fatal(err)
			}
			if reason == "the client went away" {
				_ = res.Body.Close()
			} else {
				c.Want(http.StatusNoContent, "POST", "/api/v1/auth/logout", nil, nil)
				_, _ = io.Copy(io.Discard, res.Body)
				_ = res.Body.Close()
			}
			var logs string
			apptest.Eventually(t, "the log of "+path, func() bool {
				logs = s.Logs()[before:]
				return strings.Contains(logs, `"panicked":true`)
			})
			if !strings.Contains(logs, `"reason":"`+reason+`"`) || strings.Contains(logs, `"level":"ERROR"`) {
				t.Errorf("%s, %s: %s", path, reason, logs)
			}
		}
	}
}

// A download that takes long ends with the session or token that started it.
// It ends as a broken one, so that nobody takes the part for the whole.
func TestDownloadEndsWithAccess(t *testing.T) {
	const recheck = 50 * time.Millisecond
	const rows = 60_000 // more than the connection holds while nobody reads
	s := apptest.NewWith(t, func(o *app.Options) { o.StreamRecheck = recheck })
	admin := s.Admin()
	fillDownload(t, s, rows)

	const period = "&from=2025-12-19&to=2025-12-23"
	for _, path := range []string{"/api/v1/exports/playbacks?format=json" + period, "/api/v1/exports/playbacks?format=csv" + period,
		"/api/v1/exports/airings?format=json" + period, "/api/v1/exports/airings?format=csv" + period} {
		for _, withToken := range []bool{false, true} {
			name := strings.TrimSuffix(strings.TrimPrefix(path, "/api/v1/exports/"), period)
			if withToken {
				name += ", token"
			}
			t.Run(name, func(t *testing.T) {
				c := s.Admin()
				end := func() { c.Want(http.StatusNoContent, "POST", "/api/v1/auth/logout", nil, nil) }
				if withToken {
					issued := issue(t, admin, "*", "*")
					c = s.WithToken(issued.Token)
					end = func() { admin.Want(http.StatusNoContent, "DELETE", "/api/v1/auth/tokens/"+issued.ID, nil, nil) }
				}
				whole := download(t, c, path, func() {})
				if whole.err != nil || whole.lines < rows {
					t.Fatalf("the whole download: %d lines, %v", whole.lines, whole.err)
				}
				part := download(t, c, path, func() { end(); time.Sleep(10 * recheck) })
				if part.err == nil || part.lines >= rows {
					t.Errorf("ended with %d of %d lines, %v", part.lines, whole.lines, part.err)
				}
			})
		}
	}
}

type downloaded struct {
	lines int
	err   error
}

// download reads the start, calls meanwhile and reads the rest.
func download(t *testing.T, c *apptest.Client, path string, meanwhile func()) downloaded {
	t.Helper()
	res := c.Do(t.Context(), "GET", path, nil, nil)
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode != http.StatusOK {
		t.Fatalf("GET %s: %s", path, res.Status)
	}
	first := make([]byte, 1000)
	if _, err := io.ReadFull(res.Body, first); err != nil {
		t.Fatal(err)
	}
	meanwhile()
	rest, err := io.ReadAll(res.Body)
	return downloaded{strings.Count(string(first)+string(rest), "\n"), err}
}
