# Metadata providers

They know what a programme or a track is. None is needed: without one, AirCheck
shows what the broadcaster wrote.

| | [TMDB](tmdb.md) | [TheTVDB](tvdb.md) | [MusicBrainz](musicbrainz.md) | [Cover Art Archive](cover-art-archive.md) |
| --- | --- | --- | --- | --- |
| Films | yes | yes | – | – |
| Series, seasons, episodes | yes | yes | – | – |
| Anime | yes | yes, preferred | – | – |
| People | yes | yes | – | – |
| Ratings | yes, with votes | – | – | – |
| Artists, recordings | – | – | yes | – |
| Pictures | yes | yes | – | album covers |
| Key | needed | needed | – | – |

## Which one answers

**Settings → Metadata providers → Who is asked** has a list for each kind: films, series, anime, people,
artists, tracks and pictures. The first provider of the list is asked first, the
next one when it finds nothing sure. An empty list turns the kind off.

A series is only known to be anime after it was found. Then its details come from
the anime list, when the other provider knows the same series by a shared ID.

## Load and storage

Answers are kept and used again, so a film that is on every week is fetched once.
Details are refreshed after 30 days while the film is still scheduled. What was
not found is tried again after 14 days.

What is on now goes first, then what is on soon, today, wanted by a watchlist,
later, and in the past. **Settings → Matching** shows the queue and what failed.

A provider that is down delays metadata and nothing else. Known metadata stays.

## Backfill

Schedules and tracks are looked up from the moment a provider is added. For
older ones, such as an [imported history](migration-plan.md), use **Look up the
history** in **Settings → Matching**. It has the lowest priority.
