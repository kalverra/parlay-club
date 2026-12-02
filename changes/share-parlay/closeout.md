# Close-out

## Overview

```mermaid
flowchart LR
  MEMBER["Group member"] --> HUB["Slip Hub (auth + group)"]
  HUB -->|"Share button"| SHEET["Share Sheet (link + PNG capture)"]
  HUB -.->|"refresh on slip-updated"| CARD["Share Card Fragment"]
  SHEET -->|"capability URL"| PUBLIC["Public Slip View /s/{token} (read-only, no auth)"]
  PUBLIC -->|"cached state, no kick or SSE"| DB[("SQLite")]
  OUTSIDER["Outsider"] -->|"opens link or views PNG"| PUBLIC
```

## Consequences

- **Easier:** Members can share any Open, Live, or Settled parlay outside the group in one tap as a capability link or a clean PNG card, without leaking personal wagers or edit controls.
- **Easier:** Outsiders get a single read-only view that adapts to Pre-live, Live, and Settled states without needing a group account or invite.
- **Harder:** Every new public route and shared template partial must be checked to ensure it never calls metered APIs, opens an SSE stream, or leaks group-only actions or duplicate DOM IDs when embedded in the share card.
- **Revisit:** If groups later need to revoke a leaked link, add a token-rotation action on the share sheet; right now a slip's `share_token` is permanent once generated.
- **Revisit:** If external avatar URLs fail CORS checks during `html2canvas-pro` capture on some browsers, proxy or inline avatars on the share card.

## Alternatives considered

- **Public numeric slip IDs or a group-wide sharing toggle:** Rejected because sequential IDs expose other groups' slips to enumeration, and a group toggle adds a permissions model instead of letting members share one slip at a time.
- **Server-side headless browser rendering or external image storage:** Rejected to avoid extra memory, CPU, and storage dependencies on the single Cloud Run instance when client-side capture via `html2canvas-pro` reuses the app's own layout and themes.
- **Live SSE streaming on `/s/{token}`:** Rejected because open SSE connections from unauthenticated viewers would keep the Cloud Run instance billed; public viewers reload (`Cache-Control: no-store`) for updated cached scores instead.

## Implementation notes

- **Error sentinel mismatch:** The design called for returning `ErrNotFound` from `EnsureSlipShareToken` and `SlipByShareToken`, which does not exist in the DB package; both wrap `ErrSlipNotFound` to match the rest of the slip store.
- **Unauthenticated live-mode detection:** `slips.NextStep` returns `StepJoin` when `viewerID == 0`, which initially kept unauthenticated locked slips out of `liveMode`. The slip page builder now evaluates `NextStep` against the first slip member when no user is present and the slip is locked.
- **Shared partial DOM collisions:** Reusing the share partial inside `#slip-share-card` on authenticated slip pages risked duplicate `slip-leg-*` IDs and live-panel attributes, so those attributes were kept on the standalone public page template rather than the shared partial.
- **Freshness and browser limits:** Public `/s/{token}` views never stream live updates or trigger metered odds syncs, so scores only update when an authenticated session or scheduled pre-fill refreshes them and the viewer reloads. Client-side PNG sharing via `navigator.share({ files })` depends on browser support and falls back to PNG download or clipboard copy.

## Follow-ups

- **Manual cross-browser share check:** Verify **Share** -> **Share screenshot** on mobile Safari/Chrome (native share sheet with PNG) and desktop browsers (PNG download and link copy), since automated tests only cover server HTML and static JS references.
- **Per-slip share token revocation:** Propose a **Reset link** action in the share sheet that rotates `slips.share_token` if a capability URL is shared by mistake.
