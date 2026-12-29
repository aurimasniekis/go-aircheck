# Changelog

The format follows [Keep a Changelog](https://keepachangelog.com), and versions
follow [Semantic Versioning](https://semver.org).

## Unreleased

## 0.1.9 - 2026-12-29

### Changed

- The interface uses ts-x-ui 0.6.1.
- In the dialog of a new provider, a change of the service clears the API key,
  the regions and **Ask every**.
- **More** in the dialog of a provider stays open while **Ask every** is only
  partly typed.
- A long webhook address no longer widens the webhook table; it is cut
  short.
- A refused role is said at the Role field of the user dialog.
- **Try again** shows that it is running where the error stays in place during the
  reload.

### Fixed

- A refused name in the watchlist dialog leaves the focus where it is when you
  have typed on since Save, also in the field you sent it from.
- **Guide → Timeline**: a phone turned late in the day keeps following the clock.

## 0.1.8 - 2026-12-29

### Changed

- The interface uses ts-x-ui 0.6.0.
- In a dialog or settings form that is refused, the first wrong field takes the
  focus, unless you have moved on, and keeps its message until its value
  changes.
- After a refusal, Save asks the server again.
- In the dialog of a provider, **More** opens when a field in it is refused. A
  refusal of a field that the service does not have is said above the form.
- With two-factor sign-in, signing in again in **Your session has ended** keeps
  the page and a half-filled form, for the same user.
- A table that could not be reloaded keeps its rows and says above them that
  they may be out of date, with a button to try again.
- **Guide → Timeline**: turning a phone and back leaves a moved timeline where
  it was. A programme that runs at most 5 minutes into the next still shares its
  line; its times stay as they are.
- The audit log names a webhook by scheme and host.
- The server log names Pulse by scheme and host.
- The log names an MCP server by its scheme and host only.
- Every server of a Pulse address list needs a scheme and takes no user or
  password. A list that is already stored keeps working.

## 0.1.7 - 2026-12-28

### Added

- `GET /api/v1/changes?live=1` takes `within`, a number of seconds, and replays
  the changes of that time. See Integration contracts.

### Changed

- The interface uses ts-x-ui 0.5.0.
- When a page connects for live updates, it asks for the changes made while it
  loaded, and loads again only what they affect.
- A message that appears while a dialog is open is shown above it, at the top of
  the screen, and can be used there.
- A number that is only partly typed is not sent, in settings and in dialogs;
  the field says to complete it or clear it.
- **Settings → Token access**: Enter saves a limit.

## 0.1.6 - 2026-12-28

### Changed

- **Guide → Timeline** is drawn by the timeline of ts-x-ui. The hours have the
  day and the time zone above them, and the present time, or 19:00 on another
  day, is a little further from the left edge. A very short programme is drawn
  narrower and no longer covers the next one. One that runs at most 5 minutes
  into the next is drawn up to where that starts; its times stay as they are.
  On a keyboard, the arrow keys move between programmes and Tab goes past the
  grid. On a slow phone, opening the timeline takes longer than before.

## 0.1.5 - 2026-12-28

### Changed

- The interface uses ts-x-ui 0.4.0.

### Fixed

- A dialog keeps the record it was opened for.
- When a record changed while its dialog was open, saving says so and keeps
  what you typed.
- A correction of a film or series can be saved after its details are fetched
  again.
- Of several records asked for, only the last one opens. A record that cannot
  be loaded is said.
- **Settings → Token access**: **Limit a token** offers only tokens without a
  limit, and says so when every token has one. It asks for a channel or a number
  of days before it adds a limit.
- A limit is edited for its own token. The limit of a token that is not one of
  yours, revoked or somebody else's, is marked and shows the token's ID.

## 0.1.4 - 2026-12-28

### Added

- A link to IMDb on the page of a matched programme, and at the top of the page
  of a film or series, when its IMDb number is known. On the page of a title it
  replaces the IMDb button under **Elsewhere**.

### Changed

- On a phone, the covers in playback lists are closer to the time, about as far
  from it as from the title. The titles have more room.

### Fixed

- **Guide → Timeline** opens another day in the evening, not where the day before
  it was.
- Today's timeline follows the time until you move it. It no longer jumps back to
  the present while you read another time.

## 0.1.3 - 2026-12-27

### Changed

- With a time zone set under **Settings → General**, the Time field on the Radio
  page reads and shows times in it, not in the zone of the browser, and names it
  below the field. Relative times and their tooltips use it too. A time typed in
  another zone now finds what was played at that time as the page shows it.
- The Time field on the Radio page and the two days of an own period have a
  button inside that empties them.
- Other open tabs go on without a reload after a password change, after you
  confirm your password or second factor again and after you turn two-factor
  sign-in on.
- The page always has its scrollbar, so it does not move sideways between short
  and long pages.
- On a phone, playback lists no longer leave a gap after the time: the day under
  it has no weekday.
- The interface uses ts-x-ui 0.3.0.

### Fixed

- On a phone, the covers under "What was that song?" line up and the titles have
  more room: the day is under the time.
- A channel that was just turned on no longer stays "Waiting" in an open list
  after its first successful collection.

## 0.1.2 - 2026-12-27

### Changed

- The storage page estimates the size of the audit log from the length of each
  stored column. The total and the cleanup preview use the same measure. The count
  of events is exact.
- Resetting a user's two-factor sign-in ends their sessions and live updates, as
  a new password or disabling the account does. If the sessions cannot be ended,
  nothing changes and the request fails.
- When an administrator disables or deletes an account, sets a new password for
  it or resets its two-factor sign-in, its API tokens are revoked for good.
  Enabling the account again brings none back: scripts, assistants and Terraform
  need new tokens. If a token cannot be revoked, nothing changes and the request
  fails. The audit log entry has `access_ended` and `tokens_revoked`, the number
  of tokens. A change of roles or names revokes nothing, and neither does a
  password that people change themselves. Enabling an account revokes any API
  token it has and ends any session. The audit log entry has `tokens_revoked` when
  there were any.
- The audit log names how someone acted: `via` is `session` or `token`, and
  `run` is the ID of that session or token. Older entries keep `token <id>`, so
  a search for one form does not find the other.
- Live updates close at once when their session ends or is replaced: by a
  sign-out, a new password, a two-factor reset, disabling or deleting the account,
  confirming your password or second factor again, or turning two-factor sign-in
  on. They close within 30 seconds when a session expires, or an API token is
  revoked or expires or its owner is disabled. The connection closes without an
  `end` event. The interface reconnects by itself; other clients must handle a
  closed connection. After a password change, other open tabs may need a reload.
- Open live updates follow the roles of the account, and with an API token its
  scope. New roles count for every change made after them. If the roles cannot
  be read, the connection closes, and the client resumes where it was.
- Saved roles are in force also when the client disconnects before the answer.
- An MCP `subscriptions/listen` ends within 30 seconds of its API token being
  revoked or expiring, or its owner being disabled. A tool call that is already
  running finishes and is answered.
- A change of your own password, two-factor sign-in, recovery codes or linked
  identities is stored only while the session is valid and the account is as the
  request found it. Otherwise nothing is stored, the answer is 401 (linking an
  identity returns with `sso_error=failed`), and the audit log has the reason
  `account_changed`.
- An API token of your own is created or revoked only while the session is valid
  and the account is as the request found it. Otherwise nothing is stored, the
  answer is 401, and the audit log has the reason `account_changed`.
- Unlinking an identity ends its sessions, and the first single sign-on of a new
  account puts its role in force, also when the client disconnects.
- A download of playbacks or schedules stops, and counts as failed, when you sign
  out, confirm or change your password, or turn on two-factor sign-in before it
  is complete. It also stops when its session or API token is revoked or
  expires, within 30 seconds at most. Over HTTP/1.1 or later an incomplete answer
  is an error.
- Live updates that have closed send none of the changes they had already read.
  The client gets them when it resumes.
- A change is stored only while its caller may make it: the session or API token
  is valid, the account enabled and the permission held at the moment of
  storing. Otherwise nothing is stored. The answer is 401 when the session or
  token has ended or the account is disabled, and 403 when only the permission is
  gone. The audit log has the change as `denied`, with the reason `access_ended`
  or `permission_removed`. A 401 or 403 that a change answers for a reason of its
  own, such as the limit of a token, has no such entry.
- A storage cleanup is in the audit log also when the client disconnects or a
  removal fails halfway. The entry says what was removed. It has `incomplete` when
  a removal stopped with an error after it had removed some entries, so the rest
  may still be there.
- A cleanup of the audit log confirms its caller before each batch. When their
  access ends, or the permission goes, it removes no more and answers 401 or
  403. What it removed stays removed: the answer says how many entries that
  was, and the audit log has the cleanup as `denied` with the count and size.
- An API token sets a token limit only while it has none of its own at the moment
  of storing. Otherwise the answer is 403.
- `Authorization: Bearer` without a token answers 401. With another scheme, such
  as a proxy's `Basic`, the browser session counts.
- A download of playbacks or schedules reads the database in parts and writes
  each part with the database free, so slow downloads leave other requests
  answered.

### Fixed

- An open Radio page shows new covers at once. Before, they came with a later
  refresh.
- The Time field of "What was that song?" on the Radio page has a Clear button.
  On an iPhone, the Reset of the picker did not empty the field.
- On a phone, the time column of a playback list keeps one width. The day of an
  older play is now under its time, in small text.
- `aircheck backup` works with a relative data directory, such as the default
  `data`, and with a relative `-dir`. Before, it failed with "invalid uri
  authority", wrote no file and exited 1. Anyone who ran it with a relative path
  had no copies. An absolute path always worked.

## 0.1.1 - 2026-12-27

### Changed

- The name is written AirCheck in the interface, the documentation and the README.
  Commands, paths, event names and AIRCHECK_ variables keep the lower-case name.

### Fixed

- Saving works behind a proxy that compresses answers, such as Cloudflare. It
  failed with "the resource changed" for channels, providers, watchlists, users,
  settings, webhooks and media corrections.
- `import pwr-tracker --dry-run` no longer adds the provider and the channel of
  the station when they are missing.
- Importing no longer publishes an event for the provider it adds.
- On a phone, pages with long titles are no longer wider than the screen: the
  guide, radio, statistics and home. An empty time field stays inside its card
  on iOS, and Just played shows today's songs with the time only.
- Browsers and phones that do not read an SVG icon now show one: added
  `favicon.ico`, an icon for the iOS home screen and a web app manifest.
- Statistics, Rotation: "Repeats" showed 100 times the real percentage.

## 0.1.0 - 2026-12-26

The first release.

### Radio and television

- Follows what Power Hit Radio plays: now playing, tracks, artists and shows, and
  what was on at any moment.
- Television schedules of ten European markets from TV24: now and next, a
  timeline and an agenda, with every move and cancellation.
- History that is not rewritten, with gaps shown, and exports as CSV and JSON.
- Statistics of airplay, top lists, rotation, hours of the week and coverage.

### Films, series and music

- TMDB and TheTVDB for films and series, MusicBrainz and the Cover Art Archive for
  music.
- Matches with reasons, that you can correct for one broadcast, a channel or
  everywhere.
- Discover: what is on, by genre, rating, votes, channel and time.

### Watchlists and integrations

- Watchlists with conditions, cooldowns, and reminders that move with the schedule.
- An MCP server for assistants, with tokens limited to channels and to recent
  history.
- Events to Pulse and signed webhooks, a JSON API with an OpenAPI document, and
  Terraform through TerraLink.

### Running it

- One program or container with the interface inside, and one SQLite file. Online
  backup, retention, metrics and health checks.
- Accounts with roles, two-factor sign-in, single sign-on, API tokens and an audit
  log.
- Imports the history of go-pwr-tracker, and compares every playback.
