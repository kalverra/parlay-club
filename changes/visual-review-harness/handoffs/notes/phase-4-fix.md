# Phase 4 fix

## Done

- `scripts/phone-audit.mjs` now throws when `/dev/sandbox/info` returns no fixtures or is missing `research-crowded` or `research-wide-markets`, so research coverage cannot silently disappear.
- `scripts/phone-harness.mjs` fails when the research market strip has no chips or the research sheet has no correlated rows, instead of iterating empty collections.
- Removed the `data-strip-scrollable` failure from research validation and kept `scrollable` as a measurement only.
- Updated the `scripts/phone-audit.mjs` header comment to name the showcase research geometry checks.

## Deviations

None.

## Open issues

- `GET /dev/sandbox/info` is still mounted only by `sandboxRuntime`, not `cloneRuntime`, so `--reuse` still rejects a prod-clone server as "not a sandbox server" even though the design named clone servers. That remains outside this phase's touches.

## Next-phase notes

- `node scripts/phone-audit.mjs` prints the same 96-check line across 16 routes, 3 viewports, and themes paper-turf, almanac after the fix.

## Commit

fix(audit): fail loudly on missing research data

Research geometry checks could pass vacuously when the showcase fixtures were absent or the correlated rows and market chips rendered nothing, and the scrollable attribute gate enforced an undocumented rule. The audit now requires both showcase fixtures and fails on empty research collections.
