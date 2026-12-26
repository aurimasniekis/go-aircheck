# Quick start

## Look around first

The demo has made-up stations, films and music. It needs Go 1.27, Node 24 and
pnpm 11:

```sh
git clone https://github.com/aurimasniekis/go-aircheck
cd go-aircheck
make demo
```

Open <http://localhost:8098>. The terminal says how to sign in. Everything is gone
when you stop it.

## Run it

With Docker:

```sh
docker run -d --name aircheck -p 127.0.0.1:8090:8090 \
  -e AIRCHECK_HTTP_EXTERNAL_URL=http://localhost:8090 \
  -v aircheck-data:/data ghcr.io/aurimasniekis/aircheck:0.1
docker logs aircheck
```

Open <http://localhost:8090>. The log has a one-time token for the setup page,
where you make the first administrator. Compose, the program without Docker and
reverse proxies are in [installation](installation.md).

## Collect something

A new installation asks no service for anything until you say so.

1. **Settings → Broadcast providers → Add a provider**: choose *Power Hit Radio*
   or *TV24*. TV24 works without a key for today's schedules.
2. **Settings → Channels**: filter, select, and choose **Collect**.

<Shot name="channels" alt="The channels page: a list of channels with their kind, tags, state and the time of the last answer" caption="Only channels that you turn on are collected." />

The first playbacks and programmes are there within a minute.

## Add posters and ratings

**Settings → Metadata providers**: add [TMDB](tmdb.md) or [TheTVDB](tvdb.md) with
your own key for films and series, and [MusicBrainz](musicbrainz.md), which needs
none, for music. What is on soon is looked up first.

## Let it tell you

Open a film, an artist or a track and choose **Watch for it**, or make a
[watchlist](watchlists.md) with conditions of your own.

## Then

- [Back it up](backup-restore.md), **with the master key**.
- [Connect an assistant](mcp.md).
- [Take the tour](tour.md).
