## Commit

fix(progress): require live snapshots for sweat autopsy

Auto-graded slips write a `[SCHEDULED, CASHED]` or `[SCHEDULED, BUSTED]` snapshot pair even when nobody watched live, so accepting any non-`SCHEDULED` row caused unwatched slips to treat pre-game implied odds as live dips or peaks and falsely qualify for live-swing weekly awards. Require at least one non-`SCHEDULED`, non-terminal snapshot in `hasUsableAutopsySnapshots` and remove the `SCHEDULED` fallback in `populateExtreme` so those pairs degrade cleanly to `HasSnapshots: false`.
