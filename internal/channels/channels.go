// Package channels keeps the radio stations and television channels AirCheck
// knows. Discovering a channel only lists it; nothing is collected for it
// until someone turns it on, and turning it off keeps its history.
package channels

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"
	"github.com/aurimasniekis/go-x/ulid"

	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

const kind = "channel"

// Types of channels.
const (
	Radio      = "radio"
	Television = "television"
)

// Ref is a channel where something else names it.
type Ref struct {
	ID       string `json:"id"`
	Slug     string `json:"slug"`
	Name     string `json:"name"`
	Type     string `json:"type" enum:"radio,television"`
	Timezone string `json:"timezone"`
	LogoURL  string `json:"logo_url,omitempty"`
}

// RefColumns select a Ref from channels c; scan them with Ref.Scan.
const RefColumns = `c.id, c.slug, c.name, c.type, c.timezone, c.logo_url`

// Scan is where the RefColumns go.
func (r *Ref) Scan() []any {
	return []any{&r.ID, &r.Slug, &r.Name, &r.Type, &r.Timezone, &r.LogoURL}
}

// State is how collecting a channel goes.
type State struct {
	Status        string    `json:"status" enum:"off,waiting,current,stale,failing" doc:"off: not collected; waiting: nothing collected yet; stale: the latest success is too long ago"`
	FirstAt       time.Time `json:"first_success_at,omitzero" doc:"When collection began"`
	LastAttemptAt time.Time `json:"last_attempt_at,omitzero"`
	LastSuccessAt time.Time `json:"last_success_at,omitzero"`
	LastErrorAt   time.Time `json:"last_error_at,omitzero"`
	LastError     string    `json:"last_error"`
	Failures      int       `json:"failures" doc:"In a row"`
	NextAt        time.Time `json:"next_at,omitzero"`
}

// Channel is a radio station or television channel.
type Channel struct {
	ID           string    `json:"id"`
	Slug         string    `json:"slug"`
	Aliases      []string  `json:"aliases" doc:"Other names it can be asked for by, former slugs among them"`
	ProviderID   string    `json:"provider_id"`
	ProviderSlug string    `json:"provider_slug"`
	ProviderName string    `json:"provider_name"`
	ExternalID   string    `json:"external_id" doc:"The provider's ID of it"`
	Name         string    `json:"name"`
	OriginalName string    `json:"original_name" doc:"The provider's name of it"`
	Type         string    `json:"type" enum:"radio,television"`
	Description  string    `json:"description"`
	LogoURL      string    `json:"logo_url"`
	Country      string    `json:"country"`
	Region       string    `json:"region"`
	Language     string    `json:"language"`
	Category     string    `json:"category"`
	Timezone     string    `json:"timezone"`
	Website      string    `json:"website"`
	Enabled      bool      `json:"enabled" doc:"Whether it is collected"`
	Favorite     bool      `json:"favorite"`
	Position     int       `json:"position" doc:"Lower comes first; equal ones go by name"`
	Tags         []string  `json:"tags"`
	Enrich       bool      `json:"enrich" doc:"Whether metadata providers are asked about what it broadcasts"`
	Publish      bool      `json:"publish" doc:"Whether its events are published"`
	Available    bool      `json:"available" doc:"Whether the provider still lists it"`
	State        State     `json:"state"`
	DiscoveredAt time.Time `json:"discovered_at"`
	CreatedAt    time.Time `json:"created_at"`
	UpdatedAt    time.Time `json:"updated_at"`
	Version      int64     `json:"version"`
	humakit.ETagField
}

// VersionOf is the source of the entity tag.
func (c Channel) VersionOf() any { return c.Version }

// Ref names the channel.
func (c Channel) Ref() Ref {
	return Ref{ID: c.ID, Slug: c.Slug, Name: c.Name, Type: c.Type, Timezone: c.Timezone, LogoURL: c.LogoURL}
}

// Location is the zone of the channel's days.
func (c Channel) Location() *time.Location { return location(c.Timezone) }

func location(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		return time.UTC // checked when it was saved
	}
	return loc
}

// Input changes a channel.
type Input struct {
	Slug        string   `json:"slug" minLength:"1" maxLength:"100" doc:"The former slug keeps working"`
	Name        string   `json:"name" minLength:"1" maxLength:"200"`
	Description string   `json:"description,omitempty" maxLength:"2000"`
	LogoURL     string   `json:"logo_url,omitempty" maxLength:"1000"`
	Country     string   `json:"country,omitempty" maxLength:"2"`
	Language    string   `json:"language,omitempty" maxLength:"16"`
	Category    string   `json:"category,omitempty" maxLength:"100"`
	Timezone    string   `json:"timezone" maxLength:"64"`
	Website     string   `json:"website,omitempty" maxLength:"1000"`
	Enabled     bool     `json:"enabled"`
	Favorite    bool     `json:"favorite"`
	Position    int      `json:"position,omitempty" minimum:"0" maximum:"100000"`
	Tags        []string `json:"tags,omitempty" maxItems:"20" doc:"Lower-case letters, digits and dashes"`
	Enrich      bool     `json:"enrich"`
	Publish     bool     `json:"publish"`
}

// Input is the channel as the input that would leave it as it is.
func (c Channel) Input() Input {
	return Input{Slug: c.Slug, Name: c.Name, Description: c.Description, LogoURL: c.LogoURL, Country: c.Country, Language: c.Language, Category: c.Category, Timezone: c.Timezone,
		Website: c.Website, Enabled: c.Enabled, Favorite: c.Favorite, Position: c.Position, Tags: c.Tags, Enrich: c.Enrich, Publish: c.Publish}
}

var (
	slugRE = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	tagRE  = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	webRE  = regexp.MustCompile(`^https?://[^\s"'<>]+$`)
)

func (in *Input) validate() error {
	var v apperr.Validation
	in.Slug, in.Name, in.Timezone = strings.TrimSpace(in.Slug), strings.TrimSpace(in.Name), strings.TrimSpace(in.Timezone)
	in.Country, in.Language = strings.ToUpper(strings.TrimSpace(in.Country)), strings.TrimSpace(in.Language)
	v.Check(slugRE.MatchString(in.Slug), "slug", "must be lower-case letters, digits and single dashes")
	v.Check(!strings.HasPrefix(in.Slug, "chn-"), "slug", "must not begin like an ID")
	v.Check(in.Name != "", "name", "must not be empty")
	_, err := time.LoadLocation(in.Timezone)
	v.Check(err == nil && in.Timezone != "" && in.Timezone != "Local", "timezone", "%q is not a time zone such as Europe/Vilnius", in.Timezone)
	v.Check(in.LogoURL == "" || webRE.MatchString(in.LogoURL), "logo_url", "must be a web address")
	v.Check(in.Website == "" || webRE.MatchString(in.Website), "website", "must be a web address")
	in.Tags = slices.Clone(in.Tags)
	slices.Sort(in.Tags)
	in.Tags = slices.Compact(in.Tags)
	for _, t := range in.Tags {
		v.Check(tagRE.MatchString(t), "tags", "%q must be lower-case letters, digits and dashes, at most 32", t)
	}
	return v.Err()
}

// Service manages channels.
type Service struct {
	st      *store.Store
	sources *sources.Service
	log     *slog.Logger
	now     func() time.Time

	changed []func()
}

// New returns the service.
func New(st *store.Store, src *sources.Service, log *slog.Logger) *Service {
	return &Service{st: st, sources: src, log: log, now: time.Now}
}

// OnChange adds a function that hears after channels changed. Add them before
// use.
func (s *Service) OnChange(f func()) { s.changed = append(s.changed, f) }

const columns = `c.id, c.slug, (SELECT json_group_array(alias) FROM channel_aliases WHERE channel_id = c.id), c.provider_id, p.slug, p.name, p.enabled, c.external_id, c.name, c.original_name, c.type,
	c.description, c.logo_url, c.country, c.region, c.language, c.category, c.timezone, c.website, c.enabled, c.favorite, c.position, c.tags, c.enrich, c.publish, c.available,
	c.discovered_at, c.created_at, c.updated_at, c.version,
	coalesce(s.first_success_at, 0), coalesce(s.last_attempt_at, 0), coalesce(s.last_success_at, 0), coalesce(s.last_error_at, 0), coalesce(s.last_error, ''), coalesce(s.failures, 0), coalesce(s.next_at, 0)`

const from = ` FROM channels c JOIN providers p ON p.id = c.provider_id LEFT JOIN channel_state s ON s.channel_id = c.id`

func millis(ms int64) time.Time {
	if ms == 0 {
		return time.Time{}
	}
	return sqlitedb.FromMillis(ms)
}

// StaleAfter is how long after the latest success a channel is stale.
func StaleAfter(channelType string) time.Duration {
	if channelType == Radio {
		return 5 * time.Minute
	}
	return 12 * time.Hour
}

func (s *Service) scan(row func(...any) error) (Channel, error) {
	var c Channel
	var aliases, tags string
	var providerOn bool
	var discovered, created, updated, first, attempt, success, failed, next int64
	if err := row(&c.ID, &c.Slug, &aliases, &c.ProviderID, &c.ProviderSlug, &c.ProviderName, &providerOn, &c.ExternalID, &c.Name, &c.OriginalName, &c.Type,
		&c.Description, &c.LogoURL, &c.Country, &c.Region, &c.Language, &c.Category, &c.Timezone, &c.Website, &c.Enabled, &c.Favorite, &c.Position, &tags, &c.Enrich, &c.Publish, &c.Available,
		&discovered, &created, &updated, &c.Version, &first, &attempt, &success, &failed, &c.State.LastError, &c.State.Failures, &next); err != nil {
		return c, err
	}
	c.Aliases, c.Tags = sqlq.List[string](aliases), sqlq.List[string](tags)
	c.DiscoveredAt, c.CreatedAt, c.UpdatedAt = millis(discovered), millis(created), millis(updated)
	st := &c.State
	st.FirstAt, st.LastAttemptAt, st.LastSuccessAt, st.LastErrorAt, st.NextAt = millis(first), millis(attempt), millis(success), millis(failed), millis(next)
	switch age := s.now().Sub(st.LastSuccessAt); {
	case !c.Enabled || !providerOn:
		st.Status, st.NextAt = "off", time.Time{}
	case st.Failures >= failingAfter:
		st.Status = "failing"
	case success == 0:
		st.Status = "waiting"
	case age > StaleAfter(c.Type):
		st.Status = "stale"
	default:
		st.Status = "current"
	}
	c.SetETag(humakit.ETag(c.VersionOf()))
	return c, nil
}

// failingAfter failures in a row, collecting a channel counts as failing.
const failingAfter = 3

func (s *Service) get(ctx context.Context, q sqlq.Querier, ref string) (Channel, error) {
	c, err := s.scan(q.QueryRowContext(ctx, `SELECT `+columns+from+` WHERE c.id = ?1 OR c.slug = ?1 OR c.id = (SELECT channel_id FROM channel_aliases WHERE alias = ?1)
		ORDER BY c.id = ?1 DESC, c.slug = ?1 DESC LIMIT 1`, ref).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return c, apperr.New(apperr.CodeNotFound, "no such channel")
	}
	return c, err
}

// GetTx finds a channel as tx has it, also one that is not committed. It does
// not apply a token's limit: it is for the server's own work.
func (s *Service) GetTx(ctx context.Context, tx *sqlitedb.Tx, ref string) (Channel, error) {
	return s.get(ctx, tx, ref)
}

// Get finds a channel by ID, slug or alias, if the caller may see it.
func (s *Service) Get(ctx context.Context, ref string) (Channel, error) {
	c, err := s.get(ctx, s.st.Read(), ref)
	if err != nil {
		return c, err
	}
	lim, err := s.limitOf(ctx)
	if err == nil && !lim.allows(c.ID) {
		err = apperr.New(apperr.CodeNotFound, "no such channel")
	}
	return c, err
}

// Query selects channels.
type Query struct {
	Search, Type, Provider, Region, Country, Language, Category, Tag string
	Enabled, Favorite, Available                                     string // "true", "false" or "" for both
}

// List returns the channels a caller may see, favorites first.
func (s *Service) List(ctx context.Context, q Query) ([]Channel, error) {
	lim, err := s.limitOf(ctx)
	if err != nil {
		return nil, err
	}
	var w sqlq.Where
	sqlq.In(&w, "c.id", lim.Channels)
	for column, value := range map[string]string{"c.type": q.Type, "c.region": q.Region, "c.country": q.Country, "c.language": q.Language, "c.category": q.Category} {
		if value != "" {
			w.Add(column+" = ?", value)
		}
	}
	for column, value := range map[string]string{"c.enabled": q.Enabled, "c.favorite": q.Favorite, "c.available": q.Available} {
		if value != "" {
			w.Add(column+" = ?", value == "true")
		}
	}
	if q.Provider != "" {
		w.Add("(p.slug = ? OR p.id = ?)", q.Provider, q.Provider)
	}
	if q.Tag != "" {
		w.Add("EXISTS (SELECT 1 FROM json_each(c.tags) WHERE value = ?)", q.Tag)
	}
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+columns+from+w.SQL()+` ORDER BY c.favorite DESC, c.position, c.name COLLATE NOCASE, c.id`, w.Args...)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (Channel, error) { return s.scan(r.Scan) })
	if err != nil || q.Search == "" {
		return list, err
	}
	// There are a few hundred at most, and folding accents is easier here.
	want := normalize.Search(q.Search)
	return slices.DeleteFunc(list, func(c Channel) bool {
		return !strings.Contains(normalize.Search(c.Name+" "+c.OriginalName+" "+c.Slug+" "+strings.Join(c.Aliases, " ")), want)
	}), nil
}

func (s *Service) record(ctx context.Context, tx *sqlitedb.Tx, action string, c Channel, details map[string]any) error {
	return s.st.Record(ctx, tx, store.Change{Kind: kind, Action: action, ID: c.ID, Name: c.Name, Version: c.Version, Details: details, Event: c.Ref()})
}

func (s *Service) wake(tx *sqlitedb.Tx) {
	for _, f := range s.changed {
		tx.AfterCommit(f)
	}
}

func (s *Service) save(ctx context.Context, tx *sqlitedb.Tx, old Channel, in Input) (Channel, error) {
	var owner string
	err := tx.QueryRowContext(ctx, `SELECT channel_id FROM channel_aliases WHERE alias = ?`, in.Slug).Scan(&owner)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return old, err
	}
	taken := apperr.New(apperr.CodeAlreadyExists, "another channel has or had the slug %q", in.Slug)
	if owner != "" && owner != old.ID {
		return old, taken
	}
	if in.Slug != old.Slug {
		if _, err := tx.ExecContext(ctx, `DELETE FROM channel_aliases WHERE alias = ?`, in.Slug); err != nil {
			return old, err
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO channel_aliases (alias, channel_id) VALUES (?, ?)`, old.Slug, old.ID); err != nil {
			return old, err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE channels SET slug = ?, name = ?, description = ?, logo_url = ?, country = ?, language = ?, category = ?, timezone = ?, website = ?,
		enabled = ?, favorite = ?, position = ?, tags = ?, enrich = ?, publish = ?, updated_at = ?, version = version + 1 WHERE id = ?`,
		in.Slug, in.Name, in.Description, in.LogoURL, in.Country, in.Language, in.Category, in.Timezone, in.Website, in.Enabled, in.Favorite, in.Position, sqlq.JSON(in.Tags),
		in.Enrich, in.Publish, tx.NowMillis(), old.ID); err != nil {
		if sqlitedb.IsConstraint(err) {
			return old, taken
		}
		return old, err
	}
	if in.Enabled && !old.Enabled {
		// Start now, not when it was last due.
		if _, err := tx.ExecContext(ctx, `UPDATE channel_state SET next_at = 0, failures = 0 WHERE channel_id = ?`, old.ID); err != nil {
			return old, err
		}
	}
	c, err := s.get(ctx, tx, old.ID)
	if err != nil {
		return c, err
	}
	s.wake(tx)
	return c, s.record(ctx, tx, "update", c, map[string]any{"enabled": c.Enabled, "slug": c.Slug})
}

// Update changes a channel that check, which may be nil, accepts.
func (s *Service) Update(ctx context.Context, ref string, in Input, check func(Channel) error) (c Channel, err error) {
	if err := in.validate(); err != nil {
		return c, err
	}
	err = s.st.Tx(ctx, "channel.update", func(tx *sqlitedb.Tx) error {
		old, err := s.get(ctx, tx, ref)
		if err != nil {
			return err
		}
		if check != nil {
			if err := check(old); err != nil {
				return err
			}
		}
		c, err = s.save(ctx, tx, old, in)
		return err
	})
	return c, err
}

// Bulk is a change of several channels. Fields left out stay as they are.
type Bulk struct {
	Channels   []string `json:"channels" minItems:"1" maxItems:"500" doc:"IDs or slugs"`
	Enabled    *bool    `json:"enabled,omitempty"`
	Favorite   *bool    `json:"favorite,omitempty"`
	AddTags    []string `json:"add_tags,omitempty" maxItems:"20"`
	RemoveTags []string `json:"remove_tags,omitempty" maxItems:"20"`
}

// Update changes several channels, all or none.
func (s *Service) UpdateMany(ctx context.Context, b Bulk) (out []Channel, err error) {
	err = s.st.Tx(ctx, "channel.update_many", func(tx *sqlitedb.Tx) error {
		out = []Channel{}
		for _, ref := range b.Channels {
			old, err := s.get(ctx, tx, ref)
			if err != nil {
				return apperr.New(apperr.CodeNotFound, "no channel %q", ref)
			}
			in := old.Input()
			if b.Enabled != nil {
				in.Enabled = *b.Enabled
			}
			if b.Favorite != nil {
				in.Favorite = *b.Favorite
			}
			in.Tags = slices.DeleteFunc(append(slices.Clone(in.Tags), b.AddTags...), func(t string) bool { return slices.Contains(b.RemoveTags, t) })
			if err := in.validate(); err != nil {
				return err
			}
			if in.Enabled == old.Enabled && in.Favorite == old.Favorite && slices.Equal(in.Tags, old.Tags) {
				out = append(out, old)
				continue
			}
			c, err := s.save(ctx, tx, old, in)
			if err != nil {
				return err
			}
			out = append(out, c)
		}
		return nil
	})
	return out, err
}

// Discovery is what asking a provider for its channels changed.
type Discovery struct {
	Provider string    `json:"provider"`
	Found    int       `json:"found"`
	Added    []Channel `json:"added"`
	Missing  int       `json:"missing" doc:"Known channels the provider no longer lists"`
}

// Discover asks a provider for its channels. New ones are listed, not turned
// on.
func (s *Service) Discover(ctx context.Context, providerRef string) (Discovery, error) {
	out := Discovery{Added: []Channel{}}
	p, err := s.sources.Get(ctx, providerRef)
	if err != nil {
		return out, err
	}
	out.Provider = p.Slug
	lister, err := s.lister(ctx, p)
	if err != nil {
		return out, err
	}
	started := s.now()
	found, err := lister.Channels(ctx, p.Regions)
	if rerr := s.sources.Report(ctx, p, started, err); rerr != nil {
		return out, rerr
	}
	if err != nil {
		return out, notListed(p, err)
	}
	err = s.st.Tx(ctx, "channel.discover", func(tx *sqlitedb.Tx) error {
		out, err = s.reconcile(ctx, tx, p, found)
		return err
	})
	return out, err
}

// DiscoverTx is Discover as a part of tx, for a dry run that rolls it back. It
// does not note the provider's health, which would be saved on its own.
func (s *Service) DiscoverTx(ctx context.Context, tx *sqlitedb.Tx, p sources.Provider) (Discovery, error) {
	out := Discovery{Provider: p.Slug, Added: []Channel{}}
	lister, err := s.lister(ctx, p)
	if err != nil {
		return out, err
	}
	found, err := lister.Channels(ctx, p.Regions)
	if err != nil {
		return out, notListed(p, err)
	}
	return s.reconcile(ctx, tx, p, found)
}

func (s *Service) lister(ctx context.Context, p sources.Provider) (provider.ChannelLister, error) {
	client, err := s.sources.Client(ctx, p)
	if err != nil {
		return nil, apperr.New(apperr.CodeConflict, "%s cannot be asked: %s", p.Name, err)
	}
	lister, ok := client.(provider.ChannelLister)
	if !ok {
		return nil, apperr.New(apperr.CodeConflict, "%s does not list channels", p.Name)
	}
	return lister, nil
}

func notListed(p sources.Provider, err error) error {
	return apperr.New(apperr.CodeUnavailable, "%s: %s", p.Name, err)
}

func (s *Service) reconcile(ctx context.Context, tx *sqlitedb.Tx, p sources.Provider, found []provider.Channel) (Discovery, error) {
	out := Discovery{Provider: p.Slug, Found: len(found), Added: []Channel{}}
	known, err := s.of(ctx, tx, p.ID)
	if err != nil {
		return out, err
	}
	first := len(known) == 0
	for _, f := range found {
		if old, ok := known[f.ExternalID]; ok {
			delete(known, f.ExternalID)
			if err := s.seen(ctx, tx, old, f); err != nil {
				return out, err
			}
			continue
		}
		c, err := s.insert(ctx, tx, p, f)
		if err != nil {
			return out, err
		}
		out.Added = append(out.Added, c)
		change := store.Change{Kind: kind, Action: "discovered", ID: c.ID, Name: c.Name, Version: c.Version, Event: c.Ref()}
		if first {
			// Everything is new: that is no news.
			change.Action = "create"
			err = s.st.Notify(ctx, tx, change)
		} else {
			err = s.st.Announce(ctx, tx, change)
		}
		if err != nil {
			return out, err
		}
	}
	// A list that lost most channels is a broken answer, not a purge.
	if out.Missing = len(known); len(found) == 0 || len(known) > len(found) {
		return out, nil
	}
	for _, c := range known {
		if !c.Available || len(p.Regions) > 0 && !slices.Contains(p.Regions, c.Region) {
			continue
		}
		if err := s.setAvailable(ctx, tx, c, false); err != nil {
			return out, err
		}
	}
	return out, nil
}

func (s *Service) of(ctx context.Context, tx *sqlitedb.Tx, providerID string) (map[string]Channel, error) {
	rows, err := tx.QueryContext(ctx, `SELECT `+columns+from+` WHERE c.provider_id = ?`, providerID)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (Channel, error) { return s.scan(r.Scan) })
	out := map[string]Channel{}
	for _, c := range list {
		out[c.ExternalID] = c
	}
	return out, err
}

func (s *Service) setAvailable(ctx context.Context, tx *sqlitedb.Tx, c Channel, on bool) error {
	if _, err := tx.ExecContext(ctx, `UPDATE channels SET available = ? WHERE id = ?`, on, c.ID); err != nil {
		return err
	}
	action := "unavailable"
	if on {
		action = "recovered"
	}
	return s.st.Announce(ctx, tx, store.Change{Kind: kind, Action: action, ID: c.ID, Name: c.Name, Version: c.Version, Event: c.Ref()})
}

func (s *Service) seen(ctx context.Context, tx *sqlitedb.Tx, old Channel, f provider.Channel) error {
	if f.Name != old.OriginalName {
		// Follow a new name, unless someone chose another.
		name := old.Name
		if name == old.OriginalName {
			name = f.Name
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channels SET original_name = ?, name = ?, updated_at = ?, version = version + 1 WHERE id = ?`, f.Name, name, tx.NowMillis(), old.ID); err != nil {
			return err
		}
		if err := s.st.Notify(ctx, tx, store.Change{Kind: kind, Action: "update", ID: old.ID, Name: name, Version: old.Version + 1}); err != nil {
			return err
		}
	}
	if !old.Available {
		return s.setAvailable(ctx, tx, old, true)
	}
	return nil
}

func (s *Service) insert(ctx context.Context, tx *sqlitedb.Tx, p sources.Provider, f provider.Channel) (Channel, error) {
	id, err := ulid.NewPrefixed("chn")
	if err != nil {
		return Channel{}, err
	}
	base := normalize.Slug(f.Name)
	if base == "" {
		base = normalize.Slug(f.Slug)
	}
	if base == "" {
		base = "channel"
	}
	slug := base
	for n := 1; ; n++ {
		var used bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM channels WHERE slug = ?1) OR EXISTS (SELECT 1 FROM channel_aliases WHERE alias = ?1)`, slug).Scan(&used); err != nil {
			return Channel{}, err
		}
		if !used {
			break
		}
		// First the region, which means something; then a number.
		if slug = base + "-" + strings.ToLower(f.Region); n > 1 || f.Region == "" {
			slug = base + "-" + strconv.Itoa(n+1)
		}
	}
	if _, err := tx.ExecContext(ctx, `INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, logo_url, country, region, language, timezone, website, discovered_at, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`, id, slug, p.ID, f.ExternalID, f.Name, f.Name, f.Type, f.LogoURL, f.Country, f.Region, f.Language, f.Timezone, f.Website,
		tx.NowMillis(), tx.NowMillis(), tx.NowMillis()); err != nil {
		return Channel{}, fmt.Errorf("add channel %s: %w", f.Name, err)
	}
	return s.get(ctx, tx, id)
}

// DiscoverAll refreshes the channel lists of every broadcast provider that is
// on.
func (s *Service) DiscoverAll(ctx context.Context) error {
	list, err := s.sources.List(ctx, sources.Broadcast)
	if err != nil {
		return err
	}
	var errs []error
	for _, p := range list {
		if p.Ready(s.now()) {
			if _, err := s.Discover(ctx, p.ID); err != nil {
				errs = append(errs, err)
			}
		}
	}
	return errors.Join(errs...)
}

// DeleteHistory deletes everything collected for a channel and turns it off.
// confirm must be its slug.
func (s *Service) DeleteHistory(ctx context.Context, ref, confirm string) (c Channel, err error) {
	err = s.st.Tx(ctx, "channel.delete_history", func(tx *sqlitedb.Tx) error {
		if c, err = s.get(ctx, tx, ref); err != nil {
			return err
		}
		if confirm != c.Slug {
			return apperr.New(apperr.CodeInvalid, "to delete the history, confirm with the channel's slug, %s", c.Slug)
		}
		deleted := map[string]any{}
		if _, err := tx.ExecContext(ctx, `UPDATE channel_state SET current_playback_id = NULL WHERE channel_id = ?`, c.ID); err != nil {
			return err
		}
		for _, table := range []string{"observations", "playbacks", "radio_programs", "schedule_revisions", "airings", "schedule_days", "collection_gaps", "channel_state"} {
			res, err := tx.ExecContext(ctx, `DELETE FROM `+table+` WHERE channel_id = ?`, c.ID)
			if err != nil {
				return err
			}
			deleted[table], _ = res.RowsAffected()
		}
		// Old imports may run again for a channel that is empty.
		if _, err := tx.ExecContext(ctx, `DELETE FROM legacy_mappings WHERE entity = 'playback' AND id NOT IN (SELECT id FROM playbacks)`); err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, `UPDATE channels SET enabled = 0, updated_at = ?, version = version + 1 WHERE id = ?`, tx.NowMillis(), c.ID); err != nil {
			return err
		}
		if c, err = s.get(ctx, tx, c.ID); err != nil {
			return err
		}
		s.wake(tx)
		return s.record(ctx, tx, "history_deleted", c, deleted)
	})
	return c, err
}
