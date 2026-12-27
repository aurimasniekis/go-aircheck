# Power Hit Radio

Type `power_hit_radio`. It needs no account.

1. **Settings → Broadcast providers → Add a provider**, choose Power Hit Radio.
2. Turn the station on in **Settings → Channels**.

## Source

`GET https://powerhitradio.tv3.lt/Pwr/lastSong/`, which the station's own
website uses. It is not documented and can change without notice. It is asked
once a minute, as the former tracker did. Do not go lower.

| Field | Use |
| ----- | --- |
| `uid` | The identity of a playback. It goes up by one with each item |
| `artistName`, `songTitle` | The track. Without an artist it is a segment |
| `date` | The start, as local time in Vilnius without an offset |
| `dj` | The show, its presenter and hours |

The answer also has an e-mail address of the presenter. AirCheck does not read
it.

## What it cannot do

- It has only the current item. What played while AirCheck was off cannot be
  fetched later.
- An item shorter than a minute can be missed between two requests.
- It gives no durations, covers or future shows. Covers come from
  [music metadata](music-metadata.md).

When clocks go back, the hour that happens twice is resolved to the time closest
to the request.
