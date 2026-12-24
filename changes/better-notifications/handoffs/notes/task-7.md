## Done

- Added step 5 to `docs/runbooks/push-setup.md`, granting `roles/secretmanager.secretAccessor` on `vapid-public-key`, `vapid-private-key`, and `reminder-token` to the runtime account, with a troubleshooting row for a revision that cannot load a new secret.
- Renumbered the production enable step to 6 (now naming push, reminders, and results checks, and noting the shared queue and `REMINDER_TOKEN`) and Check delivery to 7, updating the rotation cross-reference and precondition wording.
- Expanded the first-week section into "First-week checks" with a new Results checks subsection covering task names and timing, `results: scheduled`/`results: enqueue` logs, attempt JSON and retry/give-up behavior, and phone delivery without duplicates.
- Updated the Verify bullet and queue troubleshooting rows to include results tasks and enqueue errors, refreshed the runbook summary and line budget, and regenerated `docs/llms.txt`; also tweaked the related link text in `docs/concepts/notifications.md`.

## Deviations

None.

## Open issues

- Real-phone checks remain manual per the design verification section.

## Next-phase notes

- `docs/runbooks/push-setup.md` now has step 5 (runtime secret access), step 6 (enable push, reminders, and results checks), and step 7 (check delivery); its line budget is 275 to fit the new content.
- The first-week section is now `## First-week checks` with `### Reminders` and `### Results checks` subsections.
- `docs/llms.txt` was regenerated with `good-vibes docs index`, which also picked up earlier notification and schema summary updates.

## Commit

docs(runbook): add secret grant and results check

Operators creating push secrets by hand could leave the runtime account without read access, and the first-week checks only covered reminders. The runbook now includes the secret-access grant step and results-check verification.
