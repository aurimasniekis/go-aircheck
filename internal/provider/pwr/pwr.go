// Package pwr reads what Power Hit Radio (Lithuania) plays. The endpoint is
// not documented; docs/power-hit-radio.md has the contract as observed.
package pwr

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is the station's own.
	DefaultEndpoint = "https://powerhitradio.tv3.lt/Pwr/lastSong/"
	// ChannelID is the only channel.
	ChannelID = "power-hit-radio"
	// Zone is the time zone of the times in answers.
	Zone = "Europe/Vilnius"
	// Interval is how often to ask. The site itself asks more often.
	Interval = time.Minute

	site     = "https://powerhitradio.tv3.lt"
	maxBody  = 64 << 10
	maxField = 512
)

// Provider is the station.
type Provider struct {
	endpoint string
	client   *provider.Client
	loc      *time.Location
}

// New returns the provider.
func New(cfg provider.Config) (*Provider, error) {
	p := &Provider{endpoint: cmp.Or(cfg.Endpoint, DefaultEndpoint)}
	var err error
	if p.loc, err = time.LoadLocation(Zone); err != nil {
		return nil, err
	}
	p.client, err = provider.NewClient(p.endpoint, 15*time.Second, maxBody)
	return p, err
}

// Capabilities implements provider.Provider.
func (p *Provider) Capabilities() []provider.Capability {
	return []provider.Capability{provider.ChannelDiscovery, provider.CurrentTrack, provider.CurrentProgram, provider.Presenters}
}

// Validate implements provider.Provider.
func (p *Provider) Validate(ctx context.Context) error {
	_, err := p.CurrentTrack(ctx, ChannelID, time.Now())
	return err
}

// Channels implements provider.ChannelLister.
func (p *Provider) Channels(context.Context, []string) ([]provider.Channel, error) {
	return []provider.Channel{{ExternalID: ChannelID, Slug: ChannelID, Name: "Power Hit Radio", Type: "radio",
		Region: "LT", Country: "LT", Language: "lt", Timezone: Zone, Website: site}}, nil
}

// CurrentTrack implements provider.TrackSource.
func (p *Provider) CurrentTrack(ctx context.Context, _ string, at time.Time) (provider.Track, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, p.endpoint, nil)
	if err != nil {
		return provider.Track{}, err
	}
	req.Header.Set("Accept", "application/json")
	body, err := p.client.Do(ctx, req)
	if err != nil {
		return provider.Track{}, err
	}
	return Parse(body, p.loc, at)
}

type payload struct {
	UID        json.RawMessage `json:"uid"`
	ArtistName *string         `json:"artistName"`
	SongTitle  *string         `json:"songTitle"`
	Song       *string         `json:"song"`
	Date       *string         `json:"date"`
	DJ         json.RawMessage `json:"dj"`
}

// The dj object also has the presenter's e-mail address and profiles. They
// are not read, so they are never stored.
type dj struct {
	ProgramID string `json:"programid"`
	Program   string `json:"program"`
	DJName    string `json:"djname"`
	Link      string `json:"link"`
	TimeOn    string `json:"timeon"`
	TimeOff   string `json:"timeoff"`
	Weekday1  string `json:"weekday1"`
	Weekday2  string `json:"weekday2"`
	Weekday3  string `json:"weekday3"`
	Weekday4  string `json:"weekday4"`
	Weekday5  string `json:"weekday5"`
	Weekday6  string `json:"weekday6"`
	Weekday7  string `json:"weekday7"`
}

func bad(format string, args ...any) error {
	return provider.Errorf(provider.ErrInvalid, format, args...)
}

// Parse reads an answer. loc is the zone of its times; at is when it arrived,
// to tell apart the two hours when clocks go back and to refuse start times
// that cannot be true.
func Parse(body []byte, loc *time.Location, at time.Time) (provider.Track, error) {
	var t provider.Track
	body = bytes.TrimPrefix(bytes.TrimSpace(body), []byte("\xef\xbb\xbf"))
	switch {
	case len(body) == 0:
		return t, bad("it is empty")
	case !utf8.Valid(body):
		return t, bad("it is not UTF-8")
	case body[0] != '{':
		return t, bad("it is not a JSON object")
	}
	var p payload
	if err := json.Unmarshal(body, &p); err != nil {
		return t, bad("%v", err)
	}
	var err error
	if t.UID, err = parseUID(p.UID); err != nil {
		return t, err
	}
	t.FetchMode = "direct"
	if p.ArtistName != nil {
		t.Artist = normalize.Display(*p.ArtistName)
	}
	if p.SongTitle != nil {
		t.Title = normalize.Display(*p.SongTitle)
	}
	if t.Title == "" && t.Artist == "" && p.Song != nil {
		// Both are missing: the whole line becomes the title, never split.
		t.Title = normalize.Display(*p.Song)
	}
	if t.Title == "" {
		return t, bad("it has no title")
	}
	if len(t.Title) > maxField || len(t.Artist) > maxField {
		return t, bad("a name is longer than %d bytes", maxField)
	}
	if t.Kind = provider.KindMusic; t.Artist == "" {
		t.Kind = provider.KindSegment
	}
	if p.Date != nil {
		t.RawDate = strings.TrimSpace(*p.Date)
		t.StartAt = parseStart(t.RawDate, loc, at)
	}
	t.Program = parseProgram(p.DJ)
	return t, nil
}

func parseProgram(raw json.RawMessage) *provider.RadioProgram {
	if len(raw) == 0 || raw[0] != '{' {
		return nil
	}
	var d dj
	if json.Unmarshal(raw, &d) != nil {
		// A field changed its type: the names alone still help.
		var names struct {
			Program string `json:"program"`
			DJName  string `json:"djname"`
		}
		if json.Unmarshal(raw, &names) != nil {
			return nil
		}
		d = dj{Program: names.Program, DJName: names.DJName}
	}
	name, presenter := normalize.Display(d.Program), normalize.Display(d.DJName)
	if name == "" {
		name = presenter
	}
	if name == "" || len(name) > maxField || len(presenter) > maxField {
		return nil
	}
	if normalize.Key(presenter) == normalize.Key(name) {
		presenter = "" // a show without a presenter repeats its own name
	}
	out := &provider.RadioProgram{Name: name, Presenter: presenter, ExternalID: strings.TrimSpace(d.ProgramID), Weekdays: []int{}}
	if strings.HasPrefix(d.Link, "/") && !strings.HasPrefix(d.Link, "//") {
		out.URL = site + d.Link
	}
	for i, on := range []string{d.Weekday1, d.Weekday2, d.Weekday3, d.Weekday4, d.Weekday5, d.Weekday6, d.Weekday7} {
		if on == "1" {
			out.Weekdays = append(out.Weekdays, i+1)
		}
	}
	out.Starts, out.Ends = clock(d.TimeOn), clock(d.TimeOff)
	return out
}

func clock(s string) string {
	t, err := time.Parse("15:04:05", s)
	if err != nil {
		return ""
	}
	return t.Format("15:04")
}

func parseUID(raw json.RawMessage) (string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return "", nil
	}
	var s string
	if raw[0] == '"' {
		if err := json.Unmarshal(raw, &s); err != nil {
			return "", bad("uid: %v", err)
		}
	} else {
		var n json.Number
		if err := json.Unmarshal(raw, &n); err != nil {
			return "", bad("uid is neither text nor a number")
		}
		s = n.String()
	}
	if s = strings.TrimSpace(s); len(s) > 64 {
		return "", bad("uid is too long")
	}
	return s, nil
}

// Long items can start well before they are seen, but a start far in the
// past belongs to an old or reused record.
const (
	maxStartAge    = 6 * time.Hour
	maxStartFuture = 5 * time.Minute
)

// parseStart turns local wall-clock time into an instant. When clocks go back
// an hour happens twice: the candidate closest to at wins.
func parseStart(s string, loc *time.Location, at time.Time) *time.Time {
	wall, err := time.Parse(time.DateTime, s)
	if err != nil {
		return nil
	}
	var best *time.Time
	for _, c := range wallCandidates(wall, loc) {
		if c.After(at.Add(maxStartFuture)) || c.Before(at.Add(-maxStartAge)) {
			continue
		}
		if best == nil || at.Sub(c).Abs() < at.Sub(*best).Abs() {
			c = c.UTC()
			best = &c
		}
	}
	return best
}

// wallCandidates returns every instant that reads as wall in loc.
func wallCandidates(wall time.Time, loc *time.Location) []time.Time {
	base := time.Date(wall.Year(), wall.Month(), wall.Day(), wall.Hour(), wall.Minute(), wall.Second(), 0, loc)
	var out []time.Time
	for _, shift := range []time.Duration{-time.Hour, 0, time.Hour} {
		if c := base.Add(shift); c.Format(time.DateTime) == wall.Format(time.DateTime) {
			out = append(out, c)
		}
	}
	if len(out) == 0 {
		out = append(out, base) // the hour that is skipped in spring
	}
	return out
}
