package channels

import (
	"context"
	"math"
	"math/rand/v2"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// maxBackoff is the longest wait between tries of a failing channel, unless
// the provider asks for a longer one.
const maxBackoff = 15 * time.Minute

// Backoff is how long to wait after a number of failures in a row: the
// interval, doubled with each, give or take a fifth so that channels do not
// all return at once.
func Backoff(interval time.Duration, failures int, err error) time.Duration {
	limit := max(maxBackoff, interval)
	d := time.Duration(float64(interval) * math.Pow(2, float64(min(max(failures-1, 0), 16))))
	if d > limit || d <= 0 {
		d = limit
	}
	d = time.Duration(float64(d) * (0.8 + 0.4*rand.Float64())) //nolint:gosec // spreads load, no secret
	return max(min(d, limit), interval, provider.RetryAfter(err))
}

// CollectionEvent is what collection events say.
type CollectionEvent struct {
	Channel  Ref       `json:"channel"`
	At       time.Time `json:"at"`
	Error    string    `json:"error,omitempty"`
	Failures int       `json:"failures,omitempty"`
	GapFrom  time.Time `json:"gap_from,omitzero"`
}

// Failed notes a failed attempt to collect a channel and returns when to try
// again. What was collected before stays as it is.
func (s *Service) Failed(ctx context.Context, tx *sqlitedb.Tx, c Channel, at time.Time, interval time.Duration, cause error) (time.Time, error) {
	failures := c.State.Failures + 1
	next := at.Add(Backoff(interval, failures, cause))
	text := cause.Error()
	if len(text) > 500 {
		text = text[:500]
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO channel_state (channel_id, last_attempt_at, last_error_at, last_error, failures, next_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (channel_id) DO UPDATE SET last_attempt_at = excluded.last_attempt_at, last_error_at = excluded.last_error_at, last_error = excluded.last_error,
		failures = excluded.failures, next_at = excluded.next_at`, c.ID, at.UnixMilli(), at.UnixMilli(), text, failures, next.UnixMilli()); err != nil {
		return next, err
	}
	change := store.Change{Kind: "collection", Action: "failed", ID: c.ID, Name: c.Name, Event: CollectionEvent{Channel: c.Ref(), At: at, Error: text, Failures: failures}}
	if failures == failingAfter && c.Publish {
		return next, s.st.Announce(ctx, tx, change)
	}
	if failures == 1 || failures == failingAfter {
		return next, s.st.Notify(ctx, tx, change)
	}
	return next, nil
}

// Succeeded notes a success. A pause of more than gap since the one before
// becomes a gap in the coverage.
func (s *Service) Succeeded(ctx context.Context, tx *sqlitedb.Tx, c Channel, at, next time.Time, gap time.Duration) error {
	if _, err := tx.ExecContext(ctx, `INSERT INTO channel_state (channel_id, first_success_at, last_attempt_at, last_success_at, next_at) VALUES (?1, ?2, ?2, ?2, ?3)
		ON CONFLICT (channel_id) DO UPDATE SET first_success_at = CASE first_success_at WHEN 0 THEN ?2 ELSE first_success_at END,
		last_attempt_at = ?2, last_success_at = max(last_success_at, ?2), failures = 0, last_error = '', next_at = ?3`, c.ID, at.UnixMilli(), next.UnixMilli()); err != nil {
		return err
	}
	last := c.State.LastSuccessAt
	gapped := !last.IsZero() && at.Sub(last) > gap
	if gapped {
		reason := "collector_down"
		if c.State.Failures > 0 {
			reason = "provider_outage"
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO collection_gaps (channel_id, from_at, to_at, reason) VALUES (?, ?, ?, ?) ON CONFLICT DO NOTHING`,
			c.ID, last.UnixMilli(), at.UnixMilli(), reason); err != nil {
			return err
		}
	}
	change := store.Change{Kind: "collection", Action: "recovered", ID: c.ID, Name: c.Name, Event: CollectionEvent{Channel: c.Ref(), At: at, GapFrom: last}}
	switch {
	case c.State.Failures >= failingAfter && c.Publish:
		return s.st.Announce(ctx, tx, change)
	// The first success ends the "waiting" that browsers show. Notify keeps
	// no verb, so "recovered" is not seen for it.
	case c.State.Failures > 0 || gapped || last.IsZero():
		return s.st.Notify(ctx, tx, change)
	}
	return nil
}
