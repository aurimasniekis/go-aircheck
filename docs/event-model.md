# The event model

[Event schemas](event-schemas.md) says what is sent. This page says why.

1. A collector or a person changes something in a transaction.
2. The same transaction writes the change feed for open windows, the event to the
   outbox, and, for what people do, the audit entry.
3. After the commit a relay sends the outbox to Pulse and the webhooks, again and
   again until it worked.

| Kind | Feed | Event | Audit |
| ---- | ---- | ----- | ----- |
| What people change | yes | yes | yes |
| What was collected | yes | yes, if the channel publishes | no |
| Small updates, such as "seen again" | yes | no | no |

## No repeats, no false news

- A playback starts once, by the station's number, also after a restart.
- The first schedule of a day is not news. Changes of the past are not either.
- A programme's start is announced only for the time that holds now. When the
  server was down for more than two minutes, it is not announced late.
- A watchlist announces a broadcast once, however often its film is refreshed.
- An import, and a backfill of old listings, send nothing about the past.
