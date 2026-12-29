# Design: Run the browser code in tests

## Key decisions

**Approach:** Go tests drive headless Chrome with `chromedp` against the in-process sandbox app. A build tag keeps them
out of the normal test run, and CI runs them in their own job. Ruled out: Playwright, which needs a Node toolchain this
repo does not have, and a simulated page, which cannot run HTMX swaps or history for real.

**Touches:** New test files beside the sandbox tests in `cmd/server`, one test dependency, the lint config, CI, and
`mise.toml`. No app code changes unless a test finds a bug.

**Done when:** Breaking the pick revert or the live refresh in the browser script fails CI on a pull request, with a
screenshot attached.

## Context

- `openSandboxApp` in `cmd/server/sandbox_test.go` already boots the real templates, sign-in, group scope, and sandbox
  data on a test server with a temporary database. It serves no static files and wires no live stream, so no script runs
  today.
- The sandbox helpers are in package `main`, so the browser tests must be too.
- Non-GET requests need the `HX-Request` header, which HTMX sends.
- Pages ask Google for fonts and ESPN for logos. Tests must not depend on either.
- CI lists each job in a final `ci` job that decides the result. Actions are pinned in `actions.lock`.
- GitHub's Ubuntu runners ship with Chrome.
- The macOS command sandbox used by coding agents blocks Chrome from starting. This was seen on 2026-12-24.

## Approach

```mermaid
flowchart LR
  T["browser_test.go<br/>tag: browser"] --> C["headless Chrome<br/>390 x 844, touch"]
  T --> F["fault switch"]
  C --> F --> A["sandbox app<br/>+ static files + live stream"]
  T -->|"change a score, publish"| H["store and live hub"]
  H --> A
  C -.->|"blocked"| X["any other host"]
```

- **Harness:** split `openSandboxApp` so a test can add the static handler and a live stream on the same hub. Signing in
  sets the session cookies in the browser directly.
- **Fault switch:** a small handler wraps the app. A test can tell the next matching request to return 500 or drop the
  connection.
- **No network:** Chrome starts with a rule that resolves only `127.0.0.1`.
- **Waiting:** helpers wait for a condition on the page, with one shared time limit. No test sleeps.
- **Failures:** a cleanup step saves a screenshot and the page's HTML and console to a folder that CI uploads.
- **Finding Chrome:** `mise run test-browser` skips with a message when Chrome is missing. In CI a missing Chrome is a
  failure.

### First tests

| Test | Proves |
| ---- | ------ |
| Add, then remove a pick | The cell flips at once, the dock count follows, and the server agrees |
| A failed pick | A 500 puts the cell back and leaves the server unchanged |
| A dropped connection | Same, with no reply at all |
| A live score change | A published update changes the score without a reload |
| The pick sheet | Opens with fresh picks, closes, and can open again |
| Back | From a slip opened off This week, the Back button returns there without a loop |
| No script errors | Every main tab loads with an empty error console |

Text checks in `internal/web/static_test.go` go only when a browser test covers the same behavior. That is the instant
pick check and the pick dock check to start. The privacy and allowlist checks stay.

## Verification

- For each test, break the matching line in `app.js` and confirm that test fails. List these in the handoff.
- Run the set 20 times in a row, locally or in CI, with no failure.
- The CI job finishes in under three minutes, counting the build.
- `go test ./...` runs none of this and takes no longer than before.
- Pull the network cable, or its equivalent: the set still passes.

## Risks

- **Flaky tests** would teach people to ignore CI. The 20-run check is the bar for merging, and a test that flakes later
  is fixed or removed the same week.
- **Chrome updates** on the runner can change behavior. The job prints its version, so a sudden failure is easy to
  place.
- **False comfort about iPhones.** Chrome is not Safari. The guide says so, and push and install still need a real
  phone.
- **Agents cannot run these in their sandbox.** Workers need a person or CI to run them, so the handoff must show a real
  run.

## TODO

### Phase 1: The harness and the pick tests

Complexity: medium (the sandbox, the stream, and the browser must agree on when a page is ready)

Risk: low (test code only, and failures are loud)

- [ ] Add the tagged harness, the fault switch, and the mise task, with the add and remove, failed pick, and dropped
      connection tests. Teach the linter the `browser` tag, and drop the instant pick text check.

### Phase 2: The rest, in CI

Complexity: medium (live updates and history depend on timing)

Risk: low (adds a CI job without changing the app)

- [ ] Add the live score, pick sheet, Back, and script error tests, and drop the pick dock text check.
- [ ] Add a CI job with uploads on failure and list it in the final `ci` job. Describe the tests, and what they do not
      cover, in `docs/guides/local-dev.md`.
