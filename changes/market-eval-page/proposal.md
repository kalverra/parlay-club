---
slug: market-eval-page
status: implementing
created: "2026-12-08"
summary: Add an authenticated Market-wide eval page backed by a server-cached calibration, price-tag, synthetic parlay-grade, and linter report, linked subtly from the Record Book, Profile, and Grading guide.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-09T01:22:59Z"
area: evals
complexity: medium
risk: medium
---

# Market-wide eval page and calibration charts

## Context

Today, the Record Book shows a group's own **How the grades held up** summary, while market-wide Hit-chance calibration,
Price-tag efficiency, Construction linter correlations, and policy backtests only exist in an offline CLI. Because one
friend group settles only a few dozen slips a season, members have no way in the app to see how the platform's math
holds up at NFL-slate scale—or whether `A`–`B` Parlay grades actually pay better and carry less vig than `D`–`F` builds.

Earlier eval screens (`/docs/evals` and `/analyzer/results`) were retired to `301 Moved Permanently` redirects to
`/docs/grading`, leaving no in-app place to inspect empirical results or phone-friendly charts.

```mermaid
flowchart LR
  GroupSlips["Group settled slips"] --> RecordBook["Record Book (This Group)"]
  Archive["Archived pre-kickoff odds + NFL outcomes"] --> OfflineCLI["Offline CLI only (no web UI)"]
```

## Goals and non-goals

**Why now:** Clean-slate grading and the market-wide eval engine are both in place. Surfacing cached, full-slate results
with simple phone-first charts closes the transparency loop for curious members without adding predictive complexity or
manual weekly refreshes.

**Goals:**

- Keep the Record Book's **How the grades held up** section clearly scoped to **This group**, and add a subtle link
  (such as *"See how the math held up across the NFL"*) from the Record Book, Profile, and Grading guide to a dedicated,
  authenticated **Market-wide eval** page on a fresh route that does not collide with the retired `301` paths.
- Extend the market-wide eval engine with **deterministic seeded synthetic parlays** (fixed weekly samples of 2–6 leg
  cross-game and same-game builds graded `A`–`F` through the live analyzer) alongside existing policy backtests, so
  Parlay grades can be audited on ticket hold, payout efficiency, and flat-unit ROI without combinatorial explosion.
- Render simple, phone-first inline SVG charts (Hit-chance calibration curves, Price-tag and Parlay-grade ROI/hold bars,
  and linter lift tables) with explicit sample-size and overlapping-leg variance context, plus clean empty/sparse states
  for Week 1 and sandbox mode.
- Refresh the market-wide eval snapshot automatically on the server during background refresh whenever settled games,
  weekly player stats, or analyzer/eval logic change, persisting the snapshot in SQLite and memory so page loads stay
  instant across Cloud Run cold starts without blocking live requests.
- Keep the offline CLI for local ad-hoc audits and CI fixture tests.

**Non-goals:**

- Showing other groups' private slips, wagers, or member names on the market-wide page.
- Exhaustively enumerating every possible multi-leg parlay combination (intractable at 3+ legs and dominated by
  overlapping legs).
- Redesigning or adding charts to the group Record Book in this change.
- Running full-slate archive scans synchronously on user HTTP requests.
- Adding client-side JavaScript charting libraries, ML models, +EV / Vegas-beating claims, new scheduled jobs, or
  external API calls.

## Decision

Serve an authenticated **Market-wide eval** page backed by a SQLite-and-memory cached report (including deterministic
seeded `A`–`F` synthetic parlay evaluation), refreshed automatically in background refresh when underlying data or
analyzer logic changes, and linked subtly from the Record Book, Profile, and Grading guide.

### Before

```mermaid
flowchart LR
  User["Member"] --> RecordBook["Record Book (This Group only)"]
  Archive["Archived Odds + Outcomes"] --> OfflineCLI["Offline CLI only"]
```

### After

```mermaid
flowchart LR
  User["Member"] --> RecordBook["Record Book (This Group)"]
  RecordBook -. "Subtle eval link" .-> EvalPage["Market-wide Eval Page [new]"]
  Profile["Profile & Grading Guide"] -. "Subtle eval link" .-> EvalPage
  Archive["Archived Odds + Outcomes"] --> Refresh["Background Refresh [updated]"]
  Refresh -->|"on settled games, stats, or version change"| EvalCache["SQLite + Memory Eval Snapshot [new]"]
  EvalCache --> EvalPage
  Archive --> OfflineCLI["Offline CLI (local audits) + CI fixtures"]
```

**Why server-cached via background refresh instead of offline-only or pre-push snapshots:** Keeping the runner strictly
offline (as decided earlier) means someone—or an external job with production replica credentials—must restore the
Litestream database, run the CLI, and commit/deploy or upload a fresh snapshot after every Sunday slate and mid-week
stats update. Running the read-only scan inside existing background refresh only when the data watermark (settled games
and weekly stats) or analyzer/eval version changes keeps numbers fresh automatically with zero new scheduled jobs, zero
external API calls, and no manual deploys.

**Why SQLite + memory cache instead of memory-only or synchronous lazy compute:** Persisting the small JSON snapshot in
SQLite lets the page stay instant after Cloud Run scale-to-zero cold starts (with only ~1–2 tiny writes per week to
Litestream), while computing it off the request path avoids blocking the single SQLite connection during live traffic.

**Why deterministic seeded parlay sampling instead of exhaustive combinations:** A full NFL slate has hundreds to over a
thousand canonical legs, so exhaustive 3–6 leg combinations run into millions or billions per week and mostly repeat the
same legs. A fixed, seeded weekly sample across 2–6 leg cross-game and same-game builds keeps runtime fast,
reproducible, and honest about effective sample size, while testing whether `A`–`B` grades truly carry lower ticket hold
and better payout efficiency than `D`–`F` grades.

**Why inline server-rendered SVG charts:** Pure HTML/SVG charts require zero external scripts, inherit the semantic
theme tokens, and stay legible at phone width.

`complexity: medium` fits because the work spans deterministic synthetic parlay sampling in the eval engine, watermark-
and version-keyed snapshot caching across SQLite and background refresh, and phone-first SVG rendering with cross-page
links. `risk: medium` fits because the change introduces an archive-wide read path on a single-connection SQLite
instance and new responsive SVG layouts whose visual quality at phone width is only partially covered by automated
tests.
