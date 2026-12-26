package media

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
)

// Evidence is one reason for or against a match.
type Evidence struct {
	Signal string  `json:"signal" doc:"Such as title, original_title, year, director, actors or country"`
	Detail string  `json:"detail"`
	Weight float64 `json:"weight" doc:"What it adds to the confidence"`
}

// Subject is what is known about a programme from its broadcaster.
type Subject struct {
	Kind          string
	Title         string
	OriginalTitle string
	Year          int
	Countries     []string
	Directors     []string
	Actors        []string
}

// Weights of the signals. A title alone never reaches the default threshold
// of 0.85: many films share one.
const (
	weightTitle    = 0.60
	weightOriginal = 0.15 // a second title that fits
	weightYear     = 0.25
	weightNearYear = 0.12 // a premiere in another country, a year later
	weightStarted  = 0.08 // a series that had begun by then
	weightDirector = 0.20
	weightActor    = 0.10 // each, at most two
	weightCountry  = 0.05

	minSimilar = 0.8 // titles less alike are different titles
)

// Scored is a candidate with its confidence and the reasons.
type Scored struct {
	metadata.Candidate
	Provider   string
	Confidence float64
	Evidence   []Evidence
	Conflicts  []string // each alone keeps it from being accepted
}

func (s *Scored) add(signal, detail string, weight float64) {
	s.Evidence = append(s.Evidence, Evidence{signal, detail, math.Round(weight*100) / 100})
	s.Confidence += weight
}

// score compares a candidate with the subject. details, when known, adds
// people, countries and more titles.
func score(sub Subject, c metadata.Candidate, provider string, details *metadata.Details) Scored {
	s := Scored{Candidate: c, Provider: provider, Evidence: []Evidence{}, Conflicts: []string{}}
	titles := append([]string{c.Title, c.OriginalTitle}, c.Titles...)
	if details != nil {
		for _, t := range details.Titles {
			titles = append(titles, t.Text)
		}
	}
	name, a := closest(sub.Title, titles)
	other, b := "", 0.0
	if sub.OriginalTitle != "" && normalize.Search(sub.OriginalTitle) != normalize.Search(sub.Title) {
		other, b = closest(sub.OriginalTitle, titles)
	}
	switch {
	case a >= minSimilar && b >= minSimilar:
		s.add("title", quoted(name, a), weightTitle*max(a, b))
		s.add("original_title", quoted(other, b), weightOriginal*min(a, b))
	case a >= minSimilar:
		s.add("title", quoted(name, a), weightTitle*a)
	case b >= minSimilar:
		s.add("original_title", quoted(other, b), weightTitle*b)
	default:
		s.Conflicts = append(s.Conflicts, "No title is alike.")
	}
	if x, y := number(sub.Title), number(name); a >= minSimilar && a < 1 && x != y {
		s.Conflicts = append(s.Conflicts, "The titles have different numbers.")
	}
	s.year(sub, c.Year)
	if details != nil {
		s.people(sub, details)
		if slices.ContainsFunc(sub.Countries, func(x string) bool { return slices.Contains(details.Countries, x) }) {
			s.add("country", "The same country of origin", weightCountry)
		}
	}
	s.Confidence = math.Round(min(max(s.Confidence, 0), 1)*1000) / 1000
	return s
}

func quoted(title string, similar float64) string {
	if similar == 1 {
		return "“" + title + "” is the same"
	}
	return "“" + title + "” is alike"
}

func (s *Scored) year(sub Subject, year int) {
	if sub.Year == 0 || year == 0 {
		return
	}
	diff := year - sub.Year
	switch {
	case diff == 0:
		s.add("year", strconv.Itoa(year)+" is the same", weightYear)
	case sub.Kind == metadata.Show && diff < 0:
		// Broadcasters give the year of the season.
		s.add("year", "It began in "+strconv.Itoa(year)+", before "+strconv.Itoa(sub.Year), weightStarted)
	case diff == 1 || diff == -1:
		s.add("year", strconv.Itoa(year)+" is one year apart", weightNearYear)
	default:
		s.Conflicts = append(s.Conflicts, "It is from "+strconv.Itoa(year)+", not "+strconv.Itoa(sub.Year)+".")
	}
}

func (s *Scored) people(sub Subject, d *metadata.Details) {
	var directors, all []string
	for _, c := range d.Credits {
		if c.Role == "director" || c.Role == "creator" {
			directors = append(directors, c.Name)
		}
		all = append(all, c.Name)
	}
	if len(sub.Directors) > 0 && len(directors) > 0 {
		if n := common(sub.Directors, directors); len(n) > 0 {
			s.add("director", strings.Join(n, ", "), weightDirector)
		} else if sub.Kind == metadata.Movie {
			s.Conflicts = append(s.Conflicts, "Another director: "+strings.Join(directors, ", ")+".")
		}
	}
	if n := common(sub.Actors, all); len(n) > 0 {
		s.add("actors", strings.Join(n, ", "), weightActor*float64(min(len(n), 2)))
	}
}

// common returns the names of a that b has too. Broadcasters adapt names to
// their language ("Bredas Pitas"), so a few letters may differ.
func common(a, b []string) (out []string) {
	for _, x := range a {
		if slices.ContainsFunc(b, func(y string) bool { return similar(normalize.Search(x), normalize.Search(y)) >= 0.75 }) {
			out = append(out, x)
		}
	}
	return out
}

func closest(title string, list []string) (best string, value float64) {
	key := normalize.Search(title)
	if key == "" {
		return "", 0
	}
	for _, t := range list {
		if v := similar(key, normalize.Search(t)); v > value {
			best, value = t, v
		}
	}
	return best, value
}

var digits = regexp.MustCompile(`\b([0-9]+|ii|iii|iv|v|vi|vii|viii|ix|x)\b`)

func number(title string) string {
	return strings.Join(digits.FindAllString(normalize.Search(title), -1), " ")
}

// similar is 1 for equal keys, down to 0. It is the share of letters that do
// not have to change.
func similar(a, b string) float64 {
	if a == b {
		return 1
	}
	x, y := []rune(a), []rune(b)
	longest := max(len(x), len(y))
	// Short titles must be equal: "Up" and "Us" are nothing alike.
	if min(len(x), len(y)) < 5 || longest > 300 {
		return 0
	}
	row := make([]int, len(y)+1)
	for j := range row {
		row[j] = j
	}
	for i := range x {
		last := row[0]
		row[0] = i + 1
		for j := range y {
			cost := last
			if x[i] != y[j] {
				cost++
			}
			last = row[j+1]
			row[j+1] = min(cost, row[j]+1, last+1)
		}
	}
	return min(1-float64(row[len(y)])/float64(longest), 0.99)
}

// Decision is what comes out of scoring.
type decision struct {
	status string
	best   *Scored
}

// ambiguousFrom is the least confidence worth showing a person.
const ambiguousFrom = 0.45

// decide sorts the candidates and accepts the best one only when it is
// confident, without a conflict, and clearly ahead of the next.
func decide(list []Scored, accept, separation float64) decision {
	slices.SortStableFunc(list, func(a, b Scored) int {
		return cmp.Or(cmp.Compare(min(1, len(a.Conflicts)), min(1, len(b.Conflicts))), cmp.Compare(b.Confidence, a.Confidence), cmp.Compare(b.Popularity, a.Popularity), cmp.Compare(a.ID, b.ID))
	})
	if len(list) == 0 || list[0].Confidence < ambiguousFrom || len(list[0].Conflicts) > 0 && list[0].Confidence < accept {
		return decision{status: "unmatched"}
	}
	best := &list[0]
	if len(best.Conflicts) > 0 || best.Confidence < accept {
		return decision{"ambiguous", best}
	}
	if len(list) > 1 && len(list[1].Conflicts) == 0 && best.Confidence-list[1].Confidence < separation {
		return decision{"ambiguous", best}
	}
	return decision{"automatic", best}
}
