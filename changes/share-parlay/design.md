# Design: Share parlay link and screenshot

## Context

Slips live in `internal/web/slips.go` and `web/templates/partials.html`, mounted behind `auth.RequireUser`,
`groups.Scope`, and `kickOnPage(kick)` in `cmd/server/main.go` (`newMux`). Public routes such as `/static/{path...}` and
`/screenshots/{file}` sit directly on the outer `mux` in `newMux`, bypassing session auth, group scoping, and page-load
refresh kicks.

`internal/web/slips.go` (`slipPage`) already branches the slip UI into distinct modes:

- **Live** (`liveMode := next.Step == slips.StepLive`): renders the `LIVE` header, live progress bar, before/now
  **Hit chance** delta, and `LiveGames` leg progress.
- **Settled** (`slip.Status == db.SlipGraded`): renders the settled status badge (`WON`, `LOST`, `PUSH`, `VOID`),
  **Process vs. Outcome** stamp/summary, member legs with final outcomes, and the slip review.
- **Pre-live** (`OPEN` or `LOCKED` before kickoff): renders member legs with **Hit chance** and **Price tag** pills,
  plus **Parlay grade**, **Sweat pacing**, and **Construction linter** banners.

`web/static/app.js` already lazy-loads `web/static/html2canvas-pro.min.js` via `loadHtml2Canvas()` and uses
`navigator.share` with clipboard fallbacks for nudges.

```mermaid
flowchart TD
  REQ["HTTP Request"] --> OUTER["newMux (CSRF)"]
  OUTER -->|"/screenshots/{file}, /static/..."| PUB["Public handlers (no auth, no kick)"]
  OUTER -->|"/"| AUTH["RequireUser -> Scope -> kickOnPage(kick)"]
  AUTH --> SLIPS["slipHandlers (GET /slips/{id})"]
```

## Approach

### 1. Stable per-slip capability token

Add a nullable `share_token TEXT` column to `slips` (migration `0027_slip_share_token.sql`) with a unique partial index
`ON slips(share_token) WHERE share_token IS NOT NULL`. Reuse the 16-byte `crypto/rand` hex format (32 chars) from
`internal/db/bugs.go`.

- `Store.EnsureSlipShareToken(ctx, slipID)` generates a token if `share_token IS NULL` using an atomic
  `UPDATE slips SET share_token = ? WHERE id = ? AND share_token IS NULL` and returns the stored token, so concurrent
  requests never overwrite an existing **perma-link**.
- `Store.SlipByShareToken(ctx, token)` looks up the slip by `share_token`, returning `ErrNotFound` for empty or unknown
  tokens.
- `slipPage` calls `EnsureSlipShareToken` when rendering a slip so `SlipView.ShareURL` (`/s/{token}`) is ready on the
  page without an extra round trip when the user taps **Share**.

### 2. Public read-only share route (`GET /s/{token}`)

Mount `GET /s/{token}` via `web.NewShareHandler(deps)` directly on `newMux` in `cmd/server/main.go`, outside
`RequireUser`, `Scope`, and `kickOnPage(kick)`.

```mermaid
sequenceDiagram
  participant O as Outsider Browser
  participant M as newMux (Public)
  participant H as ShareHandler
  participant DB as SQLite (cached)
  O->>M: GET /s/{token}
  M->>H: Bypass RequireUser, Scope, kickOnPage
  H->>DB: SlipByShareToken(token)
  alt Unknown token
    H-->>O: 404 Not Found
  else Valid token
    H->>DB: Load slip, members, legs, cached games & signals
    alt next.Step == StepLive
      H-->>O: Public Live View (no Refresh, no SSE, no wagers)
    else slip.Status == SlipGraded
      H-->>O: Public Settled View (result, Process vs. Outcome, legs)
    else Pre-live (OPEN or pre-kickoff LOCKED)
      H-->>O: Public Read-Only Card (legs, pills, Parlay grade)
    end
  end
```

Key boundaries for `GET /s/{token}`:

- **Live vs. Settled vs. Pre-live:** Reuses the same `slips.NextStep` and `slipPage` view-model builders (`user` absent,
  `hasUser = false`) so the public page shows the **Live** view while games are in progress and the **Settled** view
  once `slip.Status == db.SlipGraded`.
- **Privacy and read-only guarantees:** `Page` leaves `User`, `Groups`, and `WeekLabel` empty (hiding the top switcher
  and bottom nav), omits `LiveURL` (no SSE stream), omits `Export`, `Wager`, `Activity`, `Highlights`, `Siblings`,
  nudges, and all edit/vote/reopen forms.
- **No metered refreshes:** Sitting outside `kickOnPage` and never calling `deps.Refresh` ensures public traffic cannot
  spend Odds API or Parlay API credits.
- **Cache headers:** Send `Cache-Control: no-store` on `GET /s/{token}` so reloading during a live game always shows the
  latest cached score.

### 3. Share button, share sheet, and client-side card screenshot

Add a **Share** button in both the normal and Live slip headers (`web/templates/partials.html`), opening a lightweight
`<dialog>` share sheet with:

- **Share / Copy link** — copies or shares the absolute `/s/{token}` perma-link.
- **Share / Download screenshot** — captures a dedicated `#slip-share-card` element (rendered cleanly off-screen or in a
  preview container inside the sheet) using `loadHtml2Canvas()` at 2x scale into a PNG `Blob`/`File`.

```mermaid
flowchart LR
  BTN["Tap Share"] --> SHEET["Share Sheet (<dialog>)"]
  SHEET -->|"Copy / Share Link"| LINK["navigator.share({ url }) or clipboard"]
  SHEET -->|"Share / Save Card"| H2C["loadHtml2Canvas() on #slip-share-card"]
  H2C -->|"navigator.canShare({ files })"| NATIVE["Native Share Sheet (PNG + URL)"]
  H2C -->|"Desktop / unsupported"| DL["Download PNG (<a download>)"]
```

`#slip-share-card` uses the same Live, Settled, or Pre-live view model as the public page, styled with the active
`data-theme` tokens and a compact `Sunday Parlay Club` footer, with zero interactive controls.

## Verification

- **Automated tests:** `go test ./...`, `go test -short -race ./...`, `golangci-lint run ./...`, and
  `good-vibes docs lint`.
- **DB tests (`internal/db`):** `EnsureSlipShareToken` is idempotent under concurrent calls, generates 32-char hex
  tokens, and `SlipByShareToken` returns the matching slip or `ErrNotFound`.
- **Web & server integration tests (`internal/web`, `cmd/server`):**
  - `GET /s/{token}` returns 200 without cookies, never redirects to `/login`, and returns 404 for unknown tokens.
  - `GET /s/{token}` renders the Live view when `liveMode` is true, the Settled view (with result badge and
    **Process vs. Outcome**) when `slip.Status == db.SlipGraded`, and the pre-live read-only card when `OPEN`.
  - Response HTML for `GET /s/{token}` contains no wager inputs, edit/delete/finalize/reopen forms, `data-live-url`,
    bottom nav, or group switcher, and triggers zero `kick` calls.
  - Authenticated `GET /slips/{id}` renders the **Share** button, `ShareURL`, and `#slip-share-card` in Live, Settled,
    and Open states.
- **Manual browser check:** Verify **Share** -> **Share screenshot** on mobile Safari/Chrome (native share sheet with
  PNG) and desktop browser (PNG download and link copy).

## Risks

- **Accidental data leak on public route:** If a shared template partial leaks an HTMX edit form, wager input, or
  sibling slip link, outsiders would see broken controls or private group metadata. Mitigate by using a dedicated
  `share.html` / `slip-share-view` template without `slip-wager`, `slip-export`, or mutation forms, and asserting their
  absence in `internal/web` tests.
- **Cross-browser `html2canvas-pro` and `navigator.share({ files })` quirks:** Some browsers block `navigator.share`
  after an `await` (user-activation expiry) or render external avatar URLs on a tainted canvas. Mitigate by
  pre-rendering or using `useCORS: true` and initials fallback on the share card, and falling back cleanly to PNG
  download and link copy.

## TODO

### Phase 1: Public share token, read-only route, and Live/Settled public views

Complexity: medium (Spans SQLite migration, idempotent token persistence, `cmd/server` auth-boundary wiring, and
`internal/web` public view rendering across Live, Settled, and pre-live states.)

Risk: medium (Exposes an unauthenticated route outside `RequireUser` and `Scope` that must not leak private group data
or trigger metered refreshes.)

- [x] Add `share_token` column and unique partial index to `slips` in
  `internal/db/migrations/0027_slip_share_token.sql`, implement `EnsureSlipShareToken` and `SlipByShareToken` in
  `internal/db`, and add unit tests for idempotency and lookup.
- [x] Add `web.NewShareHandler(deps)` for `GET /s/{token}` on `newMux` outside `RequireUser`, `Scope`, and `kickOnPage`,
  rendering the **Live**, **Settled**, or open slip card with `internal/web` and `cmd/server` tests.

### Phase 2: Share button, sheet, and client-side card screenshot

Complexity: medium (Coordinates slip header UI, a themed `#slip-share-card` partial, `html2canvas-pro` capture, and Web
Share API fallbacks.)

Risk: medium (Client-side DOM-to-canvas rendering and `navigator.share({ files })` vary across browsers and are only
partially exercised by Go template tests.)

- [x] Add the **Share** button to normal and Live slip headers, the share `<dialog>` sheet, and `#slip-share-card` in
  `web/templates`, wired with `SlipView.ShareURL` from `EnsureSlipShareToken`, with `internal/web` tests for Live,
  Settled, and Open states.
- [x] Wire `web/static/app.js` to capture `#slip-share-card` as a PNG via `loadHtml2Canvas()` and share the image or
  perma-link via `navigator.share` with PNG download and clipboard fallbacks, plus static asset reference tests.
- [x] Docs: update `docs/concepts/slips.md`, `docs/concepts/access.md`, `docs/reference/routes.md`, and
  `docs/reference/schema.md` for the Share button, `GET /s/{token}` Live/Settled view, and `slips.share_token`, then
  run `good-vibes docs lint`.

## Reviews

- [x] Final review: agy@gemini-4-neon-medium
