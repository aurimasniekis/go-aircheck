// Package radio follows what radio stations play: it turns polls of a station
// into playbacks, and answers questions about them.
package radio

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"strconv"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Why a playback was recorded.
const (
	ReasonUpstreamEvent      = "upstream_event"
	ReasonObservedTransition = "observed_transition"
	ReasonInitialObservation = "initial_observation"
	ReasonContinuityGap      = "continuity_gap"
)

// gapFactor intervals without a success make a gap: what was on air then is
// not known.
const gapFactor = 5

// Service records and reads playbacks.
type Service struct {
	st       *store.Store
	sources  *sources.Service
	channels *channels.Service
	log      *slog.Logger
	now      func() time.Time
	wake     chan struct{}

	// OnPlayback, when set, runs in the transaction of a new playback.
	OnPlayback func(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, playbackID, trackID int64) error
	// OnTrack, when set, runs in the transaction that finds a new track.
	OnTrack func(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, trackID, artistID int64) error
}

// New returns the service.
func New(st *store.Store, src *sources.Service, ch *channels.Service, log *slog.Logger) *Service {
	s := &Service{st: st, sources: src, channels: ch, log: log, now: time.Now, wake: make(chan struct{}, 1)}
	ch.OnChange(s.Wake)
	return s
}

// SetClock replaces the clock, for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Wake makes the collector look at the channels again.
func (s *Service) Wake() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Result is what an observation did.
type Result struct {
	PlaybackID, TrackID int64
	New                 bool
	Reason              string // when New
}

// PlaybackEvent is what events about playbacks say.
type PlaybackEvent struct {
	PlaybackID    int64        `json:"playback_id"`
	Channel       channels.Ref `json:"channel"`
	TrackID       int64        `json:"track_id"`
	Kind          string       `json:"kind"`
	Artist        string       `json:"artist,omitempty"`
	Title         string       `json:"title"`
	Program       string       `json:"program,omitempty"`
	StartedAt     time.Time    `json:"started_at"`
	StartReported bool         `json:"start_reported" doc:"The station gave the start; otherwise it is when the track was first seen"`
	ObservedAt    time.Time    `json:"observed_at"`
	EndedAt       time.Time    `json:"ended_at,omitzero"`
	Uncertain     bool         `json:"uncertain"`
	FirstOnRecord bool         `json:"first_on_record,omitempty"`
}

type current struct {
	id, trackID int64
	uid         string
	last        time.Time
	event       PlaybackEvent
}

// Record saves one observation and creates or extends its playback, all in
// one transaction. The identity of a playback:
//
//   - With a UID of the station, the UID is the identity: seeing it again, in
//     a later poll or after a restart, extends the same playback, and a new
//     one is a new playback even of the same track.
//   - Without one, consecutive observations of one track are one playback
//     unless there is a gap between them.
func (s *Service) Record(ctx context.Context, c channels.Channel, t provider.Track, at time.Time, interval time.Duration) (res Result, err error) {
	gap := gapFactor * interval
	err = s.st.Tx(ctx, "radio.record", func(tx *sqlitedb.Tx) error {
		res = Result{}
		trackID, artistID, newTrack, newArtist, err := upsertTrack(ctx, tx, t, at.UnixMilli())
		if err != nil {
			return err
		}
		res.TrackID = trackID
		cur, err := s.current(ctx, tx, c)
		if err != nil {
			return err
		}
		program, err := upsertProgram(ctx, tx, c.ID, t.Program, at.UnixMilli())
		if err != nil {
			return err
		}

		uid := t.UID
		var extend *current
		if uid != "" {
			known, err := byUID(ctx, tx, c.ID, uid)
			switch {
			case err != nil:
				return err
			case known != nil && known.trackID != trackID:
				uid = "" // it no longer names one track: do not trust it now
			default:
				extend = known
			}
		}
		if uid == "" && cur != nil && cur.trackID == trackID && cur.uid == "" && at.Sub(cur.last) <= gap {
			extend = cur
		}

		if extend != nil {
			if _, err := tx.ExecContext(ctx, `UPDATE playbacks SET last_observed_at = max(last_observed_at, ?), observation_count = observation_count + 1,
				program_id = coalesce(program_id, ?) WHERE id = ?`, at.UnixMilli(), sqlq.Null(program), extend.id); err != nil {
				return err
			}
			res.PlaybackID = extend.id
		} else {
			if err := s.start(ctx, tx, c, t, &res, uid, cur, program, at, gap); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO observations (channel_id, observed_at, track_id, playback_id, upstream_uid, upstream_date, program, fetch_mode) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
			c.ID, at.UnixMilli(), trackID, res.PlaybackID, sqlq.Null(t.UID), sqlq.Null(t.RawDate), programName(t.Program), t.FetchMode); err != nil {
			return fmt.Errorf("add observation: %w", err)
		}
		if err := s.channels.Succeeded(ctx, tx, c, at, at.Add(interval), gap); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channel_state SET current_playback_id = ? WHERE channel_id = ?`, res.PlaybackID, c.ID); err != nil {
			return err
		}
		return s.announceNew(ctx, tx, c, t, trackID, artistID, newTrack, newArtist)
	})
	return res, err
}

func programName(p *provider.RadioProgram) any {
	if p == nil {
		return nil
	}
	return p.Name
}

func (s *Service) start(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, t provider.Track, res *Result, uid string, cur *current, program int64, at time.Time, gap time.Duration) error {
	switch {
	case uid != "":
		res.Reason = ReasonUpstreamEvent
	case cur == nil:
		res.Reason = ReasonInitialObservation
	case at.Sub(cur.last) > gap:
		res.Reason = ReasonContinuityGap
	default:
		res.Reason = ReasonObservedTransition
	}
	start, reported := at, uid != "" && t.StartAt != nil
	var providerStart any
	if reported {
		start = *t.StartAt
		providerStart = start.UnixMilli()
	}
	// The first item after a start or a gap can be the rest of one counted
	// before, or have begun long before it was seen.
	uncertain := res.Reason == ReasonInitialObservation || res.Reason == ReasonContinuityGap
	row, err := tx.ExecContext(ctx, `INSERT INTO playbacks (channel_id, track_id, program_id, upstream_uid, provider_start_at, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, res.TrackID, sqlq.Null(program), sqlq.Null(uid), providerStart, start.UnixMilli(), reported, at.UnixMilli(), at.UnixMilli(), res.Reason, uncertain)
	if err != nil {
		return fmt.Errorf("add playback: %w", err)
	}
	if res.PlaybackID, err = row.LastInsertId(); err != nil {
		return err
	}
	res.New = true
	if cur != nil {
		ended := cur.event
		// When the next began, if that is known; else when this was last seen.
		if ended.EndedAt = cur.last; reported && start.After(ended.StartedAt) {
			ended.EndedAt = start
		}
		if err := s.publish(ctx, tx, c, "track", "ended", cur.id, ended); err != nil {
			return err
		}
	}
	ev := PlaybackEvent{PlaybackID: res.PlaybackID, Channel: c.Ref(), TrackID: res.TrackID, Kind: t.Kind, Artist: t.Artist, Title: t.Title,
		StartedAt: start.UTC(), StartReported: reported, ObservedAt: at.UTC(), Uncertain: uncertain}
	if t.Program != nil {
		ev.Program = t.Program.Name
	}
	if err := s.publish(ctx, tx, c, "track", "started", res.PlaybackID, ev); err != nil {
		return err
	}
	if s.OnPlayback != nil {
		return s.OnPlayback(ctx, tx, c, res.PlaybackID, res.TrackID)
	}
	return nil
}

func (s *Service) publish(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, kind, action string, id int64, event any) error {
	change := store.Change{Kind: kind, Action: action, ID: strconv.FormatInt(id, 10), Event: event}
	if !c.Publish {
		return s.st.Notify(ctx, tx, change)
	}
	return s.st.Announce(ctx, tx, change)
}

// NewEvent is what events about a first appearance say.
type NewEvent struct {
	ID      int64        `json:"id"`
	Name    string       `json:"name"`
	Artist  string       `json:"artist,omitempty"`
	Channel channels.Ref `json:"channel"`
}

func (s *Service) announceNew(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel, t provider.Track, trackID, artistID int64, newTrack, newArtist bool) error {
	if t.Kind != provider.KindMusic {
		return nil
	}
	if newArtist {
		if err := s.publish(ctx, tx, c, "artist", "discovered", artistID, NewEvent{ID: artistID, Name: t.Artist, Channel: c.Ref()}); err != nil {
			return err
		}
	}
	if newTrack {
		if err := s.publish(ctx, tx, c, "track", "discovered", trackID, NewEvent{ID: trackID, Name: t.Title, Artist: t.Artist, Channel: c.Ref()}); err != nil {
			return err
		}
		if s.OnTrack != nil {
			return s.OnTrack(ctx, tx, c, trackID, artistID)
		}
	}
	return nil
}

func (s *Service) current(ctx context.Context, tx *sqlitedb.Tx, c channels.Channel) (*current, error) {
	var cur current
	var uid, artist, program sql.NullString
	var start, first, last int64
	e := &cur.event
	err := tx.QueryRowContext(ctx, `SELECT p.id, p.track_id, p.upstream_uid, p.start_at, p.start_authoritative, p.first_observed_at, p.last_observed_at, p.uncertain, t.kind, t.title, a.name, r.name
		FROM channel_state s JOIN playbacks p ON p.id = s.current_playback_id JOIN tracks t ON t.id = p.track_id LEFT JOIN artists a ON a.id = t.artist_id LEFT JOIN radio_programs r ON r.id = p.program_id
		WHERE s.channel_id = ?`, c.ID).Scan(&cur.id, &cur.trackID, &uid, &start, &e.StartReported, &first, &last, &e.Uncertain, &e.Kind, &e.Title, &artist, &program)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // there may be none
	}
	cur.uid, cur.last = uid.String, sqlitedb.FromMillis(last)
	e.PlaybackID, e.TrackID, e.Channel, e.Artist, e.Program = cur.id, cur.trackID, c.Ref(), artist.String, program.String
	e.StartedAt, e.ObservedAt = sqlitedb.FromMillis(start), sqlitedb.FromMillis(first)
	return &cur, err
}

func byUID(ctx context.Context, tx *sqlitedb.Tx, channelID, uid string) (*current, error) {
	cur := current{uid: uid}
	err := tx.QueryRowContext(ctx, `SELECT id, track_id FROM playbacks WHERE channel_id = ? AND upstream_uid = ?`, channelID, uid).Scan(&cur.id, &cur.trackID)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil //nolint:nilnil // there may be none
	}
	return &cur, err
}

func upsertTrack(ctx context.Context, tx *sqlitedb.Tx, t provider.Track, at int64) (id, artistID int64, newTrack, newArtist bool, err error) {
	if t.Artist != "" {
		key := normalize.Key(t.Artist)
		err = tx.QueryRowContext(ctx, `SELECT id FROM artists WHERE name_key = ?`, key).Scan(&artistID)
		if errors.Is(err, sql.ErrNoRows) {
			newArtist = true
			err = tx.QueryRowContext(ctx, `INSERT INTO artists (name_key, search_key, name, created_at) VALUES (?, ?, ?, ?) RETURNING id`, key, normalize.Search(t.Artist), t.Artist, at).Scan(&artistID)
		}
		if err != nil {
			return 0, 0, false, false, fmt.Errorf("add artist: %w", err)
		}
	}
	key := normalize.TrackKey(t.Artist, t.Title)
	err = tx.QueryRowContext(ctx, `UPDATE tracks SET last_observed_at = max(last_observed_at, ?1), first_observed_at = min(first_observed_at, ?1) WHERE identity_key = ?2 RETURNING id`, at, key).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		newTrack = true
		err = tx.QueryRowContext(ctx, `INSERT INTO tracks (identity_key, artist_id, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			key, sqlq.Null(artistID), t.Title, normalize.Key(t.Title), normalize.Search(t.Artist+" "+t.Title), t.Kind, at, at).Scan(&id)
	}
	if err != nil {
		return 0, 0, false, false, fmt.Errorf("add track: %w", err)
	}
	return id, artistID, newTrack, newArtist, nil
}

func upsertProgram(ctx context.Context, tx *sqlitedb.Tx, channelID string, p *provider.RadioProgram, at int64) (id int64, err error) {
	if p == nil || normalize.Key(p.Name) == "" {
		return 0, nil
	}
	// What an answer leaves out does not erase what is known.
	err = tx.QueryRowContext(ctx, `INSERT INTO radio_programs (channel_id, name_key, name, presenter, external_id, url, weekdays, starts, ends, first_at, last_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?10, ?10)
		ON CONFLICT (channel_id, name_key) DO UPDATE SET last_at = max(last_at, excluded.last_at), first_at = min(first_at, excluded.first_at),
		presenter = CASE excluded.presenter WHEN '' THEN presenter ELSE excluded.presenter END, external_id = CASE excluded.external_id WHEN '' THEN external_id ELSE excluded.external_id END,
		url = CASE excluded.url WHEN '' THEN url ELSE excluded.url END, weekdays = CASE excluded.weekdays WHEN '[]' THEN weekdays ELSE excluded.weekdays END,
		starts = CASE excluded.starts WHEN '' THEN starts ELSE excluded.starts END, ends = CASE excluded.ends WHEN '' THEN ends ELSE excluded.ends END
		RETURNING id`, channelID, normalize.Key(p.Name), p.Name, p.Presenter, p.ExternalID, p.URL, sqlq.JSON(p.Weekdays), p.Starts, p.Ends, at).Scan(&id)
	if err != nil {
		return 0, fmt.Errorf("add programme: %w", err)
	}
	return id, nil
}
