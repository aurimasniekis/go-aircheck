package provider

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/url"
	"time"

	"github.com/aurimasniekis/go-x/netpolicy"

	"github.com/aurimasniekis/go-aircheck/internal/config"
)

// UserAgent is sent to every provider. It names the software, never whoever
// runs it.
func UserAgent() string { return config.Title + "/1.0 (+https://github.com/aurimasniekis/go-aircheck)" }

// Endpoint checks an address an administrator configured and returns the
// policy to reach it with. Public addresses need https; the machine's own and
// private ones are allowed only when they are the configured host.
func Endpoint(raw string) (netpolicy.Policy, error) {
	p, _, err := netpolicy.TrustedEndpoint(raw)
	if err != nil {
		return p, Errorf(ErrInvalid, "the endpoint is not a usable address")
	}
	return p, nil
}

// Client gets documents from one provider.
type Client struct {
	http *http.Client
	max  int64
}

// NewClient returns a client for the configured endpoint. Bodies longer than
// maxBody bytes are refused.
func NewClient(endpoint string, timeout time.Duration, maxBody int64) (*Client, error) {
	p, err := Endpoint(endpoint)
	if err != nil {
		return nil, err
	}
	return &Client{http: p.Client(timeout), max: maxBody}, nil
}

// Do sends req and returns the body of a 2xx answer.
func (c *Client) Do(ctx context.Context, req *http.Request) ([]byte, error) {
	req = req.WithContext(ctx)
	req.Header.Set("User-Agent", UserAgent())
	res, err := c.http.Do(req) //nolint:gosec // the client refuses private addresses
	if err != nil {
		return nil, NetError(ctx, err)
	}
	defer func() { _ = res.Body.Close() }()
	if err := FromStatus(res.StatusCode, res.Header, time.Now()); err != nil {
		return nil, err
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, c.max+1))
	if err != nil {
		return nil, NetError(ctx, err)
	}
	if int64(len(body)) > c.max {
		return nil, Errorf(ErrInvalid, "the answer is longer than %d bytes", c.max)
	}
	return body, nil
}

// NetError hides the address in a network error: it can hold a key.
func NetError(ctx context.Context, err error) error {
	if ctx.Err() != nil && errors.Is(ctx.Err(), context.Canceled) {
		return ctx.Err()
	}
	var ue *url.Error
	switch {
	case errors.As(err, &ue) && ue.Timeout(), errors.Is(err, context.DeadlineExceeded):
		return Errorf(ErrUnavailable, "it took too long to answer")
	case errors.Is(err, netpolicy.ErrBlockedAddress):
		return Errorf(ErrInvalid, "the address is not one the server may reach")
	case errors.As(err, &ue):
		return Errorf(ErrUnavailable, "%v", ue.Err)
	}
	return Errorf(ErrUnavailable, "%v", err)
}
