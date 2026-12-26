package pwr

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// The shape of a real answer, with made-up contact data.
const live = `{"uid":"3143894","artistName":"","songTitle":"Jovani@club-1 ","song":" - Jovani@club-1 ","date":"2026-12-26 21:00:06",
"dj":{"djid":"28","djname":"Jovani","djemail":"someone@example.com","link":"\/laidos\/jovaniclub","programid":"45","program":"Jovani@Club",
"weekday1":"0","weekday2":"0","weekday3":"0","weekday4":"0","weekday5":"0","weekday6":"1","weekday7":"0","timeon":"21:00:00","timeoff":"22:00:00"}}`

const music = `{"uid":3086824,"artistName":"David Guetta & Anne-Marie  & Coi Leray","songTitle":"Baby Don't Hurt Me","date":"2026-10-17 19:04:04","dj":{"djname":"POWER MUZIKA","program":"POWER MUZIKA"}}`

func vilnius(t *testing.T) *time.Location {
	t.Helper()
	loc, err := time.LoadLocation(Zone)
	if err != nil {
		t.Fatal(err)
	}
	return loc
}

func TestParse(t *testing.T) {
	loc := vilnius(t)
	got, err := Parse([]byte(live), loc, time.Date(2026, 12, 26, 19, 2, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != provider.KindSegment || got.UID != "3143894" || got.Title != "Jovani@club-1" || !got.StartAt.Equal(time.Date(2026, 12, 26, 19, 0, 6, 0, time.UTC)) {
		t.Errorf("segment = %+v", got)
	}
	want := &provider.RadioProgram{Name: "Jovani@Club", Presenter: "Jovani", ExternalID: "45", URL: site + "/laidos/jovaniclub", Weekdays: []int{6}, Starts: "21:00", Ends: "22:00"}
	if !reflect.DeepEqual(got.Program, want) {
		t.Errorf("program = %+v", got.Program)
	}
	got, err = Parse([]byte(music), loc, time.Date(2026, 10, 17, 16, 5, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if got.Kind != provider.KindMusic || got.UID != "3086824" || got.Artist != "David Guetta & Anne-Marie & Coi Leray" {
		t.Errorf("music = %+v", got)
	}
	if got.Program == nil || got.Program.Presenter != "" {
		t.Errorf("a show named like its presenter has none: %+v", got.Program)
	}
}

func TestParseRefuses(t *testing.T) {
	for name, body := range map[string]string{
		"empty": " ", "html": "<html>", "array": "[]", "no title": `{"uid":"1"}`, "broken": `{"uid":`, "uid object": `{"uid":{},"songTitle":"x"}`,
		"long": `{"songTitle":"` + strings.Repeat("a", 600) + `"}`, "not utf-8": "{\"songTitle\":\"\xff\"}",
	} {
		if _, err := Parse([]byte(body), time.UTC, time.Now()); !errors.Is(err, provider.ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestStartWhenClocksGoBack(t *testing.T) {
	loc := vilnius(t)
	// 03:30 happens at 00:30 and 01:30 UTC on 2026-10-25.
	for _, at := range []time.Time{time.Date(2026, 10, 25, 0, 31, 0, 0, time.UTC), time.Date(2026, 10, 25, 1, 31, 0, 0, time.UTC)} {
		if got := parseStart("2026-10-25 03:30:00", loc, at); got == nil || !got.Equal(at.Add(-time.Minute)) {
			t.Errorf("seen at %v: %v", at, got)
		}
	}
	if got := parseStart("2026-10-24 03:30:00", loc, time.Date(2026, 10, 25, 1, 31, 0, 0, time.UTC)); got != nil {
		t.Errorf("a day old start was believed: %v", got)
	}
}

func TestErrors(t *testing.T) {
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if ua := r.Header.Get("User-Agent"); !strings.HasPrefix(ua, "Aircheck/") {
			t.Errorf("user agent %q", ua)
		}
		w.Header().Set("Retry-After", "120")
		w.WriteHeader(status)
		_, _ = w.Write([]byte(music))
	}))
	defer srv.Close()
	p, err := New(provider.Config{Endpoint: srv.URL})
	if err != nil {
		t.Fatal(err)
	}
	if err := p.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	status = http.StatusTooManyRequests
	if err := p.Validate(t.Context()); !errors.Is(err, provider.ErrRateLimited) || provider.RetryAfter(err) != 2*time.Minute {
		t.Errorf("429: %v", err)
	}
	status = http.StatusBadGateway
	if err := p.Validate(t.Context()); !errors.Is(err, provider.ErrUnavailable) {
		t.Errorf("502: %v", err)
	}
}
