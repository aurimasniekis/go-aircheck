package media

import (
	"context"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
)

const gif = "GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"

func TestArtworkRefuses(t *testing.T) {
	a := newArtwork(t.TempDir())
	for _, u := range []string{"http://image.tmdb.org/x.jpg", "https://image.tmdb.org.example.com/x.jpg", "https://user@image.tmdb.org/x.jpg", "https://image.tmdb.org:8443/x.jpg", "https://127.0.0.1/x", "file:///etc/passwd", "https://archive.org/x.jpg", ""} {
		if _, _, err := a.Get(t.Context(), u); err == nil {
			t.Errorf("%q was fetched", u)
		}
	}
}

func TestArtwork(t *testing.T) {
	hits := 0
	mux := http.NewServeMux()
	mux.HandleFunc("/ok", func(w http.ResponseWriter, _ *http.Request) { hits++; _, _ = w.Write([]byte(gif)) })
	mux.HandleFunc("/html", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "image/png")
		_, _ = w.Write([]byte("<html><script>1</script>"))
	})
	mux.HandleFunc("/svg", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(`<svg xmlns="http://www.w3.org/2000/svg"/>`))
	})
	mux.HandleFunc("/away", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://169.254.169.254/latest", http.StatusFound)
	})
	mux.HandleFunc("/big", func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(gif + strings.Repeat("x", maxPicture)))
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()
	a := newArtwork(t.TempDir())
	a.client = srv.Client()
	a.client.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }
	a.allow = func(u *url.URL) bool { return "http://"+u.Host == srv.URL }
	for range 3 {
		if _, kind, err := a.Get(context.Background(), srv.URL+"/ok"); err != nil || kind != "image/gif" {
			t.Fatal(kind, err)
		}
	}
	if hits != 1 {
		t.Errorf("fetched %d times", hits)
	}
	for _, p := range []string{"/html", "/svg", "/away", "/big", "/none"} {
		if _, _, err := a.Get(context.Background(), srv.URL+p); err == nil {
			t.Errorf("%s was served", p)
		}
	}
}
