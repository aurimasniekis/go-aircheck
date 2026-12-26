<p align="center">
  <img src="docs/public/logo.svg" alt="" width="72" height="72">
</p>

<h1 align="center">Aircheck</h1>

<p align="center">
  <strong>Remembers what was on.</strong><br>
  Follows what radio stations play and what television channels schedule, with posters, ratings, statistics and
  watchlists. One Go binary on SQLite with the web interface inside, a JSON API and an MCP server for assistants.
</p>

<p align="center">
  <a href="https://github.com/aurimasniekis/go-aircheck/actions/workflows/ci.yml"><img src="https://github.com/aurimasniekis/go-aircheck/actions/workflows/ci.yml/badge.svg" alt="CI"></a>
  <a href="https://github.com/aurimasniekis/go-aircheck/releases"><img src="https://img.shields.io/github/v/release/aurimasniekis/go-aircheck?include_prereleases" alt="Release"></a>
  <a href="LICENSE"><img src="https://img.shields.io/github/license/aurimasniekis/go-aircheck" alt="License: Apache-2.0"></a>
  <a href="go.mod"><img src="https://img.shields.io/github/go-mod/go-version/aurimasniekis/go-aircheck" alt="Go version"></a>
  <a href="https://aurimasniekis.github.io/go-aircheck/"><img src="https://img.shields.io/badge/docs-aurimasniekis.github.io-blue" alt="Documentation"></a>
</p>

<p align="center">
  <a href="https://aurimasniekis.github.io/go-aircheck/">Documentation</a> ·
  <a href="#quick-start">Quick start</a> ·
  <a href="https://aurimasniekis.github.io/go-aircheck/tour">Tour</a> ·
  <a href="docs/mcp.md">Connect an assistant</a> ·
  <a href="#data-sources">Data sources</a> ·
  <a href="CHANGELOG.md">Changelog</a>
</p>

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/guide-dark.png"><img src="docs/public/screenshots/guide-light.png" alt="The television guide: cards of nine channels with the current programme, its poster and progress, and what is next" width="860"></picture>
</p>

What was that song yesterday at half past six? Which well-rated films are on tonight? Did they move my series?
Aircheck collects it, keeps it, and answers.

## Features

- **Radio.** What is on, what was on at any moment, and what is played most. Playbacks are counted by the station's own
  numbers, so the same song twice is two, and asking twice is still one.
- **Television.** Now and next, a timeline and an agenda for the channels you choose. When a programme is moved or taken
  off, the old time is kept.
- **Films and series.** Posters, casts, ratings and original titles from TMDB and TheTVDB. A match needs evidence, shows
  its reasons, and can be corrected by hand.
- **Music.** Artists, recordings and covers from MusicBrainz and the Cover Art Archive.
- **Watchlists.** A series, an actor, or well-rated films in the evening, with reminders that move with the schedule.
- **Statistics.** Airplay, top tracks and artists, rotation and hours of the week, always with how much of the time was
  observed.
- **MCP.** Assistants can ask all of this. Tokens can be limited to some channels and to recent history.
- **Integrations.** Events to [Pulse](docs/pulse.md) and signed webhooks, a JSON API with an OpenAPI document, CSV and JSON
  exports, and [Terraform](docs/terralink.md).
- **Operations.** Roles, two-factor sign-in, single sign-on, API tokens, an audit log, online backup, retention and
  Prometheus metrics.

## Screenshots

The real interface with the made-up data of `make demo`. There are more in the
[tour](https://aurimasniekis.github.io/go-aircheck/tour).

| | |
| --- | --- |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/timeline-dark.png"><img src="docs/public/screenshots/timeline-light.png" alt="A timeline of ten television channels over one evening" width="420"></picture><br><sub>Timeline of an evening</sub> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/discover-dark.png"><img src="docs/public/screenshots/discover-light.png" alt="Posters of films and series with their rating and next broadcast" width="420"></picture><br><sub>Films and series that are on</sub> |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/track-dark.png"><img src="docs/public/screenshots/track-light.png" alt="A track with its plays by day and a map of the hours of the week" width="420"></picture><br><sub>A track and when it is played</sub> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/statistics-dark.png"><img src="docs/public/screenshots/statistics-light.png" alt="Radio statistics of seven days" width="420"></picture><br><sub>A week of a station</sub> |
| <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/changes-dark.png"><img src="docs/public/screenshots/changes-light.png" alt="Programmes that were moved, with old and new times" width="420"></picture><br><sub>How the schedule changed</sub> | <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/watchlist-dark.png"><img src="docs/public/screenshots/watchlist-light.png" alt="A watchlist with its rule and the broadcasts it found" width="420"></picture><br><sub>A watchlist and its reminders</sub> |

<p align="center">
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/phone-home-dark.png"><img src="docs/public/screenshots/phone-home-light.png" alt="Home on a phone" width="200"></picture>
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/phone-guide-dark.png"><img src="docs/public/screenshots/phone-guide-light.png" alt="The guide on a phone" width="200"></picture>
  <picture><source media="(prefers-color-scheme: dark)" srcset="docs/public/screenshots/phone-film-dark.png"><img src="docs/public/screenshots/phone-film-light.png" alt="A film on a phone" width="200"></picture>
</p>

## Quick start

```sh
docker run -d --name aircheck -p 127.0.0.1:8090:8090 \
  -e AIRCHECK_HTTP_EXTERNAL_URL=http://localhost:8090 \
  -v aircheck-data:/data ghcr.io/aurimasniekis/aircheck:0.1
docker logs aircheck
```

Open <http://localhost:8090>. The log has a one-time token for the setup page, where you make the first administrator.

It collects nothing until you say so:

1. **Settings → Broadcast providers**: add Power Hit Radio or TV24.
2. **Settings → Channels**: choose the channels to collect.
3. **Settings → Metadata providers**: add TMDB, TheTVDB or MusicBrainz for posters, ratings and covers.

There is a [`compose.yaml`](compose.yaml), and each [release](https://github.com/aurimasniekis/go-aircheck/releases) has
archives for Linux and macOS. See [installation](docs/installation.md).

To look around first, `make demo` starts it with made-up data on <http://localhost:8098>. It needs Go 1.27, Node 24 and
pnpm 11.

> [!IMPORTANT]
> Back up the data directory **with its master key**. Without the key, stored secrets are lost. See
> [backup and restore](docs/backup-restore.md).

## Data sources

| Source | For | Key |
| --- | --- | --- |
| [Power Hit Radio](docs/power-hit-radio.md) | Radio playlist | none |
| [TV24](docs/tv24-mcp.md) (<https://tv.ee/>) | Television schedules of ten European markets | none for today; a key for other days |
| [TMDB](docs/tmdb.md), [TheTVDB](docs/tvdb.md) | Films, series, people, ratings and pictures | your own |
| [MusicBrainz](docs/musicbrainz.md), [Cover Art Archive](docs/cover-art-archive.md) | Artists, recordings and covers | none |

The data belongs to its sources, and running Aircheck makes you responsible for their terms:
[data and licences](docs/data-licensing.md). This product uses the TMDB API but is not endorsed or certified by TMDB.

What it does not do is in [known limits](docs/known-limits.md).

## Documentation

The [documentation site](https://aurimasniekis.github.io/go-aircheck/) is made from [`docs/`](docs).

| | |
| --- | --- |
| [What is Aircheck?](docs/introduction.md) · [Quick start](docs/getting-started.md) | begin |
| [Installation](docs/installation.md) · [Configuration](docs/configuration.md) · [Backup](docs/backup-restore.md) · [Troubleshooting](docs/troubleshooting.md) | run it |
| [Guide](docs/television-guide.md) · [Radio](docs/radio-tracking.md) · [Matching](docs/metadata-matching.md) · [Watchlists](docs/watchlists.md) | use it |
| [API and webhooks](docs/integrations.md) · [MCP](docs/mcp.md) · [Events](docs/event-schemas.md) · [Terraform](docs/terralink.md) | connect it |
| [Architecture](docs/architecture.md) · [Development](docs/development.md) · [Provider development](docs/provider-development.md) | build on it |

## Development

```sh
make dev             # server and interface with reload, on http://127.0.0.1:5173
make check           # lint, race tests, and the checks of the interface
make web build e2e   # a browser against the real binary
make docs-dev        # this documentation
```

See [CONTRIBUTING.md](CONTRIBUTING.md). Report security problems as [SECURITY.md](SECURITY.md) says.

## License

[Apache License 2.0](LICENSE), see also [NOTICE](NOTICE).
