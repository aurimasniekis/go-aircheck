package media

import (
	"testing"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
)

func film(id, title, original string, year int, popular float64) metadata.Candidate {
	return metadata.Candidate{Kind: metadata.Movie, ID: id, Title: title, OriginalTitle: original, Year: year, Popularity: popular}
}

func TestDecide(t *testing.T) {
	directed := func(title string, by ...string) *metadata.Details {
		d := &metadata.Details{Titles: []metadata.Title{{Text: title}}}
		for _, n := range by {
			d.Credits = append(d.Credits, metadata.Credit{Name: n, Role: "director"})
		}
		return d
	}
	type cand struct {
		c metadata.Candidate
		d *metadata.Details
	}
	for _, c := range []struct {
		name   string
		sub    Subject
		list   []cand
		status string
		id     string
	}{
		{"title and year", Subject{Kind: "movie", Title: "Dune", Year: 2021}, []cand{{film("1", "Dune", "Dune", 1984, 90), nil}, {film("2", "Dune", "Dune: Part One", 2021, 50), nil}}, "automatic", "2"},
		{"title alone is not enough", Subject{Kind: "movie", Title: "Dune"}, []cand{{film("2", "Dune", "Dune", 2021, 50), nil}}, "ambiguous", "2"},
		{"two remakes without a year", Subject{Kind: "movie", Title: "Dune"}, []cand{{film("1", "Dune", "Dune", 1984, 90), nil}, {film("2", "Dune", "Dune", 2021, 50), nil}}, "ambiguous", "1"},
		{"two films of one title and year", Subject{Kind: "movie", Title: "Sala", Year: 2019}, []cand{{film("1", "Sala", "The Island", 2019, 9), nil}, {film("2", "Sala", "Isola", 2019, 5), nil}}, "ambiguous", "1"},
		{"the director tells them apart", Subject{Kind: "movie", Title: "Sala", Year: 2019, Directors: []string{"Jonas Jonaitis"}},
			[]cand{{film("1", "Sala", "The Island", 2019, 9), directed("Sala", "Someone Else")}, {film("2", "Sala", "Isola", 2019, 5), directed("Sala", "Jonas Jonaitis")}}, "automatic", "2"},
		{"another year is a conflict", Subject{Kind: "movie", Title: "Dune", Year: 2021}, []cand{{film("1", "Dune", "Dune", 1984, 90), nil}}, "unmatched", ""},
		{"translated title through the details", Subject{Kind: "movie", Title: "Kopa: Antra dalis", Year: 2024, Directors: []string{"Denis Villeneuve"}},
			[]cand{{film("3", "Dune: Part Two", "Dune: Part Two", 2024, 90), directed("Kopa: Antra dalis", "Denis Villeneuve")}}, "automatic", "3"},
		{"a sequel is not the film", Subject{Kind: "movie", Title: "Paddington", Year: 2014}, []cand{{film("4", "Paddington 2", "Paddington 2", 2014, 9), nil}}, "unmatched", ""},
		{"original title from the broadcaster", Subject{Kind: "movie", Title: "Vienas namuose", OriginalTitle: "Home Alone", Year: 1990}, []cand{{film("5", "Home Alone", "Home Alone", 1990, 90), nil}}, "automatic", "5"},
		{"series with the year of a season", Subject{Kind: "series", Title: "Šeimos medis", OriginalTitle: "Family Tree", Year: 2023}, []cand{{metadata.Candidate{Kind: "series", ID: "6", Title: "Family Tree", OriginalTitle: "Šeimos medis", Year: 2020}, nil}}, "ambiguous", "6"},
		{"nothing", Subject{Kind: "movie", Title: "Dune"}, nil, "unmatched", ""},
	} {
		var list []Scored
		for _, x := range c.list {
			list = append(list, score(c.sub, x.c, "tmdb", x.d))
		}
		got := decide(list, 0.85, 0.1)
		id := ""
		if got.best != nil {
			id = got.best.ID
		}
		if got.status != c.status || id != c.id {
			t.Errorf("%s: %s %q, want %s %q: %+v", c.name, got.status, id, c.status, c.id, list)
		}
	}
}

func TestSimilar(t *testing.T) {
	for _, c := range []struct {
		a, b string
		min  float64
		max  float64
	}{{"dune", "dune", 1, 1}, {"up", "us", 0, 0}, {"openheimeris", "oppenheimer", 0.7, 0.8}, {"harry potter", "harry poter", 0.9, 0.99}} {
		if v := similar(c.a, c.b); v < c.min || v > c.max {
			t.Errorf("similar(%q, %q) = %v", c.a, c.b, v)
		}
	}
}

func TestMatchRecording(t *testing.T) {
	rec := func(id, artist, first, title, kind string) metadata.Recording {
		return metadata.Recording{ID: id, Artist: artist, ArtistName: first, ArtistID: "a" + id, Title: title, AlbumType: kind}
	}
	for _, c := range []struct {
		name, artist, title string
		list                []metadata.Recording
		status, id          string
	}{
		{"the same", "Žinomas", "Nauja daina", []metadata.Recording{rec("1", "Žinomas", "Žinomas", "Nauja daina", "Single")}, "automatic", "1"},
		{"a cover is another recording", "A Tribute", "One", []metadata.Recording{rec("1", "Metallica", "Metallica", "One", "Album")}, "unmatched", ""},
		{"a guest in the title", "Artist", "Song (feat. Guest)", []metadata.Recording{rec("1", "Artist feat. Guest", "Artist", "Song", "Single")}, "automatic", "1"},
		{"a radio edit", "Artist", "Song (Radio Edit)", []metadata.Recording{rec("1", "Artist", "Artist", "Song", "Single")}, "automatic", "1"},
		{"a remix is not the song", "Artist", "Song (Someone Remix)", []metadata.Recording{rec("1", "Artist", "Artist", "Song", "Single")}, "unmatched", ""},
		{"an album before a loose recording", "Artist", "Song", []metadata.Recording{rec("1", "Artist", "Artist", "Song", ""), rec("2", "Artist", "Artist", "Song", "Album")}, "automatic", "2"},
		{"two artists", "First & Second", "Song", []metadata.Recording{rec("1", "First & Second", "First", "Song", "Single")}, "automatic", "1"},
		{"a typing error", "Artistas", "Ilgaa daina", []metadata.Recording{rec("1", "Artistas", "Artistas", "Ilga daina", "Single")}, "ambiguous", "1"},
	} {
		if m := matchRecording(c.artist, c.title, c.list); m.status != c.status || m.externalID != c.id {
			t.Errorf("%s: %s %q", c.name, m.status, m.externalID)
		}
	}
}

func TestMatchArtist(t *testing.T) {
	two := []metadata.Artist{{ID: "1", Name: "Nirvana", Country: "US"}, {ID: "2", Name: "Nirvana", Country: "GB"}}
	if m := matchArtist("Nirvana", "", two); m.status != "ambiguous" {
		t.Errorf("two of one name: %+v", m)
	}
	if m := matchArtist("Nirvana", "2", two); m.status != "automatic" || m.country != "GB" {
		t.Errorf("a recording says which: %+v", m)
	}
	if m := matchArtist("Nirvana", "", two[:1]); m.status != "automatic" {
		t.Errorf("the only one: %+v", m)
	}
}
