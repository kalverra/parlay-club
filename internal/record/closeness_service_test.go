package record_test

import (
	"strconv"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/ingest/nflverse"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/record"
)

func archiveBoxSummary(t *testing.T, store *db.Store, gameID string, fetchedAt time.Time, body string) {
	t.Helper()
	require.NoError(t, store.SaveAPIResponse(t.Context(), archive.Record{
		Source:    "espn",
		Key:       db.ArchiveSummaryKey(gameID),
		Method:    "GET",
		URL:       "https://example.test/summary",
		Status:    200,
		FetchedAt: fetchedAt,
		Body:      []byte(body),
	}))
}

func summaryJSON(completed bool, yards int) string {
	completedValue := "false"
	if completed {
		completedValue = "true"
	}
	return `{
		"header": {"competitions": [{"status": {"type": {"completed": ` + completedValue + `}}}]},
		"boxscore": {"players": [{
			"team": {"abbreviation": "BUF"},
			"statistics": [{
				"name": "passing",
				"keys": ["completions/passingAttempts", "passingYards", "passingTouchdowns", "interceptions"],
				"athletes": [{
					"athlete": {"id": "1", "displayName": "Josh Allen"},
					"stats": ["20/30", "` + strconv.Itoa(yards) + `", "2", "1"]
				}]
			}]
		}]}
	}`
}

func seedClosenessSlip(
	t *testing.T,
	store *db.Store,
	groupID, weekID int64,
	legs []db.Leg,
) {
	t.Helper()
	seedGradedSlip(t, store, groupID, weekID, "Closeness", parlay.Won, legs)
}

func TestServiceClosenessUsesArchivedSummaryAndReloadsReplacedSummary(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, raw := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada-close@example.com", "sub-ada-close", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Close Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	gameID := "g-closeness"
	homeScore, awayScore := 24, 17
	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	_, err = store.UpsertGame(ctx, db.Game{
		ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: kickoff, Status: db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)
	// Stale live boxscore_json must be ignored; only the archived summary counts.
	_, err = raw.ExecContext(ctx, "UPDATE games SET boxscore_json = ? WHERE id = ?",
		`{"hasStats":true,"stale":true}`, gameID)
	require.NoError(t, err)

	seedClosenessSlip(t, store, group.ID, week.ID, []db.Leg{
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "PASS_YDS",
			PlayerID: new("1"), PlayerName: new("Josh Allen"), Side: new("OVER"),
			Line: new(250.5), Odds: -110, Selection: "Josh Allen Over 250.5 Pass Yds",
			Result: parlay.Won,
		},
	})

	archiveBoxSummary(t, store, gameID, kickoff.Add(3*time.Hour), summaryJSON(true, 253))

	svc := record.New(store, nil, zerolog.Nop())
	period := record.Period{Season: 2025}

	mainReport, err := svc.LoadSeason(ctx, group.ID, period)
	require.NoError(t, err)
	assert.Empty(t, mainReport.Profile(ada.ID).ClosestCalls, "main page must not read box scores")

	report, err := svc.LoadSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	closest := report.Profile(ada.ID).ClosestCalls
	require.Len(t, closest, 1)
	assert.InDelta(t, 2.5/(0.30*250.5), *closest[0].Closeness, 1e-9)

	// A replaced archive row reloads through the service cache.
	archiveBoxSummary(t, store, gameID, kickoff.Add(4*time.Hour), summaryJSON(true, 251))
	replaced, err := svc.LoadSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	closest = replaced.Profile(ada.ID).ClosestCalls
	require.Len(t, closest, 1)
	assert.InDelta(t, 0.5/(0.30*250.5), *closest[0].Closeness, 1e-9)

	// An incomplete summary is skipped even though its stats would grade.
	archiveBoxSummary(t, store, gameID, kickoff.Add(5*time.Hour), summaryJSON(false, 260))
	incomplete, err := svc.LoadSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	assert.Empty(t, incomplete.Profile(ada.ID).ClosestCalls)
}

func TestServiceClosenessMissingBoxScoreSkipsPropsButKeepsGameLines(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada-nobox@example.com", "sub-ada-nobox", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "No Box Club")
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	gameID := "g-nobox"
	homeScore, awayScore := 24, 17
	_, err = store.UpsertGame(ctx, db.Game{
		ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC), Status: db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	seedClosenessSlip(t, store, group.ID, week.ID, []db.Leg{
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
			Side: new("TEAM"), Odds: -110, Selection: "BUF ML", Result: parlay.Won,
		},
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "PASS_YDS",
			PlayerID: new("1"), PlayerName: new("Josh Allen"), Side: new("OVER"),
			Line: new(250.5), Odds: -110, Selection: "Josh Allen Over 250.5 Pass Yds",
			Result: parlay.Won,
		},
	})

	svc := record.New(store, nil, zerolog.Nop())
	report, err := svc.LoadSeasonClosest(ctx, group.ID, record.Period{Season: 2025})
	require.NoError(t, err)
	closest := report.Profile(ada.ID).ClosestCalls
	require.Len(t, closest, 1)
	assert.Equal(t, "ML", closest[0].MarketType)
	assert.InDelta(t, 7.0/13.5, *closest[0].Closeness, 1e-9)
}

func TestServiceGroupClosestCallPicksAcrossMembersAndVersus(t *testing.T) {
	t.Parallel()
	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)

	ada, err := store.CreateUserWithIdentity(ctx, "Ada", "ada-groupclosest@example.com", "sub-ada-gc", "")
	require.NoError(t, err)
	ben, err := store.CreateUserWithIdentity(ctx, "Ben", "ben-groupclosest@example.com", "sub-ben-gc", "")
	require.NoError(t, err)
	group, err := store.Create(ctx, ada.ID, "Closest Club")
	require.NoError(t, err)
	_, err = store.JoinByToken(ctx, ben.ID, group.InviteToken)
	require.NoError(t, err)
	week, err := store.UpsertWeek(ctx, 2025, nflverse.SeasonTypeRegular, 1)
	require.NoError(t, err)

	gameID := "g-groupclosest"
	homeScore, awayScore := 24, 17
	_, err = store.UpsertGame(ctx, db.Game{
		ID: gameID, WeekID: week.ID, HomeTeam: "BUF", AwayTeam: "MIA",
		Kickoff: time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC), Status: db.GameFinal,
		HomeScore: &homeScore, AwayScore: &awayScore,
	})
	require.NoError(t, err)

	// Ada's moneyline is 7 points off; Ben's spread is 3.5 off and closer.
	seedClosenessSlip(t, store, group.ID, week.ID, []db.Leg{
		{
			UserID: ada.ID, GameID: &gameID, MarketType: "ML", Team: new("BUF"),
			Side: new("TEAM"), Odds: -110, Selection: "Ada ML", Result: parlay.Won,
		},
		{
			UserID: ben.ID, GameID: &gameID, MarketType: "SPREAD", Team: new("BUF"),
			Side: new("TEAM"), Line: new(-3.5), Odds: -110, Selection: "Ben -3.5", Result: parlay.Won,
		},
	})

	svc := record.New(store, nil, zerolog.Nop())
	period := record.Period{Season: 2025}
	report, err := svc.LoadSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	leg, ok := report.GroupClosestCall()
	require.True(t, ok)
	assert.Equal(t, ben.ID, leg.UserID)
	assert.Equal(t, "Ben -3.5", leg.Selection)

	// Versus profiles get the same closest-call enrichment.
	vsSlip, err := store.CreateSlipWithOptions(
		ctx, group.ID, week.ID, nil, "Versus Closest", db.SlateScopeSundayMain, 1,
		[]int64{ada.ID, ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		line   float64
		res    parlay.Result
	}{
		{ada.ID, "Ada Away ML", 0, parlay.Lost},
		{ben.ID, "Ben Home -3.5", -3.5, parlay.Won},
	} {
		leg, legErr := store.CreateLeg(ctx, db.Leg{
			SlipID: vsSlip.ID, UserID: spec.userID, GameID: &gameID,
			MarketType: "SPREAD", Team: new("BUF"), Side: new("TEAM"),
			Line: func() *float64 {
				if spec.line == 0 {
					return nil
				}
				v := spec.line
				return &v
			}(),
			Odds: -110, Selection: spec.sel,
		})
		require.NoError(t, legErr)
		if spec.line == 0 {
			// Make Ada's leg an unscorable moneyline instead of a line-less spread.
			require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
			// It is intentionally skipped, so only Ben's spread can score.
			continue
		}
		require.NoError(t, store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
	}
	require.NoError(t, store.SetSlipGrade(ctx, vsSlip.ID, parlay.Won, db.SlipGraded))

	vsReport, err := svc.LoadVersusSeasonClosest(ctx, group.ID, period)
	require.NoError(t, err)
	vsLeg, ok := vsReport.GroupClosestCall()
	require.True(t, ok)
	assert.Equal(t, ben.ID, vsLeg.UserID)
	assert.InDelta(t, 3.5/13.5, *vsLeg.Closeness, 1e-9)
}
