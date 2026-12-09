-- Persist cached market-wide eval snapshots across cold starts.
CREATE TABLE eval_snapshots (
    scope_key    TEXT PRIMARY KEY,
    watermark    TEXT NOT NULL,
    version      TEXT NOT NULL,
    payload_json TEXT NOT NULL,
    computed_at  TEXT NOT NULL
);
