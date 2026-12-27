package channels

import (
	"context"
	"database/sql"
	"errors"
	"slices"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/auth/webapi"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/settings"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Limit is what one API token may read, below its permissions. MCP clients
// are tokens, so this is also what limits them.
type Limit struct {
	TokenID     string   `json:"token_id"`
	Channels    []string `json:"channels" nullable:"true" doc:"IDs of the only channels it reads; null: every channel"`
	HistoryDays int      `json:"history_days" doc:"How many days back it reads; 0: all of the history"`
}

func (l Limit) allows(id string) bool { return l.Channels == nil || slices.Contains(l.Channels, id) }

// limitOf returns the limit of the caller. People have none.
func (s *Service) limitOf(ctx context.Context) (Limit, error) {
	p, ok := webapi.PrincipalFrom(ctx)
	if !ok || !p.FromToken() {
		return Limit{}, nil
	}
	return limit(ctx, s.st.Read(), p.TokenID)
}

func limit(ctx context.Context, q sqlq.Querier, tokenID string) (Limit, error) {
	l := Limit{TokenID: tokenID}
	var list string
	err := q.QueryRowContext(ctx, `SELECT channels, history_days FROM token_limits WHERE token_id = ?`, tokenID).Scan(&list, &l.HistoryDays)
	if errors.Is(err, sql.ErrNoRows) {
		return l, nil
	}
	if ids := sqlq.List[string](list); err == nil && list != "[]" {
		l.Channels = ids
	}
	return l, err
}

// Limits lists the limited tokens.
func (s *Service) Limits(ctx context.Context) ([]Limit, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT token_id, channels, history_days FROM token_limits ORDER BY token_id`)
	return store.Collect(rows, err, func(r *sql.Rows) (Limit, error) {
		var l Limit
		var list string
		err := r.Scan(&l.TokenID, &list, &l.HistoryDays)
		if list != "[]" {
			l.Channels = sqlq.List[string](list)
		}
		return l, err
	})
}

// SetLimit limits a token. No channels and no days lift the limit.
func (s *Service) SetLimit(ctx context.Context, tokenID string, refs []string, days int) (l Limit, err error) {
	err = s.st.Tx(ctx, "token_limit.update", func(tx *sqlitedb.Tx) error {
		if p, ok := webapi.PrincipalFrom(ctx); ok && p.FromToken() {
			// Otherwise a token could lift its own limit. It is read here, so
			// that the limit at the moment of storing counts.
			own, err := limit(ctx, tx, p.TokenID)
			if err != nil {
				return err
			}
			if own.Channels != nil || own.HistoryDays > 0 || p.TokenID == tokenID {
				return apperr.New(apperr.CodeForbidden, "a limited token cannot change limits, and no token its own")
			}
		}
		ids := []string{}
		for _, ref := range refs {
			c, err := s.get(ctx, tx, ref)
			if err != nil {
				return apperr.New(apperr.CodeNotFound, "no channel %q", ref)
			}
			if !slices.Contains(ids, c.ID) {
				ids = append(ids, c.ID)
			}
		}
		if len(ids) == 0 && days == 0 {
			_, err = tx.ExecContext(ctx, `DELETE FROM token_limits WHERE token_id = ?`, tokenID)
		} else {
			_, err = tx.ExecContext(ctx, `INSERT INTO token_limits (token_id, channels, history_days, updated_at) VALUES (?, ?, ?, ?)
				ON CONFLICT (token_id) DO UPDATE SET channels = excluded.channels, history_days = excluded.history_days, updated_at = excluded.updated_at`,
				tokenID, sqlq.JSON(ids), days, tx.NowMillis())
		}
		if err != nil {
			return err
		}
		if l, err = limit(ctx, tx, tokenID); err != nil {
			return err
		}
		return s.st.Record(ctx, tx, store.Change{Kind: "token_limit", Action: "update", ID: tokenID, Details: map[string]any{"channels": len(ids), "history_days": days}})
	})
	return l, err
}

// Scope is which channels, and how far back, a request reads: what it asked
// for within what its caller may see.
type Scope struct {
	// IDs of the channels; nil: every one.
	IDs []string
	// Since is the earliest time the caller may read; zero: no limit.
	Since time.Time
	// Location is the zone of days and hours: the channels' own when they
	// share one, the installation's otherwise.
	Location *time.Location
	// Channels are those asked for by name.
	Channels []Channel
}

// Scope resolves channels a request names by ID, slug or alias. None means
// every channel of the type, or of both types for "".
func (s *Service) Scope(ctx context.Context, refs []string, channelType string) (Scope, error) {
	var sc Scope
	lim, err := s.limitOf(ctx)
	if err != nil {
		return sc, err
	}
	if lim.HistoryDays > 0 {
		sc.Since = s.now().AddDate(0, 0, -lim.HistoryDays)
	}
	zones := map[string]bool{}
	for _, ref := range refs {
		if ref == "" {
			continue
		}
		c, err := s.get(ctx, s.st.Read(), ref)
		if err != nil || !lim.allows(c.ID) {
			if err == nil || apperr.CodeOf(err) == apperr.CodeNotFound {
				err = apperr.New(apperr.CodeNotFound, "no channel %q; list_channels has them", ref)
			}
			return sc, err
		}
		if channelType != "" && c.Type != channelType {
			return sc, apperr.New(apperr.CodeInvalid, "%s is a %s channel", c.Name, c.Type)
		}
		if !slices.Contains(sc.IDs, c.ID) {
			sc.IDs, sc.Channels = append(sc.IDs, c.ID), append(sc.Channels, c)
			zones[c.Timezone] = true
		}
	}
	if sc.IDs == nil {
		sc.IDs = lim.Channels
		var w sqlq.Where
		w.Add("enabled = 1")
		sqlq.In(&w, "id", lim.Channels)
		if channelType != "" {
			w.Add("type = ?", channelType)
		}
		rows, err := s.st.Read().QueryContext(ctx, `SELECT DISTINCT timezone FROM channels`+w.SQL(), w.Args...)
		list, err := store.Collect(rows, err, func(r *sql.Rows) (z string, err error) { return z, r.Scan(&z) })
		if err != nil {
			return sc, err
		}
		for _, z := range list {
			zones[z] = true
		}
	}
	sc.Location, err = s.zone(ctx, zones)
	return sc, err
}

func (s *Service) zone(ctx context.Context, zones map[string]bool) (*time.Location, error) {
	if len(zones) == 1 {
		for z := range zones {
			return location(z), nil
		}
	}
	g, err := settings.General.Get(ctx, s.st.Read())
	if err != nil {
		return nil, err
	}
	return location(g.Timezone), nil
}

// Filter limits a query to the scope. since names the time column that the
// history limit applies to.
func (sc Scope) Filter(w *sqlq.Where, channelColumn, since string) {
	sqlq.In(w, channelColumn, sc.IDs)
	if !sc.Since.IsZero() {
		w.Add(since+" >= ?", sc.Since.UnixMilli())
	}
}

// Allows reports whether the scope has a channel at a time.
func (sc Scope) Allows(channelID string, at time.Time) bool {
	return (sc.IDs == nil || slices.Contains(sc.IDs, channelID)) && !at.Before(sc.Since)
}

// ZoneOf returns the zone named tz, or the scope's when it is empty.
func (sc Scope) ZoneOf(tz string) (*time.Location, error) {
	if tz == "" {
		return sc.Location, nil
	}
	loc, err := time.LoadLocation(tz)
	if err != nil || tz == "Local" {
		return nil, apperr.New(apperr.CodeInvalid, "%q is not a time zone such as Europe/Vilnius", tz)
	}
	return loc, nil
}
