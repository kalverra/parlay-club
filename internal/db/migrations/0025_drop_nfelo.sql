-- nfelo no longer shapes grades or the pick board. Drop its projection table
-- and forget the sync row so refresh stops treating it as a due source.
DROP TABLE IF EXISTS nfelo_games;
DELETE FROM sync_state WHERE source = 'nfelo:projections';
