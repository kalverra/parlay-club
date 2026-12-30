# Phase 3: Phase 3: Global interaction feedback, pulses, and focus staging

## Done

### Task 5: Implement **Pulse to confirm** and **Doherty Threshold**: add `"success"` / `"error"`…

- Extended `showToast(message, tone = "error")` with `"success"` (`role="status"`, positive tokens) and `"error"` (`role="alert"`, danger tokens) support, switched push confirmations to `"success"`, and covered both tones in `internal/web/static_test.go`.
- Added `@keyframes ui-confirm-pulse` / `.ui-confirm-pulse` (420ms scale/ring, disabled under `prefers-reduced-motion`) and wired `app.js` to pulse `#pick-dock` when `data-dock-picked` changes and `[data-confirm-pulse]` targets after successful user mutations, including an afterRequest fallback for `hx-swap="none"` actions.
- Marked profile content, bankroll content, Pick-Em cards, notification switches, and group/header group actions with `data-confirm-pulse`, and added `data-dock-picked` to the pick dock.
- Extended optimistic pick selection to both `button.ui-ticket-cell` and `button.ui-market-btn`, with matching `--picked` / `--good` / `--fair` / `--ripoff` class handling and sibling lookup.
- Added global `htmx:beforeRequest` / `htmx:afterRequest` pending feedback that applies `.ui-tap-pending` and `aria-busy="true"` to user-initiated forms, submit buttons, and dialog trigger buttons gated by `isUserTapOrWrite`, blocks repeat submits while pending, and clears state on response; regenerated `web/static/app.css` and extended `web/embed_test.go`.

### Task 6: Implement **Expand the same element**, **Rubberband past the edge**, and **Stage the…

- Added reduced-motion-safe disclosure chevrons via the shared `.ui-disclosure-chevron`/`.ui-disclosure-body` classes, including an `[aria-expanded="true"]` rotation rule and migrated all ad-hoc `group-open:rotate-180` chevrons onto the shared transition.
- Clamped `[data-term-tip-body]` popovers inside the viewport on open, close, and resize so right-edge explainers stay readable at 360px.
- Added `overscroll-behavior: contain` to `dialog.leg-sheet` (and its descendants) plus a staged backdrop fade and sheet slide-up using `@starting-style`, with a trailing `prefers-reduced-motion` override that disables both transitions.
- Adopted `.ui-strip` snap and edge-fade cues on horizontal strips (featured shelf, Markets tabs, signal/window filters, chart leg compare strip, sibling switchers, and Pick-Em week nav) while keeping the existing `overflow-x-auto` hooks.
- Added shared `openModalSheet(dialog, trigger)` / `closeModalSheet(dialog)` focus lifecycle helpers and routed all modal dialogs through them: opens focus `[autofocus]`, the first visible form field, or a `tabindex="-1"` heading, and closes restore the opener or a stable fallback selector; extended `internal/web/static_test.go` and `web/embed_test.go` with coverage.

### Phase review fix

- Moved the interaction-feedback state declarations above the ready-state bootstrap so initial `syncPickDockPulse(document)` no longer hits the temporal dead zone.
- Skipped pending-state marking for type-ahead `input`, `keyup`, `keydown`, and `search` triggers so search and filter controls stay tappable while requests run.
- Removed axis-wide `overscroll-behavior: contain` from `.ui-strip`, keeping only horizontal containment, and pinned the compiled CSS expectation to x-only.
- Added `shrink-0` to the inner `w-max` rows inside the signal filters, window filters, and Markets strips so chips scroll instead of shrinking on phones.
- Deferred sheet body cleanup until the close transition ends (with a 220ms fallback) and rewrote `TestTemplatesMarkConfirmPulseTargets` to match opening tags independent of whitespace and attribute order.

## Deviations

### Task 5

The profile book form targets `#content`, but the server answers with `HX-Redirect` to `/me` instead of swapping an innerHTML partial. I marked the profile content root with `data-confirm-pulse` and kept the `afterRequest` nearest-marked-ancestor pulse path, so the attribute is present and a pulse fires if htmx dispatches the event before navigation; a persistent post-save pulse would require changing the server response shape.

## Open issues

### Task 5

- Profile saves and member active toggles still navigate via `HX-Redirect`, so any confirmation pulse may be cut short by the page load.
- Group action forms in `groups.html` use `hx-swap="none"` and rely on the afterRequest fallback pulse; if they later swap targets, move or keep `data-confirm-pulse` on the response root as well.

### Task 6

- Focus restoration after an HTMX swap depends on the derived fallback selector (`data-modal-return`, element id, hx verb, or `data-track`). A swapped trigger with none of those attributes will not have focus restored.

## Next-phase notes

### Task 5

- `.ui-confirm-pulse` scales down slightly (0.985) rather than up so the fixed pick dock cannot trigger horizontal overflow at 360px; reduced-motion turns the animation off.
- The pending handler is registered after the optimistic pick handlers so the optimistic class snapshot does not capture `ui-tap-pending`; keep that ordering if the interaction handlers move.
- `data-dock-picked` on `#pick-dock` drives the dock pulse; preserve the attribute when editing the pick-dock template.
- Task 6 can reuse `triggerConfirmPulse` and the two toast tones for disclosure/scroll and focus work.

### Task 6

- `openModalSheet` is now the single `showModal()` call site in `app.js`; route any new dialog through it and pass the initiating trigger when available.
- Disclosure chevrons use `.ui-disclosure-chevron`, which rotates on both `details[open]` and `[aria-expanded="true"]` ancestors. Put `.ui-disclosure-body` on disclosure bodies rather than reintroducing `rotate-180` utilities.
- `.ui-strip` strips keep `overflow-x-auto` and their existing data hooks so current layout/featured-shelf tests stay valid; `syncStripOverflow` still marks only actually scrollable strips.
- Term-tip clamping assumes the base CSS left anchor of `0`; keep `[data-term-tip-body] { left: 0; }` intact so the JS offset math stays correct.

### Phase review fix

Sheet bodies clear on a `transitionend` or 220ms fallback after close so exit animations show real content; keep that cleanup helper for any new modal sheet that empties itself on close. Confirm-pulse template tests now inspect opening tags via regex, so new targets should be added as anchors rather than literal multiline strings.

## Files touched

- `internal/web/static_test.go`
- `web/embed_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/bankroll.html`
- `web/templates/groups.html`
- `web/templates/layout.html`
- `web/templates/partials.html`
- `web/templates/pickem.html`
- `web/templates/profile.html`
- `web/templates/research_bet.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6, phase-3-review-2
- Verify: verify passed: gv-fix 200ms, generate reused, changed: web/static/app.css, mod 0s, lint 4.4s, test reused, betterleaks 100ms; skipped: actionlint (no matching files), shellcheck (no matching files), hadolint (no matching files), weekly-stats-test (no matching files)
- Rounds used: 2 of 3; verify failures: 0
