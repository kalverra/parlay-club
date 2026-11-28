# Task 4

## Done

- Added `PushPublicKey` to `web.Page` and populated it in `slipHandlers.pageWithTab` and `researchHandlers.page` when Web Push is enabled and a user is signed in.
- Rendered the phone-first dismissible `[data-push-prompt]` `<aside>` banner directly above `<main>` in `web/templates/layout.html` for signed-in users with a VAPID public key.
- Implemented `initPushPrompt` and `bindPushPrompt` in `web/static/app.js` with prompt state evaluation, 7-day `localStorage` dismissal (`pc_push_prompt_dismissed_until`), iOS Add to Home Screen guidance, user-gesture-safe `Notification.requestPermission()`, and once-per-session subscription resync (`pc_push_synced` in `sessionStorage`).
- Added layout and handler tests in `internal/web/layout_test.go` and `internal/web/push_test.go` verifying `[data-push-prompt]` rendering across authenticated, unauthenticated, and VAPID-off configurations.

## Deviations

None.

## Open issues

None.

## Next-phase notes

None.

## Commit

Add layout opt-in prompt and client push resync

Users previously had to discover notification settings on the profile page, and pruned or rotated browser subscriptions had no silent recovery path. Surfacing a dismissible prompt across authenticated pages and resyncing active subscriptions once per session keeps mobile and desktop devices enrolled without extra navigation.
