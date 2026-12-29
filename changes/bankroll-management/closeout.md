# Close-out

## Overview

### Before

```mermaid
flowchart LR
  HDR["Top header: Theme, Report a bug, Avatar"]
  WAG["Log wager & Pick tray: last stake or $10"] --> DB[("Logged wagers, no timestamps")]
  DB --> RB["Record Book dollar P/L"]
```

### After

```mermaid
flowchart LR
  HDR["Top header: Theme, Bankroll balance pill, Avatar"] -->|"GET /bankroll"| BR["/bankroll screen"]
  PROF["/me Bankroll card"] --> BR
  BR --> SVC["bankroll.Service"]
  WAG["Log wager & Pick tray: suggested stake + soft heads-ups"] --> SVC
  SVC --> MATH["Pure Go: reconciliation, sizing, limits"]
  DB[("bankroll_settings, bankroll_entries, wagers + timestamps")] --> SVC
  DB --> RB["Record Book dollar P/L (no bankroll reads)"]
```

## Consequences

- **Easier:** Each player has one private balance across all groups, reconciled automatically from logged wagers; no
  more tracking stakes in a separate note.
- **Easier:** Stake sizing and limit awareness show up right where bets are made (Log wager and pick tray) with one-tap
  fill, and every control is deterministic plain Go with no money handling or blocking.
- **Easier:** Signed-in page assembly goes through one `Dependencies.buildPage` seam, so the header balance pill and
  privacy guard live in one place instead of three page builders.
- **Harder:** Sizing and limit formulas exist in both Go and `web/static/app.js` for live previews; changing one side
  without the other drifts server copy from the preview.
- **Harder:** Header space is tighter at phone width now that the balance pill shares the bar with Theme and Avatar.
- **Revisit:** Whether any of the duplicated preview logic should be server-rendered or fixture-tested for parity.
- **Revisit:** Per-book or per-group bankrolls if players ask; the current model is one bankroll per person.

## Alternatives considered

- **Strict Kelly criterion:** Rejected because vigged retail parlays mostly return `$0`, which reads as a +EV scold
  rather than a friendly suggestion. Kelly-inspired variance scaling gives smooth, nonzero stakes.
- **Purely manual bankroll:** Rejected because players already log club wagers; ignoring settled and in-play wagers
  would make balances stale and double bookkeeping. Manual entries remain for outside bets and reloads.
- **Per-book or per-group bankrolls in v1:** Rejected as extra reconciliation work for friends tracking one weekend
  budget; can be layered on later.
- **A seventh bottom navigation tab:** Rejected because six tabs already crowd phone widths. The header balance pill
  keeps bankroll one tap away everywhere; the rarely used Report a bug button was removed instead.
- **One three-way Deposit/Withdraw/Set Balance form:** Split into a segmented Deposit/Withdraw form and a separate Set
  Balance form because the two actions post to different endpoints.

## Implementation notes

- The NFL season limit window shipped as a league-year boundary (March 1 ET of the latest known `weeks.season` through
  March 1 ET next year, falling back to the ET calendar year), not a week-count window. Horizon pacing still uses the
  week-count math (`18` regular season, `4` postseason), so season pacing and season limits can disagree slightly in
  what they call "the season."
- A graded slip's settled wager is excluded from the in-play loss hold so a winning ticket never triggers a loss-limit
  heads-up; spend limits are unaffected. Editing a slip still previews against usage with that slip's own wager removed.
- Only wagers created at or after `tracked_since` reconcile, and wager timestamps come from wall-clock `time.Now()` in
  `UpsertWager`. Pre-0046 rows have empty timestamps and never enter a balance; editing an old wager preserves its
  original `created_at`.
- `DRAFT` slips are excluded from bankroll wagers, so uncommitted drafts never move balances or limits.
- `data-*` preview attributes are omitted whenever a heads-up cannot apply, so the server copy and JS preview stay
  silent together. Log wager computes fair probability over viewer-visible/own legs only, preserving Versus privacy.
- `data-html2canvas-src` now lives on the signed-in `<body>` because the bug-report trigger that used to carry it is
  gone; share-card PNG capture depends on that attribute staying on the body.
- The bankroll stage renders from `#bankroll-content` on mutations, and the header pill refreshes from
  `wager-saved`/`bankroll-updated` on `/bankroll/badge`; public and signed-out pages keep `Page.Bankroll` nil.

## Follow-ups

- Add shared table-driven fixtures (or move preview math server-side) so Go and `app.js` sizing/limit rounding cannot
  drift when formulas change.
- Align the NFL season horizon and season limit windows if players notice the week-count and March 1 boundary disagree
  late in the season.
- Layer per-book or per-group bankrolls behind the existing per-user ledger if requested; the schema and `Summary`
  currently assume one bankroll per user.
