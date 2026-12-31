## Done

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

## Deviations

- The review JSON includes a top-level `freshness` field (`current`, `stale`, or `unverified`) beyond the sketched
  shape, so the dirty-tree rule is printed machine-readably alongside `build.modified`. `data` is `null` for `--route`
  because only named fixtures carry provenance and a note.

## Open issues

- `GET /dev/sandbox/info` is mounted by `sandboxRuntime` only; `cloneRuntime` does not mount it, so `--reuse` rejects a
  prod-clone server as "not a sandbox server" even though the design named clone servers. Adding the clone route was
  outside this task's touches.

## Next-phase notes

- Fixture resolution reads `info.fixtures[name]` (`path`, `provenance`, `note`) from `sandbox.ShowcaseFixtures()`;
  Phase 3 only needs to populate that map for `--fixture research-crowded` and `--fixture research-wide-markets` to
  resolve and to appear in the JSON `data` object.
- `--route` screen names are slugs of the path without query/hash (for example `/build/players/1?x=1` becomes
  `build-players-1`).

## Commit

feat(phone): add single-screen review command

The audit's plumbing is shared now, so one screen can be reviewed without a one-off script or a screenshot from a stale binary. The command returns a PNG plus JSON measurements and refuses a non-sandbox, non-morning, or stale reused server.
