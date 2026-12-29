---
slug: browser-tests
status: designed
created: "2026-12-24"
area: infra-and-dev
complexity: medium
risk: low
---

# Run the browser code in tests

## Context

The app's browser script is about 4,600 lines. It handles instant pick feedback, live updates, sheets, charts, Back, and
tap timing. No test runs it. The Go tests that cover it read the file as text and check that certain lines exist, so
they pass when the code is present but wrong.

Bugs here show up on phones. Back-button loops, lost tap timing after swaps, and chart drag glitches were all fixed
after the fact.

## Goals and non-goals

**Why now:** Several proposed changes touch browser behavior, including failed taps and pick board filters, and there is
no way to check them automatically.

**Goals:**

- A small set of tests drives the real app in a real browser at phone width.
- They cover adding and removing a pick, a failed pick, a live score update, opening and closing a sheet, and Back.
- They use the offline sandbox data, so they need no network and spend no API credits.
- They run on every pull request and finish within three minutes.
- A failure saves a screenshot.

**Non-goals:**

- Covering every screen, or matching screenshots pixel by pixel.
- Testing several browsers. Safari on iPhone still needs a hand check.
- Splitting up or rewriting the browser script.
- Replacing the server-side tests.

## Decision

Drive headless Chrome from Go tests against the offline sandbox, in their own CI job.

**Before:**

```mermaid
flowchart LR
  G["Go tests"] -->|"read as text"| J["browser script"]
```

**After:**

```mermaid
flowchart LR
  G["NEW: browser tests in Go"] --> B["headless Chrome"]
  B --> A["real app on sandbox data"]
  A --> J["browser script, running"]
```

Playwright is the common choice and can also drive WebKit, which is closer to an iPhone. It brings a Node toolchain to a
repo that has none, so Go comes first; revisit if Safari-only bugs keep appearing. Unit tests on a simulated page were
rejected because most of these bugs come from HTMX, history, and real timing.

Text checks that a browser test replaces can go. The rest stay.

Complexity is medium because sandbox state, live streams, and browser timing must line up without flaky waits. Risk is
low because this adds tests and a CI job and changes nothing people use.
