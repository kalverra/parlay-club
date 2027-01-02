-- Index nflverse_player_weeks by (season, season_type, team) so team-scoped
-- vacated-usage queries avoid scanning every row in the season and sorting.
CREATE INDEX IF NOT EXISTS idx_nflverse_player_weeks_team
  ON nflverse_player_weeks (season, season_type, team, week_num DESC);
