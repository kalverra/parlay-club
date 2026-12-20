-- Cache evaluated per-game payloads for incremental market eval snapshot rebuilds.
CREATE TABLE eval_game_cache (
    game_id      TEXT PRIMARY KEY,
    version      TEXT NOT NULL,
    fingerprint  TEXT NOT NULL,
    payload_gzip BLOB NOT NULL,
    updated_at   TEXT NOT NULL
);
