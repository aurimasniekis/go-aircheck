// Package tv24 reads television schedules from the MCP server of TV24
// (https://tv.ee, https://tv24.lt). Only the tools named here are ever
// called. docs/tv24-mcp.md has the contract as observed.
package tv24

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aurimasniekis/go-x/mcpclient"
	"github.com/aurimasniekis/go-x/ratelimit"

	"github.com/aurimasniekis/go-aircheck/internal/config"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is the public server. https://www.tv.ee/mcp is the same
	// one; without www the address only redirects, which is not followed.
	DefaultEndpoint = "https://www.tv24.lt/mcp"
	// Attribution must be shown wherever the data is.
	Attribution = "https://tv.ee/"

	// The service allows 60 calls an hour without a key and 300 with one.
	// Staying below leaves room for whoever shares the address or the key.
	freePerHour = 50
	keyPerHour  = 270
	freeBatch   = 5
	keyBatch    = 10
	maxResult   = 8 << 20
	maxChannels = 2000
	maxAirings  = 500 // of one channel in one day
	maxTitle    = 500
	maxText     = 4000
)

// Provider is a TV24 server.
type Provider struct {
	pool   *mcpclient.Pool
	server mcpclient.Server
	keyed  bool
	bucket *ratelimit.Bucket
}

// New returns the provider. Close it when it is no longer used.
func New(cfg provider.Config, log *slog.Logger) (*Provider, error) {
	endpoint := cmp.Or(cfg.Endpoint, DefaultEndpoint)
	policy, err := provider.Endpoint(endpoint)
	if err != nil {
		return nil, err
	}
	pool, err := mcpclient.NewPool(func(_ context.Context, s mcpclient.Server) (mcp.Transport, error) {
		return mcpclient.HTTPTransport(s.URL, s.Headers, &policy, mcpclient.WithMaxBody(maxResult+1<<20))
	}, mcpclient.WithMaxResult(maxResult), mcpclient.WithPerServer(2), mcpclient.WithCallTimeout(45*time.Second), mcpclient.WithLogger(log),
		mcpclient.WithClientInfo(config.Name, "1"))
	if err != nil {
		return nil, err
	}
	p := &Provider{pool: pool, keyed: cfg.Secret != "",
		server: mcpclient.Server{ID: "tv24", URL: endpoint, Headers: map[string]string{"User-Agent": provider.UserAgent()}}}
	perHour := float64(freePerHour)
	if p.keyed {
		p.server.Headers["Authorization"] = "Bearer " + strings.TrimPrefix(cfg.Secret, "Bearer ")
		perHour = keyPerHour
	}
	p.bucket = ratelimit.NewBucket(perHour/3600, int(perHour/4))
	return p, nil
}

// Close ends the session.
func (p *Provider) Close() { p.pool.Close() }

// Capabilities implements provider.Provider.
func (p *Provider) Capabilities() []provider.Capability {
	out := []provider.Capability{provider.RegionDiscovery, provider.ChannelDiscovery, provider.CurrentProgram, provider.ProgramSchedule}
	if p.keyed {
		out = append(out, provider.HistoricalDays, provider.ProgramDetails)
	}
	return out
}

// Regions implements provider.RegionLister.
func (p *Provider) Regions() []provider.Region { return Regions() }

// Regions are the markets the service has, with the zone its channels keep.
func Regions() []provider.Region {
	return []provider.Region{
		{ID: "EE", Name: "Estonia", Timezone: "Europe/Tallinn", Country: "EE"},
		{ID: "LV", Name: "Latvia", Timezone: "Europe/Riga", Country: "LV"},
		{ID: "LT", Name: "Lithuania", Timezone: "Europe/Vilnius", Country: "LT"},
		{ID: "FI", Name: "Finland", Timezone: "Europe/Helsinki", Country: "FI"},
		{ID: "PL", Name: "Poland", Timezone: "Europe/Warsaw", Country: "PL"},
		{ID: "SE", Name: "Sweden", Timezone: "Europe/Stockholm", Country: "SE"},
		{ID: "NO", Name: "Norway", Timezone: "Europe/Oslo", Country: "NO"},
		{ID: "DK", Name: "Denmark", Timezone: "Europe/Copenhagen", Country: "DK"},
		{ID: "DE", Name: "Germany", Timezone: "Europe/Berlin", Country: "DE"},
		{ID: "GB", Name: "United Kingdom", Timezone: "Europe/London", Country: "GB"},
	}
}

func region(id string) (provider.Region, bool) {
	all := Regions()
	i := slices.IndexFunc(all, func(r provider.Region) bool { return r.ID == id })
	if i < 0 {
		return provider.Region{}, false
	}
	return all[i], true
}

// Validate implements provider.Provider.
func (p *Provider) Validate(ctx context.Context) error {
	tools, err := p.pool.Tools(ctx, "aircheck", p.server)
	if err != nil {
		return translate(err)
	}
	for _, want := range []string{"channels", "schedule_day"} {
		if !slices.ContainsFunc(tools, func(t mcpclient.Tool) bool { return t.Name == want }) {
			return provider.Errorf(provider.ErrInvalid, "the MCP server has no tool %q; is this a TV24 server?", want)
		}
	}
	if p.keyed {
		// Only a tool that needs the key shows whether it works.
		var out struct{}
		return p.call(ctx, "sections", map[string]any{}, &out)
	}
	return nil
}

// Channels implements provider.ChannelLister.
func (p *Provider) Channels(ctx context.Context, regions []string) ([]provider.Channel, error) {
	var out []provider.Channel
	seen := map[string]bool{}
	for _, id := range regions {
		r, ok := region(id)
		if !ok {
			return nil, provider.Errorf(provider.ErrInvalid, "there is no region %q", id)
		}
		var res struct {
			Channels []struct{ ID, Name, Slug string }
		}
		if err := p.call(ctx, "channels", map[string]any{"region": id}, &res); err != nil {
			return nil, err
		}
		if len(res.Channels) > maxChannels {
			return nil, provider.Errorf(provider.ErrInvalid, "it lists %d channels", len(res.Channels))
		}
		for _, c := range res.Channels {
			name := strings.TrimSpace(c.Name)
			// An international channel is in many regions; the first one wins.
			if c.ID == "" || len(c.ID) > 100 || name == "" || len(name) > 200 || seen[c.ID] {
				continue
			}
			seen[c.ID] = true
			out = append(out, provider.Channel{ExternalID: c.ID, Slug: c.Slug, Name: name, Type: "television", Region: r.ID, Country: r.Country, Timezone: r.Timezone})
		}
	}
	return out, nil
}

// Zone implements provider.ScheduleSource. A date of schedule_day covers what
// starts on that day in UTC, whatever the region.
func (p *Provider) Zone() *time.Location { return time.UTC }

// Window implements provider.ScheduleSource. Without a key there is only
// today.
func (p *Provider) Window() (past, future int) {
	if !p.keyed {
		return 0, 0
	}
	return 7, 7
}

// BatchSize implements provider.ScheduleSource.
func (p *Provider) BatchSize() int {
	if p.keyed {
		return keyBatch
	}
	return freeBatch
}

type programme struct {
	Title       string `json:"title"`
	Start       string `json:"start"`
	End         string `json:"end"`
	Description string `json:"description"`
	MovieURL    string `json:"movie_url"`
	SeriesURL   string `json:"series_url"`
}

// Schedule implements provider.ScheduleSource.
func (p *Provider) Schedule(ctx context.Context, region, day string, channelIDs []string) ([]provider.Day, error) {
	var res struct {
		Channels []struct {
			ChannelID  string      `json:"channel_id"`
			Programmes []programme `json:"programmes"`
		} `json:"channels"`
	}
	err := p.call(ctx, "schedule_day", map[string]any{"region": region, "date": day, "channels": channelIDs}, &res)
	if err != nil {
		return nil, err
	}
	var out []provider.Day
	for _, c := range res.Channels {
		// Names are matched loosely by the service: only take what was asked.
		if !slices.Contains(channelIDs, c.ChannelID) || len(c.Programmes) == 0 || len(c.Programmes) > maxAirings {
			continue
		}
		d := provider.Day{ChannelID: c.ChannelID}
		for _, pr := range c.Programmes {
			if a, ok := airing(pr); ok {
				d.Airings = append(d.Airings, a)
			}
		}
		slices.SortStableFunc(d.Airings, func(a, b provider.Airing) int { return a.Start.Compare(b.Start) })
		d.Airings = slices.CompactFunc(d.Airings, func(a, b provider.Airing) bool { return a.Start.Equal(b.Start) })
		if len(d.Airings) > 0 {
			out = append(out, d)
		}
	}
	return out, nil
}

func airing(p programme) (provider.Airing, bool) {
	start, err := time.Parse(time.RFC3339, p.Start)
	if err != nil {
		return provider.Airing{}, false
	}
	end, err := time.Parse(time.RFC3339, p.End)
	if err != nil || !end.After(start) || end.Sub(start) > 24*time.Hour {
		return provider.Airing{}, false
	}
	a := provider.Airing{Start: start.UTC(), End: end.UTC(), Title: strings.TrimSpace(p.Title), Description: clip(p.Description, maxText)}
	if a.Title == "" || len(a.Title) > maxTitle {
		return provider.Airing{}, false
	}
	switch {
	case p.MovieURL != "":
		a.ExternalKind, a.URL = provider.Movie, p.MovieURL
	case p.SeriesURL != "":
		a.ExternalKind, a.URL = provider.Series, p.SeriesURL
	}
	if a.URL != "" {
		if a.ExternalID = lastPart(a.URL); a.ExternalID == "" {
			a.ExternalKind, a.URL = "", ""
		}
	}
	describe(&a)
	return a, true
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return strings.ToValidUTF8(s[:n], "")
}

// lastPart is the ID at the end of an address of the service, or "" when it
// is not a plain https address.
func lastPart(raw string) string {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host == "" || len(raw) > 500 {
		return ""
	}
	if id := path.Base(u.Path); id != "/" && id != "." {
		return id
	}
	return ""
}

// Details implements provider.DetailSource.
func (p *Provider) Details(ctx context.Context, kind, id string) (provider.Details, error) {
	if !p.keyed {
		return provider.Details{}, provider.Errorf(provider.ErrNoCapability, "details need an API key")
	}
	var res struct {
		Title string          `json:"title"`
		Year  json.RawMessage `json:"year"` // 2010, or "2018–2019"
		Genre string          `json:"genre"`
		Plot  string          `json:"plot"`
	}
	if err := p.call(ctx, "media", map[string]any{"id": id, "type": kind}, &res); err != nil {
		return provider.Details{}, err
	}
	d := provider.Details{Title: clip(strings.TrimSpace(res.Title), maxTitle), Overview: clip(strings.TrimSpace(res.Plot), maxText), Genres: []string{}}
	if y := strings.Trim(string(res.Year), `"`); len(y) >= 4 {
		if n, err := strconv.Atoi(y[:4]); err == nil && n > 1870 && n < 2200 {
			d.Year = n
		}
	}
	for g := range strings.SplitSeq(res.Genre, ",") {
		if g = strings.TrimSpace(g); g != "" && len(d.Genres) < 10 {
			d.Genres = append(d.Genres, clip(g, 60))
		}
	}
	return d, nil
}

// call runs one tool and reads its answer into out.
func (p *Provider) call(ctx context.Context, tool string, args map[string]any, out any) error {
	if ok, wait := p.bucket.Allow("calls"); !ok {
		e := provider.Errorf(provider.ErrRateLimited, "the hourly budget of calls is used up")
		e.RetryAfter = max(wait, time.Second)
		return e
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	res, err := p.pool.Call(ctx, "aircheck", p.server, tool, raw)
	if err != nil {
		return translate(err)
	}
	if res.IsError {
		return toolError(res.Text())
	}
	var v struct {
		Structured json.RawMessage `json:"structuredContent"`
	}
	if err := json.Unmarshal(res.JSON, &v); err != nil {
		return provider.Errorf(provider.ErrInvalid, "it is not a tool result")
	}
	body := v.Structured
	if len(body) == 0 || string(body) == "null" {
		body = []byte(res.Text())
	}
	if err := json.Unmarshal(body, out); err != nil {
		return provider.Errorf(provider.ErrInvalid, "%s returned something other than the expected JSON", tool)
	}
	return nil
}

// toolError reads the message of a failed tool. The messages are for people,
// so only a few words are looked for.
func toolError(text string) error {
	low := strings.ToLower(text)
	kind := provider.ErrInvalid
	switch {
	case strings.Contains(low, "no schedule published"), strings.Contains(low, "not found"), strings.Contains(low, "no such"):
		kind = provider.ErrNotFound
	case strings.Contains(low, "limit"), strings.Contains(low, "too many"):
		kind = provider.ErrRateLimited
	case strings.Contains(low, "key"), strings.Contains(low, "sign in"), strings.Contains(low, "unauthor"):
		kind = provider.ErrAuth
	}
	e := provider.Errorf(kind, "%s", clip(strings.Join(strings.Fields(text), " "), 200))
	if kind == provider.ErrRateLimited {
		e.RetryAfter = 10 * time.Minute
	}
	return e
}

func translate(err error) error {
	switch {
	case errors.Is(err, context.Canceled):
		return err
	case errors.Is(err, mcpclient.ErrRejected):
		var e *mcpclient.Error
		if errors.As(err, &e) {
			return toolError(e.Detail)
		}
		return provider.Errorf(provider.ErrInvalid, "it refused the request")
	case errors.Is(err, mcpclient.ErrTimeout):
		return provider.Errorf(provider.ErrUnavailable, "it took too long to answer")
	case errors.Is(err, mcpclient.ErrTooLarge):
		return provider.Errorf(provider.ErrInvalid, "the answer is too long")
	case errors.Is(err, mcpclient.ErrDenied):
		return provider.Errorf(provider.ErrInvalid, "the address is not one the server may reach")
	case errors.Is(err, mcpclient.ErrUnknownTool):
		return provider.Errorf(provider.ErrInvalid, "it does not offer a tool Aircheck needs")
	}
	return provider.Errorf(provider.ErrUnavailable, "the MCP server cannot be reached, or it refused the key")
}
