package db_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

func TestUpsertNFLversePlayerIDsIdempotentAndUpdate(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	first := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	second := first.Add(24 * time.Hour)

	row := db.NFLversePlayerID{
		ESPNID:    "4362628",
		GSISID:    "00-0036900",
		PFRID:     "ChasJa00",
		UpdatedAt: first,
	}
	changed, err := store.UpsertNFLversePlayerIDs(t.Context(), []db.NFLversePlayerID{row})
	require.NoError(t, err)
	assert.True(t, changed)

	stored, ok, err := store.NFLversePlayerIDByESPN(t.Context(), "4362628")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, row, stored)

	// Rerunning with identical values at a later timestamp leaves updated_at untouched.
	again := row
	again.UpdatedAt = second
	changed, err = store.UpsertNFLversePlayerIDs(t.Context(), []db.NFLversePlayerID{again})
	require.NoError(t, err)
	assert.False(t, changed)

	stored, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "4362628")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, first, stored.UpdatedAt)

	// Changing pfr_id updates the row and bumps updated_at.
	again.PFRID = "ChasJa01"
	changed, err = store.UpsertNFLversePlayerIDs(t.Context(), []db.NFLversePlayerID{again})
	require.NoError(t, err)
	assert.True(t, changed)

	stored, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "4362628")
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, again, stored)

	_, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "missing")
	require.NoError(t, err)
	assert.False(t, ok)
}

func TestUpsertNFLverseTeamWeeksIdempotentAndQuery(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	first := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	second := first.Add(6 * time.Hour)

	rows := []db.NFLverseTeamWeek{
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           8,
			Team:              "BUF",
			OffPassEPA:        12.4,
			OffRushEPA:        3.1,
			DefPassEPAAllowed: -4.2,
			DefRushEPAAllowed: -1.5,
			PlaysPerGame:      64,
			PassRate:          0.5625,
			UpdatedAt:         first,
		},
		{
			Season:            2026,
			SeasonType:        2,
			WeekNum:           7,
			Team:              "ATL",
			OffPassEPA:        5.0,
			OffRushEPA:        2.0,
			DefPassEPAAllowed: 1.5,
			DefRushEPAAllowed: -0.5,
			PlaysPerGame:      60,
			PassRate:          0.5,
			UpdatedAt:         first,
		},
	}

	changed, err := store.UpsertNFLverseTeamWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	got, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	require.Len(t, got, 2)
	assert.Equal(t, rows[1], got[0], "ordered by week_num ASC")
	assert.Equal(t, rows[0], got[1])

	// Idempotent rerun does not bump updated_at.
	rows[0].UpdatedAt = second
	rows[1].UpdatedAt = second
	changed, err = store.UpsertNFLverseTeamWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.False(t, changed)

	got, err = store.NFLverseTeamWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	assert.Equal(t, first, got[0].UpdatedAt)
	assert.Equal(t, first, got[1].UpdatedAt)

	// Changing a metric updates the row.
	rows[0].OffPassEPA = 14.0
	changed, err = store.UpsertNFLverseTeamWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	got, err = store.NFLverseTeamWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	assert.InDelta(t, 14.0, got[1].OffPassEPA, 1e-9)
	assert.Equal(t, second, got[1].UpdatedAt)
}

func TestUpsertNFLversePlayerWeeksIdempotentAndQuery(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	first := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	second := first.Add(6 * time.Hour)

	rows := []db.NFLversePlayerWeek{
		{
			ESPNID:        "4362628",
			Season:        2026,
			SeasonType:    2,
			WeekNum:       7,
			Team:          "CIN",
			Opponent:      "CLE",
			PlayerName:    "Ja'Marr Chase",
			Position:      "WR",
			OffenseSnaps:  62,
			OffensePct:    0.94,
			TargetShare:   0.29,
			AirYardsShare: 0.41,
			WOPR:          0.72,
			Carries:       0,
			Targets:       11,
			Receptions:    8,
			RecYds:        112,
			RecTDs:        1,
			TotalEPA:      8.4,
			RZOpps:        2,
			UpdatedAt:     first,
		},
		{
			ESPNID:        "4362628",
			Season:        2026,
			SeasonType:    2,
			WeekNum:       8,
			Team:          "CIN",
			Opponent:      "BAL",
			PlayerName:    "Ja'Marr Chase",
			Position:      "WR",
			OffenseSnaps:  65,
			OffensePct:    0.96,
			TargetShare:   0.33,
			AirYardsShare: 0.45,
			WOPR:          0.81,
			Carries:       1,
			RushYds:       6,
			Targets:       13,
			Receptions:    10,
			RecYds:        148,
			RecTDs:        2,
			TotalEPA:      11.2,
			RZOpps:        3,
			ExpRecYds:     118.4,
			ExpReceptions: 8.6,
			ExpRecTDs:     1.1,
			CarryShare:    0.04,
			UpdatedAt:     first,
		},
	}

	changed, err := store.UpsertNFLversePlayerWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	byPlayer, err := store.NFLversePlayerWeeksForPlayer(t.Context(), "4362628", 2026, 2)
	require.NoError(t, err)
	require.Len(t, byPlayer, 2)
	assert.Equal(t, 8, byPlayer[0].WeekNum, "ordered most recent week first")
	assert.Equal(t, 7, byPlayer[1].WeekNum)

	bySeason, err := store.NFLversePlayerWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	assert.Equal(t, byPlayer, bySeason)

	// Idempotent rerun reports unchanged.
	rows[0].UpdatedAt = second
	rows[1].UpdatedAt = second
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.False(t, changed)

	// Changing snap pct updates only that row.
	rows[1].OffensePct = 0.98
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	byPlayer, err = store.NFLversePlayerWeeksForPlayer(t.Context(), "4362628", 2026, 2)
	require.NoError(t, err)
	assert.InDelta(t, 0.98, byPlayer[0].OffensePct, 1e-9)
	assert.InDelta(t, 118.4, byPlayer[0].ExpRecYds, 1e-9)
	assert.InDelta(t, 8.6, byPlayer[0].ExpReceptions, 1e-9)
	assert.InDelta(t, 1.1, byPlayer[0].ExpRecTDs, 1e-9)
	assert.InDelta(t, 0.04, byPlayer[0].CarryShare, 1e-9)
	assert.Equal(t, second, byPlayer[0].UpdatedAt)
	assert.Equal(t, first, byPlayer[1].UpdatedAt)

	// Changing v2 opportunity / carry_share / cpoe fields triggers an update.
	rows[1].ExpRecYds = 121.0
	rows[1].CarryShare = 0.05
	rows[1].CPOE = 3.2
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	byPlayer, err = store.NFLversePlayerWeeksForPlayer(t.Context(), "4362628", 2026, 2)
	require.NoError(t, err)
	assert.InDelta(t, 121.0, byPlayer[0].ExpRecYds, 1e-9)
	assert.InDelta(t, 0.05, byPlayer[0].CarryShare, 1e-9)
	assert.InDelta(t, 3.2, byPlayer[0].CPOE, 1e-9)

	batch, err := store.NFLversePlayerWeeksForPlayers(t.Context(), []string{"4362628", "missing"}, 2026, 2)
	require.NoError(t, err)
	assert.Equal(t, byPlayer, batch["4362628"])
	assert.Empty(t, batch["missing"])

	emptyBatch, err := store.NFLversePlayerWeeksForPlayers(t.Context(), nil, 2026, 2)
	require.NoError(t, err)
	assert.Empty(t, emptyBatch)

	// Multi-season-type queries merge regular and postseason rows in expected order.
	_, err = store.UpsertNFLverseTeamWeeks(t.Context(), []db.NFLverseTeamWeek{
		{Season: 2026, SeasonType: 2, WeekNum: 18, Team: "CIN", OffPassEPA: 0.10, UpdatedAt: first},
		{Season: 2026, SeasonType: 3, WeekNum: 1, Team: "CIN", OffPassEPA: 0.25, UpdatedAt: second},
	})
	require.NoError(t, err)
	teamMerged, err := store.NFLverseTeamWeeksForSeasonTypes(t.Context(), 2026, 2, 3)
	require.NoError(t, err)
	require.Len(t, teamMerged, 2)
	assert.Equal(t, 2, teamMerged[0].SeasonType)
	assert.Equal(t, 3, teamMerged[1].SeasonType)

	_, err = store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			ESPNID:     "4362628",
			Season:     2026,
			SeasonType: 3,
			WeekNum:    1,
			Team:       "CIN",
			Opponent:   "BAL",
			PlayerName: "Ja'Marr Chase",
			Position:   "WR",
			OffensePct: 0.99,
			RecYds:     130,
			UpdatedAt:  second,
		},
	})
	require.NoError(t, err)
	playerMerged, err := store.NFLversePlayerWeeksForPlayersTypes(t.Context(), []string{"4362628"}, 2026, 2, 3)
	require.NoError(t, err)
	require.Len(t, playerMerged["4362628"], 3)
	assert.Equal(t, 3, playerMerged["4362628"][0].SeasonType, "postseason week comes first")
	assert.Equal(t, 8, playerMerged["4362628"][1].WeekNum)
	assert.Equal(t, 7, playerMerged["4362628"][2].WeekNum)

	// Opponent + position queries return matching rows across season types,
	// normalizing FB/HB to RB.
	_, err = store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			ESPNID:     "4429202",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    6,
			Team:       "PIT",
			Opponent:   "BAL",
			PlayerName: "Back One",
			Position:   "HB",
			RushYds:    88,
			UpdatedAt:  first,
		},
		{
			ESPNID:     "3915511",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    8,
			Team:       "CIN",
			Opponent:   "BAL",
			PlayerName: "Joe Burrow",
			Position:   "QB",
			PassAtt:    36,
			PassYds:    310,
			PassTDs:    3,
			UpdatedAt:  first,
		},
	})
	require.NoError(t, err)

	vsBALWR, err := store.NFLversePlayerWeeksAgainstOpponent(t.Context(), "BAL", "WR", 2026, 2, 3)
	require.NoError(t, err)
	require.Len(t, vsBALWR, 2)
	assert.Equal(t, 3, vsBALWR[0].SeasonType)
	assert.Equal(t, 130, vsBALWR[0].RecYds)
	assert.Equal(t, 2, vsBALWR[1].SeasonType)
	assert.Equal(t, 8, vsBALWR[1].WeekNum)

	vsBALRB, err := store.NFLversePlayerWeeksAgainstOpponent(t.Context(), "bal", "fb", 2026, 2)
	require.NoError(t, err)
	require.Len(t, vsBALRB, 1)
	assert.Equal(t, "RB", vsBALRB[0].Position)
	assert.Equal(t, 88, vsBALRB[0].RushYds)

	allWRs, err := store.NFLversePlayerWeeksForPositionTypes(t.Context(), "WR", 2026, 2, 3)
	require.NoError(t, err)
	require.Len(t, allWRs, 3)
	assert.Equal(t, 3, allWRs[0].SeasonType)
	assert.Equal(t, 8, allWRs[1].WeekNum)
	assert.Equal(t, 7, allWRs[2].WeekNum)

	emptyOpp, err := store.NFLversePlayerWeeksAgainstOpponent(t.Context(), "", "WR", 2026, 2)
	require.NoError(t, err)
	assert.Empty(t, emptyOpp)

	emptyPos, err := store.NFLversePlayerWeeksForPositionTypes(t.Context(), "WR", 2026)
	require.NoError(t, err)
	assert.Empty(t, emptyPos)

	seasonAll, err := store.NFLversePlayerWeeksForSeasonTypes(t.Context(), 2026, 2, 3)
	require.NoError(t, err)
	require.Len(t, seasonAll, 5)
	assert.Equal(t, 3, seasonAll[0].SeasonType)
	assert.Equal(t, 8, seasonAll[1].WeekNum)
	assert.Equal(t, 7, seasonAll[3].WeekNum)
	assert.Equal(t, 6, seasonAll[4].WeekNum)

	emptySeasonTypes, err := store.NFLversePlayerWeeksForSeasonTypes(t.Context(), 2026)
	require.NoError(t, err)
	assert.Empty(t, emptySeasonTypes)
}

func TestUpsertNFLverseAdvancedStatsRoundTrip(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	first := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	second := first.Add(6 * time.Hour)
	ptr := func(v float64) *float64 { return &v }

	teamRows := []db.NFLverseTeamWeek{{
		Season:        2026,
		SeasonType:    2,
		WeekNum:       9,
		Team:          "BUF",
		OffPassEPA:    10.5,
		OffRushEPA:    2.5,
		PlaysPerGame:  64,
		PassRate:      0.62,
		SacksSuffered: 2,
		DefSacks:      3.5,
		DefQBHits:     8,
		UpdatedAt:     first,
	}}
	changed, err := store.UpsertNFLverseTeamWeeks(t.Context(), teamRows)
	require.NoError(t, err)
	assert.True(t, changed)

	gotTeams, err := store.NFLverseTeamWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	require.Len(t, gotTeams, 1)
	assert.Equal(t, teamRows[0], gotTeams[0])

	teamRows[0].UpdatedAt = second
	changed, err = store.UpsertNFLverseTeamWeeks(t.Context(), teamRows)
	require.NoError(t, err)
	assert.False(t, changed, "identical advanced team stats do not bump updated_at")

	teamRows[0].DefSacks = 4.0
	changed, err = store.UpsertNFLverseTeamWeeks(t.Context(), teamRows)
	require.NoError(t, err)
	assert.True(t, changed, "a new pass-rush value triggers an update")
	gotTeams, err = store.NFLverseTeamWeeksForSeason(t.Context(), 2026, 2)
	require.NoError(t, err)
	assert.InDelta(t, 4.0, gotTeams[0].DefSacks, 1e-9)
	assert.Equal(t, second, gotTeams[0].UpdatedAt)

	playerRows := []db.NFLversePlayerWeek{
		{
			ESPNID:              "3915511",
			Season:              2026,
			SeasonType:          2,
			WeekNum:             9,
			Team:                "CIN",
			PlayerName:          "Joe Burrow",
			Position:            "QB",
			DefenseSnaps:        0,
			DefensePct:          0,
			PassAirYards:        245,
			PassYAC:             120,
			PassInts:            1,
			ExpPassInts:         0.85,
			SacksSuffered:       2,
			Pass20:              3,
			NGSTimeToThrow:      ptr(2.65),
			NGSAggressiveness:   ptr(14.5),
			NGSIntendedAirYards: ptr(8.2),
			UpdatedAt:           first,
		},
		{
			ESPNID:           "4362628",
			Season:           2026,
			SeasonType:       2,
			WeekNum:          9,
			Team:             "CIN",
			PlayerName:       "Ja'Marr Chase",
			Position:         "WR",
			RecAirYards:      130,
			RecYAC:           42,
			Rec20:            2,
			Rec40:            1,
			NGSAvgSeparation: ptr(3.1),
			NGSAvgCushion:    ptr(5.4),
			NGSYACAboveExp:   ptr(1.2),
			UpdatedAt:        first,
		},
		{
			ESPNID:     "4429202",
			Season:     2026,
			SeasonType: 2,
			WeekNum:    9,
			Team:       "CIN",
			PlayerName: "Chase Brown",
			Position:   "RB",
			Rush20:     1,
			UpdatedAt:  first,
		},
	}
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), playerRows)
	require.NoError(t, err)
	assert.True(t, changed)

	burrowRows, err := store.NFLversePlayerWeeksForPlayer(t.Context(), "3915511", 2026, 2)
	require.NoError(t, err)
	require.Len(t, burrowRows, 1)
	assert.Equal(t, playerRows[0], burrowRows[0])
	assert.Nil(t, burrowRows[0].NGSStackedBoxPct)
	assert.Nil(t, burrowRows[0].NGSAvgSeparation)

	chaseRows, err := store.NFLversePlayerWeeksForPlayer(t.Context(), "4362628", 2026, 2)
	require.NoError(t, err)
	require.Len(t, chaseRows, 1)
	assert.Equal(t, playerRows[1], chaseRows[0])

	brownRows, err := store.NFLversePlayerWeeksForPlayer(t.Context(), "4429202", 2026, 2)
	require.NoError(t, err)
	require.Len(t, brownRows, 1)
	assert.Equal(t, playerRows[2], brownRows[0])
	assert.Nil(t, brownRows[0].NGSTimeToThrow)

	// Idempotent rerun leaves every row unchanged.
	for i := range playerRows {
		playerRows[i].UpdatedAt = second
	}
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), playerRows)
	require.NoError(t, err)
	assert.False(t, changed)

	// Changing a nullable NGS value updates the row and its timestamp.
	playerRows[0].NGSTimeToThrow = ptr(2.9)
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), playerRows)
	require.NoError(t, err)
	assert.True(t, changed)
	byPlayer, err := store.NFLversePlayerWeeksForPlayer(t.Context(), "3915511", 2026, 2)
	require.NoError(t, err)
	require.NotNil(t, byPlayer[0].NGSTimeToThrow)
	assert.InDelta(t, 2.9, *byPlayer[0].NGSTimeToThrow, 1e-9)
	assert.Equal(t, second, byPlayer[0].UpdatedAt)

	// Setting an NGS value back to NULL also updates the row.
	playerRows[0].NGSTimeToThrow = nil
	changed, err = store.UpsertNFLversePlayerWeeks(t.Context(), playerRows)
	require.NoError(t, err)
	assert.True(t, changed)
	byPlayer, err = store.NFLversePlayerWeeksForPlayer(t.Context(), "3915511", 2026, 2)
	require.NoError(t, err)
	assert.Nil(t, byPlayer[0].NGSTimeToThrow)
}

func TestPruneNFLversePlayersRemovesStaleRows(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	_, err := store.UpsertNFLversePlayerIDs(t.Context(), []db.NFLversePlayerID{
		{ESPNID: "4362628", GSISID: "00-0036900", PFRID: "ChasJa00", UpdatedAt: now},
		{ESPNID: "4360635", GSISID: "00-0037809", PFRID: "OkonCh00", UpdatedAt: now},
		{ESPNID: "14856", GSISID: "00-0028830", PFRID: "AaitIs00", UpdatedAt: now},
	})
	require.NoError(t, err)
	_, err = store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{ESPNID: "4362628", NormName: "jamarr chase", UpdatedAt: now},
		{ESPNID: "14856", NormName: "isaako aaitui", UpdatedAt: now},
	})
	require.NoError(t, err)

	// An empty keep list never wipes the tables.
	changed, err := store.PruneNFLversePlayers(t.Context(), nil)
	require.NoError(t, err)
	assert.False(t, changed)
	_, ok, err := store.NFLversePlayerIDByESPN(t.Context(), "14856")
	require.NoError(t, err)
	assert.True(t, ok)

	changed, err = store.PruneNFLversePlayers(t.Context(), []string{"4362628", "4360635"})
	require.NoError(t, err)
	assert.True(t, changed)

	_, ok, err = store.NFLversePlayerIDByESPN(t.Context(), "14856")
	require.NoError(t, err)
	assert.False(t, ok, "the retired player's crosswalk row is gone")
	aliases, err := store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"14856", "4362628"})
	require.NoError(t, err)
	assert.Equal(t, []db.NFLversePlayerAlias{
		{ESPNID: "4362628", NormName: "jamarr chase", UpdatedAt: now},
	}, aliases)

	// A second prune with the same keep set changes nothing.
	changed, err = store.PruneNFLversePlayers(t.Context(), []string{"4362628", "4360635"})
	require.NoError(t, err)
	assert.False(t, changed)
}

func TestUpsertNFLversePlayerAliasesIdempotentAndQuery(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	first := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
	second := first.Add(24 * time.Hour)

	// Empty input reports no changes and returns no aliases.
	changed, err := store.UpsertNFLversePlayerAliases(t.Context(), nil)
	require.NoError(t, err)
	assert.False(t, changed)

	got, err := store.NFLversePlayerAliasesForESPNIDs(t.Context(), nil)
	require.NoError(t, err)
	assert.Empty(t, got)

	got, err = store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{""})
	require.NoError(t, err)
	assert.Empty(t, got)

	rows := []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "chigoziem okonkwo", UpdatedAt: first},
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: first},
		{ESPNID: "4362628", NormName: "jamarr chase", UpdatedAt: first},
	}
	changed, err = store.UpsertNFLversePlayerAliases(t.Context(), rows)
	require.NoError(t, err)
	assert.True(t, changed)

	// Querying with duplicate IDs, empty strings, and missing IDs returns sorted aliases.
	got, err = store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"", "4360635", "4360635", "missing"})
	require.NoError(t, err)
	assert.Equal(t, []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: first},
		{ESPNID: "4360635", NormName: "chigoziem okonkwo", UpdatedAt: first},
	}, got)

	// Rerunning with identical pairs at a later timestamp leaves updated_at untouched.
	again := []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: second},
		{ESPNID: "4360635", NormName: "chigoziem okonkwo", UpdatedAt: second},
	}
	changed, err = store.UpsertNFLversePlayerAliases(t.Context(), again)
	require.NoError(t, err)
	assert.False(t, changed)

	got, err = store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"4360635"})
	require.NoError(t, err)
	assert.Equal(t, first, got[0].UpdatedAt)
	assert.Equal(t, first, got[1].UpdatedAt)

	// Adding a new alias alongside an existing one reports changed=true and preserves old updated_at.
	changed, err = store.UpsertNFLversePlayerAliases(t.Context(), []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: second},
		{ESPNID: "4360635", NormName: "c okonkwo", UpdatedAt: second},
	})
	require.NoError(t, err)
	assert.True(t, changed)

	got, err = store.NFLversePlayerAliasesForESPNIDs(t.Context(), []string{"4360635", "4362628"})
	require.NoError(t, err)
	assert.Equal(t, []db.NFLversePlayerAlias{
		{ESPNID: "4360635", NormName: "c okonkwo", UpdatedAt: second},
		{ESPNID: "4360635", NormName: "chig okonkwo", UpdatedAt: first},
		{ESPNID: "4360635", NormName: "chigoziem okonkwo", UpdatedAt: first},
		{ESPNID: "4362628", NormName: "jamarr chase", UpdatedAt: first},
	}, got)
}

func TestNFLversePlayerFormerTeams(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	rows := []db.NFLversePlayerWeek{
		{ESPNID: "p1", Season: 2022, SeasonType: 2, WeekNum: 1, Team: "TEN", UpdatedAt: now},
		{ESPNID: "p1", Season: 2024, SeasonType: 2, WeekNum: 1, Team: "MIA", UpdatedAt: now},
		{ESPNID: "p1", Season: 2024, SeasonType: 2, WeekNum: 2, Team: "MIA", UpdatedAt: now},
		{ESPNID: "p1", Season: 2025, SeasonType: 2, WeekNum: 1, Team: "MIA", UpdatedAt: now},
		{ESPNID: "p1", Season: 2026, SeasonType: 2, WeekNum: 1, Team: "BUF", UpdatedAt: now},
		{ESPNID: "p2", Season: 2025, SeasonType: 2, WeekNum: 1, Team: "NYJ", UpdatedAt: now},
	}
	_, err := store.UpsertNFLversePlayerWeeks(t.Context(), rows)
	require.NoError(t, err)

	got, err := store.NFLversePlayerFormerTeams(t.Context(), []string{"p1", "p2", "missing"}, 2023, 2026)
	require.NoError(t, err)
	assert.Equal(t, map[string]int{"MIA": 3, "BUF": 1}, got["p1"], "2022 TEN row outside minSeason must be excluded")
	assert.Equal(t, map[string]int{"NYJ": 1}, got["p2"])
	assert.Empty(t, got["missing"])

	empty, err := store.NFLversePlayerFormerTeams(t.Context(), nil, 2023, 2026)
	require.NoError(t, err)
	assert.Empty(t, empty)
}

func TestNFLverseVacatedRowsForTeamsTypesAndSignalsVersion(t *testing.T) {
	t.Parallel()

	store, _ := openTestStore(t)
	now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)

	v0 := store.SignalsVersion()
	changed, err := store.UpsertNFLversePlayerWeeks(t.Context(), []db.NFLversePlayerWeek{
		{
			ESPNID: "wr1", Season: 2026, SeasonType: 2, WeekNum: 1, Team: "BUF",
			PlayerName: "Alpha WR", Position: "WR", OffenseSnaps: 55, OffensePct: 0.90,
			TargetShare: 0.28, Targets: 10, UpdatedAt: now,
		},
		{
			ESPNID: "rb1", Season: 2026, SeasonType: 2, WeekNum: 1, Team: "KC",
			PlayerName: "Lead RB", Position: "RB", OffenseSnaps: 42, OffensePct: 0.72,
			CarryShare: 0.65, Carries: 18, UpdatedAt: now,
		},
		{
			ESPNID: "wr2", Season: 2025, SeasonType: 2, WeekNum: 1, Team: "BUF",
			PlayerName: "Old WR", Position: "WR", OffenseSnaps: 50, OffensePct: 0.80,
			TargetShare: 0.20, Targets: 7, UpdatedAt: now,
		},
	})
	require.NoError(t, err)
	assert.True(t, changed)
	assert.Greater(t, store.SignalsVersion(), v0, "UpsertNFLversePlayerWeeks must bump SignalsVersion")

	got, err := store.NFLverseVacatedRowsForTeamsTypes(t.Context(), []string{"BUF"}, 2026, 2)
	require.NoError(t, err)
	require.Len(t, got, 1)
	assert.Equal(t, db.NFLverseVacatedRow{
		ESPNID:       "wr1",
		WeekNum:      1,
		Team:         "BUF",
		PlayerName:   "Alpha WR",
		Position:     "WR",
		OffenseSnaps: 55,
		OffensePct:   0.90,
		TargetShare:  0.28,
		Targets:      10,
	}, got[0])

	empty, err := store.NFLverseVacatedRowsForTeamsTypes(t.Context(), nil, 2026, 2)
	require.NoError(t, err)
	assert.Empty(t, empty)
}
