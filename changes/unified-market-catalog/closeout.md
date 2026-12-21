# Close-out

## Overview

All market metadata, provider mappings, and box-score stat formulas now live in a single stdlib-only `internal/market` catalog. Nine target packages plus the sandbox replay registry read from it, closing the 14-market drift in the Construction linter.

### Before

```mermaid
flowchart TD
  DB["internal/db<br/>player check, short labels"]
  ODDS["internal/ingest/odds<br/>constants, aliases, API keys"]
  GRADER["internal/grader<br/>box-score stat switch"]
  ANALYZER["internal/analyzer<br/>EPA splits, stale 7-market prop list"]
  BOARD["internal/board<br/>categories, headings, rank, prominence"]
  PROGRESS["internal/progress<br/>segment units"]
  WEB["internal/web<br/>duplicate rank, position, protection"]
  SEED["internal/seed &amp; eval/picks<br/>validators &amp; lists"]
  SANDBOX["internal/sandbox<br/>hardcoded 51-key props URL"]

  ANALYZER -.->|"silently misses 14 props"| DRIFT["Construction linter drift"]
```

### After

```mermaid
flowchart TD
  CATALOG["internal/market<br/>(pure, stdlib-only, zero-I/O)"]
  DB["internal/db<br/>thin forwarding wrappers"] --> CATALOG
  ODDS["internal/ingest/odds<br/>re-exported constants &amp; lookups"] --> CATALOG
  GRADER["internal/grader<br/>BoxStats adapter"] --> CATALOG
  ANALYZER["internal/analyzer<br/>all 23 props linted"] --> CATALOG
  BOARD["internal/board"] --> CATALOG
  PROGRESS["internal/progress"] --> CATALOG
  WEB["internal/web"] --> CATALOG
  SEED["internal/seed &amp; eval/picks"] --> CATALOG
  SANDBOX["internal/sandbox"] --> CATALOG
```

## Consequences

- **Easier:** Adding or changing a market now happens in one `Spec` entry in `internal/market`. `catalog_test.go` enforces completeness, unique IDs, ranks, and aliases, the exact 10-market Odds API fallback list, and `TARGETS` exclusion.
- **Easier:** Duplicate-selection, duplicate-milestone, and opposite-side Construction linter checks now cover all 23 player prop markets via `market.IsPlayer`.
- **Easier:** Sandbox replay URLs read `market.ParlayPropsRequestParam()` directly instead of duplicating the 51-key filter string.
- **Harder:** Callers importing `internal/market` cannot name local variables or parameters `market` without shadowing the package.
- **Harder:** `OddsAPIFallbackKeys()` and `ParlayPropsRequestParam()` emit keys in `DisplayRank` order rather than the old hand-ordered strings, so literal query-string tests must match catalog order.
- **Revisit:** Thin forwarding wrappers and constant aliases remain in `internal/db`, `internal/ingest/odds`, `internal/analyzer`, and `internal/eval/picks`. They kept this diff focused, but they are extra indirection until removed.

## Alternatives considered

- **Housing the catalog in `internal/db`:** Rejected because it would couple pure packages (`odds`, `analyzer`, `grader`) further to persistence and pull provider alias knowledge into storage.
- **Keeping scattered switches with a cross-package sync test:** Rejected because it only catches the specific functions someone remembers to test and still leaves 15+ edit sites per market change.
- **Generating Go code from a YAML catalog:** Rejected because it adds build-step friction and indirection for a small, static 27-market table that Go compiles and type-checks directly.
- **Importing `espn.PlayerBoxStats` into `internal/market`:** Rejected because `internal/ingest/espn` contains HTTP fetchers and parsers. Using a pure `market.BoxStats` value struct keeps `internal/market` stdlib-only and zero-I/O while keeping stat formulas inside the catalog.
- **Moving live-probability and pricing parameters (`progress.propSpecs`, `analyzer.baselineHold`) into `internal/market`:** Rejected because variance coefficients, monotonicity flags, game-script multipliers, and baseline hold estimates are model parameters owned by their engines, not shared catalog metadata.
- **Removing existing `db`, `odds`, `analyzer`, and `eval/picks` wrappers and aliases:** Deferred to avoid churn in untouched callers and keep the migration diff focused.

## Implementation notes

- **Sandbox replay registry was missed in the original plan:** `internal/sandbox/registry.go` duplicated the 51-key Parlay API markets query string in `week9PropMarkets`, outside the nine planned packages. Switching to `DisplayRank` order exposed the duplicate, and the final fix replaced it with a direct call to `market.ParlayPropsRequestParam()`.
- **Query key ordering changed, sets did not:** `OddsAPIFallbackKeys()` and `ParlayPropsRequestParam()` emit the exact same 10 fallback keys and 51 Parlay API request keys as before, sorted by `DisplayRank`.
- **Unexported `market*` constants kept in `internal/analyzer`:** Preserved as aliases to `market.*` so untouched analyzer files did not need unrelated churn.
- **Credit and storage invariants unchanged:** `TARGETS` remains excluded from Odds API enrichment (`OddsAPIKey == ""`), the Odds API fallback remains pinned to the same 10 markets, and SQLite schema and stored market strings are unchanged.
- **Parameter shadowing:** Migrated functions that named a parameter or loop variable `market` were renamed (`marketType`, `mkt`, `marketID`, `m`) to avoid shadowing the imported `internal/market` package.

## Follow-ups

- Remove the forwarding wrappers in `internal/db` (`IsPlayerMarket`, `MarketLabel`) and the constant alias blocks in `internal/ingest/odds`, `internal/analyzer`, and `internal/eval/picks` so callers reference `internal/market` directly.
- Audit any remaining test fixtures or mock URLs that hardcode Parlay API or Odds API market query strings and switch them to `market.ParlayPropsRequestParam()` or `market.OddsAPIFallbackKeys()`.
