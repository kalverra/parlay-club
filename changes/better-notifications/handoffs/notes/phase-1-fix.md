## Done

- Leg-grade notifications now build one `my_result` summary per owner and one `friend_leg` summary per recipient from
  all fresh legs they do not own, naming a single owner and using a neutral "Your friends'" batch otherwise.
- Removed the `UserByID` owner fallback; an owner missing from slip members is logged and left out.
- Built every leg-grade message before sending and sent them concurrently, so the whole event shares one 3 second cap.
- Updated `docs/concepts/notifications.md` and added tests for a multi-owner friends' batch and the neutral summary.

## Deviations

None.

## Open issues

None.

## Next-phase notes

Leg-grade events send at most one `my_result` and one `friend_leg` summary per recipient across the whole batch. Keep
the build-then-send-concurrently pattern for any new multi-message event so it stays inside the 3 second send cap, and
take owner names only from the slip member list.

## Commit

fix(push): batch leg-grade summaries per recipient

Multi-owner leg batches previously sent repeated friend alerts that replaced each other under a shared tag and could
exceed the send cap. Each recipient now gets one friend summary, sent under the same deadline as the rest of the event.
