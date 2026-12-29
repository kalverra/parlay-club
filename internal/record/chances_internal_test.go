package record

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

func TestLegHitChanceUsesReplayThenImplied(t *testing.T) {
	t.Parallel()

	grades := replay.RecordGrades{
		LegSummaries: map[int64]replay.LegReviewSummary{
			7: {HitChanceProb: 0.58, NoVig: true},
		},
	}

	replayed := legHitChance(db.Leg{ID: 7, Odds: 150}, grades)
	assert.Equal(t, "58%", replayed.Percent)
	assert.True(t, replayed.NoVig)

	fallback := legHitChance(db.Leg{ID: 8, Odds: -110}, grades)
	assert.Equal(t, "52%", fallback.Percent)
	assert.False(t, fallback.NoVig)
}

func TestAttachVersusLegHitsCarriesReplayAndFallback(t *testing.T) {
	t.Parallel()

	matches := map[int64][]VersusMemberMatch{
		1: {{
			Legs: []db.Leg{
				{ID: 10, Odds: 150},
				{ID: 11, Odds: -110},
			},
		}},
	}
	grades := replay.RecordGrades{
		LegSummaries: map[int64]replay.LegReviewSummary{
			10: {HitChanceProb: 0.58, NoVig: true},
		},
	}

	attachVersusLegHits(matches, grades)

	hits := matches[1][0].LegHits
	assert.Equal(t, "58%", hits[10].Percent)
	assert.True(t, hits[10].NoVig)
	assert.Equal(t, "52%", hits[11].Percent)
	assert.False(t, hits[11].NoVig)
}

func TestBuildProfileCarriesHitChancesOntoHighlightsAndWorstBeats(t *testing.T) {
	t.Parallel()

	fair := analyzer.HitChanceFromReplay(0.58, true, 150)
	implied := analyzer.HitChanceFromPrice(-120)
	profile := BuildProfile(ProfileInput{
		Legs: []ProfileLeg{{
			LegID:         1,
			SlipID:        10,
			SlipName:      "Win",
			SlipCreatedAt: time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC),
			Week:          db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			MarketType:    "ML",
			Team:          "BUF",
			Side:          "TEAM",
			Odds:          150,
			Hit:           fair,
			Result:        parlay.Won,
		}},
		Beats: []ProfileSlipBeat{{
			SlipID:       11,
			SlipName:     "Loss",
			Week:         db.Week{Season: 2025, SeasonType: 2, WeekNum: 1},
			LegCount:     1,
			LostLegCount: 1,
			Odds:         -120,
			Hit:          implied,
		}},
	})

	if assert.Len(t, profile.BestBets, 1) {
		assert.Equal(t, "58%", profile.BestBets[0].Hit.Percent)
		assert.True(t, profile.BestBets[0].Hit.NoVig)
	}
	if assert.Len(t, profile.WorstBeats, 1) {
		assert.Equal(t, "55%", profile.WorstBeats[0].Hit.Percent)
		assert.False(t, profile.WorstBeats[0].Hit.NoVig)
	}
}
