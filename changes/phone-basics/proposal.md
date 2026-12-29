---
slug: phone-basics
status: implementing
created: "2026-12-24"
area: ui-and-notifications
complexity: medium
risk: medium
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
