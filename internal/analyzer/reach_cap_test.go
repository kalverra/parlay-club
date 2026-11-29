package analyzer

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestApplyReachCapSqueezeProperty(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	bands := []struct {
		name    string
		key     string
		floor   int
		ceiling int
	}{
		{name: "long shot", key: ReachLongShot, floor: cfg.BandB, ceiling: cfg.BandA - 1},
		{name: "lottery", key: ReachLottery, floor: cfg.BandC, ceiling: cfg.BandB - 1},
	}

	for _, band := range bands {
		t.Run(band.name, func(t *testing.T) {
			t.Parallel()

			prevShown := -1
			for score := range 101 {
				g := SlipGrade{
					Letter: letterForScore(score, cfg),
					Score:  score,
					Reach:  Reach{Key: band.key, Pct: 0.05},
				}
				got := applyReachCap(g, cfg)

				shown := score
				if got.Capped != nil {
					shown = got.Capped.Score
				}

				if score <= band.floor {
					assert.Nil(t, got.Capped, "score %d at or below the floor must not cap", score)
					assert.Equal(t, score, shown)
				} else {
					require.NotNil(t, got.Capped, "score %d above the floor must cap", score)
					assert.Less(t, shown, score, "a capped score must move down at score %d", score)
				}
				assert.LessOrEqual(t, shown, band.ceiling, "shown score must stay under the ceiling at %d", score)
				assert.GreaterOrEqual(t, shown, prevShown, "shown score must never dip as the build score rises")
				prevShown = shown
			}
		})
	}
}

func TestApplyReachCapBands(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	tests := []struct {
		name           string
		grade          SlipGrade
		wantCapped     bool
		wantLetter     string
		wantScore      int
		wantDescriptor string
		wantLine       string
	}{
		{
			name:       "six chalk legs at 53% stay A",
			grade:      SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.53)},
			wantCapped: false,
		},
		{
			name:           "long shot A build shows B",
			grade:          SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.048)},
			wantCapped:     true,
			wantLetter:     "B",
			wantScore:      80,
			wantDescriptor: reachCapDescriptorLongShot,
			wantLine:       "Capped at B: 4.8% to hit. Pretty build, long walk home.",
		},
		{
			name:           "one-leg long shot A build shows B",
			grade:          SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.09)},
			wantCapped:     true,
			wantLetter:     "B",
			wantScore:      80,
			wantDescriptor: reachCapDescriptorLongShot,
		},
		{
			name:           "lottery A build shows C",
			grade:          SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.004)},
			wantCapped:     true,
			wantLetter:     "C",
			wantScore:      69,
			wantDescriptor: reachCapDescriptorLottery,
			wantLine:       "Capped at C: 0.4% to hit. A scratch-off with extra steps.",
		},
		{
			name: "long shot B build keeps its build descriptor",
			grade: SlipGrade{
				Letter:      "B",
				Score:       77,
				Reach:       ReachFor(0.031),
				Diagnostics: BuildDiagnostics{Descriptor: "Solid Build"},
			},
			wantCapped:     true,
			wantLetter:     "B",
			wantScore:      75,
			wantDescriptor: "Solid Build",
		},
		{
			name:           "lottery B build shows C",
			grade:          SlipGrade{Letter: "B", Score: 77, Reach: ReachFor(0.016)},
			wantCapped:     true,
			wantLetter:     "C",
			wantScore:      65,
			wantDescriptor: reachCapDescriptorLottery,
		},
		{
			name:       "long shot C build stays put",
			grade:      SlipGrade{Letter: "C", Score: 62, Reach: ReachFor(0.048)},
			wantCapped: false,
		},
		{
			name:       "fun shot does not cap",
			grade:      SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.12)},
			wantCapped: false,
		},
		{
			name:       "realistic does not cap",
			grade:      SlipGrade{Letter: "A", Score: 91, Reach: ReachFor(0.31)},
			wantCapped: false,
		},
		{
			name:       "empty reach does not cap",
			grade:      SlipGrade{Letter: "A", Score: 91},
			wantCapped: false,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got := applyReachCap(tc.grade, cfg)
			assert.Equal(t, tc.grade.Letter, got.Letter, "the build letter stays untouched")
			assert.Equal(t, tc.grade.Score, got.Score, "the build score stays untouched")
			if !tc.wantCapped {
				assert.Nil(t, got.Capped)
				assert.Equal(t, tc.grade.Letter, got.ShownLetter())
				return
			}
			require.NotNil(t, got.Capped)
			assert.Equal(t, tc.wantLetter, got.Capped.Letter)
			assert.Equal(t, tc.wantLetter, got.ShownLetter())
			assert.Equal(t, tc.wantScore, got.Capped.Score)
			assert.Equal(t, tc.wantDescriptor, got.Capped.Descriptor)
			assert.NotEmpty(t, got.Capped.DisplayGrade)
			if tc.wantLine != "" {
				assert.Equal(t, tc.wantLine, got.Capped.Line)
			}
		})
	}
}

func TestReachCapWeek12Regression(t *testing.T) {
	t.Parallel()

	cfg := DefaultV2Config
	build := SlipGrade{
		Letter:      "A",
		Score:       91,
		Reach:       ReachFor(0.048),
		Diagnostics: BuildDiagnostics{Descriptor: "Tight Build"},
	}

	got := applyReachCap(build, cfg)
	require.NotNil(t, got.Capped)

	assert.Equal(t, "A", got.Letter, "the build letter stays A")
	assert.Equal(t, 91, got.Score, "the build score stays 91")
	assert.Equal(t, "B", got.ShownLetter())
	assert.Equal(t, 80, got.Capped.Score)
	assert.Equal(t, "B", got.Capped.DisplayGrade)
	assert.Equal(t, "Wishful Build", got.Capped.Descriptor)
	assert.Equal(t, "Capped at B: 4.8% to hit. Pretty build, long walk home.", got.Capped.Line)

	outcome := ClassifyProcessResult(got.Letter, parlay.Lost)
	assert.Equal(t, "tough_beat", outcome.Key)
	assert.Equal(t, "Tough Beat", outcome.Label)
}

func TestShownLetterFallsBackToTheBuildLetter(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "A", (SlipGrade{Letter: "A"}).ShownLetter())
	assert.Equal(t, "C", (SlipGrade{Letter: "A", Capped: &ReachCap{Letter: "C"}}).ShownLetter())
}

func TestFormatCapChance(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "4.8%", formatCapChance(0.048))
	assert.Equal(t, "0.4%", formatCapChance(0.004))
	assert.Equal(t, "<0.1%", formatCapChance(0.0004))
	assert.Empty(t, formatCapChance(0))
}
