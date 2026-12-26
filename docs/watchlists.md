# Watchlists

A watchlist waits for something, and tells you once.

<Shot name="watchlist" alt="A watchlist with its rule, and the coming broadcasts it found with the time of each reminder" caption="A watchlist, its rule and what it found." />

## Conditions

| Field | For | Example |
| ----- | --- | ------- |
| `title` | television | contains `olimpin` |
| `category` | television | `movie`, `series`, `sports` … |
| `genre`, `person` | television | `Science Fiction` |
| `media` | television | the ID of a film or series; **Watch for it** on its page sets it |
| `rating` | television | at least `7.5`, of 10 |
| `year` | television | at least `2020` |
| `live`, `premiere` | television | |
| `artist`, `track` | radio | |
| `time`, `weekday`, `tag` | both | `18:00-23:30`, `6`, a tag of the channel |

Several values of a condition mean any of them. All conditions must hold, or one
is enough: your choice. Each can be turned around with *not*. **Try it** shows what
a rule would match before you save it.

## Waiting for metadata

A rating or a genre is often not known when a programme appears. The watchlist
then waits, and decides when the metadata arrives. When it will not arrive,
because the programme was not recognised, the answer is no.

## Reminders

`lead_minutes` sends `watchlist.upcoming` that long before the start. When the
programme moves, the reminder moves with it, and a reminder that was due for the
old time is not sent. When it is cancelled, you get `watchlist.updated`.

## No repeats

A broadcast is announced once per watchlist, however often it is updated.
`cooldown_minutes` also keeps later broadcasts of the same programme or track
quiet for a while.

Creating a watchlist shows what is already scheduled but publishes nothing for
it. Importing history publishes nothing at all.

## Examples

Well-rated films in the evening, with a reminder:

```json
{
  "name": "Good films tonight",
  "enabled": true,
  "rule": {
    "target": "television",
    "conditions": [
      { "field": "category", "values": ["movie"] },
      { "field": "rating", "op": "at_least", "values": ["7.5"] },
      { "field": "time", "values": ["19:00-23:30"] }
    ],
    "lead_minutes": [30]
  }
}
```

An artist on the radio, at most once a day per track:

```json
{
  "name": "My favourite band",
  "enabled": true,
  "rule": {
    "target": "radio",
    "conditions": [{ "field": "artist", "op": "contains", "values": ["Example Band"] }],
    "cooldown_minutes": 1440
  }
}
```

Send them to `POST /api/v1/watchlists`, or make the same in the interface.
Watchlists tell others through [Pulse](pulse.md) and
[webhooks](integrations.md#webhooks).
