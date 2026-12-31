package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
)

// ShowcaseFixture describes one named phone-review fixture: the path to open,
// where its data came from, and the note the review output prints.
type ShowcaseFixture struct {
	Path       string     `json:"path"`
	Provenance Provenance `json:"provenance"`
	Note       string     `json:"note"`
}

// The two athletes behind the named research fixtures. Both are Cincinnati
// receivers on the featured week 9 game, so one set of showcase past games and
// one opponent-defense fixture support both pages.
const (
	showcaseCrowdedAthleteID = "4362628" // Ja'Marr Chase
	showcaseWideAthleteID    = "4239993" // Tee Higgins
	showcaseLine             = "74.5"
	showcaseSeason           = 2026
	showcaseSeasonType       = 2
	showcaseFeaturedWeek     = 9
)

// ShowcaseFixtures returns the named phone-review fixtures keyed by name. The
// paths, athlete IDs, and derived notes live here so the review command and the
// sandbox info route read one source of truth.
func ShowcaseFixtures() map[string]ShowcaseFixture {
	return map[string]ShowcaseFixture{
		"research-crowded": {
			Path:       showcasePlayerPath(showcaseCrowdedAthleteID),
			Provenance: Derived,
			Note: "Derived from the week 9 featured game and four seeded Bengals past games: " +
				"five moving weekly receiving-yard lines, mixed indoor and outdoor weather, " +
				"defense ranks, and correlated usage rows.",
		},
		"research-wide-markets": {
			Path:       showcasePlayerPath(showcaseWideAthleteID),
			Provenance: Derived,
			Note: "Derived from the week 9 featured game and four seeded Bengals past games, " +
				"with every canonical player prop key in the game log so the market strip scrolls " +
				"at phone widths.",
		},
	}
}

func showcasePlayerPath(athleteID string) string {
	return "/build/players/" + athleteID + "?market=" + market.RecYds + "&line=" + showcaseLine
}

type showcaseGameSpec struct {
	id          string
	weekNum     int
	awayTeam    string
	homeTeam    string
	awayName    string
	homeName    string
	awayESPNID  string
	homeESPNID  string
	awayScore   int
	homeScore   int
	indoor      bool
	tempF       float64
	windMPH     float64
	windGustMPH float64
	precipIN    float64
	kickoff     time.Time
}

func showcaseGames() []showcaseGameSpec {
	return []showcaseGameSpec{
		{
			id:       "sandbox-showcase-w5",
			weekNum:  5,
			awayTeam: "CIN", homeTeam: "CLE",
			awayName: "Cincinnati Bengals", homeName: "Cleveland Browns",
			awayESPNID: "4", homeESPNID: "5",
			awayScore: 24, homeScore: 17,
			tempF: 58, windMPH: 12, windGustMPH: 20, precipIN: 0,
			kickoff: time.Date(2026, time.October, 11, 17, 0, 0, 0, time.UTC),
		},
		{
			id:       "sandbox-showcase-w6",
			weekNum:  6,
			awayTeam: "BAL", homeTeam: "CIN",
			awayName: "Baltimore Ravens", homeName: "Cincinnati Bengals",
			awayESPNID: "33", homeESPNID: "4",
			awayScore: 20, homeScore: 27,
			tempF: 47, windMPH: 16, windGustMPH: 24, precipIN: 0.02,
			kickoff: time.Date(2026, time.October, 18, 17, 0, 0, 0, time.UTC),
		},
		{
			id:       "sandbox-showcase-w7",
			weekNum:  7,
			awayTeam: "CIN", homeTeam: "LV",
			awayName: "Cincinnati Bengals", homeName: "Las Vegas Raiders",
			awayESPNID: "4", homeESPNID: "13",
			awayScore: 28, homeScore: 21,
			indoor:  true,
			kickoff: time.Date(2026, time.October, 25, 17, 0, 0, 0, time.UTC),
		},
		{
			id:       "sandbox-showcase-w8",
			weekNum:  8,
			awayTeam: "CHI", homeTeam: "CIN",
			awayName: "Chicago Bears", homeName: "Cincinnati Bengals",
			awayESPNID: "3", homeESPNID: "4",
			awayScore: 21, homeScore: 24,
			tempF: 41, windMPH: 9, windGustMPH: 16, precipIN: 0,
			kickoff: time.Date(2026, time.November, 1, 17, 0, 0, 0, time.UTC),
		},
	}
}

type showcaseAthleteSpec struct {
	athleteID  string
	name       string
	jersey     string
	headshot   string
	recYds     []float64 // most recent first: weeks 9, 8, 7, 6, 5
	markets    map[string][]float64
	lineValues [5]float64 // weeks 5, 6, 7, 8, 9
}

func showcaseAthletes() []showcaseAthleteSpec {
	return []showcaseAthleteSpec{
		{
			athleteID: showcaseCrowdedAthleteID,
			name:      "Ja'Marr Chase",
			jersey:    "1",
			headshot:  "https://a.espncdn.com/i/headshots/nfl/players/full/4362628.png",
			recYds:    []float64{155, 74.5, 88, 63, 101},
			markets: map[string][]float64{
				market.RecYds:     {155, 74.5, 88, 63, 101},
				market.Receptions: {10, 6, 7, 4, 8},
				market.Targets:    {12, 9, 10, 6, 11},
				market.LongestRec: {55, 24, 38, 19, 44},
				market.RecTDs:     {1, 0, 1, 0, 1},
				market.AnytimeTD:  {1, 0, 1, 0, 1},
				market.RushRecYds: {155, 74.5, 88, 63, 101},
			},
			lineValues: [5]float64{69.5, 65.5, 71.5, 74.5, 79.5},
		},
		{
			athleteID:  showcaseWideAthleteID,
			name:       "Tee Higgins",
			jersey:     "5",
			headshot:   "https://a.espncdn.com/i/headshots/nfl/players/full/4239993.png",
			recYds:     []float64{32, 74.5, 91, 55, 82},
			markets:    showcaseWideMarkets(),
			lineValues: [5]float64{72.5, 66.5, 70.5, 74.5, 68.5},
		},
	}
}

// showcaseWideMarkets fills every canonical player prop key with five aligned
// values so the wide-markets fixture's strip overflows at phone width.
func showcaseWideMarkets() map[string][]float64 {
	out := make(map[string][]float64, len(market.PlayerPropIDs()))
	for _, id := range market.PlayerPropIDs() {
		out[id] = []float64{1, 1, 1, 1, 1}
	}
	out[market.RecYds] = []float64{32, 74.5, 91, 55, 82}
	out[market.Receptions] = []float64{5, 6, 8, 4, 6}
	out[market.Targets] = []float64{6, 9, 11, 7, 8}
	out[market.RecTDs] = []float64{2, 0, 1, 0, 1}
	out[market.AnytimeTD] = []float64{1, 0, 1, 0, 1}
	out[market.LongestRec] = []float64{14, 28, 41, 22, 35}
	out[market.RushRecYds] = []float64{32, 74.5, 91, 55, 82}
	return out
}

func showcaseGameLogEntries() []espn.GameLogEntry {
	return []espn.GameLogEntry{
		{
			EventID: FeaturedGameID, Week: showcaseFeaturedWeek, Opponent: "ATL",
			AtVs: "@", Result: "W", Score: "34-17",
		},
		{
			EventID: "sandbox-showcase-w8", Week: 8, Opponent: "CHI",
			AtVs: "vs", Result: "W", Score: "24-21",
		},
		{
			EventID: "sandbox-showcase-w7", Week: 7, Opponent: "LV",
			AtVs: "@", Result: "W", Score: "28-21",
		},
		{
			EventID: "sandbox-showcase-w6", Week: 6, Opponent: "BAL",
			AtVs: "vs", Result: "W", Score: "27-20",
		},
		{
			EventID: "sandbox-showcase-w5", Week: 5, Opponent: "CLE",
			AtVs: "@", Result: "W", Score: "24-17",
		},
	}
}

// SeedResearchShowcase writes the derived research showcase rows through the
// ordinary store methods. It runs at the end of rebuildMorning so boot, reset,
// and every stage carry the same five-bar player pages without adding registry
// fixtures, odds, archives, or sync-state rows.
func SeedResearchShowcase(ctx context.Context, store *db.Store) error {
	if store == nil {
		return errors.New("seed research showcase: no store")
	}
	updatedAt := MorningTime()

	games := showcaseGames()
	for _, g := range games {
		weekID := db.WeekID(showcaseSeason, showcaseSeasonType, g.weekNum)
		if _, err := store.WeekByID(ctx, weekID); err != nil {
			return fmt.Errorf("seed research showcase: week %d: %w", g.weekNum, err)
		}
		if _, err := store.UpsertGame(ctx, db.Game{
			ID:         g.id,
			WeekID:     weekID,
			AwayTeam:   g.awayTeam,
			HomeTeam:   g.homeTeam,
			AwayName:   g.awayName,
			HomeName:   g.homeName,
			AwayESPNID: g.awayESPNID,
			HomeESPNID: g.homeESPNID,
			AwayScore:  new(g.awayScore),
			HomeScore:  new(g.homeScore),
			Kickoff:    g.kickoff,
			Status:     db.GameFinal,
			Indoor:     g.indoor,
		}); err != nil {
			return fmt.Errorf("seed research showcase game %s: %w", g.id, err)
		}
		if !g.indoor {
			if _, err := store.SetGameWeather(
				ctx, g.id, g.tempF, g.windMPH, g.windGustMPH, g.precipIN, updatedAt,
			); err != nil {
				return fmt.Errorf("seed research showcase weather %s: %w", g.id, err)
			}
		}
	}

	athletes := showcaseAthletes()
	gameIDs := []string{
		"sandbox-showcase-w5",
		"sandbox-showcase-w6",
		"sandbox-showcase-w7",
		"sandbox-showcase-w8",
		FeaturedGameID,
	}
	rosters := make([]db.RosterPlayer, 0, len(athletes))
	for _, athlete := range athletes {
		rosters = append(rosters, db.RosterPlayer{
			AthleteID:   athlete.athleteID,
			Team:        "CIN",
			ESPNTeamID:  "4",
			FullName:    athlete.name,
			NormName:    db.NormalizePlayerName(athlete.name),
			Position:    "WR",
			Jersey:      athlete.jersey,
			HeadshotURL: athlete.headshot,
			UpdatedAt:   updatedAt,
		})
	}
	if err := store.UpsertRosterPlayers(ctx, rosters); err != nil {
		return fmt.Errorf("seed research showcase rosters: %w", err)
	}

	entries := showcaseGameLogEntries()
	gamesJSON, err := json.Marshal(entries)
	if err != nil {
		return fmt.Errorf("seed research showcase game entries: %w", err)
	}
	for _, athlete := range athletes {
		statsJSON, err := json.Marshal(athlete.markets)
		if err != nil {
			return fmt.Errorf("seed research showcase %s stats: %w", athlete.name, err)
		}
		if err := store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
			AthleteID:   athlete.athleteID,
			GamesPlayed: len(entries),
			StatsJSON:   string(statsJSON),
			GamesJSON:   string(gamesJSON),
			UpdatedAt:   updatedAt,
		}); err != nil {
			return fmt.Errorf("seed research showcase %s game log: %w", athlete.name, err)
		}
	}

	var lines []db.HistoricalLine
	for _, athlete := range athletes {
		for i, gameID := range gameIDs {
			line := athlete.lineValues[i]
			dk := line
			fd := line
			if athlete.athleteID == showcaseCrowdedAthleteID {
				switch i {
				case 0:
					fd += 1.0
				case 1:
					fd += 1.0
				case 2:
					dk -= 1.0
					fd += 1.0
				case 4:
					fd += 1.0
				}
			} else {
				switch i {
				case 0:
					dk -= 0.5
					fd += 0.5
				case 1:
					fd += 1.0
				case 2:
					dk -= 1.0
				case 4:
					dk -= 0.5
					fd += 0.5
				}
			}
			captured := showcaseGameKickoff(games, i).Add(-2 * time.Hour)
			lines = append(lines, db.HistoricalLine{
				GameID:     gameID,
				MarketType: market.RecYds,
				Team:       "CIN",
				PlayerID:   athlete.athleteID,
				PlayerName: athlete.name,
				Line:       line,
				DKLine:     &dk,
				FDLine:     &fd,
				CapturedAt: captured,
			})
		}
	}
	if _, err := store.UpsertHistoricalLines(ctx, lines); err != nil {
		return fmt.Errorf("seed research showcase historical lines: %w", err)
	}

	playerWeeks := showcasePlayerWeeks(updatedAt)
	if _, err := store.UpsertNFLversePlayerWeeks(ctx, playerWeeks); err != nil {
		return fmt.Errorf("seed research showcase nflverse player weeks: %w", err)
	}
	return nil
}

func showcaseGameKickoff(games []showcaseGameSpec, index int) time.Time {
	if index < len(games) {
		return games[index].kickoff
	}
	return MorningTime()
}

func showcasePlayerWeeks(updatedAt time.Time) []db.NFLversePlayerWeek {
	rows := make([]db.NFLversePlayerWeek, 0, 15)
	rows = append(rows, showcaseAthleteWeeks(showcaseCrowdedAthleteID, "Ja'Marr Chase", updatedAt)...)
	rows = append(rows, showcaseAthleteWeeks(showcaseWideAthleteID, "Tee Higgins", updatedAt)...)
	rows = append(rows, showcaseOpponentWeeks(updatedAt)...)
	return rows
}

func showcaseAthleteWeeks(athleteID, name string, updatedAt time.Time) []db.NFLversePlayerWeek {
	type weekLine struct {
		week        int
		opponent    string
		recYds      int
		targets     int
		receptions  int
		recTDs      int
		offensePct  float64
		targetShare float64
		airYardsPct float64
		wopr        float64
		recAirYards int
		recYAC      int
		rec20       int
		expRecYds   float64
		totalEPA    float64
		rzOpps      int
		separation  float64
		yacAboveExp float64
	}
	var lines []weekLine
	if athleteID == showcaseCrowdedAthleteID {
		lines = []weekLine{
			{5, "CLE", 101, 11, 8, 1, 0.86, 0.29, 0.38, 0.78, 98, 42, 2, 88, 12.4, 2, 2.8, 4.2},
			{6, "BAL", 63, 6, 4, 0, 0.80, 0.22, 0.30, 0.62, 74, 19, 0, 82, 4.1, 1, 2.1, -1.3},
			{7, "LV", 88, 10, 7, 1, 0.88, 0.31, 0.41, 0.82, 109, 31, 2, 79, 9.8, 2, 3.1, 2.5},
			{8, "CHI", 74, 9, 6, 0, 0.84, 0.27, 0.35, 0.72, 86, 27, 1, 77, 6.2, 1, 2.5, 0.8},
			{9, "ATL", 155, 12, 10, 1, 0.91, 0.34, 0.44, 0.86, 142, 61, 3, 92, 16.5, 3, 3.4, 5.6},
		}
	} else {
		lines = []weekLine{
			{5, "CLE", 82, 8, 6, 0, 0.78, 0.23, 0.31, 0.64, 88, 28, 1, 70, 7.6, 1, 2.7, 1.4},
			{6, "BAL", 55, 7, 4, 1, 0.74, 0.21, 0.28, 0.58, 66, 17, 0, 62, 3.5, 1, 2.2, -1.0},
			{7, "LV", 91, 11, 8, 1, 0.82, 0.28, 0.37, 0.74, 104, 33, 2, 74, 10.2, 2, 3.0, 1.9},
			{8, "CHI", 74, 9, 6, 0, 0.76, 0.24, 0.32, 0.66, 82, 26, 1, 68, 5.4, 1, 2.4, 0.5},
			{9, "ATL", 32, 6, 5, 2, 0.69, 0.18, 0.24, 0.48, 41, 11, 0, 59, 2.7, 2, 1.9, -2.1},
		}
	}
	out := make([]db.NFLversePlayerWeek, 0, len(lines))
	for _, l := range lines {
		out = append(out, db.NFLversePlayerWeek{
			ESPNID: athleteID, Season: showcaseSeason, SeasonType: showcaseSeasonType,
			WeekNum: l.week, Team: "CIN", Opponent: l.opponent, PlayerName: name,
			Position: "WR", OffenseSnaps: 58, OffensePct: l.offensePct,
			TargetShare: l.targetShare, AirYardsShare: l.airYardsPct, WOPR: l.wopr,
			Targets: l.targets, Receptions: l.receptions, RecYds: l.recYds,
			RecTDs: l.recTDs, TotalEPA: l.totalEPA, RZOpps: l.rzOpps,
			ExpRecYds: l.expRecYds, ExpReceptions: float64(l.receptions),
			ExpRecTDs: float64(l.recTDs), RecAirYards: l.recAirYards, RecYAC: l.recYAC,
			Rec20: l.rec20, NGSAvgSeparation: new(l.separation), NGSYACAboveExp: new(l.yacAboveExp),
			UpdatedAt: updatedAt,
		})
	}
	return out
}

// showcaseOpponentWeeks seeds one opposing receiver per week facing Atlanta,
// giving the opponent-defense chart five bars and the position rank an Atlanta
// sample across the same weeks as the player chart.
func showcaseOpponentWeeks(updatedAt time.Time) []db.NFLversePlayerWeek {
	specs := []struct {
		week       int
		team       string
		name       string
		recYds     int
		targets    int
		receptions int
		recTDs     int
	}{
		{5, "CLE", "Jerry Jeudy", 78, 9, 6, 1},
		{6, "BAL", "Zay Flowers", 64, 8, 5, 0},
		{7, "LV", "Davante Adams", 92, 11, 7, 1},
		{8, "CHI", "DJ Moore", 59, 7, 5, 0},
		{9, "CIN", "Andrei Iosivas", 44, 6, 4, 1},
	}
	out := make([]db.NFLversePlayerWeek, 0, len(specs))
	for _, s := range specs {
		separation := 2.4
		yacAboveExp := 0.6
		out = append(out, db.NFLversePlayerWeek{
			ESPNID: "showcase-opp-wr-" + strconv.Itoa(s.week),
			Season: showcaseSeason, SeasonType: showcaseSeasonType,
			WeekNum: s.week, Team: s.team, Opponent: "ATL", PlayerName: s.name,
			Position: "WR", OffenseSnaps: 52, OffensePct: 0.77,
			TargetShare: 0.24, AirYardsShare: 0.33, WOPR: 0.68,
			Targets: s.targets, Receptions: s.receptions, RecYds: s.recYds,
			RecTDs: s.recTDs, TotalEPA: 6.8, RZOpps: 1,
			ExpRecYds: float64(s.recYds) * 0.9, ExpReceptions: float64(s.receptions),
			ExpRecTDs: float64(s.recTDs), RecAirYards: s.recYds + 8,
			RecYAC: s.recYds / 3, Rec20: max(0, s.recYds/40),
			NGSAvgSeparation: &separation, NGSYACAboveExp: &yacAboveExp,
			UpdatedAt: updatedAt,
		})
	}
	return out
}
