package guide

import (
	"cmp"
	"context"
	"database/sql"
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

const maxIdle = 5 * time.Minute

// Collect keeps the schedules of every enabled channel up to date, until ctx
// ends.
func (s *Service) Collect(ctx context.Context) {
	for ctx.Err() == nil {
		next, err := s.CollectDue(ctx)
		if err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "schedule collection", "error", err)
			next = s.now().Add(time.Minute)
		}
		timer := time.NewTimer(min(max(next.Sub(s.now()), time.Second), maxIdle))
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-timer.C:
		}
		timer.Stop()
	}
}

// want is a day of a channel that is due.
type want struct {
	channel channels.Channel
	day     string
	offset  int // days from today
}

// CollectDue fetches the days that are due, the nearest first, and returns
// when to look again.
func (s *Service) CollectDue(ctx context.Context) (time.Time, error) {
	next := s.now().Add(maxIdle)
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return next, err
	}
	providers, err := s.sources.List(ctx, sources.Broadcast)
	if err != nil {
		return next, err
	}
	var errs []error
	for _, p := range providers {
		if !p.Enabled {
			continue
		}
		if at := blockedUntil(p); at.After(s.now()) {
			if at.Before(next) {
				next = at
			}
			continue
		}
		list, err := s.channels.List(ctx, channels.Query{Type: channels.Television, Provider: p.ID, Enabled: "true"})
		if err != nil || len(list) == 0 {
			errs = append(errs, err)
			continue
		}
		client, err := s.sources.Client(ctx, p)
		if err != nil {
			errs = append(errs, s.failed(ctx, p, list, err))
			continue
		}
		if src, ok := client.(provider.ScheduleSource); ok {
			errs = append(errs, s.collect(ctx, p, src, list, cfg))
		}
	}
	return next, errors.Join(errs...)
}

// blockedUntil is when a provider that failed may be asked again.
func blockedUntil(p sources.Provider) time.Time {
	if p.Health.Failures == 0 {
		return p.Health.RetryAt
	}
	at := p.Health.LastErrorAt.Add(min(time.Minute<<min(p.Health.Failures-1, 6), 30*time.Minute))
	if p.Health.RetryAt.After(at) {
		return p.Health.RetryAt
	}
	return at
}

func (s *Service) collect(ctx context.Context, p sources.Provider, src provider.ScheduleSource, list []channels.Channel, cfg Values) error {
	due, err := s.due(ctx, src, list, cfg)
	if err != nil {
		return err
	}
	for len(due) > 0 && ctx.Err() == nil {
		// One request: the same day and region.
		head := due[0]
		var group []want
		due = slices.DeleteFunc(due, func(w want) bool {
			if w.day != head.day || w.channel.Region != head.channel.Region || len(group) == src.BatchSize() {
				return false
			}
			group = append(group, w)
			return true
		})
		if err := s.fetch(ctx, p, src, group); err != nil {
			return err
		}
		if cur, err := s.sources.Get(ctx, p.ID); err != nil || blockedUntil(cur).After(s.now()) || !cur.Enabled {
			return err
		}
	}
	return nil
}

func (s *Service) due(ctx context.Context, src provider.ScheduleSource, list []channels.Channel, cfg Values) ([]want, error) {
	type done struct{ collected, attempted time.Time }
	now := s.now()
	today := dayOf(now, src.Zone())
	past, future := src.Window()
	past, future = min(past, cfg.PastDays), min(future, cfg.FutureDays)
	rows, err := s.st.Read().QueryContext(ctx, `SELECT channel_id, day, collected_at, attempted_at FROM schedule_days WHERE day >= ?`, today.AddDate(0, 0, -past).Format(time.DateOnly))
	if err != nil {
		return nil, err
	}
	have := map[[2]string]done{}
	if _, err := store.Collect(rows, nil, func(r *sql.Rows) (x struct{}, err error) {
		var id, day string
		var collected, attempted int64
		err = r.Scan(&id, &day, &collected, &attempted)
		have[[2]string{id, day}] = done{time.UnixMilli(collected), time.UnixMilli(attempted)}
		return x, err
	}); err != nil {
		return nil, err
	}
	var out []want
	for _, c := range list {
		for offset := -past; offset <= future; offset++ {
			day := today.AddDate(0, 0, offset)
			w := want{c, day.Format(time.DateOnly), offset}
			h, known := have[[2]string{c.ID, w.day}]
			every := time.Duration(cfg.LaterHours) * time.Hour
			switch {
			case offset < 0:
				// Once more after the day is over, for late changes; then never.
				if known && h.collected.After(day.AddDate(0, 0, 1)) {
					continue
				}
			case offset == 0:
				every = time.Duration(cfg.TodayMinutes) * time.Minute
			case offset == 1:
				every = time.Duration(cfg.TomorrowMinutes) * time.Minute
			}
			if !known || now.Sub(h.attempted) >= every {
				out = append(out, w)
			}
		}
	}
	rank := func(w want) int { // today, tomorrow, ... and then the past
		if w.offset < 0 {
			return 100 - w.offset
		}
		return w.offset
	}
	slices.SortStableFunc(out, func(a, b want) int {
		return cmp.Or(cmp.Compare(rank(a), rank(b)), cmp.Compare(a.channel.Region, b.channel.Region))
	})
	return out, nil
}

// dayOf is the start of t's day in loc.
func dayOf(t time.Time, loc *time.Location) time.Time {
	y, m, d := t.In(loc).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, loc)
}

func (s *Service) fetch(ctx context.Context, p sources.Provider, src provider.ScheduleSource, group []want) error {
	started, day := s.now(), group[0].day
	ids, list := make([]string, len(group)), make([]channels.Channel, len(group))
	for i, w := range group {
		ids[i], list[i] = w.channel.ExternalID, w.channel
	}
	days, err := src.Schedule(ctx, group[0].channel.Region, day, ids)
	if errors.Is(err, context.Canceled) {
		return err
	}
	if err != nil && !errors.Is(err, provider.ErrNotFound) {
		return s.failed(ctx, p, list, err)
	}
	if err := s.sources.Report(ctx, p, started, nil); err != nil {
		return err
	}
	from, err := time.ParseInLocation(time.DateOnly, day, src.Zone())
	if err != nil {
		return err
	}
	for _, c := range list {
		var airings []provider.Airing
		for _, d := range days {
			if d.ChannelID == c.ExternalID {
				airings = d.Airings
			}
		}
		if len(airings) == 0 {
			if err := s.empty(ctx, c, day); err != nil {
				return err
			}
			continue
		}
		res, err := s.Apply(ctx, c, day, from, from.AddDate(0, 0, 1), airings)
		if err != nil {
			return err
		}
		if err := s.succeeded(ctx, c); err != nil {
			return err
		}
		s.log.DebugContext(ctx, "schedule collected", "channel", c.Slug, "day", day, "airings", len(airings), "added", res.Added, "moved", res.Moved, "updated", res.Updated, "removed", res.Removed, "partial", res.Partial)
	}
	return nil
}

// empty notes that the provider had nothing for a day. What is known stays.
func (s *Service) empty(ctx context.Context, c channels.Channel, day string) error {
	return s.st.Tx(ctx, "guide.empty", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO schedule_days (channel_id, day, attempted_at, error) VALUES (?1, ?2, ?3, ?4) ON CONFLICT (channel_id, day) DO UPDATE SET attempted_at = ?3, error = ?4`,
			c.ID, day, s.now().UnixMilli(), "The provider has no schedule for this day.")
		return err
	})
}

func (s *Service) succeeded(ctx context.Context, c channels.Channel) error {
	return s.st.Tx(ctx, "guide.succeeded", func(tx *sqlitedb.Tx) error {
		cur, err := s.channels.Get(ctx, c.ID)
		if err != nil {
			return err
		}
		// Days, not moments, are what is missing after a pause; schedule_days
		// has them. So no pause is a gap here.
		return s.channels.Succeeded(ctx, tx, cur, s.now(), time.Time{}, 100*365*24*time.Hour)
	})
}

func (s *Service) failed(ctx context.Context, p sources.Provider, list []channels.Channel, cause error) error {
	s.log.WarnContext(ctx, "schedule collection failed", "provider", p.Slug, "error", cause)
	if err := s.sources.Report(ctx, p, s.now(), cause); err != nil {
		return err
	}
	if errors.Is(cause, provider.ErrRateLimited) {
		return nil // waiting for the budget is no failure of the channels
	}
	return s.st.Tx(ctx, "guide.failed", func(tx *sqlitedb.Tx) error {
		for _, c := range list {
			if _, err := s.channels.Failed(ctx, tx, c, s.now(), time.Minute, cause); err != nil {
				return err
			}
		}
		return nil
	})
}

// announceEvery is how often Announce looks at the clock.
const announceEvery = 20 * time.Second

// Announce publishes when programmes are about to start, start and end by the
// schedule, until ctx ends.
func (s *Service) Announce(ctx context.Context) {
	for {
		if err := s.AnnounceDue(ctx); err != nil && ctx.Err() == nil {
			s.log.ErrorContext(ctx, "announce programmes", "error", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(announceEvery):
		}
	}
}

// maxLate is how late an announcement still makes sense, after a pause of
// the server.
const maxLate = 2 * time.Minute

// AnnounceDue publishes what happened by the schedule since the last call.
// The position is saved in the same transaction, so each is sent once.
func (s *Service) AnnounceDue(ctx context.Context) error {
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return err
	}
	now := s.now()
	return s.st.Tx(ctx, "guide.announce", func(tx *sqlitedb.Tx) error {
		var from int64
		err := tx.QueryRowContext(ctx, `SELECT at FROM cursors WHERE name = 'announce'`).Scan(&from)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		from = max(from, now.Add(-maxLate).UnixMilli())
		if from >= now.UnixMilli() {
			return nil
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO cursors (name, at) VALUES ('announce', ?1) ON CONFLICT (name) DO UPDATE SET at = ?1`, now.UnixMilli()); err != nil {
			return err
		}
		if cfg.Announce == "off" {
			return nil
		}
		soon := time.Duration(cfg.SoonMinutes) * time.Minute
		for _, e := range []struct {
			action, column string
			ahead          time.Duration
		}{{"scheduled_end", "end_at", 0}, {"scheduled_start", "start_at", 0}, {"starting_soon", "start_at", soon}} {
			rows, err := tx.QueryContext(ctx, `SELECT a.id FROM airings a JOIN channels c ON c.id = a.channel_id WHERE a.status = 'scheduled' AND a.category <> 'off_air' AND c.enabled = 1 AND c.publish = 1
				AND (c.favorite = 1 OR ?) AND a.start_at > ? AND a.`+e.column+` > ? AND a.`+e.column+` <= ? ORDER BY a.`+e.column+`, a.id`,
				cfg.Announce == "all", from-(24*time.Hour).Milliseconds(), from+e.ahead.Milliseconds(), now.Add(e.ahead).UnixMilli())
			ids, err := store.Collect(rows, err, func(r *sql.Rows) (id int64, err error) { return id, r.Scan(&id) })
			if err != nil {
				return err
			}
			for _, id := range ids {
				ev, _, err := EventOf(ctx, tx, id)
				if err != nil {
					return err
				}
				if e.ahead > 0 {
					ev.StartsInMin = int(ev.StartAt.Sub(now).Round(time.Minute).Minutes())
				}
				if err := s.st.Announce(ctx, tx, store.Change{Kind: "program", Action: e.action, ID: strconv.FormatInt(id, 10), Name: ev.Title, Event: ev}); err != nil {
					return err
				}
			}
		}
		return nil
	})
}
