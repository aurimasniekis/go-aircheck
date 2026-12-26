# Storage

Everything is in the data directory.

| File | What |
| ---- | ---- |
| `aircheck.db` | The database, with `-wal` and `-shm` while the server runs |
| `master.key` | The key of stored secrets, unless you configured another |
| `artwork/` | Copies of posters and covers. They are fetched again when missing |
| `backups/`, `snapshots/` | Copies of the database |

Use a local disk. SQLite does not work well on network file systems.

## How big

Two and a half months of one station, 34,000 playbacks and 99,000 observations,
are 29 MB. **Settings → Storage** shows each category.

## What is deleted

| Data | Kept |
| ---- | ---- |
| Playbacks, schedules, films, corrections | Until you delete the history of a channel |
| Observations, schedule changes | Forever, or as set in **Settings → Retention** |
| Audit log, MCP calls, deliveries | As set in **Settings → Retention** |
| Cached answers of metadata providers | Days |
| Pictures | Until cleaned up |

A cleanup shows what it would delete first. Deleting observations does not
change playbacks or counts.
