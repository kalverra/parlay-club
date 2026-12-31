package analyzer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestBuildSlumpNudgeNoSlump(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		slips []SlumpSlipInput
	}{
		{
			name:  "empty",
			slips: nil,
		},
		{
			name: "two losses",
			slips: []SlumpSlipInput{
				{SlipID: 1, Result: parlay.Lost, LegCount: 3, Checked: true},
				{SlipID: 2, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
			},
		},
		{
			name: "win resets three losses",
			slips: []SlumpSlipInput{
				{SlipID: 1, Result: parlay.Lost, LegCount: 3, Checked: true},
				{SlipID: 2, Result: parlay.Lost, LegCount: 3, Checked: true},
				{SlipID: 3, Result: parlay.Lost, LegCount: 3, Checked: true},
				{SlipID: 4, Result: parlay.Won, LegCount: 3, Checked: true},
				{SlipID: 5, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true},
				{SlipID: 6, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true},
			},
		},
		{
			name: "push resets three losses",
			slips: []SlumpSlipInput{
				{SlipID: 1, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
				{SlipID: 2, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
				{SlipID: 3, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
				{SlipID: 4, Result: parlay.Push, LegCount: 2, Checked: true},
				{SlipID: 5, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			assert.Nil(t, BuildSlumpNudge(tc.slips, 3))
		})
	}
}

func TestBuildSlumpNudgeToughBeatStreak(t *testing.T) {
	t.Parallel()

	slips := []SlumpSlipInput{
		{SlipID: 1, Result: parlay.Won, LegCount: 3, Checked: true},
		{SlipID: 2, Result: parlay.Lost, LegCount: 3, Checked: true},
		{SlipID: 3, Result: parlay.Lost, LegCount: 4, Checked: true},
		{SlipID: 4, Result: parlay.Lost, LegCount: 3, Checked: true},
	}

	nudge := BuildSlumpNudge(slips, 3)
	require.NotNil(t, nudge)
	assert.Equal(t, 3, nudge.Streak)
	assert.False(t, nudge.Winless)
	assert.True(t, nudge.SuggestSafe)
	assert.Contains(t, nudge.Headline, "3 straight tough beats")
	assert.Equal(t, "Nothing flagged on these. Every leg has to win, and that's hard.", nudge.Detail)
	assert.NotEmpty(t, nudge.Levers)
	assertSlumpNudgeCopy(t, "tough beat", nudge)
}

func TestBuildSlumpNudgeWinlessFraming(t *testing.T) {
	t.Parallel()

	slips := []SlumpSlipInput{
		{SlipID: 1, Result: parlay.Lost, LegCount: 3, Checked: true},
		{SlipID: 2, Result: parlay.Lost, LegCount: 3, Checked: true},
		{SlipID: 3, Result: parlay.Lost, LegCount: 4, Checked: true},
		{SlipID: 4, Result: parlay.Lost, LegCount: 3, Checked: true},
	}

	nudge := BuildSlumpNudge(slips, 2)
	require.NotNil(t, nudge)
	assert.Equal(t, 4, nudge.Streak)
	assert.True(t, nudge.Winless)
	assert.Contains(t, nudge.Headline, "0-4")
	assertSlumpNudgeCopy(t, "winless tough beat", nudge)
}

func TestBuildSlumpNudgeFixableHabits(t *testing.T) {
	t.Parallel()

	t.Run("single red conflict", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Lost, LegCount: 4, Checked: true, RedConflicts: 1},
			{SlipID: 2, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true, RedConflicts: 0},
			{SlipID: 3, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true, RedConflicts: 0},
		}
		nudge := BuildSlumpNudge(slips, 3)
		require.NotNil(t, nudge)
		assert.Contains(t, nudge.Detail, "1 Red conflict across")
		assert.NotContains(t, nudge.Detail, "1 Red conflicts")
		assertSlumpNudgeCopy(t, "single red conflict", nudge)
	})

	t.Run("red conflicts", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Lost, LegCount: 4, Checked: true, RedConflicts: 1},
			{SlipID: 2, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true, RedConflicts: 1},
			{SlipID: 3, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true, RedConflicts: 0},
		}
		nudge := BuildSlumpNudge(slips, 3)
		require.NotNil(t, nudge)
		assert.Equal(t, 3, nudge.Streak)
		assert.True(t, nudge.Winless)
		assert.Contains(t, nudge.Headline, "0-3")
		assert.Contains(t, nudge.Detail, "Red conflicts")
		assert.Contains(t, nudge.Levers[0], "Construction Review")
		assertSlumpNudgeCopy(t, "red conflicts", nudge)
	})

	t.Run("heavy leg counts", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Won, LegCount: 3, Checked: true},
			{SlipID: 2, Result: parlay.Lost, LegCount: 6, Checked: true, Flagged: true},
			{SlipID: 3, Result: parlay.Lost, LegCount: 5, Checked: true, Flagged: true},
			{SlipID: 4, Result: parlay.Lost, LegCount: 5, Checked: true, Flagged: true},
		}
		nudge := BuildSlumpNudge(slips, 4)
		require.NotNil(t, nudge)
		assert.False(t, nudge.Winless)
		assert.True(t, nudge.SuggestSafe)
		assert.Contains(t, nudge.Detail, "legs")
		assert.Contains(t, nudge.Levers[0], "Safe mode")
		assertSlumpNudgeCopy(t, "heavy legs", nudge)
	})

	t.Run("bloat and high hold props", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{
				SlipID: 1, Result: parlay.Lost, LegCount: 3,
				Checked: true, Flagged: true, HasBloat: true, HighHoldLegs: 1,
			},
			{SlipID: 2, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true, HighHoldLegs: 2},
			{SlipID: 3, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true, HighHoldLegs: 1},
		}
		nudge := BuildSlumpNudge(slips, 2)
		require.NotNil(t, nudge)
		assert.Contains(t, nudge.Detail, "Vig drag")
		assert.Contains(t, nudge.Levers[0], "low-hold")
		assertSlumpNudgeCopy(t, "bloat high hold", nudge)
	})

	t.Run("flagged fallback", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true},
			{SlipID: 2, Result: parlay.Lost, LegCount: 3, Checked: true, Flagged: true},
			{SlipID: 3, Result: parlay.Lost, LegCount: 4, Checked: true, Flagged: true},
		}
		nudge := BuildSlumpNudge(slips, 3)
		require.NotNil(t, nudge)
		assert.True(t, nudge.SuggestSafe)
		assert.Contains(t, nudge.Detail, "had a flagged problem before kickoff")
		assertSlumpNudgeCopy(t, "c-f fallback", nudge)
	})
}

func TestBuildSlumpNudgeReplayAbsentFailSoft(t *testing.T) {
	t.Parallel()

	t.Run("normal leg counts", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Lost, LegCount: 3},
			{SlipID: 2, Result: parlay.Lost, LegCount: 4},
			{SlipID: 3, Result: parlay.Lost, LegCount: 3},
		}
		nudge := BuildSlumpNudge(slips, 3)
		require.NotNil(t, nudge)
		assert.Equal(t, 3, nudge.Streak)
		assert.True(t, nudge.Winless)
		assert.True(t, nudge.SuggestSafe)
		assert.Contains(t, nudge.Headline, "0-3")
		assert.NotEmpty(t, nudge.Detail)
		assert.NotEmpty(t, nudge.Levers)
		assertSlumpNudgeCopy(t, "replay absent normal", nudge)
	})

	t.Run("heavy open slip legs", func(t *testing.T) {
		t.Parallel()
		slips := []SlumpSlipInput{
			{SlipID: 1, Result: parlay.Won, LegCount: 2},
			{SlipID: 2, Result: parlay.Lost, LegCount: 3},
			{SlipID: 3, Result: parlay.Lost, LegCount: 3},
			{SlipID: 4, Result: parlay.Lost, LegCount: 3},
		}
		nudge := BuildSlumpNudge(slips, 6)
		require.NotNil(t, nudge)
		assert.False(t, nudge.Winless)
		assert.True(t, nudge.SuggestSafe)
		assert.Contains(t, nudge.Detail, "6 legs")
		assertSlumpNudgeCopy(t, "replay absent heavy open", nudge)
	})
}

func assertSlumpNudgeCopy(t *testing.T, label string, nudge *SlumpNudge) {
	t.Helper()
	assert.NotEmpty(t, nudge.Headline, "%s headline", label)
	assert.NotEmpty(t, nudge.Detail, "%s detail", label)
	assert.NotEmpty(t, nudge.Levers, "%s levers", label)
	assertValueCopy(t, label+" headline", nudge.Headline)
	assertValueCopy(t, label+" detail", nudge.Detail)
	for _, lever := range nudge.Levers {
		assert.NotEmpty(t, lever, "%s lever", label)
		assertValueCopy(t, label+" lever", lever)
	}
}
