// Package metadata defines what sources of metadata know about films, series,
// people and recordings. Numbers belong to a namespace: TMDB's film 603,
// TMDB's series 603 and TVDB's series 603 are three things.
package metadata

import (
	"context"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// Capabilities of metadata providers.
const (
	Movies     provider.Capability = "movies"
	Series     provider.Capability = "series"
	Anime      provider.Capability = "anime"
	People     provider.Capability = "people"
	Ratings    provider.Capability = "ratings"
	Artists    provider.Capability = "artists"
	Recordings provider.Capability = "recordings"
	Artwork    provider.Capability = "artwork"
)

// Kinds of media.
const (
	Movie = "movie"
	Show  = "series"
)

// Namespaces of external IDs.
const (
	TMDB        = "tmdb"
	TVDB        = "tvdb"
	IMDB        = "imdb"
	MusicBrainz = "musicbrainz"
)

// Query is a search for a film or series.
type Query struct {
	Kind     string
	Title    string
	Year     int    // 0: not known
	Language string // such as lt-LT
}

// Candidate is a search result.
type Candidate struct {
	Kind          string
	ID            string
	Title         string // in the language asked for, if there is one
	OriginalTitle string
	Titles        []string // other known titles
	Year          int
	Overview      string
	PosterURL     string
	Popularity    float64
}

// Title is a name in a language.
type Title struct {
	Language string // ISO 639-1, or empty
	Text     string
	Kind     string // original, translation or alternative
}

// ID is an identifier in a namespace.
type ID struct{ Namespace, Entity, Value string }

// Rating is a score of a source. A source without votes for it has none.
type Rating struct {
	Source       string
	Value, Scale float64
	Votes        *int
}

// Credit is a person's part in a film or series.
type Credit struct {
	PersonID  string // in the provider's namespace
	Name      string
	ImageURL  string
	Role      string // actor, director, writer, creator or producer
	Character string
	Position  int
}

// Season of a series.
type Season struct {
	Number    int
	Name      string
	Overview  string
	PosterURL string
	AirDate   string
	Episodes  int
}

// Episode of a series.
type Episode struct {
	ID             string
	Season, Number int
	Absolute       *int
	Title          string
	Overview       string
	AirDate        string
	Runtime        int
	ImageURL       string
}

// Details is a film or series.
type Details struct {
	Kind, ID               string
	Title, OriginalTitle   string
	OriginalLanguage       string
	Year                   int
	ReleasedOn             string
	Overview, Tagline      string
	Runtime                int
	Status, Certification  string
	Anime                  bool
	Genres, Keywords       []string
	Countries, Companies   []string
	PosterURL, BackdropURL string
	Titles                 []Title
	IDs                    []ID // the provider's own first
	Ratings                []Rating
	Credits                []Credit
	Seasons                []Season
}

// VideoSource knows films and series.
type VideoSource interface {
	Search(ctx context.Context, q Query) ([]Candidate, error)
	// Details prefers texts in the first language, then the next ones.
	Details(ctx context.Context, kind, id string, languages []string) (Details, error)
	Episodes(ctx context.Context, seriesID string, season int, languages []string) ([]Episode, error)
}

// Recording is a recorded song.
type Recording struct {
	ID         string
	Title      string
	Artist     string // as credited
	ArtistID   string // the first one's
	ArtistName string
	Length     int // ms, 0: not known
	ISRC       string
	Album      string
	AlbumID    string // release group
	AlbumType  string
	ReleasedOn string
	Score      int // 0 to 100, how well the text fits
}

// Artist is a person or group that makes music.
type Artist struct {
	ID, Name, Country, Note string
	Aliases                 []string
	Score                   int
}

// MusicSource knows recordings and artists.
type MusicSource interface {
	SearchRecordings(ctx context.Context, artist, title string) ([]Recording, error)
	SearchArtists(ctx context.Context, name string) ([]Artist, error)
}

// CoverSource finds the cover of an album by its MusicBrainz release group.
type CoverSource interface {
	// Cover returns its address, or provider.ErrNotFound.
	Cover(ctx context.Context, releaseGroup string) (string, error)
}
