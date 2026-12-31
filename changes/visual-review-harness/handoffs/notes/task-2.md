## Done

- Added sandbox-only `GET /dev/sandbox/info` to `sandboxRuntime.MountRoutes`, returning `mode`, `stage`, RFC3339 UTC `clock`, the four personas in fixed order, the `runtime/debug.ReadBuildInfo` build stamp, and a `fixtures` object.
- Added `internal/sandbox/showcase.go` with `ShowcaseFixture` (`path`, `provenance`, `note`) and `ShowcaseFixtures()`, currently returning an empty map for Phase 3 to populate.
- Added route-level coverage for the info JSON shape, unauthenticated redirect, stage/clock updates, and `no-store`, and listed `/dev/sandbox/info` in both outside-sandbox 404 route tests and the non-page GET route tables in `cmd/server/navigation_test.go` and `internal/web/engagement_test.go`.
- `good-vibes verify lint` passes with 0 issues; focused sandbox tests pass.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- `GET /dev/sandbox/info` is mounted with the other sandbox routes inside `RequireUser` and group scope, so the phone-review harness should sign in first and then fetch it; a signed-out request redirects to `/login` with 302.
- Response shape: `mode` is `"sandbox"`, `stage` is the stage ID, `clock` is `state.Now` in RFC3339 UTC, `personas` are `{id, email, name}` in `sandbox.Personas()` order, `build` is `{revision, modified, goVersion}` from `vcs.revision`, `vcs.modified`, and `BuildInfo.GoVersion` (falling back to `runtime.Version()`), and `fixtures` comes from `sandbox.ShowcaseFixtures()`.
- Phase 3 should fill `ShowcaseFixtures()` in `internal/sandbox/showcase.go`; the metadata type and `sandbox.Provenance` JSON shape are already in place.
- The endpoint sets `Cache-Control: no-store` and uses `writeJSON` for `application/json`.

## Commit

feat(sandbox): add sandbox info endpoint

The phone review command needs a sandbox-only source for the active stage, personas, build stamp, and fixture paths so it can refuse a stale or non-sandbox server before opening a page.
