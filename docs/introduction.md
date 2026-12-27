# What is AirCheck?

AirCheck remembers what was on. It follows what radio stations play and what
television channels schedule, keeps all of it, and adds what is known about the
films, series and music.

It runs on your own machine: one program with its interface inside, and one
SQLite file.

<Shot name="home" alt="The home page: what is on the radio now, what is on television, and what the watchlists found" caption="Home: what is on now, and what your watchlists found." />

## What you can ask it

- What was that song on the radio yesterday at half past six?
- Which well-rated films are on tonight?
- When is this series on again, and did they move it?
- What does this station play most, and how often does it repeat itself?
- Tell me half an hour before a film with this actor starts.

You ask in the browser, on the phone, through the [API](integrations.md), or
let an assistant ask [over MCP](mcp.md).

## How it works

1. **Collect.** You add a [source](broadcast-providers.md) and turn on the
   channels you want. Nothing is asked for before that.
2. **Keep.** What was observed is stored as it was and never rewritten. A pause in
   collecting is kept as a gap, so that missing is not mistaken for silent.
3. **Recognise.** Programmes are [matched](metadata-matching.md) with films and
   series, and songs with recordings. Every match has its reasons, and you can
   correct it.
4. **Tell.** [Watchlists](watchlists.md) wait for what you like and tell you, here
   and through [Pulse](pulse.md) or [webhooks](integrations.md#webhooks).

## Where the data comes from

| Source | For | Key |
| ------ | --- | --- |
| [Power Hit Radio](power-hit-radio.md) | What the station plays | none |
| [TV24](tv24-mcp.md) | Television schedules of ten European markets | none for today; a key for other days |
| [TMDB](tmdb.md) | Films, series, people, ratings, pictures | your own |
| [TheTVDB](tvdb.md) | Series, seasons and episodes | your own |
| [MusicBrainz](musicbrainz.md) | Artists and recordings | none |
| [Cover Art Archive](cover-art-archive.md) | Covers of albums | none |

Another station or service can be [added in Go](provider-development.md).

## What it is not

It does not record, stream or download anything, and it cannot request films. A
schedule says what was planned, so AirCheck says *scheduled* for television, and
*played* only for radio, where it was seen.

Next: [quick start](getting-started.md), or a [tour](tour.md) in pictures.
