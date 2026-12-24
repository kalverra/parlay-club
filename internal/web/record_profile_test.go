package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func seedWebGradedSlip(
	t *testing.T,
	f *slipFixture,
	weekID int64,
	name string,
	result parlay.Result,
	legs []db.Leg,
) db.Slip {
	t.Helper()
	ctx := t.Context()
	seen := make(map[int64]struct{}, len(legs))
	var members []int64
	for _, leg := range legs {
		if _, ok := seen[leg.UserID]; ok {
			continue
		}
		seen[leg.UserID] = struct{}{}
		members = append(members, leg.UserID)
	}
	slip, err := f.store.CreateSlip(
		ctx, f.group.ID, weekID, nil, name, db.SlateScopeFullWeek, 1, members,
	)
	require.NoError(t, err)
	for i := range legs {
		leg := legs[i]
		leg.SlipID = slip.ID
		created, legErr := f.store.CreateLeg(ctx, leg)
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, created.ID, leg.Result, "Grader"))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
	return slip
}

func TestRecordMemberProfileSectionsAndPickEmTeamHighlights(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()
	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-profile@example.com", "google-bob-profile", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	game := "g-profile-web"
	homeScore, awayScore := 24, 17
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID: game, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
		Status:    db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	// Peak lost slip: Ada won, Bob lost; live peak 82%.
	peakSlip := seedWebGradedSlip(t, f, week.ID, "Peak Beat", parlay.Lost, []db.Leg{
		{
			UserID: f.user.ID, GameID: &game, MarketType: "ML", Team: new("BUF"),
			Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
		{
			UserID: bob.ID, GameID: &game, MarketType: "ML", Team: new("MIA"),
			Odds: -110, Selection: "MIA ML", Result: parlay.Lost,
		},
	})
	base := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	require.NoError(t, f.store.RecordLiveProbSnapshots(ctx, peakSlip.ID, base.Add(time.Hour),
		[]db.LiveProbSeriesSample{
			{PreGameProb: 0.45, AnchorAt: base, Prob: 0.82, State: "LIVE", ClockLabel: "Q4 2:00"},
		}))

	// Long-odds best bet.
	seedWebGradedSlip(t, f, week.ID, "Long Shot", parlay.Won, []db.Leg{
		{
			UserID: f.user.ID, GameID: &game, MarketType: "ML", Team: new("BUF"),
			Odds: 250, Selection: "BUF ML", Result: parlay.Won,
		},
	})
	// Heaviest minus-odds worst bet and one-leg short worst beat.
	seedWebGradedSlip(t, f, week.ID, "One Leg Short", parlay.Lost, []db.Leg{
		{
			UserID: f.user.ID, GameID: &game, MarketType: "ML", Team: new("BUF"),
			Odds: -500, Selection: "BUF ML", Result: parlay.Lost,
		},
	})
	// Three team legs and three player legs so the tally sections render.
	seedWebGradedSlip(t, f, week.ID, "Team Tally", parlay.Won, []db.Leg{
		{
			UserID: f.user.ID, GameID: &game, MarketType: "TEAM_TOTAL", Team: new("BUF"),
			Side: new("OVER"), Odds: -110, Selection: "BUF Team Total Over", Result: parlay.Won,
		},
		{
			UserID: f.user.ID, GameID: &game, MarketType: "TEAM_TOTAL", Team: new("BUF"),
			Side: new("OVER"), Odds: -110, Selection: "BUF Team Total Over 2", Result: parlay.Won,
		},
		{
			UserID: f.user.ID, GameID: &game, MarketType: "TEAM_TOTAL", Team: new("BUF"),
			Side: new("OVER"), Odds: -110, Selection: "BUF Team Total Over 3", Result: parlay.Won,
		},
	})
	seedWebGradedSlip(t, f, week.ID, "Player Tally", parlay.Won, []db.Leg{
		{
			UserID: f.user.ID, GameID: &game, MarketType: "PASS_YDS",
			PlayerName: new("Josh Allen"), PlayerID: new("1"), Side: new("OVER"),
			Odds: -110, Selection: "Josh Allen Over 250.5 Pass Yds", Result: parlay.Won,
		},
		{
			UserID: f.user.ID, GameID: &game, MarketType: "PASS_YDS",
			PlayerName: new("Josh Allen"), PlayerID: new("1"), Side: new("OVER"),
			Odds: -110, Selection: "Josh Allen Over 275.5 Pass Yds", Result: parlay.Won,
		},
		{
			UserID: f.user.ID, GameID: &game, MarketType: "PASS_YDS",
			PlayerName: new("Josh Allen"), PlayerID: new("1"), Side: new("OVER"),
			Odds: -110, Selection: "Josh Allen Over 299.5 Pass Yds", Result: parlay.Won,
		},
	})

	// Versus ticket: Ada misses by one leg on her own ticket.
	versusSlip, err := f.store.CreateSlipWithOptions(
		ctx, f.group.ID, week.ID, nil, "Versus Beat", db.SlateScopeSundayMain, 2,
		[]int64{f.user.ID, bob.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		team   string
		odds   int
		res    parlay.Result
	}{
		{f.user.ID, "Ada Winner", "BUF", 150, parlay.Won},
		{f.user.ID, "Ada Loser", "BUF", -110, parlay.Lost},
		{bob.ID, "Bob Loser 1", "MIA", -110, parlay.Lost},
		{bob.ID, "Bob Loser 2", "MIA", -110, parlay.Lost},
	} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: versusSlip.ID, UserID: spec.userID, GameID: &game,
			MarketType: "ML", Team: new(spec.team), Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, versusSlip.ID, parlay.Lost, db.SlipGraded))

	// Pick-Em: three BUF picks so team highlights render.
	for i, opponent := range []string{"MIA", "NYJ", "NE"} {
		gameID := fmt.Sprintf("g-pickem-profile-%d", i)
		_, gameErr := f.store.UpsertGame(ctx, db.Game{
			ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: opponent,
			Kickoff:   time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: &homeScore, AwayScore: &awayScore,
		})
		require.NoError(t, gameErr)
		pick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, f.user.ID, "BUF", time.Now(),
		)
		require.NoError(t, pickErr)
		_, gradeErr := f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
			{ID: pick.ID, Result: parlay.Won},
		})
		require.NoError(t, gradeErr)
	}

	get := func(path string) string {
		rec := httptest.NewRecorder()
		f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, path, nil))
		require.Equal(t, http.StatusOK, rec.Code, path)
		return html.UnescapeString(rec.Body.String())
	}

	coop := get(fmt.Sprintf("/record/members/%d?season=2025", f.user.ID))
	assert.Contains(t, coop, `data-record-profile`)
	assert.Contains(t, coop, `data-record-highlight="best-bets"`)
	assert.Contains(t, coop, `data-record-highlight="worst-bets"`)
	assert.Contains(t, coop, `data-record-highlight="worst-beats"`)
	assert.Contains(t, coop, "BUF ML")
	assert.Contains(t, coop, "+250")
	assert.Contains(t, coop, "-500")
	assert.Contains(t, coop, "Peaked at 82% live")
	assert.Contains(t, coop, "Missed by one leg")
	assert.Contains(t, coop, `data-record-tally-section="ride-or-die"`)
	assert.Contains(t, coop, `data-record-tally-section="cant-stand"`)
	assert.Contains(t, coop, `data-record-standouts`)
	assert.Contains(t, coop, "You own the early slate: 8-1.")
	assert.Contains(t, coop, `data-record-patterns`)
	assert.Contains(t, coop, `data-record-pattern-group="bet_type"`)
	assert.Contains(t, coop, `data-record-pattern-group="favorite"`)
	assert.Contains(t, coop, `data-record-pattern-group="over_under"`)
	assert.Contains(t, coop, `data-record-pattern-group="kickoff"`)
	assert.Contains(t, coop, `data-record-pattern-row="last_10:last_10"`)
	assert.Contains(t, coop, "Josh Allen")
	assert.Contains(t, coop, fmt.Sprintf(`href="/slips/%d"`, peakSlip.ID))

	versus := get(fmt.Sprintf("/record/members/%d?mode=versus&season=2025", f.user.ID))
	assert.Contains(t, versus, `data-record-profile`)
	assert.Contains(t, versus, `data-record-highlight="best-bets"`)
	assert.Contains(t, versus, `data-record-highlight="worst-beats"`)
	assert.Contains(t, versus, `data-record-standouts`)
	assert.Contains(t, versus, "Nothing weird yet. Suspicious.")
	assert.Contains(t, versus, `data-record-patterns`)
	assert.Contains(t, versus, "Ada Winner")
	assert.Contains(t, versus, "Ada Loser")
	assert.Contains(t, versus, fmt.Sprintf(`href="/slips/%d"`, versusSlip.ID))

	pickemGroup := get("/record?mode=pickem&season=2025")
	assert.Contains(t, pickemGroup, `data-pickem-team-highlights`)
	assert.Contains(t, pickemGroup, "Teams picked most")
	assert.Contains(t, pickemGroup, "Best teams")
	assert.Contains(t, pickemGroup, "BUF")
	pickemMember := get(fmt.Sprintf("/record/members/%d?mode=pickem&season=2025", f.user.ID))
	assert.Contains(t, pickemMember, `data-pickem-team-highlights`)
	assert.Contains(t, pickemMember, "Teams picked most")
	assert.NotContains(t, pickemMember, `data-record-standouts`)
}
