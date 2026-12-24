---
id: adr-deeper-record-book
title: Deeper Record Book
type: decision
summary: Turn each member's Record Book page into an all-time profile of highlights and patterns that can be filtered by season, and rebuild the group page around standings and stories instead of reports.
area: slips
touched:
    - GLOSSARY.md
    - cmd/server
    - internal/analyzer
    - internal/db
    - internal/eval
    - internal/eval/picks
    - internal/groups
    - internal/progress
    - internal/record
    - internal/replay
    - internal/sandbox
    - internal/web
    - scripts
    - web/static
    - web/templates
related:
    - archive
    - archive-size
    - data-sources
    - glossary
    - record-book
    - routes
closed: "2026-12-24"
builds_on:
    - adr-top-bar-navigation
---

# Deeper Record Book

## Context

The Record Book keeps score, but it does not tell you much about anyone. Friends asked what their patterns are, which
bets were their best and worst, how close they came, and which teams and players they keep riding.

A member's page shows four numbers, some tags, a chart, and every leg in date order. To learn that you lose every
Thursday over, or that one receiver has burned you four times, you have to read the whole list and count.

The group page has the opposite problem. The Co-Op view stacks totals, three charts, a leaderboard, a grade report, and
every graded slip in one long scroll. Each part arrived in its own change, and nobody has laid out the page as a whole.
The grade report sits above the slips, though most people come to see who is winning.

It also only shows one season at a time. At about two legs a week, a season is around 36 legs per person, too few to say
much about any one team or player.

The app already holds what we need. Each leg stores its market, team, player, side, line, and odds. Final scores and box
scores are saved too, so we can work out how far a leg was from its line.

```mermaid
flowchart LR
  SAVED["Saved legs, scores, box scores,<br/>live hit chances"] --> BOOK["Record Book"]
  BOOK --> TOTALS["Totals, tags, charts"]
  BOOK --> LIST["Every leg, newest first"]
  LIST -.->|"count it yourself"| WHO["What kind of bettor am I?"]
```

## Goals and non-goals

**Why now:** People asked for it, and the regular season is nearly over, which is when they will look back.

**Goals:**

- Open on all-time numbers, with a filter for any single season. The filter covers the whole page and stays set as you
  move between the group, its members, and the three modes.

- Show each member's highlights for the period on screen:

  | Highlight | What it means |
  | --------- | ------------- |
  | Best bets | Winning legs with the longest odds |
  | Worst bets | Losing legs that were the heaviest favorites |
  | Worst beats | Lost slips that came nearest to cashing |
  | Closest calls | Legs that finished nearest their line, won or lost |
  | Ride or die | Teams and players they back most, with the record |
  | Can't stand | Teams they bet against most, and players whose unders they take most |
  | Good luck, bad luck | Teams and players that have paid them or burned them most |

- Show each member's patterns: record by bet type, favorites against underdogs, overs against unders, kickoff window,
  and recent form.

- Lead each member's page with one or two plain sentences on what stands out, in the app's sharp-friend voice.

- Show the group's own best bet, worst beat, and closest call, with names.

- Link every highlight to the slip behind it.

- Never call something a pattern on a handful of legs. Below a minimum count, show the raw record or leave it out.

- Put the standings and highlights first on a phone. The grade report and full history stay one tap away.

- Match the ticket and arcade look of the rest of the app in every theme.

**Non-goals:**

- Changing how legs are graded, how members are ranked, or what the current tags and charts mean.
- Mixing modes. Co-Op, Versus, and Pick-Em keep separate numbers. Pick-Em gets the new layout and its team highlights;
  the rest do not apply to straight-up picks.
- Stats across groups. The active group still sets the scope.
- Filters finer than a season, such as custom dates or single weeks.
- Advice on what to bet next, or using these stats in the analyzer.
- LLM-written summaries, new outside data, or spending odds credits.
- Sharing a member's page as an image or public link.

## Decision

Turn each member's Record Book page into an all-time profile of highlights and patterns that can be filtered by season,
and rebuild the group page around standings and stories instead of reports.

### Before

```mermaid
flowchart TD
  subgraph GROUP["Group page"]
    direction TB
    A["One season's totals"] --> B["Units chart"] --> C["Leaderboard"] --> D["Grade report"] --> E["All slips"]
  end
  subgraph MEMBER["Member page"]
    direction TB
    F["Four numbers and tags"] --> G["Chart"] --> H["All legs"]
  end
  C --> F
```

### After

```mermaid
flowchart TD
  subgraph GROUP["Group page"]
    direction TB
    A["All-time or one season (NEW)<br/>Totals and leaderboard (MOVED UP)"] --> B["Group highlights (NEW)"] --> C["Charts"]
    C --> D["Grade report and all slips<br/>one tap away (CHANGED)"]
  end
  subgraph MEMBER["Member page"]
    direction TB
    F["What stands out (NEW)"] --> G["Best, worst, closest (NEW)"] --> H["Teams and players (NEW)"]
    H --> I["Patterns (NEW)"] --> J["All legs, one tap away (CHANGED)"]
  end
  A --> F
```

Everything is worked out when the page loads, from data already saved, the way tags and charts work now. Storing the
stats would make loads cheaper, but every regrade or deleted slip could leave them wrong.

All time is the default because patterns need legs, and one season has few. The cost is that the leaderboard opens on
career standings, so this season's race is one tap away. Tags and rankings keep their rules and minimums and apply them
to whichever period is showing.

All-time grades mean replaying every past season, which is slow the first time. Standings and highlights must not wait
for that, so the grade report loads when someone opens it.

More tags would be the smaller change. But a tag says you are bad at something without showing which bets, and the page
is already crowded. Keeping the old layout and adding these sections would only make the scroll longer, so the content
and the layout move together.

Some legs cannot be measured. Free-text bets have no line, and old hand-entered legs may have no linked game, so they
count toward records but not toward closest calls. A miss of 3 passing yards is also much closer than a miss of 3
receptions, so closeness has to be judged against the size of the line. When a lost slip has no live history, its worst
beat score falls back to how few legs missed.

`complexity: medium` fits because the work follows the existing Record Book pattern but joins legs, scores, box scores,
and live history under rules that must hold for every bet type, across one season or many. `risk: medium` fits because
the pages only read data and the math is easy to test, but load time grows with each season, and layout and tone need a
person to look.

## Overview

### Before

```mermaid
flowchart LR
  DB[("SQLite: one season")] --> REPLAY["Replay archived odds<br/>on every cold load"]
  REPLAY --> PAGE["One long group or member page:<br/>totals, charts, report, every slip or leg"]
```

### After

```mermaid
flowchart LR
  PAGE["Main page: totals, standings or member numbers,<br/>highlights, patterns, charts"]
  DB[("SQLite: all time or one season")] --> PAGE
  CACHE["Grades already cached"] --> PAGE
  PAGE -->|"on load"| SLOW["graded (if cold) and closest parts"]
  PAGE -->|"on open"| CLOSED["report and history parts"]
  ARCHIVE[("Response archive")] --> SLOW
  ARCHIVE --> CLOSED
```

## Consequences

- Easier: a member's habits, best and worst bets, and close calls show without counting legs by hand, across seasons.
- Easier: the main pages no longer wait for odds replay or box scores, even just after a restart.
- Easier: a new slow section can be added as a Record Book part without slowing the main page.
- Harder: the response archive is no longer research data only. Pruning it now removes closest calls and replayed grades
  from the Record Book.
- Harder: one screen is built from several requests, so grade-dependent and box-score content can arrive late or not at
  all.
- Harder: `/record` without a season now means all time, so old links and bookmarks show career numbers.
- Revisit: load time and memory as seasons pile up. All-time pages do more work each year, and the parsed box score
  cache has no eviction.

## Alternatives considered

- Storing stats or closeness margins in new tables: cheaper loads, but every regrade or deleted slip could leave them
  wrong.
- Defaulting to the current season: it keeps this season's race up front, but one season has too few legs to show
  patterns.
- Adding more tags: a smaller change, but a tag does not show which bets earned it, and the page was already crowded.
- Keeping the old layout and appending the new sections: it would only make the scroll longer.
- Replaying grades before rendering: simpler, but standings would wait on every past season after each restart.
- Reading `games.boxscore_json` for closest calls: it holds the last live copy, not the final box score.

## Implementation notes

- The design put a `closest` part on both pages but gave no spread for count props. They use `sqrt(max(line, 1))`, a
  Poisson-style estimate, so their ranking against other markets is rougher.
- Sign rules the design left out came from review: good luck needs positive units and bad luck negative, and Pick-Em
  best and worst teams need a winning or losing record. A list can therefore be empty.
- A group worst beat on a slip where several legs missed names no one.
- A failed `closest` fragment leaves its loading placeholder on screen. Only the tap-to-open sections show a retry line.
- On a cold member page, `graded` refreshes the tag strip only. Chart point details lack replay grades until a reload.
- The first open of the grade report or history after a restart still pays for replay.
- The handoffs record no timing run against the design's 200 ms target (3 seasons, 6 members, 700 legs) and no sandbox
  pass by hand at phone and desktop widths across themes. Treat both as unchecked.

## Follow-ups

- Check both Record Book pages by hand in the sandbox at 360 px and desktop, in every theme, with an empty group, a solo
  group, a 2-leg member, and a heavy member. Confirm the standout lines read like a friend.
- Seed 3 seasons, 6 members, and 700 legs, then measure the cold main page against 200 ms and review its query plans.
- Show a short failure line, with retry, when a `closest` fragment fails, in place of the endless loading card.
- Refresh the member chart along with the tag strip when the member `graded` part loads.
- Tell the group that `/record` now opens on all time and how to pick a single season.
- Watch Cloud Run memory after release, and bound the parsed box score cache if it grows too far.
