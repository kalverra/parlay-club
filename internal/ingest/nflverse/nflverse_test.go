package nflverse_test

import (
	"bytes"
	"encoding/csv"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
)

// espnTeamCodes is ESPN's 32 NFL abbreviations.
var espnTeamCodes = map[string]struct{}{
	"ARI": {}, "ATL": {}, "BAL": {}, "BUF": {}, "CAR": {}, "CHI": {},
	"CIN": {}, "CLE": {}, "DAL": {}, "DEN": {}, "DET": {}, "GB": {},
	"HOU": {}, "IND": {}, "JAX": {}, "KC": {}, "LAC": {}, "LAR": {},
	"LV": {}, "MIA": {}, "MIN": {}, "NE": {}, "NO": {}, "NYG": {},
	"NYJ": {}, "PHI": {}, "PIT": {}, "SEA": {}, "SF": {}, "TB": {},
	"TEN": {}, "WSH": {},
}

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	raw, err := fs.ReadFile(os.DirFS("testdata"), name)
	require.NoError(t, err)
	require.NotEmpty(t, raw)
	return raw
}

func csvServer(t *testing.T, wantPath string, body []byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		assert.Equal(t, wantPath, r.URL.Path)
		assert.Equal(t, "parlay-club", r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func multiCSVServer(t *testing.T, bodies map[string][]byte) *httptest.Server {
	t.Helper()
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, ok := bodies[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		assert.Equal(t, "parlay-club", r.Header.Get("User-Agent"))
		w.Header().Set("Content-Type", "text/csv")
		_, _ = w.Write(body)
	}))
	t.Cleanup(server.Close)
	return server
}

func buildCSV(t *testing.T, header []string, rows ...[]string) []byte {
	t.Helper()
	var buf bytes.Buffer
	w := csv.NewWriter(&buf)
	require.NoError(t, w.Write(header))
	for _, row := range rows {
		require.NoError(t, w.Write(row))
	}
	w.Flush()
	require.NoError(t, w.Error())
	return buf.Bytes()
}

func TestPlayersParsesSavedFixture(t *testing.T) {
	t.Parallel()

	raw := readFixture(t, "players.csv")
	server := csvServer(t, "/players/players.csv", raw)

	players, err := nflverse.NewClient(server.URL, server.Client()).Players(t.Context())
	require.NoError(t, err)
	require.NotEmpty(t, players)

	byGSIS := make(map[string]nflverse.Player, len(players))
	for _, p := range players {
		assert.NotEmpty(t, p.GSISID)
		assert.NotEmpty(t, p.ESPNID)
		byGSIS[p.GSISID] = p
	}

	// Historical player without espn_id in fixture (Jon Abbate, 00-0024644) is dropped.
	_, hasAbbate := byGSIS["00-0024644"]
	assert.False(t, hasAbbate, "rows without espn_id are dropped")

	// Player with WAS in latest_team maps to ESPN's WSH (Isaako Aaitui, 00-0028830).
	aaitui, ok := byGSIS["00-0028830"]
	require.True(t, ok)
	assert.Equal(t, "14856", aaitui.ESPNID)
	assert.Equal(t, "AaitIs00", aaitui.PFRID)
	assert.Equal(t, "WSH", aaitui.LatestTeam)
	assert.Equal(t, 2014, aaitui.LastSeason, "last_season marks the retired player")

	// Active player Israel Abanikanda.
	abanikanda, ok := byGSIS["00-0038389"]
	require.True(t, ok)
	assert.Equal(t, "4429202", abanikanda.ESPNID)
	assert.Equal(t, "AbanIs00", abanikanda.PFRID)
	assert.Equal(t, "DAL", abanikanda.LatestTeam)
	assert.Equal(t, "RB", abanikanda.Position)
	assert.Equal(t, 2026, abanikanda.LastSeason)

	// Player with distinct legal/common/football names (Chig Okonkwo, 00-0037809).
	okonkwo, ok := byGSIS["00-0037809"]
	require.True(t, ok)
	assert.Equal(t, "4360635", okonkwo.ESPNID)
	assert.Equal(t, "Chig Okonkwo", okonkwo.DisplayName)
	assert.Equal(t, "Chigoziem", okonkwo.FirstName)
	assert.Equal(t, "Chig", okonkwo.CommonFirstName)
	assert.Equal(t, "Chigoziem", okonkwo.FootballName)
	assert.Equal(t, "Okonkwo", okonkwo.LastName)
	assert.Equal(t, "WSH", okonkwo.LatestTeam)
	assert.Equal(t, "TE", okonkwo.Position)
}

func TestPlayersWithoutOptionalNameColumns(t *testing.T) {
	t.Parallel()

	header := []string{"gsis_id", "pfr_id", "espn_id", "display_name", "latest_team", "position"}
	body := buildCSV(t, header,
		[]string{"00-0037809", "OkonCh00", "4360635", "Chig Okonkwo", "WAS", "TE"},
	)
	server := csvServer(t, "/players/players.csv", body)

	players, err := nflverse.NewClient(server.URL, server.Client()).Players(t.Context())
	require.NoError(t, err)
	require.Len(t, players, 1)

	assert.Equal(t, "00-0037809", players[0].GSISID)
	assert.Equal(t, "4360635", players[0].ESPNID)
	assert.Equal(t, "Chig Okonkwo", players[0].DisplayName)
	assert.Equal(t, "WSH", players[0].LatestTeam)
	assert.Equal(t, "TE", players[0].Position)
	assert.Empty(t, players[0].FirstName)
	assert.Empty(t, players[0].CommonFirstName)
	assert.Empty(t, players[0].FootballName)
	assert.Empty(t, players[0].LastName)
	assert.Zero(t, players[0].LastSeason, "a missing last_season keeps every row")
}

func TestTeamStatsParsesSavedFixtureAndMapsAllTeams(t *testing.T) {
	t.Parallel()

	raw := readFixture(t, "stats_team_week_2026.csv")
	server := csvServer(t, "/stats_team/stats_team_week_2026.csv", raw)

	rows, err := nflverse.NewClient(server.URL, server.Client()).TeamStats(t.Context(), 2026)
	require.NoError(t, err)
	assert.Len(t, rows, 274)

	seenTeams := make(map[string]struct{}, len(espnTeamCodes))
	type key struct {
		week int
		team string
	}
	byKey := make(map[key]nflverse.TeamWeek, len(rows))
	for _, r := range rows {
		seenTeams[r.Team] = struct{}{}
		seenTeams[r.Opponent] = struct{}{}
		assert.Equal(t, 2026, r.Season)
		assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
		byKey[key{week: r.Week, team: r.Team}] = r
	}

	assert.Len(t, seenTeams, len(espnTeamCodes), "fixture covers all 32 NFL teams")
	for code := range seenTeams {
		_, ok := espnTeamCodes[code]
		assert.True(t, ok, "team code %q is not an ESPN abbreviation", code)
	}

	// Verify opponent-allowed join for Week 1 ARI vs LAC.
	ari, ok := byKey[key{week: 1, team: "ARI"}]
	require.True(t, ok)
	lac, ok := byKey[key{week: 1, team: "LAC"}]
	require.True(t, ok)

	assert.Equal(t, "LAC", ari.Opponent)
	assert.Equal(t, "ARI", lac.Opponent)
	assert.InDelta(t, lac.PassingEPA, ari.OppPassingEPA, 1e-9)
	assert.InDelta(t, lac.RushingEPA, ari.OppRushingEPA, 1e-9)
	assert.Equal(t, lac.Attempts, ari.OppAttempts)
	assert.Equal(t, lac.Carries, ari.OppCarries)
	assert.Equal(t, lac.PassingYards, ari.OppPassingYards)
	assert.Equal(t, lac.RushingYards, ari.OppRushingYards)
	assert.Equal(t, 1, ari.SacksSuffered)
	assert.InDelta(t, 3.0, ari.DefSacks, 1e-9)
	assert.Equal(t, 5, ari.DefQBHits)
}

func TestPlayerStatsParsesSavedFixture(t *testing.T) {
	t.Parallel()

	raw := readFixture(t, "stats_player_week_2026.csv")
	server := csvServer(t, "/stats_player/stats_player_week_2026.csv", raw)

	rows, err := nflverse.NewClient(server.URL, server.Client()).PlayerStats(t.Context(), 2026)
	require.NoError(t, err)
	// The fixture has 1,036 data rows; 1 row has an empty player_id and is dropped.
	assert.Len(t, rows, 1035)

	byID := make(map[string]nflverse.PlayerWeek, len(rows))
	for _, r := range rows {
		assert.NotEmpty(t, r.PlayerID)
		assert.NotEmpty(t, r.PlayerName)
		assert.NotEmpty(t, r.Position)
		assert.Equal(t, 2026, r.Season)
		assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
		assert.Equal(t, 9, r.Week)
		_, ok := espnTeamCodes[r.Team]
		assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
		_, ok = espnTeamCodes[r.Opponent]
		assert.True(t, ok, "opponent code %q is not an ESPN abbreviation", r.Opponent)
		byID[r.PlayerID] = r
	}

	stafford, ok := byID["00-0026498"]
	require.True(t, ok)
	assert.Equal(t, "Matthew Stafford", stafford.PlayerName)
	assert.Equal(t, "QB", stafford.Position)
	assert.Equal(t, "LAR", stafford.Team)
	assert.Equal(t, "WSH", stafford.Opponent)
	assert.Equal(t, 43, stafford.Attempts)
	assert.Equal(t, 228, stafford.PassingYards)
	assert.Equal(t, 1, stafford.PassingTDs)
	assert.InDelta(t, -4.18803408378508, stafford.PassingCPOE, 1e-9)
	assert.Equal(t, 306, stafford.PassingAirYards)
	assert.Equal(t, 115, stafford.PassingYAC)
	assert.Equal(t, 1, stafford.PassingInterceptions)
	assert.Equal(t, 1, stafford.SacksSuffered)
	assert.Equal(t, 1, stafford.Passing20)

	waller, ok := byID["00-0031610"]
	require.True(t, ok)
	assert.Equal(t, 103, waller.ReceivingAirYards)
	assert.Equal(t, 26, waller.ReceivingYAC)
	assert.Equal(t, 1, waller.Receiving20)
	assert.Equal(t, 0, waller.Receiving40)

	jefferson, ok := byID["00-0030294"]
	require.True(t, ok)
	assert.InDelta(t, 0.5, jefferson.DefSacks, 1e-9)
	assert.Equal(t, 1, jefferson.DefQBHits)
	assert.Equal(t, 3, jefferson.DefTacklesSolo)
	assert.Equal(t, 2, jefferson.DefTackleAssists)

	folk, ok := byID["00-0025565"]
	require.True(t, ok)
	assert.Equal(t, "Nick Folk", folk.PlayerName)
	assert.Equal(t, "K", folk.Position)
	assert.Equal(t, "ATL", folk.Team)
	assert.Equal(t, "CIN", folk.Opponent)
	assert.Equal(t, 1, folk.FGMade)
	assert.Equal(t, 2, folk.PATMade)
}

func TestSnapCountsParsesSavedFixture(t *testing.T) {
	t.Parallel()

	raw := readFixture(t, "snap_counts_2026.csv")
	server := csvServer(t, "/snap_counts/snap_counts_2026.csv", raw)

	rows, err := nflverse.NewClient(server.URL, server.Client()).SnapCounts(t.Context(), 2026)
	require.NoError(t, err)
	assert.Len(t, rows, 1401)

	var emmanwori nflverse.SnapCount
	for _, r := range rows {
		assert.NotEmpty(t, r.PFRPlayerID)
		assert.Equal(t, 2026, r.Season)
		assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
		assert.Equal(t, 9, r.Week)
		_, ok := espnTeamCodes[r.Team]
		assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
		if r.PFRPlayerID == "EmmaNi00" {
			emmanwori = r
		}
	}
	assert.Equal(t, 53, emmanwori.DefenseSnaps)
	assert.InDelta(t, 1.0, emmanwori.DefensePct, 1e-9)
}

func TestFFOpportunityParsesSavedFixture(t *testing.T) {
	t.Parallel()

	raw := readFixture(t, "ep_weekly_2026.csv")
	server := csvServer(t, "/ff_opportunity/ep_weekly_2026.csv", raw)

	rows, err := nflverse.NewClient(server.URL, server.Client()).FFOpportunity(t.Context(), 2026)
	require.NoError(t, err)
	assert.Len(t, rows, 318)

	byID := make(map[string]nflverse.PlayerOpportunity, len(rows))
	for _, r := range rows {
		assert.NotEmpty(t, r.PlayerID)
		assert.NotEmpty(t, r.PlayerName)
		assert.Equal(t, 2026, r.Season)
		assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
		assert.Equal(t, 9, r.Week)
		_, ok := espnTeamCodes[r.Team]
		assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
		byID[r.PlayerID] = r
	}

	stafford, ok := byID["00-0026498"]
	require.True(t, ok)
	assert.Equal(t, "Matthew Stafford", stafford.PlayerName)
	assert.Equal(t, "QB", stafford.Position)
	assert.Equal(t, "LAR", stafford.Team)
	assert.InDelta(t, 326.6, stafford.ExpPassYds, 1e-9)
	assert.InDelta(t, 5.92, stafford.ExpRushYds, 1e-9)
	assert.InDelta(t, 2.03, stafford.ExpPassTDs, 1e-9)
	assert.InDelta(t, 0.02, stafford.ExpRushTDs, 1e-9)
	assert.InDelta(t, 0.79, stafford.ExpPassInts, 1e-9)
}

func TestFFOpportunityPostseasonAndOptionalCells(t *testing.T) {
	t.Parallel()

	header := []string{
		"season", "posteam", "week", "player_id", "full_name", "position",
		"receptions_exp", "pass_yards_gained_exp", "rec_yards_gained_exp",
		"rush_yards_gained_exp", "pass_touchdown_exp", "rec_touchdown_exp",
		"rush_touchdown_exp",
	}
	body := buildCSV(t, header,
		[]string{"2025", "WAS", "19", "00-1", "Jayden Daniels", "QB", "", "245.5", "NA", "38.2", "1.8", "", "0.35"},
		[]string{"2025", "LA", "20", "00-2", "Kyren Williams", "HB", "3.4", "", "22.1", "81.6", "", "0.18", "0.72"},
		[]string{"2025", "KC", "1", "", "Missing ID", "WR", "1.0", "", "10.0", "", "", "0.1", ""},
	)
	server := csvServer(t, "/ff_opportunity/ep_weekly_2025.csv", body)

	rows, err := nflverse.NewClient(server.URL, server.Client()).FFOpportunity(t.Context(), 2025)
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, "WSH", rows[0].Team)
	assert.Equal(t, nflverse.SeasonTypePostseason, rows[0].SeasonType)
	assert.Equal(t, 19, rows[0].Week)
	assert.InDelta(t, 245.5, rows[0].ExpPassYds, 1e-9)
	assert.InDelta(t, 38.2, rows[0].ExpRushYds, 1e-9)
	assert.InDelta(t, 1.8, rows[0].ExpPassTDs, 1e-9)
	assert.InDelta(t, 0.35, rows[0].ExpRushTDs, 1e-9)
	assert.Zero(t, rows[0].ExpRecYds)
	assert.Zero(t, rows[0].ExpPassInts, "missing optional pass_interception_exp stays zero")

	assert.Equal(t, "LAR", rows[1].Team)
	assert.Equal(t, "RB", rows[1].Position)
	assert.Equal(t, nflverse.SeasonTypePostseason, rows[1].SeasonType)
	assert.InDelta(t, 3.4, rows[1].ExpReceptions, 1e-9)
	assert.InDelta(t, 22.1, rows[1].ExpRecYds, 1e-9)
	assert.InDelta(t, 81.6, rows[1].ExpRushYds, 1e-9)
	assert.InDelta(t, 0.18, rows[1].ExpRecTDs, 1e-9)
	assert.InDelta(t, 0.72, rows[1].ExpRushTDs, 1e-9)
}

func TestReorderedColumnsAndTeamMapping(t *testing.T) {
	t.Parallel()

	// Reverse the required column order for team stats and include LA/WAS.
	header := []string{
		"rushing_yards", "passing_yards", "carries", "attempts",
		"rushing_epa", "passing_epa", "opponent_team", "team",
		"season_type", "week", "season",
	}
	body := buildCSV(t, header,
		[]string{"110", "240", "28", "34", "1.5", "6.2", "LA", "WAS", "POST", "19", "2025"},
		[]string{"95", "280", "22", "38", "-0.5", "8.4", "WAS", "LA", "POST", "19", "2025"},
	)

	server := csvServer(t, "/stats_team/stats_team_week_2025.csv", body)
	rows, err := nflverse.NewClient(server.URL, server.Client()).TeamStats(t.Context(), 2025)
	require.NoError(t, err)
	require.Len(t, rows, 2)

	assert.Equal(t, "WSH", rows[0].Team)
	assert.Equal(t, "LAR", rows[0].Opponent)
	assert.Equal(t, nflverse.SeasonTypePostseason, rows[0].SeasonType)
	assert.InDelta(t, 8.4, rows[0].OppPassingEPA, 1e-9)
	assert.Zero(t, rows[0].SacksSuffered, "missing optional team columns default to zero")
	assert.Zero(t, rows[0].DefSacks)
	assert.Zero(t, rows[0].DefQBHits)
}

func TestSnapCountsPostseasonGameTypes(t *testing.T) {
	t.Parallel()

	header := []string{"pfr_player_id", "player", "team", "season", "game_type", "week", "offense_snaps", "offense_pct"}
	body := buildCSV(t, header,
		[]string{"P1", "Player One", "WAS", "2025", "WC", "19", "50", "0.85"},
		[]string{"P2", "Player Two", "LA", "2025", "DIV", "20", "40", "0.75"},
		[]string{"P3", "Player Three", "OAK", "2025", "CON", "21", "60", "0.90"},
		[]string{"P4", "Player Four", "KC", "2025", "SB", "22", "65", "0.95"},
	)

	server := csvServer(t, "/snap_counts/snap_counts_2025.csv", body)
	rows, err := nflverse.NewClient(server.URL, server.Client()).SnapCounts(t.Context(), 2025)
	require.NoError(t, err)
	require.Len(t, rows, 4)

	assert.Equal(t, "WSH", rows[0].Team)
	assert.Equal(t, "LAR", rows[1].Team)
	assert.Equal(t, "LV", rows[2].Team)
	for _, r := range rows {
		assert.Equal(t, nflverse.SeasonTypePostseason, r.SeasonType)
		assert.Zero(t, r.DefenseSnaps, "missing optional snap columns default to zero")
		assert.Zero(t, r.DefensePct)
	}
}

func TestNextGenStatsParsesSavedFixtures(t *testing.T) {
	t.Parallel()

	t.Run("passing", func(t *testing.T) {
		t.Parallel()
		raw := readFixture(t, "ngs_passing_2026.csv")
		server := csvServer(t, "/nextgen_stats/ngs_passing.csv", raw)

		rows, err := nflverse.NewClient(server.URL, server.Client()).NextGenPassing(t.Context(), 2026)
		require.NoError(t, err)
		assert.Len(t, rows, 30)

		byID := make(map[string]nflverse.NGSPassing, len(rows))
		for _, r := range rows {
			assert.Equal(t, 2026, r.Season)
			assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
			assert.Equal(t, 9, r.Week)
			_, ok := espnTeamCodes[r.Team]
			assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
			byID[r.PlayerID] = r
		}

		lock, ok := byID["00-0035704"]
		require.True(t, ok)
		assert.Equal(t, "Drew Lock", lock.PlayerName)
		assert.Equal(t, "QB", lock.Position)
		assert.Equal(t, "SEA", lock.Team)
		require.NotNil(t, lock.AvgTimeToThrow)
		require.NotNil(t, lock.Aggressiveness)
		require.NotNil(t, lock.AvgIntendedAirYards)
		assert.InDelta(t, 2.40553571428571, *lock.AvgTimeToThrow, 1e-9)
		assert.InDelta(t, 28.5714285714286, *lock.Aggressiveness, 1e-9)
		assert.InDelta(t, 5.37821428571429, *lock.AvgIntendedAirYards, 1e-9)

		daniels, ok := byID["00-0039910"]
		require.True(t, ok)
		assert.Equal(t, "WSH", daniels.Team, "WAS maps to ESPN's WSH")
	})

	t.Run("rushing", func(t *testing.T) {
		t.Parallel()
		raw := readFixture(t, "ngs_rushing_2026.csv")
		server := csvServer(t, "/nextgen_stats/ngs_rushing.csv", raw)

		rows, err := nflverse.NewClient(server.URL, server.Client()).NextGenRushing(t.Context(), 2026)
		require.NoError(t, err)
		assert.Len(t, rows, 30)

		byID := make(map[string]nflverse.NGSRushing, len(rows))
		for _, r := range rows {
			assert.Equal(t, 2026, r.Season)
			assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
			assert.Equal(t, 9, r.Week)
			_, ok := espnTeamCodes[r.Team]
			assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
			byID[r.PlayerID] = r
		}

		coleman, ok := byID["00-0041496"]
		require.True(t, ok)
		assert.Equal(t, "Jonah Coleman", coleman.PlayerName)
		assert.Equal(t, "RB", coleman.Position)
		assert.Equal(t, "DEN", coleman.Team)
		require.NotNil(t, coleman.StackedBoxPct)
		require.NotNil(t, coleman.RYOEPerAtt)
		require.NotNil(t, coleman.Efficiency)
		assert.InDelta(t, 23.5294117647059, *coleman.StackedBoxPct, 1e-9)
		assert.InDelta(t, -0.721467187091815, *coleman.RYOEPerAtt, 1e-9)
		assert.InDelta(t, 4.11052631578947, *coleman.Efficiency, 1e-9)
	})

	t.Run("receiving", func(t *testing.T) {
		t.Parallel()
		raw := readFixture(t, "ngs_receiving_2026.csv")
		server := csvServer(t, "/nextgen_stats/ngs_receiving.csv", raw)

		rows, err := nflverse.NewClient(server.URL, server.Client()).NextGenReceiving(t.Context(), 2026)
		require.NoError(t, err)
		assert.Len(t, rows, 71)

		byID := make(map[string]nflverse.NGSReceiving, len(rows))
		for _, r := range rows {
			assert.Equal(t, 2026, r.Season)
			assert.Equal(t, nflverse.SeasonTypeRegular, r.SeasonType)
			assert.Equal(t, 9, r.Week)
			_, ok := espnTeamCodes[r.Team]
			assert.True(t, ok, "team code %q is not an ESPN abbreviation", r.Team)
			byID[r.PlayerID] = r
		}

		moore, ok := byID["00-0034827"]
		require.True(t, ok)
		assert.Equal(t, "DJ Moore", moore.PlayerName)
		assert.Equal(t, "WR", moore.Position)
		assert.Equal(t, "BUF", moore.Team)
		require.NotNil(t, moore.AvgCushion)
		require.NotNil(t, moore.AvgSeparation)
		require.NotNil(t, moore.YACAboveExp)
		assert.InDelta(t, 9.37, *moore.AvgCushion, 1e-9)
		assert.InDelta(t, 3.47741739660392, *moore.AvgSeparation, 1e-9)
		assert.InDelta(t, -1.06534587713105, *moore.YACAboveExp, 1e-9)

		mitchell, ok := byID["00-0039890"]
		require.True(t, ok)
		assert.Nil(t, mitchell.YACAboveExp, "blank avg_yac_above_expectation stays nil")
		require.NotNil(t, mitchell.AvgCushion)
		require.NotNil(t, mitchell.AvgSeparation)
	})
}

func TestNextGenStatsFiltersRowsAndKeepsNullableCells(t *testing.T) {
	t.Parallel()

	passingHeader := []string{
		"season", "season_type", "week", "player_gsis_id", "player_display_name",
		"player_position", "team_abbr", "avg_time_to_throw", "aggressiveness",
		"avg_intended_air_yards",
	}
	passingBody := buildCSV(t, passingHeader,
		[]string{"2026", "REG", "0", "00-1", "Season Total", "QB", "LA", "2.5", "20", "9"},
		[]string{"2025", "REG", "9", "00-2", "Other Season", "QB", "BUF", "2.5", "20", "9"},
		[]string{"2026", "PRE", "1", "00-3", "Preseason", "QB", "BUF", "2.5", "20", "9"},
		[]string{"2026", "REG", "9", "00-4", "Blank Cells", "QB", "WAS", "", "NA", "NaN"},
		[]string{"2026", "POST", "19", "00-5", "Postseason", "QB", "LA", "2.25", "15.5", "8.5"},
		[]string{"2026", "REG", "10", "", "No ID", "QB", "BUF", "2.5", "20", "9"},
	)
	rushingHeader := []string{
		"season", "season_type", "week", "player_gsis_id", "player_display_name",
		"player_position", "team_abbr", "efficiency",
		"percent_attempts_gte_eight_defenders", "rush_yards_over_expected_per_att",
	}
	rushingBody := buildCSV(t, rushingHeader,
		[]string{"2026", "REG", "9", "00-1", "Full Back", "FB", "WAS", "", "NA", "0.5"},
		[]string{"2026", "REG", "9", "00-2", "Blank Back", "RB", "BUF", "3.1", "", ""},
	)
	receivingHeader := []string{
		"season", "season_type", "week", "player_gsis_id", "player_display_name",
		"player_position", "team_abbr", "avg_cushion", "avg_separation",
		"avg_yac_above_expectation",
	}
	receivingBody := buildCSV(t, receivingHeader,
		[]string{"2026", "REG", "9", "00-1", "Receiver One", "WR", "LA", "", "NA", "NaN"},
		[]string{"2026", "REG", "9", "00-2", "Receiver Two", "TE", "WAS", "4.5", "2.5", "1.25"},
	)
	server := multiCSVServer(t, map[string][]byte{
		"/nextgen_stats/ngs_passing.csv":   passingBody,
		"/nextgen_stats/ngs_rushing.csv":   rushingBody,
		"/nextgen_stats/ngs_receiving.csv": receivingBody,
	})
	client := nflverse.NewClient(server.URL, server.Client())

	passing, err := client.NextGenPassing(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, passing, 2)
	assert.Equal(t, "00-4", passing[0].PlayerID)
	assert.Equal(t, "WSH", passing[0].Team)
	assert.Nil(t, passing[0].AvgTimeToThrow)
	assert.Nil(t, passing[0].Aggressiveness)
	assert.Nil(t, passing[0].AvgIntendedAirYards)
	assert.Equal(t, "00-5", passing[1].PlayerID)
	assert.Equal(t, "LAR", passing[1].Team)
	assert.Equal(t, nflverse.SeasonTypePostseason, passing[1].SeasonType)
	assert.Equal(t, 19, passing[1].Week)
	require.NotNil(t, passing[1].AvgTimeToThrow)
	require.NotNil(t, passing[1].Aggressiveness)
	require.NotNil(t, passing[1].AvgIntendedAirYards)
	assert.InDelta(t, 2.25, *passing[1].AvgTimeToThrow, 1e-9)
	assert.InDelta(t, 15.5, *passing[1].Aggressiveness, 1e-9)
	assert.InDelta(t, 8.5, *passing[1].AvgIntendedAirYards, 1e-9)

	rushing, err := client.NextGenRushing(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, rushing, 2)
	assert.Equal(t, "RB", rushing[0].Position, "FB normalizes to RB")
	assert.Equal(t, "WSH", rushing[0].Team)
	assert.Nil(t, rushing[0].Efficiency)
	assert.Nil(t, rushing[0].StackedBoxPct)
	require.NotNil(t, rushing[0].RYOEPerAtt)
	assert.InDelta(t, 0.5, *rushing[0].RYOEPerAtt, 1e-9)
	assert.Nil(t, rushing[1].StackedBoxPct)
	assert.Nil(t, rushing[1].RYOEPerAtt)
	require.NotNil(t, rushing[1].Efficiency)
	assert.InDelta(t, 3.1, *rushing[1].Efficiency, 1e-9)

	receiving, err := client.NextGenReceiving(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, receiving, 2)
	assert.Equal(t, "LAR", receiving[0].Team)
	assert.Nil(t, receiving[0].AvgCushion)
	assert.Nil(t, receiving[0].AvgSeparation)
	assert.Nil(t, receiving[0].YACAboveExp)
	assert.Equal(t, "WSH", receiving[1].Team)
	require.NotNil(t, receiving[1].AvgCushion)
	require.NotNil(t, receiving[1].AvgSeparation)
	require.NotNil(t, receiving[1].YACAboveExp)
	assert.InDelta(t, 4.5, *receiving[1].AvgCushion, 1e-9)
	assert.InDelta(t, 2.5, *receiving[1].AvgSeparation, 1e-9)
	assert.InDelta(t, 1.25, *receiving[1].YACAboveExp, 1e-9)
}

func TestNextGenStatsMissingOptionalColumnsStayNil(t *testing.T) {
	t.Parallel()

	header := []string{"season", "season_type", "week", "player_gsis_id"}
	body := buildCSV(t, header, []string{"2026", "REG", "9", "00-1"})
	server := multiCSVServer(t, map[string][]byte{
		"/nextgen_stats/ngs_passing.csv":   body,
		"/nextgen_stats/ngs_rushing.csv":   body,
		"/nextgen_stats/ngs_receiving.csv": body,
	})
	client := nflverse.NewClient(server.URL, server.Client())

	passing, err := client.NextGenPassing(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, passing, 1)
	assert.Empty(t, passing[0].PlayerName)
	assert.Empty(t, passing[0].Team)
	assert.Nil(t, passing[0].AvgTimeToThrow)
	assert.Nil(t, passing[0].Aggressiveness)
	assert.Nil(t, passing[0].AvgIntendedAirYards)

	rushing, err := client.NextGenRushing(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, rushing, 1)
	assert.Nil(t, rushing[0].StackedBoxPct)
	assert.Nil(t, rushing[0].RYOEPerAtt)
	assert.Nil(t, rushing[0].Efficiency)

	receiving, err := client.NextGenReceiving(t.Context(), 2026)
	require.NoError(t, err)
	require.Len(t, receiving, 1)
	assert.Nil(t, receiving[0].AvgCushion)
	assert.Nil(t, receiving[0].AvgSeparation)
	assert.Nil(t, receiving[0].YACAboveExp)
}

func TestParserErrors(t *testing.T) {
	t.Parallel()

	t.Run("missing required column", func(t *testing.T) {
		t.Parallel()
		body := buildCSV(t, []string{"season", "week", "team"}, []string{"2026", "1", "BUF"})
		server := csvServer(t, "/stats_team/stats_team_week_2026.csv", body)
		_, err := nflverse.NewClient(server.URL, server.Client()).TeamStats(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required columns")
		assert.Contains(t, err.Error(), "opponent_team")
	})

	t.Run("bad numeric cell names row and column", func(t *testing.T) {
		t.Parallel()
		header := []string{
			"pfr_player_id",
			"player",
			"team",
			"season",
			"game_type",
			"week",
			"offense_snaps",
			"offense_pct",
		}
		body := buildCSV(t, header,
			[]string{"P1", "Player", "BUF", "2026", "REG", "1", "not-a-number", "0.5"},
		)
		server := csvServer(t, "/snap_counts/snap_counts_2026.csv", body)
		_, err := nflverse.NewClient(server.URL, server.Client()).SnapCounts(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "row 2")
		assert.Contains(t, err.Error(), "offense_snaps")
	})

	t.Run("unknown season_type errors", func(t *testing.T) {
		t.Parallel()
		header := []string{
			"pfr_player_id",
			"player",
			"team",
			"season",
			"game_type",
			"week",
			"offense_snaps",
			"offense_pct",
		}
		body := buildCSV(t, header,
			[]string{"P1", "Player", "BUF", "2026", "EXHIBITION", "1", "10", "0.5"},
		)
		server := csvServer(t, "/snap_counts/snap_counts_2026.csv", body)
		_, err := nflverse.NewClient(server.URL, server.Client()).SnapCounts(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "unknown season type")
	})

	t.Run("empty optional cells default to zero", func(t *testing.T) {
		t.Parallel()
		header := []string{
			"player_id", "player_name", "player_display_name", "position",
			"team", "opponent_team", "season", "week", "season_type",
			"target_share", "air_yards_share", "wopr",
			"passing_epa", "rushing_epa", "receiving_epa",
			"targets", "carries", "attempts", "receptions",
			"receiving_yards", "rushing_yards", "passing_yards",
			"passing_tds", "rushing_tds", "receiving_tds",
			"fg_made", "pat_made",
		}
		body := buildCSV(
			t,
			header,
			[]string{
				"00-1",
				"J. Allen",
				"",
				"QB",
				"BUF",
				"WAS",
				"2026",
				"1",
				"REG",
				"",
				"NA",
				"",
				"1.25",
				"",
				"",
				"",
				"",
				"30",
				"",
				"",
				"",
				"200",
				"2",
				"",
				"",
				"",
				"",
			},
			[]string{
				"00-2", "P. Ricard", "Patrick Ricard", "FB", "BAL", "LA", "2026", "1", "REG",
				"", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "",
			},
			[]string{
				"", "", "", "", "BUF", "KC", "2026", "1", "REG",
				"", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "", "",
			},
		)
		server := csvServer(t, "/stats_player/stats_player_week_2026.csv", body)
		rows, err := nflverse.NewClient(server.URL, server.Client()).PlayerStats(t.Context(), 2026)
		require.NoError(t, err)
		require.Len(t, rows, 2, "row with empty player_id is dropped")
		assert.Equal(t, "J. Allen", rows[0].PlayerName, "falls back to player_name when player_display_name is empty")
		assert.Equal(t, "QB", rows[0].Position)
		assert.Equal(t, "WSH", rows[0].Opponent)
		assert.Equal(t, 30, rows[0].Attempts)
		assert.InDelta(t, 1.25, rows[0].PassingEPA, 1e-9)
		assert.Zero(t, rows[0].ReceivingEPA)
		assert.Zero(t, rows[0].AirYardsShare)
		assert.Equal(t, 200, rows[0].PassingYards)
		assert.Equal(t, 2, rows[0].PassingTDs)
		assert.Zero(t, rows[0].PassingAirYards, "missing optional advanced player columns default to zero")
		assert.Zero(t, rows[0].PassingYAC)
		assert.Zero(t, rows[0].DefSacks)
		assert.Zero(t, rows[0].DefQBHits)

		assert.Equal(t, "Patrick Ricard", rows[1].PlayerName)
		assert.Equal(t, "RB", rows[1].Position, "FB normalizes to RB")
		assert.Equal(t, "LAR", rows[1].Opponent)
	})

	t.Run("http error and invalid season", func(t *testing.T) {
		t.Parallel()
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		t.Cleanup(server.Close)

		c := nflverse.NewClient(server.URL, server.Client())
		_, err := c.Players(t.Context())
		require.Error(t, err)
		assert.Contains(t, err.Error(), "404")

		_, err = c.TeamStats(t.Context(), 0)
		require.Error(t, err)
		_, err = c.PlayerStats(t.Context(), -1)
		require.Error(t, err)
		_, err = c.SnapCounts(t.Context(), 0)
		require.Error(t, err)
		_, err = c.FFOpportunity(t.Context(), 0)
		require.Error(t, err)
		_, err = c.FFOpportunity(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "404")
		_, err = c.NextGenPassing(t.Context(), 0)
		require.Error(t, err)
		_, err = c.NextGenRushing(t.Context(), -1)
		require.Error(t, err)
		_, err = c.NextGenReceiving(t.Context(), 0)
		require.Error(t, err)
		_, err = c.NextGenPassing(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "404")
	})

	t.Run("next gen missing required column and bad float", func(t *testing.T) {
		t.Parallel()
		missingBody := buildCSV(t, []string{"season", "week"}, []string{"2026", "9"})
		missingSrv := multiCSVServer(t, map[string][]byte{
			"/nextgen_stats/ngs_rushing.csv": missingBody,
		})
		_, err := nflverse.NewClient(missingSrv.URL, missingSrv.Client()).NextGenRushing(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required columns")
		assert.Contains(t, err.Error(), "player_gsis_id")

		header := []string{"season", "season_type", "week", "player_gsis_id", "avg_time_to_throw"}
		badBody := buildCSV(t, header, []string{"2026", "REG", "9", "00-1", "bad"})
		badSrv := multiCSVServer(t, map[string][]byte{
			"/nextgen_stats/ngs_passing.csv": badBody,
		})
		_, err = nflverse.NewClient(badSrv.URL, badSrv.Client()).NextGenPassing(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "row 2")
		assert.Contains(t, err.Error(), "avg_time_to_throw")
	})

	t.Run("ff opportunity missing required column and bad float", func(t *testing.T) {
		t.Parallel()
		missingBody := buildCSV(t, []string{"season", "week"}, []string{"2026", "1"})
		missingSrv := csvServer(t, "/ff_opportunity/ep_weekly_2026.csv", missingBody)
		_, err := nflverse.NewClient(missingSrv.URL, missingSrv.Client()).FFOpportunity(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "missing required columns")

		header := []string{
			"season", "posteam", "week", "player_id", "full_name", "position",
			"receptions_exp", "pass_yards_gained_exp", "rec_yards_gained_exp",
			"rush_yards_gained_exp", "pass_touchdown_exp", "rec_touchdown_exp",
			"rush_touchdown_exp",
		}
		badBody := buildCSV(t, header,
			[]string{"2026", "BUF", "1", "00-1", "Josh Allen", "QB", "0", "bad", "0", "0", "0", "0", "0"},
		)
		badSrv := csvServer(t, "/ff_opportunity/ep_weekly_2026.csv", badBody)
		_, err = nflverse.NewClient(badSrv.URL, badSrv.Client()).FFOpportunity(t.Context(), 2026)
		require.Error(t, err)
		assert.Contains(t, err.Error(), "row 2")
		assert.Contains(t, err.Error(), "pass_yards_gained_exp")
	})
}
