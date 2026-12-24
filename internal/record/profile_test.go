package record_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

func TestBuildProfileBestAndWorstBets(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	leg := func(
		id, season, week int64,
		odds int,
		result parlay.Result,
	) record.ProfileLeg {
		return record.ProfileLeg{
			LegID:         id,
			SlipID:        id,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week: db.Week{
				Season:     int(season),
				SeasonType: 2,
				WeekNum:    int(week),
			},
			Odds:   odds,
			Result: result,
		}
	}

	profile := record.BuildProfile(record.ProfileInput{Legs: []record.ProfileLeg{
		leg(1, 2025, 1, 300, parlay.Won),
		leg(2, 2025, 2, 300, parlay.Won),
		leg(3, 2025, 2, 200, parlay.Won),
		leg(4, 2025, 3, 150, parlay.Won),
		leg(5, 2025, 4, -110, parlay.Won),
		leg(6, 2025, 5, 900, parlay.Push),
		leg(7, 2025, 5, 900, parlay.Void),
		leg(10, 2025, 1, -300, parlay.Lost),
		leg(11, 2025, 2, -300, parlay.Lost),
		leg(12, 2025, 3, -500, parlay.Lost),
		leg(13, 2025, 4, -250, parlay.Lost),
		leg(14, 2025, 5, 400, parlay.Lost),
		leg(15, 2025, 6, -600, parlay.Won),
	}})

	require.Len(t, profile.BestBets, 3)
	assert.Equal(t, []int64{2, 1, 3}, []int64{
		profile.BestBets[0].LegID,
		profile.BestBets[1].LegID,
		profile.BestBets[2].LegID,
	})
	require.Len(t, profile.WorstBets, 3)
	assert.Equal(t, []int64{12, 11, 10}, []int64{
		profile.WorstBets[0].LegID,
		profile.WorstBets[1].LegID,
		profile.WorstBets[2].LegID,
	})
}

func TestBuildProfileWorstBeats(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	peak := func(v int) *int { return &v }
	beat := func(
		slipID, week int64,
		legCount, lostCount int,
		peakPct *int,
		decidingLegID int64,
	) record.ProfileSlipBeat {
		return record.ProfileSlipBeat{
			SlipID:        slipID,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: int(week)},
			LegCount:      legCount,
			LostLegCount:  lostCount,
			LivePeakPct:   peakPct,
			DecidingLegID: decidingLegID,
		}
	}

	profile := record.BuildProfile(record.ProfileInput{Beats: []record.ProfileSlipBeat{
		beat(1, 1, 5, 2, peak(80), 0),  // older peak 80
		beat(2, 2, 5, 2, peak(80), 0),  // newer peak 80
		beat(3, 3, 4, 1, peak(50), 30), // over the 50% bar
		beat(4, 4, 5, 1, peak(49), 40), // usable history below bar: excluded
		beat(5, 5, 10, 2, nil, 0),      // missed two legs
		beat(6, 1, 5, 1, nil, 60),
		beat(7, 2, 7, 1, nil, 70),
	}})

	require.Len(t, profile.WorstBeats, 3)
	assert.Equal(t, []int64{2, 1, 3}, []int64{
		profile.WorstBeats[0].SlipID,
		profile.WorstBeats[1].SlipID,
		profile.WorstBeats[2].SlipID,
	})
	require.NotNil(t, profile.WorstBeats[0].PeakPct)
	assert.Equal(t, 80, *profile.WorstBeats[0].PeakPct)
	require.NotNil(t, profile.WorstBeats[2].PeakPct)
	assert.Equal(t, 50, *profile.WorstBeats[2].PeakPct)

	// One-leg misses fall in after peak slips, most legs first.
	withoutPeaks := record.BuildProfile(record.ProfileInput{Beats: []record.ProfileSlipBeat{
		beat(6, 1, 5, 1, nil, 60),
		beat(7, 2, 7, 1, nil, 70),
		beat(8, 3, 2, 1, nil, 80),
	}})
	require.Len(t, withoutPeaks.WorstBeats, 3)
	assert.Equal(t, []int64{7, 6, 8}, []int64{
		withoutPeaks.WorstBeats[0].SlipID,
		withoutPeaks.WorstBeats[1].SlipID,
		withoutPeaks.WorstBeats[2].SlipID,
	})
}

func TestBuildProfileBackingAndTallies(t *testing.T) {
	t.Parallel()

	game := &record.ProfileGame{HomeTeam: "BUF", AwayTeam: "MIA"}
	base := func(id int64, week int, market, team, side string, odds int, result parlay.Result) record.ProfileLeg {
		return record.ProfileLeg{
			LegID:         id,
			SlipID:        id,
			SlipName:      "Slip",
			SlipCreatedAt: time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC),
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: week},
			MarketType:    market,
			Team:          team,
			Side:          side,
			Odds:          odds,
			Result:        result,
		}
	}
	withGame := func(leg record.ProfileLeg) record.ProfileLeg {
		leg.Game = game
		return leg
	}
	player := func(
		id int64,
		week int,
		name, playerID, side string,
		odds int,
		result parlay.Result,
	) record.ProfileLeg {
		leg := base(id, week, "PASS_YDS", "BUF", side, odds, result)
		leg.PlayerName = name
		leg.PlayerID = playerID
		return leg
	}

	profile := record.BuildProfile(record.ProfileInput{Legs: []record.ProfileLeg{
		withGame(base(1, 1, "SPREAD", "BUF", "TEAM", -110, parlay.Won)),
		withGame(base(2, 2, "ML", "BUF", "TEAM", 150, parlay.Lost)),
		withGame(base(3, 3, "ML", "MIA", "TEAM", -110, parlay.Lost)),
		withGame(base(4, 4, "TEAM_TOTAL", "BUF", "OVER", -110, parlay.Won)),
		withGame(base(5, 5, "TEAM_TOTAL", "MIA", "UNDER", -110, parlay.Won)),
		withGame(base(6, 6, "TOTAL", "", "OVER", -110, parlay.Won)),
		player(7, 7, "Josh Allen", "1", "OVER", -110, parlay.Won),
		player(8, 8, "Josh Allen (BUF)", "", "UNDER", -110, parlay.Lost),
		player(9, 9, "Ja'Marr Chase", "", "OVER", 200, parlay.Won),
		player(10, 10, "Ja'Marr Chase (CIN)", "", "UNDER", -110, parlay.Lost),
		player(11, 11, "Josh Allen", "1", "OVER", -500, parlay.Push),
		player(12, 12, "Ghost Player", "99", "OVER", -110, parlay.Lost),
		base(13, 13, "ML", "KC", "TEAM", -110, parlay.Won),
	}})

	buf := findTeamTally(t, profile.TeamTallies, "BUF")
	assert.Equal(t, 3, buf.Backed)
	assert.Equal(t, 2, buf.BackedWins)
	assert.Equal(t, 1, buf.BackedLosses)
	assert.Equal(t, 1, buf.Against)
	assert.Equal(t, 1, buf.AgainstLosses)
	assert.Equal(t, 3, buf.Legs)
	assert.Equal(t, 2, buf.Wins)
	assert.Equal(t, 1, buf.Losses)
	assert.InDelta(t, 2*parlay.AmericanToDecimal(-110)-3, buf.UnitsPL, 1e-9)

	mia := findTeamTally(t, profile.TeamTallies, "MIA")
	assert.Equal(t, 1, mia.Backed)
	assert.Equal(t, 3, mia.Against)
	assert.Equal(t, 2, mia.AgainstWins)
	assert.Equal(t, 1, mia.AgainstLosses)
	assert.Equal(t, 2, mia.Legs, "player props with a team abbrev do not count for team luck")

	kc := findTeamTally(t, profile.TeamTallies, "KC")
	assert.Equal(t, 1, kc.Backed)
	assert.Zero(t, kc.Against, "an unlinked game has no opponent")

	josh := findPlayerTally(t, profile.PlayerTallies, "Josh Allen")
	assert.Equal(t, "1", josh.PlayerID)
	assert.Equal(t, 1, josh.Backed)
	assert.Equal(t, 1, josh.BackedWins)
	assert.Equal(t, 1, josh.Against)
	assert.Equal(t, 1, josh.AgainstLosses)
	assert.Equal(t, 2, josh.Legs)
	assert.Equal(t, 1, josh.Wins)
	assert.Equal(t, 1, josh.Losses)
	assert.InDelta(t, parlay.AmericanToDecimal(-110)-2, josh.UnitsPL, 1e-9)

	chase := findPlayerTally(t, profile.PlayerTallies, "Ja'Marr Chase")
	assert.Equal(t, 2, chase.Legs)
	assert.Equal(t, 1, chase.Backed)
	assert.Equal(t, 1, chase.Against)
	assert.InDelta(t, parlay.AmericanToDecimal(200)-2, chase.UnitsPL, 1e-9)

	ghost := findPlayerTally(t, profile.PlayerTallies, "Ghost Player")
	assert.Equal(t, "99", ghost.PlayerID)
	assert.Equal(t, 1, ghost.Legs)

	require.Len(t, profile.RideOrDieTeams, 1)
	assert.Equal(t, "BUF", profile.RideOrDieTeams[0].Team)
	require.Len(t, profile.CantStandTeams, 1)
	assert.Equal(t, "MIA", profile.CantStandTeams[0].Team)
}

func TestBuildProfileTallyMinimumsAndLimits(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	nextID := int64(0)
	leg := func(market, team, playerName, side string, odds int, result parlay.Result) record.ProfileLeg {
		nextID++
		leg := record.ProfileLeg{
			LegID:         nextID,
			SlipID:        nextID,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			MarketType:    market,
			Team:          team,
			PlayerName:    playerName,
			Side:          side,
			Odds:          odds,
			Result:        result,
		}
		return leg
	}
	teamLeg := func(team string, wins, odds int) []record.ProfileLeg {
		out := make([]record.ProfileLeg, 0, 3)
		for i := range 3 {
			result := parlay.Won
			if i >= wins {
				result = parlay.Lost
			}
			out = append(out, leg("TEAM_TOTAL", team, "", "OVER", odds, result))
		}
		return out
	}
	playerLeg := func(name string, wins, odds int) []record.ProfileLeg {
		out := make([]record.ProfileLeg, 0, 3)
		for i := range 3 {
			result := parlay.Won
			if i >= wins {
				result = parlay.Lost
			}
			out = append(out, leg("REC_YDS", "BUF", name, "OVER", odds, result))
		}
		return out
	}

	var legs []record.ProfileLeg
	legs = append(legs, teamLeg("AAA", 3, 200)...)
	legs = append(legs, teamLeg("BBB", 3, -110)...)
	legs = append(legs, teamLeg("CCC", 1, -110)...)
	legs = append(legs, teamLeg("DDD", 0, -110)...)
	// EEE has only two legs, so it is below the 3-leg minimum.
	legs = append(legs,
		leg("TEAM_TOTAL", "EEE", "", "OVER", 500, parlay.Won),
		leg("TEAM_TOTAL", "EEE", "", "OVER", 500, parlay.Won),
	)
	legs = append(legs, playerLeg("Alpha Player", 3, 200)...)
	legs = append(legs, playerLeg("Beta Player", 3, -110)...)
	legs = append(legs, playerLeg("Gamma Player", 1, -110)...)
	legs = append(legs, playerLeg("Delta Player", 0, -110)...)
	legs = append(legs,
		leg("REC_YDS", "BUF", "Echo Player", "OVER", 500, parlay.Won),
		leg("REC_YDS", "BUF", "Echo Player", "OVER", 500, parlay.Won),
	)

	profile := record.BuildProfile(record.ProfileInput{Legs: legs})

	require.Len(t, profile.GoodLuckTeams, 2)
	assert.Equal(t, []string{"AAA", "BBB"}, []string{
		profile.GoodLuckTeams[0].Team,
		profile.GoodLuckTeams[1].Team,
	})
	require.Len(t, profile.BadLuckTeams, 2)
	assert.Equal(t, []string{"DDD", "CCC"}, []string{
		profile.BadLuckTeams[0].Team,
		profile.BadLuckTeams[1].Team,
	})
	require.Len(t, profile.GoodLuckPlayers, 2)
	assert.Equal(t, []string{"Alpha Player", "Beta Player"}, []string{
		profile.GoodLuckPlayers[0].PlayerName,
		profile.GoodLuckPlayers[1].PlayerName,
	})
	require.Len(t, profile.BadLuckPlayers, 2)
	assert.Equal(t, []string{"Delta Player", "Gamma Player"}, []string{
		profile.BadLuckPlayers[0].PlayerName,
		profile.BadLuckPlayers[1].PlayerName,
	})
}

func TestBuildProfileRideOrDieAndCantStandMinimums(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	game := &record.ProfileGame{HomeTeam: "BUF", AwayTeam: "MIA"}
	nextID := int64(0)
	leg := func(market, team, playerName, side string, result parlay.Result) record.ProfileLeg {
		nextID++
		return record.ProfileLeg{
			LegID:         nextID,
			SlipID:        nextID,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			MarketType:    market,
			Team:          team,
			PlayerName:    playerName,
			Side:          side,
			Odds:          -110,
			Result:        result,
			Game:          game,
		}
	}

	var legs []record.ProfileLeg
	// Two legs backing BUF, three backing MIA.
	legs = append(legs,
		leg("ML", "BUF", "", "TEAM", parlay.Won),
		leg("ML", "BUF", "", "TEAM", parlay.Won),
		leg("TEAM_TOTAL", "MIA", "", "OVER", parlay.Won),
		leg("TEAM_TOTAL", "MIA", "", "OVER", parlay.Won),
		leg("TEAM_TOTAL", "MIA", "", "OVER", parlay.Won),
	)
	// Three legs against BUF boosts Against for BUF, but BUF does not reach 3 Backed.
	// Player thresholds: two backing Tim, three backing Ann.
	legs = append(legs,
		leg("REC_YDS", "BUF", "Tim Player", "OVER", parlay.Won),
		leg("REC_YDS", "BUF", "Tim Player", "OVER", parlay.Won),
		leg("REC_YDS", "BUF", "Ann Player", "OVER", parlay.Won),
		leg("REC_YDS", "BUF", "Ann Player", "OVER", parlay.Won),
		leg("REC_YDS", "BUF", "Ann Player", "OVER", parlay.Won),
	)

	profile := record.BuildProfile(record.ProfileInput{Legs: legs})
	require.Len(t, profile.RideOrDieTeams, 1)
	assert.Equal(t, "MIA", profile.RideOrDieTeams[0].Team, "BUF has only 2 backing legs")
	assert.Empty(t, profile.CantStandTeams, "no team reached 3 legs against")
	require.Len(t, profile.RideOrDiePlayers, 1)
	assert.Equal(t, "Ann Player", profile.RideOrDiePlayers[0].PlayerName, "Tim has only 2 backing legs")
	assert.Empty(t, profile.CantStandPlayers)

	legs = append(legs,
		leg("REC_YDS", "BUF", "Tim Player", "OVER", parlay.Won),
		leg("REC_YDS", "BUF", "Banned Player", "UNDER", parlay.Won),
		leg("REC_YDS", "BUF", "Banned Player", "UNDER", parlay.Won),
		leg("REC_YDS", "BUF", "Banned Player", "UNDER", parlay.Won),
	)
	profile = record.BuildProfile(record.ProfileInput{Legs: legs})
	require.Len(t, profile.RideOrDiePlayers, 2)
	assert.Equal(t, "Tim Player", profile.RideOrDiePlayers[0].PlayerName)
	assert.Equal(t, 3, profile.RideOrDiePlayers[0].Backed)
	assert.Equal(t, "Ann Player", profile.RideOrDiePlayers[1].PlayerName)
	require.Len(t, profile.RideOrDieTeams, 1, "MIA still leads, and BUF has no backing legs of its own")
	assert.Equal(t, "MIA", profile.RideOrDieTeams[0].Team)
	require.Len(t, profile.CantStandPlayers, 1)
	assert.Equal(t, "Banned Player", profile.CantStandPlayers[0].PlayerName)
	assert.Equal(t, 3, profile.CantStandPlayers[0].Against)
}

func TestBuildPickEmTeamHighlights(t *testing.T) {
	t.Parallel()

	game := func(_, home, away string) *record.ProfileGame {
		return &record.ProfileGame{HomeTeam: home, AwayTeam: away}
	}
	pick := func(
		id int64,
		week int,
		team string,
		g *record.ProfileGame,
		result parlay.Result,
	) record.PickEmTeamPick {
		return record.PickEmTeamPick{
			PickID:     id,
			UserID:     1,
			Week:       db.Week{Season: 2025, SeasonType: 2, WeekNum: week},
			Game:       g,
			PickedTeam: team,
			Result:     result,
		}
	}

	highlights := record.BuildPickEmTeamHighlights([]record.PickEmTeamPick{
		pick(1, 1, "BUF", game("g1", "BUF", "MIA"), parlay.Won),
		pick(2, 2, "BUF", game("g2", "BUF", "MIA"), parlay.Won),
		pick(3, 3, "BUF", game("g3", "BUF", "MIA"), parlay.Won),
		pick(4, 4, "BUF", game("g4", "BUF", "NE"), parlay.Won),
		pick(5, 5, "BUF", game("g5", "BUF", "MIA"), parlay.Push),
		pick(6, 1, "KC", game("g6", "KC", "LV"), parlay.Won),
		pick(7, 2, "KC", game("g7", "KC", "LV"), parlay.Won),
		pick(8, 3, "KC", game("g8", "KC", "LV"), parlay.Won),
		pick(9, 1, "NYJ", game("g9", "BUF", "NYJ"), parlay.Lost),
		pick(10, 2, "NYJ", game("g10", "BUF", "NYJ"), parlay.Lost),
		pick(11, 3, "NYJ", game("g11", "NYJ", "NE"), parlay.Lost),
		pick(12, 1, "DET", game("g12", "DET", "GB"), parlay.Won),
		pick(13, 2, "DET", game("g13", "DET", "GB"), parlay.Won),
		pick(14, 1, "TEN", nil, parlay.Lost),
	})

	require.Len(t, highlights.PickedMost, 3)
	assert.Equal(t, "BUF", highlights.PickedMost[0].Team)
	assert.Equal(t, 4, highlights.PickedMost[0].Backed, "pushes are excluded")
	assert.NotContains(t, teamNames(highlights.PickedMost), "DET", "below the 3-leg minimum")

	require.NotEmpty(t, highlights.PickedAgainstMost)
	assert.Equal(t, "MIA", highlights.PickedAgainstMost[0].Team)
	assert.Equal(t, 3, highlights.PickedAgainstMost[0].Against, "two BUF wins plus the push does not count")

	require.NotEmpty(t, highlights.BestTeams)
	assert.Equal(t, "BUF", highlights.BestTeams[0].Team)
	assert.Equal(t, 4, highlights.BestTeams[0].BackedWins)
	assert.Equal(t, 0, highlights.BestTeams[0].BackedLosses)

	require.NotEmpty(t, highlights.WorstTeams)
	assert.Equal(t, "NYJ", highlights.WorstTeams[0].Team)
	assert.Equal(t, 0, highlights.WorstTeams[0].BackedWins)
	assert.Equal(t, 3, highlights.WorstTeams[0].BackedLosses)

	ten := findTeamTally(t, highlights.Teams, "TEN")
	assert.Equal(t, 1, ten.Backed, "a missing game keeps the picked team")
	assert.Zero(t, ten.Against)
}

func findTeamTally(t *testing.T, tallies []record.TeamTally, team string) record.TeamTally {
	t.Helper()
	for _, tally := range tallies {
		if tally.Team == team {
			return tally
		}
	}
	require.FailNowf(t, "missing team tally", "team %q not found", team)
	return record.TeamTally{}
}

func findPlayerTally(t *testing.T, tallies []record.PlayerTally, name string) record.PlayerTally {
	t.Helper()
	for _, tally := range tallies {
		if tally.PlayerName == name {
			return tally
		}
	}
	require.FailNowf(t, "missing player tally", "player %q not found", name)
	return record.PlayerTally{}
}

func teamNames(tallies []record.TeamTally) []string {
	out := make([]string, 0, len(tallies))
	for _, tally := range tallies {
		out = append(out, tally.Team)
	}
	return out
}

func TestBuildProfileLuckFollowsTheSignOfUnits(t *testing.T) {
	t.Parallel()

	teamLegs := func(firstID int64, team string, result parlay.Result) []record.ProfileLeg {
		out := make([]record.ProfileLeg, 0, 3)
		for i := range int64(3) {
			out = append(out, record.ProfileLeg{
				LegID: firstID + i, SlipID: firstID + i,
				Week:       db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
				MarketType: "TEAM_TOTAL", Team: team, Side: "OVER", Odds: -110, Result: result,
			})
		}
		return out
	}

	lone := record.BuildProfile(record.ProfileInput{Legs: teamLegs(1, "AAA", parlay.Won)})
	require.Len(t, lone.GoodLuckTeams, 1)
	assert.Empty(t, lone.BadLuckTeams, "a lone profitable team is never bad luck")

	allWinners := record.BuildProfile(record.ProfileInput{Legs: append(
		teamLegs(1, "AAA", parlay.Won), teamLegs(10, "BBB", parlay.Won)...,
	)})
	assert.Len(t, allWinners.GoodLuckTeams, 2)
	assert.Empty(t, allWinners.BadLuckTeams)

	picks := make([]record.PickEmTeamPick, 0, 3)
	for i := range int64(3) {
		picks = append(picks, record.PickEmTeamPick{
			PickID: i + 1, PickedTeam: "AAA", Result: parlay.Won,
			Week: db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
		})
	}
	pickEm := record.BuildPickEmTeamHighlights(picks)
	require.Len(t, pickEm.BestTeams, 1)
	assert.Empty(t, pickEm.WorstTeams, "a winning team is never a worst team")
}
