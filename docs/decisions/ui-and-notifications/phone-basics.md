---
id: adr-phone-basics
title: Make the app work better on a phone with weak signal
type: decision
summary: Fix the four gaps in one change with a separate phase for each, so any one can ship or be dropped alone.
area: ui-and-notifications
touched:
    - internal/board
    - internal/web
    - web/static
    - web/tailwind
    - web/templates
related:
    - routes
    - slips
closed: "2026-12-29"
---

# Make the app work better on a phone with weak signal

## Context

People use this app on phones, often at a bar or a stadium with weak signal, minutes before kickoff. Four small gaps
make that harder:

- **Failed taps can be silent.** The general error handler shows a message only when the server refuses a request with a
  reason. Outside the bug form and some Record Book sections, server errors and dropped connections show nothing. A pick
  that fails just snaps back.
- **Text is tiny.** Templates set text at 8px to 11px 446 times: 26 at 8px, 20 at 9px, 125 at 10px, and 275 at 11px. The
  bottom navigation labels are 10px.
- **Fonts come from Google.** Every page needs a Google stylesheet before its first paint, so a cold visit on weak
  signal can sit blank while it waits.
- **Research is heavy.** It sends 420 KB of HTML in the sandbox, about five times the next largest page measured. It
  compresses to 36 KB, but the phone still lays out all of it: 50 cards at 6 KB each, plus a player menu with 797 names
  that takes 93 KB on its own. Most of those players, such as offensive linemen, never have a bet.

The server is not the cause. Sandbox pages build in under 20 ms.

## Goals and non-goals

**Why now:** Each gap is small and separate in code, but they hit the same person at the same moment. Doing them
together means one round of phone checks instead of four.

**Goals:**

- Every failed tap shows one short message that says to try again or check the connection. Background refreshes stay
  quiet.
- No page text is below 11px. Lines, prices, and Hit chance are at least 12px. A test enforces the 11px floor.
- No screen scrolls sideways at 360px, and all six navigation labels still fit.
- Pages make no request to Google Fonts, all three themes look the same, and font files add 100 KB or less.
- The first page of Research is 150 KB of HTML or less on sandbox data. Search, filters, Show more, and existing links
  still work.
- First paint and Research load are measured on a slow phone profile before and after, and neither gets worse.

**Non-goals:**

- Working offline, queuing picks, or retrying a failed write automatically.
- Redesigning cards, changing what they say, or adding a text size setting.
- Picking a winning theme or removing the others.
- Loading any new odds. Paid API use stays exactly as it is.

## Decision

Fix the four gaps in one change with a separate phase for each, so any one can ship or be dropped alone.

**Before:**

```mermaid
flowchart LR
  P["phone"] --> G["Google Fonts"]
  P --> R["Research: 50 full cards"]
  P --> T["8 to 11px text"]
  P -->|"tap fails"| N["often nothing"]
```

**After:**

```mermaid
flowchart LR
  P["phone"] --> F["NEW: fonts from the app"]
  P --> R["Research: 20 cards and a short player menu"]
  P --> T["11px floor, 12px for picks"]
  P -->|"tap fails"| M["NEW: one clear message"]
```

- **Failed taps:** extend the shared handler, and let parts that show their own error opt out. A message per form would
  be forgotten on the next button. Automatic retries are out because a pick may have saved before the connection
  dropped.
- **Text:** a 12px floor everywhere would also touch the 275 labels at 11px and force layout changes. It can follow if
  11px still reads small.
- **Fonts:** bundle the three families, cut down to Latin characters and the weights in use. The site themes ADR put
  this off until one theme won. The Latin files Google serves today total 82 KB, so the wait is no longer worth it.
- **Research:** fewer cards alone would still leave about 240 KB. Three cuts together reach roughly 125 KB: 20 cards at
  first, a player menu that lists only players with lines this week, and no indentation in the HTML the server sends.
  Search still finds everyone else. Fetching collapsed sections on tap would add a wait to something that is instant
  today.

Complexity is medium because each part is simple, but the error handler must tell taps from background work without
doubling up. Risk is medium because wrapping and browser behavior need a hand check at phone width, though nothing here
changes stored data.

## Overview

### Before

```mermaid
flowchart LR
  P["Phone on weak signal"] --> G["Google Fonts stylesheet"]
  P --> R["Research: 420 KB HTML (50 cards, 797-name menu, indented)"]
  P --> T["8 to 11px text; 10px bottom tabs"]
  P -->|"tap fails"| N["Silent on server errors, dropped links, and hangs"]
  P -->|"disclosure fails"| S["Stuck loading with click once"]
```

### After

```mermaid
flowchart LR
  P["Phone on weak signal"] --> F["Self-hosted Latin fonts (82 KB, OFL)"]
  P --> R["Research: <=150 KB HTML (20 cards, lined players, stripped indent)"]
  P --> T["11px floor (text-2xs), 12px lines/prices/Hit chance"]
  P -->|"tap fails (30s timeout)"| M["One clear alert toast or inline form error"]
  P -->|"disclosure fails"| S["Closes back up and retries on next tap"]
```

## Consequences

- **Easier:** People on weak signal get one plain error message on failed taps, timeouts, and dropped connections, while
  background refreshes and closing pages stay quiet.
- **Easier:** Cold visits no longer wait on Google Fonts before painting; all three Latin font families ship locally
  with their OFL licenses.
- **Easier:** Every rendered page shrinks without changing line numbers in template errors, and Research stays under 150
  KB on sandbox data while keeping search, filters, `Show more`, and legacy `?player=` links working.
- **Easier:** Automated checks prevent sub-11px arbitrary text sizes in templates, Go view code, and
  `web/static/app.js`, keep font assets under 100 KB, block Google Fonts references, and cap Research size.
- **Harder:** Adding a new self-contained error UI requires opting it out with `data-own-error` (and handling
  `htmx:sendError` and `htmx:timeout` itself, as `#bug-report-form` does) so the shared handler does not double up.
- **Harder:** Adding or updating a self-hosted font requires updating versioned filenames in the top static folder
  because they are cached for a year without content hashes.
- **Revisit:** If 11px still reads small on phones, raise the floor to 12px and revisit card and label density.
- **Revisit:** If the team drops two of the three themes, remove the unused font files from `web/static/`.

## Alternatives considered

- **Per-form error handlers:** Rejected because new buttons and forms would forget to add them. Extending the shared
  handler with a `data-own-error` opt-out covers every tap by default.
- **Automatic retries on failed writes:** Rejected because a timed-out or dropped pick write may already have saved on
  the server. The timeout message tells the person to check their picks first.
- **12px floor everywhere:** Rejected because it would touch 275 existing 11px labels and force broader layout churn. It
  stays open as a follow-up if 11px still feels tight.
- **Waiting for one winning theme before self-hosting fonts:** Rejected because the three Latin families Google serves
  total 82 KB, making the wait unnecessary.
- **Fewer Research cards alone (without filtering players or stripping indentation):** Rejected because 20 cards alone
  would still leave roughly 240 KB of HTML; all three cuts were needed to get under 150 KB.
- **Lazy-fetching collapsed Research sections on tap:** Rejected because it would add a network wait to something that
  opens instantly today.
- **Special-casing the `Record` tab label in `layout.html`:** Rejected because `Tab.Label()` is not used as a page title
  anywhere, so changing `TabRecord` in `navTabs` keeps it in one place.

## Implementation notes

- **Bug-report inline errors:** Adding `data-own-error` to `#bug-report-form` initially exempted it from the shared
  handler before it handled `htmx:sendError` and `htmx:timeout`. It now routes those events through `#bug-report-error`
  using the shared `failedTapMessage` helper so copy stays in one place.
- **Small text in JS and readouts:** The initial pass missed a dead `text-[11px]` class in `web/static/app.js` and a few
  remaining line, price, and Hit-chance readouts in `partials.html` and `pickem.html`. All were fixed, and
  `TestMinimumTextSizeFloor` now scans `app.js` as well as templates and Go view code.
- **Record Book disclosure kept its own retry:** Six disclosures moved to `data-load-once`; the Record Book lazy
  disclosure kept `data-own-error` and its existing retry UI.
- **Limits:** Flaky connections plus search-as-you-type can still overwrite the single visible alert toast with the
  latest failure. No offline pick queue exists, so failed writes still require another tap after checking whether the
  pick saved.
- **Font caching:** Versioned filenames in `web/static/` avoid stale caches since CSS `@font-face` rules cannot call the
  template content-hash helper.

## Follow-ups

- **Manual 360px phone check across all three themes:** Verify Home, This week, a slip, the pick board, Live, Research,
  Record Book, and Pick-Em at 360px in every theme for sideways scrolling, wrapping, and colliding chart or tab labels.
- **Slow-phone timing baseline:** Measure first paint and Research load under Chrome's slow 4G and 4x CPU throttling to
  confirm neither regressed, and record the numbers.
- **Manual weak-signal tap check:** Using offline mode, verify a pick, a highlight add, a search, and a `data-load-once`
  disclosure on 500, dropped connection, 30s timeout, and 422, plus confirm background refreshes and page-close aborts
  stay quiet.
- **Consider a 12px floor:** Propose raising `text-2xs` or retiring it if the 360px phone check finds 11px labels hard
  to read.
