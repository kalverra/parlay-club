# Close-out

## Overview

```mermaid
flowchart LR
  PROMPT["Dismissible opt-in prompt + /me card"] --> SUB["Push subscription + session resync"]
  SW["Service worker (claim, renotify, rotation)"] --> SUB
  SLIPS["Slips service"] -->|"legs added, member lock-in, slip locked, leg pass/fail, slip graded"| PUSH["Push service"]
  REM["Reminder sync"] -->|"4 tasks: start - 15m, 5m, 2m, 1m"| TASKS["Cloud Tasks / LocalTimers"]
  TASKS -->|"POST /internal/reminders?lead="| REM
  REM -->|"per-checkpoint dedupe + high urgency <= 5m"| PUSH
  PUSH --> SW
```

## Consequences

- **Easier:** Turning on Web Push on mobile and desktop without finding `/me`, with iOS Add to Home Screen guidance and automatic recovery when a browser rotates or drops a subscription.
- **Easier:** Tracking live slip progress via per-member lock-in alerts, per-leg pass/fail alerts (collapsed per slip on batch grades), and four staged kickoff reminders (`15m`, `5m`, `2m`, `1m`) that stop once a member locks in.
- **Harder:** Reasoning about deduplication and replacement behavior across five slip event kinds, four reminder checkpoints, `push_log` keys, and distinct notification tags (`-lock`, `-leg-{id}`, `-legs`, `-graded`, `-reminder`) with `renotify`.
- **Harder:** Verifying cross-browser service worker behavior, since `pushsubscriptionchange` and `renotify` differ between Chromium and WebKit and are only verified with static checks in Go tests.
- **Revisit:** Per-category or per-group notification toggles if members on busy slates find per-member lock-ins, individual leg grades, or four countdown reminders too noisy.
- **Revisit:** Removing the legacy `lead`-omitted `{"skipped":"stale"}` branch in `POST /internal/reminders` once all pre-deploy 20-minute Cloud Tasks have drained.

## Alternatives considered

- **Minute-by-minute cron or polling worker instead of four Cloud Tasks checkpoints:** Rejected because continuous wake-ups prevent Cloud Run from scaling to zero and violate the zero-polling guardrail, while four tasks per open slip fit easily within the Cloud Tasks free tier.
- **Chaining each reminder to enqueue the next instead of scheduling all four in `Sync`:** Rejected because a failed or skipped early checkpoint would drop later countdowns; scheduling all future checkpoints upfront keeps each one independent.
- **Immediate browser permission pop-up instead of a dismissible in-app banner:** Rejected because browsers block or penalize permission prompts fired without a user gesture, and iOS Safari requires Home Screen installation before Web Push works.
- **Server-side dismissal state and every-load resync instead of `localStorage` + `sessionStorage`:** Rejected because push subscriptions are per-device (dismissing on a laptop should not suppress the phone prompt) and session-scoped resync avoids an extra POST on every navigation.
- **Suppressing all leg alerts until the slip settles instead of per-leg outcome deduplication:** Rejected because members want live leg updates as games finish; keying `push_log` on leg ID and outcome prevents duplicate alerts on retries while still notifying if a manual grade flips.

## Implementation notes

- Migration `0023_reminder_checkpoints.sql` drops legacy 20-minute `reminder_tasks` rows, so open slips rely on the next `Sync` pass to schedule the four checkpoints; in-flight pre-deploy Cloud Tasks without `lead` return `200 {"skipped":"stale"}` rather than retrying.
- Delivery of the `2m` and `1m` checkpoints depends on Cloud Run cold starts and Cloud Tasks dispatch landing inside each contiguous fire window (`3m–90s` and `90s–0s` before kickoff); slips created late skip any checkpoint already in the past.
- Automatic leg pass/fail alerts only fire when a refresh pass or manual grade runs—there is no background score-polling loop while no one uses the app.
- Browser `pushsubscriptionchange` handling is best-effort because WebKit and Chromium differ on populating `event.oldSubscription`; the once-per-session client resync in `web/static/app.js` covers the gap.

## Follow-ups

- Verify the opt-in prompt, 7-day dismissal, iOS Add to Home Screen guidance, `renotify` alerts on back-to-back countdowns, and `pushsubscriptionchange` recovery manually on desktop Chrome and an installed iPhone/Android PWA.
- Remove the `lead`-omitted `{"skipped":"stale"}` compatibility branch from `POST /internal/reminders` once all pre-deploy 20-minute Cloud Tasks have expired.
