# State of the work

## What is there

| Phase | State | Checked by |
| ----- | ----- | ---------- |
| Discovery and backup | done | the tracker, its data, TV24's tools and Seerr's way of using metadata were studied |
| Foundation | done | the template's tests |
| Migration | done | a copy of the real data: [report](migration-validation.md) |
| Power Hit Radio | done | tests with the shape of its answers, and a short live run |
| Radio pages and statistics | done | browser tests, and the real history |
| TV24 | done | a local server of the same shape, and live without a key: channels of three countries and today's schedules. **Not yet with a key** |
| Television guide | done | browser tests; 120 channels in a performance test |
| TMDB, TheTVDB | done | local servers of the same shape. **Not yet used with a real key** |
| Discover | done | browser tests |
| MusicBrainz, covers | done | local servers, and live for 43 tracks of the real history: 32 matched, all of them right; 11 not found |
| MCP | done | tests, and live calls with a limited token. Not yet used from an assistant |
| Watchlists, events, webhooks | done | tests. Not yet connected to a real Pulse or Foreman |
| Terraform | done | TerraLink's conformance tests, and Terraform itself with the [example](terralink.md): apply, no changes, drift, apply |
| Cutover | prepared | [runbook](production-cutover.md) |

## Decisions

| Decision | Why |
| -------- | --- |
| Playbacks and airings are separate | One was seen, the other was planned. See [the model](broadcast-model.md) |
| A listing between airing and film | Looked up once, corrected once |
| 0.85 to accept, 0.10 ahead | A title alone reaches 0.60. A wrong poster is worse than none |
| Metadata in its own queue | A film database that is down must not stop collecting |
| TV24's day is in UTC | Seen in its answers. Local days would lose programmes at the edges |
| Half of a day missing is not believed | Cut answers must not empty a guide |
| No `program.started` event | A schedule does not prove a broadcast |
| No raw answers are stored | The station's has an e-mail address in it |
| No key of a service in the product | Terms of the services |

## Not included

Recording, streaming, downloading, requesting films, a Terraform provider of its
own, and a design system of its own.

## Open

- Live checks with keys of TMDB, TheTVDB and TV24.
- Patterns for listings outside the Baltic countries.
- Absolute episode numbers.
- Wishes to the shared libraries: a timeline component, times in the time zone of
  the installation, and columns that are only for filtering.
