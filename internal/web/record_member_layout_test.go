package web_test

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func TestMemberPageLayoutOrderAndClosedHistory(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	f.addQualifyingCoOpSlips(t)
	ctx := t.Context()
	adaID := f.user.ID

	// Give Ada team and player tallies in both modes so those sections render.
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	seedTallies := func(name string, mode db.SlipMode) {
		opts := db.SlipCreateOptions{Mode: mode}
		if mode == db.SlipModeVersus {
			opts.Rules = db.VersusRules{ChanceRule: db.ChanceRuleNone}
		}
		seedSlip := func(slipName string, legs []db.Leg) {
			slip, slipErr := f.store.CreateSlipWithOptions(
				ctx, f.group.ID, week.ID, nil, slipName, db.SlateScopeFullWeek, 3, []int64{adaID}, opts,
			)
			require.NoError(t, slipErr)
			for i := range legs {
				leg := legs[i]
				leg.SlipID = slip.ID
				created, legErr := f.store.CreateLeg(ctx, leg)
				require.NoError(t, legErr)
				require.NoError(t, f.store.SetLegResult(ctx, created.ID, parlay.Won, "Grader"))
			}
			require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
		}
		teamLegs := make([]db.Leg, 0, 3)
		for i := range 3 {
			teamLegs = append(teamLegs, db.Leg{
				UserID: adaID, MarketType: "TEAM_TOTAL", Team: new("BUF"),
				Side: new("OVER"), Odds: -110,
				Selection: fmt.Sprintf("BUF Team Total Over %d", i+1), Result: parlay.Won,
			})
		}
		playerLegs := make([]db.Leg, 0, 3)
		for i := range 3 {
			playerLegs = append(playerLegs, db.Leg{
				UserID: adaID, MarketType: "PASS_YDS", PlayerName: new("Josh Allen"),
				PlayerID: new("1"), Side: new("OVER"), Odds: -110,
				Selection: fmt.Sprintf("Josh Allen Over %d Pass Yds", 250+i), Result: parlay.Won,
			})
		}
		seedSlip(name+" Teams", teamLegs)
		seedSlip(name+" Players", playerLegs)
	}
	seedTallies("Co-Op Tallies", db.SlipModeCoOp)
	seedTallies("Versus Tallies", db.SlipModeVersus)

	// A third BUF Pick-Em pick so the team highlights render.
	homeScore, awayScore := 24, 17
	for i := range 2 {
		gameID := fmt.Sprintf("pk-member-layout-%d", i)
		_, gameErr := f.store.UpsertGame(ctx, db.Game{
			ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "KC",
			Kickoff:   time.Date(2025, 9, 7, 17+i, 0, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: &homeScore, AwayScore: &awayScore,
		})
		require.NoError(t, gameErr)
		pick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, adaID, "BUF", time.Now(),
		)
		require.NoError(t, pickErr)
		_, gradeErr := f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
			{ID: pick.ID, Result: parlay.Won},
		})
		require.NoError(t, gradeErr)
	}

	cases := []struct {
		name        string
		path        string
		historyPart string
		historyKind string
		markers     []string
	}{
		{
			name:        "coop-all-time",
			path:        fmt.Sprintf("/record/members/%d", adaID),
			historyPart: fmt.Sprintf("/record/members/%d/parts/history", adaID),
			historyKind: `data-record-history="coop"`,
			markers: []string{
				`data-record-member-card`,
				`data-record-member-stats`,
				`data-record-highlights`,
				`data-record-teams`,
				`data-record-patterns`,
				`data-record-chart="member-coop-trend"`,
				`data-record-section="history"`,
			},
		},
		{
			name:        "coop-season",
			path:        fmt.Sprintf("/record/members/%d?season=2025", adaID),
			historyPart: fmt.Sprintf("/record/members/%d/parts/history?season=2025", adaID),
			historyKind: `data-record-history="coop"`,
			markers: []string{
				`data-record-member-card`,
				`data-record-member-stats`,
				`data-record-highlights`,
				`data-record-teams`,
				`data-record-patterns`,
				`data-record-chart="member-coop-trend"`,
				`data-record-section="history"`,
			},
		},
		{
			name:        "versus-season",
			path:        fmt.Sprintf("/record/members/%d?mode=versus&season=2025", adaID),
			historyPart: fmt.Sprintf("/record/members/%d/parts/history?mode=versus&season=2025", adaID),
			historyKind: `data-versus-history`,
			markers: []string{
				`data-record-member-card`,
				`data-record-member-stats`,
				`data-record-highlights`,
				`data-record-teams`,
				`data-record-patterns`,
				`data-record-chart="member-versus-trend"`,
				`data-record-section="history"`,
			},
		},
		{
			name:        "pickem-all-time",
			path:        fmt.Sprintf("/record/members/%d?mode=pickem", adaID),
			historyPart: fmt.Sprintf("/record/members/%d/parts/history?mode=pickem", adaID),
			historyKind: `data-pickem-history`,
			markers: []string{
				`data-record-member-card`,
				`data-record-member-stats`,
				`data-pickem-team-highlights`,
				`data-record-chart="member-pickem-trend"`,
				`data-record-section="history"`,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body := f.get(t, tc.path)
			assertRecordPageOrder(t, body, tc.markers...)

			assert.Contains(t, body, `data-record-member-card`)
			assert.Contains(t, body, `data-record-member-stats`)
			assert.Contains(t, body, `data-record-lazy`)
			assert.Contains(t, body, `data-record-retry`)
			assert.Contains(t, body, "Try again")
			assert.Contains(t, body, `hx-get="`+tc.historyPart+`"`)
			assert.NotContains(t, body, `<details class="ui-card" open`)
			assert.NotContains(t, body, tc.historyKind)

			part := f.getPart(t, tc.historyPart)
			assert.Contains(t, part, tc.historyKind)
		})
	}
}

func TestMemberEmptyPeriodShowsEmptyMessageAndKeepsPicker(t *testing.T) {
	t.Parallel()

	f := newRecordPeriodFixture(t)
	body := f.get(t, fmt.Sprintf("/record/members/%d?season=2026", f.bob.ID))
	require.Contains(t, body, "2026 season")
	assert.Contains(t, body, "No graded legs for Bob")
	assert.Contains(t, body, `<select`)
	assert.NotContains(t, body, `data-record-section="history"`)
}
