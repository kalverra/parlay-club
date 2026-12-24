package record_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/record"
)

func TestBestBestBetPicksLongestOddsAcrossProfiles(t *testing.T) {
	t.Parallel()

	week := db.Week{Season: 2025, SeasonType: 2, WeekNum: 1}
	created := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	profiles := map[int64]record.Profile{
		1: {
			BestBets: []record.ProfileLeg{{
				LegID: 10, UserID: 1, SlipID: 1, Week: week, SlipCreatedAt: created, Odds: 150,
			}},
		},
		2: {
			BestBets: []record.ProfileLeg{{
				LegID: 20, UserID: 2, SlipID: 2, Week: week, SlipCreatedAt: created, Odds: 250,
			}},
		},
	}

	leg, ok := record.BestBestBet(profiles)
	require.True(t, ok)
	assert.Equal(t, int64(2), leg.UserID)
	assert.Equal(t, 250, leg.Odds)

	// Ties go to the newer leg, then the lower user ID.
	tie := map[int64]record.Profile{
		2: {
			BestBets: []record.ProfileLeg{{
				LegID: 21, UserID: 2, SlipID: 2, Week: week, SlipCreatedAt: created, Odds: 250,
			}},
		},
		1: {
			BestBets: []record.ProfileLeg{{
				LegID: 11, UserID: 1, SlipID: 1, Week: week, SlipCreatedAt: created.Add(time.Hour), Odds: 250,
			}},
		},
	}
	leg, ok = record.BestBestBet(tie)
	require.True(t, ok)
	assert.Equal(t, int64(11), leg.LegID)

	_, ok = record.BestBestBet(nil)
	assert.False(t, ok)
}

func TestWorstWorstBeatOrdersPeaksThenOneLegMisses(t *testing.T) {
	t.Parallel()

	week := db.Week{Season: 2025, SeasonType: 2, WeekNum: 1}
	created := time.Date(2025, 9, 7, 12, 0, 0, 0, time.UTC)
	peak := func(value int) *int { return &value }

	profiles := map[int64]record.Profile{
		1: {
			WorstBeats: []record.WorstBeat{
				{
					SlipID: 1, SlipName: "One Leg", Week: week, SlipCreatedAt: created,
					LegCount: 4, LostLegCount: 1,
				},
				{
					SlipID: 2, SlipName: "Peaked", Week: week, SlipCreatedAt: created,
					PeakPct: peak(82), LegCount: 3, LostLegCount: 1,
				},
			},
		},
		2: {
			WorstBeats: []record.WorstBeat{
				{
					SlipID: 3, SlipName: "Higher Peak", Week: week, SlipCreatedAt: created.Add(-time.Hour),
					PeakPct: peak(95), LegCount: 2, LostLegCount: 1,
				},
			},
		},
	}

	beat, userID, ok := record.WorstWorstBeat(profiles)
	require.True(t, ok)
	assert.Equal(t, int64(3), beat.SlipID)
	assert.Equal(t, int64(2), userID)
	require.NotNil(t, beat.PeakPct)
	assert.Equal(t, 95, *beat.PeakPct)

	withoutPeaks := map[int64]record.Profile{
		1: {
			WorstBeats: []record.WorstBeat{
				{
					SlipID: 10, SlipName: "Short", Week: week, SlipCreatedAt: created,
					LegCount: 2, LostLegCount: 1,
				},
			},
		},
		2: {
			WorstBeats: []record.WorstBeat{
				{
					SlipID: 20, SlipName: "Long", Week: week, SlipCreatedAt: created.Add(-time.Hour),
					LegCount: 5, LostLegCount: 1,
				},
			},
		},
	}
	beat, userID, ok = record.WorstWorstBeat(withoutPeaks)
	require.True(t, ok)
	assert.Equal(t, int64(20), beat.SlipID)
	assert.Equal(t, int64(2), userID)

	_, _, ok = record.WorstWorstBeat(map[int64]record.Profile{
		1: {WorstBeats: []record.WorstBeat{{LegCount: 2}}},
	})
	assert.False(t, ok)
}
