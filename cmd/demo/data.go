package main

import (
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/app"
	"github.com/aurimasniekis/go-aircheck/internal/channels"
	"github.com/aurimasniekis/go-aircheck/internal/provider/tmdb"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

// people are the accounts; the first is the administrator the server starts
// with.
//
//nolint:gochecknoglobals // read-only table
var people = []struct {
	username, name, role, about string
	disabled                    bool
}{
	{username: "admin", role: "admin", about: "may do everything"},
	{username: "mara", name: "Mara Lind", role: "editor", about: "may change content, not the server"},
	{username: "tomas", name: "Tomas Berg", role: "viewer", about: "may only look"},
	{username: "oskar", name: "Oskar Wren", role: "viewer", disabled: true},
}

// fill enters the demo data. Add what your product is about here, so that
// "make demo" shows it with something in it.
func fill(ctx context.Context, a *app.App, w *world, s site, hooks string) error {
	admin := s.signIn(ctx, people[0].username)

	admin.put("/settings/general", object{"instance_name": "Demo", "timezone": ""})
	admin.put("/settings/webhooks", object{"allow_http": true, "allowed_networks": []string{"127.0.0.0/8"}})
	// Before the other data, so that its events are delivered.
	admin.post("/webhooks", object{"name": "Automation", "url": hooks + "/works", "enabled": true, "event_types": []string{}}, nil)
	admin.post("/webhooks", object{"name": "Old chat bridge", "url": hooks + "/broken", "enabled": true, "event_types": []string{"user.*"}, "max_attempts": 3}, nil)

	for _, p := range people[1:] {
		admin.post("/users", object{"username": p.username, "display_name": p.name, "roles": []string{p.role}, "disabled": p.disabled, "password": demoPassword}, nil)
	}
	if admin.err != nil {
		return admin.err // the others could not sign in
	}
	if err := collected(ctx, a, w, admin); err != nil {
		return err
	}
	mara, tomas := s.signIn(ctx, "mara"), s.signIn(ctx, "tomas")

	admin.token("Terraform", 365, "*:*")
	admin.token("Status display", 30, "system:read")
	assistant := admin.token("Assistant", 90, "users:manage", "audit:read", "history:read", "channels:read", "watchlists:read")
	kitchen := admin.tokenID("Kitchen radio", 365, "history:read", "channels:read", "mcp:read")
	admin.send(http.MethodPut, "/token-limits/"+kitchen, "", object{"channels": []string{"power-hit-radio"}, "history_days": 30}, nil)
	admin.post("/jobs/housekeeping/run", nil, nil)
	if err := cmp.Or(admin.err, mara.err, tomas.err); err != nil {
		return err
	}
	return errors.Join(
		s.assistant(ctx, assistant, toolCall{"list_users", object{}}, toolCall{"list_audit_events", object{"limit": 5}}, toolCall{"get_user", object{"id": "nobody"}}),
	)
}

// radioDays is how much radio history the demo has.
const radioDays = 21

// The days of the guide that are collected around today.
const pastDays, futureDays = 3, 6

// collected sets up the providers of the made-up world, lets them collect,
// and enters some weeks of radio.
func collected(ctx context.Context, a *app.App, w *world, admin *person) error {
	admin.put("/settings/collection", object{"announce": "favorites", "past_days": pastDays, "future_days": futureDays, "today_minutes": 60, "tomorrow_minutes": 180, "later_hours": 12, "soon_minutes": 15})
	var radio, tv struct {
		ID string `json:"id"`
	}
	admin.post("/providers", object{"type": "tmdb", "name": "TMDB (demo)", "slug": "tmdb", "endpoint": w.url + "/films", "secret": "demo-key", "enabled": true}, nil)
	admin.post("/providers", object{"type": "power_hit_radio", "name": "Radio (demo)", "slug": "radio", "endpoint": w.url + "/radio", "enabled": true}, &radio)
	admin.post("/providers", object{"type": "tv24", "name": "Television (demo)", "slug": "television", "endpoint": w.url + "/tv/mcp", "secret": "demo-key", "regions": []string{"LT"}, "enabled": true}, &tv)
	admin.post("/providers/"+radio.ID+"/discover", nil, nil)
	admin.post("/providers/"+tv.ID+"/discover", nil, nil)
	if admin.err != nil {
		return admin.err
	}

	list, err := a.Channels.List(ctx, channels.Query{})
	if err != nil {
		return err
	}
	var on, favorites []string
	for i, c := range list {
		if c.Type == channels.Radio {
			if err := pastRadio(ctx, a, c); err != nil {
				return err
			}
			favorites = append(favorites, c.ID)
		}
		if i%6 != 5 { // some are known and not collected
			on = append(on, c.ID)
		}
		if i%4 == 1 {
			favorites = append(favorites, c.ID)
		}
	}
	// Before the channels, so that what comes in is compared with them.
	for _, w := range []struct {
		name string
		rule object
	}{
		{"Good science fiction", object{"target": "television", "lead_minutes": []int{30}, "conditions": []object{
			{"field": "category", "values": []string{"movie"}}, {"field": "genre", "values": []string{"Science Fiction"}}, {"field": "rating", "op": "at_least", "values": []string{"7"}}}}},
		{"Cold Traces in the evening", object{"target": "television", "lead_minutes": []int{15}, "conditions": []object{
			{"field": "title", "values": []string{"Šalti pėdsakai"}}, {"field": "time", "values": []string{"18:00-23:59"}}}}},
		{"Mira Vale on the radio", object{"target": "radio", "cooldown_minutes": 60, "conditions": []object{{"field": "artist", "values": []string{"Mira Vale"}}}}},
	} {
		admin.post("/watchlists", object{"name": w.name, "enabled": true, "rule": w.rule}, nil)
	}
	admin.post("/channels/bulk", object{"channels": on, "enabled": true}, nil)
	admin.post("/channels/bulk", object{"channels": favorites, "favorite": true, "add_tags": []string{"living-room"}}, nil)
	if admin.err != nil {
		return admin.err
	}
	if err := fetched(ctx, a); err != nil {
		return err
	}
	if err := settled(ctx, a); err != nil {
		return err
	}
	// One evening is moved, for the page of changes.
	w.moved.Store(true)
	if err := a.Store.Tx(store.System(ctx, "demo"), "demo.again", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `UPDATE schedule_days SET attempted_at = 0`)
		return err
	}); err != nil {
		return err
	}
	a.Guide.Wake()
	if err := fetched(ctx, a); err != nil {
		return err
	}
	return settled(ctx, a)
}

// fetched waits until the days to come of every television channel that is on
// were asked for. A change shows only when a day was read before and after it.
// Days that are over are read once, so they do not count. TV24 has days in UTC.
func fetched(ctx context.Context, a *app.App) error {
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); {
		var missing int
		if err := a.Store.Read().QueryRowContext(ctx, `SELECT (SELECT count(*) FROM channels WHERE type = 'television' AND enabled) * ?
			- (SELECT count(*) FROM schedule_days WHERE attempted_at > 0 AND day >= ?)`, futureDays+1, time.Now().UTC().Format(time.DateOnly)).Scan(&missing); err != nil {
			return err
		}
		if missing <= 0 {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(100 * time.Millisecond):
		}
	}
	return errors.New("the schedules of the demo did not come in")
}

// pastRadio enters what the station played in the last weeks, as if it had
// been collected all the time but for a night without a network.
func pastRadio(ctx context.Context, a *app.App, c channels.Channel) error {
	loc, err := time.LoadLocation(c.Timezone)
	if err != nil {
		return err
	}
	now := time.Now()
	from, to := now.Add(-101*time.Hour), now.Add(-98*time.Hour)
	if err := a.Store.Tx(store.System(ctx, "demo"), "demo.gap", func(tx *sqlitedb.Tx) error {
		_, err := tx.ExecContext(ctx, `INSERT INTO collection_gaps (channel_id, from_at, to_at, reason) VALUES (?, ?, ?, 'provider_outage')`, c.ID, from.UnixMilli(), to.UnixMilli())
		return err
	}); err != nil {
		return err
	}
	c.Publish = false // webhooks are not told what is long over
	for at := now.AddDate(0, 0, -radioDays); at.Before(now); at = at.Add(songLength) {
		if at.After(from) && at.Before(to) {
			continue
		}
		t, _ := playing(at, loc)
		if _, err := a.Radio.Record(store.System(ctx, "demo"), c, t, at, songLength); err != nil {
			return err
		}
	}
	return nil
}

// settled waits until the schedules are in and the films recognised, or a
// little while has passed.
func settled(ctx context.Context, a *app.App) error {
	calm := 0 // the queue is empty for a moment between two days, too
	for deadline := time.Now().Add(15 * time.Second); time.Now().Before(deadline); {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(200 * time.Millisecond):
		}
		q, err := a.Media.QueueStatus(ctx)
		if err != nil {
			return err
		}
		busy := false
		for _, w := range q.Waiting { // tracks wait for a provider that the demo has not
			busy = busy || w.Kind == "listing" || w.Kind == "media" || w.Kind == "season"
		}
		if !busy && q.Media["movie"] > 0 {
			calm++
		} else {
			calm = 0
		}
		if calm == 3 {
			return nil
		}
	}
	return nil
}

// posters puts the pictures where the server keeps those it has fetched: it
// fetches from the real hosts only.
func posters(dir string) error {
	dir = filepath.Join(dir, "artwork")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	for _, f := range films {
		b := poster(f.id)
		for _, size := range []string{"w342", "w500"} {
			sum := sha256.Sum256(fmt.Appendf(nil, "https://%s/t/p/%s/demo-%d.png", tmdb.ImageHost, size, f.id))
			if err := os.WriteFile(filepath.Join(dir, hex.EncodeToString(sum[:])+".img"), b, 0o600); err != nil {
				return err
			}
		}
	}
	return nil
}
