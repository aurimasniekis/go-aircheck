# Music metadata

With [MusicBrainz](musicbrainz.md), tracks get their album, release date, length
and ISRC, and artists their country. With the
[Cover Art Archive](cover-art-archive.md) they get a cover.

| Match | When |
| ----- | ---- |
| Certain (0.95) | The title and the whole artist are the same |
| Certain enough (0.88) | The title and the lead artist are the same; guests differ |
| Ambiguous (0.60) | Artist and title are only alike |

"Radio Edit" and similar notes and "feat." are left out for comparing. A remix is
not: it is another recording.

In a first live run, 32 of 43 tracks of a Lithuanian station were matched, and all
32 were right. The others were not found.

On the page of a track or artist you can accept or refuse the match, or say that
none is needed.

Metadata is added beside the history. Names, playbacks and counts stay as the
station gave them, and removing a match removes nothing else.
