# Design: Make the app work better on a phone with weak signal

## Key decisions

**Approach:** Four small, separate phases: one shared handler for failed taps, fonts served by the app, a lighter
Research page, and a floor under text sizes. Ruled out: automatic retries of failed writes, because a pick may have
saved before the connection dropped.

**Touches:** `app.js`, the layout and shared templates, the Tailwind input, the static files, the template loader, and
the Research explorer. Odds loading, ranking, themes, and what cards say stay the same.

**Done when:** On a phone in airplane mode, tapping a pick puts it back and says there is no connection. With signal, no
page asks Google for a font, Research sends under 150 KB of HTML, and nothing on screen is smaller than 11px.

## Context

- The handler at `htmx:responseError` shows a message only for 409 and 422. `htmx:sendError` is handled only for Record
  Book sections.
- HTMX's `timeout` is 0 and the app never sets it, so `htmx:timeout` never fires. A stalled tap waits forever.
- The tap timing code already tells user taps from background work, by the event that triggered the request.
- `showToast` adds its message to the page body. An open sheet is a modal dialog, which sits above the body, so a toast
  sent from a sheet is hidden. Its colors are fixed instead of following the theme.
- Seven disclosures load with `click once`. If that load fails, "Loading" stays and another tap does nothing. The Record
  Book one has its own retry.
- Static files are cached for a year, and only files in the top folder get a content hash. Stylesheets cannot call the
  hash helper.
- Research measured on sandbox data: 420 KB in total. Fifty cards take 300 KB and the player menu takes 93 KB for 797
  names.

## Approach

### Failed taps

```mermaid
flowchart TD
  F["request failed"] --> L{"page closing?"} -->|yes| Q["say nothing"]
  L -->|no| T{"tap or write?"}
  T -->|"no: load, live update"| Q
  T -->|yes| O{"part shows its own error?"}
  O -->|yes| Q
  O -->|no| K{"what happened"}
  K -->|"409 or 422"| R["server's reason, in the form or a toast"]
  K -->|"other status"| A["That didn't go through. Try again."]
  K -->|"no connection"| N["No connection. Check your signal and try again."]
  K -->|"30 seconds"| S["That took too long. Check your picks before trying again."]
```

- A tap is any write, or a GET whose trigger is in the existing user trigger list. That list and its test move to a
  shared helper.
- Parts that show their own error carry `data-own-error`: the bug report form and the Record Book sections.
- Set the HTMX timeout to 30 seconds. The slowest normal request, loading a game's props, has peaked near 5.
- The toast goes inside the open sheet when there is one, uses the theme's danger colors, and is announced as an alert.
  A new message replaces the old one.
- The six other `click once` disclosures load until they succeed, then stop. A failed one can be tapped again.

### Fonts

- Add the six Latin files Google serves today, 82 KB in total: Barlow Condensed 600 and 700, IBM Plex Mono 400, 500, and
  600, and one Space Grotesk file for 500 to 700.
- Put them in the top static folder with the version in the file name, since they are cached for a year and get no hash.
  Ship each family's license file beside them.
- Declare them in the Tailwind input with `font-display: swap`. Remove the three Google lines from the layout.

### Research

| Cut | Page size after it |
| --- | --- |
| Today | 420 KB |
| Strip indentation from templates as they load | about 300 KB |
| List only players with a line this week, plus the selected one | about 265 KB |
| Show 20 cards, then 20 more | about 125 KB |

- The loader replaces a newline and the spaces after it with the newline alone. Line numbers in template errors stay
  right, inline spacing does not change, and every page gets smaller. Text that people entered is data, so it is
  untouched.
- A player with no lines is still found by search, and links to that player still work.
- Links that set `limit` keep working. The default stays out of the address.

### Text sizes

- Add `text-2xs` at 11px to the theme. All 8, 9, 10, and 11px classes become `text-2xs`, or `text-xs` (12px) for lines,
  prices, and Hit chance.
- Chart text is drawn in a 320-unit space that shrinks to about 300px on a 360px phone, so it needs 12 units. Shorten or
  drop labels that collide.
- Each bottom tab has about 56px at 360px wide. If "Record Book" does not fit at 11px, the tab reads "Record" and the
  page keeps its title.
- A test fails on any arbitrary text size under 11px in templates or Go view code.

## Verification

- **Taps:** for a pick, a highlight add, a search, and a disclosure, try a 500, a dropped connection, a timeout, and a
  422. Each shows one message. A failed live update shows none. Leaving the page mid-request shows none. Use the fault
  switch from `browser-tests` if it has landed; otherwise use the browser's offline mode and record it in the
  handoff.
- **Fonts:** no page names a Google host, the files total under 100 KB, and all three themes look the same side by side.
- **Research:** a test caps the sandbox page at 150 KB. Filters, counts, Show more, old links, and a selected player
  with no lines still work.
- **Text:** check home, This week, a slip, the pick board, Live, Research, Record Book, and Pick-Em at 360px in all
  three themes. Nothing scrolls sideways or overlaps.
- **Speed:** record first paint and Research load with Chrome's slow 4G and 4x CPU settings, before phase 1 and after
  phase 4.
- Run the usual tests, lint, and `go generate`.

## Risks

- **Too many messages.** A flaky connection plus search-as-you-type could repeat a toast. One message at a time limits
  it.
- **A write that timed out but saved.** The message says to check first, and live updates correct the page.
- **Stripped spaces change a layout.** Only spaces after a line break go, and a browser already treats those as one
  space. The phone check would show a slip.
- **Taller cards** from larger text push content down. Prefer dropping a repeated label over shrinking it.

## TODO

### Phase 1: Say when a tap fails

Complexity: medium (must tell taps from background work and avoid doubling existing messages)

Risk: medium (browser behavior that Go tests cannot run)

- [x] Handle every failed tap in the shared handler, with the timeout, the toast inside sheets, theme colors, and the
      opt-out. Describe the messages in `docs/reference/routes.md` under Responses.
- [x] Let a failed disclosure load again on the next tap.

### Phase 2: Serve the fonts

Complexity: low (follows how static files already work)

Risk: low (a missing font falls back to a system one)

- [x] Add the font files, licenses, and font rules, remove the Google links, and test both the page and the total size.
      Update the Themes section in `docs/reference/routes.md`.

### Phase 3: Lighten Research

Complexity: medium (the loader change reaches every page, and page size runs through links and Show more)

Risk: medium (tests that match exact HTML may need care to tell a real change from a spacing one)

- [x] Strip indentation when templates load, and fix tests that matched it.
- [x] Show 20 cards at a time and list only players with lines, with the 150 KB test. Update the explorer parameters in
      `docs/reference/routes.md`.

### Phase 4: Raise the text floor

Complexity: low (one pattern applied across templates)

Risk: medium (a test checks sizes, but only eyes catch wrapping)

- [x] Add `text-2xs`, convert every small size, fix the chart labels and bottom tabs, add the floor test, and note the
      floor beside the theme tokens in `docs/reference/routes.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
