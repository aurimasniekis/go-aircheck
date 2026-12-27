# TV24

Type `tv24`. TV24 publishes television schedules for ten European markets
through an MCP server. AirCheck is a client of it: assistants that use AirCheck
never talk to TV24 through it.

::: tip Attribution
TV24 asks that <https://tv.ee/> is named wherever its data is shown. AirCheck
does this in the guide and in **Settings → About**, and tells assistants to do it.
Do the same where you use exports or the API.
:::

## Set it up

1. **Settings → Broadcast providers → Add a provider**, choose TV24.
2. Choose regions: Estonia, Latvia, Lithuania, Finland, Poland, Sweden, Norway,
   Denmark, Germany or the United Kingdom.
3. Enter a key, if you have one. It comes from <https://tv.ee/my>, **Account**.
4. **Test**, then choose [channels](channels.md).

| | Without a key | With a key |
| --- | --- | --- |
| Days | today | about a week back and ahead |
| Channels in one request | 5 | 10 |
| Calls an hour, by TV24 | 60 | 300 |
| Calls an hour, by AirCheck | 50 | 270 |

AirCheck stays below the limit, so that the same key can also be used elsewhere
a little. With a key, a day of 50 channels takes 5 calls when they are of one region.

## Tools it uses

| Tool | For |
| ---- | --- |
| `channels` | The channels of a region |
| `schedule_day` | The programmes of a day |
| `media` | The entry of a film or series: original title, year, genre. Key needed |
| `sections` | To check a key |

`now_on_air`, `search` and `top_charts` are not used: AirCheck answers these from
its own data.

## What the data is like

- A "day" has the programmes that start on that date **in UTC**, for every
  region.
- Year, genre, people and episode are inside the text, in the language of the
  channel. AirCheck reads them out where the pattern is clear, and keeps the
  text as it was.
- Some channels of a region have texts in another language. Latvian ones often
  put the season and the kind into the title. The patterns cover Lithuanian texts
  best, then common Latvian and Estonian ones. For other regions, title, time and
  text are kept, and little is read out of the text.
- A start is the identity of a programme on a channel. There is no number that
  stays when it moves, so a move is recognised by title and distance.
- There are no channel logos.

The endpoint is `https://www.tv24.lt/mcp`. Another one can be entered, if it has
the same tools.
