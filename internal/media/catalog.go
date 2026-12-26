package media

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"strconv"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/metadata"
	"github.com/aurimasniekis/go-aircheck/internal/normalize"
	"github.com/aurimasniekis/go-aircheck/internal/sqlq"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// Overrides are fields a person set. nil: the provider's value.
type Overrides struct {
	Title     *string `json:"title,omitempty" maxLength:"500"`
	Overview  *string `json:"overview,omitempty" maxLength:"10000"`
	Year      *int    `json:"year,omitempty" minimum:"1870" maximum:"2200"`
	PosterURL *string `json:"poster_url,omitempty" maxLength:"1000" doc:"Of TMDB, TheTVDB or the Cover Art Archive"`
}

// save writes a film or series of the provider named by its type into the
// catalogue and returns its number. What a person changed stays.
func (s *Service) save(ctx context.Context, tx *sqlitedb.Tx, cfg Values, providerType string, d metadata.Details) (id int64, created bool, err error) {
	for _, x := range d.IDs {
		err = tx.QueryRowContext(ctx, `SELECT owner_id FROM external_ids WHERE owner_kind = 'media' AND namespace = ? AND entity = ? AND external_id = ?`, x.Namespace, x.Entity, x.Value).Scan(&id)
		if err == nil {
			break
		}
		if !errors.Is(err, sql.ErrNoRows) {
			return 0, false, err
		}
	}
	now := s.now().UnixMilli()
	if id == 0 {
		created = true
		if err := tx.QueryRowContext(ctx, `INSERT INTO media (kind, title, provider, created_at) VALUES (?, ?, ?, ?) RETURNING id`, d.Kind, d.Title, providerType, now).Scan(&id); err != nil {
			return 0, false, err
		}
	}
	if !slices.Contains(cfg.Artwork, providerType) {
		d.PosterURL, d.BackdropURL = "", ""
	}
	var raw string
	if err := tx.QueryRowContext(ctx, `SELECT overrides FROM media WHERE id = ?`, id).Scan(&raw); err != nil {
		return 0, false, err
	}
	var o Overrides
	if err := json.Unmarshal([]byte(raw), &o); err != nil {
		return 0, false, err
	}
	keep(&d.Title, o.Title)
	keep(&d.Overview, o.Overview)
	keep(&d.Year, o.Year)
	keep(&d.PosterURL, o.PosterURL)
	if _, err := tx.ExecContext(ctx, `UPDATE media SET title = ?, original_title = ?, original_language = ?, year = ?, released_on = ?, overview = ?, tagline = ?, runtime_min = ?, status = ?, certification = ?, anime = ?,
		genres = ?, keywords = ?, countries = ?, companies = ?, poster_url = ?, backdrop_url = ?, provider = ?, refreshed_at = ?, version = version + 1 WHERE id = ?`,
		d.Title, d.OriginalTitle, d.OriginalLanguage, d.Year, d.ReleasedOn, d.Overview, d.Tagline, d.Runtime, d.Status, d.Certification, d.Anime,
		sqlq.JSON(d.Genres), sqlq.JSON(d.Keywords), sqlq.JSON(d.Countries), sqlq.JSON(d.Companies), d.PosterURL, d.BackdropURL, providerType, now, id); err != nil {
		return 0, false, err
	}
	for _, x := range d.IDs {
		// An ID another entry has already stays there.
		if _, err := tx.ExecContext(ctx, `INSERT INTO external_ids (namespace, entity, external_id, owner_kind, owner_id) VALUES (?, ?, ?, 'media', ?) ON CONFLICT DO NOTHING`, x.Namespace, x.Entity, x.Value, id); err != nil {
			return 0, false, err
		}
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM media_titles WHERE media_id = ? AND kind <> 'broadcast'`, id); err != nil {
		return 0, false, err
	}
	for _, t := range append([]metadata.Title{{Text: d.Title, Kind: "translation"}}, d.Titles...) {
		if err := addTitle(ctx, tx, id, t); err != nil {
			return 0, false, err
		}
	}
	for _, r := range d.Ratings {
		if _, err := tx.ExecContext(ctx, `INSERT INTO media_ratings (media_id, source, value, scale, votes, retrieved_at) VALUES (?1, ?2, ?3, ?4, ?5, ?6) ON CONFLICT (media_id, source) DO UPDATE SET value = ?3, scale = ?4, votes = ?5, retrieved_at = ?6`,
			id, r.Source, r.Value, r.Scale, r.Votes, now); err != nil {
			return 0, false, err
		}
	}
	if slices.Contains(cfg.People, providerType) {
		if err := saveCredits(ctx, tx, id, providerType, d.Credits); err != nil {
			return 0, false, err
		}
	}
	for _, x := range d.Seasons {
		if _, err := tx.ExecContext(ctx, `INSERT INTO seasons (media_id, provider, number, name, overview, poster_url, air_date, episodes) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8)
			ON CONFLICT (media_id, provider, ordering, number) DO UPDATE SET name = ?4, overview = ?5, poster_url = ?6, air_date = ?7, episodes = max(episodes, ?8)`, id, providerType, x.Number, x.Name, x.Overview, x.PosterURL, x.AirDate, x.Episodes); err != nil {
			return 0, false, err
		}
	}
	return id, created, nil
}

func keep[T any](v *T, override *T) {
	if override != nil {
		*v = *override
	}
}

func addTitle(ctx context.Context, tx *sqlitedb.Tx, media int64, t metadata.Title) error {
	key := normalize.Search(t.Text)
	if key == "" {
		return nil
	}
	_, err := tx.ExecContext(ctx, `INSERT INTO media_titles (media_id, language, title, search_key, kind) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, media, t.Language, t.Text, key, t.Kind)
	return err
}

func saveCredits(ctx context.Context, tx *sqlitedb.Tx, media int64, namespace string, list []metadata.Credit) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM credits WHERE media_id = ?`, media); err != nil {
		return err
	}
	for _, c := range list {
		var id int64
		err := tx.QueryRowContext(ctx, `SELECT owner_id FROM external_ids WHERE owner_kind = 'person' AND namespace = ? AND entity = 'person' AND external_id = ?`, namespace, c.PersonID).Scan(&id)
		switch {
		case errors.Is(err, sql.ErrNoRows):
			if err := tx.QueryRowContext(ctx, `INSERT INTO people (name, search_key, image_url) VALUES (?, ?, ?) RETURNING id`, c.Name, normalize.Search(c.Name), c.ImageURL).Scan(&id); err != nil {
				return err
			}
			if _, err := tx.ExecContext(ctx, `INSERT INTO external_ids (namespace, entity, external_id, owner_kind, owner_id) VALUES (?, 'person', ?, 'person', ?)`, namespace, c.PersonID, id); err != nil {
				return err
			}
		case err != nil:
			return err
		default:
			if _, err := tx.ExecContext(ctx, `UPDATE people SET name = ?, search_key = ?, image_url = ? WHERE id = ?`, c.Name, normalize.Search(c.Name), c.ImageURL, id); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO credits (media_id, person_id, role, character, position) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, media, id, c.Role, c.Character, c.Position); err != nil {
			return err
		}
	}
	return nil
}

// details asks a provider for a film or series. Anime comes from the
// provider chosen for it, when the first one says which entry that is.
func (s *Service) details(ctx context.Context, cfg Values, p source, kind, id string) (metadata.Details, string, error) {
	d, err := s.detailsOf(ctx, cfg, p, kind, id)
	if err != nil || !d.Anime || len(cfg.Anime) == 0 || cfg.Anime[0] == p.Type {
		return d, p.Type, err
	}
	others, err := s.usable(ctx, cfg.Anime)
	if err != nil {
		return d, p.Type, nil //nolint:nilerr // the first answer is good enough
	}
	for _, o := range others {
		if o.Type == p.Type {
			break
		}
		for _, x := range d.IDs {
			if x.Namespace != o.Type {
				continue
			}
			if better, err := s.detailsOf(ctx, cfg, o, kind, x.Value); err == nil {
				better.Anime = true
				better.Ratings = append(better.Ratings, d.Ratings...)
				for _, y := range d.IDs {
					if !slices.Contains(better.IDs, y) {
						better.IDs = append(better.IDs, y)
					}
				}
				return better, o.Type, nil
			}
		}
	}
	return d, p.Type, nil
}

func (s *Service) detailsOf(ctx context.Context, cfg Values, p source, kind, id string) (metadata.Details, error) {
	src, ok := p.client.(metadata.VideoSource)
	if !ok {
		return metadata.Details{}, errNone
	}
	return ask(ctx, s, p, "details|"+kind+"|"+id+"|"+cfg.Languages[0], days(cfg.RefreshDays), func() (metadata.Details, error) { return src.Details(ctx, kind, id, cfg.Languages) })
}

// refresh asks again for the details of a film or series.
func (s *Service) refresh(ctx context.Context, cfg Values, id int64) error {
	var kind, from string
	if err := s.st.Read().QueryRowContext(ctx, `SELECT kind, provider FROM media WHERE id = ?`, id).Scan(&kind, &from); err != nil {
		return err
	}
	list, err := s.usable(ctx, append([]string{from}, cfg.typesFor(kind)...))
	if err != nil {
		return err
	}
	last := errors.New("no provider knows this entry any more")
	for _, p := range list {
		var external string
		err := s.st.Read().QueryRowContext(ctx, `SELECT external_id FROM external_ids WHERE owner_kind = 'media' AND owner_id = ? AND namespace = ? AND entity = ?`, id, p.Type, kind).Scan(&external)
		if errors.Is(err, sql.ErrNoRows) {
			continue
		}
		if err != nil {
			return err
		}
		if err := s.forget(ctx, sqlqPrefix(p.ID+"|details|"+kind+"|"+external+"|")); err != nil {
			return err
		}
		d, err := s.detailsOf(ctx, cfg, p, kind, external)
		if err != nil {
			last = err
			continue
		}
		return s.st.Tx(ctx, "media.refresh", func(tx *sqlitedb.Tx) error {
			// What was read is this entry, whatever else has its IDs.
			d.IDs = slices.DeleteFunc(d.IDs, func(x metadata.ID) bool { return x.Namespace != p.Type })
			if _, _, err := s.save(ctx, tx, cfg, p.Type, d); err != nil {
				return err
			}
			return s.st.Announce(ctx, tx, store.Change{Kind: "metadata", Action: "updated", ID: strconv.FormatInt(id, 10), Name: d.Title, Event: map[string]any{"media_id": id, "kind": kind, "title": d.Title}})
		})
	}
	return last
}

// season asks for the episodes of a season and links the airings to them.
func (s *Service) season(ctx context.Context, cfg Values, media, season int64) error {
	var from string
	if err := s.st.Read().QueryRowContext(ctx, `SELECT provider FROM media WHERE id = ? AND kind = 'series'`, media).Scan(&from); err != nil {
		return err
	}
	list, err := s.usable(ctx, []string{from})
	if err != nil {
		return err
	}
	p := list[0]
	src, ok := p.client.(metadata.VideoSource)
	if !ok {
		return errNone
	}
	var external string
	if err := s.st.Read().QueryRowContext(ctx, `SELECT external_id FROM external_ids WHERE owner_kind = 'media' AND owner_id = ? AND namespace = ? AND entity = 'series'`, media, p.Type).Scan(&external); err != nil {
		return err
	}
	episodes, err := ask(ctx, s, p, "episodes|"+external+"|"+strconv.FormatInt(season, 10)+"|"+cfg.Languages[0], days(7), func() ([]metadata.Episode, error) {
		return src.Episodes(ctx, external, int(season), cfg.Languages)
	})
	if err != nil {
		return ignoreMissing(err)
	}
	return s.st.Tx(ctx, "media.season", func(tx *sqlitedb.Tx) error {
		for _, e := range episodes {
			if _, err := tx.ExecContext(ctx, `INSERT INTO episodes (media_id, provider, season, number, absolute, title, overview, air_date, runtime_min, image_url) VALUES (?1, ?2, ?3, ?4, ?5, ?6, ?7, ?8, ?9, ?10)
				ON CONFLICT (media_id, provider, ordering, season, number) DO UPDATE SET absolute = ?5, title = ?6, overview = ?7, air_date = ?8, runtime_min = ?9, image_url = ?10`,
				media, p.Type, e.Season, e.Number, e.Absolute, e.Title, e.Overview, e.AirDate, e.Runtime, e.ImageURL); err != nil {
				return err
			}
		}
		if _, err := tx.ExecContext(ctx, `UPDATE seasons SET episodes = max(episodes, ?) WHERE media_id = ? AND provider = ? AND number = ?`, len(episodes), media, p.Type, season); err != nil {
			return err
		}
		return linkEpisodes(ctx, tx, media, season)
	})
}

// linkEpisodes gives airings their episode where the broadcaster's numbers
// exist in the numbering of the series' own provider. Others stay without
// one: a wrong episode is worse than none.
func linkEpisodes(ctx context.Context, tx *sqlitedb.Tx, media, season int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE airings SET episode_id = (SELECT e.id FROM episodes e JOIN media m ON m.id = e.media_id AND m.provider = e.provider
		WHERE e.media_id = airings.media_id AND e.ordering = 'aired' AND e.season = airings.season AND e.number = airings.episode) WHERE media_id = ? AND season = ? AND episode IS NOT NULL`, media, season)
	return err
}
