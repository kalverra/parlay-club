---
id: local-dev
title: Local development
type: guide
summary: Start the app with hot reload, preview holiday themes, run the offline Sunday sandbox or a prod clone, review one phone screen, and set up the git hooks.
tags: [development, mise, air, tailwind, server, sandbox, clone, offline, holiday, theme, preview, phone-review]
budget:
  max_lines: 410
  reason: The guide is the one place that names every way to run the app locally (hot reload, the Sunday sandbox, phone review, the phone view, the prod clone, and the client build and gates), and each needs its own short section.
---

# Local development

## Before you start

Install [mise](https://mise.jdx.dev) and run every command from the repo root. mise reads `mise.toml` and pins the Go
toolchain, Node 24, `golangci-lint`, the Tailwind CLI, and the air dev runner, so there is nothing to install by hand.

## Start the app

```sh
mise run dev
```

That command installs the missing tools on the first run, regenerates `web/static/app.css`, builds the server, and
starts it. Once `/healthz` answers, it opens the app in Chrome. If Chrome is not installed it uses your default browser;
with no desktop opener it prints the URL instead. The browser opens once per run, so rebuilds do not open more tabs.
Leave it running while you edit.

Dev defaults set `APP_ENV=dev`, port 8080, and the database at ./data/parlay.db. Override any of them with an
environment variable, for example `PORT=9000 mise run dev`, which opens port 9000. The full list is in
[Configuration](../reference/config.md).

With no Google values set, the app opens on `/login` with a "Sign in without Google (dev)" link. Click it, enter any
email, and optionally a name, and the group list loads. The dev form calls the same sign-in code as Google: a new person
gets a "Me" group in the same transaction. See [Access](../concepts/access.md) for the session and the cookies.

Dev logs print as readable console lines; prod logs are JSON.

## Preview a holiday theme

Holiday themes show automatically only inside their Eastern date windows. To check one on any date, set
`HOLIDAY_PREVIEW` to `christmas` or `thanksgiving`:

```sh
HOLIDAY_PREVIEW=christmas mise run dev
# or against the sandbox data:
HOLIDAY_PREVIEW=christmas mise run sandbox
```

Every page paints in the previewed theme. Tapping the header theme button switches the holiday off for that browser and
cycles through the ordinary themes; tapping on past 90s Almanac brings the holiday back and clears `pc_holiday_off`.
Production rejects `HOLIDAY_PREVIEW`; see [Configuration](../reference/config.md).

## Run the Sunday sandbox

The sandbox is the same app running against a fixed week 9 Sunday. It replays saved provider responses instead of
calling out, so it needs no API keys and spends no Odds API credits.

```sh
mise run sandbox
# or, equivalently:
SUNDAY_SANDBOX=1 mise run dev
```

The hot-reload loop is unchanged. The differences are all in startup:

- The database is always ./data/sunday-sandbox.db. `DB_PATH` is ignored, so a sandbox run cannot touch the normal
  ./data/parlay.db.
- Startup skips history import and Google provider construction. The dev sign-in form is always on, even when `.env`
  holds Google values.
- Every ingest client points at `internal/sandbox`'s fail-closed replay transport. No request can reach a provider, and
  replayed calls never enter the response archive.
- A fresh sandbox runs the morning sync synchronously before it serves, so the slate, lines, and forecasts are there on
  the first page load. Later restarts restore the saved stage and scenario clock instead of rebuilding.

The scenario clock starts on the week 9 Sunday morning. Game pickers, kickoff locks, and the export card all read it, so
the app agrees with the data it shows. Auth cookies and SSE timers keep real time so sessions and open streams behave
normally.

### Sandbox controls

Sign in, then tap the stage/persona pill in the top bar (or open
[http://localhost:8080/dev/sandbox](http://localhost:8080/dev/sandbox) for the full-page view). The header pill opens a
bottom-sheet drawer (`GET /dev/sandbox/drawer`) on any screen so you can switch stages or personas in place without
leaving `/record`, `/build`, or `/slips/{id}`. Both the drawer and `/dev/sandbox` show the active stage, the scenario
time, who the browser is signed in as, and the active group, alongside the four stages and the four seeded people.

Tap **Phone view** in the drawer (or **Open phone view** on `/dev/sandbox`) to load the same screen in a 412 × 915 phone
frame (with a 360 × 800 compact floor preset) and Fit/1:1 scale. **Web view** in the frame toolbar or the drawer returns
to the same path at browser width.

The stage buttons post to `/dev/sandbox/stage`. Each one rebuilds the Sunday morning baseline first, so every button
works from any previous state, then runs the real refresh at that stage's clock:

- **Sunday morning** is the baseline (derived via `DeriveScoreboard`). The full week is scheduled, the shared slip is
  open, and every pick is pending.
- **Early loss** leaves Thursday final and puts the Madrid game in the third quarter with Cincinnati leading 31-17
  (Atlanta 17, Cincinnati 31, derived from its real Q1–Q3 linescores). It locks the shared slip and records a scripted
  `LOST` grade on Ada's Bengals pick. The other five picks stay pending, and the normal slip rules settle the slip
  `LOST` at once.
- **All clear** keeps Thursday and every Sunday game at their real Week 9 final scores and leaves the Monday night game
  scheduled (derived via `DeriveScoreboard`). Every shared member locks in, and all six picks are scripted `WON`, so the
  slip settles `WON`.
- **Sunday complete** serves the unedited real Week 9 final scoreboard so every Thursday, Sunday, and Monday game is
  final with its real score. The slip keeps its scripted wins, and no upcoming-game flow treats the week as Sunday
  morning.

The stage grades are manual scripted outcomes, not analyzer or score-derived results. A stage change removes and
recreates the seeded people, so the browser's real session and group cookies are reissued for the same persona. The
reset button is the same operation as the **Sunday morning** stage.

- Ada, Ben, and Cleo are in the shared **Sunday Sandbox** group. Each has two picks on the **Week 9 Sandbox** slip.
- Dex is the outsider. Dex has their own group, cannot see the shared slip, and gets the normal 404 on its URL.
- **Sign in as** posts to `/dev/sandbox/persona`. It calls the same sign-in code as `/dev/login`, then sets the real
  session and group cookies. Activity and grading name the person you chose, and the group switcher follows the same
  membership rules as any other browser.
- **Open shared invite** is the shared group's normal join link. Switching to Dex and opening it exercises the real
  invite flow; reset restores the outsider view.
- **Reset to Sunday morning** posts to `/dev/sandbox/reset`. It deletes every sandbox person, group, slip, pick,
  activity line, cache row, and manual edit, rebuilds the morning through the real services, and signs the browser back
  in as the same persona. It never touches ./data/parlay.db.

The controls page and its forms exist only while `SUNDAY_SANDBOX=1`. They sit inside the ordinary sign-in, group scope,
and HTMX CSRF checks, so a signed-out browser lands on `/login` and a plain form post is refused. In normal dev the
paths are not registered.

To start from a clean sandbox, stop the server and delete its file:

```sh
rm -f data/sunday-sandbox.db*
```

The normal dev database is separate, so that command never touches your own slips. Production rejects
`SUNDAY_SANDBOX=1`; see [Configuration](../reference/config.md).

## Review one phone screen

`mise run phone-review -- <flags>` captures one screen at one phone viewport and theme and returns a PNG plus JSON
measurements. It needs Node 24 (pinned in `mise.toml`) with global `WebSocket`, `Headers.getSetCookie`, and
`AbortSignal.timeout`, and the same Chrome binary as the audit (`CHROME_BIN` overrides discovery). The phone scripts are
TypeScript and run directly through Node's type stripping, with no install or build step.

```sh
mise run phone-review -- --scenario slip-history-lost --viewport reference
mise run phone-review -- --fixture research-crowded --viewport reference
mise run phone-review -- --route /build --viewport compact --act scroll:bottom
```

`--scenario <id>` picks a named review state from `GET /dev/sandbox/info` (for example `week-shared`, `week-solo`,
`slip-history-lost`, `live`, or `share-signed-out`). The sandbox resolves the scenario's stage, persona, group, path,
and IDs, so the command names the state it opens instead of relying on a hand-written URL. Unknown ids list the
available scenarios. Each scenario also declares its measurement blocks and any actions, which the review applies
automatically; signed-out scenarios open with no cookies. The full catalog and target resolvers are in
[Sandbox replay](../reference/sandbox-replay.md#review-scenarios). `--fixture <name>` picks a named showcase fixture
(`research-crowded` or `research-wide-markets`), and `--route <path>` opens any sandbox path. Route and fixture reviews
collect the `layout` block by default, so they still report squeezed, clipped, and low-contrast facts for screens
outside the catalog; scenario reviews use the blocks the catalog declares. For route and fixture reviews,
`--stage <id>`, `--persona <id>`, and `--group <sunday-sandbox|me>` override the sandbox's current stage, signed-in
persona, and active group; they are refused with `--scenario`, because the catalog already declares them.
`GET /dev/sandbox/info` publishes each persona's group scopes and ids. When `--persona` is set without `--group`, the
scope defaults to that persona's own default group: the shared group for shared personas and `Me` for the outsider.
Without `--persona`, the active group's scope is the default.

`--viewport` is `compact` (`360 × 800`), `reference` (`412 × 915`, default), or `large` (`448 × 997`); `--theme`
defaults to `paper-turf`. Repeat `--act <kind>:<target>` to apply `scroll:<selector|y|top|bottom>`, `click:<selector>`,
or `wait:<ms>` in order. `--clip <selector>` crops the PNG to one element, and `--out <path>` overrides the default
`tmp/phone-review/<screen>-<viewport>-<theme>.png`. `--full-page` captures the whole document with fixed and sticky
chrome temporarily set to `position: static` so headers, pick docks, and tab bars cannot cover content; it reports
`pageHeight` and cannot be combined with `--clip`.

The command prints one JSON object on stdout (screen, scenario, URL, viewport, theme, actions, stage, persona, group,
group id, build stamp, freshness, fixture or scenario provenance and note, measurements including `overflow` and
`scrollY`, clip rect, `fullPage` and `pageHeight`, and PNG path) and a short human summary on stderr. By default it
builds a fresh sandbox binary first and exits non-zero with the compiler output on a build failure, so a screenshot
never shows an old binary.

`--reuse <url>` skips the build and points at a running offline sandbox on a free port. It signs in, requires
`GET /dev/sandbox/info` to answer as a sandbox (a normal dev server fails with "not a sandbox server"), accepts any
stage, and compares the server's `vcs.revision` with `git rev-parse HEAD`, failing unless `--allow-stale` is passed. A
dirty build prints `build.modified` and `freshness: "unverified"` without failing.

Remote images stay blocked (`https://*`, `*espncdn.com*`) so runs are identical offline; screenshots show initials
fallbacks instead of portraits.

## Run a prod clone

The prod clone is the other offline sandbox. It rewinds a real production backup, so you can look at one week before,
during, and after its games with production's own people, slips, prices, and live chances.

```sh
mise run clone                     # newest nightly backup, builds every stage for week 2026216
mise run clone-serve STAGE=during  # serve one stage
```

`mise run clone` verifies the backup, writes `before.db`, `during.db`, and `after.db` under `data/prod-clone/`, and
prints the stage clocks and the synthetic address that signs in as each person. A clone run has no refresher, so it
cannot spend an API credit, send a push, or open a GitHub issue, and its clock stays frozen at the stage clock. The run
is writable; re-run `mise run clone` to reset a stage.

Pick a week with `WEEK=` and a dated backup with `./scripts/prod-clone.sh YYYY-MM-DD`. `mise run eval-report` computes a
market-eval snapshot from the newest verified backup for `EVAL_REPORT_FILE` without an API call. It migrates a throwaway
copy of the backup first, because the downloaded backup can predate migrations in your checkout and the eval command
reads it read-only. See [Prod clone](../reference/prod-clone.md) for what stays real, what is derived, and the limits.

### What reloads

Air reads `.air.toml` and watches Go files, templates, and static JS and CSS. Before every build it regenerates the
Tailwind CSS, then builds ./tmp/server and restarts it.

- **Go edit:** rebuild and restart, and the new behavior serves.
- **Template edit:** the CSS regenerates, the server restarts, and the page shows the change on reload. Templates also
  come from disk in dev, so the next request always sees the current file.
- **Static edit:** a change to `web/static/app.js`, HTMX, or the CSS input restarts the server so the embedded copy is
  fresh. Asset URLs carry a content hash, so the new URL busts the browser cache.
- **Client edit:** `web/client/` is not watched. Run `mise run client-build` or `go generate ./...`, which rewrites
  `web/static/app.js` and triggers the restart.
- **Generated output:** `web/static/app.css` is rewritten by the pre-build, so it stays out of the watcher. So do
  `data/`, `tmp/`, `docs/`, `changes/`, `plan/`, Markdown files, and test files.

Air waits two seconds after a burst of writes begins, drains the events that queued up, then rebuilds once. A save lands
in about two seconds. A long agent run that keeps writing rebuilds about once every two seconds, not once per write.

Any new generated file must be excluded from the watcher in `.air.toml`. If a generated output is watched, each build
triggers the next one forever. Add the file to `exclude_file`, or its directory to `exclude_dir`, and the watcher log
names the file that caused the loop.

If a build fails, air keeps the last good server running and prints the error. The next edit retries.

## Stop the app

Ctrl-C stops air and the server together, and removes `tmp/`. The server's normal shutdown path still runs.

## Set up the git hooks

```sh
mise run setup
```

That runs `lefthook install` and `npm ci`. On commit, hooks format, lint, and rebuild staged client files and re-stage
the results, beside the Go fixers and the security, spelling, shell, workflow, and Docker checks. On push, they run
`go test -short ./...`, the tooling typecheck and unit tests, and the client typecheck, lint, and unit tests. Hooks need
the npm dependencies, so run `setup` (or `mise run client-install`) before your first commit in a clone.

`mise run tooling-typecheck`, `tooling-lint`, `tooling-format`, and `tooling-test` check `scripts/`; the matching
`client-*` tasks check `web/client/`. `mise run client-build` bundles the client into `web/static/app.js`, and
`mise run client-behavior` runs the headless Chrome behavior suite. `tooling-install` and `client-install` refresh the
exact dev dependencies from `package-lock.json`.

CI runs the client typecheck, lint, format check, unit tests, and build in a `client` job, then fails if the rebuilt
`web/static/app.js` differs from the committed file. Its `lint` job installs Node and runs `npm ci` before
`go generate ./...`. Headless Chrome jobs (`client-behavior` and `phone-audit`) stay local and are not in CI or the
hooks.

## Run without hot reload

```sh
go run ./cmd/server
```

This starts the same server with no watcher. It is the right path when you only need the app running, or when air is in
the way. Template edits still show up on the next request, because dev reads `web/templates/` from disk. Go and static
edits need a restart. After a template change, run `go generate ./...` by hand to refresh the generated CSS and client
bundle.

## Build the CSS and client

Templates use Tailwind classes and the browser script is TypeScript under `web/client/`. Both outputs are committed:
`go generate ./...` runs the pinned Tailwind CLI, the icon generator, and esbuild, rewriting `web/static/app.css` and
`web/static/app.js`. Air regenerates only the CSS before its builds, so run `go generate ./...` (or
`mise run client-build` for the client alone) after changing templates or client. The repo's checks expect `go generate`
to leave no diff, so commit the outputs with your change.

```sh
go generate ./...                 # CSS, icons, and client bundle
mise run client-build             # client bundle only
```

`mise run client-build` bundles `web/client/main.ts` into the minified `web/static/app.js`; never edit that file by
hand. HTMX ships as written.

Stylesheet sources live under `web/tailwind/`. `input.css` is the entry file and imports focused files in a load-bearing
order: `fonts.css`, `tokens.css`, `themes.css`, `density.css`, the `components/` files, `motion.css`, and the
`overrides/` files. Edit the focused file that owns the rule, and keep the import order in `input.css` intact because it
controls cascade order.

## Sign-in

Sign-up is open. In dev, `SESSION_KEY` has a fixed value, so a fresh checkout starts without secrets and the dev form
lets any email in. Prod rejects a short session key and missing Google values; see
[Configuration](../reference/config.md).

Each sign-in starts a session that lasts 30 days. To start fresh, clear the site's cookies, use a private window, or
post to `/logout` (the shell has no sign-out link yet). Changing `SESSION_KEY` signs every browser out.

To test invites, sign in as one person, open `/groups`, copy the invite link, then sign in as someone else and open it.
See [Groups](../concepts/groups.md) for the join, reset, and leave rules.

### With real Google

To use the real Google flow locally, create a Web client and register the local redirect URI in the
[Google OAuth setup runbook](../runbooks/google-oauth-setup.md). Then start the server with the client values:

```sh
GOOGLE_CLIENT_ID="..." \
GOOGLE_CLIENT_SECRET="..." \
mise run dev
```

`BASE_URL` defaults to `http://localhost:8080`, which must match the registered redirect URI
`http://localhost:8080/auth/google/callback`. If you change `PORT`, change `BASE_URL` to match. With a client ID set,
`/dev/login` is not registered, so use the Google button.

## Database

The first start creates ./data/parlay.db and applies the migrations. `data/` is gitignored and excluded from the
watcher. Groups added `slips.group_id` by editing `0001_init.sql` in place, so a database created before groups existed
has the wrong shape. Delete it and let the migrations rebuild. To start over for any reason, stop the server and delete
it:

```sh
rm -rf data
```

## Benchmarks and profiling

Run the prod-scale benchmarks (`14` games, `15,500` odds rows, `2,100` roster rows) across `internal/board`,
`internal/db`, `internal/web`, and `internal/analyzer`:

```sh
mise run bench
```

That runs `go test -run='^$' -bench=. -benchmem ./internal/board ./internal/db ./internal/web ./internal/analyzer`,
including the board-signal loader (`BenchmarkLoadBoardSignals`). To focus on a single benchmark, pass `-bench` to
`go test` directly:

```sh
go test -run='^$' -bench=BenchmarkBuild -benchmem ./internal/board
```

### Compare a change before and after

A benchmark answers "did this change the cost of a request?" not "is this fast enough?". One run is noise, so take the
baseline before you touch code, rerun the identical commands after, and let `benchstat` compare the two. These cover the
tap paths (pick board, slate, detail, game tap, group list, group overview) and the signal loader:

```sh
# Before the change: six runs per benchmark, one line per run.
{
  go test -run='^$' -bench='Benchmark(PickBoard|PickSlate|PickDetail|PickResultsGameTap|Home|GroupWeek)$' \
    -benchmem -count=6 ./internal/web
  go test -run='^$' -bench='BenchmarkLoadBoardSignals$' -benchmem -count=6 ./internal/analyzer
} > "$TMPDIR/bench-before.txt"

# After the change: the same commands, same machine, same Go toolchain, into bench-after.txt.

benchstat "$TMPDIR/bench-before.txt" "$TMPDIR/bench-after.txt"
```

`-count=6` gives `benchstat` enough samples to report a median and a variation range; `mise run bench` runs each
benchmark once, which is right for a quick look. `mise install` provides `benchstat`. Record the commit, `go version`,
`GOOS/GOARCH`, and CPU model beside any numbers you keep, so a later reader can tell a real change from a different
machine. Put the summary in the PR description or the ADR.

Do not compare numbers across machines, Go versions, or a laptop on battery versus plugged in. Those move `ns/op` more
than most changes do. Production tap latency comes from Cloud Logging and the dashboard rather than this harness; see
[Client tap lookup](../runbooks/deploy.md#client-tap-lookup).

### Request phase timings (`Server-Timing`)

In non-prod (`APP_ENV` other than `prod`), every HTTP response except `/events` SSE streams includes a `Server-Timing`
header with `db`, `board`, `render`, and `total` durations in milliseconds. Check it in browser DevTools under
**Network > Timing**, or from the terminal:

```sh
curl -sI http://localhost:8080/healthz | grep -i server-timing
```

The server also logs every request with `duration_ms`, `db_ms`, `board_ms`, and `render_ms` (`WARN` at `>= 250ms`,
`DEBUG` otherwise), and logs SQLite operations in `Store.Tx`, `UpsertOdds`, and `OddsForWeek` at `WARN` when they take
`>= 100ms`.

### CPU and heap profiling (`pprof`)

`/debug/pprof/` is mounted in non-prod and returns `404` when `APP_ENV=prod`. Capture a 15-second CPU profile or inspect
the live heap while reproducing slow requests locally (for example, against `mise run sandbox` or a restored database):

```sh
go tool pprof -http=:6060 "http://localhost:8080/debug/pprof/profile?seconds=15"
go tool pprof -http=:6060 http://localhost:8080/debug/pprof/heap
```

## Check your work

```sh
curl -s localhost:8080/healthz   # prints ok
go generate ./...                # leaves no diff
golangci-lint run ./...
go test -race ./...
mise run tooling-typecheck
mise run tooling-lint
mise run tooling-format
mise run tooling-test
mise run client-typecheck
mise run client-lint
mise run client-format
mise run client-test
mise run client-build
mise run client-behavior   # headless Chrome, not in CI or the hooks
```

Every screen loads: after signing in, a person in one group lands on that group's week, which shows the create-slip form
until a slip exists. The hub's pick action opens the pick board, and `/games` redirects to the active group's week.
