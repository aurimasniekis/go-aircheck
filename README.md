# Aircheck

Tracks what radio stations play and what television channels schedule.

One Go binary with the interface inside, and one SQLite file.

- **Radio**: what is on, what was on at any moment, and what is played most
- **Television**: now and next, a timeline, an agenda, and how schedules changed
- **Films and series**: posters, casts, ratings and original titles, matched with
  reasons and corrected by hand
- **Watchlists**: a series, an actor, or well-rated films in the evening, with
  reminders that move with the schedule
- **For assistants and automation**: MCP, Pulse, webhooks, a JSON API, exports and
  Terraform
- Accounts, two-factor sign-in, single sign-on, API tokens and an audit log

| Source | For |
| ------ | --- |
| [Power Hit Radio](docs/power-hit-radio.md) | Radio playlist |
| [TV24](docs/tv24-mcp.md) | Television schedules of ten European markets |
| [TMDB](docs/tmdb.md), [TheTVDB](docs/tvdb.md) | Films and series, with your own key |
| [MusicBrainz](docs/musicbrainz.md), [Cover Art Archive](docs/cover-art-archive.md) | Artists, recordings and covers |

## Try it

```sh
make demo
```

This starts it with made-up accounts and data on <http://localhost:8098> and
prints how to sign in. Everything is gone when you stop it.

## Run it

```sh
make web build
./bin/aircheck serve
```

Open <http://127.0.0.1:8090>. While there is no account, the log has a one-time
token for the setup page. With Docker: `docker compose up -d --build`.

It collects nothing until you add a provider and turn on channels:
[first steps](docs/installation.md#first-steps). The history of go-pwr-tracker can
be [imported](docs/migration-plan.md).

Everything is configured with `aircheck.yaml` or environment variables:
[docs/reference/environment.md](docs/reference/environment.md). Back up the data
directory **with its master key**; without the key stored secrets are lost.
`make backup` copies the database while the server runs.

## Develop

Go 1.27, Node 24 and pnpm 11.

```sh
make dev      # http://127.0.0.1:5173, without data; sign in as admin / development-only
make demo     # http://localhost:8098, with demo data
make docs-dev # the documentation site
make check    # lint, race tests, and types, lint and tests of the interface
make web build e2e   # a browser against the real binary
make gen      # after a change of the API
```

More in [docs/development.md](docs/development.md).

## Documentation

| | |
| --- | --- |
| [Installation](docs/installation.md), [configuration](docs/configuration.md) | run it |
| [Channels](docs/channels.md), [matching](docs/metadata-matching.md), [watchlists](docs/watchlists.md) | use it |
| [Integrations](docs/integrations.md) | API, [MCP](docs/mcp.md), [events](docs/event-schemas.md), [Terraform](docs/terralink.md) |
| [Backup](docs/backup-restore.md), [troubleshooting](docs/troubleshooting.md) | operate it |
| [Data and licences](docs/data-licensing.md) | whose data it is |
| [Provider development](docs/provider-development.md) | add a station or service |
| [Architecture](docs/architecture.md) | how it is put together, and why |
| [Backend modules](docs/backend-modules.md) | packages, and how to add a module |
| [Frontend modules](docs/frontend-modules.md) | pages, and how to add one |
| [Customization](docs/customization.md) | theme, shell, tables, pages |
| [Integration contracts](docs/integration-contracts.md) | what the API promises |
| [Security](SECURITY.md) | the security model |

The data it collects belongs to its sources. This product uses the TMDB API but is
not endorsed or certified by TMDB.

Apache License 2.0, see [LICENSE](LICENSE) and [NOTICE](NOTICE).
