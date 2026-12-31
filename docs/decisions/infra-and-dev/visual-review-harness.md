---
id: adr-visual-review-harness
title: Make phone visual review quick and repeatable
type: decision
summary: One shared phone-browser harness lets a single command return a screenshot and layout numbers for one screen, and a seeded sandbox showcase makes the hardest research layout reachable by name and part of the phone audit.
area: infra-and-dev
touched:
    - cmd/server
    - internal/sandbox
    - internal/web
    - mise.toml
    - scripts
related:
    - local-dev
    - phone-ui
    - routes
    - sandbox-replay
closed: "2026-12-31"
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

## Overview

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>checking one phone screen"] -->|"click by hand"| FRAME["sandbox phone frame"]
  DEV -->|"new one-off script per review"| ADHOC["own sandbox start, sign-in,<br/>Chrome setup, PNG capture"]
  ADHOC --> WEEK9["week 9 sandbox data:<br/>one bar, dome game, no ranks"]
  WEEK9 --> PNG["PNG, eyeballed alone"]
  FRAME --> PNG
  AUDIT["phone audit<br/>14 fixed routes"] --> OWN["its own private copy of<br/>sandbox + Chrome plumbing"]
  OWN --> GATE["geometry gate"]
```

### After

```mermaid
flowchart LR
  DEV["person or agent"] -->|"one command"| REVIEW["phone-review<br/>screen, viewport, theme,<br/>actions, clip"]
  DEV -->|"click by hand"| FRAME["sandbox phone frame"]
  AUDIT["phone audit<br/>16 routes, same checks"] --> HARNESS
  HARNESS["shared phone harness<br/>sandbox, sign-in, Chrome,<br/>measure, act, capture"]
  REVIEW --> HARNESS
  HARNESS --> INFO["GET /dev/sandbox/info<br/>stage, build stamp, fixture names"]
  HARNESS --> SANDBOX["offline sandbox"]
  SANDBOX --> SHOWCASE["seeded research showcase:<br/>five bars, weather, ranks,<br/>weekly lines, wide markets"]
  HARNESS --> OUT["PNG + JSON measurements"]
  OUT --> RESEARCH["research layout checks"]
```

## Consequences

- **Easier:** one command captures one screen at one size and theme and prints its layout numbers, so a phone review no
  longer starts with a fresh browser script.
- **Easier:** the audit and the review command read every layout number from one module, so a number in a review and a
  check in the gate cannot disagree.
- **Easier:** the research view's hardest state has a name. `research-crowded` and `research-wide-markets` resolve
  through `/dev/sandbox/info`, with provenance printed next to them.
- **Easier:** a dropped measurement block or a missing showcase fixture now fails the audit instead of passing quietly
  through an empty collection.
- **Harder:** the audit depends on the sandbox for its research routes. If `/dev/sandbox/info` stops listing the two
  fixtures, the audit throws rather than reporting a smaller sweep.
- **Harder:** the shared harness is now a second caller's contract. A change to its viewport list, thresholds, or page
  expression moves the audit and the review command together.
- **Harder:** a single-screen review reports only the common overflow and scroll fields today; the research measurements
  the audit checks are not in the review JSON.
- **Revisit:** `--reuse` works only against the Sunday sandbox, not a prod clone. The info route is mounted by the
  sandbox runtime alone.
- **Revisit:** the player chart's five-bar wrapper carries no `overflow-x-auto` container, so the chart scroll rule is
  encoded conditionally: overflow must be contained when it exists, rather than always.

## Alternatives considered

- **Improve only the in-app phone frame.** It still needs a person to click, cannot scroll, click, or clip on a script,
  and cannot feed geometry into an automatic check.
- **Add a browser-automation dependency for screenshots.** The audit already speaks the Chrome DevTools protocol with
  Node globals only. Extracting that plumbing keeps one code path and adds no dependency.
- **Add the screenshot command without richer sandbox data.** The week 9 research page shows one bar in a dome, so a
  picture of it cannot catch the five-bar crowding that started this work.
- **Seed the showcase without a harness.** Every review would still repeat server startup, sign-in, navigation, and
  capture by hand.
- **Add a route and clip flag to the audit, with no shared module.** The audit measures inside one page expression built
  for its own route flags, so a second caller needs its own viewport, theme, clip, and metrics path, and two copies
  drift.
- **Capture multi-week provider responses for the showcase.** The sandbox never requests prior-week props and no
  prior-week prop lines exist to capture. Derived rows cost nothing and say what they are.
- **Add a fifth sandbox stage.** The four stages are treated as a closed list by the stage list, the state store, the
  plan, and the scoreboard derivation, so a fifth one moves all four.

## Implementation notes

- The design said `--reuse` would work against clone servers. It does not: only the sandbox runtime mounts
  `GET /dev/sandbox/info`, so a prod-clone server is refused as "not a sandbox server".
- The design's verification step of removing the chart's `overflow-x-auto` container cannot fail on the five-bar
  fixture, because that wrapper is only applied above five bars. The audit therefore fails on a removed market-strip
  container or on forced chart overflow, not on the chart wrapper itself.
- The showcase seeds its own four weeks 5–8 games. The existing history helper repeats three matchups, so a player's
  past bars could never mix indoor and outdoor weather. The asserted `games` count moved from 27 to 31; every other
  asserted count holds.
- Both fixture athletes get nflverse weeks, not just one, so each named fixture renders its own correlated rows and
  usage tiles.
- The review JSON carries a top-level `freshness` field (`current`, `stale`, or `unverified`) that the design did not
  sketch, so the dirty-tree rule is readable by a machine as well as printed. `data` is null for `--route`, because only
  named fixtures carry provenance.
- `phone-review` asks the harness for no measurement blocks, so its JSON keeps only the common fields and stays stable.
  The research block is audit-only for now.
- The page expression stays a template string constant inside the harness. Its inner regexes depend on the current
  double escaping, so it must not be serialized into a function.

## Follow-ups

- Mount `GET /dev/sandbox/info` on the clone runtime, or state in the local-dev guide that `--reuse` accepts the Sunday
  sandbox only.
- Give `[data-player-chart-scroll]` an `overflow-x-auto` container in the production template, then make the audit's
  chart scroll-container check unconditional instead of conditional.
- Add a `--block <name>` flag to `phone-review` so a single-screen review returns the same measurement blocks the audit
  checks, research included.
- Run the phone audit somewhere other than a workstation, so a phone regression cannot land on a commit nobody audited
  locally; it needs headless Chrome and an offline sandbox build.
