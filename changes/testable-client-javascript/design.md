# Design: Make the client script typed, testable, and modular

## Key decisions

**Approach:** Convert `web/static/app.js` into TypeScript modules under `web/client/`, bundled by a pinned esbuild into
the same committed `web/static/app.js`, so the page, the cache, and the service worker do not change. Modules never read
each other's state; a small typed core owns the DOM helpers, the HTMX lifecycle, modal focus, toast, typed storage, and
telemetry. Each concern moves out of a transitional `legacy.ts` one phase at a time, with its executable tests, and each
phase deletes the Go source-string tests that the new tests replace. Go tests read the TypeScript source until those
replacements land, and the bundle stays unminified until the last phase. Unit tests run under `node --test` on Node's
own type stripping; browser behavior tests drive the shared phone harness and the scenario catalog from
`visual-review-any-state`. Typecheck, lint, format, unit tests, and build drift run as mise tasks, in the git hooks, and
in CI; headless Chrome stays out of CI and the hooks. The pinned toolchain itself lands with `visual-review-any-state`,
which stands up the root `package.json`, lockfile, Node pin, ESLint, and Prettier for `scripts/`; this change adds the
client project, the client lint overrides, and the client tasks and gates on top of that configuration rather than
creating a second one.

**Ruled out:**

- **Bun.** It would fold the package manager, bundler, and test runner into one binary, but it does not typecheck or
  lint, and the phone scripts still need Node, so the repo would carry two runtimes. Worth another look if the phone
  harness moves to Bun cleanly.
- **JSDoc over JavaScript.** Annotations over 275 untyped functions drift, and a no-emit check on JSDoc catches a
  fraction of what a compiler catches on the same code.
- **Serving modules or TypeScript to the browser.** The one-year immutable cache would let a stale module combination
  run after deploy. One bundled, content-hashed asset keeps that safe.
- **Keeping the Go source-string tests pointed at the bundle.** esbuild drops ordinary comments, so every test that
  slices the script by a comment breaks the moment a bundle exists, and minification breaks the rest.
- **`// @ts-nocheck`, `any`, or a permanently untyped remainder.** The point of the swap is the compiler. `unknown` plus
  narrowing, or a typed wrapper at a boundary, is the answer to a hard spot.
- **Converting the whole file in one phase.** Every screen's behavior would move at once with no executable coverage.
  One concern per phase keeps the repo green and the review small.
- **A UI framework, a state library, or a runtime dependency in the bundle.** The browser still gets one script of plain
  DOM code.
- **jsdom, Playwright, or Puppeteer.** The harness already speaks the DevTools protocol with Node built-ins, and only a
  real browser exercises dialogs, focus, and HTMX swaps.
- **Minifying now.** The bundle stays readable while source-string tests still exist; minification is the last phase.
- **Forking the toolchain.** A second `package.json` or a second linter under `web/` would drift from the one
  `visual-review-any-state` lands. One root config, two TypeScript projects.

**Touches:** new `web/client/**`, `web/static/app.js` (now generated), `web/embed.go` (a generate directive), new
`package.json`, `package-lock.json`, `tsconfig.json`, `eslint.config.js`, and Prettier config at the repo root,
`.gitignore`, `.dockerignore`, `mise.toml`, `lefthook.yml`, `.github/workflows/ci.yml`, `good-vibes.toml`,
`internal/web/*_test.go` and `web/embed_test.go`, `scripts/phone-harness.mjs` (behavior helpers), new
`scripts/client-behavior.test.mjs`, `cmd/server/sandbox.go` (a publish route for live tests),
`docs/guides/local-dev.md`, and `CONTRIBUTING.md`.

**Must not change:** `web/templates/layout.html`'s two script tags; the `/static/app.js` name and `AssetURL` hashing;
the one-year immutable cache; `web/sw.js`, which has no fetch handler and no cache; any user-visible behavior; the rule
that odds, grading, and pricing stay in Go; the intent of every Go test that pins a hook a template renders;
`go test -short ./...` and `mise run phone-audit` staying green at every phase; and no new runtime dependency in the
bundle.

**Done when:** `web/client/**` type-checks under `strict` with no `any`, `legacy.ts` is gone, and the bundle is
minified; every critical flow has an executable test that asserts DOM state; the Go tests that read client source are
gone, each replaced by a named template test, lint rule, unit test, or behavior test; typecheck and unit tests together
run in under ten seconds and are in the per-change gate; pre-commit, pre-push, and CI all run the client gates and CI
fails on a committed bundle that drifts from source; no headless Chrome runs in CI or the hooks; the phone audit and the
behavior suite pass on the final commit; and the page still loads one hashed asset with no new network request.

## Context

### The script today

`web/static/app.js` is 7,340 lines and 228,756 bytes: one classic deferred script, no `import`, no `export`, no IIFE,
and no `'use strict'`. It runs at load time. Module-scope `document.getElementById` calls capture dialogs and roots
(`app.js:2274`, `2478`, `2501`, `2520`, `2544`, `2816`, `3608`, `3703`), `openLive()` runs at load (`3612`), and three
`readyState` branches (`1415`, `1940`, `6758`) split first-load work. A comment at `1405` records that declaration order
is load-bearing.

It registers 157 `addEventListener` calls: 87 on `document`, 30 on `document.body`, 14 on `window`, and 26 on elements.
By name there are 47 HTMX hooks: `htmx:afterSwap` 10, `htmx:beforeRequest` 8, `htmx:beforeSwap` 6, `htmx:afterRequest`
6, `htmx:timeout` 3, `htmx:sendError` 3, `htmx:responseError` 3, `htmx:oobAfterSwap` 2, `htmx:configRequest` 2,
`htmx:afterSettle` 2, `htmx:pushedIntoHistory` 1, `htmx:beforeOnLoad` 1. There is no `htmx.on`, no `MutationObserver`,
one `EventSource` (`3512`), and one `ResizeObserver` (`1373`).

Concern areas, by approximate range:

| Range | Concern |
| --- | --- |
| 1–60 | Time formatting and `swappedRoot` |
| 62–141 | Pick slate and detail scroll and open-state preservation |
| 143–268 | `/live` panel state across swaps |
| 270–350 | Live value flashes |
| 352–577 | Modal sheet lifecycle and focus restore |
| 579–661 | Central HTMX swap bootstrap |
| 663–1306 | Term explainers |
| 1308–1442 | Strip overflow, dock reserve, feedback state, bootstrap, service worker |
| 1444–1948 | Push notifications |
| 1951–2077 | Image fallback, clipboard, invite copy, nudge share |
| 2078–2271 | Theme |
| 2272–2909 | Leg reasoning sheet, swap sheet, tray sheet, bet-add, search, wager, tag explain, grade drawer |
| 2910–3326 | Share sheet, form errors, failed taps, Record Book lazy sections, toast |
| 3327–3699 | Live SSE, refresh-on-visible, html2canvas loader |
| 3701–3943 | Sandbox drawer, phone toggles, slip creation form |
| 3944–4351 | Stake preview, play-marker popovers |
| 4352–4826 | Optimistic picks, interaction feedback |
| 4827–5881 | Slip chart overlays and scrub, Record chart inspector, research charts |
| 5882–6508 | Navigation trail, bankroll previews |
| 6510–6762 | Engagement tracking |
| 6764–7340 | Client timing, boost prefill, tray auto-open |

### Where concerns reach into each other

- Three central handlers do most of the cross-talk. `htmx:beforeSwap` (`579`) calls scroll, pick-detail, live panel, and
  live-flash snapshot code and rewrites `shouldSwap` for the tray's 422. `htmx:afterSwap` (`597`) calls sixteen
  functions across nine concerns and opens or closes sheets by target id. `htmx:oobAfterSwap` (`650`) repeats six of
  them.
- A second, unrelated `htmx:beforeSwap` at `4586` rewrites `event.detail.target` for every detached target with an id.
  It is a global side effect on other concerns' swaps.
- Shared helpers: `swappedRoot` (declared in the time section, `48`) is called by terms, search, feedback, dock pulse,
  bankroll, and time. `escapeAttrValue` (chart section, `4831`) is used by the modal fallback-selector builder, which
  also has its own second escaper (`359`). `showToast` (`3303`) is called by push, search, and failed taps.
  `openModalSheet`/`closeModalSheet` have eleven callers. `formForEvent` (`3091`) is called by optimistic picks.
- Shared state: `userRequestTriggers` (`3119`) feeds failed taps, interaction feedback, and client timing.
  `pendingOptimisticPicks` (`4356`) is read by feedback. `lastDockPickedCount` (`1411`) belongs to feedback but moves
  the dock pulse. `activeSlipChartOverlays` (`4829`) is read by scrub and restore code.
- A name collision: `liveURL` is SSE state (`3334`) and a local in search (`2665`, `2732`).

### What resists a mechanical conversion

- 74 `dataset` accesses, including computed keys such as `form.dataset[`weeksLeft${bankrollPeriodTitle(period)}`]`
  (`6317`).
- Untyped payloads: the term registry `response.json()` (`676`) indexed dynamically (`841`, `878`), SSE frames parsed
  with `JSON.parse` (`3517`), four `sessionStorage` JSON blobs (`4942`, `5917`, `7097`, `7235`), and every
  `event.detail` read on an HTMX hook.
- String-built selectors: an attribute name taken from the DOM (`4408`), five selectors built through `escapeAttrValue`
  (`4866`–`5179`), and a fallback selector inside a `try`/`catch` that swallows parse errors (`435`).
- Global shims: `window.htmx` guards next to bare `htmx.trigger`/`htmx.ajax`, `window.html2canvas` loaded by injecting a
  `<script>` (`3682`), `navigator.serviceWorker`, `navigator.clipboard`, `navigator.share`, `navigator.sendBeacon`,
  `navigator.standalone`, `showPopover`/`hidePopover`, and `CSS.escape`.
- Mixed aliases: bare `sessionStorage` and `window.sessionStorage` for the same object.
- `innerHTML` from registry-provided HTML (`871`, `877`, `887`, `1059`).
- Vendor class strings duplicated in JS (`274`, `3310`, `3945`).

### How the asset ships today

`web/embed.go` embeds `web/static` and runs two `//go:generate` directives: Tailwind into `static/app.css` and the icon
generator. `web/static/app.css` is generated, minified, and committed; CI runs `go generate ./...` and fails on any
diff. `web/templates/layout.html` loads HTMX then `app.js`, both deferred, through `asset` (content hash in the query).
The service worker has no fetch handler and no cache. The Docker build copies `web/` and runs `go build`; it installs no
Node. `docs/guides/local-dev.md` says "HTMX and `app.js` in `web/static/` are not built. They ship as written."

### The Go tests that read the script

`internal/web/static_test.go` reads `web/static/app.js` 33 times directly (40 per run through the `clientTimingSection`
helper). Nine other test files read it too: `engagement_static_test.go` (2), `layout_test.go` (2),
`client_timing_unit_test.go`, `theme_unit_test.go`, `navigation_test.go`, `record_test.go`, `slip_modes_test.go`, and
`pick_boost_test.go` (1 each). `web/embed_test.go` only asserts the file is non-empty.

The assertions fall into four shapes:

| Shape | Examples | Replacement |
| --- | --- | --- |
| Hook a template renders | `data-share-*` ids, `[data-keep-scroll]`, `section[data-live-mode]`, `data-modal-focus` | A Go template test plus a behavior test that uses the hook |
| Script internals | Function names, JS-only constants, exact source lines, `.showModal()` count of one | A unit or behavior test that asserts the outcome |
| Wiring and order | Slices between `htmx:afterSwap` and `htmx:oobAfterSwap`, snapshot-before-restore spans, strip-before-clamp order | A behavior test across a real swap |
| Policy | Telemetry must not read `document.cookie` or `userAgent`; no `fetch` or `setInterval` in the beacon; canonical route labels; text-size floor | An ESLint rule scoped to the telemetry module, plus a beacon-payload assertion |

Three helpers slice the script by comment (`// Client timing telemetry.`, `// Engagement tracking.`,
`// Inline term explainers`), and `slip_modes_test.go` slices between two exact source lines. `TestMinimumTextSizeFloor`
scans the script text for Tailwind sizes under 11px.

### The sandbox for behavior tests

`GET /slips/{id}/events` and `GET /live/events` stream in every sandbox stage. The hub publishes `week:{id}` and
`slip:{id}` after a rebuild or stage change, and slip rules publish on change. Sandbox mode adds no 25-second tick, and
a graded slip's event stream answers `event: bye` at once, which makes `early-loss`, `all-clear`, and `sunday-complete`
a deterministic teardown case. A stage change recreates people and reissues cookies, so it cannot be used as a publish
trigger for an open page; `POST /dev/sandbox/publish` does that instead.

## Approach

### Toolchain

| Tool | Pin | Role |
| --- | --- | --- |
| Node | 24 in `mise.toml` | Runtime, `node --test`, and native type stripping for unit tests |
| npm + `package-lock.json` | Committed | Exact dev dependencies |
| TypeScript | Exact | `tsc --noEmit` under `strict`, `erasableSyntaxOnly`, and `allowImportingTsExtensions` |
| esbuild | Exact | Bundles `web/client/main.ts` into `web/static/app.js` |
| ESLint + typescript-eslint | Exact | Type-aware lint, module boundaries, telemetry policy rules |
| Prettier | Exact | Formatting |

Node 24 is the pin because type stripping is on by default there, so unit tests run `.ts` files with no build step.
ESLint earns its place over a single-binary linter because `no-restricted-imports` enforces the module boundary and
`no-restricted-globals`/`no-restricted-syntax` replace the telemetry privacy tests. The pins, the lockfile, the solution
`tsconfig.json`, the ESLint config, and the Prettier config come from `visual-review-any-state`; this change adds
esbuild as a dev dependency, `tsconfig.client.json` to the solution, and a `web/client` override block.

### Source layout

```text
web/client/
  main.ts                 bootstrap: registers lifecycle handlers, runs each feature's init
  core/
    dom.ts                query helpers, one attribute escaper, typed dataset access
    htmx.ts               typed event details, the lifecycle bus, typed custom events
    storage.ts            typed sessionStorage, cookie, and JSON guards
    modal.ts              open/close sheet lifecycle, focus restore, sheet cleanup
    toast.ts              the shared toast
    request-kind.ts       userRequestTriggers and the two predicates
    globals.d.ts          window.htmx, window.html2canvas, and other shims
  features/
    time.ts  scroll-state.ts  live-panel.ts  live-flash.ts  live-stream.ts  terms.ts  strips.ts
    dock.ts  push.ts  clipboard.ts  theme.ts  sheets.ts  search.ts  share.ts  forms.ts  record.ts
    stake-preview.ts  play-popovers.ts  optimistic-picks.ts  feedback.ts
    charts/slip.ts  charts/record.ts  charts/research.ts
    trail.ts  bankroll.ts  boost.ts  telemetry/engagement.ts  telemetry/client-timing.ts
    sandbox-phone.ts  slip-create.ts  images.ts  service-worker.ts  html2canvas.ts
  legacy.ts               transitional remainder, emptied phase by phase
```

### Module rules

- A module exports `init(ctx)` and, where it needs a swap, registers lifecycle handlers. It has no top-level side effect
  other than constants.
- Load-time element captures move into `init` or into the handler that needs them, which removes the temporal dead zone
  constraint.
- A feature never imports another feature. `core/**` never imports a feature. ESLint enforces both with
  `no-restricted-imports` patterns.
- Anything two concerns need lives in `core`: the request-kind predicates, the toast, the modal lifecycle, the lifecycle
  bus.
- One escaper, in `core/dom.ts`. The modal builder's second escaper is removed, and a unit test covers both call shapes
  the old code had.
- `liveURL` means one thing: the SSE URL in `live-stream.ts`. Search's local is renamed.

### The lifecycle bus

```mermaid
flowchart LR
  MAIN["main.ts init"] --> BUS["core/htmx.ts lifecycle bus"]
  BUS -->|"beforeRequest"| R1["request-kind, telemetry, live-stream"]
  BUS -->|"beforeSwap"| R2["scroll-state, live-panel, live-flash, optimistic-picks, global detached-target rewrite"]
  BUS -->|"afterSwap"| R3["time, live-stream status, feedback, dock, charts, strips, modal, scroll-state"]
  BUS -->|"oobAfterSwap"| R4["time, live-stream status, feedback, dock, strips"]
  BUS -->|"afterSettle / configRequest / beforeOnLoad"| R5["boost, search, sheets"]
```

Handlers run in registration order, and `main.ts` registers them in today's order so behavior that depends on order
survives: snapshot before swap and restore after; the detached-target rewrite first among `beforeSwap` handlers; strip
measurement before term-tip clamping inside the `toggle` capture handler; live-flash snapshotting registered after the
swap handlers, as the current test asserts. Behavior tests across a real swap are what prove the order.

### Typed boundaries

| Boundary | Type |
| --- | --- |
| HTMX `event.detail` | A small set of interfaces in `core/htmx.ts` covering `requestConfig`, `xhr`, `path`, `parameters`, `elt`, `target`, `shouldSwap`, and `failed` |
| SSE frames | A discriminated union for `live-state`, `slip-updated`, `board-updated`, `bye`, and the ping comment, parsed through one guard |
| Term registry | One interface plus a guard; `entry.contexts[contextKey]` becomes a typed lookup that returns nothing when absent |
| `sessionStorage` blobs | Four guards that return a typed value or a documented empty default |
| `dataset` | A typed accessor per known key; the two computed bankroll keys become an explicit key builder |
| Custom events | A typed event map and an `emit` helper for `search-open`, `search-leg-added`, `leg-saved`, `tray-updated`, `slip-updated`, `board-updated`, `wager-saved`, `wager-prompt`, and `refresh-on-visible` |

`innerHTML` from registry HTML stays where it is, with a comment naming the server as the source; it does not change
behavior. Vendor class strings stay strings; a note in each module names the CSS rule they mirror.

### Migration

`main.ts` and the feature modules import `legacy.ts` until the last phase. Each phase moves one concern out of
`legacy.ts` into its own module, deletes the moved code, and rebuilds the bundle, so there is always exactly one script
and one behavior. A phase that cannot move a concern without breaking a still-needed behavior says so in its handoff
instead of leaving a second copy.

### Build and asset contract

- `npm run build:client` runs esbuild: `web/client/main.ts` to `web/static/app.js`, format `iife`, target `es2020`, no
  property mangling, unminified until the last phase, then `--minify` with no sourcemap.
- `web/embed.go` gains `//go:generate npm --prefix .. run build:client`, so `go generate ./...` rebuilds the client and
  the existing CI step that fails on a diff catches drift.
- `package.json` sits at the repo root with `node_modules/` ignored, so nothing new lands under `web/static` and the
  embed stays small. `.dockerignore` gains `node_modules`.
- `layout.html`, `AssetURL`, the cache header, and `web/sw.js` do not change.

### Tests

- **Unit tests** live next to their module as `*.test.ts` and run under `node --test` on Node's type stripping. They
  cover the core helpers, guards, escaper, key builders, and each feature's pure logic. `erasableSyntaxOnly` keeps the
  source inside what stripping supports.
- **Behavior tests** live in `scripts/client-behavior.test.mjs`, run by `mise run client-behavior`, and use the shared
  harness plus the scenario catalog. The harness gains `fill`, `press`, `waitFor`, `waitForGone`, `waitForSwap`, a
  network capture for beacons, and a clipboard permission grant. They boot one sandbox per file, select state by
  scenario, and assert DOM state through `evaluate`.
- **`POST /dev/sandbox/publish`** publishes the current week and slip topics without touching the seed, so a live-state
  test can trigger a real SSE refetch on an open page. It is sandbox-only and covered by a Go test that also asserts it
  is absent outside sandbox mode.

### Replacing the Go source-string tests

Phase 2 adds a test helper that reads the sorted `web/client/**/*.ts` sources, and every existing test that read
`static/app.js` reads that instead, so they keep passing while the source still holds the same statements in the same
order. From then on, each phase deletes the tests for the concern it moved and lands the replacement named above. A
deletion without a replacement is a phase failure. The last phase removes the helper.

### Gates

| Where | Runs |
| --- | --- |
| `mise.toml` | `client-install`, `client-typecheck`, `client-lint`, `client-format`, `client-test`, `client-build`, `client-behavior`, beside the `tooling-*` tasks the dependency adds |
| `mise run setup` | `npm ci` after installing the git hooks |
| pre-commit (sequential fixer group) | Prettier and `eslint --fix` on staged client files, then `client-build`, both re-staged |
| pre-push | `client-typecheck`, `client-lint`, `client-test` |
| CI `client` job | Pinned Node, npm cache keyed on the lockfile, `npm ci`, typecheck, lint, format check, unit tests, build, and `git diff --exit-code web/static/app.js` |
| CI `lint` job | Installs Node and runs `npm ci` before `go generate ./...`, because generate now builds the client |
| `good-vibes.toml` fast checks | `client-deps`, `client-typecheck`, `client-test`, in that order, before `generate` |

Typecheck and unit tests together must stay under ten seconds; Phase 1 measures them and records the number. Lint stays
out of the per-turn gate and runs in pre-commit and CI.

## Verification

- `npm ci && npm run typecheck && npm run lint && npm run format:check && npm test && npm run build:client` all pass,
  and `git diff --exit-code web/static/app.js` is clean after the build.
- `node --test "web/client/**/*.test.ts"` runs TypeScript unit tests directly, which proves the Node pin supports type
  stripping.
- `go test ./internal/web/ ./web/` passes at every phase, including the tests that read client source until their
  replacements land, and the phase handoff names each deleted test with its replacement.
- `mise run client-behavior` covers, at minimum: time formatting after a swap; modal open, close, and focus restore for
  a sheet; live filter apply, remove, and persistence across a swap; search keyboard selection and the active option;
  term-tip drill and viewport clamping; scroll and open-state preservation across a pick swap; optimistic pick and
  revert; stake preview sync between dock and sheet; chart overlay restore and scrub readout; share copy feedback; theme
  cookie and `data-theme`; live status render, `bye` teardown on a graded slip, and a publish-driven refetch.
- Beacon payloads captured in the browser contain the allowlisted fields and no user data, and route labels stay
  canonical.
- `mise run phone-audit` passes on the final commit, and `mise run phone-review -- --scenario <id>` screenshots match
  the pre-change pages at the reference viewport.
- A deliberately broken module (a listener removed, a guard dropped) fails a unit or behavior test before the phase
  lands.
- Standard: `go generate ./...`, `go mod tidy`, `golangci-lint run ./...`, `go test -short ./...`, `shellcheck`,
  `actionlint`, `rumdl check`.

## Risks

- **The conversion changes behavior.** Narrowing an untyped payload can drop a case the old code tolerated. Mitigation:
  guards return the same fallback the old code produced, every guard has a unit test, and behavior tests exercise the
  real page.
- **Lifecycle ordering drifts.** Order-dependent restore and snapshot code can silently stop running. Mitigation:
  registration order is fixed in `main.ts`, and behavior tests assert the restored state after a real swap.
- **Load-time captures move.** Turning module-scope element lookups into `init` work can change when a listener
  attaches. Mitigation: `init` runs at the same points the script ran its top-level statements and `readyState` branches
  today, and the behavior suite covers first load and swap.
- **Global shims.** `window.htmx`, the injected html2canvas script, and `navigator` feature checks are untyped by
  nature. Mitigation: one `globals.d.ts`, one loader module per shim, and tests that cover the guarded branches.
- **Go tests reading source can drift from the shipped asset.** Mitigation: the bundle is built from the same sources
  and checked for drift, the behavior suite runs against the bundle, and the last phase removes the helper.
- **Minification is deferred.** The committed asset stays large until the last phase. Mitigation: it matches today's
  size and the swap still pays off in correctness; the last phase closes it.
- **Behavior tests are slower and can flake.** Sandbox boot, Chrome, and SSE timing are involved. Mitigation: one
  sandbox per file, deterministic triggers (publish route, graded-slip `bye`), explicit waits instead of sleeps, and the
  suite stays out of CI and the hooks.
- **A new sandbox route.** `POST /dev/sandbox/publish` is new dev-only surface. Mitigation: it is registered only under
  `SUNDAY_SANDBOX=1`, needs the HTMX header and a signed-in user, publishes without writing, and has a Go test for both
  modes.
- **Hooks need installed dependencies.** A hook that runs `npm run` without `node_modules` fails. Mitigation:
  `mise run setup` installs them, the guide says so, and the tasks fail with npm's own message.
- **Ten phases is a long run.** A regression found late costs a bisect. Mitigation: every phase is green, each one
  carries its own tests, and the audit runs at each phase handoff.

## TODO

### Phase 1: Extend the toolchain to the client source

Complexity: low (one more TypeScript project, lint overrides, and task wiring on a toolchain the dependency already
landed)

Risk: low (nothing ships to the browser; a wrong config fails its own task)

- [x] Add esbuild as a dev dependency, `tsconfig.client.json` to the solution `tsconfig.json`, a `web/client` override
      block in `eslint.config.js`, and the `client-*` tasks to `mise.toml`.
- [x] Wire the client gates: the `client-deps`, `client-typecheck`, and `client-test` checks in `good-vibes.toml` before
      `generate`, the pre-commit format, lint, and build fixers, the pre-push typecheck, lint, and test jobs, a CI
      `client` job, and Node plus `npm ci` in the CI `lint` job.
- [x] Add one placeholder module with a unit test to prove the client project type-checks and runs under `node --test`,
      measure typecheck plus unit tests, and document the client commands in `CONTRIBUTING.md` and
      `docs/guides/local-dev.md`.

### Phase 2: Type the script and ship the first bundle

Complexity: high (7,340 lines of untyped DOM code under `strict`, a lifecycle bus that must preserve ordering, and 45
tests whose read path changes)

Risk: high (every screen's client behavior moves into a new build with no executable coverage yet)

- [x] Add `core/dom.ts`, `core/htmx.ts`, `core/storage.ts`, `core/request-kind.ts`, `core/globals.d.ts`, and the typed
      boundary guards, each with unit tests.
- [x] Convert the script into `legacy.ts` under `strict` with no `any`, add `main.ts`, wire `build:client` into
      `web/embed.go`, and prove the bundle is behaviorally identical with the audit and a first behavior-test harness
      (`scripts/client-behavior.test.mjs` plus the harness helpers).
- [x] Retarget every Go test that read `static/app.js` to a helper that reads the TypeScript sources, and record which
      tests each later phase will delete with what replacement.

### Phase 3: Move sheets and modals

Complexity: high (eleven sheet owners share one focus and cleanup lifecycle with ordered callers)

Risk: high (a lost focus restore or a sheet that stops clearing is a visible bug on every screen, and only the behavior
tests catch it)

- [x] Move the modal lifecycle into `core/modal.ts` and every sheet owner into `features/sheets.ts`, with the load-time
      dialog captures moved into `init`, plus unit tests for the fallback-selector escaper and focus restore.
- [x] Add behavior tests for open, close, focus restore, request-trigger capture, and failed-tap toast on a sheet, then
      delete the Go tests those replace.

### Phase 4: Move term explainers, strips, and play popovers

Complexity: medium (one registry fetch, a drill stack, popover clamping, and two capture handlers with asserted order)

Risk: medium (clamping and ordering regressions are visible on research and slip screens, and the ordering is only
checked by behavior tests)

- [x] Move the term registry guard, drill stack, popover positioning, strip overflow, and play-marker popovers into
      `features/terms.ts`, `features/strips.ts`, and `features/play-popovers.ts`, with unit tests for the registry guard
      and clamp math.
- [x] Add behavior tests for drill in, back, dismiss, clamp inside the viewport, and strip fade after a swap, then
      delete the Go tests those replace.

### Phase 5: Move live updates

Complexity: high (an EventSource lifecycle, idle pause and kickoff wake, panel state across swaps, self-echo
suppression, and the app's only stream)

Risk: high (live state drives the Live screen and slip shells, and a broken stream is silent until a game starts)

- [x] Move the SSE stream, live panel state, live flashes, and refresh-on-visible into `features/live-stream.ts`,
      `features/live-panel.ts`, and `features/live-flash.ts`, with unit tests for the frame guard and filter state.
- [x] Add `POST /dev/sandbox/publish` with a Go test for both sandbox and non-sandbox modes.
- [x] Add behavior tests for status render, alive filter apply, remove, and persistence, `bye` teardown on a graded
      slip, and a publish-driven refetch, then delete the Go tests those replace.

### Phase 6: Move pick state, the dock, and stake preview

Complexity: high (scroll and open-state preservation, optimistic picks with revert, feedback pulses, dock reserve, and
stake sync all interlock across swaps)

Risk: high (the pick board is the app's main screen; a lost scroll position or a stuck optimistic cell looks like a
broken app)

- [x] Move scroll and open-state preservation, optimistic picks, interaction feedback, dock reserve and pulse, and stake
      preview into `features/scroll-state.ts`, `features/optimistic-picks.ts`, `features/feedback.ts`,
      `features/dock.ts`, and `features/stake-preview.ts`, with unit tests for snapshot, restore, and dollar formatting.
- [x] Add behavior tests for scroll and open-state restore across a pick swap, optimistic pick and revert, dock pulse,
      and stake sync between dock and sheet, then delete the Go tests those replace.

### Phase 7: Move search, Record Book, and the trail

Complexity: medium (keyboard navigation, boost-aware URL rewriting, lazy sections, and a session trail)

Risk: medium (search is the global entry point and a broken active option strands keyboard users)

- [x] Move universal search, Record Book lazy sections and disclosure retry, and the navigation trail into
      `features/search.ts`, `features/record.ts`, and `features/trail.ts`, with unit tests for the boost URL rewrite and
      the trail guard.
- [x] Add behavior tests for keyboard selection, the active option, adding a leg from search, and a failed
      `data-load-once` disclosure retrying, then delete the Go tests those replace.

### Phase 8: Move the charts

Complexity: medium (three chart surfaces share overlay, popover, and scrub patterns over server-rendered SVG)

Risk: medium (chart overlays restore across swaps and a lost overlay reads as a data bug)

- [x] Move slip chart overlays and scrub, the Record Book point inspector, and research chart initialization into
      `features/charts/*.ts`, with unit tests for overlay state and popover positioning.
- [x] Add behavior tests for overlay restore after a swap, scrub readout, and research chart init, then delete the Go
      tests those replace.

### Phase 9: Move the remaining features and telemetry

Complexity: medium (many small concerns that follow the established pattern, plus two telemetry modules with policy
rules)

Risk: medium (telemetry privacy rules move from source-string tests to lint, and push and share touch browser APIs that
headless Chrome restricts)

- [x] Move theme, push, clipboard and share with the html2canvas loader, toast, bankroll previews, boost prefill, slack
      creation, image fallback, service-worker registration, sandbox phone toggles, and time formatting into their
      modules, with unit tests.
- [x] Move engagement and client timing into `features/telemetry/*.ts`, replace their privacy tests with scoped ESLint
      rules, and add a behavior test that captures both beacons and asserts the allowlisted fields and canonical route
      labels.
- [x] Add behavior tests for theme cookie and `data-theme`, share copy feedback, and bankroll preview sync, then delete
      the Go tests those replace.

### Phase 10: Finish the swap

Complexity: low (deletion, minification, and documentation once nothing depends on the source text)

Risk: medium (minifying the shipped asset is the last chance to catch a build-only difference, and the docs must stop
saying the script ships as written)

- [x] Delete `legacy.ts`, minify the bundle with no sourcemap, remove the source-reading test helper and any Go test
      that still reads client source, and point the text-size floor scan at `web/client` and the templates.
- [x] Update `docs/guides/local-dev.md` and `CONTRIBUTING.md` to describe the client build, the tasks, and the gates,
      and record the final typecheck, unit-test, lint, audit, and behavior-suite timings in the handoff.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 2 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 4 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 5 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 6 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 7 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 8 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 9 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 10 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
