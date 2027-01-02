---
id: user-stories
title: User stories
type: concept
summary: Enshrined Sunday user journeys with tap, time, and phone-first budgets used to audit and tighten UX and UI flows.
tags: [user-stories, ux, ui, phone, workflows, slips, build, search, boost, live, record-book, recap]
budget:
  max_lines: 480
  max_spans_per_100_lines: 90
  reason: Holds the shared story contract and seven enshrined end-to-end Sunday user journeys with exact route tables, budgets, edge cases, and audit targets in one planning reference.
---

# User stories

## Overview

```mermaid
flowchart LR
  subgraph Pre["Pre-kickoff building"]
    US01["US-01: Co-Op Crunch Pick"]
    US05["US-05: 60s Promo Boost"]
    US06["US-06: Known-Bet Search"]
    US07["US-07: Blank-Slate Boost Discovery"]
  end
  subgraph Place["Commit & place"]
    US02["US-02: Finalize, Export & Wager"]
  end
  subgraph Game["During & after games"]
    US03["US-03: Live Sweat Check"]
    US04["US-04: Autopsy & Bragging Rights"]
  end
  US01 --> US02
  US05 --> US02
  US06 --> US02
  US07 --> US02
  US02 --> US03 --> US04
```

These seven stories define the primary phone journeys Sunday Parlay Club optimizes for. Planners and UI proposals test
changes against them so every screen keeps tight tap counts, zero wasted chrome on a Pixel 8 (412 × 915), and full
alignment with [Philosophy](../../PHILOSOPHY.md).

## Story contract

Every enshrined story holds four shared invariants on top of its own budgets:

- **Phone viewport ladder:** Design at 412 × 915, hold 360 × 800 with zero sideways scroll and wrapped rows at most
  80px, and keep 448 × 997 full. Primary repeated rows stay at most 64px tall, touch targets at least 44px, first
  primary item within about 120px of the top, and at most one visible primary CTA per screen (see
  [Phone-first UI](phone-ui.md)).
- **Always show the chance:** Every price displays its Hit chance beside it as a whole percent (such as `52%`), never as
  "x in y" and never behind a tap.
- **Warn, never block:** Price tags (`Good Price`, `Rip Off`), Book's cut, SGP tax notes, and Construction linter
  findings speak plainly like a sharp friend and never prevent saving a pick.
- **Free-tier guardrails:** Cached SQLite reads power navigation, search, Signals, Research, and export. On-demand odds
  or prop fetches run only through `sync_state` on pick-time views or explicit game/refresh taps.

---

## US-01: Sunday 12:45 PM — Pick my leg on a Co-Op slip

- **Moment:** Friend taps a 15-minute kickoff reminder while walking to the couch. One thumb, knows football, wants one
  or two quick legs without taking a rip-off price.
- **Entry -> Done:** Kickoff reminder push or `/groups/{id}/week` -> own legs saved, back on `/slips/{id}` seeing
  updated combined Hit chance and next action (Nudge or Finalize).
- **Budgets:**
  - **Taps:** <= 5 via Pick Board (<= 3 via Quick Picks or Best fits on the hub).
  - **Time:** <= 45 sec.
  - **Phone:** Deadline and `Pick N more` CTA sit within 120px of the top; pick dock stays slim until a pick changes so
    rows stay visible.
  - **Network:** Cached slate lines; at most one cached or on-demand prop sync when opening an unloaded game.
- **Philosophy check:** Fun + Learning. Every pick cell shows price + Hit chance `%`; `Rip Off` and Red findings warn
  in-place without blocking.

### Golden path (US-01)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | Push / `/groups/{id}/week` | Active Co-Op slip spotlight in Now with `Pick N more` and close time | Tap slip or CTA | Opens `/slips/{id}` |
| 2 | `/slips/{id}` | Combined odds, Hit chance `%`, Book's cut, Callout if any, `Pick N more` CTA, teammate legs | Tap `Pick N more` (or `+ Add` on Best fits) | Opens `/slips/{id}/pick` (or adds leg in-place) |
| 3 | `/slips/{id}/pick` | Week featured shelf, signal chips, scoped upcoming games with lines + prop counts | Tap game card | Opens game detail (`<= 120px` to first market) |
| 4 | Game detail | Sticky matchup header, category chips, compact O/U or single-cell pick rows | Tap pick cell | Swaps row in-place; dock expands showing leg tile, teammate delta (`Theirs -> with yours`), and any warning |
| 5 | Pick dock / tray | Updated ticket Hit chance, Book's cut, `Done` / `Review & finalize` | Tap `Done` | Returns to `/slips/{id}`; SSE updates teammates live; Next step flips to `waiting` (Nudge) or `finalize` |

### Friction and detours (US-01)

- **Red conflict or Rip Off price:** Inline warning appears in dock/hub naming the legs; one tap opens the plain-English
  receipt; save still works.
- **Need inspiration fast:** Hub Quick Picks / Best fits or Signals (`+EV`, `Good Price`, `Promising Picks`) offer
  one-tap adds with zero typing.
- **12:59 PM kickoff passes mid-pick:** Started games drop cleanly; remaining open slots still accept later scoped
  kickoffs.

### Optimization targets (US-01)

- Check whether `/groups/{id}/week` -> `/slips/{id}` -> `/slips/{id}/pick` wastes a hop when the viewer still owes legs.
- Verify expanded dock never hides the just-tapped pick row or forces an extra dismiss tap.
- Verify Nudge is one tap from `/slips/{id}` immediately after finishing own legs.

---

## US-02: Sunday 12:56 PM — Finalize, place at sportsbook, log real odds

- **Moment:** Last teammate just added their pick four minutes before kickoff. Group needs the ticket loaded into
  DraftKings or FanDuel fast and personal stakes logged honestly.
- **Entry -> Done:** `/slips/{id}` in `finalize` or `export` step -> slip locked, legs opened in sportsbook, placed
  toggled, and real stake + actual book odds saved in My wager.
- **Budgets:**
  - **Taps:** <= 6 (`Finalize` -> book deep link -> return -> `I placed it` / `Log wager` -> `Save`).
  - **Time:** <= 60 sec (excluding sportsbook app).
  - **Phone:** Combined Hit chance, Book's cut, and export links sit reachable without hunting; `#wager-dialog` keeps
    `Save` visible above the mobile keyboard.
  - **Network:** Zero paid odds calls on export/wager (one-shot finalize enrichment only on `OPEN` -> `LOCKED`).
- **Philosophy check:** Safety + Learning. Book's cut, injury-protection callout, and private bankroll sizing/limit
  heads-ups appear before placing. Never prefills straight math as real odds; supports `price unknown`.

### Golden path (US-02)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | `/slips/{id}` (`finalize`) | Full ticket, combined Hit chance `%`, Book's cut, Callout if any, `Finalize` CTA | Tap `Finalize` | Locks slip (`LOCKED`), enriches missing primary links, swaps to `export` card in-place |
| 2 | `/slips/{id}` (`export`) | Unified locked card, line-movement badges, injury-protection verdict, DK/FD combined link + Copy | Tap home book button | Opens sportsbook betslip preloaded with linked legs |
| 3 | Return to `/slips/{id}` | Export footer with `Placed N of M`, `I placed it`, and `Log wager` | Tap `I placed it` (or `Log wager`) | Marks placed and opens `#wager-dialog` (`?prompt=1`) with suggested stake and blank real-odds field |
| 4 | `#wager-dialog` | Stake input, bankroll soft limit note, `Price before boost` (with straight-math reference), boost chips, `price unknown` | Enter stake + actual book odds (or `price unknown`), tap `Save` | Saves wager + straight-math baseline, marks placed, updates private bankroll, closes dialog |

### Friction and detours (US-02)

- **SGP tax or boost changes book price:** User enters real book odds (or checks `price unknown`) so Record Book Dollar
  P/L stays honest instead of inflating returns.
- **Missing deep link or pulled alt rung:** Combined link loads available legs; missing legs list right below with a
  plain reason (`no line`, `no link`, `game started`) and one-tap Copy text.
- **Last-second teammate edit:** Overflow `⋯` -> `Reopen` restores `OPEN` in two taps without losing existing legs.

### Optimization targets (US-02)

- Check how far `#slip-export` falls below the fold on a 4- to 6-leg slip at 412 × 915.
- Verify returning from the sportsbook app lands directly on `I placed it` / `Log wager` without hunting.
- Verify `#wager-dialog` inputs (stake, real odds, boost %, Save) fit cleanly with a numeric keypad open.

---

## US-03: Sunday 2:30 PM — Live sweat check

- **Moment:** Mid-second-quarter commercial break. Phone comes out of pocket for five seconds to see if the parlay is
  alive, which game needs attention, and what play just swung the odds.
- **Entry -> Done:** Open app / tap `Live` tab (`/live`) -> scan game board -> optionally tap one slip or leg for full
  hit-chance curve and quarter play breakdown.
- **Budgets:**
  - **Taps:** 0–1 (0 for board glance on `/live`; 1 to drill into `/slips/{id}` hero curve or leg preview).
  - **Time:** <= 5 sec for board answer; <= 15 sec for full slip check.
  - **Phone:** Active-slip strip + first live game card start within 120px; score, clock, quarter bar, live
    `Before -> Now` Hit chance `%`, and last impactful play fit on one screen without scrolling sideways.
  - **Network:** Single `/live/events` SSE stream (ESPN scores/boxscores only; zero paid odds credits); pauses cleanly
    when idle.
- **Philosophy check:** Fun + Learning ("show it before you say it"). Live Hit chance replaces pre-game chance on live
  legs; visual quarter/prop bars lead before text; zero betting nudges during live games.

### Golden path (US-03)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | Bottom bar -> `/live` | Active-slip strip (`N alive · M busted · K cashed`, `Alive only` toggle) + first live game card | Glance at board | Live scores, clock, quarter bars, legs (`Before -> Now`), and last impact play stream in over SSE |
| 2 | `/live` game card | Viewer's legs grouped by game; `WON` legs dimmed; notable play colored by parlay impact | Tap slip chip or leg row | Opens `/slips/{id}` live view |
| 3 | `/slips/{id}` (live) | Compact LIVE header, `Before` vs `Now` Hit chance box, SVG probability curve, segmented parlay bar | Scrub curve or tap play dot | Popover shows exact clock, Hit chance delta, and play note; export/activity stay collapsed below |

### Friction and detours (US-03)

- **Early-bust slip while other games play:** Busted slip marks 0% live chance cleanly; `Alive only` toggle hides dead
  slips across refreshes via `sessionStorage`.
- **No games live yet (12:30 PM or Tuesday):** Quiet state names the next kickoff time and pending leg count above
  scheduled cards instead of empty space.
- **Stale stream after waking phone:** Reconnect or 10s-cooldown Refresh (`POST /slips/{id}/live/refresh`) updates
  in-place without losing open disclosures.

### Optimization targets (US-03)

- Verify the first live game card's score, legs, and last play sit above the fold on 412 × 915 when 2–3 slips are
  active.
- Check tap ergonomics on notable-play marker dots (`>= 44px` effective target) and popover clamping at 360 × 800.
- Verify transition from pre-kickoff `export` to `live` swaps `#slip-shell` smoothly with zero broken layout.

---

## US-04: Monday / Tuesday — Post-game autopsy and bragging rights

- **Moment:** Games are final. Group chat is talking trash about who blew the parlay and whether the slip was actually
  good or just lucky.
- **Entry -> Done:** Open settled `/slips/{id}`, `/recap`, or `/record` -> understand what decided the slip (luck vs
  process), grab shareable autopsy/recap, and inspect standings or member tags.
- **Budgets:**
  - **Taps:** <= 3 to view Sweat Autopsy + Share Autopsy PNG; <= 3 from `/groups/{id}/week` to `/record` or `/recap`.
  - **Time:** <= 30 sec.
  - **Phone:** Result, Process vs. Outcome stamp (`Clean Hit`, `Tough Beat`, `Total Bailout`, `Book Donation`), and
    Sweat Autopsy headline + deciding leg appear above fold on settled `/slips/{id}`.
  - **Network:** Cached SQLite + lazy follow-up parts (`/record/parts/*`); main `/record` page never blocks on replay.
- **Philosophy check:** Fun + Learning. Separates decision quality from result (Process vs. Outcome, Pick conviction
  calibration vs Vegas); jokes about the bet (`Parlay Terrorist`, `Brutal Beat`), never about someone's dollar losses.

### Golden path (US-04)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | `/slips/{id}` (graded) | Result + Process vs. Outcome badge, Before/Now bar, `#slip-autopsy` (peak/dip, biggest swing, deciding leg) | Read or tap `Share Autopsy` | Captures clean PNG card with zero personal dollar wagers |
| 2 | `/groups/{id}/week` -> `/record` | Season/mode toggle (`Co-Op | Versus | Pick-Em`), group totals, compact member leaderboard + clickable tags | Tap tag chip or member row | Tag sheet explains exact qualifying rule; member row opens `/record/members/{id}` |
| 3 | `/record` -> `/recap` | Weekly Club Recap superlatives (`Weekly MVP`, `Brutal Beat`, `Terrorist of the Week`, `House Slayer`) | Scan or share recap | Summarizes settled week across Co-Op, Versus, and Pick-Em with zero personal wagers |

### Friction and detours (US-04)

- **Unpriced winning wager (`price unknown`):** Record Book flags wins waiting on their price so user can fill real book
  odds without distorting Dollar P/L.
- **Leg marked `Needs grading`:** Amber chip opens the 5-option grade override menu in one tap so any member can settle
  an `OTHER` or missing-boxscore leg.
- **Cold replay cache:** Main `/record` renders totals, standings, and highlights immediately; `#record-graded` swaps in
  replayed tags and Process vs. Outcome dot colors asynchronously.

### Optimization targets (US-04)

- Check whether `/recap` is easy to discover from `/groups/{id}/week` and settled slips, not buried only under
  `/record`.
- Verify settled `/slips/{id}` fits Result, Process vs. Outcome, and Sweat Autopsy cleanly above fold without legacy
  pre-game clutter.
- Check mobile readability of Record Book charts and member profile highlights at 360 × 800.

---

## US-05: Solo 60-second promo boost build

- **Moment:** Sportsbook dropped a 30%–50% profit boost expiring right before kickoff. User wants a clean qualifying
  parlay fast without hand-building from scratch or stepping into a terrible price.
- **Entry -> Done:** Tap `Build` tab (or `+ Use a profit boost` -> `/slips/draft?boost_open=1`) -> set Boost goal -> add
  a qualifying Quick Pick -> commit Draft slip -> export to sportsbook.
- **Budgets:**
  - **Taps:** <= 7 (open Boost bar -> pick book/boost/rules -> `+ Add` Quick Pick -> open tray -> `Save` / commit Draft
    -> sportsbook link).
  - **Time:** <= 60 sec.
  - **Phone:** Boost goal rule pass/fail chips, boosted profit preview, and first Quick Pick card fit cleanly without
    cramped text or horizontal page overflow.
  - **Network:** Cached SQLite odds + deterministic Quick Picks; zero paid API calls during build.
- **Philosophy check:** Safety + Learning. Shows unboosted Hit chance `%`, Book's cut, and SGP tax note beside the
  boosted payout preview; never implies a boost turns a bad parlay into free money.

### Golden path (US-05)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | `/build` or `/slips/draft?boost_open=1` | Target-slip switcher (Draft slip) + expanded Boost goal bar | Pick book, boost %, shape (`SGP` / `SGP+`), min legs/odds | Updates `#pick-state`, dock rule chips, and filters Quick Picks to qualifying builds |
| 2 | Week or Game `featured-shelf` | Up to 4 Quick Picks showing Book's cut, Hit chance `%`, boosted return preview, leg list | Tap `+ Add` on chosen Quick Pick | Batch-adds legs to Draft slip (`POST /slips/{id}/legs/batch`); dock confirms all boost rules green |
| 3 | Pick dock -> tray | Ticket Hit chance `%`, boosted preview, Book's cut, rule checklist, Draft name input | Name slip (or keep default), tap Commit | Promotes Draft to `LOCKED` slip (`/slips/{id}`), preserving book and boost % in `sessionStorage` for My wager prefill |
| 4 | `/slips/{id}` (`export`) | Combined DK/FD deep link + `Log wager` prefilled with book and boost % | Tap book link -> `Log wager` | Continues into US-02 placement and honest wager logging |

### Friction and detours (US-05)

- **Strict boost rules leave zero Quick Picks:** Shelf prints an explicit empty-mode note instead of hiding silently,
  letting the user relax one filter or pick individual legs with live rule chips in the dock.
- **SGP tax trims real payout below straight math:** Dock and Quick Pick carry the SGP-tax reminder; My wager still asks
  for the actual book odds before boost.
- **Changed mind before committing:** Draft stays private (excluded from reminders, Live, and Record Book) and can be
  discarded in one tap (`POST /slips/{id}/discard`).

### Optimization targets (US-05)

- Measure tap count to configure a typical 3-leg +400 30% SGP boost; check whether common presets cut input friction.
- Verify Quick Pick cards remain scannable (leg count, Hit chance `%`, Book's cut, boosted profit) within 412 × 915.
- Check Draft commit -> `/slips/{id}` export handoff so boost % carries cleanly into `#wager-dialog` without re-entry.

---

## US-06: Known bet — search specific markets and players to build a slip

- **Moment:** User already knows what they want to bet (a specific QB passing over, an anytime TD, an alternate rushing
  rung, or a 3-leg script across two games) and wants to assemble it directly without scrolling through slates.
- **Entry -> Done:** Open `#universal-search-dialog` (tap header search icon, `Cmd+K`, or `/`) from any signed-in screen
  -> search players, teams, or markets -> add exact lines (including alt rungs) -> review ticket math/conflicts ->
  commit or return to slip.
- **Budgets:**
  - **Taps:** <= 3 per known leg (open search -> type 3–5 chars -> tap `+ Add` on line or jump to player lines).
  - **Time:** <= 20 sec per leg; <= 60 sec for a 3-leg known slip.
  - **Phone:** Top-anchored search dialog keeps input and top results above the mobile keyboard; every result line shows
    price + Hit chance `%` and fits cleanly at 360 × 800.
  - **Network:** Cached SQLite + board loader only on `/search/results` (zero paid odds credits); on-demand prop sync
    only if user opens an unloaded game.
- **Philosophy check:** Learning + Safety. Even high-intent users immediately see Hit chance `%`, `Good Price`/`Rip Off`
  tags, split-line DK vs FD badges, and Construction linter warnings before locking.

### Golden path (US-06)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | Any signed-in screen | Header `#universal-search-trigger` (44px icon on phone) | Tap search (or `/` / `Cmd+K`) | Opens top-anchored `#universal-search-dialog` listing upcoming games |
| 2 | `#universal-search-dialog` | Input focused; live grouped results: Games, Players (with aliases), and analyzer-priced Lines | Type player, team, or market (e.g. `allen pass` or `gibbs td`) | `/search/results` streams matching Games, Players, and Lines with Hit chance `%` |
| 3 | Search results | Matching Line with direct `+ Add` (active editable slip) or Player link to `/slips/{id}/pick/players/{id}` | Tap `+ Add` on primary line, or tap Player for alt ladders | Direct add fires `search-leg-added`, closes dialog, updates dock; Player page opens all primary + tucked alt rungs (`is_alt=1`) |
| 4 | Repeat / Pick tray | Full multi-leg ticket, Book's cut, any Red/Yellow/Green finding, split-line badges | Tap dock -> review & finalize / commit | Saves exact selections to active Co-Op, Versus, or Draft slip |

### Friction and detours (US-06)

- **Wanting an alternate line or 2+ TD rung:** Tapping the player opens `/slips/{id}/pick/players/{id}` where exact-line
  DK ∩ FD alt ladders live in a tucked drawer under the primary row (with a picked-alt bar visible when closed).
- **Slip is full or not on an editable slip:** Search result opens `#bet-add-dialog` (`GET /bets/add-sheet`) listing
  eligible open slips + Draft, or swap sheet (`GET /slips/{id}/pick/swap`) when slots are full.
- **Player name variant or missing props:** Search resolves nflverse aliases; if a game's props are not loaded yet,
  jumping to the game offers one-tap `Load them` (`GET /games/{id}/props?slip=`).
- **Line isn't offered on both books (custom `OTHER` leg):** User can still fall back to manual leg entry on the slip
  hub without getting blocked.

### Optimization targets (US-06)

- Verify keyboard-open viewport on 412 × 915 shows at least 3–4 Lines results inside `#universal-search-dialog` without
  closing the keyboard.
- Check multi-leg search speed: adding leg 1 closes the overlay today — test whether staying in search or a fast re-open
  feels tighter when entering 3+ known legs.
- Verify searching by market + player (e.g. `mahomes rush`, `bills spread`, `2+ td`) ranks the intended Line first.

---

## US-07: Blank-slate game or slate build with profit boost (quick triggers + selective deep dive)

- **Moment:** User has 15–60 minutes before a specific game (TNF/SNF/MNF) or Sunday slate, usually paired with a profit
  boost, and arrives with few or no pick ideas. Wants fast, honest suggestions that are interesting—or at least not
  stupid—to fire quick-trigger picks on most legs, while digging deep into Research on 1–2 legs they are unsure about.
- **Entry -> Done:** Open `/build` (or `/slips/{id}/pick`) -> narrow to target game/window + optional Boost goal ->
  triage Signals, `Best fits`, and `Group by: Grade` -> quick-trigger add legs + deep-dive 1–2 borderline legs via
  inline preview / `/build/bet` -> trim conflicts in tray -> commit / finalize.
- **Budgets:**
  - **Taps:** <= 2 from game/slate to ranked non-stupid ideas (`Signals` or `Best fits`); 1 tap to inline `Research ▾`
    preview; 1 tap to full `/build/bet`; 1 tap back preserving exact filters, game, boost, and scroll position.
  - **Time:** 5–45 min browsing session; <= 10 sec per quick-trigger leg decision.
  - **Phone:** Game `Best fits` + `Same-game stack`, `Group by: Grade`, and `Research ▾` preview stay compact inside 412
    × 915; slim dock keeps vertical room for browsing; boost rule chips update live on every tap.
  - **Network:** Cached SQLite for Signals, `Best fits`, `Research ▾` previews, `/build/bet`, and player/game research
    (zero paid API calls during exploration); at most one prop load if the chosen game is unloaded.
- **Philosophy check:** Learning + Fun + Safety. Signals (`+EV`, `Good Price`, `Promising Picks`) and `Best fits` are
  hints, never predictions; `Rip Off` legs and Red conflicts are surfaced before tapping; SGP tax and Book's cut stay
  visible when building a single-game boost; users can ignore every warning.

### Golden path (US-07)

| # | Route / Surface | Sees above fold | User action | System response |
|---|---|---|---|---|
| 1 | `/build` (or `/slips/{id}/pick`) | Target-slip switcher, Boost goal bar, window chips, Signal chips (`+EV`, `Good Price`, `Promising Picks`), game cards | Set Boost goal (optional), filter window or tap game card / Signal chip | Narrows board to target game or opens `/slips/{id}/pick/signals` with `win` + boost params preserved |
| 2 | Signals or Game `Best fits` | Ranked interesting/clean legs with plain reasons, Hit chance `%`, `Good Price` badges, and `Why?` / `Research ▾` | Quick-trigger `+ Add` on 1–2 clear legs | Adds in-place (`tray-updated`), updates dock Hit chance, boost rule chips, and combo warnings |
| 3 | Game detail (`Group by: Grade` or `Category`) | Collapsible `Good Price` / `Fair Price` sections; every row has Hit chance `%`, Price tag, and `Research ▾` | Tap `Research ▾` on a borderline leg | Lazy-loads inline `/build/bet/preview` (L5 hit rate, usage/matchup cue, book snapshot) without leaving board |
| 4 | Deep dive (`/build/bet` -> optional Player/Game research) | Unified bet card, L5 chart + Shape & Usage callout (or team margin/EPA + injuries), collapsed Book prices table | Inspect data, tap `+ Add` (or header Back) | Adds leg or returns via `pc_trail` to exact board tab, sort, boost state, and scroll position |
| 5 | Pick dock -> tray | Complete ticket, `How chance adds up` staircase, Book's cut, SGP-tax note, Construction linter rows, green boost chips | Remove/swap any weak or conflicting leg, tap Commit / Finalize | Locks clean ticket and hands off to US-02 export |

### Friction and detours (US-07)

- **Building a single-game SGP boost:** Game shelf offers conflict-free `Best fits in this game` plus at most one Green
  `Same-game stack` with the SGP-tax note; Red conflicts flag immediately in row warnings and dock if the user pairs
  opposing scripts (such as favorite spread + game total Under).
- **Nothing jumps out in `+EV`:** User flips to `Good Price` or `Promising Picks` (usage gap, defense EPA, bounce-back,
  red-zone role) or `Group by: Grade` without losing game, window, or Boost goal state.
- **Tempted to chase a 6-leg longshot:** `How chance adds up` staircase and Book's cut make the shrinking Hit chance and
  compounding vig visual before commit; user decides.
- **Props not yet synced for chosen late/primetime game:** Game card and detail show one-tap `Load them`; SSE refreshes
  in-place while keeping the game open.

### Optimization targets (US-07)

- Verify zero state loss across the full loop: `/build` (with Boost goal + game + `Group by: Grade`) -> `/build/bet` ->
  `/build/players/{id}` -> Back -> Back.
- Check whether `Research ▾` inline preview answers 80% of "is this leg stupid?" questions in <= 5 seconds without
  forcing a full-page jump.
- Audit Signals -> `+ Add` -> return to game detail so boost rule progress stays visible the entire time.
- Check single-game SGP discovery density at 412 × 915: do `Best fits`, `Same-game stack`, and `Group by` controls push
  the first browsable market rows too far down?

---

## Related

- [Philosophy](../../PHILOSOPHY.md)
- [Phone-first UI](phone-ui.md)
- [Slips](slips.md)
- [Analyzer](analyzer.md)
- [Export](export.md)
- [Record Book](record-book.md)
- [Routes](../reference/routes.md)
