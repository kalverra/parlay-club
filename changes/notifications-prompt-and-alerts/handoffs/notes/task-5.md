# Task 5

## Done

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

## Commit

Claim clients, renotify, and resync in service worker

Ensure newly deployed service workers immediately control open tabs, tagged countdown notifications continue to alert users, and browser-rotated push endpoints re-sync automatically without user intervention.
