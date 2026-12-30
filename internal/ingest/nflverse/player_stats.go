package nflverse

import (
	"context"
	"fmt"
	"io"
	"strings"
)

// PlayerWeek is one player's weekly usage and production from
// stats_player_week_{season}.csv.
type PlayerWeek struct {
	PlayerID       string // GSIS ID
	PlayerName     string
	Position       string
	Team           string // ESPN abbreviation
	Opponent       string // ESPN abbreviation
	Season         int
	SeasonType     int // 1 = pre, 2 = regular, 3 = postseason
	Week           int
	TargetShare    float64
	AirYardsShare  float64
	WOPR           float64
	PassingEPA     float64
	PassingCPOE    float64
	RushingEPA     float64
	ReceivingEPA   float64
	Targets        int
	Carries        int
	Attempts       int
	Receptions     int
	ReceivingYards int
	RushingYards   int
	PassingYards   int
	PassingTDs     int
	RushingTDs     int
	ReceivingTDs   int
	FGMade         int
	PATMade        int

	PassingAirYards      int
	PassingYAC           int
	PassingInterceptions int
	SacksSuffered        int
	Passing20            int
	Rushing20            int
	ReceivingAirYards    int
	ReceivingYAC         int
	Receiving20          int
	Receiving40          int
	DefSacks             float64
	DefQBHits            int
	DefTacklesSolo       int
	DefTackleAssists     int
}

var playerStatsColumns = []string{
	"player_id",
	"player_name",
	"player_display_name",
	"position",
	"team",
	"opponent_team",
	"season",
	"week",
	"season_type",
	"target_share",
	"air_yards_share",
	"wopr",
	"passing_epa",
	"rushing_epa",
	"receiving_epa",
	"targets",
	"carries",
	"attempts",
	"receptions",
	"receiving_yards",
	"rushing_yards",
	"passing_yards",
	"passing_tds",
	"rushing_tds",
	"receiving_tds",
	"fg_made",
	"pat_made",
}

var optionalPlayerStatsColumns = []string{
	"passing_cpoe",
	"passing_air_yards",
	"passing_yards_after_catch",
	"passing_interceptions",
	"sacks_suffered",
	"passing_20",
	"rushing_20",
	"receiving_air_yards",
	"receiving_yards_after_catch",
	"receiving_20",
	"receiving_40",
	"def_sacks",
	"def_qb_hits",
	"def_tackles_solo",
	"def_tackle_assists",
}

// PlayerStats fetches stats_player_week_{season}.csv and returns one PlayerWeek
// per usable row.
func (c *Client) PlayerStats(ctx context.Context, season int) ([]PlayerWeek, error) {
	if season <= 0 {
		return nil, fmt.Errorf("player stats: invalid season %d", season)
	}
	path := fmt.Sprintf("/stats_player/stats_player_week_%d.csv", season)
	resp, err := c.get(ctx, path)
	if err != nil {
		return nil, fmt.Errorf("player stats: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	rows, err := parsePlayerStats(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("player stats: %w", err)
	}
	return rows, nil
}

func parsePlayerStats(body io.Reader) ([]PlayerWeek, error) {
	return parseCSVWithOptional(body, playerStatsColumns, optionalPlayerStatsColumns, parsePlayerStatsRow)
}

func parsePlayerStatsRow(record []string, cols map[string]int, line int) (PlayerWeek, bool, error) {
	playerID := cell(record, cols, "player_id")
	teamRaw := cell(record, cols, "team")
	seasonRaw := cell(record, cols, "season")
	weekRaw := cell(record, cols, "week")
	seasonTypeRaw := cell(record, cols, "season_type")
	if playerID == "" || teamRaw == "" || seasonRaw == "" || weekRaw == "" || seasonTypeRaw == "" {
		return PlayerWeek{}, false, nil
	}

	season, err := parseInt(seasonRaw, "season", line)
	if err != nil {
		return PlayerWeek{}, false, err
	}
	week, err := parseInt(weekRaw, "week", line)
	if err != nil {
		return PlayerWeek{}, false, err
	}
	seasonType, err := parseSeasonType(seasonTypeRaw, "season_type", line)
	if err != nil {
		return PlayerWeek{}, false, err
	}

	playerName := cell(record, cols, "player_display_name")
	if playerName == "" {
		playerName = cell(record, cols, "player_name")
	}

	pw := PlayerWeek{
		PlayerID:   playerID,
		PlayerName: playerName,
		Position:   normalizePosition(cell(record, cols, "position")),
		Team:       mapTeam(teamRaw),
		Opponent:   mapTeam(cell(record, cols, "opponent_team")),
		Season:     season,
		SeasonType: seasonType,
		Week:       week,
	}

	floats := []struct {
		col string
		dst *float64
	}{
		{"target_share", &pw.TargetShare},
		{"air_yards_share", &pw.AirYardsShare},
		{"wopr", &pw.WOPR},
		{"passing_epa", &pw.PassingEPA},
		{"rushing_epa", &pw.RushingEPA},
		{"receiving_epa", &pw.ReceivingEPA},
	}
	for _, f := range floats {
		*f.dst, err = parseOptionalFloat(cell(record, cols, f.col), f.col, line)
		if err != nil {
			return PlayerWeek{}, false, err
		}
	}
	pw.PassingCPOE, err = parseOptionalFloat(optionalCell(record, cols, "passing_cpoe"), "passing_cpoe", line)
	if err != nil {
		return PlayerWeek{}, false, err
	}

	ints := []struct {
		col string
		dst *int
	}{
		{"targets", &pw.Targets},
		{"carries", &pw.Carries},
		{"attempts", &pw.Attempts},
		{"receptions", &pw.Receptions},
		{"receiving_yards", &pw.ReceivingYards},
		{"rushing_yards", &pw.RushingYards},
		{"passing_yards", &pw.PassingYards},
		{"passing_tds", &pw.PassingTDs},
		{"rushing_tds", &pw.RushingTDs},
		{"receiving_tds", &pw.ReceivingTDs},
		{"fg_made", &pw.FGMade},
		{"pat_made", &pw.PATMade},
	}
	for _, n := range ints {
		*n.dst, err = parseOptionalInt(cell(record, cols, n.col), n.col, line)
		if err != nil {
			return PlayerWeek{}, false, err
		}
	}

	optionalInts := []struct {
		col string
		dst *int
	}{
		{"passing_air_yards", &pw.PassingAirYards},
		{"passing_yards_after_catch", &pw.PassingYAC},
		{"passing_interceptions", &pw.PassingInterceptions},
		{"sacks_suffered", &pw.SacksSuffered},
		{"passing_20", &pw.Passing20},
		{"rushing_20", &pw.Rushing20},
		{"receiving_air_yards", &pw.ReceivingAirYards},
		{"receiving_yards_after_catch", &pw.ReceivingYAC},
		{"receiving_20", &pw.Receiving20},
		{"receiving_40", &pw.Receiving40},
		{"def_qb_hits", &pw.DefQBHits},
		{"def_tackles_solo", &pw.DefTacklesSolo},
		{"def_tackle_assists", &pw.DefTackleAssists},
	}
	for _, n := range optionalInts {
		*n.dst, err = parseOptionalInt(optionalCell(record, cols, n.col), n.col, line)
		if err != nil {
			return PlayerWeek{}, false, err
		}
	}
	pw.DefSacks, err = parseOptionalFloat(optionalCell(record, cols, "def_sacks"), "def_sacks", line)
	if err != nil {
		return PlayerWeek{}, false, err
	}

	return pw, true, nil
}

func normalizePosition(pos string) string {
	pos = strings.ToUpper(strings.TrimSpace(pos))
	switch pos {
	case "FB", "HB":
		return "RB"
	default:
		return pos
	}
}
