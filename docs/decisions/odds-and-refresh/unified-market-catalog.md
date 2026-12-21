---
id: adr-unified-market-catalog
title: Unified market catalog
type: decision
summary: Introduce a pure, zero-I/O market catalog module with no internal dependencies and migrate all nine consuming packages to read market metadata, provider mappings, and stat extraction from it.
area: odds-and-refresh
touched:
    - internal/analyzer
    - internal/board
    - internal/db
    - internal/eval/picks
    - internal/grader
    - internal/ingest/odds
    - internal/market
    - internal/progress
    - internal/sandbox
    - internal/seed
    - internal/web
closed: "2026-12-21"
---

# Unified market catalog

## Context

Every market the app supports—four game and team markets plus 23 player prop markets—is currently defined across more
than 15 hand-maintained switch statements and maps spread across nine packages. The database layer owns player-market
detection and short labels. The odds client owns canonical constants, Parlay API request lists, alias maps, and Odds API
enrichment keys. The grader owns box-score stat mapping. The pick board owns chip categories, section headings, display
rank, and prominence scales. The analyzer owns defense EPA splits and its own player-prop list. Live progress owns
progress-bar segment units. The web layer owns a second copy of display rank, inferred positions, protection
eligibility, and research market lists. The seed loader and external picks backtester each keep their own market lists
and validators.

That scatter has already caused silent drift. When 14 new player prop markets were added recently, the analyzer's
player-prop check kept only 7 of the 23 player markets. As a result, the Construction linter silently misses duplicate
selections, duplicate player milestones, and opposite-side conflicts on all 14 newer prop markets—passing completions,
attempts, interceptions, passing plus rushing yards, longest rush, rushing touchdowns, targets, longest reception,
receiving touchdowns, field goals made, extra points made, sacks, solo tackles, and tackles plus assists. Every future
market addition or tweak risks repeating the same silent omission.

## Goals and non-goals

**Why now:** The active silent bug in the Construction linter affects 14 live markets today, and maintaining 15+ copies
of the same 27-market catalog makes every market-level change slow and error-prone.

**Goals:**

- Establish one pure, zero-I/O market catalog module as the single source of truth for every supported game, team, and
  player prop market: canonical identifiers, market kind, board category, short and section labels, display rank,
  prominence scale, progress segment unit, opposing defense EPA split, inferred player position, protection eligibility,
  provider request/alias/enrichment mappings, and box-score stat extraction.
- Fix the active Construction linter drift so all 23 player prop markets participate in duplicate-selection,
  duplicate-milestone, and opposite-side checks.
- Replace duplicate market switches across the database layer, odds client, grader, analyzer, pick board, live progress,
  web layer, seed loader, and external picks backtester with catalog lookups.
- Guard the catalog with a completeness test so adding a market in one place guarantees every required attribute is
  present.

**Non-goals:**

- Adding, removing, or renaming any supported market, or changing how markets are stored in SQLite.
- Changing The Odds API's 10-market per-event fallback list, excluding or including new markets in Odds API enrichment,
  or changing credit spend in any way.
- Moving statistical live-probability model parameters (variance coefficients, monotonicity flags, or game-script
  multipliers) or analyzer pricing baselines (typical hold estimates) out of the packages that own those models.
- Changing any UI copy, sort order, or external CSV format.

## Decision

Introduce a pure, zero-I/O market catalog module with no internal dependencies and migrate all nine consuming packages
to read market metadata, provider mappings, and stat extraction from it.

### Before

```mermaid
flowchart TD
  DB["Database layer<br/>player check, short labels"]
  ODDS["Odds client<br/>aliases, request lists, API keys"]
  GRADER["Grader<br/>box-score stat switch"]
  ANALYZER["Analyzer<br/>EPA splits, stale 7-market prop list"]
  BOARD["Pick board<br/>categories, headings, rank, prominence"]
  PROGRESS["Live progress<br/>segment units"]
  WEB["Web layer<br/>duplicate rank, position, protection"]
  SEED["Seed &amp; external picks<br/>market validators &amp; lists"]

  ANALYZER -.->|"silently misses 14 props"| DRIFT["Construction linter drift"]
```

### After

```mermaid
flowchart TD
  CATALOG["Market catalog<br/>(pure, zero-I/O single source of truth)"]
  DB["Database layer"] --> CATALOG
  ODDS["Odds client"] --> CATALOG
  GRADER["Grader"] --> CATALOG
  ANALYZER["Analyzer<br/>(all 23 props linted)"] --> CATALOG
  BOARD["Pick board"] --> CATALOG
  PROGRESS["Live progress"] --> CATALOG
  WEB["Web layer"] --> CATALOG
  SEED["Seed &amp; external picks"] --> CATALOG
```

This beats three obvious alternatives:

- **Housing the catalog in the database layer:** Forces pure packages like the odds client, analyzer, and grader to
  couple further to persistence types and pulls provider alias knowledge into the storage package.
- **Keeping scattered switches with a cross-package sync test:** Catches only the specific functions someone remembers
  to test and still leaves 15+ places to edit for every market change.
- **Generating Go code from a YAML catalog:** Adds build-step friction and indirection for a small, static 27-market
  table that Go compiles and type-checks directly.

`complexity` is `medium` because the refactor spans nine packages across ingestion, grading, analysis, display, and
evaluation while requiring careful preservation of provider alias keys, enrichment exclusions, and display order.

`risk` is `medium` because a mistake in provider alias resolution or Odds API fallback filtering could silently drop
props or spend extra odds credits against the monthly cap, where automated coverage relies on unit tests and mock
payloads rather than live provider calls.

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
