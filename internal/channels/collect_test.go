package channels_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/aurimasniekis/go-x/changefeed"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

func TestWhoHearsOfCollection(t *testing.T) {
	for _, kind := range []string{channels.Radio, channels.Television} {
		t.Run(kind, func(t *testing.T) {
			s := apptest.New(t)
			ctx := store.System(t.Context(), "test")
			for _, q := range []string{
				`INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'p', 'P', 'broadcast', 'tv24', 0, 0)`,
				`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, publish, discovered_at, created_at, updated_at)
					VALUES ('chn_1', 'one', 'prv_1', '1', 'One', 'One', '` + kind + `', 'Europe/Vilnius', 1, 1, 0, 0, 0)`,
			} {
				if _, err := s.Store.Write().ExecContext(ctx, q); err != nil {
					t.Fatal(err)
				}
			}
			var published []string
			s.Store.OnRecord(func(_ context.Context, _ *sqlitedb.Tx, c store.Change) error {
				if c.Kind == "collection" {
					published = append(published, c.EventName())
				}
				return nil
			})

			at := time.Date(2026, 12, 20, 10, 0, 0, 0, time.UTC)
			// step runs one attempt a minute after the one before, and returns
			// how often browsers were told and what was published.
			step := func(pause time.Duration, fail bool) (int, []string) {
				t.Helper()
				after, err := changefeed.Latest(ctx, s.Store.Read())
				if err != nil {
					t.Fatal(err)
				}
				c, err := s.Channels.Get(ctx, "chn_1")
				if err != nil {
					t.Fatal(err)
				}
				at, published = at.Add(pause), nil
				err = s.Store.Tx(ctx, "test", func(tx *sqlitedb.Tx) error {
					if fail {
						_, err := s.Channels.Failed(ctx, tx, c, at, time.Minute, errors.New("no answer"))
						return err
					}
					return s.Channels.Succeeded(ctx, tx, c, at, at.Add(time.Minute), 5*time.Minute)
				})
				if err != nil {
					t.Fatal(err)
				}
				list, err := changefeed.Since(ctx, s.Store.Read(), after, 100)
				if err != nil {
					t.Fatal(err)
				}
				told := 0
				for _, e := range list {
					if e.Type == "collection" && e.ID == c.ID {
						told++
					}
				}
				return told, published
			}

			for _, x := range []struct {
				name      string
				pause     time.Duration
				fail      bool
				told      int
				published []string
			}{
				{name: "the first success", told: 1},
				{name: "the second success", pause: time.Minute},
				{name: "a gap", pause: time.Hour, told: 1},
				{name: "the first failure", pause: time.Minute, fail: true, told: 1},
				{name: "the second failure", pause: time.Minute, fail: true},
				{name: "the third failure", pause: time.Minute, fail: true, told: 1, published: []string{"collection.failed"}},
				{name: "a recovery", pause: time.Minute, told: 1, published: []string{"collection.recovered"}},
				{name: "a success after it", pause: time.Minute},
			} {
				told, events := step(x.pause, x.fail)
				if told != x.told || !slices.Equal(events, x.published) {
					t.Errorf("%s: told %d times, published %v; want %d and %v", x.name, told, events, x.told, x.published)
				}
			}
		})
	}
}
