# Close-out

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
