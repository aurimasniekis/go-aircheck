# Integration contracts

What the Go server promises to `ts-x-ui`'s default adapters. `api/openapi.yaml`
is generated from the server and is authoritative for shapes; this page says
what is stable and why. Everything is below `/api/v1`.

## Conventions

| Topic | Contract |
| ----- | -------- |
| Errors | RFC 9457 `application/problem+json` from go-x `apperr`: `status`, `code`, `title`, `detail`, `errors: [{field, message}]`; request ID in `X-Request-ID`; `Retry-After` on 429 |
| Sessions | HttpOnly cookie from go-x `auth/webapi`; unsafe requests need `X-CSRF-Token`, whose value `GET /auth/me` returns |
| Tokens | `Authorization: Bearer …`, same permissions model. With it the cookie is not read, and a bad or empty token is 401; other schemes leave the session |
| Audit actor | `via` is `session` or `token`, `run` the session's or the token's ID |
| Permissions | `object:action`; `*` matches anything |
| Changes | stored only while the caller may make them. When access ends before that, nothing is stored: 401 when the session or token has ended or the account is disabled, 403 when only the permission is gone. The audit log has it with the outcome `denied` and the reason `access_ended` or `permission_removed`. The account's own API tokens are created and revoked in the same way: 401, and the reason is `account_changed` |
| Lists | complete: `{items: []}`; paged: `{items: [], next_cursor?}` with `limit` and `cursor` |
| Versions | `ETag` on resources that can be edited, `If-Match` on `PUT`; 412 when someone else was faster |
| Secrets | never returned. `has_<secret>` says one is stored; leaving the field out keeps it; `clear_<secret>: true` removes it |
| Live changes | SSE `GET /changes` (go-x `changefeed`): `position`, `change {seq,type,id,action}`, `gap`; `position` with `within` is in [Changes of the last seconds](#changes-of-the-last-seconds). A change, a replayed one too, is sent only if the caller's roles and, with a token, its scope allow it; the channel limit of a token does not filter changes, it limits only what the token reads. New roles count for every change made after them; a stream that is behind may still send changes made before a role was removed. The connection closes, with no last event: at once when its session is ended or replaced, by a sign-out, a new password, disabling or deleting the account, a two-factor reset, confirming your password or second factor again or turning two-factor sign-in on; within 30 s when its session expires, or its API token is revoked or expires or the token's owner is disabled; when the caller's roles cannot be read; and when the server shuts down. Reconnect then |

## Changes of the last seconds

`GET /changes?live=1` with no position starts at the newest change. It sends a
`position` event first and then only what changes from there on. A page that
read its data before it opened the stream adds `within=S`, a whole number of
seconds: the stream then also replays the changes of the last S seconds. S is
the time since the page's first request began, plus a margin.

- `within` counts only with `live=1` and no position (`after` or
  `Last-Event-ID`); otherwise it is ignored, whatever its value. When it counts,
  a negative or malformed value gets 400. A value above 300 is not an error: the
  replay is then not covered. A negative or malformed position always gets 400.
  These answers are plain text.
- When the replay is covered, the event is `position`, its id is `seq`, and its
  data is `{"seq":N,"within":S,"latest":M}`. `seq` (N) is the position before the
  first replayed change. `latest` (M) is the newest change when the stream read the
  log. Changes after N up to M are replayed, later ones are live. N equals M when
  nothing was replayed.
- It is covered when S is at most 300, when at most 1000 changes were recorded
  in that time, and when the log reaches back that far. Otherwise the data is
  `{"seq":N}` with the newest N, and no `within` or `latest`. The stream goes on
  live. No `gap` is sent for this. A client that sent `within` and finds none in
  the data fetches its data again, after this event. It uses `seq` in place of
  `latest`: every change that follows is new.
- A replayed change passes the same filter as a live one. The caller's roles, and
  with a token its scope, decide whether it is sent.
- A change's time is when it was recorded, before its commit. The margin must cover
  the longest write transaction.
- The client keeps the first `latest`. A change with a higher `seq` is new to the
  page, and one with a lower or equal `seq` may be a replay. It does not wait for
  `latest` itself to arrive, because a filter can hide it. A reconnect sends no
  `position`. Replayed changes may already be in the page's data; reading again the
  resource a change names is harmless.
- If the stream fails before its `position` event, a new stream needs a new `within`
  value, because EventSource repeats the same URL.

## Endpoints

| Endpoint | Module | Notes |
| -------- | ------ | ----- |
| `/auth/*` | core | go-x `auth/webapi`: `me`, `login`, `login/2fa`, `logout`, `logout/others`, `reauth`, `password`, `2fa/*`, `sessions`, `tokens`, `identities`, `sso/*`. Linking an identity (`sso/{provider}/link`) needs a recent sign-in. When two-factor sign-in is on, starting it also needs a recent second factor, and finishing it a session that has passed one at any time. |
| `GET /setup` `POST /setup` | core | public. `{required}`; `{token, username, display_name, password}` creates the first administrator with the one-time token from the server log and answers 201 with the account, without signing in; 403 for a wrong token, 429 after too many, 404 once an account exists |
| `GET /features` | core | signed in. `{name, version, timezone, features: {<module>: bool}}`; `name` and `timezone` come from the general settings, an empty `timezone` means the browser's |
| `GET /access` | core | signed in. `{roles: [{id,label,description,permissions}], permissions: [{id,label}]}`, weakest role first |
| `GET/PUT /preferences` | core | the caller's own interface preferences: `{value: object}`, at most 64 KiB |
| `GET /version`, `GET /health` | core | go-x `buildinfo`, `health` |
| `GET/PUT /settings/{section}` | core | versioned; sections `general`, `retention`, and `mcp`, `pulse`, `webhooks` while their module is on |
| `/users`, `/users/{id}`, `/users/{id}/reset-two-factor` | users | versioned. A new password, disabling and a two-factor reset end the user's sessions and revoke their API tokens for good, as deleting does. Enabling ends and revokes what is left of either, so it brings none back. A change of roles or names, and a password people change themselves, revoke nothing. The audit entry has `access_ended` and `tokens_revoked`; of enabling, only `tokens_revoked`, and only when there were any. After a two-factor reset the password alone signs in, until the user turns two-factor on again |
| `GET /audit-events`, `POST /audit-events/verify` | audit | filters `action, actor_id, target_kind, target_id, outcome, since, until` |
| `GET /jobs`, `POST /jobs/{name}/run` | jobs | `{name, description, interval_seconds, running, last_run_at, last_duration_ms, last_error, next_run_at, runs, failures}`; run answers 202 at once, 409 while the job is running |
| `GET /storage`, `POST /storage/{category}/cleanup` | storage | `{database: {size_bytes, wal_bytes}, disk: {total_bytes, free_bytes}, categories: [{id,label,description,count,bytes,oldest_at,cleanable}], checked_at}`; cleanup takes `{older_than_days, dry_run}`, both required, and answers `{count, bytes, dry_run}`. The audit log has `storage.cleanup` with what was removed, and `incomplete` when it stopped halfway. A cleanup of the audit log stops when its caller's access ends: it answers 401 or 403 with the number of entries removed until then, and the audit log has it as `denied` |
| `GET /mcp-tools`, `GET /mcp-activity`, `POST /mcp` (at the root, not below the prefix) | mcp | tools come from the OpenAPI document; `POST /mcp` accepts API tokens only, never the session cookie. A `subscriptions/listen` ends with its token, checked every 30 s; a tool call already running finishes and is answered |
| `GET /pulse/status`, `POST /pulse/test` | pulse | |
| `/webhooks`, `/webhooks/{id}`, `/webhooks/{id}/test`, `/webhooks/{id}/rotate-secret`, `/webhook-deliveries`, `/webhook-deliveries/{id}/retry`, `/event-types` | webhooks | versioned; create and rotate-secret answer with `secret`, which is shown only then |
| `GET /terralink` | terralink | what the Link serves, its resource types and their attributes |
| `/provider-types`, `/providers`, `/providers/{id}`, `…/test`, `…/discover` | sources | versioned; the key is never returned |
| `/channels`, `/channels/{id}`, `/channels/bulk`, `DELETE /channels/{id}/history`, `/token-limits` | channels | versioned; by ID or short name, also a former one. A token limit stays in the list after its token is revoked, until it is lifted |
| `/now-playing`, `/playbacks`, `/playbacks/at`, `/tracks`, `/artists`, `/radio-programs`, `/stats/radio/*` | radio | paged; `from` and `to` are local dates or times with an offset |
| `/guide/*`, `/airings`, `/schedule-changes`, `/stats/television` | guide | paged |
| `/media`, `/people`, `/genres`, `/matches`, `/music/{kind}/{id}`, `/metadata/*`, `/artwork` | media | decisions are `POST …/decision` |
| `/watchlists`, `/watchlists/try`, `/watchlist-matches` | watch | versioned |
| `/exports/playbacks`, `/exports/airings` | radio, guide | CSV or JSON, streamed. The connection closes before the end when the session or token that started the download ends, or when the rest cannot be read: over HTTP/1.1 or later an incomplete answer is an error |

A disabled module's endpoints are not registered and answer 404 as a problem.
