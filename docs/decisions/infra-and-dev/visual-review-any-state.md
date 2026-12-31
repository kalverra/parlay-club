---
id: adr-visual-review-any-state
title: Make phone visual review work for any screen and state
type: decision
summary: Make named sandbox scenarios, group/stage/persona selection, full-page capture, and generic layout and contrast checks shared so phone review and the audit reach any screen state, in linted, tested TypeScript.
area: infra-and-dev
touched:
    - .dockerignore
    - .github/workflows
    - .gitignore
    - .golangci.yaml
    - .prettierrc.json
    - CONTRIBUTING.md
    - cmd/server
    - eslint.config.js
    - good-vibes.toml
    - internal/sandbox
    - lefthook.yml
    - mise.toml
    - package-lock.json
    - package.json
    - scripts
    - tsconfig.json
    - tsconfig.scripts.json
    - web/templates
related:
    - local-dev
    - phone-ui
    - routes
    - sandbox-replay
closed: "2026-12-31"
---

# Make phone visual review work for any screen and state

## Context

The visual review harness shipped today gives one command a PNG and layout numbers for one phone screen, and it made the
hardest research layout reachable by name. A full review of the slip views and then a wider sweep of the common screens
showed that the tooling still only handles a narrow slice of the app's states:

- **Named scenarios cover one corner.** Only two fixtures exist, both research pages. Reviewing an open shared slip, a
  live slip, a settled win, or a settled loss means finding row IDs by hand from a seed or a week page.
- **Discovery is incidental and can point at the wrong state.** The audit finds its slip route from the first
  `/slips/<id>` link on `/groups/1/week`, which is the empty `Main Sunday Slip` in the morning sandbox. It never sees
  the populated shared slip, the settled weeks, or anything live.
- **Group scope is invisible to scenarios.** The same route changes shape by the active group and membership: solo `Me`
  versus the shared `Sunday Sandbox` group changes the week cards, whether new-slip offers Co-Op/Versus mode choices,
  what Record Book and Recap show, and Pick-Em headings. A path-only scenario cannot say which state it opened; the
  sweep had to follow a group-record redirect to set the active group cookie and still mixed solo and shared screenshots
  across runs.
- **Stages and personas require manual plumbing.** `phone-review` always starts a fresh sandbox at `morning`, and
  `--reuse` refuses any other stage. Reviewing a live slip meant POSTing `/dev/sandbox/stage` by hand with an
  `HX-Request` header for CSRF, then writing a one-off script against `phone-harness.mjs` because `phone-review`
  rejected the running server. Any screen that differs by stage, persona, or signed-out state has the same friction.
- **Long pages are awkward.** There is no full-page capture. Reviewing a long slip meant guessing scroll offsets with
  repeated `--act scroll:<y>` runs, and the JSON does not include the page height, so scrolling past the bottom silently
  repeats the last viewport. Sticky bottom docks and the tab bar also sit over content in viewport shots.
- **Checks stop at root overflow and card children.** On every settled slip at phone widths, the header rendered the
  title as a vertical column of letters (about 6px wide at 412px, zero width at 360px) and clipped the outcome stamp and
  “New slip” link at the card edge while the JSON reported `overflow: 0`. On the wider sweep, the 96-check audit passed
  while the solo week page squeezed the recurring-schedule description into a one-word column whenever two actions
  shared its row, dark-page links using surface ink colors (“Custom / recurring”, “Invite friends →”) nearly vanished
  against the page background, and Profile said “1 people”. An exploratory clipping scan also flooded on `sr-only` hints
  and intentional ellipsis, so it could not separate real clipping from accessible text and deliberate truncation.
- **The tooling itself is untyped and untested.** The harness, the audit, and the review command are 1,685 lines of
  plain JavaScript across three files. Nothing type-checks them, lints them, or unit tests them; the only executable
  test in `scripts/` belongs to a Python script. Measurement results, DevTools messages, and the sandbox info JSON are
  untyped shapes, so a renamed field or a wrong measurement key is caught by a fourteen-second browser run or not at
  all. Node is unpinned too: the scripts assume whatever Node 22 or newer is on the machine. The new rules and the
  catalog contract will be written in exactly those seams.

The cost is trust and time: the gate can pass while visibly broken phone layouts sit in the sandbox, and every new
screen state needs another round of bespoke browser work instead of one command.

Three of the findings above are already fixed in the working tree: the week-page squeeze, the dark-page link colors, and
"1 people". The settled-slip header squeeze is still open. The tooling is what keeps them from coming back.

## Goals and non-goals

**Why now:** screen states are multiplying across slips, research, Record Book, groups, and sandbox stages. Each one
needs a phone check, and the settled-header bug and the wider-sweep squeeze and contrast problems all slipped past both
the audit and the review metrics. This change also writes the rules and the catalog contract, so the toolchain that
type-checks them has to land with them rather than after.

**Goals:**

- Any sandbox group, stage, and persona can be selected in a review, fresh or reused, without hand-posting stage
  changes, editing group cookies, writing custom scripts, or guessing which state a screenshot shows. The output always
  names the group, stage, persona, and scenario it opened.
- The sandbox publishes a curated catalog of named review scenarios for every meaningful phone state, not just research:
  solo and shared groups, populated open, live, settled win, settled loss, empty, signed-out, and whatever high-value
  state another screen adds. Each scenario declares its route, group, stage, persona, optional actions, and provenance
  in one place shared by the review command and the audit. The first catalog names a fixed set of states, each reachable
  with today's four stages and four personas; a state the sandbox cannot reach yet is out of scope until a change adds
  it.
- A review can capture the whole page in one PNG and print the page height while keeping the current viewport, scroll,
  and clip options; fixed or sticky chrome does not silently cover the captured content. Arbitrary route review remains
  available for exploration beyond the catalog.
- Measurements and the audit catch layout failures wherever they occur, not only root overflow and card children: a
  primary identity or page heading squeezed into a one-character column, an action group or badge clipping its card, a
  textual row whose actions squeeze a description to one word per line, or visible text with too little contrast against
  its rendered page or card background. Contrast is measured against the effective opaque background behind the text;
  text over an image or a gradient is reported as unmeasured, not failed.
- Generic measurements ignore `sr-only` text and intentional ellipsis so reported clipping is real visual clipping. The
  audit visits the scenario catalog at the phone viewports and themes, so a new meaningful state enters the gate by
  being added as a scenario rather than by editing fixed route discovery.
- Every finding names the element, the measured numbers, and the rule that fired, and a finding can be suppressed only
  with a written reason, so the gate stays trusted instead of ignored.
- Adding a new screen state for review is data in the scenario catalog, not new browser automation code.
- The audit stays green and bounded. A known-open finding the new checks surface is either fixed first or recorded as a
  named allowance with a reason, no existing check is weakened, and the whole audit still finishes in under a minute.
- The review tooling is TypeScript. The harness, the audit, the review command, and the new rules type-check under
  `strict`, are linted and formatted, and carry unit tests. In-page collectors stay strings, but every value they return
  passes a typed guard before a rule reads it, and the sandbox info JSON has one TypeScript shape the catalog matches.
- One pinned toolchain serves the scripts: a Node version, a package manager, a committed lockfile, a no-emit typecheck,
  ESLint with typescript-eslint, and Prettier, wired into mise, the git hooks, the fast per-change gate, and CI. It is
  scoped to `scripts/` here, and `testable-client-javascript` extends the same configuration to the client source
  instead of standing up its own.

**Non-goals:**

- No production template, handler, CSS, or user-facing copy change in this change, except three targeted template edits
  needed by the new layout rules: `layout.html` adds a `title` to the group switcher name and `partials.html` adds a
  `title` to a live play-row text span so existing intentional ellipsis truncation is excluded rather than allowed, and
  `signals.html` keeps the signal note to one line with a non-shrinking tip and titled truncating caveat so the
  unchanged first-row threshold passes. The visual fixes themselves are separate direct work.
- No exhaustive route × group × stage × persona matrix in the audit. The catalog names the states worth covering at
  phone widths and themes, and a reviewer can still open any route or scenario ad hoc.
- No new browser dependency, screenshot diffing service, baseline image store, Storybook-style gallery, or browser farm.
- No conversion of the Python helper scripts, no bundling or transpiling the review scripts, no runtime type loader, and
  no Bun. Node strips types itself, so the phone gate keeps running even when a type is wrong.
- No new runtime dependency for the review scripts: they keep Node built-ins and the same Chrome binary.
- No new sandbox stage, persona, or replayed provider response, and no paid provider calls or captured production data.
- No change to the viewports, themes, thresholds, or pass/fail wording of the checks that already exist, and no
  weakening of an existing check. The audit still covers every screen it covers today; a named scenario may replace
  route discovery for one of those screens.
- No automatic grammar or pluralization checker; copy bugs such as “1 people” stay Go tests and human review notes.
- No attempt to automate copy judgments such as duplicate “Research” controls or ambiguous labels; those stay human
  review notes unless a later change finds a geometric rule for them.

## Decision

Make named sandbox scenarios the single source of phone review states, and give the shared harness group, stage, and
persona selection, full-page capture, and generic squeeze, clipping, and contrast measurements so both review and audit
work for any screen and state. The same change moves the review tooling to TypeScript under one pinned toolchain, which
the client-script change extends rather than duplicating.

### Before

```mermaid
flowchart LR
  DEV["person or agent<br/>reviewing one phone screen"]
  REVIEW["phone-review<br/>two named research fixtures<br/>morning only"]
  ADHOC["one-off script against<br/>the harness"]
  AUDIT["phone-audit<br/>fixed route discovery"]
  EMPTY["first incidental link<br/>e.g. empty slip"]
  REPORT["root overflow + card checks only<br/>squeeze, contrast, hidden clipping pass"]
  DEV -->|"fixture"| REVIEW
  DEV -->|"group, stage, or persona state:<br/>manual cookie + stage POST"| ADHOC
  REVIEW --> REPORT
  ADHOC --> REPORT
  AUDIT --> EMPTY --> REPORT
```

### After

```mermaid
flowchart LR
  CATALOG["sandbox scenario catalog (new)<br/>route · group · stage · persona · actions · provenance"]
  HARNESS["phone harness in TypeScript (changed)<br/>state selection · full page<br/>squeeze · clip · contrast"]
  REVIEW["phone-review (changed)<br/>scenario or route · group · stage · persona · full page"]
  AUDIT["phone-audit (changed)<br/>walks named scenarios"]
  TOOLS["pinned toolchain (new)<br/>typecheck · lint · format · unit tests"]
  PNG["PNG + page height +<br/>squeeze, clipping, contrast measurements"]
  GATE["existing checks +<br/>generic layout and contrast checks"]
  CATALOG --> REVIEW
  CATALOG --> AUDIT
  REVIEW --> HARNESS
  AUDIT --> HARNESS
  TOOLS --> HARNESS
  HARNESS --> PNG
  HARNESS --> GATE
```

This beats the obvious alternatives:

- **Add named fixtures only for slips.** Rejected: it fixes one review and leaves every other screen state doing the
  same bespoke work; scenarios should be a general catalog that slips happen to populate first.
- **Key scenarios by route only.** Rejected: the same path renders different week, Record Book, Recap, Pick-Em, and
  new-slip shapes by active group and membership, so path-only scenarios mix states silently.
- **Keep writing one-off scripts for non-morning or solo/shared states.** Rejected: that is exactly the repeated
  plumbing the previous harness decision tried to remove, and it makes each review start from zero.
- **Run every route across every group, stage, and persona in the audit.** Rejected: the matrix grows without bound and
  produces noisy, slow runs; a curated scenario catalog captures the states that reveal each screen's real layout.
- **Only expose selection in the review command.** Rejected: then the audit still cannot visit live, settled, or solo
  and shared states, and the gate keeps passing broken rows and headers.
- **Only check root overflow and card children.** Rejected: squeezed page rows, dark-on-dark page links, and hidden
  clipping still pass; checks have to inspect general row geometry and rendered text contrast.
- **Add screenshot diffing baselines.** Rejected: it adds a dependency and noisy baselines without explaining what
  broke; measured widths, heights, squeeze rules, and contrast ratios catch these classes directly.
- **Capture from a prod clone instead of the sandbox.** Rejected: prod clones are not always present, carry real
  captured rows, and do not share the sandbox scenario contract used by the review command.
- **Keep the review scripts in JavaScript with JSDoc types.** Rejected: the untyped seams are exactly where this change
  adds rules and a catalog contract, and JSDoc does not check a measurement shape or a DevTools message.
- **Convert the scripts later, inside the client-script change.** Rejected: that change waits on this one, and this one
  authors the code that most needs types.
- **Run the scripts through a type loader or a bundler.** Rejected: Node strips types itself, so a loader adds a
  dependency and a new failure mode to the phone gate for nothing.

`complexity: medium` because the change coordinates the shared harness, both callers, sandbox scenario metadata,
group/stage/persona selection, full-page capture around sticky chrome, new geometry and contrast checks, and a new
toolchain with its gates, across scripts and Go sandbox data without breaking existing audit output. `risk: medium`
because the audit is the phone gate for every change: new geometry and contrast rules run against real DOM with no
executable tests of their own, and a wrong rule either passes a broken screen or floods the gate. Every rule becomes a
pure function with a unit test, the new checks land only after the catalog runs clean, and the conversion keeps the
audit's report identical on the same commit, so a tooling mistake cannot hide behind a layout change.

This change lands before `testable-client-javascript`, which waits on it for named states, for a harness both changes
would otherwise edit twice, and for the pinned toolchain it extends to the client source.

The change does not amend a high-level doc: `ARCHITECTURE.md` names the audit as the phone gate and that remains true,
no glossary term changes, and the README front door stays the same. The local development guide, the contributing
guide's command table, and the phone UI concept will describe the scenario catalog, the new flags, and the toolchain
during design and docs work.

**Philosophy check:** this is developer tooling, so it adds no betting surface and nudges nobody. It supports the
phone-first promise by making every screen state easier to audit at phone widths, so clipped labels, unreadable links,
or hidden chances are caught before someone sees them.

## Overview

Named sandbox scenarios are now the single source of phone review states. The sandbox publishes the catalog from
`GET /dev/sandbox/info`, the shared TypeScript harness selects any stage, persona, and group and captures whole pages, a
pure rule module judges squeeze, clipping, and contrast, and the audit walks the catalog. The review scripts also moved
to one pinned TypeScript toolchain.

### Before

```mermaid
flowchart LR
  DEV["person or agent reviewing one phone screen"]
  REVIEW["phone-review<br/>two research fixtures, morning only"]
  ADHOC["one-off script against the harness"]
  AUDIT["phone-audit<br/>regex route discovery"]
  EMPTY["first incidental link, e.g. empty slip"]
  REPORT["root overflow and card checks only"]
  DEV -->|"fixture"| REVIEW
  DEV -->|"group, stage, or persona state:<br/>manual cookie and stage POST"| ADHOC
  REVIEW --> REPORT
  ADHOC --> REPORT
  AUDIT --> EMPTY --> REPORT
```

### After

```mermaid
flowchart LR
  CATALOG["sandbox scenario catalog<br/>27 states: route, group, stage, persona, blocks, provenance"]
  HARNESS["phone harness in TypeScript<br/>state selection, full-page capture, layout measurement"]
  RULES["pure layout rules<br/>squeeze, clipping, contrast, allowances"]
  REVIEW["phone-review<br/>scenario or route, group, stage, persona, full page"]
  AUDIT["phone-audit<br/>walks catalog by stage, persona, group"]
  TOOLS["pinned toolchain<br/>Node 24, typecheck, lint, format, unit tests"]
  GATE["existing checks plus layout rules<br/>named allowances with reasons"]
  CATALOG --> REVIEW
  CATALOG --> AUDIT
  REVIEW --> HARNESS
  AUDIT --> HARNESS
  TOOLS --> HARNESS
  HARNESS --> RULES --> GATE
```

## Consequences

- **Easier:** Any sandbox group, stage, or persona can be opened with `phone-review --scenario`, or overridden with
  `--stage`, `--persona`, and `--group` on a route review, and both commands now name the scenario, stage, persona,
  group, and group id they opened.
- **Easier:** Adding a reviewable phone state is a catalog entry in `internal/sandbox/review.go` with data-driven path
  resolution, not new browser automation code; the audit covers it automatically.
- **Easier:** The audit and review share one sandbox-info reader and one state selector, and both now include the
  `layout` block by default, so exploratory reviews report the same squeeze, clip, and contrast facts as catalog checks.
- **Easier:** The review scripts are strict TypeScript with unit tests, type-aware lint, Prettier, and a pinned Node 24
  toolchain wired into mise, hooks, fast checks, and CI; a renamed measurement field or info field fails a named guard
  instead of silently becoming `undefined`.
- **Harder:** The phone gate depends on a 93-entry allowance baseline, mostly existing theme contrast debt (91 entries)
  plus two readonly invite-input scroll entries; new findings on an allowed scenario, rule, and selector are masked
  until those allowances are retired.
- **Harder:** Filtered audit runs (`--stage`, `--scenarios`) report allowances outside the selection as not checked
  rather than green, and the default audit only covers `paper-turf` and `almanac`.
- **Revisit:** The theme contrast debt and the two invite-input allowances should be fixed and retired as the palette is
  worked through, ideally with an `--all-themes` baseline so the other three themes are gated too.

## Alternatives considered

- **Named fixtures only for slips:** rejected because it fixes one review and leaves every other screen state doing
  bespoke work; the catalog is general and slips populate it first.
- **Keying scenarios by route only:** rejected because the same path renders different week, Record Book, Recap,
  Pick-Em, and new-slip shapes by active group and membership, so path-only scenarios mix states silently.
- **One stage rebuild per scenario:** rejected because rebuilding the morning baseline per scenario multiplies the
  slowest step; the audit groups by stage, then persona, then group so each stage rebuilds once.
- **Running every route across every stage, persona, and group:** rejected because the matrix grows without bound; a
  curated catalog names the states worth covering.
- **Judging layout inside the page expression or sampling pixels for contrast:** rejected because in-page logic cannot
  be unit tested and pixel sampling cannot name the failing element; the page collects facts and Node runs pure, tested
  rules over computed colors and composited backgrounds.
- **Root overflow and card-child checks only:** rejected because squeezed rows, dark-on-dark links, and hidden clipping
  passed; general row geometry and rendered-text contrast catch those classes directly.
- **An allowance list without reasons or staleness checks, or screenshot diff baselines:** rejected because a silent
  allowlist lets a gate rot and pixel diffs add a dependency without explaining what broke.
- **Adding a third-party contrast, geometry, or browser-automation dependency:** rejected because the harness already
  speaks DevTools with Node built-ins.
- **Keeping JavaScript with JSDoc, converting later, or using a loader/bundler/Bun:** rejected because the untyped seams
  are where the rules and catalog contract live, Node 24 strips types itself with zero runtime dependencies, and the
  phone gate must keep running without an install step.
- **A scenario file with hand-written row IDs:** rejected because stage rebuilds rename IDs, so paths resolve from the
  sandbox seed and store instead.

## Implementation notes

- The catalog grew to 27 scenarios after the base branch added the pick tray and grading guide; those two routes now
  resolve as catalog entries rather than through the old regex audit, and the obsolete `.mjs` audit was removed. A
  failing catalog target answers 500 and names the scenario, so drift cannot shrink coverage quietly.
- The design's squeeze clause for very narrow client widths fired on all 120 first-run squeezed findings, every one a
  compact numeric token (`6%`, `$0`, `-6`, `#1`); that clause now requires a letter while the narrow-column and
  multi-line checks are unchanged. `wordCount` is measured before the 120-character text sample cap so long ordinary
  paragraphs do not fire.
- The shared `signals` page actually failed the unchanged first-row threshold under the new catalog (132.5px, 133.5px in
  Almanac). The fix kept the threshold and made the note one line with a non-shrinking tip and a titled truncating
  caveat, bringing the first row to 118.75px.
- Existing intentional ellipsis truncations on the group switcher, live play rows, and signals reason lacked `title`
  attributes; those were added so the rule's intentional-truncation exclusion applies instead of recording allowances.
  Two readonly invite URL inputs remain clipped boxes with named allowances because browser single-line input scrolling
  is not an ellipsis.
- `--full-page` and `--clip` are refused together, and full-page capture only neutralizes fixed/sticky positioning for
  that one capture; ordinary viewport and clip captures are unchanged.
- `personas[].groups` and `active` come from the info route with a default flag, so `selectState` and `routeStateTarget`
  read data instead of inferring state; a route review with `--persona` and no `--group` derives that persona's declared
  group and fails with a flag hint when the choice is ambiguous. Group selection therefore requires the persona/group
  pair to appear in at least one catalog scenario.
- Reading the info route creates the current shared slip's share token on first catalog resolution.
- `GET /dev/sandbox/info` now requires a signed-in session and includes `scenarios` and `active`; an older sandbox or
  test stub missing those fields fails the TypeScript guard loudly. The full catalog audit runs 150 checks in about 20
  seconds against the default themes and is green with 93 allowances.
- TypeScript is pinned to 5.9.3 because `typescript-eslint@8.79.0` does not yet accept TypeScript 6/7; bump both
  together.

## Follow-ups

- Fix the long-paragraph squeeze test fixture in `scripts/phone-rules.test.ts` around line 227: it passes the full
  250-character string as `text`, and `makeText` derives `wordCount` from that same full string, so reverting
  `isSqueezed` to count words from `text.text` still passes. Give the fixture the shape the collector produces,
  `text: longParagraph.slice(0, 120)` with `wordCount: 45`, and keep asserting it is not squeezed so the case fails if
  the rule recounts the sample.
- Retire the 91 theme contrast allowances and two readonly invite-input `clipped` allowances in
  `scripts/phone-allow.json` by fixing the underlying palette and input presentation, then run
  `phone-audit --all-themes` and add its baseline so all five themes are gated.
