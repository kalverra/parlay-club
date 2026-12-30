-- Market-wide eval reports now live in GCS; drop the retired SQLite caches.
DROP TABLE IF EXISTS eval_game_cache;
DROP TABLE IF EXISTS eval_snapshots;
