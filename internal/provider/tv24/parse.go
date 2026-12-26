package tv24

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// TV24 gives a title and a text. Some broadcasters write that text to a
// pattern; what follows reads it, and leaves a field empty when in doubt.
// Examples:
//
//	Drama. 2005 m. Rež. Christian Carion. Vaid. Diane Kruger. Prancūzija. N-14.
//	Kriminalinis serialas. 2020 m. Vokietija. N-7. 18/8 s.
//
// The patterns are Lithuanian, plus what is common in Latvian and Estonian
// titles. A new market is a new row in these tables.
var (
	yearRE     = regexp.MustCompile(`(?:^|[\s.,])((?:19|20)\d\d)(?:\s*[-–]\s*(?:19|20)\d\d)?\s*m\.`)
	lastYearRE = regexp.MustCompile(`[.\s]((?:19|20)\d\d)\s*$`)
	seasonEpRE = regexp.MustCompile(`(?:^|[\s.])(\d{1,3})/(\d{1,4})\s*s\.`)
	episodeRE  = regexp.MustCompile(`(?:^|[.\s])(\d{1,4})\s*(?:s|d)\.(?:\s|$)`)
	ageRE      = regexp.MustCompile(`(?:^|[\s.,(])(N-(?:7|14|16|18)|S)\.?(?:[\s.,)]|$)`)
	peopleRE   = regexp.MustCompile(`(?:^|[.\s])(Rež|Režisierius|Režisierė|Vaid|Vaidina)\.?\s+`)
	titleEpRE  = regexp.MustCompile(`\s*\((\d{1,4})\)\s*$`)
	seasonRE   = regexp.MustCompile(`(?i)[.,]?\s+(\d{1,2})\.\s*(?:sezona|sezonas|hooaeg)$`)
	noteRE     = regexp.MustCompile(`(?i)\s*\((?:subtitruota|su vertimu[^)]*|su garsiniu[^)]*|oriģinālvalodas izvēle|kordus|kartojimas|tiesiogiai|pakartojums)\)`)
	prefixRE   = regexp.MustCompile(`^(?:KINO [\p{Lu}]+|[\p{Lu}]+ KINAS|PREMJERA)[.:!]?\s+(\S.*)$`)
	kindTailRE = regexp.MustCompile(`(?i)\.\s+(?:animācijas seriāls|ģimenes filma|mākslas filma|dokumentāla filma|dokumentālu filmu seriāls[^.]*)$`)
	repeatRE   = regexp.MustCompile(`(?i)\((?:kordus|kartojimas|pakartojums)\)|\s\*$`)
	liveRE     = regexp.MustCompile(`(?i)tiesioginė transliacija|\(tiesiogiai\)|tiešraide|otseülekanne`)
	premiereRE = regexp.MustCompile(`(?i)^premjera\b|\(premjera\)`)
)

// words decide a category from the first sentence of a text, or the title. The
// first match wins, so narrower words come first.
var words = []struct {
	category string
	re       *regexp.Regexp
}{
	{provider.OffAir, regexp.MustCompile(`(?i)^(?:programos pabaiga|valstybės himnas|.*respublikos himnas|latvijas valsts himna|raidījumu beigas|saateaja lõpp)$`)},
	{provider.Children, regexp.MustCompile(`(?i)animacin\S* serial|animācijas seriāls|\bvaikams\b|animasari`)},
	{provider.Documentary, regexp.MustCompile(`(?i)dokument`)},
	{provider.Series, regexp.MustCompile(`(?i)serial|seriāls|telenovel|\bsari\b`)},
	{provider.News, regexp.MustCompile(`(?i)^(?:žinios|panorama|panorāma|dienos ziņas|laika ziņas|.*\bziņas\b|orai|uudised|aktuaalne kaamera|labas rytas|laba diena|dienos tema)|informacin|aktualij|\bžinių\b.*(?:laida|programa)`)},
	{provider.Sports, regexp.MustCompile(`(?i)^sport|krepšin|futbol|lengvosios atletikos|rungtyn|\bsporto\b|čempionat`)},
	{provider.Movie, regexp.MustCompile(`(?i)(?:^|\s)(?:filmas|filma|drama|komedija|trileris|veiksmo|siaubo|melodrama|detektyvas|vesternas|mängufilm)(?:[\s.,]|$)`)},
	{provider.Music, regexp.MustCompile(`(?i)koncert|muzikin|kontsert`)},
	{provider.Entertainment, regexp.MustCompile(`(?i)pramogin|humoristin|žaidimas|viktorina|pokalbių|šou\b|gyvenimo būdo|programa|laida|žurnalas|publicist|kultūros`)},
}

var movieForm = regexp.MustCompile(`(?i)\bfilmas\b|\bfilma\b`)

// describe fills in what the title and text of a say.
func describe(a *provider.Airing) {
	text := normalize.Display(a.Description)
	a.Description = text
	name := normalize.Display(a.Title)

	a.Repeat = repeatRE.MatchString(name)
	a.Live = liveRE.MatchString(name) || liveRE.MatchString(text)
	a.Premiere = premiereRE.MatchString(name)
	name = strings.TrimSpace(strings.TrimSuffix(noteRE.ReplaceAllString(name, ""), "*"))
	tail := kindTailRE.FindString(name)
	name = strings.TrimSpace(strings.TrimSuffix(name, tail))
	if m := titleEpRE.FindStringSubmatch(name); m != nil {
		// "(1984)" is more likely a year than an episode.
		if n := number(m[1]); n > 0 && (n < 1900 || n > 2100) {
			a.Episode = &n
			name = name[:len(name)-len(m[0])]
		}
	}
	if m := seasonRE.FindStringSubmatch(name); m != nil {
		if n := number(m[1]); n > 0 {
			a.Season = &n
			name = name[:len(name)-len(m[0])]
		}
	}
	if m := prefixRE.FindStringSubmatch(name); m != nil {
		name = m[1]
	}
	if a.Name = strings.TrimSpace(name); a.Name == "" {
		a.Name = normalize.Display(a.Title)
	}

	structured := yearRE.MatchString(text)
	if m := yearRE.FindStringSubmatch(text); m != nil {
		a.Year = number(m[1])
	} else if m := lastYearRE.FindStringSubmatch(text); m != nil {
		a.Year = number(m[1])
	}
	if m := seasonEpRE.FindStringSubmatch(text); m != nil {
		s, e := number(m[1]), number(m[2])
		a.Season, a.Episode = &s, &e
	} else if m := episodeRE.FindStringSubmatch(text); m != nil && structured && a.Episode == nil {
		e := number(m[1])
		a.Episode = &e
	}
	if m := ageRE.FindStringSubmatch(text); m != nil && (structured || m[1] != "S") {
		// "S. 3/4 s." is the season, not the age mark S.
		if m[1] != "S" {
			a.AgeRating = m[1]
		}
	}
	a.Directors = people(text, "Rež", 5)
	a.Actors = people(text, "Vaid", 12)
	a.Countries = countries(text)

	first, _, _ := strings.Cut(text, ".")
	if len(first) > 100 {
		first = "" // prose, not a genre
	}
	a.Category = category(a, first, tail)
	if structured || a.Category != provider.Unknown && len(strings.Fields(first)) <= 4 {
		a.Genre = first
	}
}

func category(a *provider.Airing, first, tail string) string {
	if words[0].re.MatchString(a.Name) {
		return provider.OffAir
	}
	// The source's own link is better than any word, but it calls every
	// recurring programme a series, the news too.
	if a.ExternalKind == provider.Movie {
		return provider.Movie
	}
	for _, text := range []string{first, tail, a.Name} {
		if text == "" {
			continue
		}
		for _, w := range words[1:] {
			if !w.re.MatchString(text) {
				continue
			}
			// A title that happens to hold a word such as "drama" is not one.
			if text == a.Name && w.category != provider.News && w.category != provider.Sports {
				continue
			}
			if w.category == provider.Series && movieForm.MatchString(text) {
				continue
			}
			return w.category
		}
	}
	switch {
	case a.ExternalKind == provider.Series, a.Season != nil:
		return provider.Series
	case len(a.Directors) > 0 && len(a.Actors) > 0 && a.Episode == nil:
		return provider.Movie
	}
	return provider.Unknown
}

// people returns the names after a label such as "Rež.", up to the full stop
// that ends the list. Initials ("J. Smith") do not end it.
func people(text, label string, most int) []string {
	out := []string{}
	for _, m := range peopleRE.FindAllStringSubmatchIndex(text, -1) {
		if !strings.HasPrefix(text[m[2]:m[3]], label) {
			continue
		}
		rest := text[m[1]:]
		end := len(rest)
		for i := 0; i < len(rest); i++ {
			if rest[i] != '.' {
				continue
			}
			word := rest[strings.LastIndexAny(rest[:i], " ,")+1 : i]
			if len([]rune(word)) > 1 && !strings.EqualFold(word, "jr") && !strings.EqualFold(word, "dr") {
				end = i
				break
			}
		}
		if end == len(rest) && len([]rune(text)) >= cut {
			// The source cut the text here: the last name may be half a name.
			end = max(strings.LastIndexByte(rest, ','), 0)
		}
		list := strings.ReplaceAll(rest[:end], " ir ", ", ")
		for p := range strings.SplitSeq(list, ",") {
			p = strings.TrimSpace(strings.TrimSuffix(strings.TrimSpace(p), " kti"))
			if n := len(strings.Fields(p)); p != "" && n <= 5 && len(p) <= 80 && len(out) < most {
				out = append(out, p)
			}
		}
		break
	}
	return out
}

// cut is about how many letters of a text the source passes on.
const cut = 195

// countryNames are ISO 3166 codes of countries as Lithuanian listings write
// them.
var countryNames = map[string]string{
	"jav": "US", "didžioji britanija": "GB", "jungtinė karalystė": "GB", "prancūzija": "FR", "vokietija": "DE", "italija": "IT", "ispanija": "ES",
	"lietuva": "LT", "latvija": "LV", "estija": "EE", "lenkija": "PL", "švedija": "SE", "norvegija": "NO", "danija": "DK", "suomija": "FI",
	"islandija": "IS", "belgija": "BE", "nyderlandai": "NL", "olandija": "NL", "šveicarija": "CH", "austrija": "AT", "čekija": "CZ", "slovakija": "SK",
	"vengrija": "HU", "rumunija": "RO", "bulgarija": "BG", "graikija": "GR", "turkija": "TR", "ukraina": "UA", "rusija": "RU", "japonija": "JP",
	"kinija": "CN", "pietų korėja": "KR", "indija": "IN", "kanada": "CA", "australija": "AU", "naujoji zelandija": "NZ", "meksika": "MX",
	"brazilija": "BR", "argentina": "AR", "airija": "IE", "portugalija": "PT", "kroatija": "HR", "serbija": "RS", "slovėnija": "SI",
	"sakartvelas": "GE", "gruzija": "GE", "izraelis": "IL", "pietų afrika": "ZA", "liuksemburgas": "LU", "kolumbija": "CO", "čilė": "CL",
	"honkongas": "HK", "tailandas": "TH", "malta": "MT",
}

// countries reads a sentence made of nothing but country names.
func countries(text string) []string {
	for sentence := range strings.SplitSeq(text, ".") {
		var out []string
		for name := range strings.SplitSeq(sentence, ",") {
			code := countryNames[strings.ToLower(strings.TrimSpace(name))]
			if code == "" {
				out = nil
				break
			}
			out = append(out, code)
		}
		if len(out) > 0 {
			return out
		}
	}
	return []string{}
}

func number(s string) int {
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0
	}
	return n
}
