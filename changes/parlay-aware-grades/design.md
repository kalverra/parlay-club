# Design: Grade slips and legs for the parlay they are

## Context

Grading lives in `internal/analyzer`. `V2Engine.EvaluateSlip` (`grade_v2.go`) has two return paths that build a
`SlipGrade`: `buildSingleLegSlipGrade` for one graded leg, and the multi-leg path that ends at the `SlipGrade{...}`
literal near the bottom of the function. Both already set `Reach: ReachFor(prob)` from the calibrated joint (or the one
leg's calibrated chance). Thin slips leave `Reach` empty.

The multi-leg score is the price pillar (Nth root of the joint edge, `scoreSlipPriceVigPillar`), plus the coherent-stack
credit, then the danger and warn caps (`v2CapDangerMax`, `v2CapWarnMax`). `letterForScore` maps it onto
`V2Config.BandA..BandD` (85, 73, 60, 48). `displayGradeForScore` adds `+`/`-` in thirds of each band.
`buildMultiLegSlipDiagnostics` sets the slip's `DisplayGrade` and `Descriptor`. Slips pass `allowLongshot=false`, so the
15% "Longshot" descriptor only ever shows on legs and one-leg slips.

`SlipGrade.Letter` and `Score` have two kinds of readers today, and this change splits them:

| Reader | File | Reads the letter as |
| --- | --- | --- |
| Slip glance card, drawer, tray | `internal/web/analyzer.go` `SlipGradeView`, `web/templates/partials.html` | what to show |
| "N-leg A-grade combo" highlight | `internal/board/highlights.go` (combo candidate) | what to show |
| Eval slip bands, calibration, factor stats | `internal/eval/metrics.go` | price/build quality |
| Record Book slip grade, Process vs. Outcome | `SuiteReport.SlipGrades` → `web.loadEvalGrades` → `record.go`, `slips.go` | price/build quality |

Leg fit is attached in `attachLegFits` (`grade_v2_fit.go`), which fills
`LegFit{Letter, Score, Role, CondProb, PayoutLift, Reasons}`. Roles come from `fitRole` (first match) and their labels
from `LegRole.Label` (`grade.go`). Role keys are used as `data-leg-role` attributes and in tests.

Target size is only known in `internal/web`: `slip.LegsPerMember` and the slip's `members`. `slips.go` already computes
`len(members) * slip.LegsPerMember` inline for the "x/y Picks" label. Both grading call sites, the slip page
(`slips.go`, `analyzerView`) and the pick tray (`pick.go`, `analyzerView`), have `slip` and `members` loaded.

Percent text comes from `formatImpliedChance` in `internal/web/slips.go`. The analyzer cannot import `web`, so any
analyzer-built copy that shows a sub-1% chance needs that formatter moved down to `internal/parlay`.

```mermaid
flowchart LR
  subgraph analyzer
    EV[V2Engine.EvaluateSlip] --> SG[SlipGrade Letter/Score/Reach]
    EV --> FIT[attachLegFits → LegFit]
  end
  subgraph web
    AV[analyzerView] --> SGV[SlipGradeView]
    LEG[loadEvalGrades] --> REC[Record Book + Process vs. Outcome]
  end
  SG --> AV
  SG --> EVAL[eval metrics slip bands] --> LEG
  SG --> HL[board combo highlight: Letter == A]
```

## Approach

### Two letters: build grade and reach-capped shown letter

`SlipGrade.Letter`, `Score`, `Diagnostics.DisplayGrade`, and `Diagnostics.Descriptor` keep their meaning: the build
grade. A new pointer sits beside them, following the leg-fit precedent of hanging new meaning next to the old field
rather than redefining it.

```go
// ReachCap is the letter a slip shows once its Reach caps the build grade.
// Nil when Reach did not lower the score.
type ReachCap struct {
    Letter       string // "B" or lower
    Score        int    // squeezed score
    DisplayGrade string // e.g. "B-"
    Descriptor   string // roast descriptor when the letter dropped, else the build descriptor
    Line         string // "Capped at B: 4.8% to hit. Pretty build, long walk home."
}

type SlipGrade struct {
    // ...existing fields...
    Capped *ReachCap
}
```

`applyReachCap(g SlipGrade, cfg V2Config) SlipGrade` runs once at both return paths of `V2Engine.EvaluateSlip`, after
every other cap. The v1 engine never sets `Reach`, so it never caps. Eval and Process vs. Outcome keep reading `Letter`
and need no change; the combo highlight and the web views read the shown letter.

```mermaid
flowchart TD
  S[build score after danger/warn caps] --> R{Reach.Key}
  R -->|realistic / fun_shot / empty| N[Capped = nil]
  R -->|long_shot| L["floor = BandB, ceiling = BandA-1"]
  R -->|lottery| T["floor = BandC, ceiling = BandB-1"]
  L --> Q{score > floor?}
  T --> Q
  Q -->|no| N
  Q -->|yes| SQ["squeezed = floor + round((score - floor) × (ceiling - floor) / (100 - floor))"]
  SQ --> D{squeezed < score?}
  D -->|no| N
  D -->|yes| C[Capped = letter, display grade, descriptor, line]
```

The squeeze is linear from the capped band's floor to 100, mapped onto floor to ceiling. It keeps order (a higher build
score never shows lower), leaves scores at or below the floor alone, and never exceeds the ceiling. Worked numbers:

| Build | Reach | Shown |
| --- | --- | --- |
| A 91 | Long shot (4.8%) | 73 + round(18 × 11 / 27) = **B 80** |
| A 91 | Lottery (0.4%) | 60 + round(31 × 12 / 40) = **C 69** |
| B 77 | Lottery | 60 + round(17 × 12 / 40) = **C 65** |
| B 75 | Long shot | 73 + round(2 × 11 / 27) = **B 74** |
| C 62 | Long shot | unchanged |

Scores inside the capped band also drop a little. A clamp at the ceiling would avoid that, but it would make a B 84 and
an A 99 Long shot show the same score. Ordering matters more.

Descriptors: when the shown letter is lower than the build letter, `Descriptor` becomes **Wishful Build** (Long shot) or
**Scratch-Off** (Lottery). When only the score moved, it keeps the build descriptor, because that one still says
something true about price or script. `Line` always shows when `Capped` is set:

- Long shot: `Capped at B: 4.8% to hit. Pretty build, long walk home.`
- Lottery: `Capped at C: 0.4% to hit. A scratch-off with extra steps.`

The cap line is **not** a `GradeFactor`. `SlipGrade.Factors` feeds eval factor stats (`recordFactors`), and a cap factor
would leak the shown letter into price calibration. The web shows it as a view-only row above the drawer's diagnostics
list with `data-diag-row="reach_cap"` and a delta of `shown - build`. The row lives in its own `GradeView` fields
(`CapLine`, `CapDeltaText`) rather than `Grade.Factors`, because the drawer renders pillar rows, not factor rows, on a
v2 slip.

### Web: show the capped letter

`SlipGradeView` uses `Capped`'s letter, score, display grade, and descriptor when it is set, and the build values when
it is not. `GradeView` gains `CapLine string`. The drawer shows `CapLine` at the top of the factor list. The glance card
is unchanged: it already renders `DisplayGrade · Descriptor` and the Reach chip. `web/analyzer.go`'s Hit Chance pillar
note ("without changing the letter") and `internal/analyzer/docs.go`'s band copy are updated to describe the cap.

The combo highlight (`highlights.go`) keeps an A-only rule but checks the shown letter, so "3-leg A-grade combo" never
lands on a slip as a B. A helper `func (g SlipGrade) ShownLetter() string` keeps that one-liner honest.

The Record Book and Process vs. Outcome stay on the build letter. A slip that showed C 69 before kickoff shows A in the
Record Book. That mismatch is deliberate for now (see Risks); the Record Book grades price.

### Fit context

`LegFit` gains two numbers and a line, filled in `EvaluateSlip` once the slip grade is built (after `attachLegFits` and
the multi-leg grade), where the calibrated joint the Reach chip uses and `EstTicketDec` are in scope:

```go
type LegFit struct {
    // ...existing fields...
    PayoutShare float64 // 1 - 1/PayoutLift: share of the ticket payout this leg carries (0 when no lift)
    WithoutProb float64 // SlipGrade.CalibratedProb / CondProb, clamped to (0, 1); 0 when unknown
    TicketLine  string  // "Adds 1.10× to a 22.9× ticket, 9% of the payout. Without it: 5.3% to hit, not 4.8%."
}
```

`WithoutProb` divides the same calibrated joint the Reach chip shows, so the "not 4.8%" always matches the chip.
`CondProb` comes from the fair copula joint and the chip from the calibrated joint, so `WithoutProb` is the ticket's
chance under the calibrated joint, not a second copula call. The ticket payout is `EstTicketDec`, which `PayoutLift`
already uses. When any same-game group exists (`CorrTaxPct > 0`), the line says "about 22.9×" because that number is an
estimate of the book's price.

`PayoutShare` is linear: the part of the payout that vanishes without the leg. A 1.10× lift carries 9%. A log share
would read 3% for the same leg, which undersells it to anyone reading "of the payout."

`formatImpliedChance` moves to `parlay.FormatChance` so analyzer copy shows the same `0.4%` / `<0.1%` text as the chip.
`web` calls the new function; the template-wide "no `1 in` copy" test covers both.

The drawer shows `TicketLine` under the fit reasons. The fit letter, `CondProb`, `PayoutLift`, and role rules do not
change.

### On pace

```mermaid
sequenceDiagram
  participant H as web handler (slip page / tray)
  participant S as slips.TargetLegs
  participant A as analyzer
  participant V as analyzerView
  H->>S: members, slip.LegsPerMember, len(legs)
  S-->>H: target = max(members × legsPerMember, len(legs))
  H->>V: legs, signals, names, engine, target
  V->>A: EvaluateSlip(legs, games, stats)
  A-->>V: SlipGrade
  V->>A: OnPaceFor(grade, len(legs), target)
  A-->>V: OnPace, ok
  V-->>H: AnalyzerView{Grade: GradeView{OnPace...}}
```

`slips.TargetLegs(members, legsPerMember, legsOnSlip int) int` replaces the inline `len(members) * slip.LegsPerMember`
in the "x/y Picks" label, so both places agree. `analyzerView` gains a `target int` argument; `0` means no target and no
on-pace line.

`GradingEngine.EvaluateSlip` keeps its signature. The projection is a pure function over the finished grade, so evals,
highlights, and research never see a target:

```go
type OnPace struct {
    Reach  Reach  // band and projected chance at Target
    Target int
    Line   string // "On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite."
}

// OnPaceFor projects the slip's per-leg chance out to target legs.
func OnPaceFor(g SlipGrade, legsOnSlip, target int) (OnPace, bool)
```

Rules:

- `ok` is false when `g.Reach.Key == ""`, `target <= legsOnSlip`, or no leg is graded.
- `n` counts graded legs (non-empty `Letter`, not `ThinData`). Per-leg chance is `p = CalibratedProb^(1/n)`. The
  projection is `CalibratedProb × p^(target - legsOnSlip)`.
- Using the joint's geometric mean keeps same-game correlation already in the slip and avoids splitting a copula group
  into per-leg pieces. The arithmetic mean of leg chances would overstate the projection.
- A one-leg slip projects from that leg's own chance. It keeps its standalone letter; there is still no fit below two
  graded legs.

Lines by projected band:

- Realistic: `On pace for Realistic: about 31% at 6 legs. Responsible. Boring, but responsible.`
- Fun shot: `On pace for a Fun shot: about 14% at 6 legs.`
- Long shot: `On pace for a Long shot: about 4% at 6 legs. Bring snacks.`
- Lottery: `On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite.`

`GradeView` gains `OnPaceKey`, `OnPaceChip`, and `OnPaceLine`. The glance card shows a second muted chip after the Reach
chip ("On pace: Lottery ticket · 0.5% at 6"). The drawer shows the full line under the Reach bar. The tray uses the same
view. At phone width the chips wrap; nothing scrolls sideways.

The projection never touches `Capped`, `Letter`, or `Score`.

### Tone

The product rule in `AGENTS.md` changes from "Friendly, never blocking" to "Funny, never blocking": analyzer copy may
roast the bet and the build, may name the owner the way fit reasons already do, and still never blocks a pick, lectures
about +EV, or tells the group to bet fewer legs. Jokes stay about the bet.

Role keys stay. Labels and fallback reasons change:

| Key | Old label | New label | Fallback reason |
| --- | --- | --- | --- |
| `odd_one_out` | Odd one out | **Saboteur** | `Fights another leg on this ticket. One of you is wrong.` |
| `passenger` | Passenger | **Dead weight** | `Adds only 1.04× to the payout. Along for the ride.` / `Lands about 95% of the time, so the payout barely notices.` |
| `stack_piece` | Stack piece | Stack piece | unchanged |
| `anchor` | Anchor | Anchor | unchanged |
| `payout_kicker` | Payout kicker | **Hail Mary** | `Adds 3.10× to the payout. Somebody's feeling brave.` |
| `lone_wolf` | Lone wolf | Lone wolf | `Adds its price and minds its own business.` |

Roast copy lives in Go next to the rule that writes it, as fit reasons already do. A small test keeps a banned-phrase
list (`+EV`, `expected value`, `fewer legs`, `bet less`, `bankroll`) over every role reason, cap line, and on-pace line,
so "mean" never drifts into "lecture."

### Rejected options

- **Put `Capped` into `Letter` and add `BuildLetter`.** Rejected: every price reader (evals, Record Book, Process vs.
  Outcome) would have to move, and any reader someone forgets silently gets the wrong meaning. Leaving `Letter` alone
  means a missed display surface shows a too-kind letter, which is the safer way to fail.
- **Pass target into `EvaluateSlip`.** Rejected: it changes the `GradingEngine` interface, the eval `rubricEngine`, and
  every caller for a display-only number.
- **Build the cap line and on-pace line in `web`.** Rejected: the leg fit already keeps its copy in the analyzer, and
  splitting roast copy across packages makes the banned-phrase test harder to keep whole.

## Verification

`go test ./...`, `golangci-lint run`, `good-vibes docs lint`, and `go generate ./...` (Tailwind) stay green.

Behavior to prove:

- **Squeeze property test.** For each of `long_shot` and `lottery`, every build score 0–100: the shown score never goes
  down as the build score goes up, never exceeds the ceiling, equals the build score at or below the floor, and `Capped`
  is nil exactly when the score did not move.
- **Band cases (cross-game, fair-priced, table test in `analyzer`).** Six -1000 legs (~53%) stay A with `Capped == nil`.
  Five -110 legs (3.1%) cap at B. Six -110 legs (1.6%) cap at C. A one-leg +900 slip (~9%) with an A build shows B. A
  thin slip has no Reach and no cap.
- **Week 12 regression.** A build A 91 at 4.8% shows B 80 · Wishful Build with the Long shot cap line. `Letter` stays
  `A`. `ClassifyProcessResult(Letter, Lost)` is still Tough Beat.
- **Evals unchanged.** Run `cmd/eval` on `benchmark_dataset.json` before and after Phase 1. Slip band counts, ROI per
  band, and slip factor stats match exactly. This proves the cap never reached a price reader.
- **Combo highlight.** A three-leg combo with an A build at 8% no longer surfaces as "A-grade combo."
- **Web view.** `SlipGradeView` for a capped grade shows the capped letter, display grade, descriptor, and `CapLine`.
  For an uncapped grade it is byte-for-byte the same as before (existing golden tests).
- **Fit context.** A -1000 leg on a 22.9× ticket at 4.8%: `PayoutShare ≈ 0.091`, `WithoutProb ≈ 0.053`, and the line
  reads "9% of the payout" and "5.3% to hit, not 4.8%". A same-game slip says "about". A leg with no lift has no
  `TicketLine`.
- **On pace.** Three graded legs at 7% with target 6 project to about 0.49% (Lottery). Target equal to legs on slip, or
  lower, returns `ok == false`. A one-leg slip at 52% with target 8 projects to about 0.53%. Four members × two legs
  with three legs on the slip gives target 8, and the "x/y Picks" label reads `3/8`.
- **Tone guard.** The banned-phrase test covers every role reason, cap line, and on-pace line. Role keys in
  `data-leg-role` are unchanged, so existing DOM tests keep finding them.
- **Phone check.** Load a capped six-leg slip and a three-of-eight slip at 375 px wide. The grade pill, Reach chip, and
  on-pace chip wrap without sideways scroll; the drawer shows the cap line, the ticket line, and the on-pace line.

## Risks

- **Shown vs. build drift.** A future surface may read `Letter` when it means "what to show." It would show a kinder
  letter, not a wrong price. Mitigation: `ShownLetter()` and a doc comment on `Letter` that names both readers.
- **Record Book mismatch.** The Record Book shows the build letter, so a slip that showed C pre-kickoff shows A after.
  People will notice. The Record Book doc says it grades price; a follow-up can show both.
- **Cliffs at 10% and 2%.** A 10.1% A 91 shows A 91; a 9.9% one shows B 80. A line move or the SGP hold can flip it on
  re-render. There is no hysteresis because grades are not persisted. The cap line names the chance, so the flip
  explains itself.
- **Most real tickets show C.** Eight -110 legs land in Lottery. That is the point, but if the group hates it, the fix
  is a band constant, not a redesign.
- **On pace is gloomy when members skip.** Target counts every member's quota. A member who never picks makes the
  projection too low. The line says "on pace," and it disappears once the slip locks.
- **Roast copy lands badly.** Copy is checked by tests for banned phrases, not for being funny. It is easy to revert:
  labels and lines are constants.

## TODO

### Phase 1: Cap the shown slip letter by Reach

Complexity: medium (a worker has to keep build and shown letters apart across analyzer, web, highlights, and evals, and
place the cap after every existing cap on both `EvaluateSlip` return paths)

Risk: medium (the shown letter changes on most multi-leg slips; price readers are guarded by the unchanged `Letter` and
an exact before/after eval comparison, but copy and DOM are checked only by view tests)

- [x] Add `ReachCap`, `SlipGrade.Capped`, `ShownLetter()`, and `applyReachCap` with the squeeze, roast descriptors, and
      cap lines, applied on both `V2Engine.EvaluateSlip` return paths; cover the squeeze property test, band cases, and
      the Week 12 regression, and prove evals unchanged with a before/after `cmd/eval` run. Change the `AGENTS.md`
      product rule from friendly to funny. Amend `GLOSSARY.md`: rewrite **Reach** (it now caps the shown letter), amend
      **Build grade** (it sits under a reach-capped shown letter and stays what Process vs. Outcome reads), and add
      **Reach cap**.
- [x] Show the capped letter in `SlipGradeView` and the glance card and drawer (`CapLine` as a view-only factor row),
      switch the combo highlight to `ShownLetter()`, and update the Hit Chance pillar note and
      `internal/analyzer/docs.go` band copy; cover with web view and highlight tests.
- [x] Docs: rewrite the Reach and Build Grade paragraphs in `docs/concepts/analyzer.md`, the Reach row in
      `docs/reference/analyzer-rules.md`, and note in `docs/concepts/record-book.md` that the Record Book and Process
      vs. Outcome read the build letter.

### Phase 2: Give leg fit its ticket context

Complexity: low (local additions to `LegFit` filled in one place, plus a formatter move with an existing pattern)

Risk: low (new fields and one drawer line; numbers are pinned by unit tests and the percent formatter by the existing
template-wide test)

- [x] Move `formatImpliedChance` to `parlay.FormatChance` and point `web` at it; add `PayoutShare`, `WithoutProb`, and
      `TicketLine` to `LegFit`, filled in `EvaluateSlip` from `CalibratedProb` and `EstTicketDec`, and render
      `TicketLine` under the fit reasons in the drawer; cover the -1000 leg case, the same-game "about" case, and the
      no-lift case.
- [x] Docs: add the ticket line to the leg-fit section of `docs/reference/analyzer-rules.md` and the drawer description
  in `docs/concepts/analyzer.md`.

### Phase 3: Show where a short slip is headed

Complexity: medium (routes target size from the slips domain through two handlers into `analyzerView` without touching
the grading engine interface, and adds a new projection with edge cases)

Risk: medium (new chip on the glance card and tray at phone width, which tests only partly cover; the projection is a
pure function with table tests)

- [x] Add `slips.TargetLegs` and use it for the "x/y Picks" label; add `analyzer.OnPace` and `OnPaceFor` with the
      geometric-mean projection and band lines; pass `target` into `analyzerView` from the slip page and the tray;
      render the on-pace chip and drawer line; cover the 3-of-6, at-target, one-leg, and 3-of-8 cases and the
      phone-width check. Add **On pace** to `GLOSSARY.md`.
- [x] Docs: describe the on-pace chip in `docs/concepts/slips.md` and `docs/concepts/analyzer.md`.

### Phase 4: Roast the roles

Complexity: low (label and copy constants next to existing rules; role keys and assignment order stay fixed)

Risk: low (copy-only; role keys in the DOM are unchanged and the banned-phrase test pins the tone guard)

- [x] Rename the role labels (Saboteur, Dead weight, Hail Mary) and rewrite the fallback role reasons in
  `fitRoleReason`; add the banned-phrase test over every role reason, cap line, and on-pace line; update role label
  tests. Amend the **Leg role** entry in `GLOSSARY.md` with the new labels, and replace "never blames the picker" in
  `docs/reference/analyzer-rules.md` with the funny-not-preachy rule.

## Reviews

- [x] Final review: claude@claude-opus-5-5
