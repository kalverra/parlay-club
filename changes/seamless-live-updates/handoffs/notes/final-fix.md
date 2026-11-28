## Commit

Share the pick row key and trim live docs

The change flash breaks silently when a key drifts, so the row identity now comes from one helper instead of eighteen
copies. The routes and slips docs restated client behavior that `live-updates.md` owns, so they now point there and wrap
at the 120-column budget.
