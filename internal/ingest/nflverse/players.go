package nflverse

import (
	"context"
	"fmt"
	"io"
)

const playersPath = "/players/players.csv"

// Player is one crosswalk row from nflverse's players.csv, mapping GSIS and
// PFR IDs to ESPN's athlete ID.
type Player struct {
	GSISID          string
	PFRID           string
	ESPNID          string
	DisplayName     string
	FirstName       string
	CommonFirstName string
	FootballName    string
	LastName        string
	LatestTeam      string // ESPN abbreviation, after mapping
	Position        string
	// LastSeason is the most recent season the player appears in, or 0 when
	// players.csv omits the column. Ingest uses it to drop retired players.
	LastSeason int
}

var playerColumns = []string{
	"gsis_id",
	"pfr_id",
	"espn_id",
	"display_name",
	"latest_team",
	"position",
}

var optionalPlayerColumns = []string{
	"first_name",
	"common_first_name",
	"football_name",
	"last_name",
	"last_season",
}

// Players fetches players.csv and returns one Player per row that carries both
// a GSIS ID and an ESPN ID.
func (c *Client) Players(ctx context.Context) ([]Player, error) {
	resp, err := c.get(ctx, playersPath)
	if err != nil {
		return nil, fmt.Errorf("players: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()

	players, err := parsePlayers(resp.Body)
	if err != nil {
		return nil, fmt.Errorf("players: %w", err)
	}
	return players, nil
}

func parsePlayers(body io.Reader) ([]Player, error) {
	return parseCSVWithOptional(
		body,
		playerColumns,
		optionalPlayerColumns,
		func(record []string, cols map[string]int, line int) (Player, bool, error) {
			gsisID := cell(record, cols, "gsis_id")
			espnID := cell(record, cols, "espn_id")
			if gsisID == "" || espnID == "" {
				return Player{}, false, nil
			}
			lastSeason, err := parseOptionalInt(
				optionalCell(record, cols, "last_season"),
				"last_season",
				line,
			)
			if err != nil {
				return Player{}, false, err
			}
			return Player{
				GSISID:          gsisID,
				PFRID:           cell(record, cols, "pfr_id"),
				ESPNID:          espnID,
				DisplayName:     cell(record, cols, "display_name"),
				FirstName:       optionalCell(record, cols, "first_name"),
				CommonFirstName: optionalCell(record, cols, "common_first_name"),
				FootballName:    optionalCell(record, cols, "football_name"),
				LastName:        optionalCell(record, cols, "last_name"),
				LatestTeam:      mapTeam(cell(record, cols, "latest_team")),
				Position:        cell(record, cols, "position"),
				LastSeason:      lastSeason,
			}, true, nil
		},
	)
}
