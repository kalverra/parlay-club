## Done

- Exported `db.HistoricalQuote` and `db.FoldHistoricalLines` as the single closing-line fold and switched the archive backfill to use them, deleting the oddsync duplicate.
- Updated the backfill comment to say once per database gated by the persisted marker.
- Corrected docs: the player route no longer claims to render the bet-only expected-vs-actual callout, the schema describes the persisted-marker backfill rule, the data-refresh pass and staleness table cover `historical_lines` and its marker, and sandbox reset lists `historical_lines`.
- `go test -race ./...` and `good-vibes docs lint` pass.

## Deviations

- None.

## Open issues

- None.

## Next-phase notes

- Final gate passes; no further constraints.

## Commit

fix(research): unify closing-line fold and docs

The closing-line rule lived in both db and oddsync, and the docs described older backfill and player-callout behavior. Exporting one fold and aligning the docs keeps the snapshot, archive backfill, and reference material consistent.
