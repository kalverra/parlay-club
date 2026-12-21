## Commit

refactor(sandbox): use market catalog for props URL

`internal/sandbox/registry.go` duplicated the 51-key Parlay API markets query string in `week9PropMarkets`, which had to be updated by hand whenever `internal/market` changed key order or membership. Reading directly from `market.ParlayPropsRequestParam()` removes the bypassed seam so sandbox replay URLs stay in sync automatically.
