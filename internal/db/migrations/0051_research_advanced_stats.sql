-- Richer nflverse player/team metrics and fail-soft Next Gen Stats columns.
ALTER TABLE nflverse_player_weeks ADD COLUMN defense_snaps INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN defense_pct REAL NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN pass_air_yards INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN pass_yac INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN pass_ints INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN exp_pass_ints REAL NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN sacks_suffered INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN rec_air_yards INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN rec_yac INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN pass_20 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN rush_20 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN rec_20 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN rec_40 INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_time_to_throw REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_aggressiveness REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_intended_air_yards REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_stacked_box_pct REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_ryoe_per_att REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_rush_efficiency REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_avg_separation REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_avg_cushion REAL;
ALTER TABLE nflverse_player_weeks ADD COLUMN ngs_yac_above_exp REAL;

ALTER TABLE nflverse_team_weeks ADD COLUMN sacks_suffered INTEGER NOT NULL DEFAULT 0;
ALTER TABLE nflverse_team_weeks ADD COLUMN def_sacks REAL NOT NULL DEFAULT 0;
ALTER TABLE nflverse_team_weeks ADD COLUMN def_qb_hits INTEGER NOT NULL DEFAULT 0;
