package analyzer_test

import (
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

// BenchmarkLoadBoardSignals measures the public signal loader at production
// scale: 14 games, 15,500 odds rows, 2,100 roster players, 15 prior season
// player-week rows per active athlete, OUT injuries on 6 teams for vacated-usage
// enrichment, and one JSON game log per active athlete. Setup stays outside the
// timed loop.
func BenchmarkLoadBoardSignals(b *testing.B) {
	const (
		numGames       = 14
		playersPerTeam = 75
		totalOdds      = 15500
		season         = 2026
		weekNum        = 16
	)

	ctx := b.Context()
	database, err := db.Open(filepath.Join(b.TempDir(), "parlay.db"))
	require.NoError(b, err)
	require.NoError(b, db.Migrate(ctx, database))
	store := db.NewStore(database)
	b.Cleanup(func() {
		_ = store.Close()
		_ = database.Close()
	})

	now := time.Date(2026, 11, 8, 12, 0, 0, 0, time.UTC)
	kickoff := now.Add(24 * time.Hour)
	fetchedAt := now.Add(-2 * time.Hour)

	week, err := store.UpsertWeek(ctx, season, nflverse.SeasonTypeRegular, weekNum)
	require.NoError(b, err)

	teams := make([]string, numGames*2)
	for i := range teams {
		teams[i] = fmt.Sprintf("T%02d", i)
	}

	positions := []string{"QB", "RB", "WR", "TE", "K"}
	roster := make([]db.RosterPlayer, 0, len(teams)*playersPerTeam)
	for tIdx, team := range teams {
		for p := range playersPerTeam {
			fullName := fmt.Sprintf("Player %s %02d Jr.", team, p)
			injuryStatus := ""
			if tIdx < 6 && p == 2 {
				injuryStatus = "Out"
			}
			roster = append(roster, db.RosterPlayer{
				AthleteID:    strconv.Itoa(tIdx*100 + p + 1),
				Team:         team,
				FullName:     fullName,
				NormName:     db.NormalizePlayerName(fullName),
				Position:     positions[p%len(positions)],
				InjuryStatus: injuryStatus,
				UpdatedAt:    kickoff,
			})
		}
	}
	require.NoError(b, store.UpsertRosterPlayers(ctx, roster))

	teamWeeks := make([]db.NFLverseTeamWeek, 0, len(teams)*3)
	for _, team := range teams {
		for w := weekNum - 3; w < weekNum; w++ {
			teamWeeks = append(teamWeeks, db.NFLverseTeamWeek{
				Season: season, SeasonType: nflverse.SeasonTypeRegular, WeekNum: w, Team: team,
				OffPassEPA: 0.1, OffRushEPA: -0.02, DefPassEPAAllowed: 0.08, DefRushEPAAllowed: -0.01,
				PlaysPerGame: 62, PassRate: 0.58, UpdatedAt: now,
			})
		}
	}
	_, err = store.UpsertNFLverseTeamWeeks(ctx, teamWeeks)
	require.NoError(b, err)
	require.NoError(b, store.RecordSync(ctx, analyzer.NFLverseSource(season), now.Add(-24*time.Hour), nil))

	games := make([]db.Game, 0, numGames)
	var oddsRows []db.Odds
	activeNames := map[string]struct{}{}
	books := []string{"draftkings", "fanduel"}
	markets := []string{"PASS_YDS", "RUSH_YDS", "REC_YDS", "RECEPTIONS", "ANYTIME_TD", "PASS_TDS"}
	perGame := totalOdds / numGames
	remainder := totalOdds % numGames
	for i := range numGames {
		away, home := teams[i*2], teams[i*2+1]
		game, err := store.UpsertGame(ctx, db.Game{
			ID:       fmt.Sprintf("40167%04d", i),
			WeekID:   week.ID,
			HomeTeam: home, AwayTeam: away,
			HomeName: "Home " + home, AwayName: "Away " + away,
			Kickoff: kickoff.Add(time.Duration(i%3) * 3 * time.Hour),
			Status:  db.GameScheduled, UpdatedAt: kickoff,
		})
		require.NoError(b, err)
		games = append(games, game)

		want := perGame
		if i < remainder {
			want++
		}
		gameOdds := make([]db.Odds, 0, want)
		for _, book := range books {
			gameOdds = append(gameOdds,
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "SPREAD", Team: away,
					Side: "TEAM", Line: new(2.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "SPREAD", Team: home,
					Side: "TEAM", Line: new(-2.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "TOTAL",
					Side: "OVER", Line: new(45.5), Price: -110, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "TOTAL",
					Side: "UNDER", Line: new(45.5), Price: -110, FetchedAt: fetchedAt,
				},
			)
		}
	fill:
		for p := range playersPerTeam {
			team := away
			if p%2 == 1 {
				team = home
			}
			name := fmt.Sprintf("Player %s %02d Jr.", team, p)
			for _, market := range markets {
				for _, book := range books {
					if len(gameOdds) >= want {
						break fill
					}
					activeNames[name] = struct{}{}
					for _, side := range []string{"OVER", "UNDER"} {
						gameOdds = append(gameOdds, db.Odds{
							GameID: game.ID, Book: book, MarketType: market, Team: team,
							PlayerName: name, Side: side, Line: new(45.5), Price: -110, FetchedAt: fetchedAt,
						})
					}
				}
			}
		}
		oddsRows = append(oddsRows, gameOdds[:min(len(gameOdds), want)]...)
	}
	_, err = store.UpsertOdds(ctx, oddsRows)
	require.NoError(b, err)

	// Active athletes are the rostered players that have prop lines this week.
	var playerIDs []string
	var playerWeeks []db.NFLversePlayerWeek
	for _, p := range roster {
		if _, ok := activeNames[p.FullName]; !ok {
			continue
		}
		playerIDs = append(playerIDs, p.AthleteID)
		for w := 1; w < weekNum; w++ {
			playerWeeks = append(playerWeeks, db.NFLversePlayerWeek{
				ESPNID: p.AthleteID, Season: season, SeasonType: nflverse.SeasonTypeRegular,
				WeekNum: w, Team: p.Team, PlayerName: p.FullName, Position: p.Position,
				OffenseSnaps: 50, OffensePct: 0.8, TargetShare: 0.22, CarryShare: 0.35,
				Targets: 8, Carries: 10, AirYardsShare: 0.25, WOPR: 0.5, UpdatedAt: now,
			})
		}
		require.NoError(b, store.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
			AthleteID:   p.AthleteID,
			GamesPlayed: 3,
			StatsJSON:   `{"PASS_YDS":[251,240,262],"RUSH_YDS":[61,48,70],"REC_YDS":[82,74,61],"RECEPTIONS":[6,5,7]}`,
			UpdatedAt:   now,
		}))
	}
	require.NotEmpty(b, playerIDs)
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerWeeks)
	require.NoError(b, err)

	b.ReportAllocs()
	for b.Loop() {
		gamesByID, stats := analyzer.LoadBoardSignals(ctx, store, now, week.ID, games, playerIDs)
		if len(gamesByID) != numGames || len(stats) == 0 {
			b.Fatalf("LoadBoardSignals: %d games, %d players", len(gamesByID), len(stats))
		}
	}
}
