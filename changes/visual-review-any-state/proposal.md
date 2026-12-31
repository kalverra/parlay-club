---
slug: visual-review-any-state
status: proposed
created: 2026-12-31
summary: Make named sandbox scenarios, stage and persona selection, full-page capture, and generic in-card clipping checks shared across phone review and the audit so any phone screen state can be reviewed and gated without custom scripts.
complexity: medium
risk: low
area: infra-and-dev
---

# Make phone visual review work for any screen and state

## Context

The visual review harness shipped today gives one command a PNG and layout numbers for one phone screen, and it made the
hardest research layout reachable by name. A full review of the slip views showed that the tooling still only handles a
narrow slice of the app's states:

- **Named scenarios cover one corner.** Only two fixtures exist, both research pages. Reviewing an open shared slip, a
  live slip, a settled win, or a settled loss means finding row IDs by hand from a seed or a week page.
- **Discovery is incidental and can point at the wrong state.** The audit finds its slip route from the first
  `/slips/<id>` link on `/groups/1/week`, which is the empty `Main Sunday Slip` in the morning sandbox. It never sees
  the populated shared slip, the settled weeks, or anything live.
- **Stages and personas require manual plumbing.** `phone-review` always starts a fresh sandbox at `morning`, and
  `--reuse` refuses any other stage. Reviewing a live slip meant POSTing `/dev/sandbox/stage` by hand with an
  `HX-Request` header for CSRF, then writing a one-off script against `phone-harness.mjs` because `phone-review`
  rejected the running server. Any screen that differs by stage, persona, or signed-out state has the same friction.
- **Long pages are awkward.** There is no full-page capture. Reviewing a long slip meant guessing scroll offsets with
  repeated `--act scroll:<y>` runs, and the JSON does not include the page height, so scrolling past the bottom silently
  repeats the last viewport.
- **Root overflow misses in-card clipping.** On every settled slip at phone widths, the header renders the title as a
  vertical column of letters (about 6px wide at 412px, zero width at 360px) and clips the outcome stamp and “New slip”
  link at the card edge. The review JSON still reports `overflow: 0` because the card clips its own children, and the
  audit never visits a settled slip anyway.

The cost is trust and time: the gate can pass while a visibly broken phone header sits in the sandbox, and every new
screen state needs another round of bespoke browser work instead of one command.

## Goals and non-goals

**Why now:** screen states are multiplying across slips, research, Record Book, groups, and sandbox stages. Each one
needs a phone check, and the just-captured settled-header bug slipped past both the audit and the review metrics.

**Goals:**

- Any sandbox stage and persona can be selected in a review, fresh or reused, without hand-posting stage changes,
  writing custom scripts, or guessing which state a screenshot shows. The output always names the stage, persona, and
  scenario it opened.
- The sandbox publishes a curated catalog of named review scenarios for every meaningful phone state, not just research:
  populated open, live, settled win, settled loss, empty, and whatever high-value state another screen adds. Each
  scenario declares its route, stage, persona, optional actions, and provenance in one place shared by the review
  command and the audit.
- A review can capture the whole page in one PNG and print the page height while keeping the current viewport, scroll,
  and clip options. Arbitrary route review remains available for exploration beyond the catalog.
- Measurements and the audit catch clipping inside containers, not only page-wide overflow: a primary identity squeezed
  into a one-character column, an action group or badge clipped by its card, or visible text pushed outside its parent.
  The audit visits the scenario catalog at the phone viewports and themes, so a new meaningful state enters the gate by
  being added as a scenario rather than by editing fixed route discovery.
- Adding a new screen state for review is data in the scenario catalog, not new browser automation code.

**Non-goals:**

- No production template, handler, CSS, or user-facing copy change in this change. The visual fixes themselves are
  separate direct work.
- No exhaustive route × stage × persona matrix in the audit. The catalog names the states worth covering at phone widths
  and themes, and a reviewer can still open any route or scenario ad hoc.
- No new browser dependency, screenshot diffing service, baseline image store, Storybook-style gallery, or browser farm.
- No new sandbox stage, persona, or replayed provider response, and no paid provider calls or captured production data.
- No change to the existing audit routes, viewports, themes, thresholds, or pass/fail wording for checks already
  covered. New scenario checks are additive.
- No attempt to automate copy judgments such as duplicate “Research” controls or ambiguous labels; those stay human
  review notes unless a later change finds a geometric rule for them.

## Decision

Make named sandbox scenarios the single source of phone review states, and give the shared harness stage and persona
selection, full-page capture, and generic in-card clipping measurements so both review and audit work for any screen and
state.

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>reviewing one phone screen"]
  REVIEW["phone-review<br/>two named research fixtures<br/>morning only"]
  ADHOC["one-off script against<br/>the harness"]
  AUDIT["phone-audit<br/>fixed route discovery"]
  EMPTY["first incidental link<br/>e.g. empty slip"]
  REPORT["root overflow only<br/>clipping inside card passes"]
  DEV -->|"fixture"| REVIEW
  DEV -->|"live or settled state:<br/>manual stage POST"| ADHOC
  REVIEW --> REPORT
  ADHOC --> REPORT
  AUDIT --> EMPTY --> REPORT
```

### After

```mermaid
flowchart LR
  CATALOG["sandbox scenario catalog (new)<br/>route · stage · persona · actions · provenance"]
  HARNESS["shared phone harness (changed)<br/>stage/persona selection · full-page capture ·<br/>generic clipping measurements"]
  REVIEW["phone-review (changed)<br/>scenario or route · stage · persona · full page"]
  AUDIT["phone-audit (changed)<br/>walks named scenarios"]
  PNG["PNG + page height +<br/>clipping measurements"]
  GATE["existing checks +<br/>in-card clipping checks"]
  CATALOG --> REVIEW
  CATALOG --> AUDIT
  REVIEW --> HARNESS
  AUDIT --> HARNESS
  HARNESS --> PNG
  HARNESS --> GATE
```

This beats the obvious alternatives:

- **Add named fixtures only for slips.** Rejected: it fixes one review and leaves every other screen state doing the
  same bespoke work; scenarios should be a general catalog that slips happen to populate first.
- **Keep writing one-off scripts for non-morning states.** Rejected: that is exactly the repeated plumbing the previous
  harness decision tried to remove, and it makes each review start from zero.
- **Run every route across every stage and persona in the audit.** Rejected: the matrix grows without bound and produces
  noisy, slow runs; a curated scenario catalog captures the states that reveal each screen's real layout.
- **Only expose stage switching in the review command.** Rejected: then the audit still cannot visit live or settled
  states, and the gate keeps passing broken headers.
- **Only check root page overflow.** Rejected: clipped headers and squeezed titles keep reporting zero overflow; the
  check has to inspect container and child geometry.
- **Add screenshot diffing baselines.** Rejected: it adds a dependency and noisy baselines without explaining what
  broke; measured widths, heights, and clipping rules catch this class directly.
- **Capture from a prod clone instead of the sandbox.** Rejected: prod clones are not always present, carry real
  captured rows, and do not share the sandbox scenario contract used by the review command.

`complexity: medium` because the change coordinates the shared harness, both callers, sandbox scenario metadata,
stage/persona selection, and new page-expression checks across scripts and Go sandbox data without breaking existing
audit output. `risk: low` because the work is local offline tooling with no production path or stored data change, and
mistakes show up in the scripts' own output, tests, and the local audit run.

The change does not amend a high-level doc: `ARCHITECTURE.md` names the audit as the phone gate and that remains true,
no glossary term changes, and the README front door stays the same. The local development guide and phone UI concept
will describe the scenario catalog and new flags during design and docs work.

**Philosophy check:** this is developer tooling, so it adds no betting surface and nudges nobody. It supports the
phone-first promise by making every screen state easier to audit at phone widths, so clipped labels or hidden chances
are caught before someone sees them.
