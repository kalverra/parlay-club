---
slug: visual-review-harness
status: proposed
created: 2026-12-31
summary: One shared local browser harness turns phone visual review into a single command that returns a screenshot and layout metrics, backed by a sandbox fixture that exercises the hardest research layout.
area: infra-and-dev
complexity: medium
risk: low
---

# Make phone visual review quick and repeatable

## Context

Checking a phone-first screen is a routine part of changing the app. The repo already has two phone-checking surfaces:
the in-app sandbox phone frame for looking at one screen by hand, and the headless-Chrome phone audit
(`mise run phone-audit`), a 728-line script that boots an ephemeral offline sandbox, signs in, visits the core routes at
360, 412, and 448 CSS pixels across themes, and fails on geometry rules such as horizontal overflow and pick-row height.

Neither fits quick visual iteration on one screen. The audit only runs a fixed route list with fixed checks, and its
browser plumbing is private to that script. To look at the player research view during a recent layout change, an agent
had to write a one-off script that started another sandbox server, found a sandbox session cookie and a player ID by
hand, attached to Chrome over the DevTools protocol, navigated and scrolled, clicked a bar, and captured a PNG. Each
review repeated that work, and two accuracy problems showed up:

- The week 9 sandbox's player research page shows one game played, one bar, a dome game, and no defense ranks or
  weather. It cannot exercise the crowded five-bar case with weekly lines, weather, opponent ranks, and correlated stat
  rows that made the real view feel crammed.
- A failed server build left an older binary running, so one screenshot reflected code that was no longer in the working
  tree. A person had to notice the mismatch by reading the build output.

The cost is time and trust: every visual check starts from scratch, and a pleasant-looking screenshot can miss the
layout state that actually matters.

## Goals and non-goals

**Why now:** phone layout changes are frequent, and both people and coding agents need a fast way to see one screen at
one viewport and check its geometry without duplicating browser automation each time.

**Goals:**

- One shared local browser harness owns starting or reusing an offline sandbox, signing in, launching headless Chrome,
  setting viewport and theme, navigating, optional clicks or waits, element-clipped screenshots, and geometry
  measurements. The existing phone audit and the new screenshot command both use it.
- A single review command takes a route or a named fixture, viewport preset, theme, optional action, and optional
  selector to clip. It saves a PNG and prints machine-readable layout metrics beside it. A fresh run builds first and
  fails loudly on a build error; reusing a running dev server is an explicit choice.
- The offline sandbox gains a derived research showcase fixture with a real five-game player history: varied over,
  under, and push results against a moving line, weekly historical lines, mixed weather including an indoor game,
  overall and position defense ranks, populated correlated stats, and an opposing-defense last-five chart. It also
  includes one wide-market player so the horizontal market strip and active-chip scrolling are exercised. A stable
  fixture name opens it without searching for IDs.
- The phone audit can run a small set of research geometry checks against the showcase fixture, so the automatic gate
  covers the layout that motivated this change and the review command and the gate cannot drift apart.

**Non-goals:**

- No production route, template, analyzer, data-sync, or user-facing behavior changes.
- No new paid provider calls or captured production data. The showcase is an explicitly derived, offline fixture with
  the sandbox's existing provenance labeling.
- No general visual-regression service, pixel-diff baseline store, Storybook-style component gallery, or browser farm.
  Chrome stays the only browser, matching today's audit.
- No change to sandbox stages, personas, the scroll-free weekly replay, or the production rejection of sandbox mode.

## Decision

Use one shared phone-browser harness with two callers: the existing audit gate and a new single-shot review command. Add
one derived research showcase fixture to the offline sandbox and name it for both callers. A person or agent runs one
command, gets a clipped screenshot plus layout numbers, and can assert the same shapes in the automatic audit.

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>checking a phone layout"] -->|"click by hand"| FRAME["sandbox phone frame"]
  DEV -->|"one-off script per review"| ADHOC["ad-hoc server start,<br/>login, Chrome setup"]
  ADHOC --> DATA["sandbox week 9 data:<br/>one game, dome, no ranks"]
  DATA --> PNG1["PNG, eyeballed alone"]
  FRAME --> PNG1
  AUDIT["phone audit (fixed routes)"] --> OWN["its own copy of<br/>sandbox + Chrome plumbing"]
  OWN --> GATE["geometry gate"]
```

### After

```mermaid
flowchart LR
  DEV["person or agent"] -->|"one command"| SHOT["review command<br/>(route or fixture, viewport, action, clip)"]
  AUDIT["phone audit"] --> SHARED["shared phone harness<br/>(sandbox, login, Chrome, metrics)"]
  SHOT --> SHARED
  SHARED --> SANDBOX["offline sandbox"]
  SANDBOX --> SHOWCASE["NEW research showcase fixture:<br/>five games, weather, ranks,<br/>weekly lines, wide markets"]
  SANDBOX --> WEEK9["existing week 9 replay"]
  SHARED --> OUTPUT["PNG + JSON measurements"]
  OUTPUT --> GATE["NEW research layout checks"]
```

This beats the obvious alternatives:

- **Only improve the in-app phone frame.** Rejected: it still needs a person to click around, cannot run a scroll,
  click, or clip programmatically, and cannot feed geometry into an automatic check.
- **Add a separate browser-automation dependency for screenshots.** Rejected: the audit already drives headless Chrome
  directly. Extracting that plumbing keeps one code path and adds no dependency.
- **Only add the screenshot command without richer sandbox data.** Rejected: the week 9 player research page shows one
  bar in a dome, so a screenshot of it cannot catch the five-bar crowding that prompted this work.
- **Only enrich the sandbox fixture.** Rejected: every review still repeats server startup, sign-in, navigation, and
  screenshot capture by hand.

`complexity: medium` because the work coordinates browser harness behavior, a second caller, new audit checks, and an
offline Go sandbox fixture while keeping one shared contract between them. `risk: low` because the change stays in local
developer tooling and offline sandbox data, never ships in production, and a broken harness fails its own run loudly;
the existing audit and sandbox tests are quick to verify.

The phone-ui enforcement doc and the local-dev and sandbox replay references describe the audit, sandbox fixtures, and
developer commands, so they update with this change. No module responsibility, invariant, or top-level framing changes,
so the architecture, glossary, and README stay as they are.
