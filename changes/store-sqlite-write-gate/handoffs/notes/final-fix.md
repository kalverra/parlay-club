## Commit

fix(db): test UpsertPickEmPick gate and clean stale docs

Verify that non-transactional UpsertPickEmPick calls wait on db.Store's write gate and time out cleanly when the gate is held. Update stale comments on writeOdds and writeOddsProps that referenced the removed refresh lock, and trim unexported implementation details from the schema reference so it states the store-level contract.
