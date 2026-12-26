// Package watch tells people when something they wait for is scheduled or
// played: watchlists, what they matched, and reminders.
package watch

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/aurimasniekis/go-x/apperr"

	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
)

// What a watchlist looks at.
const (
	Television = "television"
	Radio      = "radio"
)

// Rule says what to watch for.
type Rule struct {
	Target      string      `json:"target" enum:"television,radio"`
	Match       string      `json:"match,omitempty" enum:"all,any" doc:"Whether all conditions must hold, or one is enough. Default: all"`
	Conditions  []Condition `json:"conditions" minItems:"1" maxItems:"20"`
	Channels    []string    `json:"channels,omitempty" maxItems:"200" doc:"Only these channels, by slug or ID; empty: every one"`
	LeadMinutes []int       `json:"lead_minutes,omitempty" maxItems:"5" doc:"Television: remind this long before the start, such as 60 and 10"`
	// CooldownMinutes keeps repeats quiet.
	CooldownMinutes int `json:"cooldown_minutes,omitempty" minimum:"0" maximum:"525600" doc:"After a match, stay quiet about the same programme or track this long"`
}

// Condition is one test. Several values mean any of them.
type Condition struct {
	Field  string   `json:"field" enum:"title,category,genre,person,media,rating,year,live,premiere,time,weekday,tag,artist,track" doc:"media: the ID of a film or series. rating: of 10. time: local, such as 18:00-23:30. weekday: 1 is Monday. tag: of the channel. artist and track: for radio"`
	Op     string   `json:"op,omitempty" enum:"is,contains,at_least,at_most" doc:"Default: is"`
	Values []string `json:"values,omitempty" maxItems:"50" doc:"Any of these; none for live and premiere"`
	Not    bool     `json:"not,omitempty" doc:"The opposite"`
}

type fieldRule struct {
	targets []string
	ops     []string
	valid   func(string) bool
	free    bool // needs no value
}

var clockRange = regexp.MustCompile(`^([01][0-9]|2[0-3]):[0-5][0-9]-([01][0-9]|2[0-3]):[0-5][0-9]$`)

func isNumber(s string) bool { _, err := strconv.ParseFloat(s, 64); return err == nil }

func hasLetters(s string) bool { return normalize.Search(s) != "" }

func fields() map[string]fieldRule {
	tv, radio, both := []string{Television}, []string{Radio}, []string{Television, Radio}
	is, text, amount := []string{"is"}, []string{"is", "contains"}, []string{"is", "at_least", "at_most"}
	return map[string]fieldRule{
		"title":    {tv, text, hasLetters, false},
		"category": {tv, is, func(s string) bool { return slices.Contains(provider.Categories(), s) }, false},
		"genre":    {tv, is, hasLetters, false},
		"person":   {tv, is, hasLetters, false},
		"media":    {tv, is, func(s string) bool { _, err := strconv.ParseInt(s, 10, 64); return err == nil }, false},
		"rating":   {tv, []string{"at_least", "at_most"}, isNumber, false},
		"year":     {tv, amount, isNumber, false},
		"live":     {tv, is, nil, true},
		"premiere": {tv, is, nil, true},
		"time":     {both, is, clockRange.MatchString, false},
		"weekday":  {both, is, func(s string) bool { return len(s) == 1 && s >= "1" && s <= "7" }, false},
		"tag":      {both, is, func(s string) bool { return s != "" }, false},
		"artist":   {radio, text, hasLetters, false},
		"track":    {radio, text, hasLetters, false},
	}
}

// Validate completes the defaults and says what is wrong.
func (r *Rule) Validate() error {
	var check apperr.Validation
	if r.Match == "" {
		r.Match = "all"
	}
	check.Check(r.Target == Television || r.Target == Radio, "rule.target", "must be television or radio")
	check.Check(len(r.Conditions) > 0, "rule.conditions", "needs at least one")
	known := fields()
	for i := range r.Conditions {
		c := &r.Conditions[i]
		at := fmt.Sprintf("rule.conditions[%d]", i)
		f, ok := known[c.Field]
		if !ok || !slices.Contains(f.targets, r.Target) {
			check.Check(false, at+".field", "is not something to watch for on %s", r.Target)
			continue
		}
		if c.Op == "" {
			c.Op = f.ops[0]
		}
		check.Check(slices.Contains(f.ops, c.Op), at+".op", "must be %s", strings.Join(f.ops, " or "))
		check.Check(f.free || len(c.Values) > 0, at+".values", "needs a value")
		for _, v := range c.Values {
			check.Check(f.valid == nil || f.valid(v), at+".values", "%q does not fit", v)
		}
	}
	check.Check(r.Target == Television || len(r.LeadMinutes) == 0, "rule.lead_minutes", "are for television: nobody knows what a station plays next")
	for _, m := range r.LeadMinutes {
		check.Check(m >= 1 && m <= 7*24*60, "rule.lead_minutes", "must be 1 minute to 7 days")
	}
	slices.Sort(r.LeadMinutes)
	r.LeadMinutes = slices.Compact(r.LeadMinutes)
	return check.Err()
}

// Verdict is the outcome of a rule. A rule does not guess: what cannot be
// said yet is Pending, and what will not be known is Insufficient.
type Verdict string

// Verdicts.
const (
	Matched      Verdict = "matched"
	NoMatch      Verdict = "no_match"
	Pending      Verdict = "pending_metadata"
	Insufficient Verdict = "insufficient_information"
)

// Facts are what is known about an airing or playback.
type Facts struct {
	ChannelID  string
	Tags       []string
	StartAt    time.Time // in the channel's zone
	Titles     []string
	Category   string
	Genres     []string
	People     []string
	MediaID    int64
	Rating     *float64 // of 10
	Year       int
	Live       bool
	Premiere   bool
	Artist     string
	Track      string
	Waiting    bool // its film or series is still being looked for
	HasDetails bool // it is known
}

// Evaluate applies the rule. channels are the resolved IDs of r.Channels.
func (r Rule) Evaluate(f Facts, channels []string) Verdict {
	if len(channels) > 0 && !slices.Contains(channels, f.ChannelID) {
		return NoMatch
	}
	seen := map[Verdict]bool{}
	for _, c := range r.Conditions {
		v := c.evaluate(f)
		if c.Not {
			switch v {
			case Matched:
				v = NoMatch
			case NoMatch:
				v = Matched
			case Pending, Insufficient:
			}
		}
		seen[v] = true
	}
	order := []Verdict{NoMatch, Pending, Insufficient, Matched}
	if r.Match == "any" {
		order = []Verdict{Matched, Pending, Insufficient, NoMatch}
	}
	for _, v := range order {
		if seen[v] {
			return v
		}
	}
	return NoMatch
}

func when(ok bool) Verdict {
	if ok {
		return Matched
	}
	return NoMatch
}

// unknown is the verdict on something only metadata could say.
func (f Facts) unknown() Verdict {
	if f.Waiting {
		return Pending
	}
	return Insufficient
}

func (c Condition) evaluate(f Facts) Verdict {
	switch c.Field {
	case "title":
		if c.text(f.Titles) {
			return Matched
		}
		if f.Waiting {
			return Pending // it can have another title in the catalogue
		}
		return NoMatch
	case "artist":
		return when(c.text([]string{f.Artist}))
	case "track":
		return when(c.text([]string{f.Track}))
	case "category":
		return when(slices.Contains(c.Values, f.Category))
	case "genre", "person":
		known := f.Genres
		if c.Field == "person" {
			known = f.People
		}
		switch {
		case c.text(known):
			return Matched
		case f.HasDetails:
			return NoMatch
		}
		return f.unknown()
	case "media":
		if f.MediaID == 0 {
			if f.Waiting {
				return Pending
			}
			return NoMatch
		}
		return when(slices.Contains(c.Values, strconv.FormatInt(f.MediaID, 10)))
	case "rating":
		if f.Rating == nil {
			return f.unknown()
		}
		return when(c.amount(*f.Rating))
	case "year":
		if f.Year == 0 {
			return f.unknown()
		}
		return when(c.amount(float64(f.Year)))
	case "live":
		return when(f.Live)
	case "premiere":
		return when(f.Premiere)
	case "weekday":
		return when(slices.Contains(c.Values, strconv.Itoa((int(f.StartAt.Weekday())+6)%7+1)))
	case "time":
		now := f.StartAt.Format("15:04")
		return when(slices.ContainsFunc(c.Values, func(v string) bool {
			from, to, _ := strings.Cut(v, "-")
			if from <= to {
				return now >= from && now <= to
			}
			return now >= from || now <= to // over midnight
		}))
	case "tag":
		return when(slices.ContainsFunc(c.Values, func(v string) bool { return slices.Contains(f.Tags, v) }))
	}
	return NoMatch
}

func (c Condition) text(list []string) bool {
	for _, v := range c.Values {
		want := normalize.Search(v)
		for _, t := range list {
			key := normalize.Search(t)
			// Whole words: "Up" is not in "Superman".
			if key == want || c.Op == "contains" && strings.Contains(" "+key+" ", " "+want+" ") {
				return true
			}
		}
	}
	return false
}

func (c Condition) amount(v float64) bool {
	return slices.ContainsFunc(c.Values, func(text string) bool {
		x, err := strconv.ParseFloat(text, 64)
		switch {
		case err != nil:
			return false
		case c.Op == "at_least":
			return v >= x
		case c.Op == "at_most":
			return v <= x
		}
		return v == x
	})
}
