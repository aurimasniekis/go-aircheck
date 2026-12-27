# Architecture

```text
browser ── HTTPS ──▶ one Go process ──▶ one SQLite file (WAL)
                     ├─ /            interface, embedded, strict CSP with a nonce
                     ├─ /api/v1      JSON API, described by api/openapi.yaml
                     ├─ /mcp         the same operations as tools (optional)
                     ├─ /terralink   the same resources for Terraform (optional)
                     └─ workers      jobs, webhooks, Pulse,
                                     radio, schedules, metadata, reminders
```

What AirCheck does with broadcasts:

```text
station, TV24 ──▶ collectors ──▶ history ──▶ guide, statistics, exports
                                    │
                                    ├──▶ metadata queue ──▶ TMDB, TheTVDB, MusicBrainz
                                    │          │
                                    └──▶ watchlists ◀──┘ ──▶ events: Pulse, webhooks
```

| Package | What |
| ------- | ---- |
| `provider`, `metadata` | What a source can do, and one package for each source |
| `sources` | Configured providers, their keys, health and clients |
| `channels` | Channels, their state, and which token may read which |
| `radio`, `guide` | Collecting and reading playbacks and schedules |
| `media` | Matching, the catalogue, pictures |
| `watch` | Watchlists and reminders |
| `analytics` | Periods and buckets of local time |
| `pwrimport` | The history of the former tracker |

See [the broadcast model](broadcast-model.md) and [the event model](event-model.md).

## Who owns what

| Layer | Owner | Example |
| ----- | ----- | ------- |
| Generic server code | go-x | sessions, audit chain, migrations, SSE |
| Generic interface code | ts-x-ui | shell, tables, forms, settings pages |
| Composition | this repository | which modules exist, names, permissions |
| The product | `internal/<domain>`, `web/src/<domain>` | broadcast, media, watchlist and statistics modules |

Something generic that is missing goes to its library, not into this
repository.

## Decisions

- **A module is a value.** `modules.Module` holds the permissions, operations,
  events, settings, jobs and storage of one part. What is off is not in the
  list, so its endpoints do not exist, its jobs do not run and its permissions
  cannot be granted. Hiding a page is only for convenience.
- **One transaction per change.** `store.Record` writes the change feed, the
  audit entry and the outgoing events with the data. Nothing is announced that
  was rolled back.
- **The API is declared once.** An operation has a rule (public, signed in, or
  a permission); the server refuses to start without one. The OpenAPI file, the
  MCP tools and the TypeScript types come from it.
- **Optimistic versions.** Things that are edited have an ETag. A change based
  on an old version answers 412 and the form keeps what was typed.
- **Secrets are never returned.** The API says that one is stored. Leaving it
  out keeps it; removing it is explicit. They are sealed with the master key.
- **Live updates name, they do not carry.** The stream says "user 42 changed"
  and the interface fetches what it shows, which checks permissions as any
  request does. A stream ends with the session or token that opened it, and so
  does a download: everything under `/exports/` is served that way.
- **Streams follow the caller's roles.** A stream remembers the roles it read
  from the database. Whatever changes the roles or the state of an account
  writes a `user` entry to the change feed in the same transaction, so the
  stream reads them again when it reaches one of its caller's own account,
  before it decides about that entry and those after it. New code that changes
  roles must record the change too. Entries have no gaps between their numbers
  until old ones are cleaned up; after a gap the stream also reads again.
  - A stream that is behind may still name changes made before a role was
    removed, but none made after it that the caller may not see.
  - If the roles cannot be read, the stream ends before the change it could not
    decide about. The client reconnects after the last change it was sent.
  - What a role may do is part of the program. A new version starts with new
    streams. An application that changes it while running is followed from the
    next change on, if `App.rolePermissions` answers with the new definition.
- **A change is stored only while its caller may make it.** For a request
  with a caller, `store.Tx` first confirms in the transaction of the write that
  the session or API token is still valid, the account enabled and the
  operation's permission held. A refused change stores nothing, answers 401
  when the session or token has ended (a disabled account too) and 403 when
  only the permission is gone, and is audited as `denied` under the name of the
  change.
  - The permission comes from the operation's rule; Terraform handlers get it
    from the context `terralink.Allow` returns. A request whose caller cannot
    be confirmed, or for which nothing was required, cannot write.
  - The server's own work says so: `store.System` (setup, the command line,
    start-up, scheduled jobs) or `store.Unconfirmed`. Then `store.Tx` is a
    plain transaction. A context with neither a caller nor one of these cannot
    write, so a fresh context in a handler is refused. `store.System` does not
    take a request's caller out of the confirmation.
  - `store.Unconfirmed` is for what the server records about work already done,
    such as a delivery attempt or a tool call, for the run of a job someone
    started, and for writes with their own check, which includes single
    sign-on.
  - The database's own `DB.Tx` and `Write()`, which `store.Store` embeds, ask
    nothing. They are for start-up and background work only.
  - go-x removes old audit events in batches, each in a transaction of its
    own, and the caller is confirmed in every one (`store.Confirmation`). A
    cleanup that is refused between two batches stops: what it removed stays
    removed, and the answer and the audit entry state how much that was.
- **Account changes confirm the session.** The sign-in API puts a check in
  the context of each account change a signed-in user asks for, and when they
  create or revoke an API token of their own. The account store and the token
  store call it in the transaction that writes, so the session must be live and
  the account unchanged at that moment. A refused change stores nothing,
  answers 401 (linking an identity redirects with `sso_error=failed`) and is
  audited with the reason `account_changed`. A new write of this kind goes
  through `Store.change` in `internal/identity`, and a wrapper around either
  store has to pass the context on. Sessions and accounts share one database.
- **SQLite with one writer.** Enough for one server and simple to back up. An
  application that needs several servers needs another store.

- **Collecting does not wait for metadata.** They have separate workers. See
  [collection](collection.md).
- **What was observed is not rewritten.** Matches and corrections are kept beside
  it.

## A request

`httpserver` → security headers, request ID, log, metrics → session or token →
CSRF check for sessions → rule of the operation → handler → `store` transaction,
which confirms the caller again
→ JSON, or a problem document. Unknown addresses below `/api` answer 404 as a
problem; everything else is the interface.
