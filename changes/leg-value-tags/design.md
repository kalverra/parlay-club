# Design: Replace single-leg Value letters with price tags

## Context

`internal/analyzer` is the pure-Go grading engine. `GradeLeg` computes a `LegReport` containing `HitChance` and
`ValueGrade`, where `ValueGrade.Score` starts at `90` and sums deterministic `Explanation` rows (`chalk_tax`,
`hold_drag`, `key_good_side`, `key_bad_hook`, and `price_*`). Today both `gradeValue` and `gradeParlay` call the same
`valueLetter(score)` helper (`A` 85–100, `B` 73–84, `C` 60–72, `D` 48–59, `F` < 48).

Downstream packages read `ValueGrade` across four seams:

```mermaid
flowchart LR
  VG["analyzer.ValueGrade<br/>(Score, Letter, Verdict, Rows)"]
  VG --> Parlay["analyzer.ParlayGrade<br/>(averages Score; checks Letter != '')"]
  VG --> Board["internal/board<br/>(highlights, gradeSections, explorer)"]
  VG --> Replay["internal/replay<br/>(BuildRecordGrades.Legs)"]
  VG --> Web["internal/web + web/templates<br/>(review pills, slate badges, explorer chips, member history, /docs/grading)"]
```

Invariants to preserve:

- `ValueGrade.Score == 90 + Σ Rows.Impact` stays unchanged, and `ParlayGrade` continues averaging graded legs' numeric
  `ValueGrade.Score` into an `A`–`F` slip letter (which also drives `ClassifyProcessResult` in the Record Book).
- Every grading sentence lives in `internal/analyzer`, enforced by `value_copy_test.go` and web template copy tests.
- `/docs/grading` renders directly from `analyzer.Catalog()`, and existing `#value-grade` anchors remain valid.
- Leg pills render as pure-HTML `<details>` toggles at 375 px phone width without JavaScript.
- CSS uses semantic theme tokens (`--grade-clean`, `--grade-solid`, `--danger`) so light, dark, and high-contrast themes
  stay consistent (`--positive` remains reserved for settled wins).

## Approach

### Analyzer types and cutpoints

Introduce a typed `PriceTag` in `internal/analyzer/value.go`:

```go
type PriceTag string

const (
	PriceTagGood   PriceTag = "Good Price"
	PriceTagFair   PriceTag = "Fair Price"
	PriceTagRipOff PriceTag = "Rip Off"
)
```

- `PriceTags() []PriceTag` returns the display order: `Good Price`, `Fair Price`, `Rip Off`.
- `(t PriceTag) Slug() string` returns `"good"`, `"fair"`, `"rip_off"`, or `""` for URL query params, `data-value-pill`
  attributes, and CSS class mapping.
- `ParsePriceTag(raw string) (PriceTag, bool)` accepts either the slug (`good`, `fair`, `rip_off`) or the display label
  case-insensitively.
- `valuePriceTag(score int) PriceTag` maps the existing numeric score to the three production-calibrated bands:
  - `score >= 88` → `PriceTagGood`
  - `score >= 85` → `PriceTagFair`
  - `score <= 84` → `PriceTagRipOff`
- Split `parlayLetter(score int) string` into `internal/analyzer/parlay.go` with the existing `A`–`F` bands
  (`85 / 73 / 60 / 48`), leaving `ParlayGrade` and Record Book Process vs. Outcome untouched.
- Key `valueVerdicts` and `valueVerdictFallbacks` on `(PriceTag, code)` instead of `(letter, code)`, keeping the
  sharp-friend voice and zero forbidden words.
- Update `sectionCatalog` for `value_grade` (keeping anchor `value-grade`) to describe **Price tag** and the three tags
  with their score bands.

### Data flow across packages

```mermaid
flowchart LR
  Score["Value score (90 + Σ Impact)"] --> Tag["valuePriceTag(score)<br/>Good ≥88 · Fair 85–87 · Rip Off ≤84"]
  Score --> Parlay["gradeParlay → parlayLetter(score)<br/>A–F (unchanged)"]
  Tag --> VG["ValueGrade{Tag, Score, Verdict, Rows}"]
  VG --> Hi["board.SelectHighlights<br/>(PriceTagGood pool)"]
  VG --> Grp["board.gradeSections<br/>(Good / Fair / Rip Off / Ungraded)"]
  VG --> Exp["board.Explore<br/>(PriceTags filter & PriceTagCounts)"]
  VG --> Rep["replay.BuildRecordGrades<br/>(Legs[id] = string(Tag))"]
  VG --> Rev["web.valuePillView<br/>(Tag, Slug, priceTagClass)"]
  Rev --> Pill["partials.html leg-review-pills<br/>(whitespace-nowrap pill + receipt)"]
```

### Board, explorer, and replay seams

- **Highlights (`internal/board/highlights.go`):** `SelectHighlights` selects standalone highlights and combo legs from
  `report.Value.Tag == analyzer.PriceTagGood` (`≥ 88`). Fit-ranked highlights (`SlipLegs` set) still rank by
  `Value.Score` and lint fit.
- **Pick-board grouping (`internal/board/board.go`):** `gradeSections` buckets rows by `analyzer.PriceTags()` into
  sections keyed `price_good`, `price_fair`, `price_rip_off` with labels `Good Price`, `Fair Price`, `Rip Off` (plus
  `ungraded`). `groupGradeScore` checks `option.Report.Value.Tag == ""`.
- **Research explorer (`internal/board/explorer.go`):** Replace `ExploreQuery.Grades []string` and
  `ExploreResult.GradeCounts map[string]int` with `ExploreQuery.PriceTags []analyzer.PriceTag` and
  `ExploreResult.PriceTagCounts map[analyzer.PriceTag]int`, pre-populated with all three tags at zero.
- **Replay (`internal/replay/record.go`):** `BuildRecordGrades` writes `string(report.Value.Tag)` into
  `grades.Legs[report.LegID]` while keeping `grades.Slips[slip.SlipID] = review.Parlay.Letter`.

### Web pills, chips, cards, and styling

- **CSS (`web/tailwind/input.css` → `go generate ./...`):** Add `.price-good` (`--grade-clean*`), `.price-fair`
  (`--grade-solid*`), and `.price-rip-off` (`--danger*`) alongside `.grade-a`..`.grade-f` (which stay for `ParlayGrade`
  and Record Book slip badges).
- **View helper (`internal/web/analyzer.go`):** Add `priceTagClass(tag analyzer.PriceTag) string` returning
  `price-good`, `price-fair`, `price-rip-off`, or `grade-neutral`. Keep `gradeClass` for `ParlayGrade` and slip grades.
- **Leg pill (`internal/web/review.go`, `web/templates/partials.html`):** `ValuePillView` carries `Tag`, `Slug`,
  `Class`, `Score`, `Verdict`, and `Rows`. The pill renders `{{.Value.Tag}}` with `whitespace-nowrap` so `"Good Price"`,
  `"Fair Price"`, and `"Rip Off"` sit cleanly beside the hit-chance percent at 375 px width without wrapping mid-tag.
  The receipt header reads `{{.Value.Tag}} · {{.Value.Score}}/100` with the `/docs/grading#value-grade` help bubble.
- **Slate game cards (`internal/web/pick.go`):** `gameCardInsightsByGame` counts unpicked board rows per `PriceTag` and
  renders compact game-card count badges (`Good Price`, `Fair Price`, `Rip Off`) styled with `priceTagClass`.
- **Research explorer chips (`internal/web/research.go`):** `researchGradeChips` renders four chips (`All`,
  `Good Price`, `Fair Price`, `Rip Off`) backed by query values `""`, `"good"`, `"fair"`, `"rip_off"` and
  `ExploreResult.PriceTagCounts`.
- **Record Book member history (`internal/web/record.go`):** `buildMemberBets` styles `loaded.legGrades[leg.ID]` with
  `priceTagClass(analyzer.PriceTag(grade))` while slip grades keep `gradeClass`.
- **Grading guide (`web/templates/analyzer_guide.html`, `internal/web/docs.go`):** Update copy to explain single-leg
  **Price tags** (`Good Price ≥ 88`, `Fair Price 85–87`, `Rip Off ≤ 84`) separately from `A`–`F` **Parlay grades**.

### Transition strategy

Keep `ValueGrade.Letter` populated as a temporary bridge in Phase 1 so `internal/board` and `internal/web` continue
compiling while Phases 1 and 2 land, then delete `ValueGrade.Letter` in Phase 3 once every caller reads
`ValueGrade.Tag`. This keeps the repo green after every phase with zero temporary feature flags.

### Trade-offs considered

- **Reusing `ValueGrade.Letter` to hold `"Good Price"` strings** was rejected because `Letter` implies `A`–`F`, hides
  unmigrated callers from the compiler, and blurs single-leg tags with `ParlayGrade.Letter`.
- **Introducing new CSS theme custom properties** was rejected because the existing `--grade-clean`, `--grade-solid`,
  and `--danger` tokens already encode positive/neutral/warning price semantics across all three themes while keeping
  `--positive` reserved for settled wins.

## Verification

- Standard checks after every phase: `go generate ./...`, `golangci-lint run ./...`, `go test -short ./...`, and at the
  final gate `go test ./...` and `go test -short -race ./...`.
- **Analyzer boundaries:** Table tests verify exact score cutpoints (`88` → `Good Price`, `87` and `85` → `Fair Price`,
  `84` → `Rip Off`), unpriced/`OTHER`/missing-game legs yield empty `Tag`, `ParlayGrade` still produces `A`–`F` from
  mean leg scores, and `value_copy_test.go` passes with zero forbidden words.
- **Board & explorer:** Unit tests verify `SelectHighlights` picks only `Good Price` legs (and fit-ranked mode still
  ranks by score/lint), `gradeSections` groups into `Good Price` / `Fair Price` / `Rip Off` / `Ungraded`, and `Explore`
  filters and tallies `PriceTagCounts` accurately.
- **Web surfaces & phone width:** Handler tests verify `leg-review-pills` renders `Good Price` / `Fair Price` /
  `Rip Off` with `data-value-pill` slugs and receipts on slip, tray, board, research, and highlights; game cards show
  price-tag counts; explorer chips filter by `good` / `fair` / `rip_off`; Record Book member bets render leg price tags
  while slip grades keep `A`–`F` and Process vs. Outcome; `/docs/grading` renders the updated guide with `#value-grade`
  intact.
- **Docs lint:** `good-vibes docs lint` passes with zero errors after amending `ARCHITECTURE.md`, `GLOSSARY.md`, and
  living docs.

## Risks

- **Hidden `A`–`F` assumptions in templates or tests:** Deleting `ValueGrade.Letter` in Phase 3 guarantees compile-time
  detection in Go; template and HTML assertions are caught by `go test ./internal/web/...` and a repo-wide `rg` check
  for `data-value-pill`, `Value grade`, and `A-grade`.
- **Phone-width pill wrapping (375 px):** `"Good Price"` and `"Fair Price"` are wider than a single letter `"A"`. Using
  `whitespace-nowrap` on the pill summary inside the existing `flex-wrap` container keeps each pill intact and wraps the
  second pill cleanly onto the next line when a leg title is long.
- **Record Book Process vs. Outcome regression:** `ClassifyProcessResult` reads `ParlayGrade.Letter`, never
  `ValueGrade.Tag`. Replay and Record Book unit tests verify slip `A`–`F` grades and 2×2 outcome tags are unchanged.

## TODO

### Phase 1: Core analyzer price tags, verdicts, and catalog

Complexity: low (localized to internal/analyzer with clear existing score, verdict, and catalog patterns)

Risk: low (pure deterministic Go functions with full unit and copy-hygiene test coverage, keeping Letter as a temporary
bridge)

- [x] Add `PriceTag` (`Good Price` ≥ 88, `Fair Price` 85–87, `Rip Off` ≤ 84), `PriceTags()`, `Slug()`, `ParsePriceTag`,
      and `ValueGrade.Tag` in `internal/analyzer/value.go`, split `parlayLetter` into `internal/analyzer/parlay.go`,
      re-key `valueVerdicts` and `valueVerdictFallbacks` on `PriceTag`, update `sectionCatalog` in
      `internal/analyzer/catalog.go`, and update `internal/analyzer` unit and copy tests.

### Phase 2: Pick board, explorer, and replay integration

Complexity: medium (coordinates tag filtering, grouping, and facet counts across internal/board, internal/replay, and
their web query callers)

Risk: low (pure in-memory board, explorer, and replay logic with thorough unit and handler test coverage and no
persistence changes)

- [x] Update `SelectHighlights`, `gradeSections`, and `groupGradeScore` in `internal/board` to use `Value.Tag` and
      `analyzer.PriceTagGood` (`price_good` / `price_fair` / `price_rip_off` buckets), and update `internal/board`
      tests.
- [x] Replace `ExploreQuery.Grades` / `ExploreResult.GradeCounts` with `PriceTags` / `PriceTagCounts` in
  `internal/board/explorer.go` alongside the explorer chip wiring in `internal/web/research.go`, update
  `BuildRecordGrades` in `internal/replay/record.go` to store `string(report.Value.Tag)` for legs while keeping
  `Parlay.Letter` for slips, and update explorer, research, and replay tests.

### Phase 3: Web pills, styling, Letter removal, and docs

Complexity: medium (touches review view-models, pick-board game cards, Record Book member leg styling, templates,
Tailwind CSS, and living docs)

Risk: low (presentation and copy wiring verified by web handler tests, template copy tests, and compile-time removal of
ValueGrade.Letter)

- [x] Add `.price-good`, `.price-fair`, and `.price-rip-off` styles in `web/tailwind/input.css` (and regenerate
  `web/static/app.css`), add `priceTagClass` in `internal/web/analyzer.go`, migrate `ValuePillView`,
  `leg-review-pills` (phone-safe `whitespace-nowrap`), slate game-card badges (`internal/web/pick.go`), Record Book
  member leg badge styling (`internal/web/record.go`), and `/docs/grading` (`web/templates/analyzer_guide.html`,
  `internal/web/docs.go`), then remove the temporary `ValueGrade.Letter` field and update all `internal/web` tests.
- [x] Docs: amend `ARCHITECTURE.md` (`### Grading and review` diagram, caption, and prose) and `GLOSSARY.md` (redefine
      `## Value grade` as `## Price tag` and update `## Parlay grade` and `## Fair reference` cross-references), and
      update `docs/concepts/analyzer.md` and `docs/reference/analyzer-rules.md` to document the three price tags and
      cutpoints.

## Reviews

- [x] Final review: agy@gemini-4-neon-low
