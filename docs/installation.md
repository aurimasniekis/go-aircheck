# Installation

Aircheck is one program with its interface inside, and one directory of data.
It needs no other service.

## With Docker

```sh
docker compose up -d --build
```

`compose.yaml` runs it with a read-only root file system and no capabilities,
on <http://localhost:8090>. Without `AIRCHECK_BOOTSTRAP_PASSWORD` the setup page
asks for a one-time token: `docker compose logs aircheck` shows it.

## Without Docker

You need Go 1.27, Node 24 and pnpm 11 to build it.

```sh
make web build
./bin/aircheck serve
```

The result, `bin/aircheck`, needs nothing else on the server.

## Behind a reverse proxy

- Set `AIRCHECK_HTTP_EXTERNAL_URL` to the address people open, with `https://`.
- Set `AIRCHECK_HTTP_TRUSTED_PROXIES` to the address of the proxy.
- Do not buffer `/api/v1/changes`: it is a stream that stays open.

## First steps

A new installation collects nothing. It asks no service for anything until you
say so.

1. **Settings → Broadcast providers**: add [Power Hit Radio](power-hit-radio.md)
   or [TV24](tv24-mcp.md), and test it.
2. **Settings → Channels**: [enable the channels](channels.md) you want.
3. **Settings → Metadata providers**: add [TMDB](tmdb.md), [TheTVDB](tvdb.md) or
   [MusicBrainz](musicbrainz.md) when you want posters, casts and ratings.
4. **Settings → General**: set the time zone.

To bring the history of the older Power Hit Radio tracker, see the
[migration plan](migration-plan.md). To look around first, run `make demo`.

## Upgrade

1. [Back up](backup-restore.md).
2. Replace the program or the image, and start it.

The database is brought up to date when the server starts. A snapshot of it is
put into `snapshots` in the data directory before that. An older version does
not open a newer database: to go back, restore the backup.
