---
slug: live-today-board
status: implemented
created: "2026-12-31"
summary: Live shows a board of the games the viewer's active slips touch, with score, clock, the viewer's legs, and the last play that moved one, instead of an index of live slips.
accepted_by:
    - adam
accepted_at: "2026-12-31T21:04:37Z"
area: slips
amends:
    - architecture
complexity: medium
risk: medium
---

# Live as a today board

## Context

The Live tab is an index. It lists the viewer's active live slips across groups and offers an `Alive only` filter. With
one slip live, which is the common Sunday for a small group, the screen is a single card and roughly 700px of empty felt
at `412 × 915`. Of the 27 review screens it is the emptiest.

Everything a friend wants on Sunday already exists somewhere else in the app. The slip page carries the live hero with
the hit-chance chart, the leg rows with before-and-now chances, and the sweat autopsy. Scores, clocks, notable plays
with their sentiment, and per-leg live chances are already ingested and pushed over the live stream. None of it is
assembled on Live, so the tab is a doorway rather than a screen.

## Goals and non-goals

**Why now:** the live plumbing is in place and the tab is already the Sunday destination. What it shows is the gap, and
the gap is visible in the review screenshots without any new data.

**Goals:**

- Live shows a board of every game the viewer's active slips touch: score, clock, the viewer's legs on that game with
  their live chance, and the most recent play that moved one of those legs.
- Active slips stay on the screen as a compact strip above the board, so a group with several slips still sees all of
  them and can open any slip's live view in one tap.
- The tab is never blank. With nothing live it says when the next game the viewer is on kicks off and what is pending.
- Everything on the board updates on the existing live stream, with the same pause policy the rest of the app uses.
- The first game or slip starts within the same ~120px phone budget the other screens keep.

**Non-goals:**

- No new data source. If a score, play, or chance is not already ingested and streamed, it does not appear.
- No change to the slip page's live hero, chart, or autopsy.
- No change to the live-updates policy, stream lifetime, or credit floors.
- No league-wide scoreboard. The board is the viewer's games.
- No fourth tab, and no change to what counts as an active slip.

**Philosophy check:** this shows the chance and the game state more plainly while people watch football. It adds no
price, no stake, and no suggestion to bet. It supports "show it before you say it" by putting the live picture first.

## Decision

Live becomes a today board. The top of the screen is the viewer's active slips as a strip; below it, one card per game
those slips touch, carrying the score, the clock, the viewer's legs on that game with live chance, and the last play
that moved one.

### Before

```mermaid
flowchart LR
  TAB["Live tab"] --> INDEX["Index of active live slips<br/>one card, mostly empty"]
  INDEX -->|tap| SLIP["Slip page<br/>hero, chart, autopsy, legs"]
  DATA["Scores, plays, live chances<br/>already ingested and streamed"] --> SLIP
```

### After

```mermaid
flowchart LR
  TAB["Live tab"] --> STRIP["NEW: active slips as a strip"]
  TAB --> BOARD["NEW: one card per game<br/>the viewer's slips touch"]
  DATA["Scores, plays, live chances<br/>already ingested and streamed"] --> BOARD
  STRIP -->|tap| SLIP["Slip page, unchanged"]
  BOARD -->|tap a leg or slip| SLIP
```

Assembling existing parts beats the obvious alternatives:

- **Leave Live as an index.** Rejected: it is empty most of the time it is opened, and the content it points to is
  already one tap from Week.
- **Fold Live into Week.** Rejected: it removes a destination people look for during games and makes the Week page
  longer.
- **Show every game on the slate.** Rejected: the board would be noise for anyone not on that game, and most of it is
  never ingested as live.

`complexity: medium` because the work composes a new view from the live game state, play impact, and per-leg chance view
models that already feed the slip page, and it has to keep the live stream updates and the pause policy behaving the
same on a screen that now holds several slips and games at once.

`risk: medium` because the screen is read-only but harder to verify than a static page: the content depends on live game
state that tests only partly exercise, and a mistake shows up as a missing card, a stale score, or a blank state that is
wrong rather than as lost data.

The architecture doc's cross-cutting section records that `/live` answers "how are my games going" for the viewer's
active slips, since that is a change in what the route is for.
