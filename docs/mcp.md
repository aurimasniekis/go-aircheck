# MCP

Assistants such as Claude can ask Aircheck what was, is and will be on. The
server at `/mcp` offers the operations of the API as tools. It talks to
Aircheck's data only, never straight to TV24 or TMDB.

## Set it up

1. Set `features.mcp: true` (`AIRCHECK_FEATURES_MCP=true`) and restart.
2. In **Settings → API tokens**, make a token with `channels:read` and
   `history:read`. That is enough for every question below.
3. If you like, limit it in **Settings → Token access** to some channels and to
   recent history.
4. **Settings → MCP** can offer read-only tools only, or turn single tools off.

### Claude Code

```sh
claude mcp add --transport http aircheck https://aircheck.example.com/mcp \
  --header "Authorization: Bearer $AIRCHECK_TOKEN"
```

### Claude Desktop

It starts local programs, so use a bridge in `claude_desktop_config.json`:

```json
{
  "mcpServers": {
    "aircheck": {
      "command": "npx",
      "args": ["-y", "mcp-remote", "https://aircheck.example.com/mcp", "--header", "Authorization:${AUTH}"],
      "env": { "AUTH": "Bearer your-token" }
    }
  }
}
```

### Foreman

Add an MCP server with the same address and header. See
[an assistant that reacts](integrations.md#an-assistant-that-reacts).

## Tools for questions

| Question | Tool |
| -------- | ---- |
| What is on the radio now? | `get_now_playing` |
| What was on yesterday at 18:30? | `get_playback_at` |
| What did the station play this morning? | `list_playbacks` |
| How often was this song played? | `list_tracks`, `get_track`, `get_radio_airplay` |
| Which artists are played most? | `get_radio_top` |
| What is on television now? | `get_tv_now` |
| What is on tonight? | `list_airings` |
| Which well-rated films are on tonight? | `list_media` with `when`, `min_rating`, `min_votes` |
| Films with an actor? | `search_people`, `get_person` |
| When is this series on? | `list_airings` with `media_id` |
| Is the history complete? | `get_radio_summary`, `list_schedule_coverage` |
| What do my watchlists wait for? | `list_watchlist_matches` |

Channels are named by their short name, such as `power-hit-radio`. Times can be
given as local dates or with an offset.

## What it may do

A tool does what its token may do, and nothing more. A token without
`providers:manage` is not offered to add a provider. Every call is in **Settings
→ MCP → Activity**. Exports, bulk grids and limits of tokens are not tools.

Descriptions of programmes come from outside. The server tells assistants to
treat them as data.
