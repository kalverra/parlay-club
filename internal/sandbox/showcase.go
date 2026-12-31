package sandbox

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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

// showcaseFeaturedKickoff is Cincinnati at Atlanta's week 9 kickoff, matching
// the replayed scoreboard fixture. The showcase anchors the featured game's
// pregame line capture to it rather than to a position in the past-game list.
var showcaseFeaturedKickoff = time.Date(2026, time.November, 8, 14, 30, 0, 0, time.UTC)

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
	athleteID string
	name      string
	jersey    string
	headshot  string
	// markets holds most recent first: weeks 9, 8, 7, 6, 5.
	markets map[string][]float64
	// lineValues holds the weekly comparison line keyed by week number.
	lineValues map[int]float64
}

func showcaseAthletes() []showcaseAthleteSpec {
	return []showcaseAthleteSpec{
		{
			athleteID: showcaseCrowdedAthleteID,
			name:      "Ja'Marr Chase",
			jersey:    "1",
			headshot:  "https://a.espncdn.com/i/headshots/nfl/players/full/4362628.png",
			markets: map[string][]float64{
				market.RecYds:     {155, 74.5, 88, 63, 101},
				market.Receptions: {10, 6, 7, 4, 8},
				market.Targets:    {12, 9, 10, 6, 11},
				market.LongestRec: {55, 24, 38, 19, 44},
				market.RecTDs:     {1, 0, 1, 0, 1},
				market.AnytimeTD:  {1, 0, 1, 0, 1},
				market.RushRecYds: {155, 74.5, 88, 63, 101},
			},
			lineValues: map[int]float64{5: 69.5, 6: 65.5, 7: 71.5, 8: 74.5, 9: 79.5},
		},
		{
			athleteID:  showcaseWideAthleteID,
			name:       "Tee Higgins",
			jersey:     "5",
			headshot:   "https://a.espncdn.com/i/headshots/nfl/players/full/4239993.png",
			markets:    showcaseWideMarkets(),
			lineValues: map[int]float64{5: 72.5, 6: 66.5, 7: 70.5, 8: 74.5, 9: 68.5},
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

// showcaseGameLogEntries builds the most-recent-first game log from the same
// showcaseGames list that seeds the games, with the featured week 9 game first.
func showcaseGameLogEntries(games []showcaseGameSpec) []espn.GameLogEntry {
	entries := make([]espn.GameLogEntry, 0, len(games)+1)
	entries = append(entries, espn.GameLogEntry{
		EventID: FeaturedGameID, Week: showcaseFeaturedWeek, Opponent: "ATL",
		AtVs: "@", Result: "W", Score: "34-17",
	})
	for _, g := range slices.Backward(games) {
		opponent, atVs := g.awayTeam, "vs"
		cinScore, opponentScore := g.homeScore, g.awayScore
		if g.awayTeam == "CIN" {
			opponent, atVs = g.homeTeam, "@"
			cinScore, opponentScore = g.awayScore, g.homeScore
		}
		entries = append(entries, espn.GameLogEntry{
			EventID: g.id, Week: g.weekNum, Opponent: opponent,
			AtVs: atVs, Result: "W",
			Score: strconv.Itoa(cinScore) + "-" + strconv.Itoa(opponentScore),
		})
	}
	return entries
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
	type showcaseGameRef struct {
		id      string
		week    int
		kickoff time.Time
	}
	refs := make([]showcaseGameRef, 0, len(games)+1)
	for _, g := range games {
		refs = append(refs, showcaseGameRef{id: g.id, week: g.weekNum, kickoff: g.kickoff})
	}
	refs = append(refs, showcaseGameRef{
		id:      FeaturedGameID,
		week:    showcaseFeaturedWeek,
		kickoff: showcaseFeaturedKickoff,
	})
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

	entries := showcaseGameLogEntries(games)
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
		for _, ref := range refs {
			line, ok := athlete.lineValues[ref.week]
			if !ok {
				return fmt.Errorf("seed research showcase %s: no line for week %d",
					athlete.name, ref.week)
			}
			dk := line
			fd := line
			if athlete.athleteID == showcaseCrowdedAthleteID {
				switch ref.week {
				case 5:
					fd += 1.0
				case 6:
					fd += 1.0
				case 7:
					dk -= 1.0
					fd += 1.0
				case showcaseFeaturedWeek:
					fd += 1.0
				}
			} else {
				switch ref.week {
				case 5:
					dk -= 0.5
					fd += 0.5
				case 6:
					fd += 1.0
				case 7:
					dk -= 1.0
				case showcaseFeaturedWeek:
					dk -= 0.5
					fd += 0.5
				}
			}
			captured := ref.kickoff.Add(-2 * time.Hour)
			lines = append(lines, db.HistoricalLine{
				GameID:     ref.id,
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
			{
				week: 5, opponent: "CLE", recYds: 101, targets: 11, receptions: 8, recTDs: 1,
				offensePct: 0.86, targetShare: 0.29, airYardsPct: 0.38, wopr: 0.78,
				recAirYards: 98, recYAC: 42, rec20: 2, expRecYds: 88, totalEPA: 12.4,
				rzOpps: 2, separation: 2.8, yacAboveExp: 4.2,
			},
			{
				week: 6, opponent: "BAL", recYds: 63, targets: 6, receptions: 4, recTDs: 0,
				offensePct: 0.80, targetShare: 0.22, airYardsPct: 0.30, wopr: 0.62,
				recAirYards: 74, recYAC: 19, rec20: 0, expRecYds: 82, totalEPA: 4.1,
				rzOpps: 1, separation: 2.1, yacAboveExp: -1.3,
			},
			{
				week: 7, opponent: "LV", recYds: 88, targets: 10, receptions: 7, recTDs: 1,
				offensePct: 0.88, targetShare: 0.31, airYardsPct: 0.41, wopr: 0.82,
				recAirYards: 109, recYAC: 31, rec20: 2, expRecYds: 79, totalEPA: 9.8,
				rzOpps: 2, separation: 3.1, yacAboveExp: 2.5,
			},
			{
				week: 8, opponent: "CHI", recYds: 74, targets: 9, receptions: 6, recTDs: 0,
				offensePct: 0.84, targetShare: 0.27, airYardsPct: 0.35, wopr: 0.72,
				recAirYards: 86, recYAC: 27, rec20: 1, expRecYds: 77, totalEPA: 6.2,
				rzOpps: 1, separation: 2.5, yacAboveExp: 0.8,
			},
			{
				week: 9, opponent: "ATL", recYds: 155, targets: 12, receptions: 10, recTDs: 1,
				offensePct: 0.91, targetShare: 0.34, airYardsPct: 0.44, wopr: 0.86,
				recAirYards: 142, recYAC: 61, rec20: 3, expRecYds: 92, totalEPA: 16.5,
				rzOpps: 3, separation: 3.4, yacAboveExp: 5.6,
			},
		}
	} else {
		lines = []weekLine{
			{
				week: 5, opponent: "CLE", recYds: 82, targets: 8, receptions: 6, recTDs: 0,
				offensePct: 0.78, targetShare: 0.23, airYardsPct: 0.31, wopr: 0.64,
				recAirYards: 88, recYAC: 28, rec20: 1, expRecYds: 70, totalEPA: 7.6,
				rzOpps: 1, separation: 2.7, yacAboveExp: 1.4,
			},
			{
				week: 6, opponent: "BAL", recYds: 55, targets: 7, receptions: 4, recTDs: 1,
				offensePct: 0.74, targetShare: 0.21, airYardsPct: 0.28, wopr: 0.58,
				recAirYards: 66, recYAC: 17, rec20: 0, expRecYds: 62, totalEPA: 3.5,
				rzOpps: 1, separation: 2.2, yacAboveExp: -1.0,
			},
			{
				week: 7, opponent: "LV", recYds: 91, targets: 11, receptions: 8, recTDs: 1,
				offensePct: 0.82, targetShare: 0.28, airYardsPct: 0.37, wopr: 0.74,
				recAirYards: 104, recYAC: 33, rec20: 2, expRecYds: 74, totalEPA: 10.2,
				rzOpps: 2, separation: 3.0, yacAboveExp: 1.9,
			},
			{
				week: 8, opponent: "CHI", recYds: 74, targets: 9, receptions: 6, recTDs: 0,
				offensePct: 0.76, targetShare: 0.24, airYardsPct: 0.32, wopr: 0.66,
				recAirYards: 82, recYAC: 26, rec20: 1, expRecYds: 68, totalEPA: 5.4,
				rzOpps: 1, separation: 2.4, yacAboveExp: 0.5,
			},
			{
				week: 9, opponent: "ATL", recYds: 32, targets: 6, receptions: 5, recTDs: 2,
				offensePct: 0.69, targetShare: 0.18, airYardsPct: 0.24, wopr: 0.48,
				recAirYards: 41, recYAC: 11, rec20: 0, expRecYds: 59, totalEPA: 2.7,
				rzOpps: 2, separation: 1.9, yacAboveExp: -2.1,
			},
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
