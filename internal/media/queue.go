package media

import (
	"context"
	"database/sql"
	"errors"
	"strconv"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Priorities of the queue: what people look at first comes first.
const (
	PriorityNow      = 1
	PrioritySoon     = 2
	PriorityToday    = 3
	PriorityWatched  = 4 // a watchlist waits for it
	PriorityUpcoming = 5
	PriorityRecent   = 6
	PriorityBackfill = 7
)

// Kinds of jobs.
const (
	jobListing = "listing"
	jobMedia   = "media"
	jobSeason  = "season"
	jobArtist  = "artist"
	jobTrack   = "track"
)

const (
	maxAttempts = 6
	idle        = time.Minute
)

type job struct {
	id       int64
	kind     string
	subject  string
	attempts int
}

// enqueue adds work, or brings queued work forward.
func (s *Service) enqueue(ctx context.Context, tx *sqlitedb.Tx, kind, subject string, priority int) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO enrich_jobs (kind, subject, priority, next_at, created_at) VALUES (?1, ?2, ?3, ?4, ?4)
		ON CONFLICT (kind, subject) DO UPDATE SET priority = min(priority, ?3), next_at = CASE WHEN state = 'failed' THEN ?4 ELSE next_at END, attempts = CASE WHEN state = 'failed' THEN 0 ELSE attempts END, state = 'queued'`,
		kind, subject, priority, s.now().UnixMilli())
	if err == nil {
		tx.AfterCommit(s.Wake)
	}
	return err
}

// Listing is the hook of the guide for a programme that is new.
func (s *Service) Listing(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, id int64, startAt time.Time) error {
	var category, kind string
	if err := tx.QueryRowContext(ctx, `SELECT category, external_kind FROM listings WHERE id = ?`, id).Scan(&category, &kind); err != nil {
		return err
	}
	if kindOf(category, kind) == "" || !c.Enrich {
		// News and local shows are complete without a film database, and so is
		// what a channel shows that wants no metadata.
		_, err := tx.ExecContext(ctx, `UPDATE listings SET match_status = 'unmatched' WHERE id = ? AND match_status = 'pending'`, id)
		return err
	}
	return s.enqueue(ctx, tx, jobListing, strconv.FormatInt(id, 10), priority(startAt, s.now()))
}

// kindOf is what to look for, or empty for what is not looked up.
func kindOf(category, externalKind string) string {
	switch {
	case category == provider.Movie, externalKind == "movie":
		return metadata.Movie
	case category == provider.Series, externalKind == "series":
		return metadata.Show
	}
	return ""
}

func priority(start, now time.Time) int {
	switch d := start.Sub(now); {
	case d < -3*time.Hour:
		return PriorityRecent
	case d <= 0:
		return PriorityNow
	case d <= 3*time.Hour:
		return PrioritySoon
	case d <= 24*time.Hour:
		return PriorityToday
	}
	return PriorityUpcoming
}

// Airing is the hook of the guide for an airing that is new or changed: it
// finds the episode of a known series.
func (s *Service) Airing(ctx context.Context, tx *sqlitedb.Tx, id int64) error {
	var media, season, episode sql.NullInt64
	var kind sql.NullString
	var linked sql.NullInt64
	err := tx.QueryRowContext(ctx, `SELECT a.media_id, a.season, a.episode, a.episode_id, m.kind FROM airings a LEFT JOIN media m ON m.id = a.media_id WHERE a.id = ?`, id).Scan(&media, &season, &episode, &linked, &kind)
	if err != nil || !media.Valid || !season.Valid || !episode.Valid || linked.Valid || kind.String != metadata.Show {
		return err
	}
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM episodes WHERE media_id = ? AND season = ?)`, media.Int64, season.Int64).Scan(&known); err != nil {
		return err
	}
	if known {
		return linkEpisodes(ctx, tx, media.Int64, season.Int64)
	}
	return s.enqueue(ctx, tx, jobSeason, seasonKey(media.Int64, season.Int64), PriorityUpcoming)
}

// Track is the hook of the radio for a new track.
func (s *Service) Track(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, trackID, artistID int64) error {
	if !c.Enrich {
		return nil
	}
	var kind string
	if err := tx.QueryRowContext(ctx, `SELECT kind FROM tracks WHERE id = ?`, trackID).Scan(&kind); err != nil || kind != provider.KindMusic {
		return err
	}
	if err := s.enqueue(ctx, tx, jobTrack, strconv.FormatInt(trackID, 10), PriorityNow); err != nil || artistID == 0 {
		return err
	}
	var known bool
	if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM music_matches WHERE owner_kind = 'artist' AND owner_id = ?)`, artistID).Scan(&known); err != nil || known {
		return err
	}
	return s.enqueue(ctx, tx, jobArtist, strconv.FormatInt(artistID, 10), PriorityToday)
}

func seasonKey(media, season int64) string {
	return strconv.FormatInt(media, 10) + ":" + strconv.FormatInt(season, 10)
}

// Work does the queued work until ctx ends. Music has a worker of its own:
// its provider allows one request a second, which should not hold up films.
func (s *Service) Work(ctx context.Context) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.work(ctx, s.wakeMusic, jobArtist, jobTrack)
	}()
	s.work(ctx, s.wakeVideo, jobListing, jobMedia, jobSeason)
	<-done
}

func (s *Service) work(ctx context.Context, wake <-chan struct{}, kinds ...string) {
	for ctx.Err() == nil {
		n, err := s.step(ctx, kinds)
		if err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "metadata queue", "error", err)
		}
		if n > 0 && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-wake:
		case <-time.After(s.untilNext(ctx, kinds)):
		}
	}
}

// untilNext is how long to wait for the next job, at most idle.
func (s *Service) untilNext(ctx context.Context, kinds []string) time.Duration {
	var next sql.NullInt64
	args := make([]any, len(kinds))
	for i, k := range kinds {
		args[i] = k
	}
	err := s.st.Read().QueryRowContext(ctx, `SELECT min(next_at) FROM enrich_jobs WHERE state = 'queued' AND kind IN (?`+strings.Repeat(", ?", len(kinds)-1)+`)`, args...).Scan(&next)
	if err != nil || !next.Valid {
		return idle
	}
	return min(max(time.UnixMilli(next.Int64).Sub(s.now()), 100*time.Millisecond), idle)
}

// Drain does everything that is due now, for tests and the demo.
func (s *Service) Drain(ctx context.Context) error {
	for {
		n, err := s.step(ctx, []string{jobListing, jobMedia, jobSeason, jobArtist, jobTrack})
		if err != nil || n == 0 {
			return err
		}
	}
}

// step does the next job, and returns how many it did.
func (s *Service) step(ctx context.Context, kinds []string) (int, error) {
	var j job
	args := []any{s.now().UnixMilli()}
	for _, k := range kinds {
		args = append(args, k)
	}
	err := s.st.Read().QueryRowContext(ctx, `SELECT id, kind, subject, attempts FROM enrich_jobs WHERE state = 'queued' AND next_at <= ? AND kind IN (?`+strings.Repeat(", ?", len(kinds)-1)+`) ORDER BY priority, next_at, id LIMIT 1`, args...).
		Scan(&j.id, &j.kind, &j.subject, &j.attempts)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	if err != nil {
		return 0, err
	}
	err = s.do(ctx, j)
	if ctx.Err() != nil {
		return 0, ctx.Err()
	}
	return 1, s.finish(ctx, j, err)
}

func (s *Service) do(ctx context.Context, j job) error {
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return err
	}
	first, second, _ := strings.Cut(j.subject, ":")
	id, err := strconv.ParseInt(first, 10, 64)
	if err != nil {
		return err
	}
	switch j.kind {
	case jobListing:
		return s.identify(ctx, cfg, id)
	case jobMedia:
		return s.refresh(ctx, cfg, id)
	case jobSeason:
		season, err := strconv.ParseInt(second, 10, 64)
		if err != nil {
			return err
		}
		return s.season(ctx, cfg, id, season)
	case jobArtist:
		return s.artist(ctx, cfg, id)
	}
	return s.track(ctx, cfg, id)
}

// finish removes a job that is done, and plans the next try of one that
// failed. Waiting for a provider does not count as a try.
func (s *Service) finish(ctx context.Context, j job, cause error) error {
	return s.st.Tx(ctx, "media.job", func(tx *sqlitedb.Tx) error {
		var wait errWait
		switch {
		case cause == nil, errors.Is(cause, sql.ErrNoRows): // done, or its subject is gone
			_, err := tx.ExecContext(ctx, `DELETE FROM enrich_jobs WHERE id = ?`, j.id)
			return err
		case errors.Is(cause, errNone):
			// Configuring a provider brings it back at once; see Reset.
			_, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET next_at = ?, last_error = ? WHERE id = ?`, s.now().Add(6*time.Hour).UnixMilli(), cause.Error(), j.id)
			return err
		case errors.As(cause, &wait):
			until := wait.until.UnixMilli()
			if j.kind == jobTrack || j.kind == jobArtist {
				// All of a kind ask the same providers, and an imported history
				// is thousands of them.
				_, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET next_at = ? WHERE kind = ? AND state = 'queued' AND next_at < ?`, until, j.kind, until)
				return err
			}
			_, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET next_at = ?, last_error = ? WHERE id = ?`, until, cause.Error(), j.id)
			return err
		}
		s.log.WarnContext(ctx, "metadata job failed", "kind", j.kind, "subject", j.subject, "attempt", j.attempts+1, "error", cause)
		if j.attempts+1 < maxAttempts {
			after := max(time.Minute<<(2*j.attempts), provider.RetryAfter(cause))
			_, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET attempts = attempts + 1, next_at = ?, last_error = ? WHERE id = ?`, s.now().Add(after).UnixMilli(), cause.Error(), j.id)
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET attempts = attempts + 1, state = 'failed', last_error = ? WHERE id = ?`, cause.Error(), j.id); err != nil {
			return err
		}
		if j.kind == jobListing {
			if _, err := tx.ExecContext(ctx, `UPDATE listings SET match_status = 'failed', version = version + 1 WHERE id = ? AND match_status = 'pending'`, j.subject); err != nil {
				return err
			}
			listing, err := strconv.ParseInt(j.subject, 10, 64)
			if err != nil {
				return err
			}
			if err := s.settled(ctx, tx, listing); err != nil {
				return err
			}
		}
		return s.st.Announce(ctx, tx, store.Change{Kind: "metadata", Action: "enrichment_failed", ID: j.kind + ":" + j.subject, Event: map[string]any{"kind": j.kind, "id": j.subject, "error": cause.Error()}})
	})
}

// Reset makes everything that waited for a provider due now.
func (s *Service) Reset() {
	ctx := store.System(context.Background(), "media")
	err := s.st.Tx(ctx, "media.reset", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET next_at = ?1 WHERE state = 'queued' AND next_at > ?1`, s.now().UnixMilli())
		return err
	})
	if err != nil {
		s.log.ErrorContext(ctx, "metadata queue", "error", err)
	}
	s.Wake()
}

// plan moves queued work to where its next airing puts it, and queues what
// has to be asked again.
func (s *Service) plan(ctx context.Context) error {
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return err
	}
	now := s.now()
	return s.st.Tx(ctx, "media.plan", func(tx *sqlitedb.Tx) error {
		if _, err := tx.ExecContext(ctx, `UPDATE enrich_jobs SET priority = min(priority, coalesce((SELECT CASE WHEN min(a.start_at) <= ?1 THEN 1 WHEN min(a.start_at) <= ?1 + 10800000 THEN 2 WHEN min(a.start_at) <= ?1 + 86400000 THEN 3 ELSE 5 END
			FROM airings a WHERE a.listing_id = CAST(enrich_jobs.subject AS INTEGER) AND a.status = 'scheduled' AND a.end_at > ?1), priority)) WHERE kind = 'listing' AND state = 'queued'`, now.UnixMilli()); err != nil {
			return err
		}
		// Not found before, and on again soon: databases grow.
		for _, q := range []struct {
			kind, query string
			before      time.Time
		}{
			{jobListing, `SELECT l.id FROM listings l WHERE l.match_status = 'unmatched' AND l.matched_at > 0 AND l.matched_at < ?1 AND EXISTS (SELECT 1 FROM airings a WHERE a.listing_id = l.id AND a.end_at > ?2) LIMIT 500`, now.AddDate(0, 0, -cfg.RetryDays)},
			{jobMedia, `SELECT m.id FROM media m WHERE m.refreshed_at < ?1 AND EXISTS (SELECT 1 FROM airings a WHERE a.media_id = m.id AND a.end_at > ?2) LIMIT 500`, now.AddDate(0, 0, -cfg.RefreshDays)},
			{jobTrack, `SELECT m.owner_id FROM music_matches m WHERE m.owner_kind = 'track' AND m.status = 'unmatched' AND m.matched_at < ?1 AND EXISTS (SELECT 1 FROM playbacks p WHERE p.track_id = m.owner_id AND p.start_at > ?2 - 604800000) LIMIT 200`, now.AddDate(0, 0, -cfg.RetryDays)},
		} {
			rows, err := tx.QueryContext(ctx, q.query, q.before.UnixMilli(), now.UnixMilli())
			ids, err := store.Collect(rows, err, func(r *sql.Rows) (id int64, err error) { return id, r.Scan(&id) })
			if err != nil {
				return err
			}
			for _, id := range ids {
				if err := s.enqueue(ctx, tx, q.kind, strconv.FormatInt(id, 10), PriorityRecent); err != nil {
					return err
				}
			}
		}
		return nil
	})
}

// Backfill queues everything of a kind that was never looked up, such as
// what an import brought. It returns how much that is.
func (s *Service) Backfill(ctx context.Context, kind string) (n int64, err error) {
	query := map[string]string{
		jobTrack:   `SELECT 'track', t.id FROM tracks t WHERE t.kind = 'music' AND NOT EXISTS (SELECT 1 FROM music_matches m WHERE m.owner_kind = 'track' AND m.owner_id = t.id)`,
		jobArtist:  `SELECT 'artist', t.id FROM artists t WHERE NOT EXISTS (SELECT 1 FROM music_matches m WHERE m.owner_kind = 'artist' AND m.owner_id = t.id)`,
		jobListing: `SELECT 'listing', id FROM listings WHERE match_status IN ('pending', 'failed') AND (category IN ('movie', 'series') OR external_kind <> '')`,
	}[kind]
	return n, s.st.Tx(ctx, "metadata.backfill", func(tx *sqlitedb.Tx) error {
		res, err := tx.ExecContext(ctx, `INSERT INTO enrich_jobs (kind, subject, priority, next_at, created_at) SELECT q.*, ?1, ?2, ?2 FROM (`+query+`) q WHERE true ON CONFLICT (kind, subject) DO NOTHING`, PriorityBackfill, s.now().UnixMilli())
		if err != nil {
			return err
		}
		if n, err = res.RowsAffected(); err != nil {
			return err
		}
		tx.AfterCommit(s.Wake)
		return s.st.Record(ctx, tx, store.Change{Kind: "metadata", Action: "backfill", ID: kind, Details: map[string]any{"queued": n}})
	})
}

// Queued says how much a backfill added to the queue.
type Queued struct {
	Queued int64 `json:"queued"`
}
