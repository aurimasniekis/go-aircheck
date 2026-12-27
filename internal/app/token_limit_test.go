package app_test

import (
	"net/http"
	"testing"

	"github.com/aurimasniekis/go-x/auth/sqlstore"
	"github.com/aurimasniekis/go-x/auth/token"
	"github.com/aurimasniekis/go-x/auth/webapi"
	"github.com/aurimasniekis/go-x/sqlitedb"
)

// The limit of the API token that sets a limit is the one it has when the
// change is stored.
func TestOwnLimitCountsAtWrite(t *testing.T) {
	t.Parallel()
	const other = "tok_other"
	overAPI := func(days int) func(*caller) func() *http.Response {
		return func(c *caller) func() *http.Response {
			return request(c, "PUT", "/api/v1/token-limits/"+other, map[string]any{"channels": []string{}, "history_days": days}, nil)
		}
	}
	overTerraform := func(operation string, states ...string) func(*caller) func() *http.Response {
		return func(c *caller) func() *http.Response {
			body := map[string]any{"protocol": "1", "contract": c.s.Link().Contract()}
			for _, state := range states {
				body[state] = map[string]any{"token_id": other, "channels": nil, "history_days": 7}
			}
			return request(c, "POST", "/terralink/v1/links/"+c.s.Link().ID()+"/resources/token_limit/"+operation, body, nil)
		}
	}
	const none, days, tighter = 0, 30, 1
	for _, tc := range []struct {
		name string
		send func(*caller) func() *http.Response
		// The days of the caller's own limit when it asks, and at the write.
		asks, writes int
		status       int
	}{
		{name: "limited meanwhile", send: overAPI(7), asks: none, writes: days, status: http.StatusForbidden},
		{name: "limited meanwhile, lifting", send: overAPI(0), asks: none, writes: days, status: http.StatusForbidden},
		{name: "limit narrowed", send: overAPI(7), asks: days, writes: tighter, status: http.StatusForbidden},
		{name: "limit removed", send: overAPI(7), asks: days, writes: none, status: http.StatusOK},
		{name: "terraform create", send: overTerraform("create", "planned"), asks: none, writes: days, status: http.StatusForbidden},
		{name: "terraform update", send: overTerraform("update", "prior", "planned"), asks: none, writes: days, status: http.StatusForbidden},
		{name: "terraform delete", send: overTerraform("delete", "prior"), asks: none, writes: days, status: http.StatusForbidden},
		{name: "terraform, limit removed", send: overTerraform("create", "planned"), asks: days, writes: none, status: http.StatusOK},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			c := newCaller(t, true)
			c.admin.Want(http.StatusOK, "PUT", "/api/v1/token-limits/"+other, map[string]any{"channels": []string{}, "history_days": 3}, nil)
			tokens, err := sqlstore.Tokens[webapi.TokenScope](c.s.Store.DB).List(t.Context(), token.Filter{OwnerID: c.id})
			if err != nil || len(tokens) != 1 {
				t.Fatalf("tokens: %d, %v", len(tokens), err)
			}
			own := tokens[0].ID
			limitOwn := func(tx *sqlitedb.Tx, days int) error {
				_, err := tx.ExecContext(t.Context(), "DELETE FROM token_limits WHERE token_id = ?", own)
				if err == nil && days != none {
					_, err = tx.ExecContext(t.Context(), "INSERT INTO token_limits (token_id, channels, history_days, updated_at) VALUES (?, '[]', ?, 0)", own, days)
				}
				return err
			}
			if err := c.s.Store.DB.Tx(t.Context(), "test.limit", func(tx *sqlitedb.Tx) error { return limitOwn(tx, tc.asks) }); err != nil {
				t.Fatal(err)
			}
			var before string
			got := endBeforeWrite(t, c.s, tc.send(c),
				func(tx *sqlitedb.Tx) error { return limitOwn(tx, tc.writes) },
				func(tx *sqlitedb.Tx) { before = storedData(t, tx) })
			if got.status != tc.status {
				t.Errorf("answered %+v, want %d", got, tc.status)
			}
			if now := storedData(t, c.s.Store.Read()); (now == before) != (tc.status != http.StatusOK) {
				t.Errorf("stored %s, was %s", now, before)
			}
			// The caller has its permission all the same: only its limit is in
			// the way.
			var log list[auditEvent]
			c.admin.Want(http.StatusOK, "GET", "/api/v1/audit-events?actor_id="+c.id, nil, &log)
			for _, ev := range log.Items {
				if ev.Outcome == "denied" {
					t.Errorf("recorded %q as denied: %q", ev.Action, ev.Reason)
				}
			}
		})
	}
}
