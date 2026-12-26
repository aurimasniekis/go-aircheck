package tv24

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"testing"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

func n(i int) *int { return &i }

func TestDescribe(t *testing.T) {
	type want struct {
		name, category string
		year           int
		season, ep     *int
		age            string
		directors      []string
		actors         []string
		countries      []string
	}
	none := []string{}
	for _, tt := range []struct {
		title, text, kind string
		want              want
	}{
		{"Gyvenimas yra nuostabus", "Fantastinė drama. 1946 m. Rež. Frank Capra. Vaid. James Stewart, Donna Reed. JAV.", "",
			want{"Gyvenimas yra nuostabus", "movie", 1946, nil, nil, "", []string{"Frank Capra"}, []string{"James Stewart", "Donna Reed"}, []string{"US"}}},
		{"Linksmų Kalėdų", "Drama. 2005 m. Rež. Christian Carion. Vaid. Diane Kruger. Prancūzija, Vokietija. N-14.", "",
			want{"Linksmų Kalėdų", "movie", 2005, nil, nil, "N-14", []string{"Christian Carion"}, []string{"Diane Kruger"}, []string{"FR", "DE"}}},
		{"Hanibalas", "Psichologinis draminis serialas. 2015 m. JAV. S. 3/4 s.", "", want{"Hanibalas", "series", 2015, n(3), n(4), "", none, none, []string{"US"}}},
		{"Pragaro virtuvės gauja", "Kriminalinis draminis serialas. 2026 m. JAV. N-14. 7 s.", "", want{"Pragaro virtuvės gauja", "series", 2026, nil, n(7), "N-14", none, none, []string{"US"}}},
		{"Pasakojimai iš Japonijos", "Dokumentinis serialas. Japonija. 2020-2021 m. 8 d. Saugokime jūras!", "", want{"Pasakojimai iš Japonijos", "documentary", 2020, nil, n(8), "", none, none, []string{"JP"}}},
		{"Amžinai jaunas radijas", "Dokumentinis filmas. 2026 m. Rež. Audrius Juzėnas. Lietuva.", "", want{"Amžinai jaunas radijas", "documentary", 2026, nil, nil, "", []string{"Audrius Juzėnas"}, none, []string{"LT"}}},
		{"Kakava (141)", "Įtraukianti šeimos intrigų saga.", "series", want{"Kakava", "series", 0, nil, n(141), "", none, none, none}},
		{"Stilius (su vertimu į gestų k.)", "Gyvenimo būdo žurnalas. Ved. Violeta Baublienė.", "series", want{"Stilius", "entertainment", 0, nil, nil, "", none, none, none}},
		{"Žinios. Sportas. Orai", " ", "series", want{"Žinios. Sportas. Orai", "news", 0, nil, nil, "", none, none, none}},
		{"Lietuvos Respublikos himnas", " ", "", want{"Lietuvos Respublikos himnas", "off_air", 0, nil, nil, "", none, none, none}},
		{"Programos pabaiga", "", "series", want{"Programos pabaiga", "off_air", 0, nil, nil, "", none, none, none}},
		{"KINO POPIETĖ Mažas didelis stebuklas", "Vaidybinis filmas. 2021 m. Rež. Justinas Krisiūnas. Lietuva.", "", want{"Mažas didelis stebuklas", "movie", 2021, nil, nil, "", []string{"Justinas Krisiūnas"}, none, []string{"LT"}}},
		{"K-Pax", "Vaimuhaiglasse tuleb patsient, kes väidab, et on tulnukas. 2001", "", want{"K-Pax", "unknown", 2001, nil, nil, "", none, none, none}},
		{"Emī un Rū. 1. sezona *", "", "", want{"Emī un Rū", "series", 0, n(1), nil, "", none, none, none}},
		{"Ledus sirds 2", "Anna, Elza un Olafs.", "movie", want{"Ledus sirds 2", "movie", 0, nil, nil, "", none, none, none}},
		{"Kaimynai. Nauja drama", "", "", want{"Kaimynai. Nauja drama", "unknown", 0, nil, nil, "", none, none, none}},
		{"Orwell (1984)", "", "", want{"Orwell (1984)", "unknown", 0, nil, nil, "", none, none, none}},
	} {
		a := provider.Airing{Title: tt.title, Description: tt.text, ExternalKind: tt.kind}
		describe(&a)
		got := want{a.Name, a.Category, a.Year, a.Season, a.Episode, a.AgeRating, a.Directors, a.Actors, a.Countries}
		if !reflect.DeepEqual(got, tt.want) {
			t.Errorf("%s\n got %+v\nwant %+v", tt.title, got, tt.want)
		}
	}
}

type scheduleArgs struct {
	Region   string   `json:"region"`
	Date     string   `json:"date"`
	Channels []string `json:"channels"`
}

// upstream is a server with the shape of TV24's.
func upstream(t *testing.T, key string) string {
	t.Helper()
	s := mcp.NewServer(&mcp.Implementation{Name: "tv24", Version: "1"}, nil)
	text := func(body string) (*mcp.CallToolResult, any, error) {
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: body}}}, nil, nil
	}
	mcp.AddTool(s, &mcp.Tool{Name: "channels"}, func(context.Context, *mcp.CallToolRequest, struct {
		Region string `json:"region"`
	}) (*mcp.CallToolResult, any, error) {
		return text(`{"region":"LT","channels":[{"id":"c1","name":"LRT","slug":"lrt"},{"id":"c1","name":"LRT again","slug":"x"},{"id":"","name":"broken"}]}`)
	})
	mcp.AddTool(s, &mcp.Tool{Name: "sections"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return text(`{}`)
	})
	mcp.AddTool(s, &mcp.Tool{Name: "schedule_day"}, func(_ context.Context, _ *mcp.CallToolRequest, in scheduleArgs) (*mcp.CallToolResult, any, error) {
		if in.Date == "2027-01-30" {
			return nil, nil, errors.New("No schedule published for this date (window is about a week ahead).")
		}
		return text(`{"channels":[{"channel":"LRT","channel_id":"c1","programmes":[
			{"title":"B","start":"2026-12-26T01:50:00+00:00","end":"2026-12-26T02:50:00+00:00"},
			{"title":"A","start":"2026-12-26T00:00:00+00:00","end":"2026-12-26T01:50:00+00:00","movie_url":"https://tv.ee/movies/m-1"},
			{"title":"Backwards","start":"2026-12-26T05:00:00+00:00","end":"2026-12-26T04:00:00+00:00"},
			{"title":"No time","start":"soon","end":"later"}]},
			{"channel":"Other","channel_id":"not-asked","programmes":[{"title":"X","start":"2026-12-26T00:00:00+00:00","end":"2026-12-26T01:00:00+00:00"}]}]}`)
	})
	h := mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if key != "" && r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		h.ServeHTTP(w, r)
	}))
	t.Cleanup(srv.Close)
	return srv.URL
}

func open(t *testing.T, cfg provider.Config) *Provider {
	t.Helper()
	p, err := New(cfg, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Close)
	return p
}

func TestProvider(t *testing.T) {
	p := open(t, provider.Config{Endpoint: upstream(t, "k"), Secret: "k"})
	ctx := t.Context()
	if err := p.Validate(ctx); err != nil {
		t.Fatal(err)
	}
	chs, err := p.Channels(ctx, []string{"LT"})
	if err != nil || len(chs) != 1 || chs[0].Name != "LRT" || chs[0].Timezone != "Europe/Vilnius" {
		t.Errorf("channels %+v, %v", chs, err)
	}
	days, err := p.Schedule(ctx, "LT", "2026-12-26", []string{"c1", "c2"})
	if err != nil || len(days) != 1 || len(days[0].Airings) != 2 {
		t.Fatalf("schedule %+v, %v", days, err)
	}
	if a := days[0].Airings[0]; a.Title != "A" || a.ExternalID != "m-1" || a.Category != provider.Movie {
		t.Errorf("first airing %+v", a)
	}
	if _, err := p.Schedule(ctx, "LT", "2027-01-30", []string{"c1"}); !errors.Is(err, provider.ErrNotFound) {
		t.Errorf("a day too far ahead: %v", err)
	}
	if err := open(t, provider.Config{Endpoint: upstream(t, "k"), Secret: "wrong"}).Validate(ctx); err == nil {
		t.Error("a wrong key was accepted")
	}
}

func TestBudget(t *testing.T) {
	p := open(t, provider.Config{Endpoint: upstream(t, "")})
	var err error
	for range freePerHour {
		if _, err = p.Channels(t.Context(), []string{"LT"}); err != nil {
			break
		}
	}
	if !errors.Is(err, provider.ErrRateLimited) || provider.RetryAfter(err) <= 0 {
		t.Errorf("no limit: %v", err)
	}
}

// TestLive talks to the real service without a key. It runs only on request:
// AIRCHECK_LIVE=1 go test ./internal/provider/tv24 -run Live -v
func TestLive(t *testing.T) {
	if os.Getenv("AIRCHECK_LIVE") == "" {
		t.Skip("set AIRCHECK_LIVE=1 to call the real service")
	}
	p := open(t, provider.Config{Endpoint: os.Getenv("AIRCHECK_TV24_ENDPOINT")})
	if err := p.Validate(t.Context()); err != nil {
		t.Fatal(err)
	}
	chs, err := p.Channels(t.Context(), []string{"LT"})
	if err != nil || len(chs) == 0 {
		t.Fatalf("%d channels, %v", len(chs), err)
	}
	days, err := p.Schedule(t.Context(), "LT", time.Now().In(p.Zone()).Format(time.DateOnly), []string{chs[0].ExternalID})
	if err != nil {
		t.Fatal(err)
	}
	for _, d := range days {
		t.Logf("%s: %d airings, first %+v", chs[0].Name, len(d.Airings), d.Airings[0])
	}
}
