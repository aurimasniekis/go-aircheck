# Collection

## Radio

A station is asked once a minute, or at the interval of its provider. Each
answer is an *observation*. Observations of the same item make one *playback*.
See [radio tracking](radio-tracking.md).

## Television

A schedule is fetched by day: today first, then tomorrow and later days, then
the past days, once. A past day is fetched one last time after it is over.
Channels of one region share a request. See
[the television guide](television-guide.md).

## When a provider fails

- Waiting times double up to 15 minutes for radio and 30 minutes for schedules.
  A `Retry-After` of the service is respected.
- A metadata provider that fails is asked again after seconds, then later each
  time, up to 5 minutes. What waits for it is kept.
- What was collected stays visible. It is marked stale when it gets old.
- After several failures in a row `collection.failed` and `provider.degraded`
  are [published](event-schemas.md), once. A recovery is published too.
- A pause of a station longer than five intervals is kept as a *gap*. Statistics
  and history show it, since what played then is not known.

## Independence

Broadcasts and metadata have separate workers. A film database that is down
delays posters, not schedules. A schedule service that is down does not stop the
radio.

## After a restart

Radio continues the playback it was in, because the station's own number for the
item is known. Schedules continue with the days that are due. The metadata queue
and unsent events are in the database, so none is lost.
