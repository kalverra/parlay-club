---
slug: pick-em-mode
run: 20261220-132939-pick-em-mode
outcome: done
generated: 2026-12-20T13:57:40Z
---

# Run summary: pick-em-mode

## Outcome

- Status: done
- Branch: pick-em-mode
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 7 of 7
- Phases: 4
- Checkpoints: 2
- Duration: 9m6s
- Cost: $—
- Fresh input tokens: 620134
- Cache read tokens: 7840588
- Cache write tokens: 0
- Output tokens: 44054

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-4-neon-medium | 6866817 | $— |
| gemini-helium-medium | 1637959 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 2m35s | 28% |
| Gate checks | 11s | 2% |
| Review | 4m11s | 46% |
| Other | 2m8s | 24% |

## Phases

### Phase 1: Pick-Em storage, rules, and auto-grading

Tasks:

- [x] Add migration `internal/db/migrations/0039_pickem.sql` (`pickem_picks` table and indexes) and `internal/db/pickem.go` store methods (`UpsertPickEmPick`, `DeletePickEmPick`, `PickEmPicksForGroupWeek`, `PickEmPicksForGroupSeason`, `PickEmSeasonsForGroup`, `PendingPickEmOnFinalGames`, `GradePickEmPicks`) with store tests. Update `docs/reference/schema.md`.
- [x] Create `internal/pickem` with pure kickoff-lock checks (`CanEdit`, `ErrPickLocked`) and straight-up grading (`GradePick`), and extend `internal/refresh/grade.go` (`gradeSource` / `syncGrade`) to auto-grade pending `pickem_picks` on `FINAL` games with zero external API calls, covered by unit and refresh tests.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Add migration `internal/db/migrations/0039_pickem.sql` (`pickem_picks` table and…

- Added migration `internal/db/migrations/0040_pickem.sql` creating `pickem_picks` with `UNIQUE (group_id, game_id, user_id)`, `CHECK (result IN ('PENDING', 'WON', 'LOST', 'PUSH'))`, `ON DELETE CASCADE` on `group_id`, and indexes `idx_pickem_picks_group_week` and `idx_pickem_picks_group_result`.
- Added `internal/db/pickem.go` implementing `UpsertPickEmPick`, `DeletePickEmPick`, `PickEmPicksForGroupWeek`, `PickEmPicksForGroupSeason`, `PickEmSeasonsForGroup`, `PendingPickEmOnFinalGames`, and `GradePickEmPicks`.
- Added `internal/db/pickem_test.go` covering upsert/switch/delete, group and user isolation, season queries, pending final games, transactional grading, invalid result rejection, and group cascade delete.
- Updated `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go` for schema version 40 and `pickem_picks`, and updated `docs/reference/schema.md` (bumping `budget.max_lines` from 640 to 660).

### Task 2: Create `internal/pickem` with pure kickoff-lock checks (`CanEdit`, `ErrPickLocked`) and…

- Added `internal/pickem/pickem.go` with `ErrPickLocked`, `CanEdit(game db.Game, now time.Time) bool`, and `GradePick(pickedTeam string, game db.Game) parlay.Result` using pure, deterministic logic.
- Added table-driven unit tests in `internal/pickem/pickem_test.go` covering scheduled/live/final lock boundaries and win/loss/push/pending grading cases.
- Extended `internal/refresh/grade.go` (`gradeSource.due` and `syncGrade`) to split leg grading (`syncGradeLegs`) and Pick-Em grading (`syncGradePickEm`), auto-grading pending `pickem_picks` on `FINAL` games with zero external HTTP calls and even when `s.slips` is `nil`.
- Added `TestGradeSourcePickEmAutoGradeZeroAPI` in `internal/refresh/grade_test.go` verifying `WON`/`LOST`/`PUSH` grading on `FINAL` games, `PENDING` preservation on `LIVE`/`SCHEDULED` games, zero box-score calls, and idempotent re-runs.

### Phase 2: Phone-first Pick-Em slate and instant picking

Tasks:

- [x] Add `TabPickEm` (`Pick-Em`, `/pickem`) to `internal/web/page.go` and implement `internal/web/pickem.go` + `web/templates/pickem.html` for `GET /pickem`, `PUT /pickem/picks`, and `DELETE /pickem/picks/{gameID}` with inline cached game lines, weather badges, one-tap Away/Home selection, per-game kickoff lock, post-kickoff group pick reveals, and zero odds API calls, with handler tests.
- [x] Add a compact Pick-Em summary card to `/groups/{id}/week` (`internal/web/home.go`, `web/templates/week.html`) linking to `/pickem`, with overview handler tests. Add `Pick-Em` to `GLOSSARY.md` and document the flow in `docs/concepts/pick-em.md` and `docs/reference/routes.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Add `TabPickEm` (`Pick-Em`, `/pickem`) to `internal/web/page.go` and implement…

- Added `TabPickEm` (`Pick-Em`, `/pickem`) to `navTabs` in `internal/web/page.go`, registered `pickem` and `pickem-card-swap` in `internal/web/render.go`, and mounted `pickEmHandlers` in `internal/web/routes.go`.
- Implemented `internal/web/pickem.go` with `GET /pickem`, `PUT /pickem/picks`, and `DELETE /pickem/picks/{gameID}` reading cached `games` and `odds` only (zero calls to `Refresher`), enforcing group membership and `deps.now()` kickoff locks (`409 Conflict` via `pickem.CanEdit`), and returning single-card HTMX swaps plus an OOB `#pickem-progress` update (or `303 See Other` redirects for non-HTMX requests).
- Created phone-first `web/templates/pickem.html` with week switcher chips, progress bar, compact cached spread/total/moneyline display, weather badges via `gameWeatherSummary`, one-tap Away/Home selection/clear buttons, neutral pre-kickoff pick counts, and post-kickoff group pick reveals.
- Updated `internal/web/page_test.go`, `internal/web/layout_test.go`, and `internal/web/render_test.go` for the 5 bottom-bar tabs and `pickem.html` template, and added `internal/web/pickem_test.go` covering cached lines/weather, pre/post-kickoff privacy, HTMX and redirect mutations, kickoff lock (`409`), invalid team (`422`), group isolation (`403`), empty/no-group/404 states, and zero `Refresher` calls.

### Task 4: Add a compact Pick-Em summary card to `/groups/{id}/week` (`internal/web/home.go`…

- Added `PickEmOverviewCard` and `buildPickEmOverviewCard` to `internal/web/home.go` and wired `PickEmPicksForGroupWeek` into `groupWeek` when the active week has games.
- Rendered the compact `data-pickem-summary` card in `web/templates/week.html` linking directly to `/pickem?week={id}`, showing `"Make your Week N picks"` at 0 picks or `"X of Y picked"` with `"Finish picks"` / `"View picks"` actions.
- Added `TestGroupWeekShowsPickEmSummaryCard` in `internal/web/home_test.go` covering empty-slate omission, viewer-only counting, prompt state, partial count, and complete count.
- Added the `Pick-Em` term to `GLOSSARY.md`, created `docs/concepts/pick-em.md`, and updated `docs/reference/routes.md` with the Pick-Em routes, bottom-bar destination, and overview card note.

### Phase 3: Pick-Em season tracking in the Record Book

Tasks:

- [x] Implement pure `pickem.BuildRecord` in `internal/pickem` computing group totals, member leaderboard (`Wins`, `Losses`, `Pushes`, `WinPct`, streaks, weeks played), weekly breakdowns, and per-member pick history, with table-driven unit tests.
- [x] Add a **Parlays | Pick-Em** toggle (`?mode=pickem`) to `GET /record` and `GET /record/members/{id}` (`internal/web/record.go`, `web/templates/record.html`, `web/templates/record_member.html`) and link to it from `/pickem`, with handler tests verifying parlay Record Book isolation. Update `docs/concepts/record-book.md`.

Phase totals: 0 checkpoints, 0s, $—, 0 input / 0 output / 0 cache read / 0 cache write tokens

Checkpoints: None. Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Implement pure `pickem.BuildRecord` in `internal/pickem` computing group totals, member…

- Added pure `internal/pickem/record.go` with `MinDecidedPicks = 6`, `WeekLabel`, and `BuildRecord(season, picks, games, members)` computing group totals, member leaderboard (`Wins`, `Losses`, `Pushes`, `Decided`, `WinPct`, `WeeksPlayed`, `CurrentWinStreak`, `CurrentLossStreak`, `CurrentStreak`, `LongestWin`, `LongestLoss`), weekly breakdowns (`WeeklyRows` newest week first with tied `TopPickers`), and per-member pick history (`MemberHistory` newest week first, picks ordered by game kickoff).
- Filtered out non-graded picks (`PENDING` or invalid results) and picks from other seasons when `season > 0`; fell back to `"Member <id>"` for users missing from `members`.
- Added table-driven and edge-case unit tests in `internal/pickem/record_test.go` covering week labels, empty/filtered inputs, qualification threshold, streak resets on push, out-of-order chronological sorting, weekly top-picker ties and 0-win weeks, and member pick history.

### Task 6: Add a **Parlays | Pick-Em** toggle (`?mode=pickem`) to `GET /record` and…

- Added `?mode=pickem` support to `GET /record` and `GET /record/members/{id}` in `internal/web/record.go`, backed by `pickem.BuildRecord`, `Store.PickEmSeasonsForGroup`, `Store.PickEmPicksForGroupSeason`, `Store.GamesByIDs`, `Store.Members`, and fallback `Store.UserByID` for former members.
- Added the **Parlays | Pick-Em** segmented mode toggle (`data-record-mode-toggle`) and mode-preserving season selector to `web/templates/record.html` and `web/templates/record_member.html`, with phone-first cards, desktop tables, weekly breakdown rows, and member Pick-Em pick history with logos, scores, and result pills.
- Added a **Standings** link from `/pickem` to `/record?mode=pickem` in `web/templates/pickem.html`.
- Added handler tests in `internal/web/record_test.go` covering empty state, invalid season 400, Pick-Em standings/weekly breakdown, parlay Record Book isolation, zero metered odds calls, member pick history, and non-member 404, plus a link check in `internal/web/pickem_test.go`.
- Updated `docs/concepts/record-book.md` to document Pick-Em mode and its isolation from parlay stats.

### Phase 4: Optional betting hand-off to parlay slips

Tasks:

- [x] Add the opt-in **"Build parlay slip"** dialog on `/pickem` and `POST /pickem/to-slip` in `internal/web/pickem.go` to create an `OPEN` one-off custom slip with `ML` legs for 1–5 selected upcoming Pick-Em picks priced from cached odds (defaulting to `-110` when unpriced) and redirect to `/slips/{id}`, with handler tests for valid creation, duplicate naming, kicked-off game rejection, and invalid counts. Update `docs/concepts/pick-em.md` and `docs/reference/routes.md`.

Phase totals: 2 checkpoints, 8m36s, $—, 8317267 input / 40351 output / 7732277 cache read / 0 cache write tokens

Checkpoints: sync, final Review fixes: 0 Integration checks: 0

#### Done

### Task 7: Add the opt-in **"Build parlay slip"** dialog on `/pickem` and `POST /pickem/to-slip`…

- Added `POST /pickem/to-slip` in `internal/web/pickem.go` (`toSlip`) to validate 1–5 upcoming unlocked Pick-Em picks, reuse `nextSlipName` for `"Week N Pick-Em"` (`#2`, `#3`, ...), create an `OPEN` `SlateScopeCustom` slip via `CreateSlipWithGames`, add one `ML` leg per pick via `Slips.AddLegs` priced from cached odds (home book, then FanDuel, DraftKings, any cached ML price, or `-110` fallback), sync reminders best-effort, and redirect via `HX-Redirect` or `303 See Other` to `/slips/{id}`.
- Added the `pickem-to-slip` partial and `<dialog id="pickem-to-slip-dialog">` in `web/templates/pickem.html` (pre-selecting up to 5 upcoming picks) with OOB updates inside `pickem-card-swap` so the button and list stay current after HTMX picks and clears.
- Wired `[data-open-pickem-slip]`, `[data-close-pickem-slip]`, and backdrop click handling in `web/static/app.js`.
- Added handler tests `TestPickEmToSlipCreatesCustomSlipWithMLLegsAndDuplicateName` and `TestPickEmToSlipRejectsInvalidCountsAndLockedGames` in `internal/web/pickem_test.go`.
- Updated `docs/concepts/pick-em.md` and `docs/reference/routes.md` to document the opt-in slip hand-off and `POST /pickem/to-slip`.

## Final gate

- Rounds used: 1; verify failures: 1
- Final verify: passed
- Open issues: none

## Ship

- Sync: main ed4e4af → 3205786; resolved changes/pick-em-mode/design.md, changes/pick-em-mode/proposal.md; folded 7 checkpoint(s)
- Recipe: ask
