package nflverse

import (
	"context"
	"fmt"
	"io"
)

// NGSPassing is one player's weekly Next Gen Stats passing row from
// ngs_passing.csv. Stat cells that are blank, "NA", or "NaN" stay nil so
// low-volume rows do not turn into zeroes.
type NGSPassing struct {
	PlayerID            string // GSIS ID
	PlayerName          string
	Position            string
	Team                string // ESPN abbreviation
	Season              int
	SeasonType          int // 2 = regular, 3 = postseason
	Week                int
	AvgTimeToThrow      *float64
	Aggressiveness      *float64
	AvgIntendedAirYards *float64
}

// NGSRushing is one player's weekly Next Gen Stats rushing row from
// ngs_rushing.csv. Stat cells that are blank, "NA", or "NaN" stay nil.
type NGSRushing struct {
	PlayerID      string // GSIS ID
	PlayerName    string
	Position      string
	Team          string // ESPN abbreviation
	Season        int
	SeasonType    int // 2 = regular, 3 = postseason
	Week          int
	StackedBoxPct *float64
	RYOEPerAtt    *float64
	Efficiency    *float64
}

// NGSReceiving is one player's weekly Next Gen Stats receiving row from
// ngs_receiving.csv. Stat cells that are blank, "NA", or "NaN" stay nil.
type NGSReceiving struct {
	PlayerID      string // GSIS ID
	PlayerName    string
	Position      string
	Team          string // ESPN abbreviation
	Season        int
	SeasonType    int // 2 = regular, 3 = postseason
	Week          int
	AvgCushion    *float64
	AvgSeparation *float64
	YACAboveExp   *float64
}

var nextGenIdentityColumns = []string{
	"player_gsis_id",
	"season",
	"season_type",
	"week",
}

var nextGenPassingOptionalColumns = []string{
	"player_display_name",
	"player_position",
	"team_abbr",
	"avg_time_to_throw",
	"aggressiveness",
	"avg_intended_air_yards",
}

var nextGenRushingOptionalColumns = []string{
	"player_display_name",
	"player_position",
	"team_abbr",
	"efficiency",
	"percent_attempts_gte_eight_defenders",
	"rush_yards_over_expected_per_att",
}

var nextGenReceivingOptionalColumns = []string{
	"player_display_name",
	"player_position",
	"team_abbr",
	"avg_cushion",
	"avg_separation",
	"avg_yac_above_expectation",
}

// NextGenPassing fetches ngs_passing.csv and returns one NGSPassing per row
// matching season with week > 0 in the regular season or postseason.
func (c *Client) NextGenPassing(ctx context.Context, season int) ([]NGSPassing, error) {
	if season <= 0 {
		return nil, fmt.Errorf("next gen passing: invalid season %d", season)
	}
	resp, err := c.get(ctx, "/nextgen_stats/ngs_passing.csv")
	if err != nil {
		return nil, fmt.Errorf("next gen passing: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rows, err := parseNGSPassing(resp.Body, season)
	if err != nil {
		return nil, fmt.Errorf("next gen passing: %w", err)
	}
	return rows, nil
}

// NextGenRushing fetches ngs_rushing.csv and returns one NGSRushing per row
// matching season with week > 0 in the regular season or postseason.
func (c *Client) NextGenRushing(ctx context.Context, season int) ([]NGSRushing, error) {
	if season <= 0 {
		return nil, fmt.Errorf("next gen rushing: invalid season %d", season)
	}
	resp, err := c.get(ctx, "/nextgen_stats/ngs_rushing.csv")
	if err != nil {
		return nil, fmt.Errorf("next gen rushing: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rows, err := parseNGSRushing(resp.Body, season)
	if err != nil {
		return nil, fmt.Errorf("next gen rushing: %w", err)
	}
	return rows, nil
}

// NextGenReceiving fetches ngs_receiving.csv and returns one NGSReceiving per
// row matching season with week > 0 in the regular season or postseason.
func (c *Client) NextGenReceiving(ctx context.Context, season int) ([]NGSReceiving, error) {
	if season <= 0 {
		return nil, fmt.Errorf("next gen receiving: invalid season %d", season)
	}
	resp, err := c.get(ctx, "/nextgen_stats/ngs_receiving.csv")
	if err != nil {
		return nil, fmt.Errorf("next gen receiving: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rows, err := parseNGSReceiving(resp.Body, season)
	if err != nil {
		return nil, fmt.Errorf("next gen receiving: %w", err)
	}
	return rows, nil
}

type nextGenRow struct {
	PlayerID   string
	PlayerName string
	Position   string
	Team       string
	Season     int
	SeasonType int
	Week       int
}

// parseNextGenRow parses identity columns and applies the season, week > 0,
// and regular/postseason filters shared by every Next Gen Stats feed.
func parseNextGenRow(record []string, cols map[string]int, line, targetSeason int) (nextGenRow, bool, error) {
	playerID := cell(record, cols, "player_gsis_id")
	seasonRaw := cell(record, cols, "season")
	seasonTypeRaw := cell(record, cols, "season_type")
	weekRaw := cell(record, cols, "week")
	if playerID == "" || seasonRaw == "" || seasonTypeRaw == "" || weekRaw == "" {
		return nextGenRow{}, false, nil
	}

	season, err := parseInt(seasonRaw, "season", line)
	if err != nil {
		return nextGenRow{}, false, err
	}
	if season != targetSeason {
		return nextGenRow{}, false, nil
	}
	week, err := parseInt(weekRaw, "week", line)
	if err != nil {
		return nextGenRow{}, false, err
	}
	if week <= 0 {
		return nextGenRow{}, false, nil
	}
	seasonType, err := parseSeasonType(seasonTypeRaw, "season_type", line)
	if err != nil {
		return nextGenRow{}, false, err
	}
	if seasonType != SeasonTypeRegular && seasonType != SeasonTypePostseason {
		return nextGenRow{}, false, nil
	}

	return nextGenRow{
		PlayerID:   playerID,
		PlayerName: optionalCell(record, cols, "player_display_name"),
		Position:   normalizePosition(optionalCell(record, cols, "player_position")),
		Team:       mapTeam(optionalCell(record, cols, "team_abbr")),
		Season:     season,
		SeasonType: seasonType,
		Week:       week,
	}, true, nil
}

func parseNGSPassing(body io.Reader, season int) ([]NGSPassing, error) {
	return parseCSVWithOptional(
		body,
		nextGenIdentityColumns,
		nextGenPassingOptionalColumns,
		func(record []string, cols map[string]int, line int) (NGSPassing, bool, error) {
			identity, ok, err := parseNextGenRow(record, cols, line, season)
			if err != nil || !ok {
				return NGSPassing{}, false, err
			}
			row := NGSPassing{
				PlayerID:   identity.PlayerID,
				PlayerName: identity.PlayerName,
				Position:   identity.Position,
				Team:       identity.Team,
				Season:     identity.Season,
				SeasonType: identity.SeasonType,
				Week:       identity.Week,
			}
			row.AvgTimeToThrow, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "avg_time_to_throw"), "avg_time_to_throw", line)
			if err != nil {
				return NGSPassing{}, false, err
			}
			row.Aggressiveness, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "aggressiveness"), "aggressiveness", line)
			if err != nil {
				return NGSPassing{}, false, err
			}
			row.AvgIntendedAirYards, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "avg_intended_air_yards"), "avg_intended_air_yards", line)
			if err != nil {
				return NGSPassing{}, false, err
			}
			return row, true, nil
		},
	)
}

func parseNGSRushing(body io.Reader, season int) ([]NGSRushing, error) {
	return parseCSVWithOptional(
		body,
		nextGenIdentityColumns,
		nextGenRushingOptionalColumns,
		func(record []string, cols map[string]int, line int) (NGSRushing, bool, error) {
			identity, ok, err := parseNextGenRow(record, cols, line, season)
			if err != nil || !ok {
				return NGSRushing{}, false, err
			}
			row := NGSRushing{
				PlayerID:   identity.PlayerID,
				PlayerName: identity.PlayerName,
				Position:   identity.Position,
				Team:       identity.Team,
				Season:     identity.Season,
				SeasonType: identity.SeasonType,
				Week:       identity.Week,
			}
			row.StackedBoxPct, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "percent_attempts_gte_eight_defenders"),
				"percent_attempts_gte_eight_defenders",
				line,
			)
			if err != nil {
				return NGSRushing{}, false, err
			}
			row.RYOEPerAtt, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "rush_yards_over_expected_per_att"),
				"rush_yards_over_expected_per_att",
				line,
			)
			if err != nil {
				return NGSRushing{}, false, err
			}
			row.Efficiency, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "efficiency"), "efficiency", line)
			if err != nil {
				return NGSRushing{}, false, err
			}
			return row, true, nil
		},
	)
}

func parseNGSReceiving(body io.Reader, season int) ([]NGSReceiving, error) {
	return parseCSVWithOptional(
		body,
		nextGenIdentityColumns,
		nextGenReceivingOptionalColumns,
		func(record []string, cols map[string]int, line int) (NGSReceiving, bool, error) {
			identity, ok, err := parseNextGenRow(record, cols, line, season)
			if err != nil || !ok {
				return NGSReceiving{}, false, err
			}
			row := NGSReceiving{
				PlayerID:   identity.PlayerID,
				PlayerName: identity.PlayerName,
				Position:   identity.Position,
				Team:       identity.Team,
				Season:     identity.Season,
				SeasonType: identity.SeasonType,
				Week:       identity.Week,
			}
			row.AvgCushion, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "avg_cushion"), "avg_cushion", line)
			if err != nil {
				return NGSReceiving{}, false, err
			}
			row.AvgSeparation, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "avg_separation"), "avg_separation", line)
			if err != nil {
				return NGSReceiving{}, false, err
			}
			row.YACAboveExp, err = parseOptionalFloatPtr(
				optionalCell(record, cols, "avg_yac_above_expectation"), "avg_yac_above_expectation", line)
			if err != nil {
				return NGSReceiving{}, false, err
			}
			return row, true, nil
		},
	)
}
