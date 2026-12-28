package app_test

import (
	"net/http"
	"testing"

	"github.com/aurimasniekis/go-x/sqlitedb"
)

// A correction stored while another one waits to write is kept.
func TestCorrectionStoredWhileWaiting(t *testing.T) {
	c := newCaller(t, false)
	if _, err := c.s.Store.Write().ExecContext(t.Context(), `INSERT INTO media (id, kind, title, provider, created_at) VALUES (1, 'movie', 'Film', 'tmdb', 0)`); err != nil {
		t.Fatal(err)
	}
	var stored string
	got := endBeforeWrite(t, c.s, replace(t, c, "/api/v1/media/1", map[string]any{"title": "Mine"}),
		func(tx *sqlitedb.Tx) error {
			_, err := tx.ExecContext(t.Context(), `UPDATE media SET overrides = '{"title":"Theirs"}', title = 'Theirs', version = version + 1 WHERE id = 1`)
			return err
		},
		func(*sqlitedb.Tx) {})
	if got.status != http.StatusPreconditionFailed {
		t.Errorf("answered %+v", got)
	}
	if err := c.s.Store.Read().QueryRowContext(t.Context(), `SELECT title FROM media WHERE id = 1`).Scan(&stored); err != nil {
		t.Fatal(err)
	}
	if stored != "Theirs" {
		t.Errorf("stored %q", stored)
	}
}
