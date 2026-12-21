---
slug: unified-market-catalog
status: implementing
created: "2026-12-21"
area: odds-and-refresh
complexity: medium
risk: medium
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
