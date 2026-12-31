---
slug: visual-review-harness
status: implementing
created: "2026-12-31"
summary: One shared phone-browser harness lets a single command return a screenshot and layout numbers for one screen, and a seeded sandbox showcase makes the hardest research layout reachable by name and part of the phone audit.
accepted_by:
    - adam
accepted_at: "2026-12-31T17:05:40Z"
area: infra-and-dev
complexity: high
risk: medium
---

# Make phone visual review quick and repeatable

## Context

Phone layout work is constant. Four decisions in the last three days changed the phone density rules or the research
page (`adr-phone-board-density`, `adr-research-visual-redesign`, `adr-research-visuals-and-trends`,
`adr-research-advanced-stats`), and each one needed eyes on a phone-sized screen. People and coding agents do that two
ways today:

- The in-app sandbox phone frame, clicked by hand.
- The headless-Chrome phone audit (`mise run phone-audit`), a 728-line script that builds an offline sandbox, signs in,
  and visits 14 core routes at 360, 412, and 448 CSS pixels across two themes. It fails on horizontal overflow, pick-row
  height, pick-cell height, clipped names, and the first market card offset. Its last full sweep took about 14 seconds,
  build and boot included.

Neither fits looking at one screen while a change is in flight. The audit walks a fixed route list with fixed checks,
and its browser plumbing is private to that script: it has no screenshot, click, or scroll code at all. To review the
player research view during a recent layout change, an agent wrote a one-off script that started another sandbox server,
found a sandbox session cookie and a player ID by hand, attached to Chrome over the DevTools protocol, navigated and
scrolled, clicked a bar, and captured a PNG. Each review repeated that work, and two problems showed up:

- The week 9 sandbox's player research page shows one game played, one bar, a dome game, and no defense ranks. Its
  registry holds player stats, snap counts, and Next Gen Stats for week 9 only, its prop boards cover five games, and no
  archived prop lines exist for settled weeks. It cannot show the crowded five-bar case with weekly lines, weather,
  opponent ranks, and correlated stat rows that made the real view feel crammed.
- A failed server build left an older binary serving, so one screenshot reflected code no longer in the working tree. A
  person had to notice the mismatch by reading the build output. The audit cannot hit this, because it builds a fresh
  binary on every run; only the one-off path reuses a server.

The cost is time and trust: every visual check starts from scratch, and a pleasant-looking screenshot can miss the
layout state that actually matters.

## Goals and non-goals

**Why now:** phone and research layout changes land every few days, and both people and coding agents need one fast way
to see a single screen at a single size and read its geometry, without rewriting browser automation each time.

**Goals:**

- One command takes a screen, a viewport preset, a theme, and optionally an action and a clip selector, and returns a
  PNG plus layout numbers a person or an agent can read. A fresh run builds first and fails loudly on a build error; a
  run against a running sandbox takes a few seconds.
- The audit and the review command read every layout number from one shared module, so a check in the gate and a number
  in a review cannot disagree. The audit's existing checks, routes, viewports, themes, thresholds, and report lines stay
  exactly as they are.
- The sandbox shows the research view in its hardest state by name, with no hunting for IDs: a five-game player history
  with over, under, and push results against a moving line, weekly historical lines, mixed weather including an indoor
  game, overall and position defense ranks, populated correlated stat rows, and an opposing-defense last-five chart,
  plus one wide-market player that fills the horizontal market strip. That state survives a reset and every sandbox
  stage.
- The phone audit fails when that hardest research layout breaks the phone rules the view already has to meet.

**Non-goals:**

- No production route, template, analyzer, data-sync, or user-facing behavior change. Sandbox code stays behind
  `SUNDAY_SANDBOX`, as it is today.
- No change to the audit's existing checks, routes, viewports, themes, thresholds, or report lines.
- No new sandbox stage, persona, or replayed provider response. The showcase is derived rows seeded into the sandbox
  database and labeled as derived, so no registry counts, provider parsers, or credit floors move.
- No new paid provider calls and no captured production data.
- The review command never drives a dev server or any mode that can call a paid provider. It only ever talks to an
  offline sandbox.
- No general visual-regression service, pixel-diff baseline store, Storybook-style component gallery, or browser farm.
  Chrome stays the only browser, matching today's audit, and no new dependency joins the repo.
- No change to the scroll-free weekly replay or to production's rejection of sandbox mode.

## Decision

Use one shared phone-browser harness with two callers: the existing audit gate and a new single-shot review command.
Seed one named research showcase into the offline sandbox, and let the audit check research geometry against it. The
four parts ship together because each alone leaves the gap open: the fixture has no caller, the harness has no second
caller, and the new checks have no data.

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>checking a phone layout"] -->|"click by hand"| FRAME["sandbox phone frame"]
  DEV -->|"one-off script per review"| ADHOC["ad-hoc server start,<br/>login, Chrome setup, PNG capture"]
  ADHOC --> DATA["sandbox week 9 data:<br/>one game, dome, no ranks"]
  DATA --> PNG1["PNG, eyeballed alone"]
  FRAME --> PNG1
  AUDIT["phone audit (fixed routes)"] --> OWN["its own copy of<br/>sandbox + Chrome plumbing"]
  OWN --> GATE["geometry gate"]
```

### After

```mermaid
flowchart LR
  DEV["person or agent"] -->|"one command"| SHOT["NEW review command<br/>(screen, viewport, theme, action, clip)"]
  DEV -->|"click by hand"| FRAME["sandbox phone frame"]
  AUDIT["phone audit (same checks)"] --> SHARED["NEW shared phone harness<br/>(sandbox, login, Chrome, metrics)"]
  SHOT --> SHARED
  SHARED --> SANDBOX["offline sandbox"]
  SANDBOX --> SHOWCASE["NEW seeded research showcase:<br/>five games, weather, ranks,<br/>weekly lines, wide markets"]
  SANDBOX --> WEEK9["existing week 9 replay"]
  SHARED --> OUTPUT["PNG + JSON measurements"]
  OUTPUT --> GATE["NEW research layout checks"]
```

This beats the obvious alternatives:

- **Only improve the in-app phone frame.** Rejected: it still needs a person to click around, cannot run a scroll,
  click, or clip programmatically, and cannot feed geometry into an automatic check.
- **Add a separate browser-automation dependency for screenshots.** Rejected: the audit already drives headless Chrome
  over the DevTools protocol with no dependency. Extracting that plumbing keeps one code path and adds nothing.
- **Only add the screenshot command without richer sandbox data.** Rejected: the week 9 player research page shows one
  bar in a dome, so a screenshot of it cannot catch the five-bar crowding that prompted this work.
- **Only enrich the sandbox fixture.** Rejected: every review still repeats server startup, sign-in, navigation, and
  screenshot capture by hand.
- **Only add a route and clip flag to the existing audit, with no shared module.** Rejected: the audit measures layout
  inside one page expression built for its own route flags. A second caller needs its own viewport, theme, clip, and
  metrics path, and two copies drift.
- **Add multi-week captured provider responses for the showcase.** Rejected: the sandbox never requests prior-week
  props, and no prior-week prop lines exist to capture. Derived rows say what they are and cost nothing.

`complexity: high` because a worker has to hold the audit's current behavior, a new second caller, a seeded data set
that must satisfy cross-package alignment rules in the research and analyzer packages and survive resets and stage
changes, and new geometry checks as one contract. `risk: medium` because the audit is the only automated phone gate and
it runs locally, not in CI, so a refactor that quietly drops a route flag would still report a pass; the audit's report
on the same commit must match before and after.

The phone-ui enforcement doc and the local-dev and sandbox replay references describe the audit, sandbox fixtures, and
developer commands, so they update with this change. `ARCHITECTURE.md`, `GLOSSARY.md`, and `README.md` stay as they are:
the architecture's phone-first section names the audit as the browser gate, which stays true, and no term or top-level
framing changes.
