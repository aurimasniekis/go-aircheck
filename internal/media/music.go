package media

import (
	"context"
	"database/sql"
	"errors"
	"regexp"
	"slices"
	"strconv"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/provider"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

var (
	// Stations write guests and versions into titles and names.
	guests   = regexp.MustCompile(`(?i)\s*[(\[]?\b(feat|ft|featuring)\b\.?.*$`)
	versions = regexp.MustCompile(`(?i)\s*[(\[-]\s*(radio edit|radio mix|radio version|original mix|extended mix|single version|remastered[^)\]]*)\s*[)\]]?\s*$`)
	joiners  = regexp.MustCompile(`(?i)\s*(,|&|\+|\bx\b|\bvs\.?|\bir\b|\band\b|\bwith\b)\s+.*$`)
)

func plainTitle(s string) string {
	return normalize.Search(versions.ReplaceAllString(guests.ReplaceAllString(s, ""), ""))
}

func plainArtist(s string) string { return normalize.Search(guests.ReplaceAllString(s, "")) }

func leadArtist(s string) string {
	return normalize.Search(joiners.ReplaceAllString(guests.ReplaceAllString(s, ""), ""))
}

type musicMatch struct {
	status     string
	confidence float64
	evidence   []Evidence
	externalID string
	name       string
	recording  metadata.Recording
	country    string
	artwork    string
}

func (s *Service) saveMusic(ctx context.Context, tx *sqlitedb.Tx, kind string, id int64, m musicMatch, force bool) error {
	if !force {
		var status string
		err := tx.QueryRowContext(ctx, `SELECT status FROM music_matches WHERE owner_kind = ? AND owner_id = ?`, kind, id).Scan(&status)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		if slices.Contains([]string{"manual", "rejected", "ignored"}, status) {
			return nil
		}
	}
	if m.evidence == nil {
		m.evidence = []Evidence{}
	}
	r := m.recording
	if _, err := tx.ExecContext(ctx, `INSERT OR REPLACE INTO music_matches (owner_kind, owner_id, status, confidence, evidence, external_id, name, album, album_id, released_on, length_ms, isrc, country, artwork_url, matched_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		kind, id, m.status, m.confidence, sqlq.JSON(m.evidence), m.externalID, m.name, r.Album, r.AlbumID, r.ReleasedOn, r.Length, r.ISRC, m.country, m.artwork, s.now().UnixMilli()); err != nil {
		return err
	}
	entity := map[string]string{"track": "recording", "artist": "artist"}[kind]
	if _, err := tx.ExecContext(ctx, `DELETE FROM external_ids WHERE owner_kind = ? AND owner_id = ? AND namespace = ?`, kind, id, metadata.MusicBrainz); err != nil {
		return err
	}
	if m.externalID != "" && (m.status == "automatic" || m.status == "manual") {
		if _, err := tx.ExecContext(ctx, `INSERT INTO external_ids (namespace, entity, external_id, owner_kind, owner_id) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, metadata.MusicBrainz, entity, m.externalID, kind, id); err != nil {
			return err
		}
	}
	if err := s.st.Notify(ctx, tx, store.Change{Kind: "playback", Action: "update", ID: kind + ":" + strconv.FormatInt(id, 10)}); err != nil {
		return err
	}
	if s.OnMusic != nil && kind == "track" {
		return s.OnMusic(ctx, tx, id)
	}
	return nil
}

func (s *Service) music(ctx context.Context, types []string) (source, metadata.MusicSource, error) {
	list, err := s.usable(ctx, types)
	if err != nil {
		return source{}, nil, err
	}
	src, ok := list[0].client.(metadata.MusicSource)
	if !ok {
		return source{}, nil, errNone
	}
	return list[0], src, nil
}

// matchRecording chooses the recording a station means. Artist and title
// must both be the same: another one's cover is another recording.
func matchRecording(artist, title string, list []metadata.Recording) musicMatch {
	var fits []metadata.Recording
	near := false
	for _, r := range list {
		sameTitle := plainTitle(r.Title) == plainTitle(title)
		sameArtist := plainArtist(r.Artist) == plainArtist(artist) || normalize.Search(r.ArtistName) == plainArtist(artist)
		lead := normalize.Search(r.ArtistName) == leadArtist(artist)
		switch {
		case sameTitle && (sameArtist || lead):
			fits = append(fits, r)
		case similar(plainTitle(r.Title), plainTitle(title)) >= minSimilar && similar(normalize.Search(r.ArtistName), leadArtist(artist)) >= minSimilar:
			near = true
			fits = append(fits, r)
		}
	}
	if len(fits) == 0 {
		return musicMatch{status: "unmatched"}
	}
	// Among recordings of the same song by the same artist, one on an album
	// says the most. They are the same song for a listener.
	best := fits[0]
	rank := func(r metadata.Recording) (n int) {
		if plainTitle(r.Title) == plainTitle(title) {
			n += 4
		}
		if r.AlbumType == "Album" || r.AlbumType == "Single" || r.AlbumType == "EP" {
			n += 2
		}
		if r.ISRC != "" {
			n++
		}
		return n
	}
	for _, r := range fits[1:] {
		if rank(r) > rank(best) {
			best = r
		}
	}
	m := musicMatch{status: "automatic", externalID: best.ID, name: best.Artist + " – " + best.Title, recording: best}
	exact := plainTitle(best.Title) == plainTitle(title)
	switch {
	case exact && (plainArtist(best.Artist) == plainArtist(artist) || normalize.Search(best.ArtistName) == plainArtist(artist)):
		m.confidence, m.evidence = 0.95, []Evidence{{"title", "The same title", 0.5}, {"artist", "The same artist", 0.45}}
	case exact:
		m.confidence, m.evidence = 0.88, []Evidence{{"title", "The same title", 0.5}, {"artist", "The same lead artist", 0.38}}
	case near:
		m.status, m.confidence, m.evidence = "ambiguous", 0.6, []Evidence{{"title", "Artist and title are alike", 0.6}}
	}
	return m
}

func (s *Service) track(ctx context.Context, cfg Values, id int64) error {
	var artist, title string
	var artistID int64
	if err := s.st.Read().QueryRowContext(ctx, `SELECT a.id, a.name, t.title FROM tracks t JOIN artists a ON a.id = t.artist_id WHERE t.id = ? AND t.kind = 'music'`, id).Scan(&artistID, &artist, &title); err != nil {
		return err
	}
	p, src, err := s.music(ctx, cfg.Recordings)
	if err != nil {
		return err
	}
	lead, name := first(joiners.ReplaceAllString(guests.ReplaceAllString(artist, ""), ""), artist), first(versions.ReplaceAllString(guests.ReplaceAllString(title, ""), ""), title)
	list, err := ask(ctx, s, p, "recording|"+normalize.TrackKey(lead, name), days(cfg.RetryDays)-1, func() ([]metadata.Recording, error) { return src.SearchRecordings(ctx, lead, name) })
	if err != nil {
		return err
	}
	m := matchRecording(artist, title, list)
	if m.status == "automatic" && m.recording.AlbumID != "" {
		if m.artwork, err = s.cover(ctx, cfg, m.recording.AlbumID); err != nil {
			return err
		}
	}
	return s.st.Tx(ctx, "media.track", func(tx *sqlitedb.Tx) error {
		if err := s.saveMusic(ctx, tx, "track", id, m, false); err != nil {
			return err
		}
		// The recording says which of several artists of that name it is.
		if m.status != "automatic" || normalize.Search(m.recording.ArtistName) != plainArtist(artist) {
			return nil
		}
		var known bool
		if err := tx.QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM music_matches WHERE owner_kind = 'artist' AND owner_id = ? AND status <> 'ambiguous' AND status <> 'unmatched')`, artistID).Scan(&known); err != nil || known {
			return err
		}
		return s.saveMusic(ctx, tx, "artist", artistID, musicMatch{status: "automatic", confidence: 0.95, externalID: m.recording.ArtistID, name: m.recording.ArtistName,
			evidence: []Evidence{{"recording", "Credited on “" + m.recording.Title + "”", 0.95}}}, false)
	})
}

func first(a, b string) string {
	if normalize.Search(a) != "" {
		return a
	}
	return b
}

// cover finds an album's cover, or none. It is decoration, so a failure of
// the archive does not hold up the match.
func (s *Service) cover(ctx context.Context, cfg Values, album string) (string, error) {
	list, err := s.usable(ctx, cfg.Artwork)
	if err != nil {
		return "", nil //nolint:nilerr // no picture then
	}
	for _, p := range list {
		if src, ok := p.client.(metadata.CoverSource); ok {
			address, err := ask(ctx, s, p, "cover|"+album, days(cfg.RetryDays), func() (string, error) {
				address, err := src.Cover(ctx, album)
				if errors.Is(err, provider.ErrNotFound) {
					err = nil
				}
				return address, err
			})
			if errors.Is(err, context.Canceled) {
				return "", err
			}
			return address, nil
		}
	}
	return "", nil
}

func (s *Service) artist(ctx context.Context, cfg Values, id int64) error {
	var name string
	if err := s.st.Read().QueryRowContext(ctx, `SELECT name FROM artists WHERE id = ?`, id).Scan(&name); err != nil {
		return err
	}
	var known bool
	if err := s.st.Read().QueryRowContext(ctx, `SELECT EXISTS (SELECT 1 FROM music_matches WHERE owner_kind = 'artist' AND owner_id = ? AND status IN ('automatic', 'manual', 'rejected', 'ignored') AND country <> '')`, id).Scan(&known); err != nil || known {
		return err
	}
	p, src, err := s.music(ctx, cfg.Artists)
	if err != nil {
		return err
	}
	list, err := ask(ctx, s, p, "artist|"+normalize.Key(name), days(cfg.RetryDays), func() ([]metadata.Artist, error) { return src.SearchArtists(ctx, name) })
	if err != nil {
		return err
	}
	return s.st.Tx(ctx, "media.artist", func(tx *sqlitedb.Tx) error {
		// A recording may have settled who it is already.
		var chosen string
		err := tx.QueryRowContext(ctx, `SELECT external_id FROM music_matches WHERE owner_kind = 'artist' AND owner_id = ? AND status = 'automatic'`, id).Scan(&chosen)
		if err != nil && !errors.Is(err, sql.ErrNoRows) {
			return err
		}
		return s.saveMusic(ctx, tx, "artist", id, matchArtist(name, chosen, list), false)
	})
}

func matchArtist(name, chosen string, list []metadata.Artist) musicMatch {
	key := plainArtist(name)
	var same []metadata.Artist
	for _, a := range list {
		if chosen != "" && a.ID == chosen {
			return musicMatch{status: "automatic", confidence: 0.95, externalID: a.ID, name: a.Name, country: a.Country, evidence: []Evidence{{"recording", "Credited on a track the channel played", 0.95}}}
		}
		if normalize.Search(a.Name) == key || slices.ContainsFunc(a.Aliases, func(x string) bool { return normalize.Search(x) == key }) {
			same = append(same, a)
		}
	}
	switch {
	case chosen != "":
		return musicMatch{status: "automatic", confidence: 0.95, externalID: chosen, name: name, evidence: []Evidence{{"recording", "Credited on a track the channel played", 0.95}}}
	case len(same) == 1:
		a := same[0]
		return musicMatch{status: "automatic", confidence: 0.9, externalID: a.ID, name: a.Name, country: a.Country, evidence: []Evidence{{"name", "The only artist of that name", 0.9}}}
	case len(same) > 1:
		a := same[0]
		return musicMatch{status: "ambiguous", confidence: 0.5, externalID: a.ID, name: a.Name, country: a.Country, evidence: []Evidence{{"name", strconv.Itoa(len(same)) + " artists have that name", 0.5}}}
	}
	return musicMatch{status: "unmatched"}
}
