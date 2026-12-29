---
id: export
title: Export
type: concept
summary: How a locked slip turns stored sportsbook deep links into a one-tap combined DraftKings or FanDuel link, with per-leg taps, a manual list, and copy text for every pick that has no link.
tags: [export, sportsbook, fanduel, draftkings, deep-links, links, combined-links, locking, manual-legs, copy, sse, the-odds-api]
---

# Export

## Overview

A finalized (`LOCKED`) slip shows an export section. It offers DraftKings and FanDuel. When a book has two or more
linked picks, one tap opens them all in that book's betslip across any number of games; otherwise it lists one tap per
pick. A plain list holds every pick that needs adding by hand, and the whole slip copies as text. On a pre-kickoff
locked slip, the export section sits as the shaded bottom footer of the unified ticket card inside `#slip-panel`; in
Live mode it moves inside the collapsed secondary details drawer. The app still only tracks bets; the person places them
at their own book. Nothing here places a bet or moves money.

```mermaid
flowchart LR
  Stored["Stored odds & links"] --> Plan["export.Plan (BookPlan)"]
  Plan -->|"2+ linked legs"| Combined["One combined tap"]
  Plan -->|"1 linked leg or missing sid"| PerLeg["Per-leg taps"]
  Plan -->|"Missing link or started"| Manual["Manual list + copy text"]
```

## Where the links come from

Both game-lines calls send `includeLinks=true&includeSids=true`. Each eligible outcome then arrives with a link and a
selection ID (`sid`), and each bookmaker block carries its own event ID (`event_sid`). The odds client maps them onto
`odds.link`, `odds.sid`, and `odds.event_sid`. Refresh writes all three in the same upsert as price, so a link is as
fresh as the price beside it. A book that returns no link stores NULL, which is normal. See
[Data sources](../reference/data-sources.md) and [Database schema](../reference/schema.md).

Parlay API populates FanDuel and DraftKings links when present via `includeLinks=true&includeSids=true`, though FanDuel
`marketId` values can carry non-US jurisdiction prefixes (such as 734.* or 717.*). Other books omit links on Parlay API.
The Odds API enrichment runs only when finalizing transitions a slip from `OPEN` to `LOCKED`—fetching only the missing
markets for draftkings and fanduel on primary (non-alt) legs—to fill any remaining missing DraftKings links, supply
preferred US 42.* FanDuel links, and preserve stored links on unchanged lines across later Parlay-only refreshes (alt
legs stay on Parlay API's native links at zero The Odds API credit cost); see
[Data sources](../reference/data-sources.md#enrichment-and-fallback) for the merge and upsert rules, and
[Data refresh](data-refresh.md) for when enrichment pauses at its credit floor.

FanDuel single and combined links read the market ID from each leg's stored link and pair it with `odds.sid`; DraftKings
combined links use the NFL league page with each leg's `odds.sid`. Neither combiner depends on `event_sid`.

The export card reads those stored rows. It never calls either provider and never writes to the database, so rendering
it, tapping a link, and copying the slip spend no credits.

## Planning a book's export

`internal/export` is pure. For one book it builds a `BookPlan`:

| Field      | Meaning                                                                                |
| ---------- | -------------------------------------------------------------------------------------- |
| `Book`     | The book key, `draftkings` or `fanduel`.                                               |
| `Linked`   | Legs the book can open from a link, with the book's line, price, and sids.             |
| `Manual`   | Legs to add by hand, each with one reason, the book's current line, and `PropsSynced`. |
| `Combined` | One URL for all linked legs, set only for a verified format; else empty.               |

`Plan(slip, legs, odds, book, now)` returns an empty plan unless the slip is `LOCKED`. `now` is injected so the kickoff
rule stays testable. Every leg lands in exactly one of `Linked` or `Manual`, so no pick disappears.

A leg is linked when all of these hold:

- its game has not kicked off;
- an odds row for the book matches the leg's selection (`db.Odds.MatchesSelection` via `db.SameSelection`):
  - player props match game, market type, side, and canonical player (athlete ID when both carry one, otherwise
    normalized player name and team);
  - game markets (`SPREAD`, `ML`, `TOTAL`, `TEAM_TOTAL`) match game, market type, team, and side;
  - primary legs prefer an exact line match and otherwise fall back only to primary rows; alternate and multi-TD legs
    (`is_alt = true`) require an exact line match (`db.SameLine`) and become manual `no line` if that rung is pulled;
- the row has a non-empty link.

```mermaid
flowchart LR
  Leg["Slip leg (saved line)"] --> Kickoff{"Game started?"}
  Kickoff -->|yes| Started["Manual: game started"]
  Kickoff -->|no| Match["matchOdds via SameSelection"]
  Match -->|no row| NoLine["Manual: no line"]
  Match -->|row without link| NoLink["Manual: no link"]
  Match -->|row with link| Link["Linked: book's live line, price, sid, link"]
  Link --> Drift{"SameLine(row.Line, leg.Line)?"}
  Drift -->|yes| Clean["Standard link"]
  Drift -->|no| Note["Link + LineMoved drift note"]
```

Everything else is manual, with one reason:

| Reason         | When                                                                                                                  |
| -------------- | --------------------------------------------------------------------------------------------------------------------- |
| `no line`      | No row for the book, or a leg with no game such as a hand-typed `OTHER` leg. Prop legs set `PropsSynced` if the game already has stored prop rows for other markets or books. |
| `no link`      | The row matches, but `link` is NULL or blank.                                                                         |
| `game started` | `now` is at or past kickoff; this check runs before the row lookup.                                                   |

Matching on `db.SameSelection` keeps "the same selection" consistent across the export card, the pick board, and the
slip's reference prices, even when a book uses a player name variant (such as "Ollie Gordon II" for "Ollie Gordon") or
moves the line after the leg was picked. When a line moves, the linked leg carries the book's live link, selection ID,
event ID, line, and price, and sets `LegLink.LineMoved` so the card can warn the bettor without dropping the deep link.
Price drift alone does not block a link or trigger `LineMoved`: the sportsbook shows its own price, and the person
decides.

## Combined links

`BookPlan.Combined` holds one URL for every linked leg when the book has a verified multi-selection format.
`PlanWithCombiner` takes a `Combiner`, and `Plan` looks one up in the book's registry. Both DraftKings and FanDuel have
one, so a slip with two or more linked legs at a book gets a single "Open in ..." button. Fewer than two linked legs
keep the per-leg list, because one tap is already one tap.

The Odds API finalize-time enrichment supplies the DraftKings links, so a finalized (`LOCKED`) slip with two or more
linked DraftKings legs gets a single combined URL in `Combined`, whether the legs are in one game or spread across
multiple games. FanDuel combined links work across games as well.

A `Combiner` returns `ok = false` when it cannot build the whole URL, which leaves `Combined` empty and the per-leg
links in place. That happens when a linked leg has no stored `sid`, or, for FanDuel, its stored link has no `marketId`
or the legs do not share a single `marketId` jurisdiction prefix (checked via `odds.FanDuelMarketPrefix` so mixed
42.*/734.*/717.* legs—such as an enriched 42.* primary leg alongside a Parlay-native 734.* alt leg—never combine into a
broken URL). The card never drops a pick to make a combined link work.

### Verified formats

FanDuel and DraftKings were both checked on live slips (DraftKings cross-game league URL verified 2026-12-01). A
combined link only adds selections; the book still applies its own parlay rules. FanDuel, for example, rejects a
moneyline and a spread on the same team as correlated.

| Book       | Combined URL shape                                                                                                                                                       |
| ---------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| DraftKings | `https://sportsbook.draftkings.com/leagues/football/nfl?outcomes={sid1},{sid2}`                                                                                          |
| FanDuel    | `https://sportsbook.fanduel.com/addToBetslip?marketId%5B0%5D={marketId1}&selectionId%5B0%5D={sid1}&marketId%5B1%5D={marketId2}&selectionId%5B1%5D={sid2}` |

DraftKings uses the NFL league page, not the root `?outcomes=` link, which only ever opened one selection in the phone
check. The league page loads comma-separated selection IDs across both same-game and multi-game slips without needing an
`event_sid`. Each selection ID (`odds.sid`) is URL-encoded on its own so a prop sid's `#` becomes `%23`.

FanDuel indexes each `marketId` and `selectionId` pair from zero, and the brackets are percent-encoded (`%5B` and `%5D`)
so a share sheet keeps the whole URL together. The market ID lives only in the stored per-leg link, so the FanDuel
`Combiner` reads it from there; the selection ID comes from `odds.sid`.

The stored links are the shapes the providers return, not URLs the app composes. Parlay API and The Odds API use the
same FanDuel link shape. DraftKings sends `https://sportsbook.draftkings.com/?outcomes={sid}`, and FanDuel sends
`https://sportsbook.fanduel.com/addToBetslip?marketId={marketId}&selectionId={sid}`. Both hold one selection and are the
fallback when a combined link cannot be built. The full probe notes live in
[Data sources](../reference/data-sources.md).

### Phone verification matrix

Verify both DraftKings and FanDuel on iOS and Android across these five cases after deploy:

1. Single game-line leg
2. Single player-prop leg
3. 2+ legs in the same game (combined)
4. 2+ legs across different games (combined for both FanDuel and DraftKings)
5. Moved-line leg after pick

## The card

Only a `LOCKED` slip draws the export section. `GET /slips/{id}/export` returns the same partial. On a pre-kickoff
locked slip, `#slip-export` embeds inline as the shaded bottom footer inside `#slip-panel` without its own
`slip-updated` trigger—the panel refreshes the whole unified card on `slip-updated`—while `POST /slips/{id}/placed`
still targets `#slip-export` directly for instant toggle feedback. In Live mode (non-inline), `#slip-export` sits inside
the collapsed secondary details drawer and listens for `slip-updated` directly.

In the pre-kickoff unified footer, `#slip-export` shows, in order:

- an injury-protection callout when the slip has at least one counting eligible player prop (a pre-game `OVER` on
  passing, rushing, receiving, kicker, or defense props, or `ANYTIME_TD` — any `db.IsPlayerMarket` `OVER`).
  `parlay.EvaluateProtection` compares the estimated early-exit coverage against the default 3% fee and renders a
  compact neutral-surface single-row callout with a verdict dot for `Consider 3% protection` (`take`),
  `Close call on 3% protection` (`borderline`, noting FanDuel's Q2–Q4 window vs. DraftKings' 2nd-half window), or
  `Skip 3% protection` (`skip`). Game-line-only or `UNDER`-only slips omit the callout;
- sportsbook links and copy: when every book has a `Combined` URL, a side-by-side row of compact book buttons plus Copy,
  ordered with the viewer's home book first when set on Profile (DraftKings, FanDuel, or No preference, defaulting to
  DraftKings first when unset or legacy-unknown), followed by a single quiet `N line(s) moved since lock` summary when
  any leg has persisted (`legs.original_line`) or live (`LineMoved`) drift, plus any manual notes. When any book lacks a
  `Combined` URL (or in non-inline Live mode), it falls back to stacked book blocks—one combined button or a numbered
  list of per-leg taps, per-book `LineMoved` drift notes ("<Selection>: Book at <live> · slip <saved>"), and manual
  notes—followed by "Copy slip as text", always shown.
  - Under each book in the fallback view, every manual leg appears by selection with a friendly note saying why it needs
    a hand. For `no line` on a prop leg (`TEAM_TOTAL`, player prop, or named player), `PropsSynced` distinguishes an
    unquoted market from an unsynced game: when the game already has stored prop rows for other markets or books, the
    note says the book "isn't offering this prop right now, so add it by hand if it appears on their board"; otherwise
    it says the book "has no line for this pick yet, so add it by hand."
- the **Placed** bar (`Placed N of M`) with compact member status pills, a 1-tap **"I placed it"** / **"Placed ✓"**
  toggle button posting to `POST /slips/{id}/placed` (emitting `wager-prompt` when marking placed without a saved
  wager), and the Log wager / saved wager (`$10 @ +118 (46% implied) ✎`) modal trigger for `#wager-dialog` (saving a
  personal wager on locked or graded slips also marks the member placed automatically);
- the prices note last, "Prices may have moved since [time]", from the newest `odds.fetched_at` among the slip's games.

A moved spread keeps its sign (`-3` or `+3.5`). A moved total or prop prints the bare number (`47.5`), matching how the
rest of the app writes those lines.

The copy text is one line per leg: the member, the selection, and the price at lock, such as "Adam: BUF -3.5 (-110)".
Selections and notes render through `html/template`, so free-text `OTHER` legs are escaped. Every link opens in a new
tab with `rel="noopener"`.

## Staleness

A link is offered only while its game is unstarted. The card's prices note reads the newest `odds.fetched_at` among the
slip's games, in UTC, and says "Prices may have moved since" because the book shows its own price when the link opens.
It reads only the rows from each game's newest sync, the same rule the pick board and the slip's reference prices use. A
market a book stopped quoting therefore becomes `no line` instead of offering a dead link. Rows from the current sync
are still shown past the cache window, because the book corrects the price when the leg opens; the note tells the person
how old the prices are. Nothing blocks a leg.

## Related

- [Slips](slips.md): members, legs, and the finalize, reopen, and placed rules.
- [Data refresh](data-refresh.md): lazy odds syncs and the credit floors.
- [Data sources](../reference/data-sources.md): the deep-link flags, cost, and link shapes.
- [Database schema](../reference/schema.md): the `odds` and `legs` tables.
- [Routes](../reference/routes.md): the export partial and the rest of the slip routes.
