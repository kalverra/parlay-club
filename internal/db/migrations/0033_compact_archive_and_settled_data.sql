-- Cut the archive and historical tables down to what readers still open.
--
-- Replay reads only the odds bodies, the newest summary per game, and the
-- pre-kickoff roster snapshot for each team in a game. Eval reads the newest
-- summary too. Everything else in api_responses was written once and never read
-- again, so it goes, along with the bodies nothing points at after the deletes.
-- Stored prices and injury blocks for settled games go with them: grading reads
-- box scores and archived responses, not yesterday's board.
--
-- VACUUM cannot run inside this transaction. The deploy runbook covers the
-- one-time VACUUM and Litestream snapshot cutover that reclaims the freed pages.

-- 1. Archive sources no caller opens: the scoreboard JSON, per-athlete game
-- logs, and weather forecasts.
DELETE FROM api_responses
WHERE key = 'espn:scoreboard'
   OR (key >= 'espn:gamelog:' AND key < 'espn:gamelog;')
   OR (key >= 'weather:' AND key < 'weather;');

-- 2. Keep only the newest summary per game. MAX(id) matches EvalWatermark's
-- watermark, so a summary's current row is also its newest row.
DELETE FROM api_responses
WHERE key >= 'espn:summary:' AND key < 'espn:summary;'
  AND id NOT IN (
    SELECT MAX(id) FROM api_responses
    WHERE key >= 'espn:summary:' AND key < 'espn:summary;'
    GROUP BY key
  );

-- 3. Keep the newest roster snapshot per team, plus the newest snapshot fetched
-- strictly before each game's kickoff. The first row keeps pick views working
-- for a team with no upcoming game; the second is what LoadArchivedGameRoster
-- reads when Record Book replay resolves archived prop names. Keys exist under
-- both the ESPN team ID and, for older snapshots, the team abbreviation, and
-- replay falls back to the abbreviation, so both name the same retention rule.
-- The strict fetched_at < kickoff_utc bound matches replay's beforeKickoff
-- check, which rejects snapshots fetched at or after kickoff.
WITH wanted(key, kickoff_utc) AS (
  SELECT 'espn:roster:' || home_espn_id, kickoff_utc FROM games WHERE home_espn_id != ''
  UNION
  SELECT 'espn:roster:' || away_espn_id, kickoff_utc FROM games WHERE away_espn_id != ''
  UNION
  SELECT 'espn:roster:' || home_team, kickoff_utc FROM games WHERE home_team != ''
  UNION
  SELECT 'espn:roster:' || away_team, kickoff_utc FROM games WHERE away_team != ''
),
keep(id) AS (
  SELECT MAX(id) FROM api_responses
  WHERE key >= 'espn:roster:' AND key < 'espn:roster;'
  GROUP BY key
  UNION
  SELECT (
    SELECT response.id FROM api_responses AS response
    WHERE response.key = wanted.key
      AND response.fetched_at < wanted.kickoff_utc
    ORDER BY response.fetched_at DESC, response.id DESC
    LIMIT 1
  )
  FROM wanted
)
DELETE FROM api_responses
WHERE key >= 'espn:roster:' AND key < 'espn:roster;'
  AND id NOT IN (SELECT id FROM keep WHERE id IS NOT NULL);

-- 4. Bodies no surviving response points at.
DELETE FROM api_bodies
WHERE sha256 NOT IN (SELECT body_sha256 FROM api_responses);

-- 5. Settled games: stored prices and injury blocks for FINAL games before the
-- newest week. Box scores and the archived responses stay.
DELETE FROM odds
WHERE game_id IN (
  SELECT id FROM games
  WHERE status = 'FINAL'
    AND week_id < (SELECT MAX(id) FROM weeks)
);

UPDATE games
SET injuries_json = NULL
WHERE injuries_json IS NOT NULL
  AND status = 'FINAL'
  AND week_id < (SELECT MAX(id) FROM weeks);

-- 6. Leftover recovery table from the Nov 30 incident.
DROP TABLE IF EXISTS lost_and_found;
