# Installation

AirCheck is one program with its interface inside, and one directory of data.
It needs no other service.

## With Docker

The image is `ghcr.io/aurimasniekis/aircheck`, for amd64 and arm64. Tag `0.1.2` is
that version, and `0.1` follows its fixes. With the
[`compose.yaml`](https://github.com/aurimasniekis/go-aircheck/blob/main/compose.yaml)
of the repository:

```sh
curl -fsSLO https://raw.githubusercontent.com/aurimasniekis/go-aircheck/main/compose.yaml
docker compose up -d
```

It runs with a read-only root file system and no capabilities,
on <http://localhost:8090>. Without `AIRCHECK_BOOTSTRAP_PASSWORD` the setup page
asks for a one-time token: `docker compose logs aircheck` shows it.

## Without Docker

Each [release](https://github.com/aurimasniekis/go-aircheck/releases) has an
archive for Linux and macOS, on amd64 and arm64, with the program, an example
configuration and the licence:

```sh
tar xzf aircheck_0.1.2_linux_amd64.tar.gz
./aircheck serve
```

`checksums.txt` has the SHA-256 of each archive. The program needs nothing else on
the server.

## From source

You need Go 1.27, Node 24 and pnpm 11.

```sh
make web build
./bin/aircheck serve
```

## Behind a reverse proxy

- Set `AIRCHECK_HTTP_EXTERNAL_URL` to the address people open, with `https://`.
- Set `AIRCHECK_HTTP_TRUSTED_PROXIES` to the address of the proxy.
- Do not buffer `/api/v1/changes`: it is a stream that stays open.
- A proxy that compresses answers may change their `ETag`, to `W/"…"`
  (Cloudflare, nginx `gzip`) or `"…-gzip"` or `"…-zstd"` (Caddy `encode`).
  AirCheck takes these back in `If-Match`, so saving works and you need not
  change the proxy.
- With nginx, set `proxy_http_version 1.1`. Over HTTP/1.0 a client cannot tell a
  download that broke off from a complete one.

## First steps

A new installation collects nothing. It asks no service for anything until you
say so.

1. **Settings → Broadcast providers**: add [Power Hit Radio](power-hit-radio.md)
   or [TV24](tv24-mcp.md), and test it.
2. **Settings → Channels**: [enable the channels](channels.md) you want.
3. **Settings → Metadata providers**: add [TMDB](tmdb.md), [TheTVDB](tvdb.md) or
   [MusicBrainz](musicbrainz.md) when you want posters, casts and ratings.
4. **Settings → General**: set the time zone.

The history of go-pwr-tracker can be [imported](migration-plan.md). To look around first, run `make demo`.

## Upgrade

1. [Back up](backup-restore.md).
2. Replace the program or the image, and start it.

The database is brought up to date when the server starts. A snapshot of it is
put into `snapshots` in the data directory before that. An older version does
not open a newer database: to go back, restore the backup.
