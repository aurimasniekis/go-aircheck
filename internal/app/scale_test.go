package app_test

import (
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
)

// TestScale asks the pages people open most on a large history: 120
// television channels with a month of schedules, and three years of radio.
// The limit is generous; it is there to notice a query without an index.
func TestScale(t *testing.T) {
	if testing.Short() {
		t.Skip("fills a large database")
	}
	const limit = 1500 * time.Millisecond
	s := apptest.New(t)
	admin := s.Admin()
	now := time.Now().UTC().Truncate(time.Hour).UnixMilli()
	const count = `WITH RECURSIVE n(i) AS (SELECT 0 UNION ALL SELECT i + 1 FROM n WHERE i + 1 < `
	for _, q := range []string{
		`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0)`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) ` + count + `120) SELECT 'chn_' || i, 'c' || i, 'prv_1', i, 'Channel ' || i, 'Channel ' || i, 'television', 'Europe/Vilnius', 1, 0, 0, 0 FROM n`,
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES ('chn_r', 'radio', 'prv_1', 'r', 'Radio', 'Radio', 'radio', 'Europe/Vilnius', 1, 0, 0, 0)`,
		`INSERT INTO media (id, kind, title, year, genres, provider, created_at) ` + count + `4000) SELECT i + 1, CASE WHEN i % 3 THEN 'movie' ELSE 'series' END, 'Film ' || i, 1950 + i % 75, '["Drama"]', 'tmdb', 0 FROM n`,
		`INSERT INTO media_ratings (media_id, source, value, scale, votes, retrieved_at) SELECT id, 'tmdb', id % 100 / 10.0, 10, id, 0 FROM media`,
		`INSERT INTO media_titles (media_id, language, title, search_key, kind) SELECT id, '', title, lower(title), 'original' FROM media`,
		`INSERT INTO listings (id, provider_id, key, title, search_key, category, media_id, match_status, first_seen_at, last_seen_at) ` + count + `12000) SELECT i + 1, 'prv_1', 'k' || i, 'Programme ' || i, 'programme ' || i, CASE WHEN i % 3 THEN 'news' ELSE 'movie' END, CASE WHEN i % 3 THEN NULL ELSE i / 3 + 1 END, CASE WHEN i % 3 THEN 'unmatched' ELSE 'automatic' END, 0, 0 FROM n`,
		// 120 channels, 30 days, one an hour: 86,400 airings.
		`INSERT INTO airings (channel_id, listing_id, start_at, end_at, title, category, media_id, first_seen_at, last_seen_at) ` + count + `86400) SELECT 'chn_' || (i % 120), l.id, ?1 + (i / 120 - 552) * 3600000, ?1 + (i / 120 - 551) * 3600000, l.title, l.category, l.media_id, 0, 0 FROM n JOIN listings l ON l.id = (i * 7919) % 12000 + 1`,
		`INSERT INTO artists (id, name, name_key, search_key, created_at) ` + count + `4000) SELECT i + 1, 'Artist ' || i, 'artist ' || i, 'artist ' || i, 0 FROM n`,
		`INSERT INTO tracks (id, identity_key, artist_id, title, title_key, search_key, kind, first_observed_at, last_observed_at) ` + count + `9000) SELECT i + 1, 'k' || i, i % 4000 + 1, 'Song ' || i, 'song ' || i, 'artist ' || (i % 4000) || ' song ' || i, 'music', 0, 0 FROM n`,
		// Three years, a track every four minutes: 394,200 playbacks.
		`INSERT INTO playbacks (channel_id, track_id, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain) ` + count + `394200) SELECT 'chn_r', (i * 31) % 9000 + 1, ?1 - i * 240000, 1, ?1 - i * 240000, ?1 - i * 240000 + 200000, 'upstream_event', 0 FROM n`,
		`UPDATE channel_state SET first_success_at = ?1 - 94608000000, last_success_at = ?1`,
		`ANALYZE`,
	} {
		args := []any{}
		if strings.Contains(q, "?1") {
			args = append(args, now)
		}
		if _, err := s.Store.Write().ExecContext(t.Context(), q, args...); err != nil {
			t.Fatalf("%.80s: %v", q, err)
		}
	}
	at := func(h int) string {
		return time.UnixMilli(now).UTC().Add(time.Duration(h) * time.Hour).Format(time.RFC3339)
	}
	for _, path := range []string{
		"/guide/now", "/guide/grid?from=" + at(-2) + "&to=" + at(22), "/airings", "/airings?category=movie&min_rating=7", "/airings?q=programme+777", "/media", "/media?when=today&sort=rating", "/media?q=film", "/matches", "/matches?status=automatic",
		"/schedule-changes", "/stats/television", "/now-playing", "/playbacks", "/playbacks?q=song+77", "/tracks?sort=plays", "/artists?sort=plays", "/tracks/5", "/artists/5",
		"/stats/radio/summary?from=" + at(-24*365), "/stats/radio/top?from=" + at(-24*365), "/stats/radio/top?by=artist", "/stats/radio/airplay?from=" + at(-24*365), "/stats/radio/distribution?from=" + at(-24*365), "/stats/radio/rotation",
	} {
		started := time.Now()
		admin.Want(http.StatusOK, "GET", "/api/v1"+path, nil, nil)
		took := time.Since(started)
		t.Logf("%6d ms  %s", took.Milliseconds(), path)
		if took > limit && !raceEnabled {
			t.Errorf("%s took %s", path, took.Round(time.Millisecond))
		}
	}
}
