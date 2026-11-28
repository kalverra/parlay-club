# Phase 3: Phase 3: Mobile and desktop opt-in prompt and service-worker reliability

## Done

### Task 4: Add `PushPublicKey` to `web.Page` for signed-in users, render the phone-first dismissible `[data-push-prompt]` banner in `web/templates/layout.html`, and implement prompt state, 7-day `localStorage` dismissal, iOS Add to Home Screen guidance, and once-per-session subscription resync in `web/static/app.js`, with layout and handler tests.

- Added `PushPublicKey` to `web.Page` and populated it in `slipHandlers.pageWithTab` and `researchHandlers.page` when Web Push is enabled and a user is signed in.
- Rendered the phone-first dismissible `[data-push-prompt]` `<aside>` banner directly above `<main>` in `web/templates/layout.html` for signed-in users with a VAPID public key.
- Implemented `initPushPrompt` and `bindPushPrompt` in `web/static/app.js` with prompt state evaluation, 7-day `localStorage` dismissal (`pc_push_prompt_dismissed_until`), iOS Add to Home Screen guidance, user-gesture-safe `Notification.requestPermission()`, and once-per-session subscription resync (`pc_push_synced` in `sessionStorage`).
- Added layout and handler tests in `internal/web/layout_test.go` and `internal/web/push_test.go` verifying `[data-push-prompt]` rendering across authenticated, unauthenticated, and VAPID-off configurations.

### Task 5: Update `web/sw.js` to call `clients.claim()` on `activate`, set `renotify` on tagged notifications, and re-sync rotated endpoints on `pushsubscriptionchange` via `POST /push/subscription`, with worker route tests.

- Added an `activate` listener in `web/sw.js` that calls `self.clients.claim()` so updated service workers take control of open tabs immediately.
- Set `renotify: Boolean(payload.tag)` in `showNotification` so updated tagged alerts (like countdown reminders) re-alert on mobile and desktop.
- Added a `pushsubscriptionchange` listener in `web/sw.js` that re-subscribes and posts the rotated subscription to `POST /push/subscription` with `credentials: "same-origin"` and `HX-Request: true`.
- Updated `internal/web/pwa_test.go` to verify `GET /sw.js` includes `activate`, `clients.claim()`, `renotify:`, `pushsubscriptionchange`, and `/push/subscription` while keeping no `fetch` or `caches` handlers.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Files touched

- `internal/web/layout_test.go`
- `internal/web/page.go`
- `internal/web/push_test.go`
- `internal/web/pwa_test.go`
- `internal/web/research.go`
- `internal/web/slips.go`
- `web/static/app.js`
- `web/sw.js`
- `web/templates/layout.html`

## Run log

- Mode: 
- Checkpoints: task-4, task-5
- Verify: verify passed: generate 400ms, lint 5.4s, test 9.4s; skipped: actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
