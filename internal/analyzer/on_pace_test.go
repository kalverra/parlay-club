package analyzer_test

import (
	"math"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
)

// gradedSlip builds a slip with n graded legs at a calibrated joint chance.
func gradedSlip(prob float64, n int) analyzer.SlipGrade {
	legs := make([]analyzer.LegGrade, n)
	for i := range legs {
		legs[i] = analyzer.LegGrade{LegID: int64(i + 1), Letter: "B", Score: 75}
	}
	return analyzer.SlipGrade{
		Letter:         "B",
		Score:          75,
		CalibratedProb: prob,
		Reach:          analyzer.ReachFor(prob),
		LegGrades:      legs,
	}
}

func TestOnPaceThreeOfSixProjectsLottery(t *testing.T) {
	t.Parallel()

	g := gradedSlip(0.07, 3)
	onPace, ok := analyzer.OnPaceFor(g, 3, 6)
	require.True(t, ok)
	assert.Equal(t, analyzer.ReachLottery, onPace.Reach.Key)
	assert.Equal(t, 6, onPace.Target)
	assert.InDelta(t, 0.0049, onPace.Reach.Pct, 0.00001)
	assert.Equal(t,
		"On pace for a Lottery ticket: about 0.5% at 6 legs. Somebody grab a favorite.",
		onPace.Line)
}

func TestOnPaceAtOrPastTargetIsOff(t *testing.T) {
	t.Parallel()

	g := gradedSlip(0.07, 3)
	_, ok := analyzer.OnPaceFor(g, 3, 3)
	assert.False(t, ok, "a full slip has nowhere to project")
	_, ok = analyzer.OnPaceFor(g, 3, 2)
	assert.False(t, ok, "a slip can never project backwards")
	_, ok = analyzer.OnPaceFor(g, 0, 2)
	assert.False(t, ok, "no legs means no per-leg chance")
}

func TestOnPaceOneLegProjectsFromItsOwnChance(t *testing.T) {
	t.Parallel()

	g := gradedSlip(0.52, 1)
	onPace, ok := analyzer.OnPaceFor(g, 1, 8)
	require.True(t, ok)
	assert.Equal(t, analyzer.ReachLottery, onPace.Reach.Key)
	assert.InDelta(t, math.Pow(0.52, 8), onPace.Reach.Pct, 1e-9)
	assert.Equal(t,
		"On pace for a Lottery ticket: about 0.5% at 8 legs. Somebody grab a favorite.",
		onPace.Line)
}

func TestOnPaceThreeOfEightProjectsLower(t *testing.T) {
	t.Parallel()

	g := gradedSlip(0.07, 3)
	six, ok := analyzer.OnPaceFor(g, 3, 6)
	require.True(t, ok)
	eight, ok := analyzer.OnPaceFor(g, 3, 8)
	require.True(t, ok)
	assert.Equal(t, analyzer.ReachLottery, eight.Reach.Key)
	assert.Less(t, eight.Reach.Pct, six.Reach.Pct, "two more legs only lower the chance")
	assert.Contains(t, eight.Line, "at 8 legs.")
}

func TestOnPaceBandPhrases(t *testing.T) {
	t.Parallel()

	realistic := gradedSlip(0.8, 1)
	onPace, ok := analyzer.OnPaceFor(realistic, 1, 2)
	require.True(t, ok)
	assert.Equal(t,
		"On pace for Realistic: about 64% at 2 legs. Responsible. Boring, but responsible.",
		onPace.Line)

	funShot := gradedSlip(0.32, 3)
	onPace, ok = analyzer.OnPaceFor(funShot, 3, 6)
	require.True(t, ok)
	assert.Equal(t, analyzer.ReachFunShot, onPace.Reach.Key)
	assert.Equal(t,
		"On pace for a Fun shot: about 10% at 6 legs.",
		onPace.Line)

	longShot := gradedSlip(0.07, 3)
	onPace, ok = analyzer.OnPaceFor(longShot, 3, 4)
	require.True(t, ok)
	assert.Equal(t, analyzer.ReachLongShot, onPace.Reach.Key)
	assert.Contains(t, onPace.Line, "On pace for a Long shot:")
	assert.Contains(t, onPace.Line, "Bring snacks.")
}

func TestOnPaceNeedsReachAndAGradedLeg(t *testing.T) {
	t.Parallel()

	thin := gradedSlip(0.07, 3)
	thin.Reach = analyzer.Reach{}
	_, ok := analyzer.OnPaceFor(thin, 3, 6)
	assert.False(t, ok, "a thin slip has no chance to project")

	ungraded := gradedSlip(0.07, 3)
	ungraded.LegGrades = []analyzer.LegGrade{{LegID: 1}, {LegID: 2}}
	_, ok = analyzer.OnPaceFor(ungraded, 3, 6)
	assert.False(t, ok)

	noProb := gradedSlip(0.07, 3)
	noProb.CalibratedProb = 0
	_, ok = analyzer.OnPaceFor(noProb, 3, 6)
	assert.False(t, ok)
}

func TestOnPaceLeavesTheGradeAlone(t *testing.T) {
	t.Parallel()

	g := gradedSlip(0.07, 3)
	before := g
	_, ok := analyzer.OnPaceFor(g, 3, 6)
	require.True(t, ok)
	assert.Equal(t, before.Letter, g.Letter)
	assert.Equal(t, before.Score, g.Score)
	assert.Nil(t, g.Capped)
}
