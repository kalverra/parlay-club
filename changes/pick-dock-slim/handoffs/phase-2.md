# Phase 2 Handoff

- **Done**
  - Updated `measureDockReserve` and `observeDockReserve` in `web/client/features/dock.ts` to measure and observe the
    `.ui-pick-dock` root rather than `.ui-dock-bar`, keeping tab bar height and root font size in the sum.
  - Updated `web/client/features/dock.test.ts` to verify root measurement, slim height shrinking `--dock-reserve`, and
    `ResizeObserver` wiring on the dock root.
  - Verified existing `internal/web/layout_test.go` regexes pass without modification.
  - Updated `ARCHITECTURE.md` (Phone-first layout and density), `docs/concepts/slips.md` (pick board dock paragraph),
    and `docs/reference/routes.md` (`/slips/{id}/pick/dock` rows and paragraph).
  - Rebuilt `web/static/app.css` and `web/static/app.js`.
  - Verified `phone-review` on `pick-detail` (`reference` + `compact`) and `pick-tray` (`reference` + `compact`): 0px
    overflow, `firstCard.relativeTop: 103`, slim dock zero clipping (`clientWidth: 94, scrollWidth: 94` at 360px).
  - Ran full `phone-audit` (405 checks): initial run caught slim-dock profit text clipping at 360px (fixed by switching
    `profits` to `→` and re-verifying in `pick-tray` compact review); remaining 20 failures are pre-existing (`signals`,
    `pick-detail` venue line, `research-crowded`, `research-wide-markets`). No `scripts/phone-allow.json` selector
    changes needed.
- **Deviations**
  - `good-vibes docs lint` could not run (`good-vibes: command not found` in environment).
- **Open issues**
  - 20 pre-existing `phone-audit` failures remain outside this change.
- **Files touched**
  - `web/client/features/dock.ts`, `web/client/features/dock.test.ts`, `web/static/app.js`, `web/static/app.css`
  - `ARCHITECTURE.md`, `docs/concepts/slips.md`, `docs/reference/routes.md`
  - `changes/pick-dock-slim/design.md`, `changes/pick-dock-slim/proposal.md`, `changes/PLAN.md`
- **Next-phase notes**
  - Ready for commit/push (and `good-vibes done pick-dock-slim` when `good-vibes` is available). Next item in
    `changes/PLAN.md`: **8. `share-page-front-door`**.
