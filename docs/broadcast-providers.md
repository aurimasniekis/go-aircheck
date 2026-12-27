# Broadcast providers

They say what is on. Add them in **Settings → Broadcast providers**.

| | [Power Hit Radio](power-hit-radio.md) | [TV24](tv24-mcp.md) without a key | TV24 with a key |
| --- | --- | --- | --- |
| Type | `power_hit_radio` | `tv24` | `tv24` |
| Media | radio | television | television |
| Regions | – | 10 | 10 |
| Finds channels | one station | yes | yes |
| What is on now | track | programme | programme |
| Schedule | – | today | about a week back and ahead |
| Shows and presenters | yes | – | – |
| Entry of a film or series | – | – | yes |
| Limit AirCheck keeps to | 1 a minute | 50 calls an hour | 270 calls an hour |

A provider offers only what its source really has. What the source does not say
is left empty, not guessed.

## Health

| State | Meaning |
| ----- | ------- |
| unchecked | It was not asked yet |
| online | The latest request worked |
| degraded | Requests fail, but one worked within the hour |
| unavailable | Requests have failed for longer |
| unauthorized | The key is refused |
| rate limited | The service asked to wait. AirCheck does |
| misconfigured | The settings cannot work |

## Several of one type

A type can be added more than once, for example with other regions. Each has its
own channels, health and limits.

To add support for another station or service, see
[provider development](provider-development.md).
