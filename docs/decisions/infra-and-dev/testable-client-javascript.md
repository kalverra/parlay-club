---
id: adr-testable-client-javascript
title: Make the client script typed, testable, and modular
type: decision
summary: Convert the client script to typed feature modules compiled into the existing single cached asset, with executable tests and typecheck, lint, format, build, and test gates in mise, the git hooks, and CI.
area: infra-and-dev
touched:
    - .github/workflows
    - CONTRIBUTING.md
    - cmd/server
    - eslint.config.js
    - good-vibes.toml
    - internal/web
    - lefthook.yml
    - mise.toml
    - package-lock.json
    - package.json
    - scripts
    - tsconfig.client.json
    - tsconfig.json
    - web
    - web/client
    - web/client/core
    - web/client/features
    - web/client/features/charts
    - web/client/features/telemetry
    - web/static
related:
    - local-dev
closed: "2026-12-31"
builds_on:
    - adr-visual-review-any-state
---

# Make the client script typed, testable, and modular

## Context

The app's client script has grown into the main interaction layer. One file now holds about 7,340 lines, 275 top-level
functions, and 113 DOM or HTMX listener registrations. It owns modals and focus restore, live SSE state, term
explainers, universal search, push prompts, share and copy feedback, theme selection, pick-dock scroll and stake
previews, chart popovers, and form-error handling. Every screen loads it.

None of that behavior has an executable JavaScript test. Instead:

- The Go static-asset tests have 53 cases, and 33 of them read the client script as text and assert that selector
  strings or function names appear. Those tests catch a deleted symbol, but they do not run the logic or catch broken
  state transitions. The habit is wider than one file: `internal/web/static_test.go` reads `app.js` 34 times, and about
  a dozen more reads sit in nine other Go test files.
- The shared headless-Chrome harness is the only real JavaScript execution, and it only checks phone layout and
  screenshots. A class toggle bug in the live filter, a broken focus return from a modal, or a stale open-state restore
  after an HTMX swap still has to be found by hand.
- Recent work added more client behavior, not less: live filter persistence toggling classes in JavaScript, share dialog
  copying, term-tip drill stacks, search keyboard selection, push prompt state, and scroll restoration across swaps.
  Each new interaction adds another place a source-match test cannot see.
- A one-year immutable cache serves each static file under its own content hash, while every page loads one deferred
  script. Splitting files without solving that contract would risk stale modules or a flash of unversioned imports.
- Nothing in the repo builds, lints, or type-checks the client. There is no `package.json` and no lockfile, `mise.toml`
  pins no Node, and the phone scripts assume whatever Node 22 or newer is on the machine. `app.js` is committed and
  embedded as written, `docs/guides/local-dev.md` says "HTMX and `app.js` in `web/static/` are not built", the Docker
  build never installs Node, and neither `lefthook.yml` nor CI runs a JavaScript check. So the only gates on client code
  today are the Go source-string tests and the phone audit.

The cost is confidence and speed: refactoring the monolith is risky, behavior regressions escape to visual review, and
the test suite grows by asserting more source strings instead of exercising the interactions people use.

## Goals and non-goals

**Why now:** more of the app's behavior lives in JavaScript than before, and the fast Go suite tests its text rather
than its behavior. The next feature should not make the single file larger or harder to trust, and the language the file
is written in should catch the mistakes a person cannot see in 7,340 lines of untyped DOM code.

**Goals:**

- The client source becomes TypeScript feature modules with one thin bootstrap that wires page listeners and HTMX
  lifecycle events. Modules own one concern each: modal/sheet lifecycle, live updates and filtering, search, term
  explainers, push prompts, clipboard/share feedback, theme, and pick-dock or preview state. The source type-checks
  under `strict` with no `any` in module code, and nothing new reaches the browser.
- Modules never read each other's state. Anything two concerns need goes through the bootstrap or one typed shared-state
  module, so a broken seam is a compile error rather than a hidden global.
- The swap is incremental. One concern moves at a time, and every phase leaves the repo green with the shipped asset
  rebuilt and committed.
- Executable tests cover both pure helpers and the critical browser flows. Pure logic tests import modules directly and
  run fast under Node's built-in test runner. Browser behavior tests drive the real page and HTMX swaps through the
  shared headless-Chrome harness and the named phone states from `visual-review-any-state`, without adding a
  browser-automation dependency.
- Critical flows get behavior checks: live filter persistence and apply/remove, modal open/close with focus restore,
  search keyboard selection and active option state, term-tip drill and clamping, scroll/open-state preservation across
  swaps, share/copy feedback, theme application, and preview stake sync. Tests assert outcomes and DOM state, not source
  text.
- The shipped page still loads one content-hashed asset with no stale-cache risk and no extra runtime request fan-out.
  The existing page templates, service worker, and static asset cache contract keep working unchanged, and the compiled
  output is committed and embedded the way `app.js` is today, so the Docker build and deploy need no Node. A pinned
  bundler produces it and `go generate` rebuilds it, so the existing generated-file check catches drift between source
  and the committed asset.
- The toolchain is pinned and reproducible: a Node version, a package manager, and a committed lockfile in `mise.toml`,
  with mise tasks for typecheck, lint, format, unit test, and build. Nothing installs from a global or an unpinned
  range. `visual-review-any-state` lands that configuration for the review scripts; this change extends it to the client
  source instead of adding a second one.
- The same gates run everywhere a change can land. Pre-commit formats and lints client files and re-stages the rebuilt
  asset alongside the Go fixers, pre-push runs typecheck and unit tests, and CI installs the pinned toolchain, runs
  typecheck, lint, and unit tests, and fails when the committed asset drifts from source.
- Typecheck and unit tests together stay under ten seconds, so they can join the fast per-change gate beside the Go
  suite. Real-browser checks stay in the slower gate and run as a mise task, not in CI or the hooks.
- Source-grep tests shrink as behavior tests replace them. A Go test that pins a hook a template renders stays; a Go
  test that pins script internals goes only when an executable test covers the same contract.
- Behavior tests are never skipped to make a phase pass. When a test shows today's behavior is wrong, the phase records
  the bug and stops, the bug is fixed as separate direct work, and the test lands after that.

**Non-goals:**

- No switch to Bun, Deno, React, Svelte, or a client-side state framework. The server stays Go with HTMX and small typed
  vanilla modules.
- No UI framework, no client-side state library, and no runtime dependency in the shipped bundle: the browser still gets
  one script of plain DOM code.
- No new browser-test dependency such as Playwright, Puppeteer, Cypress, or jsdom unless a specific pure gap proves the
  existing Chrome harness cannot cover it. Real-browser checks stay preferable for HTMX, dialogs, and focus.
- No deletion of a Go source-string test unless an executable test covers the same contract, so template-to-script
  wiring never loses its check during the swap.
- No move of odds, grading, pricing, or other deterministic rules from Go into client code, and no client-side charting
  library.
- No user-facing behavior or visual redesign in this change. Bugs the new tests expose are fixed as separate direct
  work, not inside a swap phase.
- No headless Chrome in CI or the git hooks in this change, and no permanently skipped behavior test.
- No general visual-regression service or screenshot baseline store.

## Decision

Split the client script into typed feature modules with a thin bootstrap, compile them into the existing single cached
asset, test them with executable Node tests and focused real-browser checks, and run typecheck, lint, format, build, and
test gates from mise, the git hooks, and CI.

This change waits for `visual-review-any-state`. Its behavior checks need named group, stage, and persona states, and
both changes edit the same harness, so the catalog lands first and the harness is edited in one order.

### Before

```mermaid
flowchart LR
  PAGE["rendered page + HTMX swaps"] --> MONO["one client script<br/>7.3k lines, global state, 113 listeners"]
  MONO --> BROWSER["browser behavior exercised only by<br/>phone screenshots and manual clicks"]
  GO["Go web tests"] -->|"source-string assertions"| MONO
  AUDIT["phone audit"] -->|"layout + overflow only"| BROWSER
  TOOLS["mise · pre-commit · pre-push · CI"] -->|"no client check today"| MONO
```

### After

```mermaid
flowchart LR
  PAGE["rendered page + HTMX swaps"] --> BUNDLE["single content-hashed asset<br/>same cache and templates (kept)"]
  BUNDLE --> BROWSER["browser"]
  SRC["TypeScript feature modules +<br/>thin bootstrap (new)"] --> BUILD["pinned build in mise (new)"]
  BUILD --> BUNDLE
  GATES["mise tasks · pre-commit · pre-push · CI (new)"] -->|"typecheck · lint · format · unit tests"| SRC
  GATES -->|"rebuild and fail on drift"| BUILD
  TESTS["Node test runner (new)"] -->|"imports modules"| SRC
  TESTS -->|"drives real page"| HARNESS["shared headless-Chrome harness"]
  HARNESS --> BROWSER
  GO["Go web tests"] -->|"wiring contracts only"| BUNDLE
  AUDIT["phone audit"] -->|"layout checks"| BROWSER
```

This beats the obvious alternatives:

- **Switch to Bun.** Rejected for now: Bun would fold the package manager, bundler, and test runner into one pinned
  binary, but it does not typecheck or lint, and the phone scripts still need Node, so the repo would carry two
  runtimes. It is worth another look if the phone harness moves to Bun cleanly.
- **Stay on JavaScript and add JSDoc types.** Rejected: annotations over 275 untyped functions drift, and a no-emit
  check on JSDoc catches a fraction of what a compiler catches on the same code. The swap is the point, and doing it
  after the split would mean touching every module twice.
- **Add a UI framework or state library alongside the types.** Rejected: types need no framework, and the interactions
  stay small vanilla modules wired to HTMX.
- **Keep one file and add more source-string tests.** Rejected: those tests cannot catch broken state transitions, event
  ordering, or DOM updates after a swap.
- **Add jsdom or Playwright for browser tests.** Rejected as the default: jsdom does not exercise real dialog, focus, or
  HTMX behavior, and Playwright duplicates the existing CDP harness. Pure tests need no DOM, and the existing harness
  can drive real browser flows.
- **Serve unversioned ES modules or TypeScript straight to the browser.** Rejected: the one-year immutable static cache
  would let a stale module combination run after deploy; compiling to the existing single hashed asset preserves cache
  safety.
- **Lint and typecheck from a developer's global install.** Rejected: unpinned linters and formatters give different
  answers per machine, and CI cannot reproduce them. A pinned version and a committed lockfile make the gate one thing.
- **Run the client gates in CI only.** Rejected: type and lint errors found after push cost a round trip, and a
  committed build output that drifts from its source should never reach a push.
- **Move interaction state into server-rendered rules or a client framework.** Rejected: the interactions need immediate
  client feedback, but the deterministic domain rules stay in Go.

`complexity: high` because a worker must retype 275 functions and 113 listener registrations that share global state
across HTMX lifecycle boundaries, choose module seams with no written spec for today's behavior, and stand up a build,
test, and toolchain path that respects the embedded asset, the committed-output check, and the one-year cache.
`risk: high` because every screen's DOM behavior changes shape while executable coverage starts at zero. The compiler,
the committed-output drift check, unit tests, real-browser checks, the Go wiring tests, and the phone audit each catch a
slice, and none of them proves an interaction still works.

The change does not amend a high-level doc: the architecture still describes one Go server rendering pages with a small
client interaction layer, no glossary term changes, and the README front door stays the same. Local development,
contribution, and testing docs will describe the new toolchain, tasks, and gates during design and docs work, including
the line that says `app.js` ships as written.

**Philosophy check:** this is developer tooling and code organization, so it adds no betting surface and nudges nobody.
Keeping deterministic rules in Go preserves honest odds and grading, while typed, executable client tests help phone
interactions that show prices and chances stay reliable.

## Overview

### Before

```mermaid
flowchart LR
  PAGE["rendered page + HTMX swaps"] --> MONO["one hand-written script<br/>7.3k lines, global state, ~157 listeners"]
  MONO --> BROWSER["browser behavior checked only by<br/>phone screenshots and manual clicks"]
  GO["51 Go tests"] -->|"assert source strings"| MONO
  TOOLS["mise · git hooks · CI"] -->|"no client check at all"| MONO
```

### After

```mermaid
flowchart LR
  SRC["TypeScript modules under web/client<br/>core + features + thin bootstrap"] --> BUILD["pinned esbuild, run by go generate"]
  BUILD --> BUNDLE["one minified, committed web/static/app.js<br/>same name, hash, cache, and templates"]
  BUNDLE --> BROWSER["browser"]
  UNIT["node --test on type-stripped .ts<br/>216 unit tests"] -->|"imports modules directly"| SRC
  BEHAVIOR["headless-Chrome suite<br/>39 tests"] -->|"drives real swaps, dialogs, focus"| BROWSER
  GATES["mise · pre-commit · pre-push · CI"] -->|"typecheck · lint · format · unit · build drift"| SRC
  GO["Go tests"] -->|"template, CSS, and wiring contracts only"| BUNDLE
```

## Consequences

- **Easier:** Client behavior is now executable. 216 unit tests run in about 0.7s and 39 real-browser tests in about 13s,
  so a broken state transition, a lost focus restore, or a stale swap no longer waits for a person to click it. Typecheck
  plus unit tests together take about 1.7s and sit in the fast per-change gate.
- **Easier:** The compiler and ESLint enforce what the source-string tests could not: strict types with no `any`, no
  feature importing another feature, no Node globals in browser sources, and the telemetry privacy rules (no `fetch`,
  `setInterval`, user agent, cookies, local storage, query strings, page text, or identifiers) as scoped lint rules.
- **Easier:** Client gates run everywhere a change can land. Pre-commit formats, lints, and re-stages the rebuilt
  bundle, pre-push runs typecheck, lint, and unit tests, and CI fails when the committed bundle drifts from source.
- **Easier:** The shipped page did not change. One content-hashed `app.js`, the same template script tags, the same
  cache header, no new network request, and no Node in the Docker build.
- **Harder:** There are now two files for the client: the source under `web/client/` and the generated, committed
  `web/static/app.js`. A client edit needs `mise run client-build` or `go generate ./...`, and hot reload does not watch
  `web/client/`.
- **Harder:** The committed bundle is one minified line with no source map, so debugging in the browser means reading
  the build output. Build unminified locally when you need to step through it.
- **Harder:** The real-browser suite needs a sandbox boot and headless Chrome, so it stays out of CI and the hooks by
  design. A swap-order or focus regression is caught locally, not by the pipeline.
- **Harder:** Pure tests run against a small hand-rolled fake DOM (`core/fake-dom.ts`) rather than a real one. A new
  unit test that needs a selector shape the fake does not support has to extend it first.
- **Revisit:** Load order in `main.ts` is load-bearing. The document click handlers run as one ordered chain, and some
  feature inits must register in a fixed order. A new feature has to slot into that order deliberately rather than
  register its own listener.
- **Revisit:** The behavior suite has already flaked once on an HTMX settle race. It was fixed with an explicit wait,
  but the suite's timing assumptions are worth watching as it grows.

## Alternatives considered

- **Keep one file and add more source-string tests.** Rejected: source matching cannot see a broken state transition, an
  event-ordering change, or a DOM update after a swap, and 51 such tests had stopped paying for the file's size.
- **Stay on JavaScript with JSDoc types.** Rejected: annotations over 275 untyped functions drift, and a no-emit check
  catches a fraction of what a compiler catches on the same code.
- **Serve ES modules or TypeScript straight to the browser.** Rejected: the one-year immutable cache would let a stale
  module combination run after a deploy. One bundled, hashed asset keeps that safe.
- **Keep the Go source-string tests pointed at the bundle.** Rejected: esbuild drops ordinary comments, so any test that
  sliced the script by a comment breaks the moment a bundle exists, and minification breaks the rest. The tests read the
  TypeScript sources until their replacements landed, then were deleted.
- **Convert the whole script in one phase.** Rejected: every screen's behavior would move at once with zero executable
  coverage. One concern per phase kept the repo green and each review small.
- **Add jsdom, Playwright, or Puppeteer.** Rejected as the default: the existing CDP harness already drives the real
  browser, and only a real browser exercises dialogs, focus, and HTMX swaps.
- **Add a UI framework, a state library, or a runtime dependency.** Rejected: the interactions stay small vanilla
  modules wired to HTMX, and the bundle gains nothing at runtime.
- **Bun as the one pinned binary.** Rejected for now: it does not typecheck or lint, and the phone scripts still need
  Node, so the repo would carry two runtimes.
- **CI-only or global-install gates.** Rejected: type and lint errors found after push cost a round trip, and an
  unpinned linter gives a different answer per machine.
- **`@ts-nocheck`, `any`, or a permanently untyped remainder.** Rejected: the compiler is the point of the swap.
  `unknown` plus narrowing, or a typed wrapper at a boundary, covers the hard spots.

## Implementation notes

- **The design's module list was incomplete.** The run added shared modules the layout did not name: a typed client
  context, a shared confirmation pulse, a shared time formatter, the fake DOM, and the test-global helpers. Anything two
  concerns needed went to `core/` rather than into a second copy in a feature.
- **Module singletons had to become state factories.** Several feature modules first kept mutable module-level state,
  which unit tests could not drive. Chart, live, and telemetry state now comes from `create*State()` objects built
  inside `init*`, and unit tests exercise those.
- **Per-feature document click listeners were a mistake.** Splitting the old click handler into independent feature
  listeners changed ordering. The run restored one ordered dispatcher in `main.ts`; features export
  `handle*Click(target, event): boolean` handlers, and a `false` return means "handled, keep dispatching", not "nothing
  happened".
- **The Go source tests moved off the bundle earlier than planned.** Once `go generate` rebuilt `app.js` from esbuild,
  the per-turn Go tests could no longer read the script, so the retarget to TypeScript sources landed with the first
  bundle instead of the following task.
- **Each phase deleted only what a new test replaced.** Four tests that also pinned template or CSS contracts were split
  and renamed into plain Go template or CSS tests rather than deleted.
- **Behavior tests need explicit sandbox state.** Every test opens its own scenario, the shared morning slip is already at
  its leg limit so pick-cell tests use the solo draft slip, and tests leave sandbox state changed, so a later test cannot
  assume a baseline.
- **Headless Chrome has real limits.** Clipboard access needs the tab brought to front first, and programmatic focus of an
  SVG group does not emit `focusin`, so the Record Book chart test dispatches synthetic focus events while the unit test
  covers the same handlers.
- **The run added one dev-only route.** `POST /dev/sandbox/publish` re-publishes the current Sandbox topics without
  writing, so a live-state test can trigger a real SSE refetch on an open page. It is sandbox-only, needs a signed-in
  HTMX request, and answers 404 outside sandbox mode.
- **Someone touching the docs should know the scope was narrow.** Only the local-dev guide and `CONTRIBUTING.md` were
  updated. The guide's line budget rose from 390 to 410, and its stale claim that Air runs `go generate` before every
  build was corrected: Air only regenerates Tailwind CSS.

## Follow-ups

- **Update the living docs that still call `web/static/app.js` the client source.** `docs/reference/routes.md` (the
  client-timing route allowlist and beacon contract), `docs/reference/sandbox-replay.md`,
  `docs/concepts/live-updates.md`, `docs/concepts/slips.md`, and `docs/concepts/record-book.md` should name the module
  under `web/client/` that owns each behavior.
- **Teach Air about the client.** Add `web/client/**/*.ts` to `.air.toml`'s watched extensions, exclude the generated
  `web/static/app.js`, and rebuild the bundle in `pre_cmd`, so a client edit reloads like a template edit.
- **Make browser debugging of the bundle possible.** Add an optional unminified or source-mapped build task for local
  work while keeping the committed asset minified and deterministic.
- **Decide whether a slice of the behavior suite belongs in CI.** Measure flake rate over a few weeks, then propose the
  smallest stable subset (for example the modal focus and live-filter flows) as a nightly or merge-queue job.
- **Watch the fake DOM's growth.** If pure tests keep adding selector and layout support to `core/fake-dom.ts`, propose a
  narrow jsdom dependency for the specific gap rather than growing the fake further.
