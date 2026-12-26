# Configuration

There are two places.

| Where | What |
| ----- | ---- |
| `aircheck.yaml` or `AIRCHECK_*` variables | What the server needs to start: address, data directory, master key, sign-on, which modules exist |
| **Settings** in the interface, the API or [Terraform](terralink.md) | Everything about broadcasts: providers, channels, schedules, metadata, watchlists, retention |

`./bin/aircheck config` prints an example file. The
[reference](reference/environment.md) lists every variable. A variable that ends
in `_FILE` reads the value from a file, for Docker secrets.

## Modules

`features` turns modules on and off. The MCP server, Pulse and webhooks are off
at first:

```yaml
features:
  mcp: true
  pulse: true
  webhooks: true
```

A module that is off has no pages, no endpoints and no permissions.

## Settings with their defaults

| Section | Setting | Default |
| ------- | ------- | ------- |
| Schedules | Days back to fetch once | 3 |
| | Days ahead to keep up to date | 6 |
| | Refresh today, tomorrow, later days | 60 minutes, 180 minutes, 12 hours |
| | Announce that programmes start | favourite channels |
| | "Soon" is this long before the start | 15 minutes |
| Metadata | Films and series | TMDB, then TheTVDB |
| | Anime | TheTVDB, then TMDB |
| | Artists and tracks | MusicBrainz |
| | Languages | `en-US` |
| | Accept a match from | 0.85 |
| | Lead over the next candidate | 0.10 |
| | Details are good for | 30 days |
| | Ask again about what was not found | after 14 days |
| Retention | Audit log | 365 days |
| | MCP calls, deliveries | 30 days |
| | Radio observations, schedule changes | forever |

A provider in this table is only asked when it is also added and on.
