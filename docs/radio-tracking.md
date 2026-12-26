# Radio tracking

<Shot name="radio" alt="The radio page with the current song, a form to look up a moment, and the songs just played" caption="What is on, and what was that song?" />

## What a playback is

| Term | Meaning |
| ---- | ------- |
| Observation | One answer of the station |
| Playback | One time something was played. All counts are of playbacks |
| Track | A title by an artist |
| Segment | An item without an artist, such as a jingle or the news. It is stored, hidden at first and never in the statistics |

When a station numbers its items, the number is the identity of a playback. The
same song twice in a row is two playbacks, and asking twice is still one.
Without numbers a playback is inferred: it is new when the track changes.

## Start and end

- A start the station gives is used when it is plausible: at most 6 hours before
  and 5 minutes after it was seen. Otherwise the time it was first seen is
  shown, and marked as such.
- Stations do not say when something ends, so no duration is shown.
- When a number is missing and the previous answer is long ago, the playback is
  marked uncertain.

## Names

Names are compared without regard to case, spaces and Unicode forms. Nothing
else is changed: "Song" and "Song (Remix)" are two tracks, and "A & B" is an
artist of its own. [Music metadata](music-metadata.md) links them to known
recordings but does not merge or rename them.
