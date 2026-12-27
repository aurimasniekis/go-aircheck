# Events

The same events go to [Pulse](pulse.md) and to
[webhooks](integrations.md#webhooks). `GET /api/v1/event-types` lists them.

## Envelope

CloudEvents 1.0. The type is `aircheck.<name>.v1`. A change that breaks readers
gets a new number; new fields do not.

```json
{
  "id": "evt_01jg3n5w9c7m2x8q4r6t0v1y3z",
  "source": "aircheck",
  "type": "aircheck.track.started.v1",
  "subject": "184220",
  "time": "2026-12-24T16:30:12.501Z",
  "specversion": "1.0",
  "data": {}
}
```

## Radio

| Event | When |
| ----- | ---- |
| `track.started` | A station began to play something |
| `track.ended` | It moved on |
| `track.discovered`, `artist.discovered` | Played for the first time on record |

```json
{
  "playback_id": 184220,
  "channel": { "id": "chn_…", "slug": "power-hit-radio", "name": "Power Hit Radio", "type": "radio", "timezone": "Europe/Vilnius" },
  "track_id": 912,
  "kind": "music",
  "artist": "Mira Vale",
  "title": "Paper Lanterns",
  "program": "Evening Drive",
  "started_at": "2026-12-24T16:30:04Z",
  "start_reported": true,
  "observed_at": "2026-12-24T16:30:12Z",
  "uncertain": false
}
```

`kind` is `segment` for what is not music. `start_reported` is false when the
start is only when it was first seen. `track.ended` adds `ended_at`.

## Television

| Event | When |
| ----- | ---- |
| `program.scheduled` | A programme was added to a schedule that was known |
| `program.updated` | Its text changed |
| `program.rescheduled` | It moved |
| `program.cancelled` | It left the schedule before it began |
| `program.starting_soon` | It starts in a few minutes |
| `program.scheduled_start`, `program.scheduled_end` | The schedule says it starts or ends now |

A day that is collected for the first time makes no `program.scheduled`.

```json
{
  "airing_id": 55102,
  "channel": { "id": "chn_…", "slug": "kanalas-vienas", "name": "Kanalas Vienas", "type": "television", "timezone": "Europe/Vilnius" },
  "title": "Druskos keliai",
  "category": "movie",
  "start_at": "2026-12-24T19:30:00Z",
  "end_at": "2026-12-24T21:20:00Z",
  "media_id": 31,
  "media_title": "Roads of Salt",
  "changes": [
    { "field": "start_at", "before": "2026-12-24T19:00:00Z", "after": "2026-12-24T19:30:00Z" }
  ]
}
```

`season`, `episode`, `media_id` and `media_title` are there when known. `changes`
is part of updates and moves, and `starts_in_minutes` of `starting_soon`.

## Films, series and matching

| Event | When |
| ----- | ---- |
| `media.discovered` | A film or series is known for the first time |
| `metadata.matched` | A programme was identified |
| `metadata.updated` | Details were fetched again |
| `metadata.corrected`, `metadata.unmatched` | A person chose, or refused, a match |
| `metadata.enrichment_failed` | Given up after several tries |

```json
{
  "media_id": 31, "kind": "movie", "title": "Roads of Salt", "original_title": "Roads of Salt", "year": 2019,
  "listing_id": 804, "listing_title": "Druskos keliai", "confidence": 0.95
}
```

## Watchlists

| Event | When |
| ----- | ---- |
| `watchlist.matched` | Something it waits for was scheduled or played. Once for each broadcast |
| `watchlist.upcoming` | A reminder |
| `watchlist.updated` | A matched programme moved, was cancelled, or no longer fits; `reason` says which |

```json
{
  "watchlist": { "id": "wat_…", "slug": "good-films-tonight", "name": "Good films tonight" },
  "airing": { "airing_id": 55102, "title": "Druskos keliai", "start_at": "2026-12-24T19:30:00Z" },
  "starts_in_minutes": 30,
  "lead_minutes": 30
}
```

`airing` is the whole object from *Television*. For the radio there is `playback`
with `id`, `channel`, `artist`, `title` and `at` in its place.

## Providers and channels

`provider.degraded`, `provider.recovered`, `collection.failed`,
`collection.recovered`, `channel.discovered`, `channel.unavailable`,
`channel.recovered`, `channel.history_deleted`, and `created`, `updated` and
`deleted` of things people manage.

## What is not published

- `program.started` and `program.ended`: a schedule does not prove a broadcast.
  The `scheduled_…` events say what is known.
- Changes of past playbacks: AirCheck does not rewrite them.
- Automatic "nothing found" results: they are normal and many.
