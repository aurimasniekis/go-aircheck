# The broadcast model

```text
provider ─< channel ─┬─< playback >── track >── artist        radio
                     │      └─< observation
                     └─< airing >── listing >── film or series  television
                            └─< revision
```

| Term | Meaning |
| ---- | ------- |
| Provider | A configured source |
| Channel | A station or television channel of a provider. Known by the provider's own ID, addressed by a short name |
| Observation | One answer of a station |
| Playback | A track on the air, once |
| Listing | What a broadcaster calls a programme: title, kind and year. All its airings share one match |
| Airing | A listing on a channel at a time |
| Revision | How an airing changed, with before and after |
| Film or series | The identity behind listings, from a metadata provider |

## Why it is so

- **Original and interpretation are apart.** The listing keeps the words of the
  broadcaster. The film is linked to it. A wrong match can be undone without a
  trace in the schedule.
- **Listing between airing and film.** A film that is on ten times is looked up
  once, and corrected once.
- **Radio and television differ.** A playback was observed; an airing was
  planned. They share channels, not a table, so no query can mix them up.
- **Nothing is removed by a collector.** Things are marked: removed, unavailable,
  uncertain, gap.
- **Times are UTC in the database.** The zone of the channel decides what a day
  is. A day has 23, 24 or 25 hours.
