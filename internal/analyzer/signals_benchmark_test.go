package analyzer_test

import (
	"fmt"
	"path/filepath"
	"strconv"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

type prodScaleBoardSignalsFixture struct {
	store     *db.Store
	now       time.Time
	weekID    int64
	games     []db.Game
	playerIDs []string
}

func BenchmarkLoadBoardSignals(b *testing.B) {
	fixture := newProdScaleBoardSignalsFixture(b)

	b.ReportAllocs()
	b.ResetTimer()
	for b.Loop() {
		games, players := analyzer.LoadBoardSignals(
			b.Context(),
			fixture.store,
			fixture.now,
			fixture.weekID,
			fixture.games,
			fixture.playerIDs,
		)
		if len(games) != len(fixture.games) {
			b.Fatalf("loaded %d games, want %d", len(games), len(fixture.games))
		}
		if len(players) != len(fixture.playerIDs) {
			b.Fatalf("loaded %d players, want %d", len(players), len(fixture.playerIDs))
		}
	}
}

func newProdScaleBoardSignalsFixture(b *testing.B) *prodScaleBoardSignalsFixture {
	b.Helper()

	database, err := db.Open(filepath.Join(b.TempDir(), "parlay.db"))
	require.NoError(b, err)
	require.NoError(b, db.Migrate(b.Context(), database))

	store := db.NewStore(database)
	b.Cleanup(func() {
		_ = store.Close()
		_ = database.Close()
	})

	ctx := b.Context()
	now := time.Date(2026, time.November, 7, 12, 0, 0, 0, time.UTC)
	week, err := store.UpsertWeek(ctx, 2026, nflverse.SeasonTypeRegular, 9)
	require.NoError(b, err)

	const (
		numGames       = 14
		playersPerTeam = 75
		totalOdds      = 15500
	)

	teams := make([]string, numGames*2)
	for i := range teams {
		teams[i] = fmt.Sprintf("T%02d", i)
	}

	positions := []string{"QB", "RB", "WR", "TE", "K"}
	roster := make([]db.RosterPlayer, 0, len(teams)*playersPerTeam)
	rosterByID := make(map[string]db.RosterPlayer, len(teams)*playersPerTeam)
	for teamIndex, team := range teams {
		for playerIndex := range playersPerTeam {
			id := strconv.Itoa(teamIndex*100 + playerIndex + 1)
			fullName := fmt.Sprintf("Player %s %02d Jr.", team, playerIndex)
			player := db.RosterPlayer{
				AthleteID:   id,
				Team:        team,
				FullName:    fullName,
				NormName:    db.NormalizePlayerName(fullName),
				Position:    positions[playerIndex%len(positions)],
				HeadshotURL: "https://a.espncdn.com/" + id + ".png",
				UpdatedAt:   now,
			}
			roster = append(roster, player)
			rosterByID[id] = player
		}
	}
	require.Len(b, roster, 2100)
	require.NoError(b, store.UpsertRosterPlayers(ctx, roster))

	teamWeeks := make([]db.NFLverseTeamWeek, 0, len(teams)*3)
	for teamIndex, team := range teams {
		for weekNum := 6; weekNum <= 8; weekNum++ {
			teamWeeks = append(teamWeeks, db.NFLverseTeamWeek{
				Season:            2026,
				SeasonType:        nflverse.SeasonTypeRegular,
				WeekNum:           weekNum,
				Team:              team,
				OffPassEPA:        0.08 + float64(teamIndex)*0.005,
				OffRushEPA:        -0.04 + float64(weekNum)*0.005,
				DefPassEPAAllowed: -0.06 + float64(teamIndex)*0.004,
				DefRushEPAAllowed: 0.03 - float64(weekNum)*0.003,
				PlaysPerGame:      62 + float64(teamIndex%5),
				PassRate:          0.54 + float64(weekNum-6)*0.01,
				UpdatedAt:         now,
			})
		}
	}
	_, err = store.UpsertNFLverseTeamWeeks(ctx, teamWeeks)
	require.NoError(b, err)
	require.NoError(b, store.RecordSync(ctx, analyzer.NFLverseSource(2026), now.Add(-time.Hour), nil))

	fetchedAt := now.Add(-2 * time.Hour)
	books := []string{"draftkings", "fanduel"}
	markets := []string{"PASS_YDS", "RUSH_YDS", "REC_YDS", "RECEPTIONS", "ANYTIME_TD", "PASS_TDS"}
	perGame := totalOdds / numGames
	remainder := totalOdds % numGames
	games := make([]db.Game, 0, numGames)
	allOdds := make([]db.Odds, 0, totalOdds)

	for gameIndex := range numGames {
		away := teams[gameIndex*2]
		home := teams[gameIndex*2+1]
		game, err := store.UpsertGame(ctx, db.Game{
			ID:         fmt.Sprintf("40167%04d", gameIndex),
			WeekID:     week.ID,
			HomeTeam:   home,
			AwayTeam:   away,
			HomeName:   "Home " + home,
			AwayName:   "Away " + away,
			HomeESPNID: strconv.Itoa(gameIndex*2 + 2),
			AwayESPNID: strconv.Itoa(gameIndex*2 + 1),
			Kickoff:    now.Add(24*time.Hour + time.Duration(gameIndex%3)*3*time.Hour),
			Status:     db.GameScheduled,
			VenueID:    new("1"),
			VenueName:  new("A stadium"),
			UpdatedAt:  now,
		})
		require.NoError(b, err)
		games = append(games, game)

		want := perGame
		if gameIndex < remainder {
			want++
		}
		gameOdds := make([]db.Odds, 0, want)
		for _, book := range books {
			gameOdds = append(gameOdds,
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "ML", Team: away,
					Side: "TEAM", Price: 120, FetchedAt: fetchedAt,
				},
				db.Odds{
					GameID: game.ID, Book: book, MarketType: "ML", Team: home,
					Side: "TEAM", Price: -140, FetchedAt: fetchedAt,
				},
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
	fillGameOdds:
		for playerIndex := range playersPerTeam {
			team := away
			if playerIndex%2 == 1 {
				team = home
			}
			player := fmt.Sprintf("Player %s %02d Jr.", team, playerIndex)
			for _, market := range markets {
				for _, book := range books {
					if market == "ANYTIME_TD" {
						gameOdds = append(gameOdds, db.Odds{
							GameID: game.ID, Book: book, MarketType: market, Team: team,
							PlayerName: player, Side: "YES", Price: 150, FetchedAt: fetchedAt,
						})
					} else {
						line := new(45.5)
						gameOdds = append(gameOdds,
							db.Odds{
								GameID: game.ID, Book: book, MarketType: market, Team: team,
								PlayerName: player, Side: "OVER", Line: line, Price: -110, FetchedAt: fetchedAt,
							},
							db.Odds{
								GameID: game.ID, Book: book, MarketType: market, Team: team,
								PlayerName: player, Side: "UNDER", Line: line, Price: -110, FetchedAt: fetchedAt,
							},
						)
					}
					if len(gameOdds) >= want {
						gameOdds = gameOdds[:want]
						break fillGameOdds
					}
				}
			}
		}
		require.Len(b, gameOdds, want)
		_, err = store.UpsertOdds(ctx, gameOdds)
		require.NoError(b, err)
		allOdds = append(allOdds, gameOdds...)
	}
	require.Len(b, games, numGames)
	require.Len(b, allOdds, totalOdds)

	rows := board.Build(games, allOdds, roster, "fanduel", nil, now)
	require.NotEmpty(b, rows)
	seen := make(map[string]struct{})
	playerIDs := make([]string, 0, len(roster))
	for _, row := range rows {
		if row.PlayerID == "" {
			continue
		}
		if _, ok := seen[row.PlayerID]; ok {
			continue
		}
		seen[row.PlayerID] = struct{}{}
		playerIDs = append(playerIDs, row.PlayerID)
	}
	require.NotEmpty(b, playerIDs)

	playerWeeks := make([]db.NFLversePlayerWeek, 0, len(playerIDs)*3)
	for _, id := range playerIDs {
		player, ok := rosterByID[id]
		require.True(b, ok, "board returned unresolved player ID %q", id)
		for weekNum := 6; weekNum <= 8; weekNum++ {
			playerWeeks = append(playerWeeks, db.NFLversePlayerWeek{
				ESPNID:        id,
				Season:        2026,
				SeasonType:    nflverse.SeasonTypeRegular,
				WeekNum:       weekNum,
				Team:          player.Team,
				PlayerName:    player.FullName,
				Position:      player.Position,
				OffenseSnaps:  55 + weekNum,
				OffensePct:    0.72 + float64(weekNum-6)*0.04,
				TargetShare:   0.18 + float64(weekNum-6)*0.02,
				AirYardsShare: 0.20 + float64(weekNum-6)*0.02,
				WOPR:          0.42 + float64(weekNum-6)*0.04,
				PassAtt:       28 + weekNum,
				PassYds:       220 + weekNum*7,
				PassTDs:       2,
				Carries:       8 + weekNum,
				RushYds:       35 + weekNum*3,
				Targets:       5 + weekNum,
				Receptions:    4 + weekNum,
				RecYds:        45 + weekNum*5,
				UpdatedAt:     now,
			})
		}
	}
	_, err = store.UpsertNFLversePlayerWeeks(ctx, playerWeeks)
	require.NoError(b, err)

	require.NoError(b, store.Tx(ctx, func(tx *db.Store) error {
		for _, id := range playerIDs {
			if err := tx.UpsertPlayerGameLog(ctx, db.PlayerGameLog{
				AthleteID:   id,
				GamesPlayed: 3,
				StatsJSON:   `{"PASS_YDS":[248,275,261],"RUSH_YDS":[42,55,38],"REC_YDS":[61,74,82],"RECEPTIONS":[6,7,5],"PASS_TDS":[2,1,3]}`,
				UpdatedAt:   now,
			}); err != nil {
				return err
			}
		}
		return nil
	}))

	return &prodScaleBoardSignalsFixture{
		store:     store,
		now:       now,
		weekID:    week.ID,
		games:     games,
		playerIDs: playerIDs,
	}
}
