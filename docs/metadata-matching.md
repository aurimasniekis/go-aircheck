# Matching

Matching answers: which film or series is this programme? A wrong answer is worse
than none, so Aircheck is careful, says why, and lets you correct it.

<Shot name="matching" alt="The matching page: numbers of recognised films and series, and programmes with what they were recognised as" caption="Settings, Matching: what was recognised, and what waits." />

## How it is decided

1. Only films and series are looked up. News, sports and shows are not.
2. The provider is searched by the original title, when the broadcaster gives it,
   and by the listed title.
3. Each result gets a confidence from what agrees:

| Agrees | Adds |
| ------ | ---- |
| Title, in any known language | up to 0.60 |
| Original title as well | up to 0.15 |
| Year | 0.25; one year apart 0.12 |
| A series that had begun by that year | 0.08 |
| Director | 0.20 |
| Actors | 0.10 each, at most two |
| Country | 0.05 |

4. A conflict alone stops an automatic match: another year, another director of a
   film, another number in the title ("Part 2"), or no title that is alike.
5. The best result is accepted when it reaches **0.85**, has no conflict, and is
   **0.10** ahead of the next one.

So a title alone is never enough. Two films with the same name from the same year
stay undecided until people or a country tell them apart.

| State | Meaning |
| ----- | ------- |
| Waiting (`pending`) | It is not looked up yet |
| Matched (`automatic`) | Accepted by the rules above |
| Needs a look (`ambiguous`) | Something fits, but not surely |
| Not found (`unmatched`) | Nothing fits. It is tried again later |
| Chosen (`manual`) | A person chose it |
| Refused (`rejected`) | A person said it was wrong; that result is not proposed again |
| Ignored (`ignored`) | A person said it is never to be looked up |
| Failed (`failed`) | The provider could not be asked after several tries |

## Correct it

Open a programme and choose **Which film or series**, or go through **Settings →
Matching**. You see the candidates with the reasons for and against each, and can
search for another one.

A choice is for one of these:

| Scope | For |
| ----- | --- |
| This broadcast | one airing |
| This channel | the programme on one channel |
| Every channel | the programme on all channels of the provider |
| Same title too | also equal programmes of other providers |

Your decision is in the audit log and is never overwritten by a refresh. **Look
it up again** gives it back to the rules. The listing itself is not changed: the broadcaster's
title stays visible.

## Episodes

An episode is linked when the broadcaster gives both its season and its number
and the provider has that episode. An absolute number alone, as in long daily
series, is shown as it is and not converted.

## Accuracy

The rules are tested with made-up and typical listings, including the hard cases
above. How many programmes are recognised on your channels is in **Statistics →
Television**. It depends on what the broadcaster writes: without a year and names,
few are certain.

You can lower the limits in **Settings → Metadata providers → Matching**. More will be matched, and
more of it wrong.
