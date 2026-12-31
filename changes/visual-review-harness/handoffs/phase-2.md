# Phase 2: Phase 2: Add the review command and the sandbox info route

## Done

### Task 2: Add sandbox-only `GET /dev/sandbox/info` in `cmd/server/sandbox.go` returning mode…

- Added sandbox-only `GET /dev/sandbox/info` to `sandboxRuntime.MountRoutes`, returning `mode`, `stage`, RFC3339 UTC `clock`, the four personas in fixed order, the `runtime/debug.ReadBuildInfo` build stamp, and a `fixtures` object.
- Added `internal/sandbox/showcase.go` with `ShowcaseFixture` (`path`, `provenance`, `note`) and `ShowcaseFixtures()`, currently returning an empty map for Phase 3 to populate.
- Added route-level coverage for the info JSON shape, unauthenticated redirect, stage/clock updates, and `no-store`, and listed `/dev/sandbox/info` in both outside-sandbox 404 route tests and the non-page GET route tables in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`.
- `good-vibes verify lint` passes with 0 issues; focused sandbox tests pass.

### Task 3: Add `scripts/phone-review.mjs` and the `phone-review` mise task with the flags, JSON…

- Added `scripts/phone-review.mjs` with `--fixture|--route`, `--viewport`, `--theme`, repeatable `--act`, `--clip`,
  `--out`, `--reuse`, and `--allow-stale`, returning one JSON object on stdout, a human summary on stderr, and a PNG at
  `tmp/phone-review/<screen>-<viewport>-<theme>.png` by default.
- Fresh runs build a new sandbox binary and surface build failures non-zero; reuse signs in, requires
  `GET /dev/sandbox/info`, refuses non-sandbox servers with "not a sandbox server" and any stage but `morning`, and
  checks the server revision against `git rev-parse HEAD` unless `--allow-stale` is passed.
- Added the `mise run phone-review` task and documented the command, Node 22+ requirement, blocked remote images, and
  reuse rules in `docs/guides/local-dev.md`; named it beside the audit in `docs/concepts/phone-ui.md`.
- Smoke-tested fresh capture with actions and clip, reuse against a live sandbox, stale-revision refusal and
  `--allow-stale`, unknown-fixture cleanup, and `good-vibes docs lint` (0 errors).

### Phase review fix

- A fresh run no longer wraps a failing `GET /dev/sandbox/info` as "not a sandbox server"; only `--reuse` does, and a fresh run throws the plain status and body error.
- Added `GET /dev/sandbox/info` to the sandbox-only route table in `docs/reference/routes.md`.
- Made the `docs/guides/local-dev.md` examples runnable today with `--route /build` and no research-only clip, and noted that named fixtures arrive with the research showcase and `--fixture` prints `available: none (use --route)` until then.

## Deviations

### Task 3

- The review JSON includes a top-level `freshness` field (`current`, `stale`, or `unverified`) beyond the sketched
  shape, so the dirty-tree rule is printed machine-readably alongside `build.modified`. `data` is `null` for `--route`
  because only named fixtures carry provenance and a note.

## Open issues

### Task 3

- `GET /dev/sandbox/info` is mounted by `sandboxRuntime` only; `cloneRuntime` does not mount it, so `--reuse` rejects a
  prod-clone server as "not a sandbox server" even though the design named clone servers. Adding the clone route was
  outside this task's touches.

## Next-phase notes

### Task 2

- `GET /dev/sandbox/info` is mounted with the other sandbox routes inside `RequireUser` and group scope, so the phone-review harness should sign in first and then fetch it; a signed-out request redirects to `/login` with 302.
- Response shape: `mode` is `"sandbox"`, `stage` is the stage ID, `clock` is `state.Now` in RFC3339 UTC, `personas` are `{id, email, name}` in `sandbox.Personas()` order, `build` is `{revision, modified, goVersion}` from `vcs.revision`, `vcs.modified`, and `BuildInfo.GoVersion` (falling back to `runtime.Version()`), and `fixtures` comes from `sandbox.ShowcaseFixtures()`.
- Phase 3 should fill `ShowcaseFixtures()` in `internal/sandbox/showcase.go`; the metadata type and `sandbox.Provenance` JSON shape are already in place.
- The endpoint sets `Cache-Control: no-store` and uses `writeJSON` for `application/json`.

### Task 3

- Fixture resolution reads `info.fixtures[name]` (`path`, `provenance`, `note`) from `sandbox.ShowcaseFixtures()`;
  Phase 3 only needs to populate that map for `--fixture research-crowded` and `--fixture research-wide-markets` to
  resolve and to appear in the JSON `data` object.
- `--route` screen names are slugs of the path without query/hash (for example `/build/players/1?x=1` becomes
  `build-players-1`).

### Phase review fix

- The local-dev examples should gain the `research-crowded` fixture example once the research showcase ships.

## Files touched

- `cmd/server/navigation_test.go`
- `cmd/server/sandbox.go`
- `cmd/server/sandbox_test.go`
- `docs/concepts/phone-ui.md`
- `docs/guides/local-dev.md`
- `docs/llms.txt`
- `docs/reference/routes.md`
- `internal/sandbox/showcase.go`
- `internal/web/engagement_test.go`
- `mise.toml`
- `scripts/phone-review.mjs`

## Run log

- Mode: 
- Checkpoints: task-2, task-3, phase-2-review-2
- Verify: verify passed: gv-fix changed: docs/guides/local-dev.md, generate reused, mod reused, lint reused, test reused, betterleaks 0s; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 1
