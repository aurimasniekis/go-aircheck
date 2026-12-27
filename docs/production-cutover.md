# Cutover

How AirCheck takes over from the tracker. **This was not done yet.** It needs
the owner's decision, since it changes a running service.

Both can run side by side: each asks the station once a minute. Nothing has to
stop until you are content.

## Before

- [ ] AirCheck runs on its own address and data directory, with the master key kept
      apart.
- [ ] A first [import](migration-plan.md) worked, with 0 differences.
- [ ] AirCheck has collected the station for some days without a gap the tracker
      does not have.
- [ ] Accounts, tokens and backups are set up, and a restore was tried.
- [ ] Everything that reads the tracker's API is known. The API of AirCheck is
      [different](existing-pwr-tracker.md) and needs a token.

## Switch

1. Make a consistent copy of the tracker's database.
2. Back up AirCheck: `aircheck backup`.
3. Stop AirCheck, import the copy, start it. This takes less than a minute. The
   tracker still collects.
4. Compare: number of playbacks on some days, the top ten of the last week, and
   what was on at a few times.
5. Point the address at AirCheck, and set `AIRCHECK_HTTP_EXTERNAL_URL` to it.
6. Stop the tracker. Keep its volume and its last database.
7. Import that last database once more. It adds what the tracker saw while
   AirCheck was stopped in step 3.

## Go back

Until step 6 the tracker is untouched: point the address back. After it, start
the tracker again with its volume. It misses only the time it was stopped.

Delete the tracker's volume no earlier than after a month, and keep one copy of
its last database for good.
