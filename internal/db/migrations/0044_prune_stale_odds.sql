-- Delete superseded odds rows whose fetched_at is older than the newest
-- fetched_at for their (game_id, is_prop) sync bucket. These rows are already
-- ignored by db.CurrentOdds but accumulate after line moves or alt-rung changes.
CREATE TEMP TABLE odds_0044_max AS
SELECT
  game_id,
  CASE
    WHEN player_name != '' OR market_type NOT IN ('SPREAD', 'ML', 'TOTAL', 'OTHER') THEN 1
    ELSE 0
  END AS is_prop,
  MAX(fetched_at) AS max_fetched_at
FROM odds
GROUP BY game_id, is_prop;

CREATE INDEX odds_0044_max_idx ON odds_0044_max (game_id, is_prop);

DELETE FROM odds
WHERE EXISTS (
  SELECT 1
  FROM odds_0044_max AS m
  WHERE m.game_id = odds.game_id
    AND m.is_prop = CASE
      WHEN odds.player_name != '' OR odds.market_type NOT IN ('SPREAD', 'ML', 'TOTAL', 'OTHER') THEN 1
      ELSE 0
    END
    AND odds.fetched_at < m.max_fetched_at
);

DROP TABLE odds_0044_max;
