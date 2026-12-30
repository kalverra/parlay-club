---
slug: unified-pick-and-build
status: implementing
created: "2026-12-29"
summary: Unify the Build tab and the Pick Board into one game-first screen with a compact, FanDuel-style "Best fits for this slip" carousel for the week and for each focused game.
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-30T01:48:58Z"
area: board-and-research
amends:
    - glossary
complexity: medium
risk: medium
---

# Unify Build and Pick Board on the game-first view

## Context

Today the app has two completely different screens for picking legs and building a slip:

1. **The Build tab ("Slip Builder")** opens to a three-tab workspace (`For your slip` | `By game` | `Search all`). Its
   default view stacks a large "Finish my slip" box, a row of filter pills, a glossary link, and a tall vertical wall of
   repetitive bet cards detached from their games. At desktop width it feels cluttered and hard to scan; on a phone it
   takes several screens of scrolling just to see what games are on the slate.
2. **"Pick my legs" from a slip hub** opens a totally separate game-first Pick Board: search and kickoff chips over a
   clean list of NFL games, with each game expanding into its lines and props above a sticky slip dock.

Most friends think about Sunday football game by game. Landing on a crowded wall of ungrouped bet cards in **Build**—and
then getting a completely different game-list UI when tapping **Pick my legs**—creates jarring mode-switching and forces
the app to maintain two overlapping picking experiences.

Meanwhile, the useful part of the current Build view is its curation: surfacing clean starting parlays and strong legs
that fit the slip you are building. Sportsbooks like FanDuel solve that problem without replacing the game list—they put
a compact, swipeable featured shelf (like "Gronk's Picks" or "Tom Brady's Choices") at the top of the week view and
inside each game, while keeping the list of games as the universal center of the experience.

## Goals and non-goals

**Why now:** Both the game-first Pick Board and the deterministic ranking signals (curated multi-leg parlays, Best Fits,
strict `+EV`, Price tags, and stats backing) already exist in SQLite with zero extra API calls. Unifying them removes a
confusing split in the core workflow and cuts duplicated UI surface before more features pile onto two separate boards.

**Goals:**

- Make the **game-first list view** the one universal screen for both **Build** (targeting an active open slip or a solo
  Draft slip) and **Pick my legs** (pre-bound to that club slip).
- Replace the three-tab Slip Builder (`For your slip` | `By game` | `Search all`) with additions and filters directly on
  top of the game-first view: one search bar with player autofill, kickoff-window chips, and signal filters (`+EV`,
  `Good Price`, `Stats Edge`) that filter the game list and highlight matching lines inside each game.
- Present **Quick Picks** and **Best fits for this slip** as a compact, horizontally scrollable featured shelf—modeled
  on FanDuel's curated pick strips, but grounded in honest market math and plain-English reasons—at two levels:
  - **Week shelf:** sits above the games list (and in the main pane on desktop before a game is opened), offering
    swipeable **Quick Picks** cards (multi-leg or single-leg options you can **+ Add** straight to your slip like any
    other leg) when your slip is empty, or a compact **Finish my slip** card alongside top cross-game **Best fit** cards
    once legs are on the slip.
  - **Game shelf:** sits at the top of a focused game above its lines and props, showing the top conflict-free legs in
    that game plus at most one clearly labeled same-game stack (with an SGP-tax note) when one qualifies.
- Retire the **Starter base** terminology in favor of **Quick Picks** everywhere in the UI and docs, using the same
  **+ Add** action as any individual leg instead of "Load base".
- Keep every price paired with its **Hit chance** as a whole percent (`52% -120`), keep every unfamiliar term one tap
  from plain English, and keep every pick allowed (warn, never block).
- Keep existing deep links and Tier 2 detail sheets (bet breakdown, player lines, game research) working seamlessly via
  a tap on any featured card or board row.

**Non-goals:**

- Changing how Hit chance, Price tags, `+EV`, Parlay grade, or the construction linter are calculated.
- Adding new external APIs, paid stat feeds, celebrity endorsements, or LLM-generated copy.
- Removing the standalone Tier 2 bet breakdown or player lines sheets.
- Redesigning the slip hub, live view, Pick-Em, or Record Book.

## Decision

### Before

```mermaid
flowchart LR
  HUB["Slip Hub"] -->|"Pick my legs"| PICK["Pick Board<br/>(Game list -> Game detail + Dock)"]
  NAV["Build Tab"] --> BUILD["Slip Builder<br/>(3 sub-views + separate workbench)"]
  BUILD --> FITS["For your slip<br/>(Finish box + vertical card wall)"]
  BUILD --> SCRIPTS["By game<br/>(Script cards)"]
  BUILD --> EXPLORE["Search all<br/>(Flat filterable list)"]
```

### After

```mermaid
flowchart LR
  HUB["Slip Hub"] -->|"Pick my legs"| UNI["Unified Game-First Board<br/>(Target slip switcher + Sticky dock/tray)"]
  NAV["Build Tab"] --> UNI
  UNI --> WEEK["Week Featured Shelf<br/>(Quick Picks / Best Fits carousel)"]
  UNI --> FILTERS["Search + Window & Signal Filters<br/>(+EV, Good Price, Stats Edge)"]
  FILTERS --> GAMES["List of Games<br/>(universal center)"]
  GAMES -->|"tap game"| GAME["Focused Game View"]
  GAME --> G_SHELF["Game Featured Shelf<br/>(Best fits in this game + optional SGP w/ tax note)"]
  GAME --> LINES["Lines & Props<br/>(Category / Player / Grade)"]
  WEEK -->|"1-tap + Add"| UNI
  G_SHELF -->|"1-tap add"| UNI
  LINES -->|"1-tap add"| UNI
```

We will retire the separate three-tab Slip Builder layout and make the game-first Pick Board the universal picking and
slip-building screen, with **Best fits for this slip** delivered as a compact, FanDuel-style featured card shelf at the
top of the week view and inside each focused game.

Keeping two separate picking interfaces (Build vs. Pick Board) was rejected because it forces users to learn two layouts
for the same job and splits every improvement across two code paths. Keeping `For your slip` as a full-page vertical
feed of cards was rejected because it buries the NFL slate under a wall of repetitive cards and makes users hunt for the
game they actually want to bet. Copying sportsbook celebrity hype ("Gronk's Picks") was rejected because it clashes with
our philosophy—our shelf borrows the compact, scannable card-strip form factor while staying honest about fair odds, hit
chance, vig, and SGP tax.

This change amends `glossary` to replace the **Starter base** term with **Quick Pick**, matching the plain-English label
and `+ Add` action used across the unified board.

`complexity` is `medium` because this consolidates two server-rendered HTMX workspaces across the board, research, and
web layers—unifying Draft-slip binding, signal filtering, and week/game featured carousels—while preserving Versus
privacy, Boost goals, and engagement-tracking invariants. `risk` is `medium` because the change reshapes the primary
picking and Build entry points where server-side routing, privacy, and slip mutations are well covered by Go tests, but
phone-width carousel ergonomics and desktop split-pane layout need careful visual verification.

### Philosophy check

- **Fun, safer, or better understood?** Better understood and more fun: one natural game-first layout with bite-sized,
  honest featured picks instead of a cluttered wall of cards.
- **Nudge to bet more or chase?** No. The featured shelf respects open-slot limits, collapses or scrolls away cleanly,
  and never pushes extra legs.
- **Reads like "beat Vegas"?** No. Cards explain *why* a pick fits (low vig, fair price, cross-game balance, stats
  backing) with no lock or free-money language.
- **Clear in five seconds on a phone?** Yes—swipeable featured cards up top, then the familiar list of games right
  underneath.
- **Every price shows its Hit chance as a `%`?** Yes, on every featured card, game line, and prop.
- **Terms explained, advice ignorable?** Yes. Inline `?` / glossary links stay one tap away, and every pick stays
  allowed.

## ASCII Mockups

### 1. Phone — Week view (universal Build / Pick landing)

When your slip already has legs (e.g. 1 of 3 picked):

```text
+------------------------------------------+
| [< Slip]  Sunday Main  [v Switch slip]   |
+------------------------------------------+
| BEST FITS FOR THIS SLIP          [Hide]  |
| +--------------------+ +---------------+ |
| | * FINISH MY SLIP   | | +EV · LOW VIG | |
| | [Safe|Bal|Long]    | | DEN -2.5      | |
| | + HOU ML  70% -240 | | at CAR · 1p   | |
| | + DAL ML  67% -220 | | 52% -120      | |
| | Grade A · 23% +293 | | Clean game fit| |
| | [ + Add 2 legs   ] | | [+ Add] [Why?]| |
| +--------------------+ +---------------+ |
|   <-- swipe for more featured fits -->   |
+------------------------------------------+
| [ Search teams or players...           ] |
| [All] [Sun 1p] [Sun 4p] [SNF] [MNF]      |
| Filters: [+EV 3] [Good Price 14] [Stats] |
+------------------------------------------+
| GAMES (11 upcoming)                      |
| +--------------------------------------+ |
| | DEN @ CAR            Sun 1:00 PM ET  | |
| | DEN -2.5 (52%)  O/U 43.5  -135/+115  | |
| | [Good Price: 4] [+EV: 1] · 38 props> | |
| +--------------------------------------+ |
| | CHI vs TB            Sun 8:20 PM ET  | |
| | CHI -6.5 (49%)  O/U 47.5  -260/+215  | |
| | [Good Price: 2]          · 42 props> | |
| +--------------------------------------+ |
| | DET @ MIA            Sun 1:00 PM ET  | |
| | DET -6.5 (50%)  O/U 49.5  -275/+225  | |
| | [Good Price: 3]          · Load props| |
| +--------------------------------------+ |
+==========================================+
| Your slip · 1 of 3 · 61% -155  [Slip ^] |
+==========================================+
```

When your slip is empty (2+ open slots), the top shelf shows **Quick Picks** you can **+ Add** straight to your slip:

```text
+------------------------------------------+
| QUICK PICKS THIS WEEK            [Hide]  |
| +--------------------+ +---------------+ |
| | CLEAN LINES        | | ALL-DAY SWEAT | |
| | Low-vig game lines | | 1p + 4p + SNF | |
| | Grade A · 24% +290 | | Grade A · 18% | |
| | - DEN -2.5  52%    | | - BUF ML  64% | |
| | - CHI -6.5  49%    | | - KC -3   51% | |
| | [     + Add      ] | | [   + Add   ] | |
| +--------------------+ +---------------+ |
+------------------------------------------+
```

### 2. Phone — Focused game view (tapping DEN @ CAR)

```text
+------------------------------------------+
| [< All games]   DEN @ CAR   [Research]   |
| Sun 1:00 PM ET · Bank of America Stadium |
+------------------------------------------+
| BEST FITS IN THIS GAME           [Hide]  |
| +--------------------+ +---------------+ |
| | +EV · LOW VIG      | | STATS EDGE    | |
| | DEN -2.5           | | B. Nix O215.5 | |
| | 52% -120           | | Pass Yds      | |
| | Diff game from slip| | 53% -110      | |
| | [+ Add]    [Why?]  | | Hit 4 of L5   | |
| +--------------------+ | [+ Add] [Why?]| |
|                        +---------------+ |
| (Optional 3rd card: Same-Game Stack with |
|  honest "SGP tax trims payout" note)     |
+------------------------------------------+
| [All] [Lines] [Pass] [Rush] [Rec] [TDs]  |
| Group: [Category v]   Sort: [Popular v]  |
+------------------------------------------+
| v GAME LINES (3)                         |
|   Spread                                 |
|   [ DEN -2.5  52% -120 ] [ CAR +2.5 ... ]|
|   Total 43.5                             |
|   [ Over      51% -110 ] [ Under ...    ]|
|   Moneyline                              |
|   [ DEN       57% -135 ] [ CAR ...      ]|
|                                          |
| > PASSING (8)                            |
| > RUSHING (10)                           |
| > RECEIVING (14)                         |
+==========================================+
| Your slip · 1 of 3 · 61% -155  [Slip ^] |
+==========================================+
```

### 3. Desktop — Split-pane universal view

On desktop, the left rail is always the searchable, filterable **Games list**, and the main pane shows either the
**Week Featured Shelf** (when no game is selected) or the **Focused Game** (with its **Best fits in this game** shelf at
the top and Lines & Props below).

```text
+------------------------------------------------------------------------------+
| Sunday Main [v Switch slip]   Auto-updating              [Your slip: 1/3 ^]  |
+-------------------------------+----------------------------------------------+
| [ Search teams or players.. ] | DEN @ CAR · Sun 1:00 PM ET       [Research]  |
| [All][1p][4p][SNF][MNF]       +----------------------------------------------+
| [+EV 3] [Good Price 14]       | BEST FITS IN THIS GAME               [Hide]  |
|-------------------------------| +------------------+ +------------------+    |
| > DEN @ CAR     Sun 1:00 PM * | | +EV · LOW VIG    | | STATS EDGE       |    |
|   DEN -2.5 (52%) · O/U 43.5   | | DEN -2.5         | | B. Nix O215.5    |    |
|   [Good 4] [+EV 1] · 38 props | | 52% -120         | | 53% -110 · 4/5 L5|    |
|-------------------------------| | Diff game · Sun  | | Clean fit        |    |
|   CHI vs TB     Sun 8:20 PM   | | [+ Add]   [Why?] | | [+ Add]   [Why?] |    |
|   CHI -6.5 (49%) · O/U 47.5   | +------------------+ +------------------+    |
|   [Good 2]         · 42 props +----------------------------------------------+
|-------------------------------| [All] [Lines] [Pass] [Rush] [Rec] [TDs]      |
|   DET @ MIA     Sun 1:00 PM   | Group: [Category v]  Sort: [Popular v]       |
|   DET -6.5 (50%) · O/U 49.5   +----------------------------------------------+
|   [Good 3]         · Load     | v GAME LINES                                 |
|-------------------------------|   Spread                                     |
|   HOU @ LAC     Sun 4:05 PM   |   [ DEN -2.5  52% -120 ] [ CAR +2.5 48% +100]|
|   HOU -3.5 (54%) · O/U 44.5   |   Total 43.5                                 |
|   [Good 2]         · 31 props |   [ Over 43.5 51% -110 ] [ Under 43.5 49% ]  |
|                               | > PASSING (8)                                |
|   (Left rail scrolls cleanly) | > RUSHING (10)                               |
|                               | > RECEIVING (14)                             |
+-------------------------------+----------------------------------------------+
| Your slip · 1 of 3 · 61% -155 · Grade A · $10 profits $6.45      [Slip ^]    |
+------------------------------------------------------------------------------+
```

When no game is selected on desktop (e.g. landing on the **Build** tab), the right pane opens directly to the
**Week Featured Shelf** (Quick Picks when empty, or Finish my slip + Best fits for this slip across the week) plus a
quick prompt to pick any game on the left.
