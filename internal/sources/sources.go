// Package sources keeps the configured providers of broadcasts and metadata:
// where they are, their keys, whether they work, and an open client for each.
package sources

import (
	"context"
	"database/sql"
	"errors"
	"io"
	"log/slog"
	"regexp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"
	"github.com/aurimasniekis/go-x/ulid"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

const kind = "provider"

// Families of providers.
const (
	Broadcast = "broadcast"
	Metadata  = "metadata"
)

// Type is a kind of provider AirCheck can use.
type Type struct {
	ID              string                `json:"id"`
	Family          string                `json:"family" enum:"broadcast,metadata"`
	Name            string                `json:"name"`
	Description     string                `json:"description"`
	Website         string                `json:"website"`
	Attribution     string                `json:"attribution" doc:"What the source asks to be said wherever its data is shown"`
	DefaultEndpoint string                `json:"default_endpoint"`
	DefaultInterval int                   `json:"default_interval_seconds" doc:"0: it is not collected on a fixed interval"`
	Secret          string                `json:"secret" enum:"none,optional,required" doc:"Whether it needs a key"`
	SecretHelp      string                `json:"secret_help" doc:"Which key, and where to get it"`
	Capabilities    []provider.Capability `json:"capabilities"`
	Regions         []provider.Region     `json:"regions" doc:"Regions to choose from; empty: it has none"`

	// Open makes a client. It may implement io.Closer.
	Open func(provider.Config, *slog.Logger) (provider.Provider, error) `json:"-"`
}

// States of a provider.
const (
	StateDisabled     = "disabled"
	StateUnchecked    = "unchecked"
	StateOnline       = "online"
	StateUnauthorized = "unauthorized"
	StateRateLimited  = "rate_limited"
	StateDegraded     = "degraded" // failing, but it answered not long ago
	StateUnavailable  = "unavailable"
	StateMisconfig    = "misconfigured"
)

// Health is how the latest requests to a provider went.
type Health struct {
	State         string    `json:"state" enum:"disabled,unchecked,online,unauthorized,rate_limited,degraded,unavailable,misconfigured"`
	LastAttemptAt time.Time `json:"last_attempt_at,omitzero"`
	LastSuccessAt time.Time `json:"last_success_at,omitzero"`
	LastErrorAt   time.Time `json:"last_error_at,omitzero"`
	LastError     string    `json:"last_error"`
	Failures      int       `json:"failures" doc:"In a row"`
	Requests      int64     `json:"requests"`
	Errors        int64     `json:"errors"`
	LatencyMS     int64     `json:"latency_ms" doc:"Of the latest answer"`
	RetryAt       time.Time `json:"retry_at,omitzero" doc:"No request before then"`
}

// Provider is a configured provider.
type Provider struct {
	ID              string    `json:"id"`
	Slug            string    `json:"slug"`
	Name            string    `json:"name"`
	Family          string    `json:"family" enum:"broadcast,metadata"`
	Type            string    `json:"type"`
	Description     string    `json:"description"`
	Enabled         bool      `json:"enabled"`
	Endpoint        string    `json:"endpoint" doc:"Empty: the provider's own"`
	Regions         []string  `json:"regions"`
	IntervalSeconds int       `json:"interval_seconds" doc:"0: the provider's default"`
	HasSecret       bool      `json:"has_secret" doc:"A key is stored; it is never shown"`
	Health          Health    `json:"health"`
	CreatedAt       time.Time `json:"created_at"`
	UpdatedAt       time.Time `json:"updated_at"`
	Version         int64     `json:"version"`
	humakit.ETagField

	secret []byte
}

// VersionOf is the source of the entity tag.
func (p Provider) VersionOf() any { return p.Version }

// Input creates or changes a provider.
type Input struct {
	Slug            string   `json:"slug,omitempty" maxLength:"64" doc:"Unique; default: the type"`
	Name            string   `json:"name,omitempty" maxLength:"100" doc:"Default: the type's"`
	Type            string   `json:"type" maxLength:"64" doc:"One of GET /provider-types; cannot change"`
	Description     string   `json:"description,omitempty" maxLength:"1000"`
	Enabled         bool     `json:"enabled"`
	Endpoint        string   `json:"endpoint,omitempty" maxLength:"500" doc:"Empty: the provider's own"`
	Regions         []string `json:"regions,omitempty" maxItems:"50"`
	IntervalSeconds int      `json:"interval_seconds,omitempty" minimum:"0" maximum:"86400"`
	Secret          string   `json:"secret,omitempty" writeOnly:"true" maxLength:"4096" doc:"The API key; leave out to keep the stored one"`
	ClearSecret     bool     `json:"clear_secret,omitempty" writeOnly:"true" doc:"Remove the stored key"`
}

type client struct {
	provider.Provider
	version int64
}

// Service manages providers.
type Service struct {
	st    *store.Store
	log   *slog.Logger
	types []Type
	now   func() time.Time

	// Changed, when set, hears that a provider was added, changed or removed.
	Changed func()

	mu      sync.Mutex
	clients map[string]client
}

// New returns the service of the given types.
func New(st *store.Store, log *slog.Logger, types []Type) *Service {
	return &Service{st: st, log: log, types: types, now: time.Now, clients: map[string]client{}}
}

// SetClock replaces the clock, for tests.
func (s *Service) SetClock(now func() time.Time) { s.now = now }

// Types lists what can be configured.
func (s *Service) Types() []Type { return s.types }

// TypeOf finds a type.
func (s *Service) TypeOf(id string) (Type, bool) {
	i := slices.IndexFunc(s.types, func(t Type) bool { return t.ID == id })
	if i < 0 {
		return Type{}, false
	}
	return s.types[i], true
}

var slugRE = regexp.MustCompile(`^[a-z0-9]+(?:[-_][a-z0-9]+)*$`)

func (s *Service) validate(in *Input) (Type, error) {
	var v apperr.Validation
	t, ok := s.TypeOf(in.Type)
	v.Check(ok, "type", "%q is not a known type of provider", in.Type)
	in.Slug, in.Name, in.Endpoint, in.Secret = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name), strings.TrimSpace(in.Endpoint), strings.TrimSpace(in.Secret)
	if in.Slug == "" {
		in.Slug = in.Type
	}
	if in.Name == "" {
		in.Name = t.Name
	}
	v.Check(slugRE.MatchString(in.Slug), "slug", "must be lower-case letters, digits and single dashes")
	if in.Endpoint != "" {
		_, err := provider.Endpoint(in.Endpoint)
		v.Check(err == nil, "endpoint", "must be an address such as https://example.com/mcp, without a password or a query")
	}
	regions := []string{}
	for _, r := range in.Regions {
		r = strings.ToUpper(strings.TrimSpace(r))
		v.Check(slices.ContainsFunc(t.Regions, func(k provider.Region) bool { return k.ID == r }), "regions", "%q is not a region of this provider", r)
		if !slices.Contains(regions, r) {
			regions = append(regions, r)
		}
	}
	in.Regions = regions
	v.Check(len(t.Regions) == 0 || len(regions) > 0 || !in.Enabled, "regions", "choose at least one")
	v.Check(in.IntervalSeconds == 0 || in.IntervalSeconds >= 10, "interval_seconds", "must be at least 10, or 0 for the default")
	v.Check(t.Secret != "none" || in.Secret == "", "secret", "this provider has no key")
	return t, v.Err()
}

const columns = `p.id, p.slug, p.name, p.family, p.type, p.description, p.enabled, p.endpoint, p.regions, p.interval_s, p.secret, p.created_at, p.updated_at, p.version,
	coalesce(h.state, 'unchecked'), coalesce(h.last_attempt_at, 0), coalesce(h.last_success_at, 0), coalesce(h.last_error_at, 0), coalesce(h.last_error, ''),
	coalesce(h.failures, 0), coalesce(h.requests, 0), coalesce(h.errors, 0), coalesce(h.latency_ms, 0), coalesce(h.retry_at, 0)`

const from = ` FROM providers p LEFT JOIN provider_health h ON h.provider_id = p.id`

func millis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return sqlitedb.FromMillis(ms)
}

func scan(row func(...any) error) (Provider, error) {
	var p Provider
	var regions string
	var created, updated, attempt, success, failed, retry int64
	if err := row(&p.ID, &p.Slug, &p.Name, &p.Family, &p.Type, &p.Description, &p.Enabled, &p.Endpoint, &regions, &p.IntervalSeconds, &p.secret, &created, &updated, &p.Version,
		&p.Health.State, &attempt, &success, &failed, &p.Health.LastError, &p.Health.Failures, &p.Health.Requests, &p.Health.Errors, &p.Health.LatencyMS, &retry); err != nil {
		return p, err
	}
	p.CreatedAt, p.UpdatedAt, p.HasSecret, p.Regions = millis(created), millis(updated), len(p.secret) > 0, sqlq.List[string](regions)
	p.Health.LastAttemptAt, p.Health.LastSuccessAt, p.Health.LastErrorAt, p.Health.RetryAt = millis(attempt), millis(success), millis(failed), millis(retry)
	if !p.Enabled {
		p.Health.State = StateDisabled
	}
	p.SetETag(humakit.ETag(p.VersionOf()))
	return p, nil
}

func get(ctx context.Context, q sqlq.Querier, ref string) (Provider, error) {
	p, err := scan(q.QueryRowContext(ctx, `SELECT `+columns+from+` WHERE p.id = ? OR p.slug = ?`, ref, ref).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return p, apperr.New(apperr.CodeNotFound, "no such provider")
	}
	return p, err
}

// Get finds a provider by ID or slug.
func (s *Service) Get(ctx context.Context, ref string) (Provider, error) {
	return get(ctx, s.st.Read(), ref)
}

// List returns the providers of a family, or all for "".
func (s *Service) List(ctx context.Context, family string) ([]Provider, error) {
	var w sqlq.Where
	if family != "" {
		w.Add("p.family = ?", family)
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+columns+from+w.SQL()+` ORDER BY p.family, p.name COLLATE NOCASE, p.id`, w.Args...)
	return store.Collect(rows, err, func(r *sql.Rows) (Provider, error) { return scan(r.Scan) })
}

func (s *Service) record(ctx context.Context, tx *sqlitedb.Tx, action string, p Provider) error {
	return s.st.Record(ctx, tx, store.Change{Kind: kind, Action: action, ID: p.ID, Name: p.Name, Version: p.Version,
		Details: map[string]any{"type": p.Type, "enabled": p.Enabled, "regions": p.Regions, "has_secret": p.HasSecret}})
}

func taken(err error, slug string) error {
	if sqlitedb.IsConstraint(err) {
		return apperr.New(apperr.CodeAlreadyExists, "a provider with the slug %q exists", slug)
	}
	return err
}

func sealContext(id string) []byte { return []byte("provider:" + id) }

func (s *Service) seal(id, secret string) ([]byte, error) {
	if secret == "" {
		return nil, nil
	}
	return s.st.Keys.Seal(store.KeySecret, sealContext(id), []byte(secret))
}

func (s *Service) changed(tx *sqlitedb.Tx) {
	if s.Changed != nil {
		tx.AfterCommit(s.Changed)
	}
}

// Create adds a provider.
func (s *Service) Create(ctx context.Context, in Input) (p Provider, err error) {
	err = s.st.Tx(ctx, "provider.create", func(tx *sqlitedb.Tx) error {
		p, err = s.CreateTx(ctx, tx, in)
		return err
	})
	return p, err
}

// CreateTx is Create as a part of tx.
func (s *Service) CreateTx(ctx context.Context, tx *sqlitedb.Tx, in Input) (p Provider, err error) {
	t, err := s.validate(&in)
	if err != nil {
		return p, err
	}
	if err := needsKey(t, in.Enabled, in.Secret != ""); err != nil {
		return p, err
	}
	id, err := ulid.NewPrefixed("prv")
	if err != nil {
		return p, err
	}
	sealed, err := s.seal(id, in.Secret)
	if err != nil {
		return p, err
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO providers (id, slug, name, family, type, description, enabled, endpoint, regions, interval_s, secret, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, in.Slug, in.Name, t.Family, t.ID, in.Description, in.Enabled, in.Endpoint, sqlq.JSON(in.Regions),
		in.IntervalSeconds, sealed, tx.NowMillis(), tx.NowMillis()); err != nil {
		return p, taken(err, in.Slug)
	}
	if p, err = get(ctx, tx, id); err != nil {
		return p, err
	}
	s.changed(tx)
	return p, s.record(ctx, tx, "create", p)
}

// needsKey refuses to turn on what cannot work.
func needsKey(t Type, enabled, has bool) error {
	var check apperr.Validation
	check.Check(!enabled || has || t.Secret != "required", "secret", "is needed: %s does not answer without a key", t.Name)
	return check.Err()
}

// Update replaces a provider that check, which may be nil, accepts. Without a
// secret the stored one stays.
func (s *Service) Update(ctx context.Context, ref string, in Input, check func(Provider) error) (p Provider, err error) {
	t, err := s.validate(&in)
	if err != nil {
		return p, err
	}
	err = s.st.Tx(ctx, "provider.update", func(tx *sqlitedb.Tx) error {
		old, err := get(ctx, tx, ref)
		if err != nil {
			return err
		}
		if check != nil {
			if err := check(old); err != nil {
				return err
			}
		}
		if t.ID != old.Type {
			return apperr.New(apperr.CodeInvalid, "the type of a provider cannot change; add another one")
		}
		sealed := old.secret
		if in.ClearSecret {
			sealed = nil
		}
		if in.Secret != "" {
			if sealed, err = s.seal(old.ID, in.Secret); err != nil {
				return err
			}
		}
		if err := needsKey(t, in.Enabled, len(sealed) > 0); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE providers SET slug = ?, name = ?, description = ?, enabled = ?, endpoint = ?, regions = ?, interval_s = ?, secret = ?,
			updated_at = ?, version = version + 1 WHERE id = ?`, in.Slug, in.Name, in.Description, in.Enabled, in.Endpoint, sqlq.JSON(in.Regions), in.IntervalSeconds, sealed,
			tx.NowMillis(), old.ID); err != nil {
			return taken(err, in.Slug)
		}
		// A new key or address deserves a new try.
		if _, err := tx.ExecContext(ctx, `UPDATE provider_health SET state = 'unchecked', failures = 0, retry_at = 0, last_error = '' WHERE provider_id = ?`, old.ID); err != nil {
			return err
		}
		if p, err = get(ctx, tx, old.ID); err != nil {
			return err
		}
		s.changed(tx)
		return s.record(ctx, tx, "update", p)
	})
	return p, err
}

// Delete removes a provider that has no channels.
func (s *Service) Delete(ctx context.Context, ref string) error {
	err := s.st.Tx(ctx, "provider.delete", func(tx *sqlitedb.Tx) error {
		p, err := get(ctx, tx, ref)
		if err != nil {
			return err
		}
		// Channels nobody turned on hold nothing worth keeping.
		if _, err := tx.ExecContext(ctx, `DELETE FROM channels WHERE provider_id = ? AND enabled = 0 AND favorite = 0
			AND NOT EXISTS (SELECT 1 FROM playbacks WHERE channel_id = channels.id) AND NOT EXISTS (SELECT 1 FROM airings WHERE channel_id = channels.id)`, p.ID); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `DELETE FROM providers WHERE id = ?`, p.ID); err != nil {
			if sqlitedb.IsConstraint(err) {
				return apperr.New(apperr.CodeConflict, "%s has channels with history; disable it instead, or delete their history first", p.Name)
			}
			return err
		}
		s.changed(tx)
		return s.record(ctx, tx, "delete", p)
	})
	if err == nil {
		s.Close()
	}
	return err
}

// Client returns the open client of a provider. It is shared: do not close it.
func (s *Service) Client(ctx context.Context, p Provider) (provider.Provider, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if c, ok := s.clients[p.ID]; ok {
		if c.version == p.Version {
			return c.Provider, nil
		}
		closeClient(c.Provider)
		delete(s.clients, p.ID)
	}
	t, ok := s.TypeOf(p.Type)
	if !ok {
		return nil, provider.Errorf(provider.ErrInvalid, "this version has no provider of the type %q", p.Type)
	}
	cfg := provider.Config{ID: p.ID, Endpoint: p.Endpoint, Regions: p.Regions}
	if len(p.secret) > 0 {
		plain, err := s.st.Keys.Open(store.KeySecret, sealContext(p.ID), p.secret)
		if err != nil {
			return nil, provider.Errorf(provider.ErrAuth, "the stored key cannot be read; enter it again")
		}
		cfg.Secret = string(plain)
	} else if t.Secret == "required" {
		return nil, provider.Errorf(provider.ErrAuth, "it needs a key")
	}
	c, err := t.Open(cfg, s.log)
	if err != nil {
		return nil, err
	}
	s.clients[p.ID] = client{c, p.Version}
	return c, nil
}

func closeClient(p provider.Provider) {
	switch c := p.(type) {
	case interface{ Close() }:
		c.Close()
	case io.Closer:
		_ = c.Close()
	}
}

// Close closes every client. They open again when needed.
func (s *Service) Close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for id, c := range s.clients {
		closeClient(c.Provider)
		delete(s.clients, id)
	}
}

// TestResult is the outcome of a connection test.
type TestResult struct {
	OK           bool                  `json:"ok"`
	Message      string                `json:"message"`
	LatencyMS    int64                 `json:"latency_ms"`
	Capabilities []provider.Capability `json:"capabilities" doc:"What this configuration offers"`
}

// Test asks a provider whether its configuration works. A disabled provider
// can be tested too.
func (s *Service) Test(ctx context.Context, ref string) (TestResult, error) {
	res := TestResult{Capabilities: []provider.Capability{}}
	p, err := s.Get(ctx, ref)
	if err != nil {
		return res, err
	}
	started := s.now()
	c, err := s.Client(ctx, p)
	if err == nil {
		res.Capabilities = c.Capabilities()
		err = c.Validate(ctx)
	}
	res.LatencyMS = s.now().Sub(started).Milliseconds()
	if err := s.Report(ctx, p, started, err); err != nil {
		return res, err
	}
	if res.OK, res.Message = err == nil, "It works."; err != nil {
		res.Message = Sentence(err)
	}
	return res, nil
}

// Sentence is an error as a sentence.
func Sentence(err error) string {
	s := err.Error()
	return strings.ToUpper(s[:1]) + s[1:] + "."
}

// degradedAfter failures in a row, watchers are told.
const degradedAfter = 3

func stateOf(err error, lastSuccess, now time.Time) string {
	switch {
	case errors.Is(err, provider.ErrAuth):
		return StateUnauthorized
	case errors.Is(err, provider.ErrRateLimited):
		return StateRateLimited
	case errors.Is(err, provider.ErrUnavailable), errors.Is(err, provider.ErrInvalid):
		if now.Sub(lastSuccess) < time.Hour {
			return StateDegraded
		}
		if errors.Is(err, provider.ErrInvalid) && lastSuccess.IsZero() {
			return StateMisconfig
		}
	}
	return StateUnavailable
}

// Event is what provider events say.
type Event struct {
	ID     string `json:"id"`
	Slug   string `json:"slug"`
	Name   string `json:"name"`
	Family string `json:"family"`
	State  string `json:"state"`
	Error  string `json:"error,omitempty"`
}

// Report notes how a request that started then went. That something was not
// found is an answer, not a failure.
func (s *Service) Report(ctx context.Context, p Provider, started time.Time, err error) error {
	if errors.Is(err, context.Canceled) {
		return nil
	}
	if errors.Is(err, provider.ErrNotFound) || errors.Is(err, provider.ErrNoCapability) {
		err = nil
	}
	now := s.now()
	// The provider was asked: how it went is noted whoever asked for it.
	ctx = store.Unconfirmed(ctx)
	return s.st.Tx(ctx, "provider.report", func(tx *sqlitedb.Tx) error {
		cur, gerr := get(ctx, tx, p.ID)
		if gerr != nil {
			return nil //nolint:nilerr // removed meanwhile
		}
		h := cur.Health
		change := store.Change{Kind: kind, ID: cur.ID, Name: cur.Name, Version: cur.Version}
		ev := Event{ID: cur.ID, Slug: cur.Slug, Name: cur.Name, Family: cur.Family, State: StateOnline}
		if err == nil {
			if _, e := tx.ExecContext(ctx, `INSERT INTO provider_health (provider_id, state, last_attempt_at, last_success_at, requests, latency_ms) VALUES (?, 'online', ?, ?, 1, ?)
				ON CONFLICT (provider_id) DO UPDATE SET state = 'online', last_attempt_at = excluded.last_attempt_at, last_success_at = excluded.last_success_at,
				failures = 0, retry_at = 0, requests = requests + 1, latency_ms = excluded.latency_ms`, p.ID, now.UnixMilli(), now.UnixMilli(), now.Sub(started).Milliseconds()); e != nil {
				return e
			}
			switch {
			case h.Failures >= degradedAfter:
				change.Action, change.Event = "recovered", ev
				return s.st.Announce(ctx, tx, change)
			case h.State != StateOnline:
				change.Action = "update"
				return s.st.Notify(ctx, tx, change)
			}
			return nil
		}
		text := err.Error()
		var known *provider.Error
		if !errors.As(err, &known) {
			// Not one written to be shown.
			s.log.WarnContext(ctx, "provider failed", "provider", p.Slug, "error", err)
			text = provider.ErrUnavailable.Error()
		}
		ev.State, ev.Error = stateOf(err, h.LastSuccessAt, now), text
		var retry int64
		if wait := provider.RetryAfter(err); wait > 0 {
			retry = now.Add(wait).UnixMilli()
		}
		if _, e := tx.ExecContext(ctx, `INSERT INTO provider_health (provider_id, state, last_attempt_at, last_error_at, last_error, failures, requests, errors, retry_at) VALUES (?, ?, ?, ?, ?, 1, 1, 1, ?)
			ON CONFLICT (provider_id) DO UPDATE SET state = excluded.state, last_attempt_at = excluded.last_attempt_at, last_error_at = excluded.last_error_at, last_error = excluded.last_error,
			failures = failures + 1, requests = requests + 1, errors = errors + 1, retry_at = excluded.retry_at`,
			p.ID, ev.State, now.UnixMilli(), now.UnixMilli(), text, retry); e != nil {
			return e
		}
		switch {
		case h.Failures+1 == degradedAfter:
			change.Action, change.Event = "degraded", ev
			return s.st.Announce(ctx, tx, change)
		case h.State != ev.State:
			change.Action = "update"
			return s.st.Notify(ctx, tx, change)
		}
		return nil
	})
}

// Ready reports whether p may be asked now.
func (p Provider) Ready(now time.Time) bool { return p.Enabled && !now.Before(p.Health.RetryAt) }
