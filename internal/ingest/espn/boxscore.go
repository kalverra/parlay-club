package espn

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"net/url"
	"strings"
)

// BoxScore holds per-player game stats parsed from ESPN's /summary endpoint.
// When HasStats is false, ESPN did not return player box score groups (e.g. an
// empty or unpopulated feed), which callers must treat as missing data rather
// than DNP.
type BoxScore struct {
	Completed bool
	HasStats  bool
	Players   []PlayerBoxStats
	Plays     []Play
}

// Play holds one non-administrative play parsed from ESPN's /summary drives.
type Play struct {
	ID          string
	Period      int
	Clock       string
	Text        string
	Type        string
	TeamAbbrev  string
	Yards       int
	ScoringPlay bool
	Turnover    bool
}

// PlayerBoxStats holds one player's combined box score across all stat groups
// they appeared in. Missing categories default to 0.
type PlayerBoxStats struct {
	PlayerID    string
	DisplayName string
	TeamAbbrev  string
	Passing     PassingStats
	Rushing     RushingStats
	Receiving   ReceivingStats
	OtherTDs    int
	Kicking     KickingStats
	Defense     DefensiveStats
}

// PassingStats holds passing box score totals for one player.
type PassingStats struct {
	Completions     int
	PassingAttempts int
	PassingYards    int
	PassingTDs      int
	Interceptions   int
}

// RushingStats holds rushing box score totals for one player.
type RushingStats struct {
	RushingAttempts int
	RushingYards    int
	RushingTDs      int
	LongRushing     int
}

// ReceivingStats holds receiving box score totals for one player.
type ReceivingStats struct {
	Receptions     int
	Targets        int
	ReceivingYards int
	ReceivingTDs   int
	LongReception  int
}

// DefensiveStats holds defensive box score totals for one player.
type DefensiveStats struct {
	Sacks        float64
	SoloTackles  int
	TotalTackles int
}

// KickingStats holds kicking box score totals for one player.
type KickingStats struct {
	FieldGoalsMade     int
	ExtraPointsMade    int
	TotalKickingPoints int
}

type rawSummaryBoxScore struct {
	Header struct {
		Competitions []struct {
			Status struct {
				Type struct {
					Completed bool `json:"completed"`
				} `json:"type"`
			} `json:"status"`
		} `json:"competitions"`
	} `json:"header"`
	Boxscore struct {
		Players []rawBoxTeamPlayers `json:"players"`
	} `json:"boxscore"`
	Drives rawSummaryDrives `json:"drives"`
}

type rawSummaryDrives struct {
	Previous []rawSummaryDrive `json:"previous"`
	Current  *rawSummaryDrive  `json:"current"`
}

type rawSummaryDrive struct {
	Team struct {
		Abbreviation string `json:"abbreviation"`
	} `json:"team"`
	Plays []rawSummaryPlay `json:"plays"`
}

type rawSummaryPlay struct {
	ID   string `json:"id"`
	Type struct {
		Text string `json:"text"`
	} `json:"type"`
	Text   string `json:"text"`
	Period struct {
		Number int `json:"number"`
	} `json:"period"`
	Clock struct {
		DisplayValue string `json:"displayValue"`
	} `json:"clock"`
	StatYardage int  `json:"statYardage"`
	ScoringPlay bool `json:"scoringPlay"`
	IsTurnover  bool `json:"isTurnover"`
}

type rawBoxTeamPlayers struct {
	Team struct {
		Abbreviation string `json:"abbreviation"`
	} `json:"team"`
	Statistics []rawBoxStatGroup `json:"statistics"`
}

type rawBoxStatGroup struct {
	Name     string   `json:"name"`
	Keys     []string `json:"keys"`
	Athletes []struct {
		Athlete struct {
			ID          string `json:"id"`
			DisplayName string `json:"displayName"`
		} `json:"athlete"`
		Stats []string `json:"stats"`
	} `json:"athletes"`
}

// BoxScore fetches GET /summary?event={eventID} and parses boxscore.players[]
// by key name.
func (c *Client) BoxScore(ctx context.Context, eventID string) (BoxScore, error) {
	var raw rawSummaryBoxScore
	query := url.Values{"event": {eventID}}
	if err := c.get(ctx, "/summary", query, &raw); err != nil {
		return BoxScore{}, fmt.Errorf("boxscore %s: %w", eventID, err)
	}
	return parseBoxScore(raw), nil
}

// ParseBoxScoreJSON decodes raw ESPN /summary JSON into a BoxScore.
func ParseBoxScoreJSON(raw []byte) (BoxScore, error) {
	var parsed rawSummaryBoxScore
	if err := json.Unmarshal(raw, &parsed); err != nil {
		return BoxScore{}, fmt.Errorf("parse boxscore json: %w", err)
	}
	return parseBoxScore(parsed), nil
}

func parseBoxScore(raw rawSummaryBoxScore) BoxScore {
	completed := false
	if len(raw.Header.Competitions) > 0 {
		completed = raw.Header.Competitions[0].Status.Type.Completed
	}

	plays := parsePlays(raw.Drives)
	hasStats := len(raw.Boxscore.Players) > 0
	if !hasStats {
		return BoxScore{
			Completed: completed,
			HasStats:  false,
			Plays:     plays,
		}
	}

	byKey := make(map[string]*PlayerBoxStats)
	order := make([]string, 0)

	getOrCreate := func(id, name, team string) *PlayerBoxStats {
		key := id
		if key == "" {
			key = team + ":" + strings.ToLower(strings.TrimSpace(name))
		}
		if existing, ok := byKey[key]; ok {
			if existing.DisplayName == "" {
				existing.DisplayName = name
			}
			if existing.TeamAbbrev == "" {
				existing.TeamAbbrev = team
			}
			return existing
		}
		p := &PlayerBoxStats{
			PlayerID:    id,
			DisplayName: name,
			TeamAbbrev:  team,
		}
		byKey[key] = p
		order = append(order, key)
		return p
	}

	for _, teamBlock := range raw.Boxscore.Players {
		teamAbbrev := strings.TrimSpace(teamBlock.Team.Abbreviation)
		for _, group := range teamBlock.Statistics {
			applyStatGroup(group, teamAbbrev, getOrCreate)
		}
	}

	players := make([]PlayerBoxStats, 0, len(order))
	for _, key := range order {
		players = append(players, *byKey[key])
	}

	return BoxScore{
		Completed: completed,
		HasStats:  true,
		Players:   players,
		Plays:     plays,
	}
}

var administrativePlayTypes = map[string]bool{
	"coin toss":          true,
	"end of game":        true,
	"end of half":        true,
	"end of overtime":    true,
	"end period":         true,
	"injury timeout":     true,
	"official timeout":   true,
	"timeout":            true,
	"two-minute warning": true,
}

func isAdministrativePlay(playType string) bool {
	return administrativePlayTypes[strings.ToLower(strings.TrimSpace(playType))]
}

func parsePlays(drives rawSummaryDrives) []Play {
	count := len(drives.Previous)
	if drives.Current != nil {
		count++
	}
	if count == 0 {
		return nil
	}

	allDrives := make([]rawSummaryDrive, 0, count)
	allDrives = append(allDrives, drives.Previous...)
	if drives.Current != nil {
		allDrives = append(allDrives, *drives.Current)
	}

	var plays []Play
	seen := make(map[string]bool)
	for _, drive := range allDrives {
		teamAbbrev := strings.TrimSpace(drive.Team.Abbreviation)
		for _, rawPlay := range drive.Plays {
			text := strings.TrimSpace(rawPlay.Text)
			playType := strings.TrimSpace(rawPlay.Type.Text)
			if text == "" || isAdministrativePlay(playType) {
				continue
			}
			id := strings.TrimSpace(rawPlay.ID)
			if id != "" {
				if seen[id] {
					continue
				}
				seen[id] = true
			}
			plays = append(plays, Play{
				ID:          id,
				Period:      rawPlay.Period.Number,
				Clock:       strings.TrimSpace(rawPlay.Clock.DisplayValue),
				Text:        text,
				Type:        playType,
				TeamAbbrev:  teamAbbrev,
				Yards:       rawPlay.StatYardage,
				ScoringPlay: rawPlay.ScoringPlay,
				Turnover:    rawPlay.IsTurnover,
			})
		}
	}
	return plays
}

func applyStatGroup(group rawBoxStatGroup, teamAbbrev string, getOrCreate func(id, name, team string) *PlayerBoxStats) {
	groupName := strings.ToLower(strings.TrimSpace(group.Name))
	hasTotalKickingPts := false
	isKickingGroup := groupName == "kicking"
	for _, k := range group.Keys {
		if k == "totalKickingPoints" {
			hasTotalKickingPts = true
		}
		if k == "fieldGoalsMade/fieldGoalAttempts" || k == "fieldGoalsMade-fieldGoalAttempts" ||
			k == "fieldGoalsMade" || k == "extraPointsMade/extraPointAttempts" ||
			k == "extraPointsMade-extraPointAttempts" || k == "extraPointsMade" {
			isKickingGroup = true
		}
	}

	for _, row := range group.Athletes {
		id := strings.TrimSpace(row.Athlete.ID)
		name := strings.TrimSpace(row.Athlete.DisplayName)
		if id == "" && name == "" {
			continue
		}
		p := getOrCreate(id, name, teamAbbrev)
		for i, key := range group.Keys {
			if i >= len(row.Stats) {
				break
			}
			applyBoxKey(p, groupName, key, row.Stats[i])
		}
		if isKickingGroup && !hasTotalKickingPts {
			p.Kicking.TotalKickingPoints = p.Kicking.FieldGoalsMade*3 + p.Kicking.ExtraPointsMade
		}
	}
}

func applyBoxKey(p *PlayerBoxStats, groupName, key, val string) {
	switch key {
	case "completions/passingAttempts", "completions-passingAttempts":
		p.Passing.Completions, p.Passing.PassingAttempts = parseSlashPair(val)
	case "passingYards":
		p.Passing.PassingYards = parseBoxInt(val)
	case "passingTouchdowns":
		p.Passing.PassingTDs = parseBoxInt(val)
	case "interceptions":
		if groupName == "passing" {
			p.Passing.Interceptions = parseBoxInt(val)
		}
	case "rushingAttempts":
		p.Rushing.RushingAttempts = parseBoxInt(val)
	case "rushingYards":
		p.Rushing.RushingYards = parseBoxInt(val)
	case "rushingTouchdowns":
		p.Rushing.RushingTDs = parseBoxInt(val)
	case "longRushing":
		p.Rushing.LongRushing = parseBoxInt(val)
	case "receptions":
		p.Receiving.Receptions = parseBoxInt(val)
	case "receivingTargets":
		p.Receiving.Targets = parseBoxInt(val)
	case "receivingYards":
		p.Receiving.ReceivingYards = parseBoxInt(val)
	case "receivingTouchdowns":
		p.Receiving.ReceivingTDs = parseBoxInt(val)
	case "longReception":
		p.Receiving.LongReception = parseBoxInt(val)
	case "sacks":
		if groupName == "defensive" {
			p.Defense.Sacks = parseStat(val)
		}
	case "soloTackles":
		if groupName == "defensive" {
			p.Defense.SoloTackles = parseBoxInt(val)
		}
	case "totalTackles":
		if groupName == "defensive" {
			p.Defense.TotalTackles = parseBoxInt(val)
		}
	case "kickReturnTouchdowns", "puntReturnTouchdowns", "returnTouchdowns",
		"interceptionTouchdowns", "defensiveTouchdowns":
		p.OtherTDs += parseBoxInt(val)
	case "fieldGoalsMade/fieldGoalAttempts", "fieldGoalsMade-fieldGoalAttempts", "fieldGoalsMade":
		p.Kicking.FieldGoalsMade = int(math.Round(parseMadeAttempts(val)))
	case "extraPointsMade/extraPointAttempts", "extraPointsMade-extraPointAttempts", "extraPointsMade":
		p.Kicking.ExtraPointsMade = int(math.Round(parseMadeAttempts(val)))
	case "totalKickingPoints":
		p.Kicking.TotalKickingPoints = parseBoxInt(val)
	}
}

func parseSlashPair(s string) (int, int) {
	s = strings.TrimSpace(strings.ReplaceAll(s, ",", ""))
	if s == "" || s == "-" {
		return 0, 0
	}
	idx := strings.IndexAny(s, "/-")
	if idx < 0 {
		return parseBoxInt(s), 0
	}
	return parseBoxInt(s[:idx]), parseBoxInt(s[idx+1:])
}

func parseBoxInt(s string) int {
	return int(math.Round(parseStat(s)))
}
