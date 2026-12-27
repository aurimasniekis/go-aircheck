# The catalogue

**Discover** shows the films and series that are scheduled on your channels. The
catalogue has only what was broadcast: it is not a library, and nothing can be
requested or downloaded from it.

- **Filters**: tonight, today, this week or any time; genre, rating, number of
  votes, channel, year. Sort by time, rating, title or year.
- **A film or series**: description, cast and crew, ratings with source and votes,
  seasons and episodes, IDs elsewhere, and every broadcast, past and future.
  When the IMDb number is known, a link to IMDb is at the top of the page and on
  the page of each programme matched to it.
- **People**: what an actor or director had on your channels.
- **Watch for it** makes a [watchlist](watchlists.md).

<Shot name="discover" alt="Posters of films and series with their year, rating and next broadcast" caption="Discover: films and series that are on." />

## Identity

An external number belongs to a source and a kind. TMDB's film 603, TMDB's series
603 and TheTVDB's series 603 are three things. When two sources share an ID, such
as the one of IMDb, they are the same entry in AirCheck.

To find one by number: `GET /api/v1/media?external_id=tmdb:603&kind=movie`.

## Ratings

Each rating keeps its source, scale and votes. Ratings of different sources are
not mixed. No votes means no rating.

## Your changes

**Correct** replaces the title, year, description or poster. A refresh keeps your
values. Pictures can only come from the picture hosts of the providers.
