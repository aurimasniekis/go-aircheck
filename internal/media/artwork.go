package media

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	"golang.org/x/sync/singleflight"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/netpolicy"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/provider/coverart"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tmdb"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tvdb"
)

const (
	maxPicture   = 5 << 20
	maxHops      = 4
	pictureStays = 30 * 24 * time.Hour
	pictureFile  = ".img"
)

// artwork keeps copies of pictures, so that browsers tell no picture host
// who watches what. It gets nothing but the pictures of known hosts.
type artwork struct {
	dir    string
	client *http.Client
	group  singleflight.Group
	allow  func(*url.URL) bool // replaced in tests
}

func newArtwork(dir string) *artwork {
	return &artwork{dir: dir, client: (&netpolicy.Policy{}).Client(20 * time.Second), allow: allowed}
}

func allowed(u *url.URL) bool {
	return u.Scheme == "https" && u.Port() == "" && u.User == nil && slices.Contains([]string{tmdb.ImageHost, tvdb.ImageHost, coverart.Host}, u.Host)
}

func allowedText(raw string) bool {
	u, err := url.Parse(raw)
	return err == nil && allowed(u)
}

// forwarded are the hosts the Cover Art Archive sends to.
func forwarded(u *url.URL) bool {
	return u.Scheme == "https" && u.Port() == "" && u.User == nil && (u.Host == "archive.org" || strings.HasSuffix(u.Host, ".archive.org"))
}

// Get returns a picture and its type.
func (a *artwork) Get(ctx context.Context, raw string) ([]byte, string, error) {
	u, err := url.Parse(raw)
	if err != nil || !a.allow(u) {
		return nil, "", apperr.New(apperr.CodeInvalid, "only pictures of the metadata providers can be shown")
	}
	sum := sha256.Sum256([]byte(u.String()))
	path := filepath.Join(a.dir, hex.EncodeToString(sum[:])+pictureFile)
	if info, err := os.Stat(path); err == nil && time.Since(info.ModTime()) < pictureStays {
		if b, err := os.ReadFile(path); err == nil && len(b) > 0 {
			return b, http.DetectContentType(b), nil
		}
	}
	v, err, _ := a.group.Do(path, func() (any, error) {
		b, err := a.fetch(context.WithoutCancel(ctx), u)
		if err != nil {
			return nil, err
		}
		return b, a.store(path, b)
	})
	if errors.Is(err, provider.ErrNotFound) {
		return nil, "", apperr.New(apperr.CodeNotFound, "the picture is gone")
	}
	if err != nil {
		return nil, "", apperr.New(apperr.CodeUnavailable, "the picture could not be fetched")
	}
	b := v.([]byte) //nolint:forcetypeassert // from the function above
	return b, http.DetectContentType(b), nil
}

func (a *artwork) store(path string, b []byte) error {
	if err := os.MkdirAll(a.dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(a.dir, "new-*")
	if err != nil {
		return err
	}
	_, err = f.Write(b)
	if err = errors.Join(err, f.Close()); err == nil {
		err = os.Rename(f.Name(), path)
	}
	if err != nil {
		_ = os.Remove(f.Name())
	}
	return err
}

func (a *artwork) fetch(ctx context.Context, u *url.URL) ([]byte, error) {
	for range maxHops {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
		if err != nil {
			return nil, err
		}
		req.Header.Set("User-Agent", provider.UserAgent())
		res, err := a.client.Do(req)
		if err != nil {
			return nil, provider.NetError(ctx, err)
		}
		if res.StatusCode >= 300 && res.StatusCode < 400 {
			_ = res.Body.Close()
			next, err := u.Parse(res.Header.Get("Location"))
			if err != nil || !a.allow(next) && !forwarded(next) {
				return nil, provider.Errorf(provider.ErrInvalid, "it forwards to another host")
			}
			u = next
			continue
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, maxPicture+1))
		_ = res.Body.Close()
		if e := provider.FromStatus(res.StatusCode, res.Header, time.Now()); e != nil {
			return nil, e
		}
		if err != nil {
			return nil, provider.NetError(ctx, err)
		}
		// By content, whatever the server calls it. No SVG: it can run scripts.
		if t := http.DetectContentType(b); len(b) > maxPicture || !slices.Contains([]string{"image/jpeg", "image/png", "image/webp", "image/gif"}, t) {
			return nil, provider.Errorf(provider.ErrInvalid, "it is not a picture")
		}
		return b, nil
	}
	return nil, provider.Errorf(provider.ErrInvalid, "it forwards too often")
}
