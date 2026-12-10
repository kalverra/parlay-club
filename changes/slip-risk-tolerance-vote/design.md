# Design: Per-slip group risk-tolerance voting

## Key decisions

- **Approach:** Add a `slip_risk_votes` SQLite table (`0031_slip_risk_votes.sql`) mirroring `leg_votes`, add a
  `slips.Service.SetRiskVote` mutation (open slips only, publishing to `slip:{id}` for live SSE updates), resolve the
  group's active risk posture deterministically (plurality wins; ties break toward **Balanced** if tied, else **Safe**
  over **Longshot**), and use that resolved posture as the default `RiskMode` for `GET /slips/{id}/highlights` and the
  pick board's game highlights while preserving explicit `?risk=` as a local preview override.
- **Touches:** `internal/db` (migration `0031_slip_risk_votes.sql`, `risk_votes.go`, `migrate_test.go`, `RemoveMember`
  cleanup), `internal/slips` (`rules.go` `SetRiskVote` + `ResolveRiskPosture` + tests), `internal/web` (`slips.go` route
  `POST /slips/{id}/risk-vote`, `slipPageData`, `h.highlights` default resolution, `pick.go` `buildPickDetail`),
  `web/templates/partials.html` (compact vote bar in `slip-panel`), and docs (`docs/concepts/slips.md`,
  `docs/concepts/analyzer.md`, `docs/reference/routes.md`, `docs/reference/schema.md`). Grading rules stay unchanged.
- **Done when:** Members on an open slip can vote **Safe**, **Balanced**, or **Longshot** (and change or clear their
  vote), everyone viewing the slip sees the live tally and resolved posture update via SSE, `#slip-highlights` and
  pick-board game highlights default to the resolved posture when `?risk=` is omitted, local `?risk=` toggles still work
  as non-destructive previews, and locked/graded slips freeze the final vote tally read-only.

## Context

The codebase already has clean patterns for both per-member voting and stateless risk-mode highlights:

- **Voting schema & service:** `leg_votes` (`0008_leg_votes.sql`, `internal/db/votes.go`) stores
  `(leg_id, user_id, value, updated_at)` with `PRIMARY KEY (leg_id, user_id)` and `ON DELETE CASCADE`.
  `(*slips.Service).Vote` (`internal/slips/rules.go`) validates membership via `loadSlip`, rejects non-open slips with
  `ErrVotesClosed`, runs in `s.store.Tx`, skips activity logging, and calls `s.notify(slipID)` (`slip:{id}` -> SSE
  `slip-updated`) after commit. `RemoveMember` cleans up a departed member's votes.
- **Migrations:** `internal/db/migrate.go` applies embedded `NNNN_name.sql` files sequentially. Latest migration is
  `0030_eval_snapshots.sql`; `internal/db/migrate_test.go` asserts `latestSchemaVersion` and an exact `tableNames` list.
- **Highlights risk resolution:** `GET /slips/{id}/highlights` (`internal/web/slips.go`) currently calls
  `board.ParseRiskMode(r.URL.Query().Get("risk"))`, defaulting empty values to `board.RiskBalanced`. `buildPickDetail`
  in `internal/web/pick.go` also hardcodes `board.RiskBalanced` on initial render.
- **Live refresh:** `#slip-panel` listens for `slip-updated from:body, board-updated from:body` and swaps `outerHTML`,
  which re-emits `#slip-highlights` (`hx-trigger="load, board-updated from:body"`), automatically refreshing highlights
  whenever a slip mutation publishes `slip:{id}`.

```mermaid
flowchart LR
  Member["Member Vote"] -->|"POST /slips/{id}/legs/{legID}/vote"| Svc["slips.Service.Vote (Tx + Lock Check)"]
  Svc --> DB[("SQLite: leg_votes")]
  Svc -->|"after commit"| Hub["live.Hub (slip:{id})"]
  Hub -->|"SSE slip-updated"| Panel["#slip-panel outerHTML swap"]
```

## Approach

### Schema & store (`internal/db/migrations/0031_slip_risk_votes.sql`, `internal/db/risk_votes.go`)

Add `0031_slip_risk_votes.sql`:

```sql
CREATE TABLE slip_risk_votes (
    slip_id    INTEGER NOT NULL REFERENCES slips(id) ON DELETE CASCADE,
    user_id    INTEGER NOT NULL REFERENCES users(id),
    risk_mode  TEXT NOT NULL CHECK (risk_mode IN ('safe', 'balanced', 'longshot')),
    updated_at TEXT NOT NULL,
    PRIMARY KEY (slip_id, user_id)
);
```

Store methods in `internal/db/risk_votes.go`:

- `SetSlipRiskVote(ctx, slipID, userID int64, mode string) error`
  (`INSERT ... ON CONFLICT (slip_id, user_id) DO UPDATE`)
- `ClearSlipRiskVote(ctx, slipID, userID int64) error` (`DELETE FROM slip_risk_votes WHERE slip_id = ? AND user_id = ?`)
- `DeleteUserRiskVotesForSlip(ctx, slipID, userID int64) error` (called inside `RemoveMember` alongside
  `DeleteUserVotesForSlip`)
- `RiskVotesForSlip(ctx, slipID int64) ([]SlipRiskVote, error)` (returns `UserID`, `RiskMode` for tallying)

Update `latestSchemaVersion = 31` and `tableNames` in `internal/db/migrate_test.go`.

### Service rules & deterministic posture resolution (`internal/slips`)

Add `SetRiskVote(ctx, actorID, slipID int64, mode string) error` on `*slips.Service`:

- Validates `mode` is `""` (clear vote) or one of `"safe"`, `"balanced"`, `"longshot"` (else `ErrInvalidRiskMode`,
  mapped to HTTP 422 in `ruleErrors`).
- Inside `s.store.Tx`: calls `loadSlip(ctx, tx, slipID, actorID)` (enforces slip membership), checks
  `slip.Status == db.SlipOpen` (else `ErrVotesClosed`), compares against the member's existing vote (no-op if
  unchanged), and upserts or deletes the row.
- After commit, if changed, calls `s.notify(slipID)` so all open browsers refresh `#slip-panel` and `#slip-highlights`.

Add a pure helper `ResolveRiskPosture(votes []db.SlipRiskVote) RiskPosture`:

- Counts votes for `safe`, `balanced`, `longshot`.
- If total votes == 0: returns `board.RiskBalanced` with `Voted: false`.
- Otherwise picks the mode with the highest count.
- **Tie-breaker:** if `balanced` is among the tied leaders, return `board.RiskBalanced`; else (a `safe` vs. `longshot`
  tie) return `board.RiskSafe` (err on the side of breaking a slump rather than forcing a longshot).

```mermaid
sequenceDiagram
  participant U as Member Phone
  participant W as POST /slips/{id}/risk-vote
  participant S as slips.Service.SetRiskVote
  participant DB as SQLite (slip_risk_votes)
  participant H as live.Hub (slip:{id})
  U->>W: mode=safe (HTMX -> #slip-panel)
  W->>S: SetRiskVote(actorID, slipID, "safe")
  S->>DB: Tx: verify member + OPEN, upsert vote
  S->>H: Publish("slip:{id}")
  W-->>U: Updated #slip-panel (tally + HighlightsURL)
  H-->>U: SSE slip-updated to other members
```

### Web routes, default risk resolution, and UI (`internal/web`, `web/templates/partials.html`)

- **Route:** `POST /slips/{id}/risk-vote` -> `h.voteSlipRisk` in `internal/web/slips.go`.
  - Reads `risk_mode` from form (tapping the member's already-selected vote clears it, matching `voteLeg` toggle UX, or
    switches to the tapped mode).
  - Calls `h.deps.Slips.SetRiskVote`, maps errors via `h.respondError`, reloads slip, and returns
    `h.renderPanel(w, r, slip)`.
- **Default risk resolution:**
  - In `slipPageData` (`internal/web/slips.go`): load `RiskVotesForSlip(ctx, slip.ID)`, compute
    `posture := slips.ResolveRiskPosture(votes)`, and populate `RiskVoteView` (counts for Safe/Balanced/Longshot,
    viewer's current vote, resolved label, `CanVote: open && isMember`).
  - In `GET /slips/{id}/highlights` (`internal/web/slips.go`): if `strings.TrimSpace(r.URL.Query().Get("risk")) == ""`,
    resolve `riskMode` from `RiskVotesForSlip` via `ResolveRiskPosture`; if `?risk=` is explicitly provided, honor it as
    a local preview override without touching the database.
  - In `buildPickDetail` (`internal/web/pick.go`): pass the slip's resolved posture instead of hardcoded
    `board.RiskBalanced` so game-level highlights also match the group's voted mode by default.
- **Template (`web/templates/partials.html`):**
  - Inside `slip-panel`, render a compact, phone-first **Slip risk vibe** pill bar
    (`Safe (N) · Balanced (N) · Longshot (N)`) above `#slip-highlights` on open slips (and as a read-only summary chip
    on locked/graded slips when votes exist).
  - Each pill posts `risk_mode` to `POST /slips/{{.Slip.ID}}/risk-vote` targeting `#slip-panel` (`hx-swap="outerHTML"`),
    highlighting the viewer's own vote and marking the winning group posture clearly.

## Verification

- **Unit, race, & lint:**
  `go test -race ./internal/db/... ./internal/slips/... ./internal/web/... && golangci-lint run ./...`
- **Migration & DB tests:** Verify `0031_slip_risk_votes.sql` applies cleanly from scratch and on upgrade, enforces the
  `CHECK (risk_mode IN ('safe', 'balanced', 'longshot'))` constraint, cascades on slip delete, and clears votes in
  `RemoveMember`.
- **Service & tie-breaker tests:** Verify `SetRiskVote` rejects non-members (`ErrNotMember`), locked/graded slips
  (`ErrVotesClosed`), and invalid modes (`ErrInvalidRiskMode`); verify `ResolveRiskPosture` handles 0 votes
  (`Balanced`), clear majorities, `Safe`+`Balanced` tie (`Balanced`), `Balanced`+`Longshot` tie (`Balanced`), and
  `Safe`+`Longshot` tie (`Safe`); verify `s.notify(slipID)` fires only when the vote actually changes.
- **HTTP & HTMX tests:** Verify `POST /slips/{id}/risk-vote` updates `#slip-panel` and toggles off on repeat click;
  verify `GET /slips/{id}/highlights` with no `?risk=` uses the voted posture (`Safe`) while `?risk=longshot` overrides
  locally; verify `buildPickDetail` inherits the voted posture.

## Risks

- **SSE refresh resetting a viewer's local preview override:** When another member changes a risk vote, `slip-updated`
  swaps `#slip-panel`, which reloads `#slip-highlights` using the new group default. This is desirable for syncing the
  group's decision, and the viewer can re-tap their local preview toggle in one tap if desired.
- **Schema test drift:** `internal/db/migrate_test.go` hardcodes `latestSchemaVersion` and `tableNames`. Explicitly
  bundled into Phase 1 so the migration cannot land without updating the schema test.

## TODO

### Phase 1: Add `slip_risk_votes` table and `slips.Service` voting rules

Complexity: medium (coordinates SQLite migration, store CRUD, `RemoveMember` cleanup, transactional slip-membership/open
checks, deterministic tie-breaking, and SSE publish)

Risk: medium (adds a new SQLite table and migration touching persistent state, verified by migration and service unit
tests)

- [x] Add `internal/db/migrations/0031_slip_risk_votes.sql`, CRUD queries in `internal/db/risk_votes.go`, and
      `latestSchemaVersion`/`tableNames` updates in `internal/db/migrate_test.go` with DB tests for constraints,
      cascades, and `DeleteUserRiskVotesForSlip`.
- [x] Add `ErrInvalidRiskMode`, `SetRiskVote`, `ResolveRiskPosture`, and `RemoveMember` vote cleanup in
  `internal/slips/`, with unit tests covering membership checks, lock enforcement, tie-breaking, and `slip:{id}`
  notifications.

### Phase 2: Wire risk-vote UI and highlights defaulting into web handlers

Complexity: medium (connects `POST /slips/{id}/risk-vote`, `slipPageData`, `GET /slips/{id}/highlights` fallback vs.
local override, `buildPickDetail`, and phone-first HTMX pill bar)

Risk: medium (interactive voting UI and SSE/HTMX swap paths have partial automated coverage, verified via handler and
template tests)

- [x] Add `POST /slips/{id}/risk-vote` (`h.voteSlipRisk`), `RiskVoteView` in `slipPageData`, default posture resolution
      in `h.highlights` (preserving explicit `?risk=` overrides) and `buildPickDetail` in `internal/web/pick.go`, render
      the phone-first vote bar in `web/templates/partials.html`, add handler tests in `internal/web/slips_test.go` and
      `internal/web/pick_test.go`, and update `docs/concepts/slips.md`, `docs/concepts/analyzer.md`,
      `docs/reference/routes.md`, and `docs/reference/schema.md`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
