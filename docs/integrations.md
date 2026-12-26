# Integrations

| | For | |
| --- | --- | --- |
| JSON API | Scripts and other programs | `/api/v1`, described by `api/openapi.yaml` |
| [MCP](mcp.md) | Assistants that ask questions | `/mcp` |
| [Pulse](pulse.md) | Events on a bus | `evt.aircheck.…` |
| Webhooks | Events over HTTP | below |
| [Terraform](terralink.md) | Configuration as code | `/terralink` |
| Exports | Spreadsheets | CSV and JSON |

Programs use an API token from **Settings → API tokens**. Give each its own, with
only the permissions it needs. **Settings → Token access** also limits a token to
channels and to recent history. The limit holds for the API and for MCP.

```sh
curl -H "Authorization: Bearer $TOKEN" \
  "https://aircheck.example.com/api/v1/playbacks/at?channel=power-hit-radio&at=2026-12-24T18:30"
```

## Webhooks

Turn on `features.webhooks`, then add one in **Settings → Webhooks** and choose
its [events](event-schemas.md), such as `watchlist.*`.

The body is a CloudEvent in JSON. `aircheck-Signature` is
`t=<unix seconds>,v1=<hex>`, where the second part is the HMAC-SHA256 of
`<t>.<body>` with the secret of the webhook. Check it, and refuse old times. An
event can arrive twice: its `id` stays the same.

Failed deliveries are tried again. Private addresses are refused unless their
network is allowed in the settings.

## An assistant that reacts

A [Foreman](https://github.com/aurimasniekis/go-foreman) task can start on an event
and look up the rest through MCP. Aircheck then needs to know nothing of Foreman,
and Foreman nothing of the database.

1. In Aircheck: turn on [Pulse](pulse.md) and [MCP](mcp.md), make a watchlist, and
   make a token that may read.
2. In Foreman: add an MCP server `aircheck` with the address
   `https://aircheck.example.com/mcp` and the header
   `Authorization: Bearer <token>`.
3. Make a task that may use the tools of `aircheck`, and a trigger for it:

```hcl
resource "tl_foreman_trigger" "film_tonight" {
  task  = tl_foreman_task.film_note.slug
  name  = "A film I wait for"
  kind  = "pulse"
  pulse = { subject = "evt.aircheck.watchlist.matched" }
  input = jsonencode({ airing_id = "{{ event.data.airing.airing_id }}" })
}
```

A prompt for that task:

> A programme I wait for was scheduled. Get it with `get_airing` and the ID
> {{ airing_id }}, and its film with `get_media`. Write three sentences: what it
> is, why it could be worth my evening, and when and where it is on. Say so if the
> match is not certain.

Texts of programmes are written by others. Tell the assistant to treat them as
data, and give the task no tools it does not need.
