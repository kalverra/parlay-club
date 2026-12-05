## Commit

fix(db,docs): reuse RosterAthleteIDs and document player aliases

`Store.ResolvePlayerMatch` still built ESPN athlete ID slices inline instead of calling the shared `RosterAthleteIDs`
helper, and the living docs omitted nflverse alias ingestion, `BatchPlayerResolver` fallback rules, and sandbox reset
cleanup. Aligning both the helper call and the docs keeps the codebase DRY and the documentation accurate.
