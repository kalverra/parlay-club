## Done

- The term explainer click handler now checks a standalone trigger's parent for an acting ancestor (`button, a[href], summary, label, input, select, textarea, details[data-term-tip]`) and returns before `preventDefault()` or opening a card when one matches.
- Added the `[data-chance-explain]` trigger style to `web/tailwind/input.css`, keeping pill colors and spacing with no margin, removing the anchor underline, and adding a focus ring; regenerated `web/static/app.css`.
- Added `TestAppJSGuardsStandaloneTermTipsInsideActingControls` to assert the guard selector list, that the guard returns before any prevent-default, and that the compiled CSS carries the trigger style.

## Deviations

None.

## Open issues

None.

## Next-phase notes

- Task 4's explain trigger should carry `data-chance-explain` and the standard pill classes (`ui-badge ui-badge--pill chance-N`) so it picks up the shared style.
- The client guard runs only on the standalone path (no enclosing `details[data-term-tip]`), so inline card drill links still work as before.

## Commit

fix(terms): guard taps inside acting controls

A chance badge that sits inside a button, link, or other control must let that control handle the tap instead of opening the explainer. The guard keeps future call sites safe, and the trigger style keeps the badge looking like a pill.
