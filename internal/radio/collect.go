package radio

import (
	"cmp"
	"context"
	"errors"
	"sync"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
)

const (
	parallel   = 4
	maxIdle    = time.Minute
	defaultGap = time.Minute
)

// Collect polls every enabled station when it is due, until ctx ends.
func (s *Service) Collect(ctx context.Context) {
	for ctx.Err() == nil {
		next, err := s.CollectDue(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "radio collection", "error", err)
			next = s.now().Add(10 * time.Second)
		}
		timer := time.NewTimer(min(max(next.Sub(s.now()), 100*time.Millisecond), maxIdle))
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// CollectDue polls the stations that are due and returns when the next one
// is. When each is due is stored, so a restart neither skips nor hurries.
func (s *Service) CollectDue(ctx context.Context) (time.Time, error) {
	now := s.now()
	next := now.Add(maxIdle)
	list, err := s.channels.List(ctx, channels.Query{Type: channels.Radio, Enabled: "true"})
	if err != nil {
		return next, err
	}
	providers := map[string]sources.Provider{}
	all, err := s.sources.List(ctx, sources.Broadcast)
	if err != nil {
		return next, err
	}
	for _, p := range all {
		providers[p.ID] = p
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	slots := make(chan struct{}, parallel)
	for _, c := range list {
		p := providers[c.ProviderID]
		if !p.Enabled {
			continue
		}
		due := c.State.NextAt
		if p.Health.RetryAt.After(due) {
			due = p.Health.RetryAt
		}
		if due.After(now) {
			next = earlier(next, due)
			continue
		}
		slots <- struct{}{}
		wg.Go(func() {
			defer func() { <-slots }()
			at := s.poll(ctx, p, c)
			mu.Lock()
			defer mu.Unlock()
			next = earlier(next, at)
		})
	}
	wg.Wait()
	return next, nil
}

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// Interval is how often a provider is asked.
func (s *Service) interval(p sources.Provider) time.Duration {
	t, _ := s.sources.TypeOf(p.Type)
	return cmp.Or(time.Duration(cmp.Or(p.IntervalSeconds, t.DefaultInterval))*time.Second, defaultGap)
}

func (s *Service) poll(ctx context.Context, p sources.Provider, c channels.Channel) time.Time {
	at, interval := s.now(), s.interval(p)
	track, err := s.fetch(ctx, p, c, at)
	if errors.Is(err, context.Canceled) {
		return at
	}
	if rerr := s.sources.Report(ctx, p, at, err); rerr != nil {
		s.log.ErrorContext(ctx, "note provider health", "provider", p.Slug, "error", rerr)
	}
	if err == nil {
		var res Result
		if res, err = s.Record(ctx, c, track, at, interval); err == nil {
			if res.New {
				s.log.InfoContext(ctx, "now playing", "channel", c.Slug, "artist", track.Artist, "title", track.Title, "reason", res.Reason)
			}
			return at.Add(interval)
		}
	}
	next := at.Add(channels.Backoff(interval, c.State.Failures+1, err))
	s.log.WarnContext(ctx, "collection failed", "channel", c.Slug, "error", err, "failures", c.State.Failures+1)
	if err := s.st.Tx(ctx, "radio.failed", func(tx *sqlitedb.Tx) (e error) {
		next, e = s.channels.Failed(ctx, tx, c, at, interval, err)
		return e
	}); err != nil && ctx.Err() == nil {
		s.log.ErrorContext(ctx, "note failed collection", "channel", c.Slug, "error", err)
	}
	return next
}

func (s *Service) fetch(ctx context.Context, p sources.Provider, c channels.Channel, at time.Time) (provider.Track, error) {
	client, err := s.sources.Client(ctx, p)
	if err != nil {
		return provider.Track{}, err
	}
	src, ok := client.(provider.TrackSource)
	if !ok {
		return provider.Track{}, provider.Errorf(provider.ErrNoCapability, "%s does not say what is playing", p.Name)
	}
	return src.CurrentTrack(ctx, c.ExternalID, at)
}
