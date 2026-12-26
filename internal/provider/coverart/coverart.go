// Package coverart finds album covers in the Cover Art Archive.
//
// API: https://musicbrainz.org/doc/Cover_Art_Archive/API
package coverart

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/netpolicy"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is the archive's own API.
	DefaultEndpoint = "https://coverartarchive.org"
	// Host serves the pictures; it forwards to archive.org.
	Host    = "coverartarchive.org"
	timeout = 20 * time.Second
)

var mbid = regexp.MustCompile(`^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// Client is a client of the archive.
type Client struct {
	base   string
	client *http.Client
}

// New returns a client.
func New(c provider.Config) (*Client, error) {
	base := strings.TrimRight(metadata.First(c.Endpoint, DefaultEndpoint), "/")
	p, _, err := netpolicy.TrustedEndpoint(base)
	if err != nil {
		return nil, provider.Errorf(provider.ErrInvalid, "the endpoint is not a usable address")
	}
	return &Client{base: base, client: p.Client(timeout)}, nil
}

// Capabilities implements provider.Provider.
func (*Client) Capabilities() []provider.Capability { return []provider.Capability{metadata.Artwork} }

// Validate implements provider.Provider: it asks for a cover that exists.
func (c *Client) Validate(ctx context.Context) error {
	_, err := c.Cover(ctx, "f5093c06-23e3-404f-aeaa-40f72885ee3a") // The Dark Side of the Moon
	if errors.Is(err, provider.ErrNotFound) {
		return provider.Errorf(provider.ErrInvalid, "this is not the Cover Art Archive")
	}
	return err
}

// Cover implements metadata.CoverSource. The archive forwards to the picture
// when there is one, so asking where it would forward to is enough.
func (c *Client) Cover(ctx context.Context, releaseGroup string) (string, error) {
	if !mbid.MatchString(releaseGroup) {
		return "", provider.Errorf(provider.ErrInvalid, "%q is not a release group", releaseGroup)
	}
	address := c.base + "/release-group/" + url.PathEscape(releaseGroup) + "/front-250"
	req, err := http.NewRequestWithContext(ctx, http.MethodHead, address, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", provider.UserAgent())
	res, err := c.client.Do(req)
	if err != nil {
		return "", provider.NetError(ctx, err)
	}
	_ = res.Body.Close()
	if res.StatusCode == http.StatusTemporaryRedirect || res.StatusCode == http.StatusFound || res.StatusCode == http.StatusOK {
		return address, nil
	}
	return "", provider.FromStatus(res.StatusCode, res.Header, time.Now())
}
