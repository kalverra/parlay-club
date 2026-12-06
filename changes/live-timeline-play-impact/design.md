# Design: Parlay-aware live timeline dots and play impact

## Context

Live and final game cards on a slip (and on public share pages) render a 4-quarter (or 4Q + OT) progress bar with dots
for notable plays, plus a compact list of those plays below the legs. Today the pipeline flows across four layers:

```mermaid
flowchart LR
  ESPN["internal/ingest/espn<br/>BoxScore.Plays"] --> Prog["internal/progress<br/>NotablePlaysForLegs"]
  Prog --> Web["internal/web<br/>gameNotablePlays -> NotablePlayView"]
  Web --> Tpl["web/templates/partials.html<br/>live-game-progress-bar & live-game-plays"]
```

Three gaps in the current implementation cause both problems:

1. **`internal/progress/plays.go` stops at boolean matching.** `anyMatcherHits` returns `true` on the first leg that
   matches `espn.Play`, discarding *which* legs matched and *how* the play moves them. `legPlayMatcher` does not carry
   the leg's `ID`, `Selection`, `Side`, `Line`, or team/player label.
2. **Coloring ignores the parlay.** `live-game-progress-bar` and `live-game-plays` in `web/templates/partials.html`
   derive color purely from `ScoringPlay` (`bg-positive` / `text-positive-ink`) and `Turnover` (`bg-danger` /
   `text-danger-ink`). A touchdown while holding an Under or opposing spread turns green; an opponent interception turns
   red.
3. **Timeline dots cannot be hovered or tapped.** `live-game-progress-bar` wraps markers in a `pointer-events-none`
   overlay and relies on a raw HTML `title` attribute. Desktop hover never fires, and mobile touchscreens have no way to
   inspect a dot.

Constraints to keep:

- Deterministic plain Go only—no LLM calls and zero additional external API requests.
- Use semantic design tokens (`bg-positive`, `bg-danger`, `bg-warning`, `bg-ink-muted`, `text-positive-ink`,
  `text-danger-ink`, `text-warning-ink`) so all site themes stay legible.
- Phone-first interaction: dots need usable touch targets and popovers must stay inside the viewport on narrow screens
  and survive HTMX `slip-updated` / `board-updated` swaps cleanly.

## Approach

### 1. Per-leg play impact evaluation (`internal/progress/plays.go`)

Extend `NotablePlay` and `legPlayMatcher` so every matched play collects every affected leg on that game, classifies the
directional impact per leg, and aggregates a net parlay sentiment.

```mermaid
flowchart TD
  Play["espn.Play<br/>(TeamAbbrev, Yards, Type, ScoringPlay, Turnover, Text)"]
  Matchers["All legPlayMatchers for game"]
  Eval["evaluateLegImpact(matcher, play)"]
  Impacts["[]PlayLegImpact<br/>LegID, Selection, Sentiment, Summary"]
  Net["aggregateSentiment(impacts)<br/>helps | hurts | mixed | neutral"]
  Out["NotablePlay<br/>+ Sentiment + Impacts"]

  Play --> Eval
  Matchers --> Eval
  Eval --> Impacts
  Impacts --> Net
  Impacts --> Out
  Net --> Out
```

**Types in `internal/progress`:**

```go
type PlaySentiment string

const (
    SentimentHelps   PlaySentiment = "helps"
    SentimentHurts   PlaySentiment = "hurts"
    SentimentMixed   PlaySentiment = "mixed"
    SentimentNeutral PlaySentiment = "neutral"
)

type PlayLegImpact struct {
    LegID     int64
    Selection string        // e.g. "BUF -3.5" or "Josh Allen Over 245.5 Pass Yds"
    Sentiment PlaySentiment // helps, hurts, or neutral
    Summary   string        // e.g. "Helps BUF -3.5", "+18 yds · Josh Allen Over 245.5 Pass Yds"
}
```

Add `Sentiment PlaySentiment` and `Impacts []PlayLegImpact` to `NotablePlay`.

**Deterministic directional rules per market:**

Normalize leg `Side` (`OVER`, `UNDER`; default `OVER` for `ANYTIME_TD` and player props with empty side) and resolve the
leg's backed team (from `leg.Team`, falling back to team abbrev parsed from `leg.Selection` or matched player team):

| Market | Play condition | Backed side / team | Impact |
| --- | --- | --- | --- |
| `SPREAD`, `ML` | `ScoringPlay` | `play.TeamAbbrev == legTeam` | `helps` ("Scoring play helps `<selection>`") |
| `SPREAD`, `ML` | `ScoringPlay` | `play.TeamAbbrev != "" && != legTeam` | `hurts` ("Opponent score hurts `<selection>`") |
| `SPREAD`, `ML` | `Turnover` | `play.TeamAbbrev == legTeam` | `hurts` ("Turnover hurts `<selection>`") |
| `SPREAD`, `ML` | `Turnover` | `play.TeamAbbrev != "" && != legTeam` | `helps` ("Opponent turnover helps `<selection>`") |
| `TOTAL` | `ScoringPlay` | `OVER` / `UNDER` | `helps` / `hurts` |
| `TOTAL` | `Turnover` | `OVER` / `UNDER` | `hurts` / `helps` |
| `TEAM_TOTAL` | `ScoringPlay` (for `legTeam`) | `OVER` / `UNDER` | `helps` / `hurts` |
| `TEAM_TOTAL` | `Turnover` (for `legTeam`) | `OVER` / `UNDER` | `hurts` / `helps` |
| `TEAM_TOTAL` | Play by other team | any | Do not match (prevents unrelated team scores from cluttering a team total) |
| `PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS` | `play.Yards > 0` | `OVER` / `UNDER` | `helps` / `hurts` (`"+<N> yds · <selection>"`) |
| `PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RUSH_REC_YDS` | `play.Yards < 0` | `OVER` / `UNDER` | `hurts` / `helps` (`"<N> yds · <selection>"`) |
| `RECEPTIONS` | Reception play | `OVER` / `UNDER` | `helps` / `hurts` (`"+1 rec · <selection>"`) |
| `PASS_TDS`, `ANYTIME_TD`, `KICKER_PTS` | `ScoringPlay` | `OVER` (or `ANYTIME_TD`) / `UNDER` | `helps` / `hurts` |
| Any player prop | `Turnover` (e.g. INT on QB or fumble on runner) | `OVER` / `UNDER` | `hurts` / `helps` |
| Any | Missing team abbrev or zero-yard non-scoring/non-reception play | any | `neutral` |

**Net parlay sentiment aggregation:**

- All non-neutral impacts are `helps` → `SentimentHelps`
- All non-neutral impacts are `hurts` → `SentimentHurts`
- Both `helps` and `hurts` present (e.g. a touchdown that helps `BUF -3.5` while hurting `Under 48.5`) →
  `SentimentMixed`
- No non-neutral impacts → `SentimentNeutral`

Note on `TEAM_TOTAL` matching: today `TEAM_TOTAL` sets `isTeamGame: true` and matches every scoring play/turnover in the
game regardless of team. Scoping `TEAM_TOTAL` matchers to `legTeam` (when known) makes both matching and sentiment
accurate.

### 2. View model and semantic coloring (`internal/web/slips.go`)

Extend `NotablePlayView` with:

```go
type NotablePlayImpactView struct {
    Selection  string
    Sentiment  string // "helps", "hurts", "neutral"
    Summary    string
    BadgeClass string
}
```

And on `NotablePlayView`:

- `Sentiment string` (`"helps"`, `"hurts"`, `"mixed"`, `"neutral"`)
- `DotClass string` — maps sentiment to semantic theme tokens:
  - `helps`: `bg-positive`
  - `hurts`: `bg-danger`
  - `mixed`: `bg-warning`
  - `neutral`: `bg-ink-muted`
- `TextClass string` — maps sentiment to semantic text tokens for the play list:
  - `helps`: `font-medium text-positive-ink`
  - `hurts`: `font-medium text-danger-ink`
  - `mixed`: `font-medium text-warning-ink`
  - `neutral`: `text-ink-muted`
- `Impacts []NotablePlayImpactView`

Keep `ScoringPlay` and `Turnover` on `NotablePlayView` if anything inspects them, or drop unused flags once templates
switch to `Sentiment` / `DotClass` / `TextClass`.

### 3. Interactive timeline dots and popover (`web/templates/partials.html`, `web/static/app.js`, `web/tailwind/input.css`)

```mermaid
sequenceDiagram
  participant U as User (desktop hover / phone tap)
  participant Dot as button[data-play-marker]
  participant JS as app.js play popover controller
  participant Pop as Popover card (clock + play + leg impacts)

  U->>Dot: pointerenter / focus / click
  Dot->>JS: openPlayPopover(dot)
  JS->>Pop: position above dot, clamp within card/viewport, remove hidden
  Pop-->>U: Shows clock, team, exact play text, and per-leg impact badges
  U->>JS: pointerleave (desktop) / outside tap / Escape / HTMX swap
  JS->>Pop: closePlayPopover()
```

**Markup & touch ergonomics:**

- Remove `pointer-events-none` from the `[data-play-markers]` container (keep `pointer-events-none` on the container
  background if needed and put `pointer-events-auto` on each dot button so the progress bar itself is not blocked).
- Render each marker as a `<button type="button">` with an invisible `h-6 w-6` hit target centered over the visible
  `h-2.5 w-2.5` colored dot (`ring-1 ring-surface`), `aria-expanded="false"`, and `aria-label` summarizing the play.
- Attach a hidden popover template or `data-play-popover` sibling element (rendered server-side in HTML—no JSON escaping
  fragility, works cleanly with HTMX swaps) containing:
  - Header: clock label + team abbrev + sentiment pill (`Helps parlay`, `Hurts parlay`, `Mixed impact`, or
    `Notable play`).
  - Body: full play description (`p.Text`).
  - Impact list: one row per `NotablePlayImpactView` with its colored dot/pill and summary.
- In `web/static/app.js`, add a small delegated controller:
  - On desktop (`pointerType === "mouse"`), `pointerenter` / `focusin` opens the popover and `pointerleave` / `focusout`
    closes it (unless pinned open by a click).
  - On touch or click, tapping a dot toggles its popover open (closing any other open play popover); tapping outside or
    pressing `Escape` closes it.
  - Clamp horizontal position (`left` offset) inside the game card / viewport so dots near 0% (Q1 start) or 100% (Q4
    end) never clip off-screen on a 375px phone.
  - Because the live progress bar is reused in both the slip hub and the public share page (`IsShare: true`), the same
    interactive popover works on both surfaces.
- In `live-game-plays`, color play rows using `.TextClass` and show a compact inline sentiment dot or impact hint so the
  list and timeline agree visually.

### Trade-offs

- **Server-rendered popover markup vs. JS-built DOM from `data-*` JSON:** Server-rendered hidden popover markup inside
  the marker wrapper avoids manual HTML escaping in JS, keeps styling in Tailwind utilities, and stays trivial to test
  with Go `httptest` assertions on rendered HTML.
- **Directional impact vs. per-play probability recomputation:** ESPN's `/summary` drives feed does not include running
  player box-score totals at every historical play, so directional impact is deterministic, exact for every play, and
  avoids noisy estimates.

## Verification

- Standard suite: `go generate ./... && golangci-lint run ./... && go test -short -race ./...`
- **Play-impact unit tests (`internal/progress/plays_test.go`):**
  - `SPREAD` / `ML`: backed team score = `helps`, opponent score = `hurts`, backed team turnover = `hurts`, opponent
    turnover = `helps`.
  - `TOTAL`: score on `OVER` = `helps`, score on `UNDER` = `hurts`; turnover on `UNDER` = `helps`, on `OVER` = `hurts`.
  - `TEAM_TOTAL`: only matches the backed team's plays; respects `OVER` vs `UNDER` polarity.
  - Player props (`PASS_YDS`, `RUSH_YDS`, `REC_YDS`, `RECEPTIONS`, `PASS_TDS`, `ANYTIME_TD`, `KICKER_PTS`): positive
    gain/score on `OVER` = `helps`, on `UNDER` = `hurts`; negative yards or turnover inverts.
  - Multi-leg same-game play: e.g. a BUF touchdown on a slip with `BUF -3.5` and `Under 48.5` produces `SentimentMixed`
    with both `PlayLegImpact` entries populated.
  - Unmatched / ambiguous team plays degrade cleanly to `SentimentNeutral`.
- **View and template tests (`internal/web/slips_unit_test.go`, `internal/web/slips_test.go`,
  `internal/web/static_test.go`):**
  - Verify `NotablePlayView` maps sentiments to semantic `DotClass` / `TextClass` and populates `Impacts`.
  - Verify rendered live slip and share page HTML contain interactive `button[data-play-marker]` elements (not blocked
    by `pointer-events-none`), popover content with play text and leg impact summaries, and parlay-aware classes.
  - Verify `app.js` includes popover open/close/escape/clamp wiring.

## Risks

- **Crowded dots on high-scoring games:** Multiple plays at similar timestamps can overlap on the 0–100% bar. Using
  `z-index` elevation on hover/focus/active dot and clean `button` hit targets mitigates this; verify visually in the
  offline Sunday sandbox at 375px phone width.
- **Ambiguous team abbreviations on ESPN plays:** If an ESPN play omits `TeamAbbrev`, team-dependent markets (`SPREAD`,
  `ML`, `TEAM_TOTAL`) could misclassify polarity. Guard by returning `SentimentNeutral` whenever `play.TeamAbbrev == ""`
  for team-dependent markets.
- **Popover clipping near card edges on phones:** Dots near `left: 2%` or `left: 98%` will clip if centered naively.
  Client-side viewport clamping in `app.js` keeps the popover inside the card bounds.

## TODO

### Phase 1: Parlay-aware play impact evaluation in progress engine

Complexity: medium (Requires extending play matchers across team, total, and player prop markets to track per-leg
polarity, Over/Under inversion, and multi-leg conflict aggregation without regressing existing player-name scoping.)

Risk: low (Pure deterministic Go logic in `internal/progress` with direct unit-test coverage and zero UI or persistence
side effects.)

- [x] Extend `NotablePlay` and `NotablePlaysForLegs` in `internal/progress/plays.go` to collect all matching legs per
      play, compute per-leg `PlayLegImpact` (`Sentiment`, `Selection`, `Summary`) across `SPREAD`, `ML`, `TOTAL`,
      `TEAM_TOTAL` (scoped to backed team), and player prop markets (`OVER`/`UNDER`/`ANYTIME_TD`), and aggregate net
      `PlaySentiment` (`helps`, `hurts`, `mixed`, `neutral`) with table-driven tests in
      `internal/progress/plays_test.go`.

### Phase 2: Parlay-accurate view models, interactive timeline popovers, and docs

Complexity: medium (Coordinates view-model mapping, shared live/share templates, phone-first hover/tap/clamp popover JS,
and HTMX swap compatibility across `internal/web` and `web/`.)

Risk: medium (Popover positioning, hover vs. tap ergonomics, and theme contrast rely on DOM behavior only partially
exercised by Go HTML tests, though mistakes affect display only and cannot corrupt data.)

- [x] Update `NotablePlayView` and `gameNotablePlays` in `internal/web/slips.go` to carry `Sentiment`, semantic
      `DotClass`/`TextClass`, and `Impacts`, and update `live-game-progress-bar` and `live-game-plays` in
      `web/templates/partials.html` (used by both live slip and share views) to render interactive
      `button[data-play-marker]` dots with server-rendered impact popovers and parlay-accurate coloring, with unit and
      rendered-HTML tests in `internal/web/slips_unit_test.go` and `internal/web/slips_test.go`.
- [x] Add the delegated timeline dot popover controller in `web/static/app.js` (and any needed styles in
      `web/tailwind/input.css`, rebuilt via `go generate ./...`) supporting desktop hover/focus, phone tap toggle,
      Escape and outside-tap dismissal, and horizontal viewport clamping, with static assertions in
      `internal/web/static_test.go`, and update `docs/concepts/slips.md` to document parlay-aware timeline coloring and
      play impact popovers.

## Reviews

- [x] Phase 2 review: agy@gemini-4-neon-medium
- [x] Final review: agy@gemini-4-neon-medium
