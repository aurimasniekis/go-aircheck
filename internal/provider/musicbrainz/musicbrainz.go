// Package musicbrainz reads recordings and artists from MusicBrainz.
//
// API: https://musicbrainz.org/doc/MusicBrainz_API
package musicbrainz

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is MusicBrainz' own API.
	DefaultEndpoint = "https://musicbrainz.org/ws/2"
	// MusicBrainz asks for at most one request a second.
	perSecond, burst = 0.9, 1
	limit            = "15"
	tries            = 5
)

// Client is a MusicBrainz client.
type Client struct{ api *metadata.API }

// New returns a client.
func New(c provider.Config) (*Client, error) {
	api, err := metadata.NewAPI(metadata.First(c.Endpoint, DefaultEndpoint), perSecond, burst)
	if err != nil {
		return nil, err
	}
	return &Client{api}, nil
}

// Capabilities implements provider.Provider.
func (*Client) Capabilities() []provider.Capability {
	return []provider.Capability{metadata.Artists, metadata.Recordings}
}

// Validate implements provider.Provider.
func (c *Client) Validate(ctx context.Context) error {
	list, err := c.SearchArtists(ctx, "Queen")
	if err == nil && len(list) == 0 {
		return provider.Errorf(provider.ErrInvalid, "this is not MusicBrainz")
	}
	return err
}

// quote makes text a phrase of the search syntax.
func quote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

// search asks again a few times while MusicBrainz is busy. It refuses many
// searches when all its users together ask too much, and wants the next try a
// second later, which the limit of the API sees to.
func (c *Client) search(ctx context.Context, what, query string, out any) (err error) {
	for range tries {
		err = c.api.Do(ctx, http.MethodGet, "/"+what, url.Values{"query": {query}, "fmt": {"json"}, "limit": {limit}}, nil, out, nil)
		if wait := provider.RetryAfter(err); !errors.Is(err, provider.ErrUnavailable) || wait <= 0 || wait > 2*time.Second {
			return err
		}
	}
	return err
}

type release struct {
	Status string `json:"status"`
	Date   string `json:"date"`
	Group  struct {
		ID        string   `json:"id"`
		Title     string   `json:"title"`
		Primary   string   `json:"primary-type"`
		Secondary []string `json:"secondary-types"`
	} `json:"release-group"`
}

// better prefers official albums and singles over compilations, then the
// earliest.
func (r release) better(o release) bool {
	rank := func(x release) (n int) {
		if x.Status != "Official" {
			n += 4
		}
		if len(x.Group.Secondary) > 0 {
			n += 2
		}
		if x.Date == "" {
			n++
		}
		return n
	}
	if a, b := rank(r), rank(o); a != b {
		return a < b
	}
	return r.Date < o.Date
}

// SearchRecordings implements metadata.MusicSource.
func (c *Client) SearchRecordings(ctx context.Context, artist, title string) ([]metadata.Recording, error) {
	var out struct {
		Recordings []struct {
			ID      string   `json:"id"`
			Score   int      `json:"score"`
			Title   string   `json:"title"`
			Length  int      `json:"length"`
			ISRCs   []string `json:"isrcs"`
			First   string   `json:"first-release-date"`
			Credits []struct {
				Name   string `json:"name"`
				Join   string `json:"joinphrase"`
				Artist struct {
					ID   string `json:"id"`
					Name string `json:"name"`
				} `json:"artist"`
			} `json:"artist-credit"`
			Releases []release `json:"releases"`
		} `json:"recordings"`
	}
	if err := c.search(ctx, "recording", "recording:"+quote(title)+" AND artist:"+quote(artist), &out); err != nil {
		return nil, err
	}
	list := make([]metadata.Recording, 0, len(out.Recordings))
	for _, r := range out.Recordings {
		m := metadata.Recording{ID: r.ID, Title: r.Title, Length: r.Length, ReleasedOn: r.First, Score: r.Score}
		for i, a := range r.Credits {
			m.Artist += a.Name + a.Join
			if i == 0 {
				m.ArtistID, m.ArtistName = a.Artist.ID, a.Artist.Name
			}
		}
		if len(r.ISRCs) > 0 {
			m.ISRC = r.ISRCs[0]
		}
		var best *release
		for i := range r.Releases {
			if x := &r.Releases[i]; x.Group.ID != "" && (best == nil || x.better(*best)) {
				best = x
			}
		}
		if best != nil {
			m.Album, m.AlbumID, m.AlbumType = best.Group.Title, best.Group.ID, best.Group.Primary
			m.ReleasedOn = metadata.First(m.ReleasedOn, best.Date)
		}
		list = append(list, m)
	}
	return list, nil
}

// SearchArtists implements metadata.MusicSource.
func (c *Client) SearchArtists(ctx context.Context, name string) ([]metadata.Artist, error) {
	var out struct {
		Artists []struct {
			ID      string `json:"id"`
			Score   int    `json:"score"`
			Name    string `json:"name"`
			Country string `json:"country"`
			Note    string `json:"disambiguation"`
			Aliases []struct {
				Name string `json:"name"`
			} `json:"aliases"`
		} `json:"artists"`
	}
	if err := c.search(ctx, "artist", "artist:"+quote(name)+" OR alias:"+quote(name), &out); err != nil {
		return nil, err
	}
	list := make([]metadata.Artist, 0, len(out.Artists))
	for _, a := range out.Artists {
		m := metadata.Artist{ID: a.ID, Name: a.Name, Country: a.Country, Note: a.Note, Score: a.Score}
		for _, x := range a.Aliases {
			m.Aliases = append(m.Aliases, x.Name)
		}
		list = append(list, m)
	}
	return list, nil
}
