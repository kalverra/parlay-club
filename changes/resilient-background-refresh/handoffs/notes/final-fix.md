## Commit

test: fix parallel archive store and race timing

Parallel subtests in the server retry suite shared a single archive store, causing concurrent weather responses to pollute the ESPN archive count assertion. The weather pacing tests also used sub-100ms wall-clock bounds that flaked under the Go race detector's SQLite overhead even when zero pacing delays occurred.
