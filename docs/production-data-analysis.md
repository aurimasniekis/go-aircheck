# Analysis of the production data

Of a consistent copy made on 2026-12-26. Only totals are given here; the data
itself is not in the repository.

| | |
| --- | --- |
| Period | 18 October to 26 December 2026, 69 days |
| Artists | 1,715 |
| Tracks | 2,322: 2,276 of music and 46 segments |
| Playbacks | 33,791, about 490 a day |
| of them music | 19,767 |
| of them segments | 14,024 |
| Observations | 99,479 |
| Shows named | 28 |
| Pauses longer than 5 minutes | 6 |
| Raw answers | none |
| Integrity check, foreign keys | no problem |

## What it says

- **Every playback has the station's number and start.** None was inferred and
  none is uncertain, so identities can be taken over as they are.
- **Four of ten playbacks are segments.** Views must hide them at first, and
  statistics must leave them out.
- **The playlist is small.** The hundred most played items make up 66 % of all
  playbacks, while 882 items were played once. Queries for a popular track
  return thousands of rows and need an index by track and time.
- **There are about three observations for each playback.** They are the largest
  table, so they have their own retention.
- **It includes the end of summer time** on 25 October, with the hour that
  happens twice. The number and the UTC start keep it in order.
- It grows by about 0.4 MB a day in AirCheck, with indexes.
