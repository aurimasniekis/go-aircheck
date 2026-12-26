# Backup and restore

You need two things: the database and the master key. Without the key, stored API
keys and webhook secrets cannot be read. Everything else can.

## Back up

```sh
aircheck backup
```

It writes `backups/aircheck-<time>.db` in the data directory, checks it, and
keeps the newest seven (`-keep` changes that). The server can keep running. In
Docker:

```sh
docker compose exec aircheck aircheck backup
docker compose cp aircheck:/data/backups ./backups
```

Do not copy `aircheck.db` itself while the server runs: a part of it is in the
`-wal` file.

Keep the master key apart from the backups, best from
`AIRCHECK_SECRETS_MASTER_KEY_FILE`.

## Restore

1. Stop the server.
2. Move `aircheck.db`, `aircheck.db-wal` and `aircheck.db-shm` away. An old
   `-wal` beside a restored file would damage it.
3. Copy the backup to `aircheck.db`, and put `master.key` back.
4. Start the server, and look at **Settings → Storage** and the latest playbacks.

The time since the backup is a gap in radio history. Schedules fill up again as
far as the provider still has them.

Try a restore before you need one: copy a backup and the key into an empty
directory and start a second server with `AIRCHECK_DATA_DIR` set to it.

::: warning
A second server with the same data also collects, and sends its events. Turn the
providers, Pulse and the webhooks off in it.
:::
