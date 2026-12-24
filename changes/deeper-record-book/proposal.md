---
slug: deeper-record-book
status: implementing
created: "2026-12-24"
accepted_by:
    - Adam Hamrick
accepted_at: "2026-12-24T15:58:03Z"
depends_on:
    - top-bar-navigation
area: slips
complexity: medium
risk: medium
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
