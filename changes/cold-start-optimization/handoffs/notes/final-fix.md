## Commit

fix(db): tighten 0033 roster bound and sync docs

Record Book replay rejects roster snapshots fetched at or after kickoff, so migration 0033 must retain strictly pre-kickoff rows to avoid deleting the snapshot replay reads when an at-kickoff row exists. The schema, data-sources, data-refresh, and archive-size docs were also updated so they no longer contradict the new schema version, scoped archive, pruning rules, and Cloud Run VACUUM cutover.
