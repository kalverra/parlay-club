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

func TestBuildProfilePatterns(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	line := func(v float64) *float64 { return &v }
	game := func(kickoff time.Time) *record.ProfileGame {
		return &record.ProfileGame{HomeTeam: "BUF", AwayTeam: "MIA", Kickoff: kickoff}
	}
	tnf := time.Date(2025, 9, 4, 20, 20, 0, 0, time.UTC)  // Thursday night ET
	sat := time.Date(2025, 9, 6, 17, 0, 0, 0, time.UTC)   // Saturday ET
	intl := time.Date(2025, 9, 7, 13, 0, 0, 0, time.UTC)  // Sunday morning ET
	early := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC) // Sunday 1 PM ET
	late := time.Date(2025, 9, 7, 20, 0, 0, 0, time.UTC)  // Sunday 4 PM ET
	snf := time.Date(2025, 9, 7, 23, 20, 0, 0, time.UTC)  // Sunday night ET
	mnf := time.Date(2025, 9, 8, 23, 15, 0, 0, time.UTC)  // Monday night ET

	leg := func(
		id int64,
		marketType, side string,
		ln *float64,
		odds int,
		result parlay.Result,
		g *record.ProfileGame,
	) record.ProfileLeg {
		return record.ProfileLeg{
			LegID:         id,
			SlipID:        id,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: int(id)},
			MarketType:    marketType,
			Side:          side,
			Line:          ln,
			Odds:          odds,
			Result:        result,
			Game:          g,
		}
	}

	profile := record.BuildProfile(record.ProfileInput{Legs: []record.ProfileLeg{
		leg(1, "SPREAD", "TEAM", line(-3.5), -110, parlay.Won, game(tnf)),
		leg(2, "SPREAD", "TEAM", line(3.5), -110, parlay.Lost, game(early)),
		leg(3, "ML", "TEAM", nil, -150, parlay.Won, game(early)),
		leg(4, "ML", "TEAM", nil, 150, parlay.Lost, game(early)),
		leg(5, "TOTAL", "OVER", line(45.5), -110, parlay.Won, game(early)),
		leg(6, "TEAM_TOTAL", "UNDER", line(24.5), -110, parlay.Lost, game(late)),
		leg(7, "PASS_YDS", "OVER", line(250.5), -110, parlay.Won, game(snf)),
		leg(8, "RUSH_YDS", "UNDER", line(70.5), -110, parlay.Lost, game(mnf)),
		leg(9, "REC_YDS", "YES", line(60.5), -110, parlay.Won, game(sat)),
		leg(10, "ANYTIME_TD", "YES", nil, -110, parlay.Won, game(tnf)),
		leg(11, "KICKER_PTS", "OVER", line(7.5), -110, parlay.Lost, game(early)),
		leg(12, "SACKS", "UNDER", line(1.5), -110, parlay.Won, game(early)),
		leg(13, "OTHER", "OVER", nil, -110, parlay.Won, game(intl)),
		leg(14, "SPREAD", "TEAM", nil, -110, parlay.Lost, nil),
		leg(16, "PASS_YDS", "OVER", line(275.5), -110, parlay.Push, game(early)),
		leg(17, "PASS_YDS", "OVER", line(299.5), -110, parlay.Void, game(early)),
	}})

	spreads := findPattern(t, profile.Patterns, "bet_type:spreads")
	assert.Equal(t, 3, spreads.Decided)
	assert.Equal(t, 1, spreads.Wins)
	assert.Equal(t, 2, spreads.Losses)
	assert.Nil(t, spreads.HitPct, "below MinDecidedLegs hit % is hidden")
	assert.Nil(t, spreads.ImpliedLift)

	passing := findPattern(t, profile.Patterns, "bet_type:passing")
	assert.Equal(t, 1, passing.Decided, "pushes and voids stay out")
	assert.Nil(t, passing.HitPct)

	favorites := findPattern(t, profile.Patterns, "favorite:favorites")
	assert.Equal(t, 2, favorites.Decided, "minus spread and minus moneyline count")
	underdogs := findPattern(t, profile.Patterns, "favorite:underdogs")
	assert.Equal(t, 2, underdogs.Decided)

	overs := findPattern(t, profile.Patterns, "over_under:overs")
	assert.Equal(t, 6, overs.Decided, "YES sides count as overs")
	require.NotNil(t, overs.HitPct)
	assert.InDelta(t, 5.0*100/6.0, *overs.HitPct, 1e-9)
	unders := findPattern(t, profile.Patterns, "over_under:unders")
	assert.Equal(t, 3, unders.Decided)

	assert.Equal(t, []string{
		"kickoff:TNF", "kickoff:Sat", "kickoff:Intl", "kickoff:Early",
		"kickoff:Late", "kickoff:SNF", "kickoff:MNF",
	}, kickoffPatternKeys(profile.Patterns))
	tnfRow := findPattern(t, profile.Patterns, "kickoff:TNF")
	assert.Equal(t, "Thursday night", tnfRow.Label)
	assert.Equal(t, 2, tnfRow.Decided)
	earlyRow := findPattern(t, profile.Patterns, "kickoff:Early")
	assert.Equal(t, 6, earlyRow.Decided)

	recent := findPattern(t, profile.Patterns, "last_10:last_10")
	assert.Equal(t, 10, recent.Decided)
	assert.Equal(t, 6, recent.Wins)
	assert.Equal(t, 4, recent.Losses)
	require.NotNil(t, recent.HitPct)
	assert.InDelta(t, 60.0, *recent.HitPct, 1e-9)
	wantRecentUnits := 6*(parlay.AmericanToDecimal(-110)-1) - 4
	assert.InDelta(t, wantRecentUnits, recent.UnitsPL, 1e-9)

	assert.Equal(t, "bet_type", spreads.GroupKey)
	assert.Equal(t, "Bet type", spreads.Group)
	assert.NotContains(t, patternKeys(profile.Patterns), "bet_type:other")
}

func TestBuildProfileStandoutsThresholdOrderAndRecentExclusion(t *testing.T) {
	t.Parallel()

	t0 := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	leg := func(
		id int64,
		marketType, side string,
		ln *float64,
		odds int,
		result parlay.Result,
	) record.ProfileLeg {
		return record.ProfileLeg{
			LegID:         id,
			SlipID:        id,
			SlipName:      "Slip",
			SlipCreatedAt: t0,
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: int(id)},
			MarketType:    marketType,
			Side:          side,
			Line:          ln,
			Odds:          odds,
			Result:        result,
		}
	}
	repeat := func(
		n int,
		build func(i int) record.ProfileLeg,
	) []record.ProfileLeg {
		out := make([]record.ProfileLeg, 0, n)
		for i := range n {
			out = append(out, build(i))
		}
		return out
	}
	line := func(v float64) *float64 { return &v }

	t.Run("below minimum decided legs is not a standout", func(t *testing.T) {
		t.Parallel()
		legs := repeat(7, func(i int) record.ProfileLeg {
			return leg(int64(i+1), "ML", "TEAM", nil, 200, parlay.Won)
		})
		profile := record.BuildProfile(record.ProfileInput{Legs: legs})
		assert.Empty(t, profile.Standouts)
	})

	t.Run("below twelve point gap is not a standout", func(t *testing.T) {
		t.Parallel()
		legs := repeat(10, func(i int) record.ProfileLeg {
			result := parlay.Won
			if i >= 6 {
				result = parlay.Lost
			}
			return leg(int64(i+1), "ML", "TEAM", nil, 100, result)
		})
		profile := record.BuildProfile(record.ProfileInput{Legs: legs})
		assert.Empty(t, profile.Standouts, "60%% hit vs 50%% implied is only a 10 point gap")
	})

	t.Run("widest gap first and limited to two", func(t *testing.T) {
		t.Parallel()
		var legs []record.ProfileLeg
		nextID := int64(1)
		// Moneylines and underdogs at +200 going 8-0: 100% vs 33.3% implied (+66.7).
		for range 8 {
			legs = append(legs, leg(nextID, "ML", "TEAM", nil, 200, parlay.Won))
			nextID++
		}
		// Spreads going 0-8 at -110: 0% vs 52.4% implied (-52.4).
		for range 8 {
			legs = append(legs, leg(nextID, "SPREAD", "TEAM", line(-3.5), -110, parlay.Lost))
			nextID++
		}
		profile := record.BuildProfile(record.ProfileInput{Legs: legs})
		require.Len(t, profile.Standouts, 2)
		assert.Equal(t, "bet_type:moneylines", profile.Standouts[0].Key)
		assert.Equal(t, record.StandoutDirectionBeat, profile.Standouts[0].Direction)
		assert.InDelta(t, 100-100.0/3.0, profile.Standouts[0].Gap, 1e-9)
		assert.Equal(t, "Moneylines are treating you well: 8-0.", profile.Standouts[0].Sentence)
		assert.Equal(t, "favorite:underdogs", profile.Standouts[1].Key)
		assert.Equal(t, "Underdogs are treating you well: 8-0.", profile.Standouts[1].Sentence)
	})

	t.Run("last ten form never stands out", func(t *testing.T) {
		t.Parallel()
		markets := []string{
			"SPREAD", "ML", "TOTAL", "PASS_YDS", "RUSH_YDS",
			"REC_YDS", "ANYTIME_TD", "KICKER_PTS", "SACKS", "OTHER",
		}
		legs := make([]record.ProfileLeg, 0, len(markets))
		for i, marketType := range markets {
			side := "OVER"
			if i%2 == 1 {
				side = "UNDER"
			}
			var ln *float64
			switch marketType {
			case "SPREAD":
				side = "TEAM"
				ln = line(-3.5)
			case "ML":
				side = "TEAM"
			}
			legs = append(legs, leg(int64(i+1), marketType, side, ln, -110, parlay.Won))
		}
		profile := record.BuildProfile(record.ProfileInput{Legs: legs})
		recent := findPattern(t, profile.Patterns, "last_10:last_10")
		assert.Equal(t, 10, recent.Decided)
		assert.Empty(t, profile.Standouts, "last-10 form alone must not produce a standout")
	})
}

func findPattern(t *testing.T, patterns []record.ProfilePattern, key string) record.ProfilePattern {
	t.Helper()
	for _, row := range patterns {
		if row.Key == key {
			return row
		}
	}
	require.FailNowf(t, "missing pattern", "pattern %q not found", key)
	return record.ProfilePattern{}
}

func patternKeys(patterns []record.ProfilePattern) []string {
	out := make([]string, 0, len(patterns))
	for _, row := range patterns {
		out = append(out, row.Key)
	}
	return out
}

func kickoffPatternKeys(patterns []record.ProfilePattern) []string {
	out := make([]string, 0)
	for _, row := range patterns {
		if row.Kind == record.PatternKindKickoff {
			out = append(out, row.Key)
		}
	}
	return out
}
