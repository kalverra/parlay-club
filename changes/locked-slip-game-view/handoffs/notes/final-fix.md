## Commit

fix(slips): clear original_line on manual leg edit and align docs

Editing a previously synced leg to a new pick or line left stale original_line values in SQLite, causing bogus drift pills and moved-line counts. Clearing original_line on manual updates and updating the living docs keeps the UI, database contract, and documentation in sync.
