# Phase 3: Phase 3: Brief fade-out highlight on changed odds, scores, and stats

## Done

### Task 5: Add `data-live-key` attributes to pick-board odds/line cells and live slip score, stat, and probability elements in `web/templates/partials.html`, add the 850ms `.live-flash` keyframe animation (with `prefers-reduced-motion` guard) in `web/tailwind/input.css`, regenerate `web/static/app.css`, implement the swap diff in `web/static/app.js`, and add template and static assertions.

- Pick-board odds and line cells, live game scores and clocks, leg stats and live hit chances, and the parlay's live
  chance now carry stable `data-live-key` attributes in `web/templates/partials.html`.
- `web/static/app.js` snapshots those keys inside the swap target on `htmx:beforeSwap`, then adds `.live-flash` on
  `htmx:afterSwap` only where a key that already existed changed. New keys from another game or filter never flash, and
  a shell swap discards the snapshot instead of flashing the whole page.
- `web/tailwind/input.css` adds an 850ms `live-flash` keyframe that fades `--accent-soft` and an `--accent` outline to
  transparent, with `prefers-reduced-motion: reduce` turning it off. `web/static/app.css` is regenerated.
- `internal/web/slips_test.go` and `pick_test.go` assert the rendered keys, while `static_test.go` asserts the diff
  wiring and the generated CSS animation.
- `docs/concepts/live-updates.md` describes the change flash and its reduced-motion guard.

### Task 6: Docs: update `docs/concepts/live-updates.md`, `docs/concepts/data-refresh.md`, and `docs/reference/routes.md` to document `event: live-state`, `?mode=pick` pre-game odds ticks, live-aware idle/pause pill, kickoff wake-up, and change highlights.

- `docs/concepts/live-updates.md` now documents the `live-state` handshake and its `deadlineSec` values, the live-aware
  idle suppression and status/resume pill, the kickoff wake-up and in-place `#slip-shell` swap, and the `data-live-key`
  change flash with its reduced-motion guard.
- `docs/reference/routes.md` adds `?mode=pick` to the events route and explains the OPEN-only pre-game tick, the
  `data-next-kickoff` wake-up, the `[data-live-status]` and resume control, and the swap-scoped change flash.
- `docs/concepts/data-refresh.md` ties the locked slip's kickoff reconnect to the live window and the 25-second
  `KickLive` tick, alongside the existing 60-second pre-game `KickPickLines` tick.
- `good-vibes docs lint` reports no errors for the three edited docs, and `data-refresh.md` stays inside its 360-line
  budget.

## Deviations

### Task 5

- The design's example key includes a book segment, but `PickRowView` has no book field. Keys use the row identity
  (`game:market:team:player:side`) plus a `:price` or `:line` suffix; the shared over/under line gets a `pick-line:` key
  on its group.
- The design names one `score:{gameID}` key for scores and clocks. They are separate elements, so the score and the live
  clock each get their own key.
- Matching every pick price span also keyed the highlight-strip odds. That is harmless and gives those values the same
  flash.

### Task 6

- None.

## Open issues

### Task 5

- The flash is verified by template and static assertions only; its phone-width feel across the three themes still needs
  a manual look.
- Matching a swap to its snapshot uses the target's `id`. A swap target without an id falls back to no flash rather than
  a guess, so future dynamic cells should keep an id.
- Under reduced motion the animation never fires, so the class removal falls back to a 1-second timer.

### Task 6

- The docs are checked by lint only; no test asserts their prose. A later UI change should update these three pages by
  hand.
- `data-refresh.md` sits exactly at its 360-line budget, so the next addition there needs a matching trim.

## Next-phase notes

### Task 5

- Keep `data-live-key` values stable for a given selection and change only the rendered text. A key that encodes the line
  or price would never diff and would never flash.
- New live values should reuse the existing `leg-stat:`, `leg-prob:`, and `parlay-prob:` prefixes so the client diff and
  tests keep working.
- `liveSwapRoot()` prefers `htmx:afterSwap`'s `detail.elt` because `detail.target` is the detached old node for
  `outerHTML` swaps, which is what the pick board and slip panel use.

### Task 6

- This closes Phase 3. The next work is review and closeout, which should check the documented phone-width behavior and
  flash feel against a real slip and pick board.
- Keep `docs/concepts/live-updates.md` as the single narrative source for stream and client behavior; routes and data
  refresh should stay short pointers to it.

## Files touched

- `docs/concepts/data-refresh.md`
- `docs/concepts/live-updates.md`
- `docs/reference/routes.md`
- `internal/web/pick_test.go`
- `internal/web/slips_test.go`
- `internal/web/static_test.go`
- `web/static/app.css`
- `web/static/app.js`
- `web/tailwind/input.css`
- `web/templates/partials.html`

## Run log

- Mode: 
- Checkpoints: task-5, task-6
- Verify: verify passed: test 400ms; skipped: generate (no matching files), lint (no matching files), actionlint (no matching files), deploy-blackout (no matching files)
- Rounds used: 1 of 2; verify failures: 0
