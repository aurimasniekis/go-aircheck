# Channels

A provider lists many channels. AirCheck collects only those you enable.

<Shot name="channels" alt="The channels page: a list of channels with their kind, tags, state and the time of the last answer" caption="Channels: turned on, turned off, and how they are." />

## Find them

A new provider is asked for its channels when it is added, and every 12 hours
after that. **Settings → Broadcast providers → Find channels** asks at once. New
channels are off, so a provider with hundreds of them costs nothing.

## Choose them

In **Settings → Channels**, filter by region, provider or name, select rows and
choose **Collect**. Collecting starts within seconds.

| Setting | What it does |
| ------- | ------------ |
| Name, short name | Your own. A former short name keeps working in addresses |
| Time zone | For the days and hours of this channel |
| Favourite | Shown first, and announced when programmes start |
| Tags | Labels to filter by, also in watchlists |
| Look for metadata | Off: programmes are shown as the broadcaster wrote them |
| Publish events | Off: nothing of this channel leaves the server |

A later discovery does not overwrite what you changed.

## Turn one off

Its history stays, and it can be turned on again. The time between counts as not
observed. A channel its provider no longer lists is marked unavailable and is
kept too.

Only **Delete history** removes what was collected. It asks for the channel's
short name, needs an administrator, and is in the audit log.

## Status

| Status | Meaning |
| ------ | ------- |
| off | It is not collected |
| waiting | Nothing was collected yet |
| current | The latest answer is recent |
| stale | The latest answer is older than 5 minutes for radio, or 12 hours for television |
| failing | The latest attempts failed. The page says why |
