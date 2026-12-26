// Package tmdb reads films, series and people from The Movie Database.
//
// API: https://developer.themoviedb.org/reference
package tmdb

import (
	"context"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

const (
	// DefaultEndpoint is TMDB's own API.
	DefaultEndpoint = "https://api.themoviedb.org/3"
	// ImageHost serves its pictures.
	ImageHost = "image.tmdb.org"

	images = "https://" + ImageHost + "/t/p/"
	// animeKeyword is how TMDB marks anime.
	animeKeyword = 210024
	// TMDB asks for no more than about 40 requests a second.
	perSecond, burst = 20, 20
	maxCast          = 30
)

// Client is a TMDB client.
type Client struct {
	api    *metadata.API
	secret string
}

// New returns a client.
func New(c provider.Config) (*Client, error) {
	api, err := metadata.NewAPI(metadata.First(c.Endpoint, DefaultEndpoint), perSecond, burst)
	if err != nil {
		return nil, err
	}
	return &Client{api, strings.TrimSpace(c.Secret)}, nil
}

// Capabilities implements provider.Provider.
func (*Client) Capabilities() []provider.Capability {
	return []provider.Capability{metadata.Movies, metadata.Series, metadata.Anime, metadata.People, metadata.Ratings, metadata.Artwork}
}

// Validate implements provider.Provider.
func (c *Client) Validate(ctx context.Context) error {
	var out struct {
		Images struct {
			Base string `json:"secure_base_url"`
		} `json:"images"`
	}
	if err := c.get(ctx, "/configuration", nil, &out); err != nil {
		return err
	}
	if out.Images.Base == "" {
		return provider.Errorf(provider.ErrInvalid, "this is not TMDB")
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, q url.Values, out any) error {
	if q == nil {
		q = url.Values{}
	}
	// An API read access token is a JWT; the older API key is 32 characters.
	token := strings.Count(c.secret, ".") == 2
	if !token {
		q.Set("api_key", c.secret)
	}
	return c.api.Do(ctx, http.MethodGet, path, q, nil, out, func(r *http.Request) {
		if token {
			r.Header.Set("Authorization", "Bearer "+c.secret)
		}
	})
}

func image(size, path string) string {
	// The path comes from the API; it must stay a file name.
	if !strings.HasPrefix(path, "/") || strings.ContainsAny(path[1:], "/?#\\") {
		return ""
	}
	return images + size + path
}

func entity(kind string) string {
	if kind == metadata.Show {
		return "tv"
	}
	return "movie"
}

type result struct {
	ID            int64   `json:"id"`
	Title         string  `json:"title"`
	Name          string  `json:"name"`
	OriginalTitle string  `json:"original_title"`
	OriginalName  string  `json:"original_name"`
	Released      string  `json:"release_date"`
	FirstAired    string  `json:"first_air_date"`
	Overview      string  `json:"overview"`
	Poster        string  `json:"poster_path"`
	Popularity    float64 `json:"popularity"`
}

// Search implements metadata.VideoSource.
func (c *Client) Search(ctx context.Context, q metadata.Query) ([]metadata.Candidate, error) {
	v := url.Values{"query": {q.Title}, "include_adult": {"false"}}
	if q.Language != "" {
		v.Set("language", q.Language)
	}
	if q.Year > 0 {
		name := "year"
		if q.Kind == metadata.Show {
			name = "first_air_date_year"
		}
		v.Set(name, strconv.Itoa(q.Year))
	}
	var out struct {
		Results []result `json:"results"`
	}
	if err := c.get(ctx, "/search/"+entity(q.Kind), v, &out); err != nil {
		return nil, err
	}
	list := make([]metadata.Candidate, 0, len(out.Results))
	for _, r := range out.Results {
		list = append(list, metadata.Candidate{Kind: q.Kind, ID: strconv.FormatInt(r.ID, 10), Title: metadata.First(r.Title, r.Name), OriginalTitle: metadata.First(r.OriginalTitle, r.OriginalName),
			Year: metadata.Year(metadata.First(r.Released, r.FirstAired)), Overview: r.Overview, PosterURL: image("w342", r.Poster), Popularity: r.Popularity})
	}
	return list, nil
}

type named struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

type person struct {
	ID          int64  `json:"id"`
	Name        string `json:"name"`
	Character   string `json:"character"`
	Job         string `json:"job"`
	Order       int    `json:"order"`
	ProfilePath string `json:"profile_path"`
}

type details struct {
	result
	Tagline    string  `json:"tagline"`
	Status     string  `json:"status"`
	Language   string  `json:"original_language"`
	Runtime    int     `json:"runtime"`
	EpisodeRun []int   `json:"episode_run_time"`
	Votes      int     `json:"vote_count"`
	Average    float64 `json:"vote_average"`
	Backdrop   string  `json:"backdrop_path"`
	IMDB       string  `json:"imdb_id"`
	Genres     []named `json:"genres"`
	Companies  []named `json:"production_companies"`
	Countries  []struct {
		Code string `json:"iso_3166_1"`
	} `json:"production_countries"`
	Origin    []string `json:"origin_country"`
	CreatedBy []person `json:"created_by"`
	Seasons   []struct {
		Number   int    `json:"season_number"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Poster   string `json:"poster_path"`
		AirDate  string `json:"air_date"`
		Episodes int    `json:"episode_count"`
	} `json:"seasons"`
	Credits struct {
		Cast []person `json:"cast"`
		Crew []person `json:"crew"`
	} `json:"credits"`
	External struct {
		IMDB string `json:"imdb_id"`
		TVDB int64  `json:"tvdb_id"`
	} `json:"external_ids"`
	Keywords struct {
		Keywords []named `json:"keywords"`
		Results  []named `json:"results"`
	} `json:"keywords"`
	Alternative struct {
		Titles  []alternative `json:"titles"`
		Results []alternative `json:"results"`
	} `json:"alternative_titles"`
	Translations struct {
		List []translation `json:"translations"`
	} `json:"translations"`
	Releases struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Dates   []struct {
				Certification string `json:"certification"`
			} `json:"release_dates"`
		} `json:"results"`
	} `json:"release_dates"`
	Ratings struct {
		Results []struct {
			Country string `json:"iso_3166_1"`
			Rating  string `json:"rating"`
		} `json:"results"`
	} `json:"content_ratings"`
}

type alternative struct {
	Title string `json:"title"`
}

type translation struct {
	Language string `json:"iso_639_1"`
	Data     struct {
		Title    string `json:"title"`
		Name     string `json:"name"`
		Overview string `json:"overview"`
		Tagline  string `json:"tagline"`
	} `json:"data"`
}

// Details implements metadata.VideoSource.
func (c *Client) Details(ctx context.Context, kind, id string, languages []string) (metadata.Details, error) {
	if _, err := strconv.ParseInt(id, 10, 64); err != nil {
		return metadata.Details{}, provider.Errorf(provider.ErrInvalid, "%q is not a TMDB number", id)
	}
	extra := "credits,external_ids,keywords,alternative_titles,translations,release_dates"
	if kind == metadata.Show {
		extra = "credits,external_ids,keywords,alternative_titles,translations,content_ratings"
	}
	v := url.Values{"append_to_response": {extra}}
	if len(languages) > 0 {
		v.Set("language", languages[0])
	}
	var r details
	if err := c.get(ctx, "/"+entity(kind)+"/"+id, v, &r); err != nil {
		return metadata.Details{}, err
	}
	released := metadata.First(r.Released, r.FirstAired)
	d := metadata.Details{Kind: kind, ID: id, Title: metadata.First(r.Title, r.Name), OriginalTitle: metadata.First(r.OriginalTitle, r.OriginalName), OriginalLanguage: r.Language, Year: metadata.Year(released),
		ReleasedOn: released, Overview: r.Overview, Tagline: r.Tagline, Runtime: r.Runtime, Status: r.Status, PosterURL: image("w500", r.Poster), BackdropURL: image("w1280", r.Backdrop), Countries: r.Origin}
	if d.Runtime == 0 && len(r.EpisodeRun) > 0 {
		d.Runtime = r.EpisodeRun[0]
	}
	d.IDs = []metadata.ID{{Namespace: metadata.TMDB, Entity: kind, Value: id}}
	if imdb := metadata.First(r.IMDB, r.External.IMDB); imdb != "" {
		d.IDs = append(d.IDs, metadata.ID{Namespace: metadata.IMDB, Entity: kind, Value: imdb})
	}
	if r.External.TVDB > 0 {
		d.IDs = append(d.IDs, metadata.ID{Namespace: metadata.TVDB, Entity: kind, Value: strconv.FormatInt(r.External.TVDB, 10)})
	}
	for _, g := range r.Genres {
		d.Genres = append(d.Genres, g.Name)
	}
	for _, k := range append(r.Keywords.Keywords, r.Keywords.Results...) {
		d.Keywords = append(d.Keywords, k.Name)
		d.Anime = d.Anime || k.ID == animeKeyword
	}
	for _, p := range r.Companies {
		d.Companies = append(d.Companies, p.Name)
	}
	for _, p := range r.Countries {
		if !slices.Contains(d.Countries, p.Code) {
			d.Countries = append(d.Countries, p.Code)
		}
	}
	// Zero votes is no score, not a score of zero.
	if r.Votes > 0 {
		d.Ratings = []metadata.Rating{{Source: metadata.TMDB, Value: r.Average, Scale: 10, Votes: &r.Votes}}
	}
	d.Certification = certification(r, languages)
	d.Titles = titles(r)
	d.Credits = credits(r)
	for _, s := range r.Seasons {
		d.Seasons = append(d.Seasons, metadata.Season{Number: s.Number, Name: s.Name, Overview: s.Overview, PosterURL: image("w342", s.Poster), AirDate: s.AirDate, Episodes: s.Episodes})
	}
	fill(&d, r, languages)
	return d, nil
}

// fill takes texts the first language lacks from the next ones.
func fill(d *metadata.Details, r details, languages []string) {
	for _, tag := range languages {
		for _, t := range r.Translations.List {
			if t.Language != metadata.Language(tag) {
				continue
			}
			// TMDB answers with the original title when there is no translation.
			if d.Title == d.OriginalTitle && t.Language != r.Language {
				d.Title = metadata.First(t.Data.Title, t.Data.Name, d.Title)
			}
			d.Overview = metadata.First(d.Overview, t.Data.Overview)
			d.Tagline = metadata.First(d.Tagline, t.Data.Tagline)
		}
	}
}

func titles(r details) []metadata.Title {
	out := []metadata.Title{{Language: r.Language, Text: metadata.First(r.OriginalTitle, r.OriginalName), Kind: "original"}}
	for _, t := range r.Translations.List {
		if text := metadata.First(t.Data.Title, t.Data.Name); text != "" {
			out = append(out, metadata.Title{Language: t.Language, Text: text, Kind: "translation"})
		}
	}
	for _, t := range append(r.Alternative.Titles, r.Alternative.Results...) {
		out = append(out, metadata.Title{Text: t.Title, Kind: "alternative"})
	}
	return out
}

func certification(r details, languages []string) string {
	for _, tag := range append(slices.Clone(languages), "en-US") {
		country := metadata.Region(tag)
		for _, x := range r.Ratings.Results {
			if x.Country == country && x.Rating != "" {
				return x.Rating
			}
		}
		for _, x := range r.Releases.Results {
			for _, d := range x.Dates {
				if x.Country == country && d.Certification != "" {
					return d.Certification
				}
			}
		}
	}
	return ""
}

func credits(r details) (out []metadata.Credit) {
	add := func(p person, role string, position int) {
		out = append(out, metadata.Credit{PersonID: strconv.FormatInt(p.ID, 10), Name: p.Name, ImageURL: image("w185", p.ProfilePath), Role: role, Character: p.Character, Position: position})
	}
	for i, p := range r.Credits.Cast {
		if i == maxCast {
			break
		}
		add(p, "actor", p.Order)
	}
	for i, p := range r.CreatedBy {
		add(p, "creator", i)
	}
	for i, p := range r.Credits.Crew {
		switch p.Job {
		case "Director":
			add(p, "director", i)
		case "Writer", "Screenplay":
			add(p, "writer", i)
		}
	}
	return out
}

// Episodes implements metadata.VideoSource.
func (c *Client) Episodes(ctx context.Context, seriesID string, season int, languages []string) ([]metadata.Episode, error) {
	if _, err := strconv.ParseInt(seriesID, 10, 64); err != nil {
		return nil, provider.Errorf(provider.ErrInvalid, "%q is not a TMDB number", seriesID)
	}
	v := url.Values{}
	if len(languages) > 0 {
		v.Set("language", languages[0])
	}
	var out struct {
		Episodes []struct {
			ID       int64  `json:"id"`
			Number   int    `json:"episode_number"`
			Season   int    `json:"season_number"`
			Name     string `json:"name"`
			Overview string `json:"overview"`
			AirDate  string `json:"air_date"`
			Runtime  int    `json:"runtime"`
			Still    string `json:"still_path"`
		} `json:"episodes"`
	}
	if err := c.get(ctx, "/tv/"+seriesID+"/season/"+strconv.Itoa(season), v, &out); err != nil {
		return nil, err
	}
	list := make([]metadata.Episode, 0, len(out.Episodes))
	for _, e := range out.Episodes {
		list = append(list, metadata.Episode{ID: strconv.FormatInt(e.ID, 10), Season: e.Season, Number: e.Number, Title: e.Name, Overview: e.Overview, AirDate: e.AirDate, Runtime: e.Runtime, ImageURL: image("w300", e.Still)})
	}
	return list, nil
}
