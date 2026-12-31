# Phase 7 fix: Keep loaded load-once controls usable

## Done

- Moved `initRecord(ctx)` above `initFeedback(ctx)` in `web/client/main.ts` so the load-once `beforeRequest` cancel runs before feedback's pending-state handler and its `defaultPrevented` guard sees the cancellation.
- Converted the three `resetFailedDisclosure` error listeners in `web/client/features/record.ts` to `ctx.bus.on(..., { target: "body" })`, matching the rest of the module.
- Renamed the search local `liveURL` to `boostURL` in `web/client/features/search.ts`, keeping the SSE `liveURL` as the only name of its kind.
- Added a browser behavior test that loads a research toggle once, taps it again, and proves it closes without `ui-tap-pending`, `aria-busy`, or another preview request.
- Rebuilt `web/static/app.js` and verified client typecheck, lint, formatting, 112 unit tests, all 27 behavior tests, and `go test -short ./internal/web/ ./web/`.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Keep `initRecord(ctx)` above `initFeedback(ctx)` while `legacy.ts` remains; record's load-once cancel must register before feedback's pending-state handler.
- `initTrail` now directly follows `initSearch` in `main.ts`; the other feature inits stay below `initLegacy()`.

## Commit

fix(client): preserve loaded research toggle taps

Record's load-once cancel registered after feedback's pending handler, so a repeat tap dimmed a control that sent no request and left it stuck. Record now registers first, and the behavior test proves a twice-tapped research toggle still closes without pending attributes.
