# Design: Make phone visual review work for any screen and state

## Key decisions

**Approach:** The sandbox publishes a catalog of named review scenarios from `GET /dev/sandbox/info`. A scenario
declares its stage, persona, group, measurement blocks, and optional actions; the sandbox resolves its path against the
seed and store it already owns, so no ID is ever written by hand. The shared harness gains state selection (stage post,
persona post, group switch, active-state validation, signed-out pages), a full-page capture, and one generic `layout`
measurement block. A new pure rule module in `scripts/` judges that block's numbers and returns findings, so every rule
is unit tested under `node --test`. The audit walks the catalog grouped by stage, then persona, then group, so each
stage rebuilds once. New findings land only after the catalog runs clean; a known-open finding is recorded as a named
allowance with a reason, and a stale allowance fails the audit. The three scripts and the new rule module are TypeScript
under one pinned toolchain that this change lands for `scripts/`; `testable-client-javascript` extends the same
configuration to `web/client`.

**Ruled out:**

- A scenario file in `scripts/` with hand-written slip and game IDs. Rebuilds rename row IDs, so the file would rot on
  the first stage change.
- Keying scenarios by route only. The same path renders a solo or shared page by persona and active group, so a
  path-only catalog mixes states silently.
- One stage rebuild per scenario in the audit. `Stage` rebuilds the morning baseline first, so per-scenario switching
  multiplies the slowest step in the run.
- Judging layout inside the page expression. The page can collect geometry and colors; it cannot be unit tested, so the
  rules that decide pass or fail run in Node on returned data.
- Sampling pixels for contrast. Reading computed colors and compositing ancestor backgrounds answers the same question
  without decoding PNGs, and it names the element that failed.
- A third-party contrast, geometry, or browser-automation dependency. The harness already speaks the DevTools protocol
  with Node built-ins, and WCAG luminance math is a dozen lines.
- Hiding sticky chrome in ordinary viewport captures. Only a full-page capture neutralizes fixed and sticky chrome, and
  it says so in its output.
- An allowance list without reasons or without a staleness check. A silent allowlist is how a gate starts passing broken
  screens again.
- A screenshot diff baseline or image store. Measured numbers explain what broke; a pixel diff does not.
- JSDoc types over JavaScript scripts. The untyped seams are exactly where this change adds the rules and the catalog
  contract, and JSDoc does not check a measurement shape or a DevTools message.
- A type loader, a transpile step, or a bundler for the scripts. Node strips types itself, so a loader would add a
  dependency and a new failure mode to the phone gate.
- Bun. It does not typecheck or lint, and the scripts would still need Node for the DevTools work.
- Converting the scripts inside `testable-client-javascript`. That change waits on this one, and this one writes the
  code that most needs types.

**Touches:** `internal/sandbox` (scenario types and resolvers), `cmd/server/sandbox.go` (info route, scenario fields),
`scripts/phone-harness.ts`, `scripts/phone-review.ts`, `scripts/phone-audit.ts` (converted from `.mjs`), new
`scripts/phone-rules.ts`, `scripts/phone-rules.test.ts`, and `scripts/phone-allow.json`, new `package.json`,
`package-lock.json`, `tsconfig.json`, `tsconfig.scripts.json`, `eslint.config.js`, and Prettier config at the repo root,
`.gitignore`, `.dockerignore`, `mise.toml`, `lefthook.yml`, `.github/workflows/ci.yml`, `good-vibes.toml`, plus
`docs/concepts/phone-ui.md`, `docs/guides/local-dev.md`, `docs/reference/sandbox-replay.md`, and `CONTRIBUTING.md`.
Three production templates also change for the layout rules: `web/templates/layout.html` and
`web/templates/partials.html` add `title` attributes to existing ellipsis-truncated text so intentional truncation is
excluded without allowances, and `web/templates/signals.html` makes the signal note a single titled truncating line so
the unchanged first-row spacing threshold passes. They change no copy or visual direction.

**Must not change:** the audit's existing checks, thresholds, viewports, themes, and report lines; the closed list of
four sandbox stages and four personas; the two research fixture names and their paths; the existing `fixtures` field and
`--fixture` flag; the rule that a review only ever talks to an offline sandbox; the Go tests that pin the current info
route fields; the sandbox's rule that a stage change rebuilds the morning first; and the fact that `phone-audit` and
`phone-review` run with Node alone, with no install step, because Node strips types without checking them.

**Done when:** `phone-review --scenario <id>` and `phone-audit` both open every state in the catalog and name the
scenario, stage, persona, and group they opened; a broken header squeeze, a clipped action group, a one-word column, and
a dark-on-dark link each produce a failure that names the element and its numbers; a full-page PNG shows the whole page
with reported height and no sticky chrome covering content; the audit keeps passing on the same commit it passes on
today, with any known-open finding listed as a named allowance and no stale allowance; the whole audit finishes in under
a minute; every rule in `scripts/phone-rules.ts` has a unit test; the scripts type-check under `strict` with no `any`,
pass lint and format checks, and run their unit tests in the git hooks, the fast per-change gate, and CI; and the
converted audit prints the same report it printed before the conversion.

## Context

### The harness today

`scripts/phone-harness.mjs` (1,209 lines, Node 22 built-ins only) owns the sandbox lifecycle, a cookie jar
(`CookieClient`), raw CDP over Node's global `WebSocket`, page setup, theme, measurement, actions, clipping, and
screenshots. It exports `startSandbox`, `signIn`, `launchChrome`, `openPage`, `navigate`, `setTheme`, `measure`,
`validate`, `act`, `clipRect`, and `screenshot`.

Measurement is a template string (`PAGE_EXPRESSION`) evaluated in the page. `measureExpression(blocks)` splices in one
of three blocks — `pickBoard`, `signals`, `research` — and `measure` returns the result. `validate` turns that result
into failure strings in Node. Actions are `wait:<ms>`, `click:<selector>`, and `scroll:<selector|y|top|bottom>`.
`screenshot` uses `Page.captureScreenshot`, adding `captureBeyondViewport` only when a clip is set.

`scripts/phone-audit.mjs` boots a fresh sandbox, signs in as Ada, discovers sixteen routes by regex (group from `/`,
slip from the week page, game from the pick page, share URL from the slip page) plus the two research fixtures from the
info route, then loops viewports, routes, and themes, calling `measure` and `validate`. Default themes are `paper-turf`
and `almanac`; `--all-themes` adds the rest. Sixteen routes × 3 viewports × 2 themes is the 96-check run that takes
about fourteen seconds.

`scripts/phone-review.mjs` takes `--fixture` or `--route`, a viewport, a theme, actions, and a clip, prints one JSON
object, and writes a PNG. `--reuse <url>` points at a running sandbox but refuses any stage but `morning`, and compares
the build's `vcs.revision` with `git rev-parse HEAD`.

### The sandbox today

`cmd/server/sandbox.go` registers these routes only under `SUNDAY_SANDBOX=1`, inside the ordinary sign-in, group-scope,
and CSRF middleware:

| Route | Shape | Notes |
| --- | --- | --- |
| `GET /dev/sandbox` | HTML | Full controls page. |
| `GET /dev/sandbox/drawer` | HTML partial | Header drawer. |
| `GET /dev/sandbox/info` | JSON | Needs a signed-in user; answers 401 otherwise. |
| `GET /dev/sandbox/phone` | HTML | Phone frame. |
| `POST /dev/sandbox/reset` | form | Rebuilds the morning. |
| `POST /dev/sandbox/stage` | form field `stage` | Rebuilds the morning, then applies the stage plan. |
| `POST /dev/sandbox/persona` | form field `persona` | Signs in as a seeded person and sets session and group cookies. |
| `POST /dev/sandbox/reminders` | form | Sends one reminder. |

`auth.CSRF` refuses any non-GET request without an `Hx-Request: true` header, so every post from the harness needs that
header. `selectStage` and `reset` answer through `finishRebuild`, which reissues the browser's session and group cookies
for the same persona, because a stage change removes and recreates the seeded people. `switchPersona` calls the real
sign-in and `sandbox.PersonaGroup`, so it sets `pc_session` and `pc_group` together.

Group scope is a cookie, not a persona property. `POST /groups/switch` (form field `group_id`) makes another group the
active one and answers 404 for a non-member; `GET /groups/{id}/record` does the same and lands on `/record`. Every
persona also has a solo `Me` group created at sign-in, and `groups.Scope` falls back to `memberships[0]`, which orders
by join time and id, so an unguided request can land on `Me` instead of **Sunday Sandbox**. That is why today's audit
mixes solo and shared screenshots.

`sandboxInfoResponse` carries `mode`, `stage`, `clock`, `personas`, `build`, and `fixtures`. Fixtures come from
`sandbox.ShowcaseFixtures()`, a static map of two research paths with provenance and a note.

`sandbox.Seed` holds `Week`, `SharedGroup`, `OutsiderGroup`, `Slip`, `People` (each with a `GroupID`), and `Legs` keyed
by `LegID`. The runtime keeps the current seed in `r.seed` and the store in `r.store`, so a resolver can answer "this
person's week page" and "this group's slip in this state" without a hard-coded ID.

### What each stage produces

| Stage | Clock | Slip state | Games |
| --- | --- | --- | --- |
| `morning` | Sun 13:00Z | Shared slip OPEN, six PENDING legs | All scheduled |
| `early-loss` | Sun 15:30Z | Shared slip locked, then graded LOST at once, five legs still PENDING | Madrid game in Q3, Thursday final |
| `all-clear` | Mon 05:00Z | Shared slip GRADED WON | Thursday and Sunday final, Monday scheduled |
| `sunday-complete` | Tue 04:30Z | Shared slip GRADED WON | All fifteen final |

Every stage also carries four prior-week slips in the shared group: Week 5 and Week 6 WON, Week 7 and Week 8 LOST.
Snapshots of live hit chance exist in every stage except `morning`.

Three consequences shape the catalog:

- There is no persisted empty slip. A solo group has zero slips, so the empty state is the week page for a group with no
  slips and `GET /slips/draft`, which lazily creates a solo draft slip for a one-member group.
- A locked-but-ungraded populated slip does not exist: `early-loss` grades the slip LOST immediately. The mid-game state
  is that graded slip plus the live game behind `/live`.
- Signed-out pages exist (`/login`, the public `/s/{token}` share page), but every `/dev/sandbox/*` path redirects a
  signed-out browser to `/login`, so a signed-out run still needs the catalog read while signed in.

### Constraints

- No script in `scripts/` has an executable test today; only `scripts/weekly_stats_test.py` exists. New rule logic
  therefore needs its own test seam.
- The harness throws at import when Node is older than 22 or lacks global `WebSocket`, `Headers.getSetCookie`, or
  `AbortSignal.timeout`.
- The info route needs a session, so a signed-out scenario is reached by reading the catalog while signed in and then
  opening the page without cookies.
- `Stage` is serialized by `r.mu` and rebuilds the morning baseline, so stage switches are the expensive step and must
  be batched.
- The audit runs locally, not in CI, so a quiet drop in coverage cannot be caught by a pipeline. Loud failure is the
  only protection.

Nothing type-checks, lints, or unit tests these three files. The only executable test in `scripts/` belongs to
`weekly_stats_test.py`. Measurement results, DevTools messages, cookie handling, and the info route's JSON are untyped
shapes, so a renamed field or a mistyped measurement key is caught by a fourteen-second browser run or not at all.
`mise.toml` pins no Node; the harness throws at import when the runtime is older than 22 or lacks global `WebSocket`,
`Headers.getSetCookie`, or `AbortSignal.timeout`, and the docs say "Node 22 or newer".

## Approach

### Scenario catalog

`internal/sandbox/review.go` declares the catalog and resolves paths. A declaration never contains an ID.

```go
// ReviewScenario is one named phone-review state.
type ReviewScenario struct {
    ID         string     `json:"id"`
    Stage      Stage      `json:"stage"`
    Persona    PersonaID  `json:"persona"`   // empty means signed out
    Group      string     `json:"group"`     // "sunday-sandbox" or "me"; empty when signed out
    GroupID    int64      `json:"groupId"`   // resolved for the declared persona
    GroupName  string     `json:"groupName"` // resolved for the declared persona
    Target     string     `json:"target"`    // resolver name, e.g. "slip:history-lost"
    Path       string     `json:"path"`      // resolved for the current stage
    Blocks     []string   `json:"blocks"`    // pickBoard, signals, research
    Actions    []string   `json:"actions"`   // harness action strings
    Provenance Provenance `json:"provenance"`
    Note       string     `json:"note"`
}
```

`ReviewScenarios()` returns the declarations. `ResolveScenarios(ctx, store, seed, stage)` fills `GroupID`, `GroupName`,
and `Path` for the current stage and returns an error naming the scenario when a target cannot be resolved. Targets:

| Target | Resolves to |
| --- | --- |
| `week` | `/groups/{groupID}/week` for the declared group |
| `slip:current` | The group's current-week slip; its state follows the stage |
| `slip:history-won`, `slip:history-lost` | A prior-week slip in the shared group with that result |
| `slip:draft` | `/slips/draft`, the solo draft slip a one-member group gets |
| `pick-slate`, `pick-detail`, `signals` | The current slip's pick views, with a seeded game for detail |
| `live`, `record`, `recap`, `pickem`, `bankroll`, `groups`, `profile`, `build` | The fixed paths |
| `research:crowded`, `research:wide` | The existing showcase fixture paths |
| `share` | The current slip's `/s/{token}` |
| `login` | `/login` |

The first catalog covers the sixteen screens the audit covers today, plus the states it cannot reach:

| Scenario | Stage | Persona | Group | Target | Blocks |
| --- | --- | --- | --- | --- | --- |
| `week-shared` | morning | ada | sunday-sandbox | `week` | |
| `week-solo` | morning | ada | me | `week` | |
| `week-outsider` | morning | dex | me | `week` | |
| `slip-open` | morning | ada | sunday-sandbox | `slip:current` | |
| `slip-draft-solo` | morning | ada | me | `slip:draft` | |
| `pick-slate` | morning | ada | sunday-sandbox | `pick-slate` | |
| `pick-detail` | morning | ada | sunday-sandbox | `pick-detail` | `pickBoard` |
| `signals` | morning | ada | sunday-sandbox | `signals` | `signals` |
| `groups`, `profile`, `bankroll`, `pickem`, `build` | morning | ada | sunday-sandbox | fixed paths | |
| `research-crowded`, `research-wide-markets` | morning | ada | sunday-sandbox | `research:*` | `research` |
| `slip-history-won`, `slip-history-lost` | morning | ada | sunday-sandbox | `slip:history-*` | |
| `share-signed-out` | morning | none | none | `share` | |
| `login-signed-out` | morning | none | none | `login` | |
| `live` | early-loss | ada | sunday-sandbox | `live` | |
| `slip-midgame` | early-loss | ada | sunday-sandbox | `slip:current` | |
| `record`, `recap` | all-clear | ada | sunday-sandbox | fixed paths | |
| `slip-settled-win` | all-clear | ada | sunday-sandbox | `slip:current` | |
| `slip-final` | sunday-complete | ada | sunday-sandbox | `slip:current` | |

Twenty-five scenarios, all reachable with today's four stages, four personas, and two group scopes. A state the sandbox
cannot reach (a locked but ungraded populated slip, a persisted empty slip, a populated solo slip) is not in the
catalog; adding one needs a sandbox change, which this change does not make.

`GET /dev/sandbox/info` adds `scenarios`, the declarations with `path` and group resolved for the current stage, and
`active`, the signed-in persona and active group read from the request context. It keeps `fixtures` unchanged. A
scenario whose target fails to resolve makes the route answer 500 with the reason, so a catalog that stops matching the
data cannot shrink the audit quietly.

### State selection in the harness

```mermaid
sequenceDiagram
  participant C as caller (review or audit)
  participant H as harness
  participant S as sandbox
  C->>H: selectState({ stage, persona, group })
  H->>S: GET /dev/sandbox/info (signed in)
  alt stage differs
    H->>S: POST /dev/sandbox/stage (Hx-Request, stage)
    S-->>H: Set-Cookie session + group (finishRebuild)
    H->>S: GET /dev/sandbox/info
  end
  alt persona differs
    H->>S: POST /dev/sandbox/persona (Hx-Request, persona)
    S-->>H: Set-Cookie session + group
    H->>S: GET /dev/sandbox/info
  end
  alt active group differs
    H->>S: POST /groups/switch (Hx-Request, group_id)
    S-->>H: Set-Cookie group
    H->>S: GET /dev/sandbox/info
  end
  H->>H: compare info.active with the scenario's persona and groupId
  H-->>C: { client, cookies, info, stage, persona, group }
```

`selectState` keeps one `CookieClient` for the whole run so reissued cookies land in the jar, and returns the cookie map
`openPage` pushes into Chrome. Validation reads `active` from the info route and fails when the signed-in persona or the
active group id is not the one the scenario declares, which is what stops a solo screenshot from wearing a shared
scenario's name. For a signed-out scenario the harness keeps the jar for the info read, then opens the page with no
cookies.

### Review command

`phone-review` gains `--scenario <id>`, `--stage <id>`, `--persona <id>`, `--group <sunday-sandbox|me>`, and
`--full-page`, and keeps `--fixture`, `--route`, `--viewport`, `--theme`, `--act`, `--clip`, `--out`, `--reuse`, and
`--allow-stale`.

- `--scenario` selects a catalog entry and its declared stage, persona, and group. `--stage`, `--persona`, and `--group`
  override a route review and are refused together with `--scenario`.
- `--reuse` no longer refuses a non-morning stage. It still refuses a non-sandbox server and a stale build.
- The JSON gains `scenario`, `stage`, `persona`, `group`, `groupId`, `pageHeight`, and `fullPage`, and the stderr
  summary repeats them.

### Full-page capture

`--full-page` reads `document.documentElement.scrollHeight`, captures with `captureBeyondViewport: true` and a clip of
the whole document, and reports `pageHeight`. During that one capture the harness injects a style that sets
`position: static` on fixed and sticky elements, so a sticky header, pick dock, or tab bar cannot cover content.
Viewport captures and `--clip` are untouched.

### Layout measurement and pure rules

`measureExpression` gains a `layout` block that is always collected for a scenario that declares it (the catalog
declares it everywhere). The page collects raw facts; it decides nothing.

```js
layout: {
  pageHeight,
  texts: [{
    selector,            // a stable CSS path for the element
    text,                // trimmed, capped
    fontSize, fontWeight, lineCount, maxLineWidth,
    clientWidth, scrollWidth, overflowX, textOverflow, whiteSpace, lineClamp,
    hasTitle, hasAriaLabel, srOnly,
    color,               // computed rgb
    background,          // composited opaque rgb behind the text, or null
    backgroundUnmeasured // true over an image or gradient
  }],
  boxes: [{ selector, clientWidth, scrollWidth, overflowX, childCount }],
  contrast: [{ color, background, fontSize, fontWeight, sample, count }]
}
```

`scripts/phone-rules.ts` exports pure functions over that data:

| Rule | Fires when |
| --- | --- |
| `squeezed` | Text of 8 or more characters renders in 3 or more lines with `maxLineWidth <= 2.5 × fontSize`, or `clientWidth <= 1.2 × fontSize` with more than one character. |
| `clipped` | `scrollWidth > clientWidth + 1` with `overflow-x` hidden or clip, and no intentional truncation. |
| `low-contrast` | Contrast ratio under 4.5:1 for text, or under 3:1 at 24px, or at 18.66px and bold. |

Exclusions: `sr-only` text (one-pixel clip boxes), and intentional truncation (`text-overflow: ellipsis` with a title or
aria-label, or a line clamp). An element inside its own `overflow-x: auto` or `scroll` container is a scroll container,
not clipping. Contrast over an image or gradient is counted as `unmeasured` and never fails. Contrast pairs are deduped
by color and background with a sample element and a count, so a repeated card style produces one finding.

Findings carry the rule, selector, text sample, measured numbers, and the scenario, stage, persona, group, viewport, and
theme they came from.

`scripts/phone-allow.json` lists known-open findings as `{ scenario, rule, selector, reason }`. The audit prints every
allowance it used, fails on an allowance that matched nothing this run, and fails on an allowance without a reason.

### Audit

```mermaid
flowchart TD
  BOOT["startSandbox + persona sign-in"] --> INFO["read catalog declarations"]
  INFO --> STAGE{"for each stage in catalog order"}
  STAGE -->|"differs"| POST["POST /dev/sandbox/stage, re-read info"]
  STAGE -->|"same"| PERSONA{"for each persona in stage"}
  POST --> PERSONA
  PERSONA -->|"differs"| SWITCH["POST /dev/sandbox/persona"]
  PERSONA --> GROUP{"for each group for that persona"}
  SWITCH --> GROUP
  GROUP -->|"differs"| GSWITCH["POST /groups/switch"]
  GROUP --> OPEN["openPage with those cookies"]
  GSWITCH --> OPEN
  OPEN --> SCEN{"for each scenario in that state"}
  SCEN --> NAV["navigate, setTheme"]
  NAV --> MEASURE["measure blocks + layout"]
  MEASURE --> VALIDATE["validate + rules + allowances"]
  VALIDATE --> SCEN
  SCEN --> GROUP
  GROUP --> PERSONA
  PERSONA --> STAGE
  STAGE --> REPORT["failures, allowances used, check count, elapsed"]
```

Discovery by regex goes away: the sixteen screens it found are catalog entries, and the audit fails loudly when a
scenario cannot resolve. `--scenarios <glob>` narrows a run, and `--stage <id>` runs one stage. The stage-outer loop
means each stage rebuilds once, and persona and group switches cost one post each.

Twenty-five scenarios at three viewports and two themes is 150 checks against today's 96, on top of three stage rebuilds
and a heavier page expression. Phase 6 measures it. If the sweep lands over a minute, the audit drops `slip-final` and
`login-signed-out` from the default sweep, keeps them reachable by name, and records the measurement and the reason in
the handoff.

### TypeScript dev tooling

The three scripts become `.ts` and run unchanged through Node's type stripping: `node scripts/phone-audit.ts`. Node 24
is pinned in `mise.toml` because type stripping is on by default there, and `erasableSyntaxOnly` in
`tsconfig.scripts.json` keeps the source inside what stripping supports, so no enums, namespaces, or parameter
properties. Relative imports carry the `.ts` extension, which `allowImportingTsExtensions` permits under `noEmit`.

The scripts keep zero runtime dependencies, so `phone-audit` and `phone-review` still run with Node alone and no install
step. A type error cannot stop the audit: stripping does not check types, so the phone gate stays available while
`tsc --noEmit` fails in the hooks and CI.

| Tool | Pin | Role |
| --- | --- | --- |
| Node | 24 in `mise.toml` | Runtime, `node --test`, type stripping |
| npm with `package-lock.json` | Committed | Exact dev dependencies |
| TypeScript | Exact | `tsc --noEmit` under `strict` for `scripts/**/*.ts` |
| ESLint with typescript-eslint | Exact | Type-aware lint, run with no warnings allowed |
| Prettier | Exact | Formatting |

Typed boundaries:

| Boundary | Type |
| --- | --- |
| DevTools protocol | A method map for the calls the harness makes (`Page.navigate`, `Page.captureScreenshot`, `Runtime.evaluate`, `Network.setCookie`, `Emulation.setDeviceMetricsOverride`) with typed params and results |
| `GET /dev/sandbox/info` | One interface mirroring the Go response, parsed through a guard that fails loudly on a missing field |
| Page measurement | One interface per block (`pickBoard`, `signals`, `research`, `layout`) plus the shared fields, parsed through a guard |
| Actions | A discriminated union for `wait`, `click`, and `scroll`, parsed from the `kind:target` string |
| Scenarios, findings, allowances | Plain interfaces shared by the harness, both callers, and the rules |

The in-page collectors stay template strings, because serializing functions loses the escaping the expressions rely on.
What changes is that their return value passes a guard before any rule reads it, so a renamed field fails with a named
error instead of turning into `undefined`.

Unit tests, run by `node --test` with no dependency:

- `scripts/phone-rules.test.ts` covers each rule's pass and fail edges, the exclusions, WCAG math against known ratios,
  allowance matching, and the recorded numbers from the settled-slip header squeeze, the clipped outcome stamp, the
  one-word schedule column, and the dark-page link.
- `scripts/phone-harness.test.ts` covers option parsing, route-screen naming, freshness resolution, the cookie jar, clip
  math, the info and measurement guards, and DevTools message dispatch against a fake socket.
- `scripts/phone-review.test.ts` covers flag parsing and the refusal rules.

Gates:

| Where | Runs |
| --- | --- |
| `mise.toml` | Node 24, the `tooling-install`, `tooling-typecheck`, `tooling-lint`, `tooling-format`, and `tooling-test` tasks, and `phone-audit` and `phone-review` pointed at the `.ts` files |
| `mise run setup` | `npm ci` after installing the git hooks |
| pre-commit | Prettier and `eslint --fix` on staged `scripts/**/*.ts`, re-staged |
| pre-push | `tooling-typecheck` and `tooling-test` |
| CI `tooling` job | Pinned Node, npm cache keyed on the lockfile, `npm ci`, typecheck, lint, format check, unit tests |
| `good-vibes.toml` fast checks | `tooling-deps`, `tooling-typecheck`, and `tooling-test`, scoped to `scripts/**/*.ts` and the toolchain files |

`package.json` sits at the repo root, with `node_modules/` ignored and added to `.dockerignore`, so nothing new lands
under `web/static` and the embed and the Docker context stay small. `tsconfig.json` is a solution file that lists
`tsconfig.scripts.json`; `testable-client-javascript` adds `tsconfig.client.json` and its own lint overrides.

## Verification

- `go test ./cmd/server/ ./internal/sandbox/` covers the info route's new `scenarios` and `active` fields, resolution of
  every catalog target in every stage that declares it, an unresolvable target answering 500, and the unchanged
  `fixtures` field.
- `npm ci`, then `tooling-typecheck`, `tooling-lint`, `tooling-format` in check mode, and `tooling-test` all pass;
  `node --test scripts/*.test.ts` runs the TypeScript unit tests directly, which proves the Node pin supports type
  stripping.
- `phone-audit` still runs with Node alone and no `npm ci`, and the converted audit prints the same report it printed
  before the conversion on the same commit, with the same check count.
- `node --test scripts/phone-rules.test.ts` covers the rules, exclusions, contrast math, and allowances.
- `mise run phone-audit` on the change's own commit reports the same existing checks, passes with no new failures beyond
  named allowances, prints each allowance it used, and finishes in under a minute; the phase records the elapsed time
  and check count.
- `mise run phone-review -- --scenario slip-history-lost --full-page --viewport compact` prints scenario, stage,
  persona, group, and `pageHeight`, and its PNG shows the whole page with no sticky chrome over content.
- `mise run phone-review -- --route /record --stage all-clear --persona ada --group me` opens Ada's solo group page and
  names that group; the same command with `--scenario week-shared` refuses an override.
- `mise run phone-review -- --scenario week-solo` and `--scenario week-shared` produce different week pages and print
  different `groupId` values, which is the check that the group switch works.
- `mise run phone-review -- --reuse <url> --stage early-loss` works against a running sandbox in a non-morning stage and
  still refuses a non-sandbox server and a stale build.
- `mise run phone-review -- --scenario share-signed-out` opens the public share page with no cookies.
- A deliberately broken template (a heading with `max-width: 6px`, a link colored like its background, a badge with
  `overflow: hidden` and no ellipsis) fails the audit during development and is reverted before the phase lands.
- Standard: `go generate ./...`, `go mod tidy`, `golangci-lint run ./...`, `go test -short ./...`, `shellcheck`,
  `rumdl check`.

## Risks

- **Contrast noise across five themes.** Token colors that pass in one theme may fail in another, and a false positive
  trains people to ignore the gate. Mitigation: dedupe by color pair, report unmeasured cases instead of failing them,
  and require a reason for every allowance.
- **Squeeze thresholds too tight or too loose.** A threshold that fires on wrapped names would flood the audit.
  Mitigation: unit tests on recorded real measurements, and a first run that reports counts per rule before any rule
  fails a build.
- **Allowance rot.** An allowance that outlives its bug hides the next one. Mitigation: stale allowances fail the audit.
- **Stage rebuild cost.** Three stage rebuilds plus a larger sweep could push the audit past a minute. Mitigation:
  stage-outer loop, `--stage` and `--scenarios` filters, a documented trim if the measurement demands it, and the
  elapsed time recorded in the phase handoff.
- **Group drift.** A persona can be signed in with the wrong active group, which is today's bug. Mitigation: the harness
  switches the group explicitly and fails when `active` in the info route does not match the scenario.
- **Catalog drift.** A sandbox data change can leave a target unresolvable. Mitigation: resolution errors answer 500 and
  fail the audit loudly; Go tests resolve every catalog target per declared stage.
- **Signed-out coverage.** The info route needs a session, so a signed-out run depends on reading the catalog while
  signed in. Mitigation: the harness keeps the jar for the catalog read and opens the page with no cookies, and the
  signed-out scenarios have a test.
- **A tooling mistake takes the phone gate offline.** The thing being converted is the gate. Mitigation: the scripts
  keep zero runtime dependencies and no install step, type errors cannot stop execution, and the conversion phase proves
  parity by comparing the audit's report before and after on the same commit.
- **Typed JSON drifts from the Go route.** A field renamed on the Go side silently becomes `undefined` in the scripts.
  Mitigation: one interface mirrors the response, the guard fails with a named error, and the Go test for the info route
  and the TypeScript guard change in the same task.
- **Type stripping limits.** Enums, namespaces, and parameter properties cannot ship. Mitigation: `erasableSyntaxOnly`,
  and the first task proves a converted script and a `.ts` test run.
- **Full-page capture hides a real overlap.** Neutralizing sticky chrome can hide a dock that covers content in the
  viewport. Mitigation: viewport captures stay unchanged, and only `--full-page` shows the un-chromed page, and it says
  so in its output.

## TODO

### Phase 1: Move the tooling to TypeScript

Complexity: medium (a new toolchain with its gates plus a mechanical conversion of 1,685 lines that must keep the
audit's output identical)

Risk: medium (the phone gate is the thing being converted, so a broken script takes visual review offline until it is
fixed)

- [x] Stand up the toolchain: root `package.json`, lockfile, `tsconfig.json` with `tsconfig.scripts.json`,
      `eslint.config.js`, Prettier config, Node 24 in `mise.toml`, the `tooling-*` tasks, `npm ci` in `mise run setup`,
      the pre-commit and pre-push jobs, the CI `tooling` job, the fast checks in `good-vibes.toml`, and `node_modules`
      in `.gitignore` and `.dockerignore`.
- [x] Convert `phone-harness`, `phone-audit`, and `phone-review` to `.ts` with explicit `.ts` imports, a typed DevTools
      method map, and guards for the info route and the page measurements, keeping zero runtime dependencies.
- [x] Add `scripts/phone-harness.test.ts` and `scripts/phone-review.test.ts` for option parsing, freshness, the cookie
      jar, clip math, the guards, and DevTools dispatch, prove the converted audit prints the same report as before on
      the same commit, and update `docs/guides/local-dev.md` and `CONTRIBUTING.md` for the Node pin and the new
      commands.

### Phase 2: Publish the scenario catalog

Complexity: medium (a new resolver seam in `internal/sandbox` that reads the seed and store, plus an info route field
that must stay backward compatible)

Risk: low (sandbox-only paths behind `SUNDAY_SANDBOX=1`, covered by Go tests, no production route)

- [x] Add `internal/sandbox/review.go` with the `ReviewScenario` type, the first catalog, and target resolvers that read
      the seed and store; return a named error when a target cannot be resolved.
- [x] Publish `scenarios` and `active` from `GET /dev/sandbox/info` with paths and groups resolved for the current
      stage, answer 500 with the reason when a declaration cannot resolve, keep `fixtures` unchanged, and extend
      `cmd/server/sandbox_test.go` to resolve every catalog target in each stage that declares it.

### Phase 3: Select state in a review

Complexity: medium (cookie reissue across stage, persona, and group posts, active-state validation, and a reused-server
path that currently refuses every stage but morning)

Risk: medium (a wrong cookie or group produces a screenshot that wears the wrong state's name, and the audit does not
run in CI to catch it)

- [x] Add `selectState` to `scripts/phone-harness.ts` with the stage post, the persona post, the group switch, the
      `Hx-Request` header, cookie reissue, and validation of `active` against the scenario's persona and group id.
- [x] Add `--scenario`, `--stage`, `--persona`, and `--group` to `scripts/phone-review.ts`, print scenario, stage,
      persona, group, and group id in the JSON and the summary, refuse an override with `--scenario`, and let `--reuse`
      accept any stage while still refusing a non-sandbox server and a stale build.
- [x] Document the scenario catalog and the new flags in `docs/guides/local-dev.md` and
      `docs/reference/sandbox-replay.md`.

### Phase 4: Capture the whole page

Complexity: low (one capture path and one injected style, with viewport and clip captures untouched)

Risk: low (review-only output; a wrong capture is visible in the PNG and in the reported height)

- [x] Add `--full-page` to `scripts/phone-review.ts` and a full-document capture to `scripts/phone-harness.ts` that
      reports `pageHeight` and neutralizes fixed and sticky chrome for that capture only.

### Phase 5: Measure layout and judge it with tested rules

Complexity: medium (a new in-page collection block plus a pure rule module whose thresholds decide what fails the gate)

Risk: medium (wrong thresholds either flood the gate or pass broken screens, and the rules gate every later change)

- [x] Add the `layout` measurement block to `scripts/phone-harness.ts` that returns text geometry, clipping facts, and
      deduped color pairs with composited backgrounds, marking image and gradient backgrounds unmeasured.
- [x] Add `scripts/phone-rules.ts` with the squeeze, clip, and contrast rules, the `sr-only` and intentional-truncation
      exclusions, finding objects, and allowance matching against `scripts/phone-allow.json`.
- [x] Add `scripts/phone-rules.test.ts` under `node:test` covering each rule's edges, the exclusions, WCAG math, and the
      recorded broken-screen numbers.

### Phase 6: Walk the catalog in the audit

Complexity: medium (the audit's loop becomes stage, persona, group, and scenario driven, and its report changes from
routes to scenarios)

Risk: medium (the audit is the only automated phone gate and runs locally, so a quiet drop in coverage would still
report a pass)

- [x] Replace route discovery in `scripts/phone-audit.ts` with the catalog, grouped by stage, persona, and group, add
      `--stage` and `--scenarios`, report scenario, stage, persona, and group on every failure, and fail loudly when a
      scenario cannot resolve.
- [x] Enforce the new rules in the audit after a first run that reports counts per rule, record the known-open findings
      as named allowances with reasons, fail on a stale or reasonless allowance, and record the elapsed time and check
      count in the phase handoff.
- [x] Update the enforcement section of `docs/concepts/phone-ui.md` to describe the catalog, the new rules, and
      allowances.

## Reviews

- [x] Phase 1 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 3 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 5 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Phase 6 review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
- [x] Final review: opencode@fireworks-ai/accounts/fireworks/models/minimax-m4
