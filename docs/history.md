# History

**History** answers "what was on then?".

- **Radio → What was that song?**: choose a station, a date and a time. The answer says how
  sure it is: *observed* when the station was seen playing it at that time,
  *likely* when it lies between two observations, *unknown* in a gap. What came
  before and after is shown with it.
- **Playbacks**: everything a station played, with filters for period, artist,
  track and show.
- **Schedules**: what channels had scheduled, also in the past, and how it
  changed.

Dates are days in the time zone of the channel. Where an hour happens twice, in
autumn, both are listed.

<Shot name="history" alt="A list of played songs with their start, artist and station, and filters above it" caption="Everything that was played, with filters and export." />

## Take it with you

Playbacks and schedules can be downloaded as CSV or JSON with the filters of the
page. The API is `GET /api/v1/exports/playbacks` and `/exports/airings`. A
download stops, and counts as failed, when you sign out, confirm or change your
password, or turn on two-factor sign-in before it is complete.

In CSV, a text that a spreadsheet would run as a formula starts with an
apostrophe.
