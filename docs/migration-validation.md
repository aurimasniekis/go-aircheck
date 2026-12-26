# Validation of the migration

Run on 2026-12-26 with a copy of the real production backup, into a new
database.

| | Tracker | Imported |
| --- | ---: | ---: |
| Artists | 1,715 | 1,715 |
| Tracks | 2,322 | 2,322 |
| Playbacks | 33,791 | 33,791 |
| Observations | 99,479 | 99,479 |
| Shows | 28 | 28 |
| Pauses | 6 | 6 |

| Check | Result |
| ----- | ------ |
| Each playback compared by track, artist, start, number, reason and counts | 33,791 compared, 0 differ |
| Second run | Nothing added |
| Into a server that had collected already | The same track was joined, and the pause between both was kept as a gap |
| The source file | The same SHA-256 before and after |
| Events and watchlist matches caused | None |
| Time | 6 seconds, and 2 for the second run |

The importer does the comparison every time and ends with an error when a
playback differs. The report has the hash of the source.

## Statistics

Both count playbacks of music by local days, so totals, rankings and hours agree
for the same period. Differences to expect:

- *Coverage* is shown as a percentage of the elapsed time. The tracker listed the
  gaps.
- Playbacks after the copy was made are not there until the next import.

## Repeat it

The test compares every playback, and then the totals, the top hundred tracks and
artists, and the hours of the day with the tracker's own questions to its
database. It does so for the whole time, for the week the clocks went back and for
a week in December. All were equal. It needs a copy and is skipped without one:

```sh
AIRCHECK_PWR_COPY=/path/to/copy.db go test ./internal/pwrimport -run Copy -v
```

Tests in CI use a small made-up database of the same shape.
