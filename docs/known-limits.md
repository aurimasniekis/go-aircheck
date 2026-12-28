# Known limits

What version 0.1.6 does not do, or does only partly.

## Sources

- **Radio** has one station, Power Hit Radio. More are
  [added in Go](provider-development.md).
- **TV24 without a key** gives today's schedule only. A key adds the days before
  and after.
- **TMDB, TheTVDB and TV24 with a key** are tested against local servers that
  answer like them, not with real accounts. If one behaves differently, please
  [open an issue](https://github.com/aurimasniekis/go-aircheck/issues).
- **MusicBrainz** is often busy. AirCheck waits and asks again, so a long history
  can take many hours.

## Matching

- A programme is recognised only when the listing says enough. Without a year and
  names most stay undecided, on purpose.
- Descriptions are read for year, director and cast in the languages of the Baltic
  countries. In others only the title and the given fields count.
- An absolute episode number, as in long daily series, is shown but not converted
  to a season.
- The album of a track can be a compilation when MusicBrainz lists it first.

## Interface

- The interface is in English. Titles and descriptions can be in
  [other languages](metadata-localization.md).
- When the clocks go back, an hour happens twice. The Time field on the Radio
  page can ask only for the first of the two.

## Server

- One server with one SQLite file. Several servers cannot share a database.
- There is no recording, streaming, downloading or requesting, and none is planned.
