# Migration from the tracker

The importer reads the tracker's database and never writes to it.

## Do it

1. Make a consistent copy on the old server, for example with
   `sqlite3 pwr-tracker.db "VACUUM INTO 'copy.db'"`. Do not copy the file of a
   running server.
2. Keep that copy as it is, and work with a second one.
3. Stop Aircheck, and try it:

```sh
aircheck import pwr-tracker --source copy.db --dry-run
```

4. Read the report, then run it without `--dry-run`.
5. Start Aircheck. For covers and albums of the history, use **Settings →
   Matching → Look up the history**.

| Option | |
| ------ | --- |
| `--source` | The copy |
| `--dry-run` | Do everything, report it, and save nothing |
| `--channel` | The channel that gets the history. Default: `power-hit-radio` |
| `--provider` | The provider of the station; it is added when there is none |
| `--gap` | A pause this long counts as a gap. Default: 5 minutes |
| `--json` | The report as JSON |

## What becomes what

| Tracker | Aircheck |
| ------- | -------- |
| `artists`, `tracks` | The same, joined with those Aircheck has by their key |
| `plays` | `playbacks` with `uid`, start, reason and uncertainty as they were |
| `observations` | `observations`, linked to their playback |
| `observations.program` | Shows, linked to playbacks |
| Pauses between observations | `collection_gaps`, reason *imported* |
| `collector_state` | First and latest success of the channel |
| IDs | `legacy_mappings`, so each row can be traced |

## Run it again

A second run adds only what is new. So import once early, let both run, and
import a fresh copy at the end. Where both collected the same playback, the
station's number joins them, and the earlier start of observation is kept.

Nothing is published, and no watchlist hears of it.

## Go back

The import changes only Aircheck. Restore the backup of Aircheck from before, or
delete the history of the channel.
