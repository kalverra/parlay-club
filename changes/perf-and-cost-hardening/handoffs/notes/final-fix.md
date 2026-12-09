## Commit

fix(perf): address final review findings across cache, stats, and runbooks

Invalidate the week odds cache after manual player match backfills in `SaveManualPlayerMatch`, route `pickDockData` through the shared `pickBoardRows` cache with lazy roster loading, and align `scripts/weekly-stats.py` container sizing defaults with production's 1 vCPU / 1 GiB config. Remove untracked Python bytecode artifacts with `.gitignore` entries and update the database recovery and deploy runbooks to reflect `us-east1`, `-integrity-check quick`, and `mise run stats`.
