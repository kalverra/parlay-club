---
slug: live-screen-ux
run: 20261229-161345-live-screen-ux
outcome: done
generated: 2026-12-29T16:35:57Z
---

# Run summary: live-screen-ux

## Outcome

- Status: done
- Branch: live-screen-ux
- Close-out: written
- Close: pending
- Final verdict: agy@gemini-4-neon-medium approved (issues: 0)
- Final verdict: docs:agy@gemini-4-neon-medium approved (issues: 0)

## Totals

- Tasks: 5 of 5
- Phases: 3
- Checkpoints: 6
- Duration: 20m14s
- Cost: $—
- Fresh input tokens: 1112845
- Cache read tokens: 14560857
- Cache write tokens: 0
- Output tokens: 162196

| Model | Tokens | Cost |
| --- | ---: | ---: |
| gemini-helium-medium | 11434939 | $— |
| gemini-4-neon-medium | 4400959 | $— |

## Where the time went

| Bucket | Time | Share |
| --- | ---: | ---: |
| Worker (split unknown) | 13m39s | 67% |
| Gate checks | 1m56s | 10% |
| Review | 2m56s | 15% |
| Other | 1m43s | 8% |

## Phases

### Phase 1: Parse and store ESPN player jersey numbers

Tasks:

- [x] Decode `jersey` in `internal/ingest/espn/roster.go`, add migration `0047_roster_jersey.sql` (next sequence) for `roster_players.jersey`, update `internal/db/players.go` and `internal/refresh/` roster sync to persist it, and add ingest/store tests; update `docs/reference/schema.md` and `docs/reference/data-sources.md`.
- [x] Expose `PlayerJersey` in `internal/web` leg media and render `#NN` beneath player portraits/names on `/live`, slip hubs, and player research (`web/templates/partials.html`), with template tests verifying display when present and clean omission when empty.

Phase totals: 2 checkpoints, 4m59s, $—, 2526105 input / 40631 output / 2308270 cache read / 0 cache write tokens

Checkpoints: task-1, task-2 Review fixes: 0 Integration checks: 0

#### Done

### Task 1: Decode `jersey` in `internal/ingest/espn/roster.go`, add migration…

- Added `Jersey string` to `espn.RosterPlayer` and decoded `jersey` in `internal/ingest/espn/roster.go` via `normalizeJersey` (trimmed, digits only, max 4 characters).
- Added migration `internal/db/migrations/0047_roster_jersey.sql` adding `jersey TEXT NOT NULL DEFAULT ''` to `roster_players`, and bumped expected schema version to `47` in `internal/db/migrate_test.go` and `internal/db/migrate_internal_test.go`.
- Updated `db.RosterPlayer`, `rosterColumns`, `UpsertRosterPlayers`, and `scanRosterPlayer` in `internal/db/players.go`, and mapped `Jersey: p.Jersey` in `internal/refresh/research.go`.
- Added tests in `internal/ingest/espn/roster_test.go` (fixture values plus normalization edge cases), `internal/db/players_test.go` (insert, read, batch, team lookup, and update round-trips), and `internal/refresh/research_test.go` (roster sync persistence).
- Updated `docs/reference/schema.md` and `docs/reference/data-sources.md` for migration `0047_roster_jersey.sql` and `RosterPlayer.Jersey`.

### Task 2: Expose `PlayerJersey` in `internal/web` leg media and render `#NN` beneath player…

- Added `Jersey string` to `research.PlayerReport` (`internal/research/player.go`) and `web.PlayerResearchView` (`internal/web/research.go`).
- Added `PlayerJersey string` to `web.LegView` and populated it in `applyLegMedia` (`internal/web/slips.go`) from `db.RosterPlayer.Jersey` even when a headshot URL is absent.
- Updated `player-portrait` in `web/templates/media.html` to render a compact `#NN` badge (`data-player-jersey`) beneath portraits when `Jersey` is non-empty while keeping `data-media` on the image/fallback wrapper so `app.js` fallback logic continues to work unchanged.
- Passed `Jersey` across `/live`, slip hubs, versus board, share views, and player research in `web/templates/partials.html`, including a `#NN` tag beneath the team-logo fallback when a player leg has no headshot URL.
- Added jersey display and empty-omission assertions in `internal/web/research_test.go`, `internal/web/slips_test.go`, and `TestLivePageRendersPlayerJersey` in `internal/web/live_test.go`.

### Phase 2: Collapsible live slips, sorting, filter strip, and WON-leg dimming

Tasks:

- [x] Update `internal/web/live.go` and `web/templates/partials.html` to sort live slips (alive first, busted/settled last), wrap each slip in a collapsible `<details>` with summary header (auto-collapsing busted/settled slips), add the top alive/busted summary strip + `Alive only` toggle, dim `WON` legs inside active slips, and register new `data-track` names in `internal/web/engagement.go`, with handler tests in `internal/web/live_test.go`.
- [x] Update `web/static/app.js` to preserve manual slip expand/collapse overrides, `Alive only` filter state, and open leg research panels across `#live-panel` HTMX swaps, with static/JS behavior tests.

Phase totals: 2 checkpoints, 5m31s, $—, 3521031 input / 57231 output / 3295322 cache read / 0 cache write tokens

Checkpoints: task-3, task-4 Review fixes: 0 Integration checks: 0

#### Done

### Task 3: Update `internal/web/live.go` and `web/templates/partials.html` to sort live slips…

The worker wrote no notes.

### Task 4: Update `web/static/app.js` to preserve manual slip expand/collapse overrides…

- Added per-slip manual expand/collapse override tracking (`liveSlipOpenOverrides`) in `web/static/app.js`, recording only clicks on `details[data-live-slip-card] > summary` (ignoring clicks inside links such as `Open slip`) so newly busted slips the user never opened still auto-collapse.
- Added `Alive only` filter state (`liveFilterAlive`) backed by `sessionStorage` key `pc_live_filter_alive`, toggling `aria-pressed`, active pill classes, and `card.hidden` for non-alive/non-upcoming slip cards on click, initial load, and `#live-panel` swaps.
- Added `snapshotLivePanelState` / `restoreLivePanelState` wired into `htmx:beforeSwap` and `htmx:afterSwap` to restore manual slip overrides, the `Alive only` filter, and open `details[data-live-leg-research]` elements across `#live-panel` HTMX/SSE swaps.
- Added `TestAppJSPreservesLivePanelStateAcrossSwaps` in `internal/web/static_test.go` covering the live panel persistence hooks and swap handler wiring.

### Phase 3: Live-safe per-leg research toggle on `/live`

Tasks:

- [x] Add `GET /research/legs/{id}/preview` in `internal/web/research.go` (guarded by group membership and `slips.LegVisible`, registered in `nonScreenRoutes` in `internal/web/engagement_test.go`) rendering a compact live-safe player or team preview partial, wire the lazy `"Research ▾"` `<details>` toggle onto live leg rows in `web/templates/partials.html`, add handler and Versus privacy tests, and update `docs/reference/routes.md` and `docs/concepts/slips.md`.

Phase totals: 2 checkpoints, 9m13s, $—, 9492971 input / 60451 output / 8857698 cache read / 0 cache write tokens

Checkpoints: task-5, final Review fixes: 0 Integration checks: 0

#### Done

### Task 5: Add `GET /research/legs/{id}/preview` in `internal/web/research.go` (guarded by group…

- Added `research.Service.LoadTeamContext` in `internal/research/bet.go` to load cached game EPA, weather, and injuries without requiring pre-kickoff odds rows.
- Added `GET /research/legs/{id}/preview` in `internal/web/research.go` guarded by group membership and `slips.LegVisible` via `resolveVisibleLeg`, returning 404 for missing, malformed, foreign-group, or hidden pre-reveal Versus legs.
- Registered `research-leg-preview` in `internal/web/render.go`, `live-leg-research` in `internal/web/engagement.go`, and `/research/legs/{id}/preview` in `nonScreenRoutes` (`internal/web/engagement_test.go`) and `nonPageGETRoutes` (`cmd/server/navigation_test.go`).
- Added `LegView.LiveResearchURL` in `internal/web/slips.go`, defined `research-leg-preview` and `live-leg-research-disclosure` in `web/templates/partials.html`, and wired the lazy `Research ▾` `<details>` toggle onto `/live` and single-slip live leg rows (omitted on `OTHER`/unlinked legs and share views).
- Added post-kickoff handler tests in `internal/web/live_test.go`, Versus privacy coverage in `internal/web/versus_leg_privacy_test.go` and `internal/web/versus_route_walk_test.go`, and updated `docs/reference/routes.md` and `docs/concepts/slips.md`.

## Final gate

- Rounds used: 1; verify failures: 0
- Final verify: passed
- Open issues: none

## Ship

- Sync: none
- Recipe: ask
