# Pulse

Pulse is an event bus on NATS. AirCheck publishes what happens, so that other
services react without asking all the time.

1. Set `features.pulse: true` and restart.
2. In Pulse, make credentials that may publish to `evt.aircheck.>`.
3. In **Settings → Pulse**, enter the address, such as
   `tls://pulse.example.com:4222`, and the `.creds` file. Turn it on.
4. **Test** publishes an event and says whether it arrived.

## Subjects

`evt.aircheck.<thing>.<what happened>`, for example:

```text
evt.aircheck.track.started
evt.aircheck.program.rescheduled
evt.aircheck.watchlist.>
```

The prefix can be changed. All events are in [event schemas](event-schemas.md).

## How sure is it

An event is written in the same transaction as the change it tells of. It is not
lost when Pulse or AirCheck is down, and none is sent for a change that did not
happen. Delivery is *at least once*: use the event's `id` to ignore a repeat.

**Settings → Pulse** shows what waits and the latest error.

## How much is it

A station makes about 20 track events an hour, or twice that with
`track.ended`. Turn **Publish events** off for channels nobody listens to.

Programme starts are published for favourite channels unless you choose others
in **Settings → Schedules**. An import publishes nothing.
