# The former tracker

AirCheck replaces `go-pwr-tracker`, a small service that followed one station.
This is what it did, and where it is now.

## Functions

| Tracker | AirCheck |
| ------- | -------- |
| Now playing, with freshness | **Home**, **Radio**; `GET /now-playing` |
| Activity feed with search and segments | **History → Played**; `GET /playbacks` |
| Tracks and artists, with totals, first and last | **Radio → Tracks**, **Artists** |
| Summary with comparison and coverage | **Statistics**; `GET /stats/radio/summary` |
| Top tracks and artists with change | `GET /stats/radio/top` |
| Airplay by hour, day or week | `GET /stats/radio/airplay` |
| Hours of the day, weekday by hour | `GET /stats/radio/distribution` |
| Collector status | **Settings → Channels**, **Health** |
| Raw answers, when turned on | Left out. They could have personal data in them |
| FlareSolverr as another way to fetch | Left out. It was off, and is not needed |
| Open to everyone on the network | Accounts and tokens. `/api/v1` has other addresses and shapes |

New are shows and presenters, the lookup of a moment, rotation, exports, covers
and albums, events, watchlists and MCP.

## The collector

Kept as it was, since it proved itself: one request a minute, the station's `uid`
as the identity, a plausible `date` as the start, inference without a `uid`,
back-off up to 15 minutes, and a pause of five intervals counts as a gap.

## The database

SQLite, schema version 1.

| Table | Content |
| ----- | ------- |
| `artists` | Name as first seen, and its key |
| `tracks` | Title, artist, `music` or `segment`, first and last seen |
| `plays` | Track, `uid`, start, whether the station gave it, times seen, reason, uncertain |
| `observations` | Every answer: time, track, play, `uid`, the raw date, the show |
| `collector_state` | The current play and the latest success and error |

Times are RFC 3339 texts in UTC with milliseconds.
