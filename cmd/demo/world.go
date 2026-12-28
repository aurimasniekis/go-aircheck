package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"hash/fnv"
	"image"
	"image/color"
	"image/png"
	"math"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"

	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// The demo asks no real service. This file is a small made-up world of its
// own: a radio station, television channels and a film database that answer
// in the formats of the real ones. Every title and name in it is invented.

type film struct {
	id        int
	title, en string
	genre     string
	year      int
	minutes   int
	rating    float64
	votes     int
	director  string
	cast      []string
	about     string
	series    bool
}

//nolint:gochecknoglobals // read-only table
var films = []film{
	{1001, "Šiaurės švyturys", "The Northern Lighthouse", "Drama", 2021, 110, 7.8, 4210, "Ingrid Solheim", []string{"Tomas Velder", "Mia Strand"}, "A keeper refuses to leave the last manned lighthouse of the coast.", false},
	{1002, "Paskutinis tramvajus", "The Last Tram", "Thriller", 2019, 100, 6.9, 1833, "Pavel Oren", []string{"Lena Marsh", "Ivo Kestrel"}, "Nine passengers board the night line. Eight tickets were sold.", false},
	{1003, "Žalvario sodas", "The Brass Garden", "Fantasy", 2016, 125, 8.1, 9120, "Ana Holt", []string{"Jonas Reyes", "Mia Strand", "Ulla Finch"}, "A clockmaker's daughter finds the garden he never spoke of.", false},
	{1004, "Orbita 9", "Orbit Nine", "Science Fiction", 2023, 135, 7.4, 12044, "Pavel Oren", []string{"Dara Quill", "Tomas Velder"}, "The ninth station answers a call that the other eight never sent.", false},
	{1005, "Druskos keliai", "Roads of Salt", "Adventure", 2012, 115, 6.4, 870, "Ingrid Solheim", []string{"Ivo Kestrel"}, "A caravan, a map with a hole in it, and forty days of water.", false},
	{1006, "Dvi žiemos", "Two Winters", "Romance", 2018, 95, 7.1, 2210, "Ana Holt", []string{"Lena Marsh", "Jonas Reyes"}, "They meet every ten years, always in the snow.", false},
	{1007, "Popierinis karalius", "The Paper King", "Comedy", 2020, 90, 6.6, 1540, "Rui Santel", []string{"Ulla Finch", "Dara Quill"}, "A printer accidentally makes himself head of a small state.", false},
	{1008, "Tylos kaina", "The Price of Silence", "Crime", 2015, 120, 7.6, 5021, "Rui Santel", []string{"Tomas Velder", "Lena Marsh"}, "A stenographer remembers every word of a trial that never was.", false},
	{2001, "Uosto gatvė", "Harbour Street", "Drama", 2022, 50, 7.9, 3300, "Ana Holt", []string{"Mia Strand", "Ivo Kestrel"}, "Four families, one street, and a harbour that is being sold.", true},
	{2002, "Šalti pėdsakai", "Cold Traces", "Crime", 2020, 45, 8.3, 7788, "Pavel Oren", []string{"Dara Quill", "Jonas Reyes"}, "An archivist opens cases that everybody else has closed.", true},
	{2003, "Mėnulio kolonija", "Moon Colony", "Science Fiction", 2024, 55, 7.2, 2950, "Ingrid Solheim", []string{"Ulla Finch", "Tomas Velder"}, "The first generation that was not born on Earth goes to school.", true},
	{2004, "Virtuvės karai", "Kitchen Wars", "Comedy", 2019, 30, 6.8, 990, "Rui Santel", []string{"Lena Marsh"}, "Two restaurants share a wall, a cellar and a grandmother.", true},
}

type demoChannel struct{ id, name, lean string }

//nolint:gochecknoglobals // read-only table
var stations = []demoChannel{
	{"d1", "Kanalas Vienas", "news"}, {"d2", "Kanalas Du", "series"}, {"d3", "Kino Vakaras", "movie"}, {"d4", "Sporto Arena", "sports"},
	{"d5", "Gamta TV", "documentary"}, {"d6", "Vaikų Pasaulis", "children"}, {"d7", "Miesto TV", "regional"}, {"d8", "Serialų Kanalas", "series"},
	{"d9", "Kino Plius", "movie"}, {"d10", "Muzikos TV", "music"}, {"d11", "Žinios 24", "news"}, {"d12", "Laisvalaikis", "entertainment"},
}

type slot struct {
	title, text, kind string
	minutes           int
}

//nolint:gochecknoglobals // read-only table
var fillers = map[string][]slot{
	"news":          {{"Žinios", "", "", 30}, {"Dienos tema", "Aktualijų laida.", "", 45}, {"Orai", "", "", 10}, {"Žinios. Sportas. Orai", "", "", 35}},
	"sports":        {{"Krepšinis. Šiaurės lyga", "Tiesioginė transliacija.", "", 120}, {"Sporto žinios", "", "", 25}, {"Futbolas. Pajūrio taurė", "Rungtynių įrašas.", "", 110}},
	"documentary":   {{"Miško balsai", "Dokumentinis serialas. 2021 m. 4 s.", "", 55}, {"Po ledu", "Dokumentinis filmas. 2020 m.", "", 80}},
	"children":      {{"Ežiukas Pūkis", "Animacinis serialas. 12 s.", "", 20}, {"Mažieji išradėjai", "Animacinis serialas. 3 s.", "", 25}},
	"music":         {{"Muzikos valanda", "Muzikinė laida.", "", 60}, {"Koncertas prie jūros", "Koncertas.", "", 90}},
	"entertainment": {{"Vakaro svečiai", "Pokalbių laida.", "", 60}, {"Kas žino?", "Žaidimas.", "", 40}},
}

func number(parts ...any) uint32 {
	h := fnv.New32a()
	_, _ = fmt.Fprint(h, parts...)
	return h.Sum32()
}

// day is the schedule of a channel. The same day is always the same, except
// that one evening starts later once `moved`.
func day(c demoChannel, date string, loc *time.Location, moved bool) []map[string]any {
	start, err := time.ParseInLocation(time.DateOnly, date, loc)
	if err != nil {
		return nil
	}
	end := start.AddDate(0, 0, 1)
	var out []map[string]any
	for at, n := start, 0; at.Before(end); n++ {
		x := number(c.id, date, n)
		evening := at.In(loc).Hour() >= 19
		entry := map[string]any{}
		var minutes int
		switch f := films[x%8]; {
		case c.lean == "regional": // the longest titles a phone has to hold, all day
			minutes = 35
			entry["title"] = "Savaitės apžvalga su pokalbiais studijoje ir reportažais iš visų apylinkių miestelių"
		case c.lean == "movie", evening && c.lean != "news" && c.lean != "children" && c.lean != "sports" && x%3 == 0:
			minutes = f.minutes + int(x/16%3)*5
			entry["title"] = f.title
			entry["movie_url"] = "https://tv.ee/movies/m-" + strconv.Itoa(f.id)
			entry["description"] = fmt.Sprintf("%s filmas. %d m. Rež. %s. Vaid. %s.", genreLT[f.genre], f.year, f.director, strings.Join(f.cast, ", "))
		case c.lean == "series", x%4 == 1 && c.lean != "news" && c.lean != "sports":
			f = films[8+x/8%4]
			minutes = f.minutes
			entry["title"] = f.title
			entry["series_url"] = "https://tv.ee/series/s-" + strconv.Itoa(f.id)
			entry["description"] = fmt.Sprintf("%s serialas. %d m. S. %d/%d s.", genreLT[f.genre], f.year, 1+x/64%2, 1+x/128%8)
		default:
			lean := c.lean
			if n%4 == 0 || fillers[lean] == nil {
				lean = "news"
			}
			s := fillers[lean][x/4%uint32(len(fillers[lean]))]
			minutes = s.minutes
			entry["title"], entry["description"] = s.title, s.text
		}
		if moved && c.id == "d3" && evening {
			at, moved = at.Add(20*time.Minute), false
		}
		stop := at.Add(time.Duration(minutes) * time.Minute)
		entry["start"], entry["end"] = at.UTC().Format(time.RFC3339), stop.UTC().Format(time.RFC3339)
		out = append(out, entry)
		at = stop
	}
	return out
}

//nolint:gochecknoglobals // read-only table
var genreLT = map[string]string{"Drama": "Draminis", "Thriller": "Trilerio", "Fantasy": "Fantastinis", "Science Fiction": "Mokslinės fantastikos", "Adventure": "Nuotykių", "Romance": "Romantinis", "Comedy": "Komedijos", "Crime": "Kriminalinis"}

type song struct{ artist, title string }

//nolint:gochecknoglobals // read-only table
var songs = []song{
	{"Neon Harbour", "Tide of Light"}, {"Mira Vale", "Paper Moons"}, {"The Quiet Engines", "Low Gear (the long night drive version, recorded live at the old harbour warehouse)"}, {"Kasparas & Lina", "Vasara be tavęs"}, {"Oda Field", "Glass Houses"},
	{"Neon Harbour", "Satellite Heart"}, {"DJ Ferro", "Midnight Lines"}, {"Mira Vale", "Hold the Door"}, {"Polar Tape", "Rewind"}, {"Saulė Ray", "Golden Hour Drive"},
	{"The Quiet Engines", "Copper Sky"}, {"Tomo", "Gatvės šviesos"}, {"Oda Field", "Second Summer"}, {"DJ Ferro", "Pulse Theory"}, {"Isla North", "Avalanche"},
	{"Kasparas & Lina", "Namo"}, {"Isla North", "Letters Home"}, {"Polar Tape", "Analog Dreams"}, {"Saulė Ray", "Baltic Blue"}, {"Tomo", "Dar vienas šokis"},
	{"Velvet Radar", "Echo Park"}, {"Velvet Radar", "Slow Signal"}, {"June & the Foxes", "Wildfire"}, {"June & the Foxes", "Run the River"}, {"Marko Lund", "Fjord"},
}

const songLength = 4 * time.Minute

// playing is the song at a moment. Those early in the list play more often.
func playing(at time.Time, loc *time.Location) (provider.Track, time.Time) {
	start := at.Truncate(songLength)
	n := start.Unix() / int64(songLength/time.Second)
	x := float64(number("song", n)%10_000) / 10_000
	s := songs[int(math.Pow(x, 1.6)*float64(len(songs)))]
	t := provider.Track{UID: strconv.FormatInt(n, 10), Artist: s.artist, Title: s.title, Kind: provider.KindMusic, StartAt: &start, FetchMode: "direct"}
	if n%15 == 7 {
		t.Artist, t.Title, t.Kind = "", "Naujienos", provider.KindSegment
	}
	switch h := start.In(loc).Hour(); {
	case h >= 7 && h < 10:
		t.Program = &provider.RadioProgram{Name: "Ryto banga", Presenter: "Eglė Demo", ExternalID: "1", Weekdays: []int{1, 2, 3, 4, 5}, Starts: "07:00", Ends: "10:00"}
	case h >= 18 && h < 21:
		t.Program = &provider.RadioProgram{Name: "Vakaro topas", Presenter: "Lukas Demo", ExternalID: "2", Weekdays: []int{1, 2, 3, 4, 5, 6, 7}, Starts: "18:00", Ends: "21:00"}
	}
	return t, start
}

// world serves the made-up services on one address.
type world struct {
	url   string
	srv   *http.Server
	moved atomic.Bool
}

func newWorld(ctx context.Context) (*world, error) {
	loc, err := time.LoadLocation("Europe/Vilnius")
	if err != nil {
		return nil, err
	}
	l, err := (&net.ListenConfig{}).Listen(ctx, "tcp", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	w := &world{url: "http://" + l.Addr().String()}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /radio", func(rw http.ResponseWriter, _ *http.Request) {
		t, start := playing(time.Now(), loc)
		body := map[string]any{"uid": t.UID, "artistName": t.Artist, "songTitle": t.Title, "date": start.In(loc).Format(time.DateTime)}
		if p := t.Program; p != nil {
			dj := map[string]any{"programid": p.ExternalID, "program": p.Name, "djname": p.Presenter, "timeon": p.Starts + ":00", "timeoff": p.Ends + ":00"}
			for _, d := range p.Weekdays {
				dj["weekday"+strconv.Itoa(d)] = "1"
			}
			body["dj"] = dj
		}
		answer(rw, body)
	})
	mux.Handle("/tv/mcp", w.television(loc))
	mux.Handle("/films/", http.StripPrefix("/films", http.HandlerFunc(database)))
	w.srv = &http.Server{Handler: mux, ReadHeaderTimeout: requestTimeout}
	go func() { _ = w.srv.Serve(l) }()
	return w, nil
}

func answer(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(body)
}

func (w *world) television(loc *time.Location) http.Handler {
	s := mcp.NewServer(&mcp.Implementation{Name: "demo-tv", Version: "1"}, nil)
	text := func(v any) (*mcp.CallToolResult, any, error) {
		b, err := json.Marshal(v)
		return &mcp.CallToolResult{Content: []mcp.Content{&mcp.TextContent{Text: string(b)}}}, nil, err
	}
	type region struct {
		Region string `json:"region"`
	}
	mcp.AddTool(s, &mcp.Tool{Name: "channels"}, func(_ context.Context, _ *mcp.CallToolRequest, in region) (*mcp.CallToolResult, any, error) {
		list := []map[string]any{}
		for _, c := range stations {
			list = append(list, map[string]any{"id": c.id, "name": c.name, "slug": strings.ReplaceAll(strings.ToLower(c.name), " ", "-")})
		}
		return text(map[string]any{"region": in.Region, "channels": list})
	})
	mcp.AddTool(s, &mcp.Tool{Name: "sections"}, func(context.Context, *mcp.CallToolRequest, struct{}) (*mcp.CallToolResult, any, error) {
		return text(map[string]any{})
	})
	mcp.AddTool(s, &mcp.Tool{Name: "schedule_day"}, func(_ context.Context, _ *mcp.CallToolRequest, in struct {
		Region   string   `json:"region"`
		Date     string   `json:"date"`
		Channels []string `json:"channels"`
	}) (*mcp.CallToolResult, any, error) {
		list := []map[string]any{}
		for _, c := range stations {
			for _, id := range in.Channels {
				if id == c.id {
					list = append(list, map[string]any{"channel": c.name, "channel_id": c.id, "programmes": day(c, in.Date, loc, w.moved.Load())})
				}
			}
		}
		return text(map[string]any{"channels": list})
	})
	return mcp.NewStreamableHTTPHandler(func(*http.Request) *mcp.Server { return s }, nil)
}

// database answers like TMDB.
func database(w http.ResponseWriter, r *http.Request) {
	entry := func(f film) map[string]any {
		poster := fmt.Sprintf("/demo-%d.png", f.id)
		return map[string]any{"id": f.id, "title": f.en, "name": f.en, "original_title": f.title, "original_name": f.title, "release_date": fmt.Sprintf("%d-03-14", f.year), "first_air_date": fmt.Sprintf("%d-03-14", f.year),
			"overview": f.about, "poster_path": poster, "popularity": f.rating}
	}
	path := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	switch {
	case path[0] == "configuration":
		answer(w, object{"images": object{}})
	case path[0] == "search":
		found := []object{}
		want := strings.ToLower(r.URL.Query().Get("query"))
		for _, f := range films {
			if f.series == (path[1] == "tv") && (strings.Contains(strings.ToLower(f.title), want) || strings.Contains(strings.ToLower(f.en), want)) {
				found = append(found, entry(f))
			}
		}
		answer(w, object{"results": found})
	case len(path) >= 2:
		for _, f := range films {
			if strconv.Itoa(f.id) != path[1] || f.series != (path[0] == "tv") {
				continue
			}
			if len(path) == 4 {
				list := []object{}
				for n := 1; n <= 8; n++ {
					list = append(list, object{"id": n, "season_number": json.Number(path[3]), "episode_number": n, "name": fmt.Sprintf("Chapter %d", n), "air_date": fmt.Sprintf("%d-04-%02d", f.year, n), "runtime": f.minutes})
				}
				answer(w, object{"episodes": list})
				return
			}
			e := entry(f)
			cast := []object{}
			for i, name := range f.cast {
				cast = append(cast, object{"id": 100 + number(name)%1000, "name": name, "character": []string{"The Keeper", "Edda", "Ruben"}[i], "order": i})
			}
			e["vote_average"], e["vote_count"], e["original_language"], e["runtime"] = f.rating, f.votes, "lt", f.minutes
			e["genres"] = []object{{"id": 1, "name": f.genre}}
			e["production_countries"] = []object{{"iso_3166_1": "LT"}}
			e["credits"] = object{"cast": cast, "crew": []object{{"id": 100 + number(f.director)%1000, "name": f.director, "job": "Director"}}}
			// Numbers no real title has. One film and one series have none.
			if f.id != 1002 && f.id != 2002 {
				imdb := fmt.Sprintf("tt9900%d", f.id)
				e["imdb_id"], e["external_ids"] = imdb, object{"imdb_id": imdb}
			}
			if f.series {
				e["seasons"] = []object{{"season_number": 1, "name": "Season 1", "episode_count": 8, "air_date": fmt.Sprintf("%d-04-01", f.year)}, {"season_number": 2, "name": "Season 2", "episode_count": 8, "air_date": fmt.Sprintf("%d-04-01", f.year+1)}}
			}
			answer(w, e)
			return
		}
		http.NotFound(w, r)
	default:
		http.NotFound(w, r)
	}
}

// poster draws a made-up poster: a sky, a sun and some hills in two colours.
func poster(id int) []byte {
	const w, h = 342, 513
	x := number("poster", id)
	hue := float64(x%360) / 360
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	sunX, sunY, r := float64(80+x/7%180), float64(110+x/11%130), float64(40+x/13%45)
	for py := range h {
		for px := range w {
			fx, fy := float64(px), float64(py)
			c := tint(hue, 0.55, 0.16+0.5*fy/h)
			if d := math.Hypot(fx-sunX, fy-sunY); d < r {
				c = tint(hue+0.5, 0.7, 0.72)
			}
			for i := range 3 {
				top := 300 + 60*float64(i) + 32*math.Sin(fx/(38+17*float64(i))+float64(x%7)+float64(i)*2)
				if fy > top {
					c = tint(hue+0.06*float64(i), 0.5, 0.3-0.09*float64(i))
				}
			}
			img.SetRGBA(px, py, c)
		}
	}
	var b bytes.Buffer
	_ = png.Encode(&b, img)
	return b.Bytes()
}

func tint(h, s, l float64) color.RGBA {
	part := func(n float64) uint8 {
		k := math.Mod(n+h*12, 12)
		return uint8(255 * (l - s*math.Min(l, 1-l)*math.Max(-1, math.Min(math.Min(k-3, 9-k), 1))))
	}
	return color.RGBA{part(0), part(8), part(4), 255}
}
