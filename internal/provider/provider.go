// Package provider defines what a source of broadcasts can do. A provider
// implements the small interfaces it has data for; Capabilities says which,
// so that nothing pretends to know more than the source does.
package provider

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"
)

// Capability is one kind of information a source supplies.
type Capability string

// Capabilities of broadcast providers.
const (
	RegionDiscovery  Capability = "region_discovery"
	ChannelDiscovery Capability = "channel_discovery"
	CurrentTrack     Capability = "current_track"
	CurrentProgram   Capability = "current_program"
	Presenters       Capability = "presenters"
	ProgramSchedule  Capability = "program_schedule"
	HistoricalDays   Capability = "historical_schedule"
	ProgramDetails   Capability = "program_details"
)

// Config is how one configured provider is reached.
type Config struct {
	ID       string
	Endpoint string // empty: the provider's own
	Secret   string
	Regions  []string
}

// Provider is a source of broadcasts.
type Provider interface {
	Capabilities() []Capability
	// Validate makes a cheap request that fails when the configuration does
	// not work.
	Validate(ctx context.Context) error
}

// Region is a market a source divides its channels into.
type Region struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Timezone string `json:"timezone"`
	Country  string `json:"country"`
}

// Channel is a channel as a source lists it.
type Channel struct {
	ExternalID string
	Slug       string // the source's own, a hint
	Name       string
	Type       string // radio or television
	Region     string
	Country    string
	Language   string
	Timezone   string
	Website    string
	LogoURL    string
}

// RegionLister lists the regions a source covers.
type RegionLister interface{ Regions() []Region }

// ChannelLister finds the channels of regions.
type ChannelLister interface {
	Channels(ctx context.Context, regions []string) ([]Channel, error)
}

// Kinds of items on the radio.
const (
	KindMusic   = "music"
	KindSegment = "segment"
)

// RadioProgram is a show on the radio, as the station announces it.
type RadioProgram struct {
	Name, Presenter, ExternalID, URL string
	Weekdays                         []int  // 1 is Monday
	Starts, Ends                     string // local HH:MM
}

// Track is what a radio station says is on air.
type Track struct {
	// UID identifies this playing of the track. Empty: the source has none.
	UID           string
	Artist, Title string
	Kind          string
	RawDate       string     // the source's own words for the start
	StartAt       *time.Time // nil: not given, or not plausible
	Program       *RadioProgram
	FetchMode     string
}

// TrackSource reports the current track.
type TrackSource interface {
	CurrentTrack(ctx context.Context, channelID string, at time.Time) (Track, error)
}

// Categories of television programmes.
const (
	Movie         = "movie"
	Series        = "series"
	News          = "news"
	Sports        = "sports"
	Documentary   = "documentary"
	Entertainment = "entertainment"
	Music         = "music"
	Children      = "children"
	OffAir        = "off_air"
	Unknown       = "unknown"
)

// Categories lists them all.
func Categories() []string {
	return []string{Movie, Series, News, Sports, Documentary, Entertainment, Music, Children, OffAir, Unknown}
}

// Airing is an entry of a television schedule. Everything after Description
// is what could be read from the source's text; empty means it did not say.
type Airing struct {
	Start, End  time.Time
	Title       string // exactly as published
	Description string
	URL         string
	// ExternalKind (movie or series) and ExternalID name the source's own
	// entry for the film or series.
	ExternalKind, ExternalID string

	Name                   string // Title without notes such as "(subtitled)"
	Category, Genre        string
	Year                   int
	Countries              []string
	Season, Episode        *int
	Directors, Actors      []string
	AgeRating              string
	Live, Repeat, Premiere bool
}

// Day is a published schedule of one channel for one day.
type Day struct {
	ChannelID string
	Airings   []Airing
}

// ScheduleSource gives schedules by day.
type ScheduleSource interface {
	// Schedule returns the day of several channels of one region. A channel
	// without a published schedule is left out.
	Schedule(ctx context.Context, region string, day string, channelIDs []string) ([]Day, error)
	// Zone is where the source's days begin and end: a day has the airings
	// that start in it. Window is how many days before and after today have a
	// schedule.
	Zone() *time.Location
	Window() (past, future int)
	// BatchSize is how many channels one request may name.
	BatchSize() int
}

// Details is what a source knows about a film or series.
type Details struct {
	Title    string // usually the original one
	Year     int
	Genres   []string
	Overview string
}

// DetailSource looks up the source's entry of a film or series.
type DetailSource interface {
	Details(ctx context.Context, kind, id string) (Details, error)
}

// Errors of providers. An Error wraps one of these.
var (
	ErrAuth        = errors.New("the credentials are missing or were refused")
	ErrRateLimited = errors.New("the provider limits requests")
	ErrNotFound    = errors.New("the provider has nothing there")
	ErrInvalid     = errors.New("the answer cannot be used")
	ErrUnavailable = errors.New("the provider cannot be reached")
	// ErrNoCapability: this configuration does not offer it.
	ErrNoCapability = errors.New("the provider does not offer this")
)

// Error is a failed request. Its text is safe to show.
type Error struct {
	Kind       error
	Detail     string
	RetryAfter time.Duration
}

func (e *Error) Error() string {
	if e.Detail == "" {
		return e.Kind.Error()
	}
	return e.Kind.Error() + ": " + e.Detail
}

func (e *Error) Unwrap() error { return e.Kind }

// Errorf makes an Error.
func Errorf(kind error, format string, args ...any) *Error {
	return &Error{Kind: kind, Detail: fmt.Sprintf(format, args...)}
}

// RetryAfter is how long err asks to wait, or 0.
func RetryAfter(err error) time.Duration {
	var e *Error
	if errors.As(err, &e) {
		return e.RetryAfter
	}
	return 0
}

// FromStatus is the error of an HTTP answer, or nil for a 2xx.
func FromStatus(status int, header http.Header, now time.Time) error {
	if status >= 200 && status < 300 {
		return nil
	}
	e := &Error{Kind: ErrUnavailable, Detail: fmt.Sprintf("it answered %d", status), RetryAfter: parseRetryAfter(header.Get("Retry-After"), now)}
	switch status {
	case http.StatusUnauthorized, http.StatusForbidden:
		e.Kind = ErrAuth
	case http.StatusTooManyRequests:
		e.Kind = ErrRateLimited
	case http.StatusNotFound, http.StatusGone:
		e.Kind = ErrNotFound
	case http.StatusBadRequest, http.StatusUnprocessableEntity:
		e.Kind = ErrInvalid
	}
	return e
}

// maxRetryAfter bounds what a provider can ask for.
const maxRetryAfter = 6 * time.Hour

func parseRetryAfter(v string, now time.Time) time.Duration {
	if v == "" {
		return 0
	}
	if s, err := time.ParseDuration(v + "s"); err == nil && s > 0 {
		return min(s, maxRetryAfter)
	}
	if t, err := http.ParseTime(v); err == nil && t.After(now) {
		return min(t.Sub(now), maxRetryAfter)
	}
	return 0
}
