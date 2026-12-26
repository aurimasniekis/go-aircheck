// Package tvdb reads series and films from TheTVDB, version 4 of its API.
//
// API: https://thetvdb.github.io/v4-api/
package tvdb

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is TheTVDB's own API.
	DefaultEndpoint = "https://api4.thetvdb.com/v4"
	// ImageHost serves its pictures.
	ImageHost = "artworks.thetvdb.com"

	perSecond, burst = 5, 5
	// A token lasts a month; it is replaced a week early.
	renewBefore = 7 * 24 * time.Hour
	// unreadable tokens are used for a day.
	fallbackLife = 24 * time.Hour
	maxCast      = 30
	maxPages     = 10
)

// Client is a TheTVDB client.
type Client struct {
	api      *metadata.API
	key, pin string
	now      func() time.Time

	mu    sync.Mutex
	token string
	until time.Time
}

// New returns a client. The secret is the API key, or key:PIN for a key that
// a subscriber's PIN goes with.
func New(c provider.Config) (*Client, error) {
	api, err := metadata.NewAPI(metadata.First(c.Endpoint, DefaultEndpoint), perSecond, burst)
	if err != nil {
		return nil, err
	}
	key, pin, _ := strings.Cut(strings.TrimSpace(c.Secret), ":")
	return &Client{api: api, key: key, pin: pin, now: time.Now}, nil
}

// Capabilities implements provider.Provider. TheTVDB's score is a
// popularity, so there are no ratings.
func (*Client) Capabilities() []provider.Capability {
	return []provider.Capability{metadata.Movies, metadata.Series, metadata.Anime, metadata.People, metadata.Artwork}
}

// Validate implements provider.Provider.
func (c *Client) Validate(ctx context.Context) error {
	c.mu.Lock()
	c.token = ""
	c.mu.Unlock()
	_, err := c.login(ctx)
	return err
}

func (c *Client) login(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.token != "" && c.now().Before(c.until) {
		return c.token, nil
	}
	body := map[string]string{"apikey": c.key}
	if c.pin != "" {
		body["pin"] = c.pin
	}
	var out struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if err := c.api.Do(ctx, http.MethodPost, "/login", nil, body, &out, nil); err != nil {
		return "", err
	}
	if out.Data.Token == "" {
		return "", provider.Errorf(provider.ErrInvalid, "it gave no token")
	}
	c.token, c.until = out.Data.Token, c.now().Add(fallbackLife)
	if exp := expiry(c.token); exp.Add(-renewBefore).After(c.now()) {
		c.until = exp.Add(-renewBefore)
	}
	return c.token, nil
}

// expiry reads when a JWT ends. It is only a hint for when to renew it, so
// the signature does not matter.
func expiry(token string) time.Time {
	parts := strings.Split(token, ".")
	if len(parts) != 3 {
		return time.Time{}
	}
	b, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil {
		return time.Time{}
	}
	var claims struct {
		Exp int64 `json:"exp"`
	}
	if json.Unmarshal(b, &claims) != nil {
		return time.Time{}
	}
	return time.Unix(claims.Exp, 0)
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	for try := 0; ; try++ {
		token, err := c.login(ctx)
		if err != nil {
			return err
		}
		err = c.api.Do(ctx, http.MethodGet, path, q, nil, out, func(r *http.Request) { r.Header.Set("Authorization", "Bearer "+token) })
		if !errors.Is(err, provider.ErrAuth) || try > 0 {
			return err
		}
		// The token was revoked early: once more with a new one.
		c.mu.Lock()
		if c.token == token {
			c.token = ""
		}
		c.mu.Unlock()
	}
}

// image accepts only addresses of its own picture host. Some are given
// without the host.
func image(raw string) string {
	if strings.HasPrefix(raw, "/") && !strings.HasPrefix(raw, "//") {
		return "https://" + ImageHost + raw
	}
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Host != ImageHost {
		return ""
	}
	return u.String()
}

// codes are the ISO 639-2 codes TheTVDB uses for the languages offered.
//
//nolint:gochecknoglobals // read-only table
var codes = map[string]string{"en": "eng", "lt": "lit", "lv": "lav", "et": "est", "ru": "rus", "pl": "pol", "de": "deu", "fr": "fra", "es": "spa", "it": "ita", "pt": "por", "nl": "nld", "sv": "swe",
	"no": "nor", "nb": "nob", "da": "dan", "fi": "fin", "uk": "ukr", "cs": "ces", "sk": "slk", "hu": "hun", "ro": "ron", "bg": "bul", "el": "ell", "tr": "tur", "ja": "jpn", "ko": "kor", "zh": "zho", "ar": "ara", "he": "heb", "hi": "hin", "ka": "kat"}

func code(tag string) string { return codes[metadata.Language(tag)] }

func short(code string) string {
	for k, v := range codes {
		if v == code {
			return k
		}
	}
	return code
}

func entity(kind string) string {
	if kind == metadata.Show {
		return "series"
	}
	return "movies"
}

// Search implements metadata.VideoSource.
func (c *Client) Search(ctx context.Context, q metadata.Query) ([]metadata.Candidate, error) {
	v := url.Values{"query": {q.Title}, "type": {q.Kind}, "limit": {"20"}}
	if q.Year > 0 {
		v.Set("year", strconv.Itoa(q.Year))
	}
	var out struct {
		Data []struct {
			ID           string            `json:"tvdb_id"`
			Name         string            `json:"name"`
			Title        string            `json:"title"`
			Year         string            `json:"year"`
			Overview     string            `json:"overview"`
			Image        string            `json:"image_url"`
			Aliases      []string          `json:"aliases"`
			Translations map[string]string `json:"translations"`
			Overviews    map[string]string `json:"overviews"`
		} `json:"data"`
	}
	if err := c.get(ctx, "/search", v, &out); err != nil {
		return nil, err
	}
	list := make([]metadata.Candidate, 0, len(out.Data))
	for i, r := range out.Data {
		original := metadata.First(r.Name, r.Title)
		m := metadata.Candidate{Kind: q.Kind, ID: r.ID, Title: metadata.First(r.Translations[code(q.Language)], r.Translations["eng"], original), OriginalTitle: original, Titles: r.Aliases, Year: metadata.Year(r.Year),
			Overview: metadata.First(r.Overviews[code(q.Language)], r.Overview), PosterURL: image(r.Image), Popularity: float64(len(out.Data) - i)}
		for _, t := range r.Translations {
			m.Titles = append(m.Titles, t)
		}
		slices.Sort(m.Titles)
		m.Titles = slices.Compact(m.Titles)
		list = append(list, m)
	}
	return list, nil
}

type extended struct {
	Name     string `json:"name"`
	Image    string `json:"image"`
	First    string `json:"firstAired"`
	Year     string `json:"year"`
	Language string `json:"originalLanguage"`
	Country  string `json:"originalCountry"`
	Overview string `json:"overview"`
	Average  int    `json:"averageRuntime"`
	Runtime  int    `json:"runtime"`
	Status   struct {
		Name string `json:"name"`
	} `json:"status"`
	Release struct {
		Date string `json:"date"`
	} `json:"first_release"`
	Genres []struct {
		Name string `json:"name"`
	} `json:"genres"`
	Aliases []struct {
		Language string `json:"language"`
		Name     string `json:"name"`
	} `json:"aliases"`
	Ratings []struct {
		Name    string `json:"name"`
		Country string `json:"country"`
	} `json:"contentRatings"`
	Remote []struct {
		ID     string `json:"id"`
		Source string `json:"sourceName"`
	} `json:"remoteIds"`
	Characters []struct {
		Name       string `json:"name"`
		PersonID   int64  `json:"peopleId"`
		PersonName string `json:"personName"`
		PersonType string `json:"peopleType"`
		Image      string `json:"personImgURL"`
		Sort       int    `json:"sort"`
	} `json:"characters"`
	Seasons []struct {
		Number int    `json:"number"`
		Name   string `json:"name"`
		Image  string `json:"image"`
		Type   struct {
			Type string `json:"type"`
		} `json:"type"`
	} `json:"seasons"`
	Translations struct {
		Names []struct {
			Language string `json:"language"`
			Name     string `json:"name"`
		} `json:"nameTranslations"`
		Overviews []struct {
			Language string `json:"language"`
			Overview string `json:"overview"`
		} `json:"overviewTranslations"`
	} `json:"translations"`
}

// Details implements metadata.VideoSource.
func (c *Client) Details(ctx context.Context, kind, id string, languages []string) (metadata.Details, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return metadata.Details{}, provider.Errorf(provider.ErrInvalid, "%q is not a number of TheTVDB", id)
	}
	var out struct {
		Data extended `json:"data"`
	}
	if err := c.get(ctx, "/"+entity(kind)+"/"+id+"/extended", url.Values{"meta": {"translations"}}, &out); err != nil {
		return metadata.Details{}, err
	}
	r := out.Data
	released := metadata.First(r.First, r.Release.Date)
	d := metadata.Details{Kind: kind, ID: id, Title: r.Name, OriginalTitle: r.Name, OriginalLanguage: short(r.Language), ReleasedOn: released, Year: metadata.Year(metadata.First(released, r.Year)), Runtime: max(r.Runtime, r.Average),
		Status: r.Status.Name, PosterURL: image(r.Image), IDs: []metadata.ID{{Namespace: metadata.TVDB, Entity: kind, Value: id}}, Titles: []metadata.Title{{Language: short(r.Language), Text: r.Name, Kind: "original"}}}
	if r.Country != "" {
		d.Countries = []string{strings.ToUpper(r.Country)}
	}
	for _, g := range r.Genres {
		d.Genres = append(d.Genres, g.Name)
		d.Anime = d.Anime || g.Name == "Anime"
	}
	for _, x := range r.Remote {
		switch x.Source {
		case "IMDB":
			d.IDs = append(d.IDs, metadata.ID{Namespace: metadata.IMDB, Entity: kind, Value: x.ID})
		case "TheMovieDB.com":
			d.IDs = append(d.IDs, metadata.ID{Namespace: metadata.TMDB, Entity: kind, Value: x.ID})
		}
	}
	names, overviews := map[string]string{}, map[string]string{}
	for _, t := range r.Translations.Names {
		names[t.Language] = t.Name
		d.Titles = append(d.Titles, metadata.Title{Language: short(t.Language), Text: t.Name, Kind: "translation"})
	}
	for _, t := range r.Translations.Overviews {
		overviews[t.Language] = t.Overview
	}
	for _, t := range r.Aliases {
		d.Titles = append(d.Titles, metadata.Title{Language: short(t.Language), Text: t.Name, Kind: "alternative"})
	}
	title := ""
	for _, tag := range languages {
		title = metadata.First(title, names[code(tag)])
		d.Overview = metadata.First(d.Overview, overviews[code(tag)])
	}
	d.Title, d.Overview = metadata.First(title, d.Title), metadata.First(d.Overview, r.Overview)
	if len(r.Ratings) > 0 {
		d.Certification = r.Ratings[0].Name
	}
	roles := map[string]string{"Actor": "actor", "Director": "director", "Writer": "writer", "Creator": "creator", "Showrunner": "creator"}
	cast := 0
	for _, p := range r.Characters {
		role := roles[p.PersonType]
		if role == "" || p.PersonID == 0 || p.PersonName == "" || role == "actor" && cast == maxCast {
			continue
		}
		if role == "actor" {
			cast++
		}
		d.Credits = append(d.Credits, metadata.Credit{PersonID: strconv.FormatInt(p.PersonID, 10), Name: p.PersonName, ImageURL: image(p.Image), Role: role, Character: p.Name, Position: p.Sort})
	}
	for _, s := range r.Seasons {
		if s.Type.Type == "official" {
			d.Seasons = append(d.Seasons, metadata.Season{Number: s.Number, Name: s.Name, PosterURL: image(s.Image)})
		}
	}
	return d, nil
}

// Episodes implements metadata.VideoSource, in the order they were aired.
func (c *Client) Episodes(ctx context.Context, seriesID string, season int, languages []string) ([]metadata.Episode, error) {
	if _, err := strconv.ParseInt(seriesID, 10, 64); err != nil {
		return nil, provider.Errorf(provider.ErrInvalid, "%q is not a number of TheTVDB", seriesID)
	}
	path := "/series/" + seriesID + "/episodes/default"
	lang := ""
	if len(languages) > 0 {
		lang = code(languages[0])
	}
	list := []metadata.Episode{}
	for page := range maxPages {
		q := url.Values{"page": {strconv.Itoa(page)}, "season": {strconv.Itoa(season)}}
		var out struct {
			Data struct {
				Episodes []struct {
					ID       int64  `json:"id"`
					Name     string `json:"name"`
					Overview string `json:"overview"`
					Aired    string `json:"aired"`
					Runtime  int    `json:"runtime"`
					Image    string `json:"image"`
					Number   int    `json:"number"`
					Season   int    `json:"seasonNumber"`
					Absolute int    `json:"absoluteNumber"`
				} `json:"episodes"`
			} `json:"data"`
			Links struct {
				Next string `json:"next"`
			} `json:"links"`
		}
		if err := c.get(ctx, path, q, &out); err != nil {
			return nil, err
		}
		for _, e := range out.Data.Episodes {
			if e.Season != season {
				continue
			}
			x := metadata.Episode{ID: strconv.FormatInt(e.ID, 10), Season: e.Season, Number: e.Number, Title: e.Name, Overview: e.Overview, AirDate: e.Aired, Runtime: e.Runtime, ImageURL: image(e.Image)}
			if e.Absolute > 0 {
				x.Absolute = &e.Absolute
			}
			list = append(list, x)
		}
		if out.Links.Next == "" {
			break
		}
	}
	if lang != "" && len(list) > 0 {
		c.translate(ctx, path+"/"+lang, season, list)
	}
	return list, nil
}

// translate puts names in another language where there are any. Without them
// the original ones stay.
func (c *Client) translate(ctx context.Context, path string, season int, list []metadata.Episode) {
	var out struct {
		Data struct {
			Episodes []struct {
				ID       int64  `json:"id"`
				Name     string `json:"name"`
				Overview string `json:"overview"`
			} `json:"episodes"`
		} `json:"data"`
	}
	if c.get(ctx, path, url.Values{"page": {"0"}, "season": {strconv.Itoa(season)}}, &out) != nil {
		return
	}
	for _, e := range out.Data.Episodes {
		for i := range list {
			if list[i].ID == strconv.FormatInt(e.ID, 10) {
				list[i].Title, list[i].Overview = metadata.First(e.Name, list[i].Title), metadata.First(e.Overview, list[i].Overview)
			}
		}
	}
}
