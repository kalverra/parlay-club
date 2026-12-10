# Design: Losing-streak nudges on open slips

## Key decisions

- **Approach:** Add a pure, deterministic slump diagnostic function (`analyzer.BuildSlumpNudge`) that inspects a group's
  active losing streak (`CurrentLoss >= 3`, or `0-N` with `N >= 3` and zero wins) and the trailing losing slips'
  **Process vs. Outcome** and construction patterns from `replay.RecordGrades`, then render a compact sharp-friend
  heads-up banner inside `slip-panel` on open slips with an HTMX shortcut to switch `#slip-highlights` to **Safe** mode.
- **Touches:** `internal/analyzer` (new `slump.go` + tests), `internal/web` (`slips.go` wiring in `slipPageData`,
  `slips_test.go`), `web/templates/partials.html` (slump banner partial inside `slip-panel`), and
  `docs/concepts/analyzer.md`. No SQLite schema changes, no grading formula changes, and no pick blocking.
- **Done when:** When a group has 3 or more consecutive settled losses in the current season, every open slip displays a
  phone-first slump heads-up banner naming the streak, diagnosing whether losses were `Tough Beat` variance or fixable
  build issues (high leg count, Red conflicts, bloat, or high-hold props), and offering a working one-tap
  **Try Safe highlights** button when the highlights strip is visible; when the group wins or pushes a slip (or has
  fewer than 3 consecutive losses), the banner disappears.

## Context

The repo already computes every signal needed to diagnose an active slump, but never connects them to open slips:

- `internal/db/record.go` exposes `GradedSlipsForGroupSeason(ctx, groupID, season)` ordered chronologically by
  `(season, season_type, week_num, created_at, id)`.
- `internal/record/record.go` (`record.Build`) tracks `CurrentWin` and `CurrentLoss` (a `PUSH` slip resets both to 0).
- `internal/replay/cache.go` (`replay.Cache.GetOrCompute`) caches `RecordGrades`, which includes
  `Slips map[int64]string` (Parlay letter) and `SlipSummaries map[int64]SlipReviewSummary` (leg counts, Red conflict
  counts, bloat/vig signals).
- `internal/web/record.go` already has `h.loadRecordGrades(ctx, groupID, season)`, and `slipPageData` in
  `internal/web/slips.go` already loads `slip-panel` data for open slips and renders `#slip-highlights` with
  `id="slip-highlights"` and `data-highlights-wrap`.

```mermaid
flowchart LR
  DB[("SQLite: slips, legs")] --> Graded["GradedSlipsForGroupSeason"]
  Cache["replay.Cache.GetOrCompute"] -. "fail-soft" .-> SlipData["slipPageData (open slip)"]
  Graded --> SlipData
  SlipData --> Panel["slip-panel (Next card, Highlights, Legs)"]
```

## Approach

### Pure slump diagnostic (`internal/analyzer/slump.go`)

Keep all streak rules and sharp-friend copy in `internal/analyzer` (matching the invariant that literal grading and
advisory copy lives in the analyzer, never in templates):

```go
const MinSlumpStreak = 3

type SlumpSlipInput struct {
    SlipID       int64
    Result       parlay.Result // WON, LOST, PUSH
    LegCount     int
    ParlayLetter string        // empty when replay unavailable
    RedConflicts int
    HasBloat     bool
    HighHoldLegs int           // legs with hold >= 8%
}

type SlumpNudge struct {
    Streak      int      // active consecutive LOST count (>= MinSlumpStreak)
    Winless     bool     // true when season has 0 WON slips
    Headline    string   // sharp-friend headline
    Detail      string   // specific pattern read
    Levers      []string // 1-3 concrete, non-blocking suggestions
    SuggestSafe bool     // true when Safe highlights shortcut makes sense
}

func BuildSlumpNudge(slips []SlumpSlipInput, openSlipLegs int) *SlumpNudge
```

#### Diagnostic rules

1. **Streak detection:** Walk chronologically ordered graded slips (`WON`, `LOST`, `PUSH`). Count `currentLoss` (`WON`
   or `PUSH` resets to 0) and track `totalWins`. If `currentLoss < MinSlumpStreak`, return `nil`.
2. **Pattern classification over the trailing `currentLoss` losing slips:**
   - Count `toughBeats` (`ClassifyProcessResult(letter, ResultLost).Key == "tough_beat"`, i.e. `A`–`B` builds) vs.
     `bookDonations` (`"book_donation"`, i.e. `C`–`F` builds).
   - Compute average leg count across the losing streak (`avgLegs`), total Red conflicts (`redCount`), bloat count
     (`bloatCount`), and high-hold prop share (`highHoldCount`).
3. **Tailored copy & levers (sharp-friend tone, zero +EV lectures):**
   - **High-variance `Tough Beat` streak** (majority `A`–`B` grades, zero/low Red conflicts): reassure the group that
     the builds were clean ("0–5 on good tickets is brutal luck, not bad math"), and suggest trying **Safe** highlights
     or trimming 1–2 legs if they just want to see one cash (`SuggestSafe: true`).
   - **Fixable `Book Donation` / construction streak:** name the top 1–2 drivers in priority order:
     1. Recurring Red conflicts (`redCount > 0`): call out legs fighting each other and point to `#construction-review`.
     2. Heavy leg counts (`avgLegs >= 5` or `openSlipLegs >= 5`): note how every extra leg multiplies the ways to miss,
        and suggest testing a 2–3 leg build or switching to **Safe** mode.
     3. Bloat or high-hold props (`bloatCount > 0` or `highHoldCount >= currentLoss`): call out vig drag on props/chalk
        and suggest low-hold game lines.
   - **Fail-soft when replay grades are absent:** still fire on `currentLoss >= 3` using leg counts alone (headline +
     leg-count / Safe-mode lever) so a cold replay cache never hides or breaks the open slip.

```mermaid
flowchart LR
  Graded["Season Graded Slips"] --> Walk["Trailing Active Loss Streak (>= 3)"]
  Replay["replay.RecordGrades (optional)"] --> Classify["Process vs. Outcome + Habit Counts"]
  Walk --> Classify
  Open["Open Slip Leg Count"] --> Classify
  Classify -->|"majority A/B"| Tough["Tough Beat Nudge + Safe Shortcut"]
  Classify -->|"C-F / Red / 5+ legs / high hold"| Fixable["Targeted Habit Nudge + Concrete Levers"]
```

### Open-slip web wiring & template (`internal/web/slips.go`, `web/templates/partials.html`)

- In `slipPageData` (`internal/web/slips.go`), **only when `slip.Status == db.SlipOpen`**:
  - Load `GradedSlipsForGroupSeason(ctx, slip.GroupID, week.Season)` (lightweight indexed query) and fail-soft
    `h.loadRecordGrades(ctx, slip.GroupID, week.Season)`.
  - Build `[]analyzer.SlumpSlipInput` (using active leg counts from the slip and replay summary fields when available)
    and call `analyzer.BuildSlumpNudge(inputs, len(legs))`.
  - Attach `SlumpNudge *SlumpNudgeView` to `SlipPageData` (carrying `Headline`, `Detail`, `Levers`, `ShowSafeButton`
    when `nudge.SuggestSafe && data.HighlightsURL != ""`).
- In `web/templates/partials.html`, render a compact, collapsible or low-profile `slump-nudge` card inside `slip-panel`
  above `#slip-highlights` (only when `ne .Slip.Status "GRADED"` and `.SlumpNudge`).
- When `.SlumpNudge.ShowSafeButton` is true, render a button:
  `hx-get="/slips/{{.Slip.ID}}/highlights?risk=safe" hx-target="#slip-highlights" hx-swap="outerHTML"` so tapping it
  immediately swaps the highlights strip into **Safe** mode without a full page reload.

## Verification

- **Unit, race, & lint:** `go test -race ./internal/analyzer/... ./internal/web/... && golangci-lint run ./...`
- **Analyzer unit tests (`internal/analyzer/slump_test.go`):**
  - Fewer than 3 consecutive losses returns `nil`.
  - A `WON` or `PUSH` slip after 3 losses resets the streak and returns `nil`.
  - 3+ consecutive `A`/`B` losses produce the `Tough Beat` copy; 3+ losses with Red conflicts, 5+ average legs, or
    high-hold props produce the matching habit levers.
  - Winless season (`0-4`) reflects winless framing in the headline.
  - Missing replay grades (empty `ParlayLetter`) still fail soft and produce a valid leg-count/Safe-mode nudge.
  - Copy test verifies zero forbidden words (`+EV`, `edge`, `bankroll`, `win probability`).
- **Web integration tests (`internal/web/slips_test.go`):**
  - Open slip for a group with 3 straight settled losses renders the slump banner and the `hx-get` Safe-highlights
    button.
  - Locked or graded slip never renders the slump banner.
  - Group with a recent win or push does not render the banner.

## Risks

- **Replay cache cold-start latency on open-slip loads:** Calling `h.loadRecordGrades` on open slips could trigger a
  replay compute the first time a group opens a slip after a settlement. Mitigated because `GradedSlipsForGroupSeason`
  runs first and `loadRecordGrades` is only called when `currentLoss >= MinSlumpStreak`, and `replay.Cache` caches per
  `(groupID, season)` in memory.
- **Banner fatigue on phones:** A tall warning banner could push the slip legs below the fold at 375 px. Mitigated by
  keeping the banner compact (headline + 1-line detail + short bullet levers) and placing it cleanly with the highlights
  section without blocking any pick action.

## TODO

### Phase 1: Build deterministic slump-nudge evaluator in analyzer

Complexity: low (pure function over chronological slip inputs reusing existing `ClassifyProcessResult` and analyzer copy
conventions)

Risk: low (no I/O, no grading mutations, and full deterministic unit test coverage)

- [x] Implement `SlumpSlipInput`, `SlumpNudge`, and `BuildSlumpNudge` in `internal/analyzer/slump.go` (handling streak
  counting, `PUSH` resets, `Tough Beat` vs. `Book Donation` / Red-conflict / high-leg / high-hold diagnostics, and
  replay-absent fail-soft) with unit and tone tests in `internal/analyzer/slump_test.go`.

### Phase 2: Render slump heads-up on open slips with Safe-mode shortcut

Complexity: medium (coordinates `GradedSlipsForGroupSeason`, fail-soft `replay.Cache`, `slipPageData`, and HTMX target
wiring to `#slip-highlights`)

Risk: low (read-only derived banner on open slips only, guarded by streak threshold so non-slumping groups incur zero
replay overhead, covered by HTTP handler tests)

- [x] Wire `BuildSlumpNudge` into `slipPageData` in `internal/web/slips.go` (open slips only, skipping replay lookup
      when `currentLoss < MinSlumpStreak`), render the phone-first slump banner with the HTMX Safe-highlights button in
      `web/templates/partials.html`, add handler tests in `internal/web/slips_test.go`, and document the slump heads-up
      in `docs/concepts/analyzer.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
