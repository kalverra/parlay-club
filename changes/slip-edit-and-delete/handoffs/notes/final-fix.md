## Commit

fix(slips): drop stale name input and sync manage docs

Removing the hidden name input from the Manage slip settings form prevents a settings save from overwriting a concurrent slip rename. The living reference and concept docs now match the schedule-skip index name and DDL, the new manage routes and reopen redirect, and the cache, schedule-skip, and reminder sync behavior.
