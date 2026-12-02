# Task 1

## Done

- Added migration `internal/db/migrations/0027_slip_share_token.sql` adding nullable `share_token TEXT` to `slips` and unique partial index `idx_slips_share_token` on `slips(share_token) WHERE share_token IS NOT NULL`.
- Extracted `randomHexToken` in `internal/db/bugs.go` for 16-byte `crypto/rand` hex tokens and implemented `Store.EnsureSlipShareToken` and `Store.SlipByShareToken` in `internal/db/slips.go`.
- Added migration test `TestMigration0027SlipShareToken` (and updated schema version assertions to `27`) plus unit tests `TestEnsureSlipShareTokenIdempotentAndConcurrent` and `TestSlipByShareToken` in `internal/db/slips_test.go`.

## Deviations

- The design mentioned returning `ErrNotFound`, which does not exist in `internal/db`; `EnsureSlipShareToken` and `SlipByShareToken` wrap `ErrSlipNotFound` to match `SlipByID` and all other slip queries in `internal/db/slips.go`.

## Open issues

None.

## Next-phase notes

- `EnsureSlipShareToken(ctx, slipID)` returns the 32-char hex token and wraps `ErrSlipNotFound` if the slip ID does not exist.
- `SlipByShareToken(ctx, token)` returns the hydrated `Slip` (including `GameIDs` for `SlateScopeCustom`) and wraps `ErrSlipNotFound` for empty or unknown tokens.

## Commit

Add per-slip share tokens in db layer

Public share links need a stable, unguessable capability token per slip
that never changes under concurrent requests. Adding the nullable column,
partial unique index, and atomic store helpers lets handlers issue and
resolve `/s/{token}` links without exposing sequential slip IDs.
