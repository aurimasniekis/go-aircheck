package app_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/aurimasniekis/go-x/auth/sqlstore"
	"github.com/aurimasniekis/go-x/auth/token"
	"github.com/aurimasniekis/go-x/auth/webapi"
	"github.com/aurimasniekis/go-x/sqlitedb"

	"github.com/aurimasniekis/go-aircheck/internal/app"
	"github.com/aurimasniekis/go-aircheck/internal/apptest"
	"github.com/aurimasniekis/go-aircheck/internal/config"
	"github.com/aurimasniekis/go-aircheck/internal/sources"
	"github.com/aurimasniekis/go-aircheck/internal/store"
)

type answered struct {
	status int
	code   string
}

// endBeforeWrite sends a request and runs end after the server has let it in
// and before it can write: end holds the only write connection, which the
// request then waits for. seen gets the transaction after end.
func endBeforeWrite(t *testing.T, s *apptest.Server, send func() *http.Response, end func(*sqlitedb.Tx) error, seen func(*sqlitedb.Tx)) answered {
	t.Helper()
	answer := make(chan answered, 1)
	err := s.Store.DB.Tx(t.Context(), "test.end_access", func(tx *sqlitedb.Tx) error {
		waits := s.Store.Write().Stats().WaitCount
		go func() {
			res := send()
			defer func() { _ = res.Body.Close() }()
			var p problem
			b, _ := io.ReadAll(res.Body)
			_ = json.Unmarshal(b, &p)
			answer <- answered{res.StatusCode, p.Code}
		}()
		apptest.Eventually(t, "a request waiting to write", func() bool {
			if len(answer) != 0 {
				got := <-answer
				t.Fatalf("answered before it could write: %+v", got)
			}
			return s.Store.Write().Stats().WaitCount > waits
		})
		if err := end(tx); err != nil {
			return err
		}
		seen(tx)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-answer:
		return got
	case <-time.After(30 * time.Second):
		t.Fatal("no answer")
		return answered{}
	}
}

// storedData is what the changes of these tests would alter.
func storedData(t *testing.T, q interface {
	QueryRowContext(ctx context.Context, query string, args ...any) *sql.Row
}) string {
	t.Helper()
	var out string
	err := q.QueryRowContext(t.Context(), `SELECT json_array(
		(SELECT json_group_array(json_array(username, display_name, password_hash, disabled, totp_enabled, updated_at)) FROM users),
		(SELECT json_group_array(json_array(user_id, role)) FROM user_roles),
		(SELECT json_group_array(json_array(section, value)) FROM settings),
		(SELECT json_group_array(name) FROM webhooks),
		(SELECT json_group_array(json_array(slug, name, enabled, version)) FROM providers),
		(SELECT json_group_array(json_array(slug, enabled, version)) FROM channels),
		(SELECT json_group_array(json_array(token_id, channels, history_days)) FROM token_limits),
		(SELECT json_group_array(json_array(slug, name, enabled, version)) FROM watchlists),
		(SELECT json_group_array(json_array(id, title, overrides, version)) FROM media),
		(SELECT json_group_array(json_array(id, match_status, media_id, version)) FROM listings),
		(SELECT json_group_array(json_array(id, media_id, media_pinned)) FROM airings),
		(SELECT json_group_array(json_array(owner_kind, owner_id, status)) FROM music_matches),
		(SELECT json_group_array(json_array(kind, subject, priority)) FROM enrich_jobs),
		(SELECT json_group_array(value) FROM user_preferences))`).Scan(&out)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// caller is an administrator of their own, signed in or with an API token.
type caller struct {
	s *apptest.Server
	// admin stays an administrator, to look at what happened.
	admin, client *apptest.Client
	id, bob       string
	backups       string
}

func newCaller(t *testing.T, withToken bool) *caller {
	t.Helper()
	var dir string
	s := apptest.New(t, func(c *config.Config) { dir = c.BackupDir() })
	c := &caller{s: s, admin: s.Admin(), backups: dir}
	var carol, bob user
	c.admin.Want(http.StatusCreated, "POST", "/api/v1/users", newUser("carol", "admin"), &carol)
	c.admin.Want(http.StatusCreated, "POST", "/api/v1/users", newUser("bob", "viewer"), &bob)
	c.id, c.bob = carol.ID, bob.ID
	c.client = s.SignIn("carol", apptest.AdminPassword)
	if withToken {
		c.client = s.WithToken(issue(t, c.client, "*", "*").Token)
		// The first use of a token is recorded, which writes too.
		c.client.Want(http.StatusOK, "GET", "/api/v1/users", nil, nil)
	}
	return c
}

// change is one change that an administrator asks for. prepare reads and sets
// up what it needs and returns the request.
type change struct {
	name, action string
	status       int // when it is allowed
	// signedIn marks a change of the caller's own that needs no permission.
	signedIn bool
	// tokens marks a change only an API token can ask for.
	tokens  bool
	prepare func(*testing.T, *caller) func() *http.Response
}

func request(c *caller, method, path string, body any, header http.Header) func() *http.Response {
	return func() *http.Response { return c.client.Do(context.Background(), method, path, body, header) }
}

func replace(t *testing.T, c *caller, path string, body any) func() *http.Response {
	t.Helper()
	etag := c.client.Want(http.StatusOK, "GET", path, nil, nil).Get("ETag")
	return request(c, "PUT", path, body, http.Header{"If-Match": {etag}})
}

func changes() []change {
	return []change{
		{name: "create user", action: "user.create", status: http.StatusCreated, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/api/v1/users", newUser("dave", "admin"), nil)
		}},
		{name: "change roles", action: "user.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			return replace(t, c, "/api/v1/users/"+c.bob, map[string]any{"username": "bob", "roles": []string{"admin"}})
		}},
		{name: "delete user", action: "user.delete", status: http.StatusNoContent, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "DELETE", "/api/v1/users/"+c.bob, nil, nil)
		}},
		{name: "reset two-factor", action: "user.reset_two_factor", status: http.StatusNoContent, prepare: func(t *testing.T, c *caller) func() *http.Response {
			if _, err := c.s.Store.Write().ExecContext(t.Context(), "UPDATE users SET totp_enabled = 1 WHERE id = ?", c.bob); err != nil {
				t.Fatal(err)
			}
			return request(c, "POST", "/api/v1/users/"+c.bob+"/reset-two-factor", nil, nil)
		}},
		{name: "settings", action: "settings.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			return replace(t, c, "/api/v1/settings/retention", map[string]any{"audit_days": 7, "deliveries_days": 7, "mcp_days": 7, "observations_days": 7, "schedule_changes_days": 7})
		}},
		{name: "webhook", action: "webhook.create", status: http.StatusCreated, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/api/v1/webhooks", map[string]any{"name": "hook", "url": "https://hooks.example.com/a", "enabled": true, "event_types": []string{}}, nil)
		}},
		{name: "terraform", action: "settings.update", status: http.StatusOK, tokens: true, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/terralink/v1/links/"+c.s.Link().ID()+"/resources/settings/create", map[string]any{
				"protocol": "1", "contract": c.s.Link().Contract(),
				"planned": map[string]any{"section": "general", "values": `{"instance_name":"Terraform"}`},
			}, nil)
		}},
		{name: "add provider", action: "provider.create", status: http.StatusCreated, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/api/v1/providers", map[string]any{"type": "power_hit_radio", "enabled": true}, nil)
		}},
		{name: "change provider", action: "provider.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			id := create(c, "/api/v1/providers", map[string]any{"type": "power_hit_radio", "enabled": true})
			return replace(t, c, "/api/v1/providers/"+id, map[string]any{"type": "power_hit_radio", "name": "Renamed", "enabled": false})
		}},
		{name: "delete provider", action: "provider.delete", status: http.StatusNoContent, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			id := create(c, "/api/v1/providers", map[string]any{"type": "power_hit_radio", "enabled": true})
			return request(c, "DELETE", "/api/v1/providers/"+id, nil, nil)
		}},
		{name: "change channel", action: "channel.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return replace(t, c, "/api/v1/channels/one", map[string]any{"slug": "one", "name": "Renamed", "timezone": "Europe/Vilnius", "enabled": false, "favorite": false, "enrich": true, "publish": true})
		}},
		{name: "change channels", action: "channel.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return request(c, "POST", "/api/v1/channels/bulk", map[string]any{"channels": []string{"one"}, "enabled": false}, nil)
		}},
		{name: "delete history", action: "channel.history_deleted", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return request(c, "DELETE", "/api/v1/channels/one/history?confirm=one", nil, nil)
		}},
		{name: "limit token", action: "token_limit.update", status: http.StatusOK, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "PUT", "/api/v1/token-limits/tok_other", map[string]any{"channels": []string{}, "history_days": 3}, nil)
		}},
		{name: "add watchlist", action: "watchlist.create", status: http.StatusCreated, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/api/v1/watchlists", watchlist("w"), nil)
		}},
		{name: "change watchlist", action: "watchlist.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			return replace(t, c, "/api/v1/watchlists/"+create(c, "/api/v1/watchlists", watchlist("w")), watchlist("renamed"))
		}},
		{name: "delete watchlist", action: "watchlist.delete", status: http.StatusNoContent, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "DELETE", "/api/v1/watchlists/"+create(c, "/api/v1/watchlists", watchlist("w")), nil, nil)
		}},
		// It asks the provider first: that is noted, and the change refused.
		{name: "correct match", action: "metadata.corrected", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			filmDatabase(t, c, func() {})
			return request(c, "POST", "/api/v1/matches/1/decision", map[string]any{"action": "set", "provider": "tmdb", "kind": "movie", "external_id": "603"}, nil)
		}},
		{name: "reject match", action: "metadata.unmatched", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return request(c, "POST", "/api/v1/matches/1/decision", map[string]any{"action": "reject"}, nil)
		}},
		{name: "correct media", action: "media.update", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return replace(t, c, "/api/v1/media/1", map[string]any{"title": "Another title"})
		}},
		{name: "decide music", action: "metadata.music_ignore", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			seed(t, c)
			return request(c, "POST", "/api/v1/music/track/1/decision", map[string]any{"action": "ignore"}, nil)
		}},
		{name: "backfill", action: "metadata.backfill", status: http.StatusOK, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/api/v1/metadata/backfill", map[string]any{"kind": "track"}, nil)
		}},
		{name: "terraform provider", action: "provider.create", status: http.StatusOK, tokens: true, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "POST", "/terralink/v1/links/"+c.s.Link().ID()+"/resources/provider/create", map[string]any{
				"protocol": "1", "contract": c.s.Link().Contract(),
				"planned": map[string]any{"type": "power_hit_radio", "enabled": true, "endpoint": "", "interval_seconds": 0},
			}, nil)
		}},
		{name: "preferences", action: "user.preferences", status: http.StatusOK, signedIn: true, prepare: func(_ *testing.T, c *caller) func() *http.Response {
			return request(c, "PUT", "/api/v1/preferences", map[string]any{"value": map[string]any{"theme": "dark"}}, nil)
		}},
		{name: "start job", action: "job.run", status: http.StatusAccepted, prepare: func(t *testing.T, c *caller) func() *http.Response {
			c.s.Work()
			var jobs list[struct {
				Name    string `json:"name"`
				Running bool   `json:"running"`
				Runs    int    `json:"runs"`
			}]
			c.client.Want(http.StatusOK, "GET", "/api/v1/jobs", nil, &jobs)
			return request(c, "POST", "/api/v1/jobs/"+jobs.Items[0].Name+"/run", nil, nil)
		}},
		{name: "clean up backups", action: "storage.cleanup", status: http.StatusOK, prepare: func(t *testing.T, c *caller) func() *http.Response {
			if err := os.MkdirAll(c.backups, 0o700); err != nil {
				t.Fatal(err)
			}
			for i, name := range []string{"old.db", "new.db"} {
				path := filepath.Join(c.backups, name)
				if err := os.WriteFile(path, []byte(name), 0o600); err != nil {
					t.Fatal(err)
				}
				at := time.Now().Add(time.Duration(i-48) * time.Hour)
				if err := os.Chtimes(path, at, at); err != nil {
					t.Fatal(err)
				}
			}
			return request(c, "POST", "/api/v1/storage/backups/cleanup", map[string]any{"older_than_days": 1, "dry_run": false}, nil)
		}},
	}
}

type ending struct {
	name string
	// token says which caller it applies to; a session otherwise.
	token  bool
	reason string
	status int
	end    func(context.Context, *caller, *sqlitedb.Tx) error
}

func endings() []ending {
	signOut := func(ctx context.Context, c *caller, tx *sqlitedb.Tx) error {
		_, err := app.Sessions(c.s.App).RevokeUserTx(ctx, tx, c.id, "", "test")
		return err
	}
	exec := func(query string) func(context.Context, *caller, *sqlitedb.Tx) error {
		return func(ctx context.Context, c *caller, tx *sqlitedb.Tx) error {
			_, err := tx.ExecContext(ctx, query, c.id)
			return err
		}
	}
	disable, demote := exec("UPDATE users SET disabled = 1 WHERE id = ?"), exec("UPDATE user_roles SET role = 'viewer' WHERE user_id = ?")
	revoke := func(ctx context.Context, c *caller, tx *sqlitedb.Tx) error {
		tokens := sqlstore.Tokens[webapi.TokenScope](c.s.Store.DB)
		list, err := tokens.ListTx(ctx, tx, token.Filter{OwnerID: c.id})
		for _, t := range list {
			if err == nil {
				err = tokens.RevokeTx(ctx, tx, t.ID, time.Now())
			}
		}
		return err
	}
	const ended, removed = "access_ended", "permission_removed"
	return []ending{
		// A reset of the second factor ends the sessions.
		{name: "sessions ended", reason: ended, status: http.StatusUnauthorized, end: signOut},
		{name: "disabled", reason: ended, status: http.StatusUnauthorized, end: disable},
		{name: "role removed", reason: removed, status: http.StatusForbidden, end: demote},
		{name: "token revoked", token: true, reason: ended, status: http.StatusUnauthorized, end: revoke},
		{name: "owner disabled", token: true, reason: ended, status: http.StatusUnauthorized, end: disable},
		{name: "owner's role removed", token: true, reason: removed, status: http.StatusForbidden, end: demote},
	}
}

// A change is stored only while its caller may make it: it is asked again in
// the transaction that writes.
func TestChangeNeedsCallerAtWrite(t *testing.T) {
	t.Parallel()
	for _, ch := range changes() {
		for _, e := range endings() {
			if ch.tokens && !e.token {
				continue
			}
			t.Run(ch.name+"/"+e.name, func(t *testing.T) {
				t.Parallel()
				c := newCaller(t, e.token)
				send := ch.prepare(t, c)
				var before string
				got := endBeforeWrite(t, c.s, send,
					func(tx *sqlitedb.Tx) error { return e.end(t.Context(), c, tx) },
					func(tx *sqlitedb.Tx) { before = storedData(t, tx) })

				if ch.signedIn && e.reason == "permission_removed" {
					if got.status != ch.status {
						t.Errorf("answered %+v", got)
					}
					return
				}
				code := map[int]string{http.StatusUnauthorized: "unauthenticated", http.StatusForbidden: "forbidden"}[e.status]
				if ch.tokens {
					code = "" // Terraform is answered in its own protocol
				}
				if got != (answered{e.status, code}) {
					t.Errorf("answered %+v, want %d %s", got, e.status, code)
				}
				if now := storedData(t, c.s.Store.Read()); now != before {
					t.Errorf("stored %s, was %s", now, before)
				}
				if ch.action == "storage.cleanup" {
					if _, err := os.Stat(filepath.Join(c.backups, "old.db")); err != nil {
						t.Error(err)
					}
				}
				var log list[auditEvent]
				c.admin.Want(http.StatusOK, "GET", "/api/v1/audit-events?actor_id="+c.id, nil, &log)
				// The refusal is all there is of the change, and the only one.
				log.Items = slices.DeleteFunc(log.Items, func(ev auditEvent) bool { return ev.Action != ch.action && ev.Outcome != "denied" })
				if len(log.Items) != 1 {
					t.Fatalf("events: %+v", log.Items)
				}
				via := "session"
				if e.token {
					via = "token"
				}
				if ev := log.Items[0]; ev.Action != ch.action || ev.Outcome != "denied" || ev.Reason != e.reason || ev.Actor.Via != via {
					t.Errorf("recorded %q %q by %q", ev.Outcome, ev.Reason, ev.Actor.Via)
				}
			})
		}
	}
}

// A change whose caller stays allowed is stored, also while others write.
func TestChangeOfAllowedCaller(t *testing.T) {
	t.Parallel()
	for _, ch := range changes() {
		for _, withToken := range []bool{false, true} {
			if ch.tokens && !withToken {
				continue
			}
			t.Run(ch.name+map[bool]string{false: "/session", true: "/token"}[withToken], func(t *testing.T) {
				t.Parallel()
				c := newCaller(t, withToken)
				got := endBeforeWrite(t, c.s, ch.prepare(t, c), func(*sqlitedb.Tx) error { return nil }, func(*sqlitedb.Tx) {})
				if got.status != ch.status {
					t.Errorf("answered %+v, want %d", got, ch.status)
				}
			})
		}
	}
}

// An administrator who changes their own account is answered for what they
// did, and the next request finds the new state.
func TestAdministratorChangesOwnAccount(t *testing.T) {
	for _, tc := range []struct {
		name  string
		body  map[string]any
		after int
	}{
		{"password", map[string]any{"username": "carol", "roles": []string{"admin"}, "password": "another long passphrase"}, http.StatusUnauthorized},
		{"roles", map[string]any{"username": "carol", "roles": []string{"viewer"}}, http.StatusForbidden},
		{"disabled", map[string]any{"username": "carol", "roles": []string{"admin"}, "disabled": true}, http.StatusUnauthorized},
	} {
		t.Run(tc.name, func(t *testing.T) {
			c := newCaller(t, false)
			c.client.Put(http.StatusOK, "/api/v1/users/"+c.id, tc.body, nil)
			c.client.Want(tc.after, "GET", "/api/v1/users", nil, nil)
		})
	}
}

// A request with a caller cannot write when nothing can confirm the caller,
// or when nothing said what the change needs.
func TestChangeFailsClosed(t *testing.T) {
	s := apptest.New(t)
	raw := issue(t, s.Admin(), "*", "*").Token
	for name, wrap := range map[string]func(http.Handler) http.Handler{
		"no way to confirm": app.OnlyAuthenticate(s.App),
		"nothing required":  app.Authenticate(s.App),
	} {
		t.Run(name, func(t *testing.T) {
			ran := false
			var err error
			h := wrap(http.HandlerFunc(func(_ http.ResponseWriter, r *http.Request) {
				ctx := r.Context()
				if name == "no way to confirm" {
					ctx = store.Require(ctx)
				}
				err = s.Store.Tx(ctx, "test.write", func(*sqlitedb.Tx) error {
					ran = true
					return nil
				})
			}))
			r := httptest.NewRequestWithContext(t.Context(), http.MethodPost, "/", nil)
			r.Header.Set("Authorization", "Bearer "+raw)
			h.ServeHTTP(httptest.NewRecorder(), r)
			if err == nil || ran {
				t.Errorf("wrote %v, error %v", ran, err)
			}
		})
	}
}

// A provider that was asked has its health stored, also when the access of
// whoever asked ends before the answer.
func TestProviderHealthIsStoredAfterAccessEnds(t *testing.T) {
	t.Parallel()
	for _, e := range endings() {
		t.Run(e.name, func(t *testing.T) {
			t.Parallel()
			c := newCaller(t, e.token)
			id := filmDatabase(t, c, func() {
				err := c.s.Store.DB.Tx(t.Context(), "test.end_access", func(tx *sqlitedb.Tx) error { return e.end(t.Context(), c, tx) })
				if err != nil {
					t.Error(err)
				}
			})
			c.client.Want(http.StatusOK, "POST", "/api/v1/providers/"+id+"/test", nil, nil)

			var p sources.Provider
			c.admin.Want(http.StatusOK, "GET", "/api/v1/providers/"+id, nil, &p)
			if p.Health.State != sources.StateOnline || p.Health.LastSuccessAt.IsZero() {
				t.Errorf("health %+v", p.Health)
			}
			var log list[auditEvent]
			c.admin.Want(http.StatusOK, "GET", "/api/v1/audit-events?actor_id="+c.id, nil, &log)
			for _, ev := range log.Items {
				if ev.Outcome == "denied" {
					t.Errorf("recorded %q as denied: %q", ev.Action, ev.Reason)
				}
			}
			// The access did end.
			c.client.Want(e.status, "POST", "/api/v1/watchlists", watchlist("w"), nil)
		})
	}
}

// filmDatabase adds a provider of films, which calls asked before it answers.
func filmDatabase(t *testing.T, c *caller, asked func()) (id string) {
	t.Helper()
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		asked()
		_ = json.NewEncoder(w).Encode(map[string]any{
			"images": map[string]any{"secure_base_url": "https://image.tmdb.org/t/p/"},
			"id":     603, "title": "Winter Tale", "original_title": "Winter Tale", "release_date": "2020-01-05",
		})
	}))
	t.Cleanup(up.Close)
	return create(c, "/api/v1/providers", map[string]any{"type": "tmdb", "enabled": true, "endpoint": up.URL, "secret": "a.b.c"})
}

// create adds something as the other administrator.
func create(c *caller, path string, body any) (id string) {
	var made struct{ ID string }
	c.admin.Want(http.StatusCreated, "POST", path, body, &made)
	return made.ID
}

func watchlist(name string) map[string]any {
	return map[string]any{"slug": "w", "name": name, "enabled": true, "rule": map[string]any{"target": "radio", "conditions": []any{map[string]any{"field": "artist", "values": []string{"x"}}}}}
}

// seed adds a television channel with a film and a radio channel with a track.
func seed(t *testing.T, c *caller) {
	t.Helper()
	for _, q := range []string{
		"INSERT INTO providers (id, slug, name, family, type, created_at, updated_at) VALUES ('prv_1', 'tv', 'TV', 'broadcast', 'tv24', 0, 0)",
		`INSERT INTO channels (id, slug, provider_id, external_id, name, original_name, type, timezone, enabled, discovered_at, created_at, updated_at) VALUES
			('chn_1', 'one', 'prv_1', '1', 'One', 'One', 'television', 'Europe/Vilnius', 1, 0, 0, 0),
			('chn_2', 'two', 'prv_1', '2', 'Two', 'Two', 'radio', 'Europe/Vilnius', 1, 0, 0, 0)`,
		"INSERT INTO media (id, kind, title, provider, created_at) VALUES (1, 'movie', 'Film', 'tmdb', 0)",
		"INSERT INTO listings (id, provider_id, key, title, search_key, category, media_id, match_status, first_seen_at, last_seen_at) VALUES (1, 'prv_1', 'film', 'Film', 'film', 'movie', 1, 'automatic', 0, 0)",
		"INSERT INTO airings (id, channel_id, listing_id, start_at, end_at, title, category, media_id, first_seen_at, last_seen_at) VALUES (1, 'chn_1', 1, 0, 3600000, 'Film', 'movie', 1, 0, 0)",
		"INSERT INTO tracks (id, identity_key, title, title_key, search_key, kind, first_observed_at, last_observed_at) VALUES (1, 'song', 'Song', 'song', 'song', 'music', 0, 0)",
		"INSERT INTO playbacks (channel_id, track_id, start_at, start_authoritative, first_observed_at, last_observed_at, reason, uncertain) VALUES ('chn_2', 1, 0, 0, 0, 0, 'initial_observation', 0)",
	} {
		if _, err := c.s.Store.Write().ExecContext(t.Context(), q); err != nil {
			t.Fatal(err)
		}
	}
}
