## Commit

Refresh share card on updates and read tokens first

The share-card preview inside the share dialog previously stayed stale after in-page HTMX or SSE updates, causing shared screenshots to show outdated legs or slip state. Reading existing share tokens from the read pool first also avoids taking SQLite's single writer connection on every slip, live panel, and public share request.
