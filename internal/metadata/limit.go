package metadata

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"golang.org/x/time/rate"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	timeout = 20 * time.Second
	maxBody = 8 << 20
)

// API gets JSON from one provider, no faster than it allows.
type API struct {
	base    string
	client  *provider.Client
	limiter *rate.Limiter
}

// NewAPI returns the API at endpoint.
func NewAPI(endpoint string, perSecond float64, burst int) (*API, error) {
	c, err := provider.NewClient(endpoint, timeout, maxBody)
	if err != nil {
		return nil, err
	}
	return &API{strings.TrimRight(endpoint, "/"), c, rate.NewLimiter(rate.Limit(perSecond), burst)}, nil
}

// Do sends a request and decodes the answer into out. change, when set, can
// add headers.
func (a *API) Do(ctx context.Context, method, path string, query url.Values, body, out any, change func(*http.Request)) error {
	if err := a.limiter.Wait(ctx); err != nil {
		return provider.NetError(ctx, err)
	}
	address := a.base + path
	if len(query) > 0 {
		address += "?" + query.Encode()
	}
	var reader *strings.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = strings.NewReader(string(b))
	} else {
		reader = strings.NewReader("")
	}
	req, err := http.NewRequestWithContext(ctx, method, address, reader)
	if err != nil {
		return provider.Errorf(provider.ErrInvalid, "the endpoint is not a usable address")
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if change != nil {
		change(req)
	}
	b, err := a.client.Do(ctx, req)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(b, out); err != nil {
		return provider.Errorf(provider.ErrInvalid, "it is not the JSON that was expected")
	}
	return nil
}

// Year reads the year of a date such as 1999-03-31, or 0.
func Year(date string) int {
	if len(date) < 4 {
		return 0
	}
	y, err := strconv.Atoi(date[:4])
	if err != nil || y < 1870 || y > 2200 {
		return 0
	}
	return y
}

// Language is the ISO 639-1 part of a tag such as lt-LT.
func Language(tag string) string {
	l, _, _ := strings.Cut(tag, "-")
	return strings.ToLower(l)
}

// Region is the country of a tag such as lt-LT, or empty.
func Region(tag string) string {
	_, r, _ := strings.Cut(tag, "-")
	return strings.ToUpper(r)
}

// First returns the first text that is not empty.
func First(texts ...string) string {
	for _, t := range texts {
		if t = strings.TrimSpace(t); t != "" {
			return t
		}
	}
	return ""
}
