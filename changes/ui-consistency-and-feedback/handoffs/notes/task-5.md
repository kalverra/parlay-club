## Done

- Extended `showToast(message, tone = "error")` with `"success"` (`role="status"`, positive tokens) and `"error"` (`role="alert"`, danger tokens) support, switched push confirmations to `"success"`, and covered both tones in `internal/web/static_test.go`.
- Added `@keyframes ui-confirm-pulse` / `.ui-confirm-pulse` (420ms scale/ring, disabled under `prefers-reduced-motion`) and wired `app.js` to pulse `#pick-dock` when `data-dock-picked` changes and `[data-confirm-pulse]` targets after successful user mutations, including an afterRequest fallback for `hx-swap="none"` actions.
- Marked profile content, bankroll content, Pick-Em cards, notification switches, and group/header group actions with `data-confirm-pulse`, and added `data-dock-picked` to the pick dock.
- Extended optimistic pick selection to both `button.ui-ticket-cell` and `button.ui-market-btn`, with matching `--picked` / `--good` / `--fair` / `--ripoff` class handling and sibling lookup.
- Added global `htmx:beforeRequest` / `htmx:afterRequest` pending feedback that applies `.ui-tap-pending` and `aria-busy="true"` to user-initiated forms, submit buttons, and dialog trigger buttons gated by `isUserTapOrWrite`, blocks repeat submits while pending, and clears state on response; regenerated `web/static/app.css` and extended `web/embed_test.go`.

## Deviations

The profile book form targets `#content`, but the server answers with `HX-Redirect` to `/me` instead of swapping an innerHTML partial. I marked the profile content root with `data-confirm-pulse` and kept the `afterRequest` nearest-marked-ancestor pulse path, so the attribute is present and a pulse fires if htmx dispatches the event before navigation; a persistent post-save pulse would require changing the server response shape.

## Open issues

- Profile saves and member active toggles still navigate via `HX-Redirect`, so any confirmation pulse may be cut short by the page load.
- Group action forms in `groups.html` use `hx-swap="none"` and rely on the afterRequest fallback pulse; if they later swap targets, move or keep `data-confirm-pulse` on the response root as well.

## Next-phase notes

- `.ui-confirm-pulse` scales down slightly (0.985) rather than up so the fixed pick dock cannot trigger horizontal overflow at 360px; reduced-motion turns the animation off.
- The pending handler is registered after the optimistic pick handlers so the optimistic class snapshot does not capture `ui-tap-pending`; keep that ordering if the interaction handlers move.
- `data-dock-picked` on `#pick-dock` drives the dock pulse; preserve the attribute when editing the pick-dock template.
- Task 6 can reuse `triggerConfirmPulse` and the two toast tones for disclosure/scroll and focus work.

## Commit

feat(ui): add confirmation pulses and pending feedback

Mutations now confirm with a short pulse and success toasts read as success, while user-initiated HTMX taps show an immediate pending state before the network answers. Extending optimistic pick state to Market Table buttons and gating pending feedback to real taps keeps the feedback layer fast without flickering background updates.
