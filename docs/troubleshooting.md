# Troubleshooting

**Settings → Health** and the pages of the providers say what fails.

| You see | Do this |
| ------- | ------- |
| The guide is empty | Choose channels in **Settings → Channels**. A provider only lists them |
| The guide has only today | TV24 needs a [key](tv24-mcp.md) for other days |
| "The hourly budget of calls is used up" | Enable fewer channels or refresh less often. It continues by itself |
| No posters | Add TMDB or TheTVDB, and look at **Matching**. News and local shows are not looked up |
| Few films are recognised | Put the channel's language first in **Settings → Metadata providers**, and see [matching](metadata-matching.md) |
| Provider "unauthorized" | Its key is wrong or expired. Enter it again and test |
| A station is stale | Look at the latest error of the channel. Aircheck keeps trying |
| Music metadata takes hours | MusicBrainz allows one request a second. New tracks go first |
| A watchlist found nothing | **Try it** shows how many programmes match, wait for metadata, or lack it |
| Events do not reach Pulse | **Settings → Pulse → Test**. The credentials need a grant for the prefix |
| "Stored secrets cannot be read" | The master key is not the one they were stored with. Put it back, or enter them again |
| The import says the database is in use | Stop the server first |

## Logs and metrics

The log is JSON on the standard output. `AIRCHECK_LOG_LEVEL=debug` shows every
schedule that was collected. It never contains a key.

`/healthz` says that the process runs and `/readyz` that the database answers. A
provider that is down does not make the server unhealthy. Metrics are at
`/metrics`.
