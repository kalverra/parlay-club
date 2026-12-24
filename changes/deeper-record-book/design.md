# Design: Deeper Record Book

## Key decisions

**Approach:** Add a pure profile builder beside the existing `record.Build`, fed by one period (all time or one season).
Render standings and highlights first. Load slow parts, meaning replayed grades and box score margins, in follow-up
requests. Ruled out: storing stats or margins in new tables, because regrades and deletes would leave them stale.

**Touches:** The record package, its queries, the Record Book handlers and templates, and small exports from the
progress and analyzer packages. Grading, ranking rules, tag rules, the Weekly Recap, and the slip page stay the same.

**Done when:** A member with two seasons of legs opens their page on all-time numbers and can check each highlight
against the linked slip. Picking a season changes every number on the page. Standings and highlights appear without
waiting for any replay or box score.

## Context

```mermaid
flowchart LR
  DB[("SQLite")] --> SVC["record.Service"]
  CACHE["replay.Cache<br/>per group and season"] --> SVC
  SVC --> CORE["Build, BuildVersus,<br/>pickem.BuildRecord"]
  CORE --> WEB["web/record.go"]
```

- `LoadSeason`, `LoadVersusSeason`, and `LoadPickEmSeason` each resolve one season. With no `?season=` they pick the
  latest graded one. The builders already sort by season first, so they accept slips from several seasons.
- `LoadSeason` always calls `replay.Cache.GetOrCompute`. A cold season reloads archived odds for every settled slip. The
  cache lives in memory and is empty after each restart, and the app restarts several times a day.
- Three tags need replayed Price tags: Natural, Film Room God, and Glue Eater. Slip letters, Process vs. Outcome stamps,
  and the units chart's dot colors need replay too. The chart already draws neutral dots without it.
- **`games.boxscore_json` is not the final box score.** It is written only while a game is live and keeps the last live
  copy. The final one is the archived `espn:summary:{gameID}` response, read today by two copies of
  `loadArchivedBoxScore` in `internal/eval` and `internal/eval/picks`.
- One archived summary is about 600 KB of JSON and takes about 2 ms to parse on a fast laptop. Two seasons of props
  could mean a few hundred of them, plus slower CPUs in production.
- `db.Game` rows carry that large box score column, so all-time pages must not load full game rows.
- `internal/progress` knows how much each market normally varies (`sigmaMargin`, `propSpecs`, and so on).
  `internal/grader` turns a box score into a stat. `analyzer.pacingLabel` names kickoff windows.
- `live_prob_snapshots` holds whole-slip chances with a null `leg_id`. The Sweat Autopsy uses live rows only for a
  slip's peak, and needs at least two rows.

## Approach

### Period

`record.Period` is all time or one season. The URL carries it as `season`: missing means all time, a year means that
season, and anything else is a 400 as today.

- The `...ForGroupSeason` queries used by the Record Book take a period and drop the season clause for all time. Other
  callers, such as the home page, recap, and slump nudge, keep passing one season.
- Every link and form on these pages carries the period and mode: members, modes, charts, and the back arrow's parent.
- The snapshot on the group week page shows one season, so its link names that season.
- The season picker gains "All time" first. All-time rows show the year with the week, such as "2025 · Week 9".
- A season with nothing in the chosen mode shows the existing empty message and keeps the picker.
- Above 40 points, charts draw the full line but only mark the high, the low, and the latest point.

### Loading

```mermaid
sequenceDiagram
  participant B as Browser
  participant S as Server
  B->>S: GET /record (all time)
  S-->>B: Totals, standings, highlights, charts
  Note over S: Grades used only if every season is already cached
  opt some season is cold
    B->>S: GET /record/parts/graded
    S-->>B: Standings and charts again, with every tag and dot color
  end
  B->>S: GET /record/parts/closest
  S-->>B: Closest call
  opt person opens a section
    B->>S: GET /record/parts/report or /record/parts/history
    S-->>B: Grade report or slip list
  end
```

`GET /record/parts/{part}` and `GET /record/members/{id}/parts/{part}` return HTML fragments. Parts are `graded`,
`closest`, `report`, and `history`; `report` is group only. They take the same `mode` and `season`, use the same group
and member checks, and answer 404 for an unknown part or a stranger. A plain visit without HTMX redirects to the full
page.

- `replay.Cache` gains a read that returns grades only when cached. The main page uses it, so it never replays.
- While grades are cold, tags that need no replay show at once. The other three arrive with `graded`.
- If a fragment fails, the page keeps what it has. Tap-to-open sections show a short retry line.
- History shows 25 rows with a "Show more" link that takes an offset.

### Profile

`BuildProfile` is pure: no database, clock, or HTTP. It takes legs with their slip, week, result, odds, and a slim game
(teams, kickoff, final score), and returns highlights, tallies, patterns, and standout lines. Versus feeds it only valid
entries, from the matches `BuildVersus` already returns. Only WON and LOST legs count. Every list has a fixed tie order:
newest first, then leg ID.

| Highlight | Rule | Shown |
| --------- | ---- | ----- |
| Best bets | WON legs, longest odds first | 3 |
| Worst bets | LOST legs with minus odds, heaviest first | 3 |
| Worst beats | See below | 3 |
| Closest calls | Smallest closeness score, won or lost | 3 |
| Ride or die | Most legs backing a team, and a player | 3 each, 3+ legs |
| Can't stand | Most legs against a team, and a player | 3 each, 3+ legs |
| Good luck, bad luck | Best and worst flat-unit P/L by team or player, any side | 2 each way, 3+ legs |

The group page shows one best bet, one worst beat, and one closest call across all members, with names.

**Backing and betting against:**

| Leg | Team backed | Team bet against | Player |
| --- | ----------- | ---------------- | ------ |
| Spread or moneyline | The leg's team | Its opponent | |
| Team total over / under | The team / none | None / the team | |
| Game total | None | None | |
| Player over or yes | None | None | Backed |
| Player under or no | None | None | Bet against |

Players match by ESPN ID, then by normalized name. The opponent needs a linked game. For good and bad luck, a spread or
moneyline counts for the leg's team only.

**Worst beats** use Co-Op slips the member had a leg on. Slips with a recorded live peak of 50% or more come first,
highest peak first, the same bar as the recap's Brutal Beat. After those come slips with no usable live history that
missed by exactly one leg, most legs first. One grouped query reads the peaks, and a test holds it to the Sweat
Autopsy's number. Versus has no autopsy, so it uses the one-leg rule on the member's own ticket.

**Closest calls** score a leg as the gap between the final number and the line, divided by how much that market normally
varies. So 3 passing yards beats 3 receptions.

- `progress` exports that spread per market and line. Spreads, moneylines, and totals use the final score. Props use the
  archived box score through `grader`.
- Skipped: pushes, touchdown scorer bets, free-text bets, legs with no game or line, box scores not marked complete, and
  any leg whose gap disagrees with its saved result, which means someone graded it by hand.
- The two copies of `loadArchivedBoxScore` move to one shared loader. `record.Service` keeps each game's parsed players
  in memory, keyed by game and archive row, so a replaced summary reloads. It reads one game at a time and stops when
  the request ends.

**Patterns** are rows with record, hit %, and flat units: bet type, favorite or underdog, over or under, kickoff window,
and the last 10 decided legs. Bet type groups legs into spreads, moneylines, totals, and the market catalog's player
categories. A favorite is a minus spread or minus moneyline. Below `MinDecidedLegs` (6), a row shows its record with "–"
for hit %.

**What stands out** picks up to two rows with 8 or more decided legs that beat or trail their odds by 12 points or more,
the bar the Ball Knower and Certified Donkey tags use. The widest gap goes first. Each has a fixed sentence per pattern
and direction, such as "Thursday overs are not your friend: 2-9." With none, the page says "Nothing weird yet.
Suspicious." Last-10 form never makes a standout.

**Pick-Em** shows teams picked most, teams picked against most, and best and worst teams, using the same tally code. The
other highlights do not appear.

### Layout

- **Group page:** heading with mode and period, a compact totals strip, standings, three highlight cards, charts, then
  "How the grades held up" and "Every slip" as closed sections.
- **Member page:** name card with rank, tags, and what stands out; four numbers; best, worst, and closest cards; teams
  and players; patterns; the units chart; then "Every leg" as a closed section.
- Highlight cards reuse the ticket stub, mode rail, stamp, and avatar styles. Colors come only from theme tokens. Each
  card is one link to its slip.
- Standings use one compact row per member on phones, and the table from `sm:` up.
- `web/templates/record.html` is already 1,007 lines, so the new parts go in their own template files.

## Verification

- `go test -race ./...`, lint, and `good-vibes check` pass.
- Period: a two-season group in all three modes. All time equals both seasons together for counts, units, and dollars. A
  streak runs across the new year. Existing single-season tests pass with the season named.
- A link test loads each page with a mode and season and checks that every Record Book link keeps both.
- Profile table tests: every row in the highlight and backing tables, ties, one leg over and under each minimum, pushes,
  voids, a missing game, a player with and without an ID, and a member who left the group.
- Closeness: each market kind, a hand grade that disagrees, a missing or incomplete box score, and a stale
  `boxscore_json` that must be ignored.
- Peaks match `BuildSweatAutopsy` for the same slip, including one with only scheduled rows.
- Loading: with a cold cache, `GET /record` never calls replay and never reads a box score. After `graded`, the tags
  match what the page shows with a warm cache.
- Privacy: every part answers 404 for another group's member. Nothing calls an odds provider.
- Query plans and time for a seeded group with 3 seasons, 6 members, and 700 legs. The main page should render in under
  200 ms locally with a cold cache.
- By hand in the sandbox at 360 px and desktop, in every theme: a new group with no slips, a solo group, a member with 2
  legs, and one with many. Check the standout lines read like a friend.

## Risks

- **The first open after a restart is slow.** Only follow-up parts wait. Request timing already logs each route.
- **Closest calls are missing for some legs.** Old games may have no archived summary. The card simply has fewer
  entries.
- **Box scores fill memory.** Only games with a member's prop legs are kept, and only their player stats. Watch memory
  on the dashboard after release.
- **A highlight is wrong or unfair.** Each one links to its slip, so people can check it.
- **All time changes what `/record` means.** Old links without a season now show all time. Release notes should say so.
- **`signed-in-engagement` may land first.** Its coverage test will ask for `data-track` names on the new buttons.

## TODO

### Phase 1: All time and faster pages

Complexity: high (three builders, cached replay, and partial loads must agree on one period without changing any number)

Risk: medium (read-only, but it reworks every Record Book query and could show wrong totals, with strong table tests)

- [x] Add `Period` through the queries, service, handlers, picker, links, week labels, and charts for all three modes,
      with two-season tests and the link test.
- [ ] Add the cached-only grade read and the `graded`, `report`, and `history` parts, and stop the main pages from
      replaying, with cold-cache and privacy tests. Add the part routes to the client timing lists in Go and `app.js`.
      Update `docs/concepts/record-book.md` and `docs/reference/routes.md`.

### Phase 2: Highlights and patterns

Complexity: medium (rules across every market and mode, all in one pure builder with clear inputs)

Risk: medium (wrong labels would be public among friends, with table tests on every rule)

- [ ] Build best and worst bets, worst beats, team and player tallies, and the member page sections that show them, for
      Co-Op and Versus, plus the Pick-Em team highlights. Add "Worst beat" to `GLOSSARY.md`.
- [ ] Add patterns and the "what stands out" lines to the member page, with sentence tests.
- [ ] Share one archived box score loader, export market spread, and add the `closest` part to both pages, with the
      closeness tests. Add "Closest call" to `GLOSSARY.md`.

### Phase 3: New layout

Complexity: medium (two pages, three modes, and every theme share new parts)

Risk: medium (visual work that tests only check for structure)

- [ ] Rebuild the group page in the new order, with compact standings, group highlight cards, and closed report and
      history sections, for all three modes.
- [ ] Rebuild the member page in the new order for all three modes, and rewrite `docs/concepts/record-book.md` to match
      the finished pages.
