package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/apperr"
	"github.com/aurimasniekis/go-x/humakit"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/guide"
	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Candidate is a possible match with the reasons.
type Candidate struct {
	Provider      string     `json:"provider"`
	Kind          string     `json:"kind" enum:"movie,series"`
	ExternalID    string     `json:"external_id"`
	Title         string     `json:"title"`
	OriginalTitle string     `json:"original_title,omitempty"`
	Year          int        `json:"year,omitempty"`
	Overview      string     `json:"overview,omitempty"`
	PosterURL     string     `json:"poster_url,omitempty"`
	Confidence    float64    `json:"confidence"`
	Evidence      []Evidence `json:"evidence"`
	Conflicts     []string   `json:"conflicts" doc:"Each keeps it from being accepted without a person"`
	Rejected      bool       `json:"rejected,omitempty"`
}

// Listing is a programme as its broadcaster names it, and what was found for
// it.
type Listing struct {
	ID            int64           `json:"id"`
	Title         string          `json:"title"`
	OriginalTitle string          `json:"original_title,omitempty" doc:"As the broadcaster's own database says"`
	Category      string          `json:"category"`
	Year          int             `json:"year,omitempty"`
	Provider      string          `json:"provider" doc:"The broadcast provider"`
	Status        string          `json:"status" enum:"unmatched,pending,automatic,ambiguous,manual,rejected,ignored,failed"`
	Confidence    float64         `json:"confidence"`
	Evidence      []Evidence      `json:"evidence"`
	MatchedWith   string          `json:"matched_with,omitempty" doc:"The metadata provider that identified it"`
	DecidedAt     time.Time       `json:"decided_at,omitzero"`
	Media         *guide.MediaRef `json:"media,omitempty"`
	Airings       int             `json:"airings"`
	NextAt        time.Time       `json:"next_at,omitzero" doc:"Its next airing"`
	Problem       string          `json:"problem,omitempty" doc:"Why it is still waiting"`
	Candidates    []Candidate     `json:"candidates"`
	Version       int64           `json:"version"`
	humakit.ETagField
}

// VersionOf is the source of the entity tag.
func (l Listing) VersionOf() any { return l.Version }

const listingColumns = `l.id, l.title, l.original_title, l.category, CASE WHEN l.year > 0 THEN l.year ELSE l.detail_year END, p.slug, l.match_status, l.confidence, l.evidence, l.match_provider, l.matched_at, l.version, m.id, m.kind, m.title, m.original_title, m.year, m.poster_url,
	(SELECT count(*) FROM airings a WHERE a.listing_id = l.id AND a.status = 'scheduled'), coalesce((SELECT min(a.start_at) FROM airings a WHERE a.listing_id = l.id AND a.status = 'scheduled' AND a.start_at > ?), 0),
	coalesce((SELECT j.last_error FROM enrich_jobs j WHERE j.kind = 'listing' AND j.subject = CAST(l.id AS TEXT)), '')`

const listingFrom = ` FROM listings l JOIN providers p ON p.id = l.provider_id LEFT JOIN media m ON m.id = l.media_id`

func scanListing(row func(...any) error) (l Listing, err error) {
	var evidence string
	var matched, next int64
	var id, year sql.NullInt64
	var kind, title, original, poster sql.NullString
	err = row(&l.ID, &l.Title, &l.OriginalTitle, &l.Category, &l.Year, &l.Provider, &l.Status, &l.Confidence, &evidence, &l.MatchedWith, &matched, &l.Version, &id, &kind, &title, &original, &year, &poster, &l.Airings, &next, &l.Problem)
	l.Evidence, l.Candidates = sqlq.List[Evidence](evidence), []Candidate{}
	if matched > 0 {
		l.DecidedAt = sqlitedb.FromMillis(matched)
	}
	if next > 0 {
		l.NextAt = sqlitedb.FromMillis(next)
	}
	if id.Valid {
		l.Media = &guide.MediaRef{ID: id.Int64, Kind: kind.String, Title: title.String, OriginalTitle: original.String, Year: int(year.Int64), PosterURL: poster.String}
	}
	return l, err
}

func (s *Service) listing(ctx context.Context, q sqlq.Querier, id int64) (Listing, error) {
	l, err := scanListing(q.QueryRowContext(ctx, `SELECT `+listingColumns+listingFrom+` WHERE l.id = ?`, s.now().UnixMilli(), id).Scan)
	if errors.Is(err, sql.ErrNoRows) {
		return l, apperr.New(apperr.CodeNotFound, "no such programme")
	}
	if err != nil {
		return l, err
	}
	l.Candidates, err = readCandidates(ctx, q, id)
	return l, err
}

func readCandidates(ctx context.Context, q sqlq.Querier, id int64) ([]Candidate, error) {
	rows, err := q.QueryContext(ctx, `SELECT provider, kind, external_id, title, original_title, year, overview, poster_url, confidence, evidence, conflicts, rejected FROM match_candidates WHERE listing_id = ? ORDER BY rejected, json_array_length(conflicts) > 0, confidence DESC, external_id`, id)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (c Candidate, err error) {
		var evidence, conflicts string
		err = r.Scan(&c.Provider, &c.Kind, &c.ExternalID, &c.Title, &c.OriginalTitle, &c.Year, &c.Overview, &c.PosterURL, &c.Confidence, &evidence, &conflicts, &c.Rejected)
		c.Evidence, c.Conflicts = sqlq.List[Evidence](evidence), sqlq.List[string](conflicts)
		return c, err
	})
	if list == nil {
		list = []Candidate{}
	}
	return list, err
}

// Listings returns a page of programmes by their match, what is on next
// first.
func (s *Service) Listings(ctx context.Context, sc channels.Scope, status, search, category string, page humakit.PageParams) (humakit.Page[Listing], error) {
	none := humakit.Page[Listing]{Items: []Listing{}}
	now := s.now().UnixMilli()
	var w sqlq.Where
	visible(&w, sc, "a.listing_id = l.id")
	if status != "" {
		w.Add("l.match_status = ?", status)
	} else {
		// News and the like was never looked for.
		w.Add("(l.match_status <> 'unmatched' OR l.matched_at > 0)")
	}
	if category != "" {
		w.Add("l.category = ?", category)
	}
	w.Words("l.search_key", normalize.Search(search))
	key, id, err := page.After()
	if err != nil {
		return none, err
	}
	order := "(CASE WHEN (SELECT 1 FROM airings a WHERE a.listing_id = l.id AND a.start_at > " + strconv.FormatInt(now, 10) + " LIMIT 1) THEN 0 ELSE 1 END)"
	if key != "" {
		k, err1 := strconv.Atoi(key)
		n, err2 := strconv.ParseInt(id, 10, 64)
		if err1 != nil || err2 != nil {
			return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
		}
		w.Add("("+order+", -l.id) > (?, ?)", k, -n)
	}
	size := page.Size()
	rows, err := s.st.Read().QueryContext(ctx, `SELECT `+listingColumns+listingFrom+w.SQL()+` ORDER BY `+order+`, l.id DESC LIMIT ?`, append(append([]any{now}, w.Args...), size+1)...)
	list, err := store.Collect(rows, err, func(r *sql.Rows) (Listing, error) { return scanListing(r.Scan) })
	if err != nil {
		return none, err
	}
	for i := range list {
		if list[i].Status == "ambiguous" {
			if list[i].Candidates, err = readCandidates(ctx, s.st.Read(), list[i].ID); err != nil {
				return none, err
			}
		}
	}
	return humakit.Paginate(list, size, func(l Listing) (string, string) {
		if l.NextAt.IsZero() {
			return "1", strconv.FormatInt(l.ID, 10)
		}
		return "0", strconv.FormatInt(l.ID, 10)
	}), nil
}

// visible keeps what the caller may see: something their channels scheduled.
func visible(w *sqlq.Where, sc channels.Scope, on string) {
	if sc.IDs == nil && sc.Since.IsZero() {
		return
	}
	var a sqlq.Where
	a.Add(on)
	sc.Filter(&a, "a.channel_id", "a.end_at")
	w.Add("EXISTS (SELECT 1 FROM airings a"+a.SQL()+")", a.Args...)
}

// Entry is a film or series in a list.
type Entry struct {
	guide.MediaRef
	Genres   []string      `json:"genres"`
	Overview string        `json:"overview,omitempty"`
	Anime    bool          `json:"anime,omitempty"`
	Airings  int           `json:"airings" doc:"In the time asked for"`
	NextAt   time.Time     `json:"next_at,omitzero" doc:"Its first airing in the time asked for"`
	Channel  *channels.Ref `json:"channel,omitempty" doc:"Where that is"`
}

// CatalogQuery selects films and series.
type CatalogQuery struct {
	Kind, Search, Genre string
	Year                int
	MinRating           float64
	MinVotes            int
	External            string // such as tmdb:603
	PersonID            int64
	From, To            time.Time // of an airing; zero: any
	Sort                string    // soonest, rating, title or year
}

// Catalog returns a page of films and series that channels schedule.
func (s *Service) Catalog(ctx context.Context, sc channels.Scope, q CatalogQuery, page humakit.PageParams) (humakit.Page[Entry], error) {
	none := humakit.Page[Entry]{Items: []Entry{}}
	var on, w sqlq.Where
	on.Add("a.status = 'scheduled' AND a.media_id IS NOT NULL")
	sc.Filter(&on, "a.channel_id", "a.end_at")
	if !q.From.IsZero() {
		on.Add("a.end_at > ? AND a.start_at > ?", q.From.UnixMilli(), q.From.Add(-24*time.Hour).UnixMilli())
	}
	if !q.To.IsZero() {
		on.Add("a.start_at < ?", q.To.UnixMilli())
	}
	if q.Kind != "" {
		w.Add("m.kind = ?", q.Kind)
	}
	if q.Genre != "" {
		w.Add("EXISTS (SELECT 1 FROM json_each(m.genres) WHERE value = ? COLLATE NOCASE)", q.Genre)
	}
	if q.Year > 0 {
		w.Add("m.year = ?", q.Year)
	}
	if q.MinRating > 0 {
		w.Add("r.value * 10 / r.scale >= ?", q.MinRating)
	}
	if q.MinVotes > 0 {
		w.Add("r.votes >= ?", q.MinVotes)
	}
	if namespace, id, ok := strings.Cut(q.External, ":"); ok {
		w.Add("m.id IN (SELECT owner_id FROM external_ids WHERE owner_kind = 'media' AND namespace = ? AND external_id = ?)", namespace, id)
	}
	if q.PersonID > 0 {
		w.Add("m.id IN (SELECT media_id FROM credits WHERE person_id = ?)", q.PersonID)
	}
	if key := normalize.Search(q.Search); key != "" {
		var t sqlq.Where
		t.Words("search_key", key)
		w.Add("m.id IN (SELECT media_id FROM media_titles"+t.SQL()+")", t.Args...)
	}
	// Every order is ascending in k, so that one cursor fits all.
	k := map[string]string{"": "x.next_at", "soonest": "x.next_at", "rating": "-coalesce(r.value * 10 / r.scale * min(1, coalesce(r.votes, 0) / 50.0), -1)", "title": "lower(m.title)", "year": "-m.year"}[q.Sort]
	key, id, err := page.After()
	if err != nil {
		return none, err
	}
	if key != "" {
		var at any = key
		if q.Sort != "title" {
			f, err := strconv.ParseFloat(key, 64)
			if err != nil {
				return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
			}
			at = f
		}
		n, err := strconv.ParseInt(id, 10, 64)
		if err != nil {
			return none, apperr.New(apperr.CodeInvalid, "the cursor is not one of this list")
		}
		w.Add("("+k+", m.id) > (?, ?)", at, n)
	}
	size := page.Size()
	args := append(slices.Clone(on.Args), w.With(size+1)...)
	// SQLite takes the bare channel_id from the row that has the minimum.
	rows, err := s.st.Read().QueryContext(ctx, `SELECT m.id, m.kind, m.title, m.original_title, m.year, m.poster_url, m.genres, m.overview, m.anime, r.source, r.value, r.scale, r.votes, x.n, x.next_at, CAST(`+k+` AS TEXT), `+channels.RefColumns+`
		FROM (SELECT a.media_id, count(*) n, min(a.start_at) next_at, a.channel_id FROM airings a`+on.SQL()+` GROUP BY a.media_id) x JOIN media m ON m.id = x.media_id JOIN channels c ON c.id = x.channel_id`+bestRating+w.SQL()+` ORDER BY `+k+`, m.id LIMIT ?`, args...)
	keys := map[int64]string{}
	list, err := store.Collect(rows, err, func(r *sql.Rows) (e Entry, err error) {
		var genres, k string
		var next int64
		var rt rating
		e.Channel = &channels.Ref{}
		err = r.Scan(append([]any{&e.ID, &e.Kind, &e.Title, &e.OriginalTitle, &e.Year, &e.PosterURL, &genres, &e.Overview, &e.Anime, &rt.source, &rt.value, &rt.scale, &rt.votes, &e.Airings, &next, &k}, e.Channel.Scan()...)...)
		e.Genres, e.NextAt, e.Rating = sqlq.List[string](genres), sqlitedb.FromMillis(next), rt.view()
		keys[e.ID] = k
		return e, err
	})
	if err != nil {
		return none, err
	}
	return humakit.Paginate(list, size, func(e Entry) (string, string) { return keys[e.ID], strconv.FormatInt(e.ID, 10) }), nil
}

const bestRating = ` LEFT JOIN media_ratings r ON r.media_id = m.id AND r.source = (SELECT source FROM media_ratings WHERE media_id = m.id ORDER BY coalesce(votes, 0) DESC, source LIMIT 1)`

type rating struct {
	source       sql.NullString
	value, scale sql.NullFloat64
	votes        sql.NullInt64
}

func (r rating) view() *guide.Rating {
	if !r.source.Valid {
		return nil
	}
	out := &guide.Rating{Source: r.source.String, Value: r.value.Float64, Scale: r.scale.Float64}
	if r.votes.Valid {
		n := int(r.votes.Int64)
		out.Votes = &n
	}
	return out
}

// Credit is a person's part.
type Credit struct {
	PersonID  int64  `json:"person_id"`
	Name      string `json:"name"`
	ImageURL  string `json:"image_url,omitempty"`
	Role      string `json:"role" enum:"actor,director,writer,creator,producer"`
	Character string `json:"character,omitempty"`
}

// Season of a series.
type Season struct {
	Number    int    `json:"number" doc:"0: specials"`
	Name      string `json:"name,omitempty"`
	Overview  string `json:"overview,omitempty"`
	PosterURL string `json:"poster_url,omitempty"`
	AirDate   string `json:"air_date,omitempty"`
	Episodes  int    `json:"episodes,omitempty"`
}

// ExternalID is an entry's number in another database.
type ExternalID struct {
	Namespace string `json:"namespace"`
	Entity    string `json:"entity" doc:"The same number of a movie and of a series are different entries"`
	Value     string `json:"value"`
}

// Media is a film or series.
type Media struct {
	guide.MediaRef
	OriginalLanguage string         `json:"original_language,omitempty"`
	ReleasedOn       string         `json:"released_on,omitempty"`
	Overview         string         `json:"overview,omitempty"`
	Tagline          string         `json:"tagline,omitempty"`
	RuntimeMin       int            `json:"runtime_minutes,omitempty"`
	Status           string         `json:"status,omitempty"`
	Certification    string         `json:"certification,omitempty"`
	Anime            bool           `json:"anime,omitempty"`
	Genres           []string       `json:"genres"`
	Keywords         []string       `json:"keywords"`
	Countries        []string       `json:"countries"`
	Companies        []string       `json:"companies"`
	BackdropURL      string         `json:"backdrop_url,omitempty"`
	Ratings          []guide.Rating `json:"ratings" doc:"Empty: no source has one, which is not a rating of zero"`
	Titles           []string       `json:"titles" doc:"Other titles it is known by"`
	ExternalIDs      []ExternalID   `json:"external_ids"`
	Credits          []Credit       `json:"credits"`
	Seasons          []Season       `json:"seasons"`
	Provider         string         `json:"provider" doc:"Where the details are from"`
	RefreshedAt      time.Time      `json:"refreshed_at"`
	Overrides        Overrides      `json:"overrides" doc:"What a person set; a refresh leaves it alone"`
	Version          int64          `json:"version"`
	humakit.ETagField
}

// VersionOf is the ETag source: only what a correction changes. A refresh
// raises Version and is no reason to refuse one. GET never answers 304 by it.
func (m Media) VersionOf() any { return m.Overrides }

// Get returns a film or series.
func (s *Service) Get(ctx context.Context, sc channels.Scope, id int64) (m Media, err error) {
	q := s.st.Read()
	var w sqlq.Where
	w.Add("m.id = ?", id)
	visible(&w, sc, "a.media_id = m.id")
	var genres, keywords, countries, companies, overrides string
	var refreshed int64
	var rt rating
	err = q.QueryRowContext(ctx, `SELECT m.id, m.kind, m.title, m.original_title, m.year, m.poster_url, m.original_language, m.released_on, m.overview, m.tagline, m.runtime_min, m.status, m.certification, m.anime, m.genres, m.keywords, m.countries, m.companies,
		m.backdrop_url, m.provider, m.refreshed_at, m.overrides, m.version, r.source, r.value, r.scale, r.votes FROM media m`+bestRating+w.SQL(), w.Args...).
		Scan(&m.ID, &m.Kind, &m.Title, &m.OriginalTitle, &m.Year, &m.PosterURL, &m.OriginalLanguage, &m.ReleasedOn, &m.Overview, &m.Tagline, &m.RuntimeMin, &m.Status, &m.Certification, &m.Anime, &genres, &keywords, &countries, &companies,
			&m.BackdropURL, &m.Provider, &refreshed, &overrides, &m.Version, &rt.source, &rt.value, &rt.scale, &rt.votes)
	if errors.Is(err, sql.ErrNoRows) {
		return m, apperr.New(apperr.CodeNotFound, "no such film or series")
	}
	if err != nil {
		return m, err
	}
	if err := json.Unmarshal([]byte(overrides), &m.Overrides); err != nil {
		return m, err
	}
	m.Rating, m.RefreshedAt = rt.view(), sqlitedb.FromMillis(refreshed)
	m.Genres, m.Keywords, m.Countries, m.Companies = sqlq.List[string](genres), sqlq.List[string](keywords), sqlq.List[string](countries), sqlq.List[string](companies)

	rows, err := q.QueryContext(ctx, `SELECT source, value, scale, votes FROM media_ratings WHERE media_id = ? ORDER BY source`, id)
	if m.Ratings, err = all(rows, err, func(r *sql.Rows) (guide.Rating, error) {
		var x rating
		err := r.Scan(&x.source, &x.value, &x.scale, &x.votes)
		return *x.view(), err
	}); err != nil {
		return m, err
	}
	rows, err = q.QueryContext(ctx, `SELECT DISTINCT title FROM media_titles WHERE media_id = ? AND title <> ? ORDER BY kind <> 'original', title LIMIT 60`, id, m.Title)
	if m.Titles, err = all(rows, err, func(r *sql.Rows) (t string, err error) { return t, r.Scan(&t) }); err != nil {
		return m, err
	}
	rows, err = q.QueryContext(ctx, `SELECT namespace, entity, external_id FROM external_ids WHERE owner_kind = 'media' AND owner_id = ? ORDER BY namespace, entity, external_id`, id)
	if m.ExternalIDs, err = all(rows, err, func(r *sql.Rows) (x ExternalID, err error) { return x, r.Scan(&x.Namespace, &x.Entity, &x.Value) }); err != nil {
		return m, err
	}
	rows, err = q.QueryContext(ctx, `SELECT p.id, p.name, p.image_url, c.role, c.character FROM credits c JOIN people p ON p.id = c.person_id WHERE c.media_id = ? ORDER BY c.role = 'actor', c.role, c.position, p.name`, id)
	if m.Credits, err = all(rows, err, func(r *sql.Rows) (c Credit, err error) {
		return c, r.Scan(&c.PersonID, &c.Name, &c.ImageURL, &c.Role, &c.Character)
	}); err != nil {
		return m, err
	}
	rows, err = q.QueryContext(ctx, `SELECT number, name, overview, poster_url, air_date, episodes FROM seasons WHERE media_id = ? AND provider = ? AND ordering = 'aired' ORDER BY number = 0, number`, id, m.Provider)
	m.Seasons, err = all(rows, err, func(r *sql.Rows) (x Season, err error) {
		return x, r.Scan(&x.Number, &x.Name, &x.Overview, &x.PosterURL, &x.AirDate, &x.Episodes)
	})
	return m, err
}

// all is store.Collect with an empty list for none.
func all[T any](rows *sql.Rows, err error, scan func(*sql.Rows) (T, error)) ([]T, error) {
	list, err := store.Collect(rows, err, scan)
	if list == nil {
		list = []T{}
	}
	return list, err
}

// Episode of a series.
type Episode struct {
	Season     int    `json:"season"`
	Number     int    `json:"number"`
	Title      string `json:"title,omitempty"`
	Overview   string `json:"overview,omitempty"`
	AirDate    string `json:"air_date,omitempty"`
	RuntimeMin int    `json:"runtime_minutes,omitempty"`
	ImageURL   string `json:"image_url,omitempty"`
	Airings    int    `json:"airings" doc:"How often it was scheduled on the tracked channels"`
}

// Episodes returns a season of a series. One that was not asked for yet is
// queued; ready is false until it is there.
func (s *Service) Episodes(ctx context.Context, sc channels.Scope, id int64, season int) (list []Episode, ready bool, err error) {
	m, err := s.Get(ctx, sc, id)
	if err != nil {
		return nil, false, err
	}
	var on sqlq.Where
	on.Add("a.episode_id = e.id AND a.status = 'scheduled'")
	sc.Filter(&on, "a.channel_id", "a.end_at")
	rows, err := s.st.Read().QueryContext(ctx, `SELECT e.season, e.number, e.title, e.overview, e.air_date, e.runtime_min, e.image_url, (SELECT count(*) FROM airings a`+on.SQL()+`) FROM episodes e WHERE e.media_id = ? AND e.provider = ? AND e.ordering = 'aired' AND e.season = ? ORDER BY e.number`,
		on.With(id, m.Provider, season)...)
	if list, err = all(rows, err, func(r *sql.Rows) (e Episode, err error) {
		return e, r.Scan(&e.Season, &e.Number, &e.Title, &e.Overview, &e.AirDate, &e.RuntimeMin, &e.ImageURL, &e.Airings)
	}); err != nil || len(list) > 0 || !slices.ContainsFunc(m.Seasons, func(x Season) bool { return x.Number == season }) {
		return list, true, err
	}
	return list, false, s.st.Tx(ctx, "media.ask_season", func(tx *sqlitedb.Tx) error {
		return s.enqueue(ctx, tx, jobSeason, seasonKey(id, int64(season)), PriorityNow)
	})
}

// Person has parts in films and series of the catalogue.
type Person struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	ImageURL string `json:"image_url,omitempty"`
	Titles   int    `json:"titles" doc:"Films and series of the catalogue with a part"`
}

// PersonDetail is a person with their parts.
type PersonDetail struct {
	Person
	Parts []Part `json:"parts"`
}

// Part is what a person did in a film or series.
type Part struct {
	Media     guide.MediaRef `json:"media"`
	Role      string         `json:"role"`
	Character string         `json:"character,omitempty"`
	NextAt    time.Time      `json:"next_at,omitzero" doc:"The next airing"`
}

// People finds people by name.
func (s *Service) People(ctx context.Context, sc channels.Scope, search string) ([]Person, error) {
	key := normalize.Search(search)
	if key == "" {
		return nil, apperr.New(apperr.CodeInvalid, "q needs a name")
	}
	var seen, w sqlq.Where
	seen.Add("c.person_id = p.id")
	visible(&seen, sc, "a.media_id = c.media_id")
	w.Words("p.search_key", key)
	rows, err := s.st.Read().QueryContext(ctx, `SELECT * FROM (SELECT p.id, p.name, p.image_url, (SELECT count(DISTINCT c.media_id) FROM credits c`+seen.SQL()+`) n FROM people p`+w.SQL()+`) WHERE n > 0 ORDER BY n DESC, name LIMIT 50`, append(seen.Args, w.Args...)...)
	return store.Collect(rows, err, func(r *sql.Rows) (p Person, err error) { return p, r.Scan(&p.ID, &p.Name, &p.ImageURL, &p.Titles) })
}

// Person returns one with what they are in.
func (s *Service) Person(ctx context.Context, sc channels.Scope, id int64) (p PersonDetail, err error) {
	var w, next sqlq.Where
	w.Add("c.person_id = ?", id)
	visible(&w, sc, "a.media_id = m.id")
	next.Add("a.media_id = m.id AND a.status = 'scheduled' AND a.end_at > ?", s.now().UnixMilli())
	sc.Filter(&next, "a.channel_id", "a.end_at")
	rows, err := s.st.Read().QueryContext(ctx, `SELECT m.id, m.kind, m.title, m.original_title, m.year, m.poster_url, c.role, c.character, coalesce((SELECT min(a.start_at) FROM airings a`+next.SQL()+`), 0) t FROM credits c JOIN media m ON m.id = c.media_id`+w.SQL()+` ORDER BY t = 0, t, m.year DESC, m.id`, append(next.Args, w.Args...)...)
	if p.Parts, err = store.Collect(rows, err, func(r *sql.Rows) (x Part, err error) {
		var at int64
		err = r.Scan(&x.Media.ID, &x.Media.Kind, &x.Media.Title, &x.Media.OriginalTitle, &x.Media.Year, &x.Media.PosterURL, &x.Role, &x.Character, &at)
		if at > 0 {
			x.NextAt = sqlitedb.FromMillis(at)
		}
		return x, err
	}); err != nil {
		return p, err
	}
	if len(p.Parts) == 0 {
		return p, apperr.New(apperr.CodeNotFound, "no such person")
	}
	seen := map[int64]bool{}
	for _, x := range p.Parts {
		seen[x.Media.ID] = true
	}
	p.Titles = len(seen)
	return p, s.st.Read().QueryRowContext(ctx, `SELECT id, name, image_url FROM people WHERE id = ?`, id).Scan(&p.ID, &p.Name, &p.ImageURL)
}

// Override sets the fields a person corrected; those left out go back to the
// provider's at the next refresh, which is queued.
func (s *Service) Override(ctx context.Context, id int64, in Overrides, check func(Media) error) (Media, error) {
	cur, err := s.Get(ctx, channels.Scope{}, id)
	if err != nil {
		return cur, err
	}
	if in.PosterURL != nil && *in.PosterURL != "" && !allowedText(*in.PosterURL) {
		return cur, apperr.New(apperr.CodeInvalid, "poster_url must be a picture of TMDB, TheTVDB or the Cover Art Archive")
	}
	raw, err := json.Marshal(in)
	if err != nil {
		return cur, err
	}
	err = s.st.Tx(ctx, "media.update", func(tx *sqlitedb.Tx) error {
		// Read again where nothing else can write. The check looks only at
		// what VersionOf covers.
		if check != nil {
			var stored string
			if err := tx.QueryRowContext(ctx, `SELECT overrides FROM media WHERE id = ?`, id).Scan(&stored); err != nil {
				return err
			}
			latest := Media{ID: id}
			if err := json.Unmarshal([]byte(stored), &latest.Overrides); err != nil {
				return err
			}
			if err := check(latest); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE media SET overrides = ?1, title = coalesce(?2, title), overview = coalesce(?3, overview), year = coalesce(?4, year), poster_url = coalesce(?5, poster_url), version = version + 1 WHERE id = ?6`,
			string(raw), in.Title, in.Overview, in.Year, in.PosterURL, id); err != nil {
			return err
		}
		if in.Title != nil {
			if err := addTitle(ctx, tx, id, metadata.Title{Text: *in.Title, Kind: "alternative"}); err != nil {
				return err
			}
		}
		if err := s.enqueue(ctx, tx, jobMedia, strconv.FormatInt(id, 10), PriorityNow); err != nil {
			return err
		}
		return s.st.Record(ctx, tx, store.Change{Kind: "media", Action: "update", ID: strconv.FormatInt(id, 10), Name: cur.Title, Details: map[string]any{"overrides": in}})
	})
	if err != nil {
		return cur, err
	}
	return s.Get(ctx, channels.Scope{}, id)
}

// MusicMatch is what is known about a track or artist beyond its name.
type MusicMatch struct {
	Status     string     `json:"status" enum:"pending,unmatched,automatic,ambiguous,manual,rejected,ignored,failed"`
	Confidence float64    `json:"confidence"`
	Evidence   []Evidence `json:"evidence"`
	ExternalID string     `json:"external_id,omitempty" doc:"In MusicBrainz: a recording or an artist"`
	Name       string     `json:"name,omitempty"`
	Album      string     `json:"album,omitempty"`
	ReleasedOn string     `json:"released_on,omitempty"`
	LengthMS   int        `json:"length_ms,omitempty"`
	ISRC       string     `json:"isrc,omitempty"`
	Country    string     `json:"country,omitempty"`
	ArtworkURL string     `json:"artwork_url,omitempty"`
}

// Music returns what is known about a track or artist.
func (s *Service) Music(ctx context.Context, kind string, id int64) (m MusicMatch, err error) {
	var evidence string
	err = s.st.Read().QueryRowContext(ctx, `SELECT status, confidence, evidence, external_id, name, album, released_on, length_ms, isrc, country, artwork_url FROM music_matches WHERE owner_kind = ? AND owner_id = ?`, kind, id).
		Scan(&m.Status, &m.Confidence, &evidence, &m.ExternalID, &m.Name, &m.Album, &m.ReleasedOn, &m.LengthMS, &m.ISRC, &m.Country, &m.ArtworkURL)
	if errors.Is(err, sql.ErrNoRows) {
		return MusicMatch{Status: "pending", Evidence: []Evidence{}}, nil
	}
	m.Evidence = sqlq.List[Evidence](evidence)
	return m, err
}

// DecideMusic accepts, refuses or resets what was found.
func (s *Service) DecideMusic(ctx context.Context, kind string, id int64, action string) (MusicMatch, error) {
	cur, err := s.Music(ctx, kind, id)
	if err != nil {
		return cur, err
	}
	if action == "accept" && cur.ExternalID == "" {
		return cur, apperr.New(apperr.CodeConflict, "nothing was found to accept")
	}
	err = s.st.Tx(ctx, "metadata.music_"+action, func(tx *sqlitedb.Tx) error {
		if action == "reset" {
			if _, err := tx.ExecContext(ctx, `DELETE FROM music_matches WHERE owner_kind = ? AND owner_id = ?`, kind, id); err != nil {
				return err
			}
			if err := s.enqueue(ctx, tx, kind, strconv.FormatInt(id, 10), PriorityNow); err != nil {
				return err
			}
		} else {
			m := musicMatch{status: map[string]string{"accept": "manual", "reject": "rejected", "ignore": "ignored"}[action], evidence: cur.Evidence}
			if action == "accept" {
				m.confidence, m.externalID, m.name, m.country, m.artwork = 1, cur.ExternalID, cur.Name, cur.Country, cur.ArtworkURL
				m.recording = metadata.Recording{Album: cur.Album, ReleasedOn: cur.ReleasedOn, Length: cur.LengthMS, ISRC: cur.ISRC}
			}
			if err := s.saveMusic(ctx, tx, kind, id, m, true); err != nil {
				return err
			}
		}
		return s.st.Record(ctx, tx, store.Change{Kind: "metadata", Action: "music_" + action, ID: kind + ":" + strconv.FormatInt(id, 10), Name: cur.Name})
	})
	if err != nil {
		return cur, err
	}
	return s.Music(ctx, kind, id)
}

// Queue is the state of the work for the metadata providers.
type Queue struct {
	Waiting  []QueueCount   `json:"waiting"`
	Failed   []QueueFailure `json:"failed" doc:"The latest that were given up"`
	Statuses map[string]int `json:"statuses" doc:"Films and series among the programmes, by the state of their match"`
	Media    map[string]int `json:"media" doc:"Entries of the catalogue by kind"`
	Music    map[string]int `json:"music" doc:"Tracks by the state of their match"`
	Tracks   int            `json:"tracks" doc:"Music tracks in all"`
}

// QueueCount is the waiting work of a kind.
type QueueCount struct {
	Kind   string    `json:"kind" enum:"listing,media,season,artist,track"`
	Count  int       `json:"count"`
	NextAt time.Time `json:"next_at"`
	Error  string    `json:"error,omitempty" doc:"Why some of it is waiting"`
}

// QueueFailure is work that was given up.
type QueueFailure struct {
	Kind    string `json:"kind"`
	Subject string `json:"subject"`
	Error   string `json:"error"`
}

// QueueStatus describes the queue.
func (s *Service) QueueStatus(ctx context.Context) (q Queue, err error) {
	db := s.st.Read()
	rows, err := db.QueryContext(ctx, `SELECT kind, count(*), min(next_at), max(last_error) FROM enrich_jobs WHERE state = 'queued' GROUP BY kind ORDER BY kind`)
	if q.Waiting, err = all(rows, err, func(r *sql.Rows) (c QueueCount, err error) {
		var at int64
		err = r.Scan(&c.Kind, &c.Count, &at, &c.Error)
		c.NextAt = sqlitedb.FromMillis(at)
		return c, err
	}); err != nil {
		return q, err
	}
	rows, err = db.QueryContext(ctx, `SELECT kind, subject, last_error FROM enrich_jobs WHERE state = 'failed' ORDER BY id DESC LIMIT 20`)
	if q.Failed, err = all(rows, err, func(r *sql.Rows) (f QueueFailure, err error) { return f, r.Scan(&f.Kind, &f.Subject, &f.Error) }); err != nil {
		return q, err
	}
	for _, x := range []struct {
		into  *map[string]int
		query string
	}{
		{&q.Statuses, `SELECT match_status, count(*) FROM listings WHERE category IN ('movie', 'series') OR external_kind <> '' GROUP BY 1`},
		{&q.Media, `SELECT kind, count(*) FROM media GROUP BY 1`},
		{&q.Music, `SELECT status, count(*) FROM music_matches WHERE owner_kind = 'track' GROUP BY 1`},
	} {
		*x.into = map[string]int{}
		rows, err := db.QueryContext(ctx, x.query)
		if _, err := store.Collect(rows, err, func(r *sql.Rows) (v struct{}, err error) {
			var k string
			var n int
			err = r.Scan(&k, &n)
			(*x.into)[k] = n
			return v, err
		}); err != nil {
			return q, err
		}
	}
	return q, db.QueryRowContext(ctx, `SELECT count(*) FROM tracks WHERE kind = 'music'`).Scan(&q.Tracks)
}

// Find searches a provider by hand.
func (s *Service) Find(ctx context.Context, providerType, kind, title string, year int) ([]Candidate, error) {
	cfg, err := Settings.Get(ctx, s.st.Read())
	if err != nil {
		return nil, err
	}
	types := cfg.typesFor(kind)
	if providerType != "" {
		types = []string{providerType}
	}
	list, err := s.usable(ctx, types)
	if err != nil {
		return nil, apperr.New(apperr.CodeConflict, "No metadata provider can be asked now: %s. Check them in the settings.", err)
	}
	p := list[0]
	src, ok := p.client.(metadata.VideoSource)
	if !ok {
		return nil, apperr.New(apperr.CodeInvalid, "%s has no films and series", p.Name)
	}
	q := metadata.Query{Kind: kind, Title: strings.TrimSpace(title), Year: year, Language: cfg.Languages[0]}
	found, err := ask(ctx, s, p, "find|"+kind+"|"+normalize.Key(title)+"|"+strconv.Itoa(year)+"|"+q.Language, time.Hour, func() ([]metadata.Candidate, error) { return src.Search(ctx, q) })
	if err != nil {
		return nil, apperr.New(apperr.CodeUnavailable, "%s could not be asked: %s", p.Name, err)
	}
	out := []Candidate{}
	for _, c := range found {
		x := score(Subject{Kind: kind, Title: title, Year: year}, c, p.Type, nil)
		out = append(out, Candidate{Provider: p.Type, Kind: c.Kind, ExternalID: c.ID, Title: c.Title, OriginalTitle: c.OriginalTitle, Year: c.Year, Overview: c.Overview, PosterURL: c.PosterURL, Confidence: x.Confidence, Evidence: x.Evidence, Conflicts: x.Conflicts})
	}
	return out, nil
}

// Genres lists those of the catalogue.
func (s *Service) Genres(ctx context.Context) ([]string, error) {
	rows, err := s.st.Read().QueryContext(ctx, `SELECT DISTINCT value FROM media, json_each(media.genres) ORDER BY value`)
	return store.Collect(rows, err, func(r *sql.Rows) (g string, err error) { return g, r.Scan(&g) })
}
