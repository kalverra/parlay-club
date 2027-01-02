package slips_test

import (
	"fmt"
	"math"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestSetLegReasoningAnchorsTiersToVegas(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")

	updated, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionVibes,
		EstHitPct:      new(99),
		ReasonTags:     []string{"volume", "matchup", "volume"},
		RiskTag:        slips.RiskBlowout,
		Take:           "  riding   the wave\nhere ",
	})
	require.NoError(t, err)
	assert.Equal(t, slips.ConvictionVibes, updated.ConvictionTier)
	assert.Nil(t, updated.EstHitPct, "Pure vibes carries no estimate")
	assert.Nil(t, updated.VegasHitPct)
	assert.Equal(t, "matchup,volume", updated.ReasonTags, "tags dedupe in canonical order")
	assert.Equal(t, slips.RiskBlowout, updated.RiskTag)
	assert.Equal(t, "riding the wave here", updated.Take, "take collapses whitespace to one line")

	tiers := []struct {
		tier      string
		posted    *int
		wantEst   int
		wantVegas int
	}{
		{tier: slips.ConvictionLess, wantEst: 47, wantVegas: 52},
		{tier: slips.ConvictionSame, posted: new(10), wantEst: 52, wantVegas: 52},
		{tier: slips.ConvictionSlight, posted: new(99), wantEst: 57, wantVegas: 52},
		{tier: slips.ConvictionStrong, wantEst: 62, wantVegas: 52},
		{tier: slips.ConvictionCustom, posted: new(71), wantEst: 71, wantVegas: 52},
	}
	for _, tc := range tiers {
		reasoned, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
			ConvictionTier: tc.tier,
			EstHitPct:      tc.posted,
		})
		require.NoError(t, err, tc.tier)
		require.NotNil(t, reasoned.EstHitPct, tc.tier)
		require.NotNil(t, reasoned.VegasHitPct, tc.tier)
		assert.Equal(t, tc.wantEst, *reasoned.EstHitPct, tc.tier)
		assert.Equal(t, tc.wantVegas, *reasoned.VegasHitPct, tc.tier)
	}

	cleared, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{})
	require.NoError(t, err)
	assert.Equal(t, db.LegReasoning{}, cleared.Reasoning())
}

func TestSetLegReasoningClampsTierAnchors(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	underdog := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "MIA ML")
	underdog.MarketType = "OTHER"
	underdog.Odds = 3300 // ~3% implied
	underdog, err := f.store.UpdateLeg(t.Context(), underdog)
	require.NoError(t, err)
	require.NotNil(t, underdog)

	less, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, underdog.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionLess,
	})
	require.NoError(t, err)
	require.NotNil(t, less.EstHitPct)
	require.NotNil(t, less.VegasHitPct)
	assert.Equal(t, 3, *less.VegasHitPct)
	assert.Equal(t, 1, *less.EstHitPct, "Less likely floors at 1%")

	heavy := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")
	heavy.MarketType = "OTHER"
	heavy.Odds = -5000 // ~98% implied
	heavy, err = f.store.UpdateLeg(t.Context(), heavy)
	require.NoError(t, err)
	require.NotNil(t, heavy)

	strong, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, heavy.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionStrong,
	})
	require.NoError(t, err)
	require.NotNil(t, strong.EstHitPct)
	require.NotNil(t, strong.VegasHitPct)
	assert.Equal(t, 98, *strong.VegasHitPct)
	assert.Equal(t, 99, *strong.EstHitPct, "Strong lean caps at 99%")
}

func TestSetLegReasoningUsesServerVegasChance(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	now := time.Date(2026, 11, 7, 12, 0, 0, 0, time.UTC)
	_, err := f.store.UpsertOdds(t.Context(), []db.Odds{
		{
			GameID: f.upcoming, Book: "pinnacle", MarketType: "ML", Team: "BUF",
			Side: "TEAM", Price: -160, FetchedAt: now,
		},
		{
			GameID: f.upcoming, Book: "pinnacle", MarketType: "ML", Team: "MIA",
			Side: "TEAM", Price: 140, FetchedAt: now,
		},
	})
	require.NoError(t, err)
	fairProb, _, _, ok := parlay.DevigTwoWayPower(-160, 140)
	require.True(t, ok)
	wantVegas := int(math.Round(fairProb * 100))

	leg, err := f.store.CreateLeg(t.Context(), db.Leg{
		SlipID: f.slip.ID, UserID: f.ada.ID, GameID: &f.upcoming,
		MarketType: "ML", Selection: "BUF ML", Team: new("BUF"), Side: new("TEAM"), Odds: -140,
	})
	require.NoError(t, err)

	updated, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionSame,
		EstHitPct:      new(88),
	})
	require.NoError(t, err)
	require.NotNil(t, updated.VegasHitPct)
	require.NotNil(t, updated.EstHitPct)
	assert.Equal(t, wantVegas, *updated.VegasHitPct, "Vegas comes from the fair reference, not the form")
	assert.Equal(t, wantVegas, *updated.EstHitPct, "Same as Vegas tracks the fresh Vegas number")
}

func TestSetLegReasoningRefreshesWithLineMoveAndSurvivesOddsDrift(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")

	saved, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionSame,
	})
	require.NoError(t, err)
	require.NotNil(t, saved.EstHitPct)
	assert.Equal(t, 52, *saved.EstHitPct)
	assert.Equal(t, 52, *saved.VegasHitPct)

	repriced := saved
	repriced.Odds = -200
	drifted, err := f.service.UpdateLeg(t.Context(), f.ada.ID, repriced)
	require.NoError(t, err)
	assert.Equal(t, slips.ConvictionSame, drifted.ConvictionTier)
	require.NotNil(t, drifted.EstHitPct)
	assert.Equal(t, 52, *drifted.EstHitPct, "odds-only drift keeps the saved numbers")
	assert.Equal(t, 52, *drifted.VegasHitPct)

	refreshed, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionSame,
		EstHitPct:      new(10),
	})
	require.NoError(t, err)
	require.NotNil(t, refreshed.EstHitPct)
	require.NotNil(t, refreshed.VegasHitPct)
	assert.Equal(t, 67, *refreshed.VegasHitPct, "re-saving refreshes both numbers")
	assert.Equal(t, 67, *refreshed.EstHitPct, "Same as Vegas ignores the posted stale value")

	custom, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionCustom,
		EstHitPct:      new(80),
	})
	require.NoError(t, err)
	require.NotNil(t, custom.EstHitPct)
	require.NotNil(t, custom.VegasHitPct)
	assert.Equal(t, 80, *custom.EstHitPct, "custom keeps the typed number")
	assert.Equal(t, 67, *custom.VegasHitPct)

	cleared, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{})
	require.NoError(t, err)
	assert.Nil(t, cleared.EstHitPct)
	assert.Nil(t, cleared.VegasHitPct)
}

func TestSetLegReasoningPreservesVotesPlacedAndIsSilent(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")
	require.NoError(t, f.service.Vote(t.Context(), f.sam.ID, leg.ID, 1))
	placedAt := testNow.Add(-time.Hour)
	require.NoError(t, f.store.SetSlipMemberPlaced(t.Context(), f.slip.ID, f.ada.ID, &placedAt))
	f.clearHistory(t)

	updated, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionStrong,
		ReasonTags:     []string{slips.ReasonMatchup},
		RiskTag:        slips.RiskScript,
		Take:           "Trust the matchup.",
	})
	require.NoError(t, err)
	assert.Equal(t, leg.Selection, updated.Selection)
	assert.Equal(t, leg.Odds, updated.Odds)

	votes := votesOn(t, f)
	require.Len(t, votes, 1)
	assert.Equal(t, 1, votes[0].Value, "reasoning edits never clear votes")

	members, err := f.store.SlipMembers(t.Context(), f.slip.ID)
	require.NoError(t, err)
	var found bool
	for _, member := range members {
		if member.User.ID == f.ada.ID {
			found = true
			require.NotNil(t, member.PlacedAt)
			assert.True(t, placedAt.Equal(*member.PlacedAt), "reasoning edits never clear placed_at")
		}
	}
	require.True(t, found)
	assert.Empty(t, activity(t, f.store, f.slip.ID), "reasoning edits write no activity")
	assert.Equal(t, []string{fmt.Sprintf("slip:%d", f.slip.ID)}, f.published.topics)
}

func TestSetLegReasoningRules(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")
	input := slips.ReasoningInput{ConvictionTier: slips.ConvictionSame}

	_, err := f.service.SetLegReasoning(t.Context(), f.sam.ID, leg.ID, input)
	require.ErrorIs(t, err, slips.ErrNotOwner)

	_, err = f.service.SetLegReasoning(t.Context(), f.kim.ID, leg.ID, input)
	require.ErrorIs(t, err, slips.ErrNotMember)

	for _, gameID := range []string{f.started, f.atNow} {
		locked := addLeg(t, f.store, f.slip, f.ada, &gameID, "BUF ML")
		_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, locked.ID, input)
		require.ErrorIs(t, err, slips.ErrLegKickoffLocked)
	}

	pastLeg := addLeg(t, f.store, f.pastSlip, f.ada, &f.pastGame, "BUF ML")
	_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, pastLeg.ID, input)
	require.ErrorIs(t, err, slips.ErrLegKickoffLocked, "reasoning freezes at kickoff even on past weeks")

	require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipLocked))
	_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, input)
	require.NoError(t, err, "a pre-kickoff LOCKED slip accepts reasoning")

	require.NoError(t, f.store.SetSlipStatus(t.Context(), f.slip.ID, db.SlipGraded))
	_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, input)
	require.ErrorIs(t, err, slips.ErrSlipGraded)

	draft, err := f.store.FindOrCreateDraftSlip(t.Context(), f.group.ID, f.week.ID, f.ada.ID)
	require.NoError(t, err)
	draftLeg, err := f.service.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID: draft.ID, GameID: &f.upcoming, MarketType: "ML", Selection: "BUF ML", Odds: -110,
	})
	require.NoError(t, err)
	_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, draftLeg.ID, input)
	require.NoError(t, err, "a DRAFT slip accepts reasoning")
}

func TestSetLegReasoningValidatesInput(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")

	cases := []struct {
		name  string
		input slips.ReasoningInput
		want  error
	}{
		{
			name:  "unknown tier",
			input: slips.ReasoningInput{ConvictionTier: "nope"},
			want:  slips.ErrConvictionInvalid,
		},
		{
			name:  "custom missing",
			input: slips.ReasoningInput{ConvictionTier: slips.ConvictionCustom},
			want:  slips.ErrEstimateInvalid,
		},
		{
			name: "custom zero",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionCustom, EstHitPct: new(0),
			},
			want: slips.ErrEstimateInvalid,
		},
		{
			name: "custom too high",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionCustom, EstHitPct: new(100),
			},
			want: slips.ErrEstimateInvalid,
		},
		{
			name: "unknown reason",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionVibes, ReasonTags: []string{"luck"},
			},
			want: slips.ErrReasonTagInvalid,
		},
		{
			name: "too many reasons",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionVibes,
				ReasonTags:     []string{"matchup", "volume", "injury", "weather"},
			},
			want: slips.ErrReasonTagsTooMany,
		},
		{
			name: "unknown risk",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionVibes, RiskTag: "weather",
			},
			want: slips.ErrRiskTagInvalid,
		},
		{
			name: "take too long",
			input: slips.ReasoningInput{
				ConvictionTier: slips.ConvictionVibes, Take: strings.Repeat("a", 141),
			},
			want: slips.ErrReasoningTakeTooLong,
		},
	}
	for _, tc := range cases {
		_, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, tc.input)
		require.ErrorIs(t, err, tc.want, tc.name)
	}

	okTake, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionVibes,
		Take:           strings.Repeat("a", 140),
	})
	require.NoError(t, err)
	assert.Len(t, okTake.Take, 140)

	tagsOnly, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ReasonTags: []string{"weather", "injury", "matchup"},
		RiskTag:    slips.RiskDefense,
		Take:       "Just a gut feel.",
	})
	require.NoError(t, err)
	assert.Equal(t, slips.ConvictionUnset, tagsOnly.ConvictionTier)
	assert.Nil(t, tagsOnly.EstHitPct)
	assert.Nil(t, tagsOnly.VegasHitPct)
	assert.Equal(t, "matchup,injury,weather", tagsOnly.ReasonTags)
	assert.Equal(t, slips.RiskDefense, tagsOnly.RiskTag)
	assert.Equal(t, "Just a gut feel.", tagsOnly.Take)
}

func TestSetLegReasoningUnpricedOther(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	leg, err := f.store.CreateLeg(t.Context(), db.Leg{
		SlipID: f.slip.ID, UserID: f.ada.ID, GameID: &f.upcoming,
		MarketType: "OTHER", Selection: "Mystery prop", Odds: -110,
	})
	require.NoError(t, err)
	leg.Odds = 0
	leg, err = f.store.UpdateLeg(t.Context(), leg)
	require.NoError(t, err)

	for _, tier := range []string{
		slips.ConvictionLess,
		slips.ConvictionSame,
		slips.ConvictionSlight,
		slips.ConvictionStrong,
		slips.ConvictionCustom,
	} {
		_, err = f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
			ConvictionTier: tier,
			EstHitPct:      new(50),
		})
		require.ErrorIs(t, err, slips.ErrEstimateUnavailable)
	}

	vibes, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
		ConvictionTier: slips.ConvictionVibes,
		ReasonTags:     []string{slips.ReasonVibes},
		Take:           "Pure gut call.",
	})
	require.NoError(t, err)
	assert.Equal(t, slips.ConvictionVibes, vibes.ConvictionTier)
	assert.Nil(t, vibes.EstHitPct)
	assert.Nil(t, vibes.VegasHitPct)
	assert.Equal(t, "Pure gut call.", vibes.Take)
}

func TestUpdateLegClearsReasoningWhenPickChanges(t *testing.T) {
	t.Parallel()

	t.Run("canonical pick swap clears reasoning", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		leg := addLeg(t, f.store, f.slip, f.ada, &f.upcoming, "BUF ML")
		reasoned, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
			ConvictionTier: slips.ConvictionCustom,
			EstHitPct:      new(70),
			ReasonTags:     []string{slips.ReasonMatchup, slips.ReasonVolume},
			RiskTag:        slips.RiskBlowout,
			Take:           "Loud home crowd.",
		})
		require.NoError(t, err)

		changed := reasoned
		changed.Team = new("MIA")
		changed.Selection = "MIA ML"
		updated, err := f.service.UpdateLeg(t.Context(), f.ada.ID, changed)
		require.NoError(t, err)
		assert.Equal(t, db.LegReasoning{}, updated.Reasoning(),
			"a swapped pick starts with fresh, empty reasoning")
	})

	t.Run("board line drift keeps reasoning", func(t *testing.T) {
		t.Parallel()

		f := newFixture(t)
		leg, err := f.store.CreateLeg(t.Context(), db.Leg{
			SlipID: f.slip.ID, UserID: f.ada.ID, GameID: &f.upcoming,
			MarketType: "PASS_YDS", Selection: "Bryce Young Over 248.5 Pass Yds",
			Team: new("CAR"), PlayerName: new("Bryce Young"), Side: new("OVER"),
			Line: new(248.5), Odds: -110,
		})
		require.NoError(t, err)
		reasoned, err := f.service.SetLegReasoning(t.Context(), f.ada.ID, leg.ID, slips.ReasoningInput{
			ConvictionTier: slips.ConvictionStrong,
			ReasonTags:     []string{slips.ReasonVolume},
			Take:           "Volume is there.",
		})
		require.NoError(t, err)

		synced := reasoned
		synced.Line = new(254.5)
		synced.Odds = -115
		synced.Selection = "Bryce Young Over 254.5 Pass Yds"
		updated, err := f.service.UpdateLeg(t.Context(), f.ada.ID, synced)
		require.NoError(t, err)
		assert.Equal(t, reasoned.Reasoning(), updated.Reasoning(),
			"drift on the same canonical selection keeps reasoning")
	})
}

func TestReasonTagCodesOmitsVibesButKeepsLegacyLabel(t *testing.T) {
	t.Parallel()

	codes := slips.ReasonTagCodes()
	assert.NotContains(t, codes, slips.ReasonVibes)
	assert.Equal(t, "Vibes", slips.ReasonTagLabel(slips.ReasonVibes))
}

func TestSetSlipPitch(t *testing.T) {
	t.Parallel()

	f := newFixture(t)
	outsider, err := f.store.CreateUserWithIdentity(t.Context(), "Eve", "eve@example.com", "google-eve", "")
	require.NoError(t, err)

	updated, err := f.service.SetSlipPitch(t.Context(), f.ada.ID, f.slip.ID, "  Dome games   and overs  ")
	require.NoError(t, err)
	assert.Equal(t, "Dome games and overs", updated.Pitch)

	cleared, err := f.service.SetSlipPitch(t.Context(), f.ada.ID, f.slip.ID, "   ")
	require.NoError(t, err)
	assert.Empty(t, cleared.Pitch)

	tooLongPitch := strings.Repeat("x", slips.MaxReasoningTakeRunes+1)
	_, err = f.service.SetSlipPitch(t.Context(), f.ada.ID, f.slip.ID, tooLongPitch)
	require.ErrorIs(t, err, slips.ErrReasoningTakeTooLong)

	_, err = f.service.SetSlipPitch(t.Context(), outsider.ID, f.slip.ID, "Sneaky pitch")
	require.Error(t, err)

	require.NoError(t, f.store.SetSlipGrade(t.Context(), f.slip.ID, parlay.Won, db.SlipGraded))
	_, err = f.service.SetSlipPitch(t.Context(), f.ada.ID, f.slip.ID, "Too late")
	require.ErrorIs(t, err, slips.ErrSlipGraded)
}
