package sandbox_test

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/db/dbtest"
	"github.com/kalverra/parlay-club/internal/live"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/sandbox"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestReviewScenariosDeclareTheCatalog(t *testing.T) {
	t.Parallel()

	scenarios := sandbox.ReviewScenarios()
	assert.Len(t, scenarios, 27)

	seen := make(map[string]bool, len(scenarios))
	personas := map[sandbox.PersonaID]bool{
		sandbox.PersonaAda:  true,
		sandbox.PersonaBen:  true,
		sandbox.PersonaCleo: true,
		sandbox.PersonaDex:  true,
	}
	for _, scenario := range scenarios {
		assert.NotEmpty(t, scenario.ID)
		assert.False(t, seen[scenario.ID], "scenario id %q is reused", scenario.ID)
		seen[scenario.ID] = true
		assert.True(t, scenario.Stage.Valid(), scenario.ID)
		assert.NotEmpty(t, scenario.Target, scenario.ID)
		assert.NotNil(t, scenario.Blocks, scenario.ID)
		assert.NotNil(t, scenario.Actions, scenario.ID)
		assert.Contains(t, []sandbox.Provenance{sandbox.Captured, sandbox.Derived},
			scenario.Provenance, scenario.ID)
		if scenario.Persona == "" {
			assert.Empty(t, scenario.Group, scenario.ID)
			continue
		}
		assert.True(t, personas[scenario.Persona], scenario.ID)
		assert.Contains(t, []string{"sunday-sandbox", "me"}, scenario.Group, scenario.ID)
	}

	fixtures := sandbox.ShowcaseFixtures()
	crowded, ok := byScenarioID(scenarios, "research-crowded")
	require.True(t, ok)
	assert.Equal(t, []string{"research", "layout"}, crowded.Blocks)
	assert.Equal(t, fixtures["research-crowded"].Provenance, crowded.Provenance)
	assert.Equal(t, fixtures["research-crowded"].Note, crowded.Note)

	wide, ok := byScenarioID(scenarios, "research-wide-markets")
	require.True(t, ok)
	assert.Equal(t, []string{"research", "layout"}, wide.Blocks)
	assert.Equal(t, fixtures["research-wide-markets"].Provenance, wide.Provenance)
	assert.Equal(t, fixtures["research-wide-markets"].Note, wide.Note)
}

func TestResolveScenariosNamesAnUnresolvableScenario(t *testing.T) {
	t.Parallel()

	store, _ := dbtest.OpenStore(t)
	scenarios, err := sandbox.ResolveScenarios(t.Context(), store, sandbox.Seed{}, sandbox.Morning)
	require.Error(t, err)
	assert.Nil(t, scenarios)
	require.ErrorIs(t, err, sandbox.ErrReviewTarget)
	assert.Contains(t, err.Error(), `review scenario "week-shared"`)

	_, err = sandbox.ResolveScenarios(t.Context(), store, sandbox.Seed{}, sandbox.Stage("playoffs"))
	require.Error(t, err)
	assert.Contains(t, err.Error(), `unknown stage "playoffs"`)
}

func TestResolveScenariosBuildsPathsFromSeedAndStore(t *testing.T) {
	t.Parallel()

	ctx := t.Context()
	store, _ := dbtest.OpenStore(t)
	week9, err := store.UpsertWeek(ctx, 2026, 2, 9)
	require.NoError(t, err)

	// Upsert the active week's games that SeedScenario's legs reference.
	for _, game := range []db.Game{
		{
			ID:         sandbox.FeaturedGameID,
			WeekID:     week9.ID,
			AwayTeam:   "CIN",
			HomeTeam:   "ATL",
			AwayName:   "Cincinnati Bengals",
			HomeName:   "Atlanta Falcons",
			AwayESPNID: sandbox.FeaturedAwayESPNID,
			HomeESPNID: sandbox.FeaturedHomeESPNID,
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873045",
			WeekID:     week9.ID,
			AwayTeam:   "NYJ",
			HomeTeam:   "KC",
			AwayName:   "New York Jets",
			HomeName:   "Kansas City Chiefs",
			AwayESPNID: "20",
			HomeESPNID: "12",
			Kickoff:    time.Date(2026, time.November, 8, 21, 5, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873049",
			WeekID:     week9.ID,
			AwayTeam:   "GB",
			HomeTeam:   "NE",
			AwayName:   "Green Bay Packers",
			HomeName:   "New England Patriots",
			AwayESPNID: "9",
			HomeESPNID: "17",
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
		{
			ID:         "401873043",
			WeekID:     week9.ID,
			AwayTeam:   "LAR",
			HomeTeam:   "WSH",
			AwayName:   "Los Angeles Rams",
			HomeName:   "Washington Commanders",
			AwayESPNID: "14",
			HomeESPNID: "28",
			Kickoff:    time.Date(2026, time.November, 8, 18, 0, 0, 0, time.UTC),
			Status:     db.GameScheduled,
		},
	} {
		_, err := store.UpsertGame(ctx, game)
		require.NoError(t, err)
	}

	slipSvc := slips.New(store, &live.Hub{}, sandbox.MorningTime)
	seed, err := sandbox.SeedScenario(ctx, store, slipSvc, week9)
	require.NoError(t, err)
	require.NoError(t, sandbox.SeedHistory(ctx, store, seed, week9Registry(t)))

	resolved, err := sandbox.ResolveScenarios(ctx, store, seed, sandbox.Morning)
	require.NoError(t, err)
	require.Len(t, resolved, len(sandbox.ReviewScenarios()))

	adaGroups, err := sandbox.ResolvePersonaGroups(ctx, store, seed, sandbox.PersonaAda)
	require.NoError(t, err)
	require.Len(t, adaGroups, 2)
	assert.Equal(t, "sunday-sandbox", adaGroups[0].Scope)
	assert.Equal(t, seed.SharedGroup.ID, adaGroups[0].GroupID)
	assert.True(t, adaGroups[0].Default)
	assert.Equal(t, "me", adaGroups[1].Scope)
	assert.False(t, adaGroups[1].Default)
	assert.Equal(t, "Me", adaGroups[1].GroupName)

	benGroups, err := sandbox.ResolvePersonaGroups(ctx, store, seed, sandbox.PersonaBen)
	require.NoError(t, err)
	require.Len(t, benGroups, 2)
	assert.Equal(t, seed.SharedGroup.ID, benGroups[0].GroupID)
	assert.True(t, benGroups[0].Default)

	dexGroups, err := sandbox.ResolvePersonaGroups(ctx, store, seed, sandbox.PersonaDex)
	require.NoError(t, err)
	require.Len(t, dexGroups, 1)
	scope, ok := byScenarioID(resolved, "week-outsider")
	require.True(t, ok)
	assert.Equal(t, "me", dexGroups[0].Scope)
	assert.Equal(t, scope.GroupID, dexGroups[0].GroupID)
	assert.True(t, dexGroups[0].Default)

	sharedWeek := "/groups/" + strconv.FormatInt(seed.SharedGroup.ID, 10) + "/week"
	outsideWeek := "/groups/" + strconv.FormatInt(seed.OutsiderGroup.ID, 10) + "/week"
	currentSlip := "/slips/" + strconv.FormatInt(seed.Slip.ID, 10)

	for _, scenario := range resolved {
		assert.NotEmpty(t, scenario.Path, scenario.ID)
		assert.True(t, strings.HasPrefix(scenario.Path, "/"), scenario.ID)
	}

	weekShared := requireScenario(t, resolved, "week-shared")
	assert.Equal(t, sharedWeek, weekShared.Path)
	assert.Equal(t, seed.SharedGroup.ID, weekShared.GroupID)
	assert.Equal(t, sandbox.SharedGroupName, weekShared.GroupName)

	weekSolo := requireScenario(t, resolved, "week-solo")
	assert.NotEqual(t, weekShared.GroupID, weekSolo.GroupID)
	assert.Equal(t, "Me", weekSolo.GroupName)
	assert.Equal(t, "/groups/"+strconv.FormatInt(weekSolo.GroupID, 10)+"/week", weekSolo.Path)

	weekOutsider := requireScenario(t, resolved, "week-outsider")
	assert.Equal(t, outsideWeek, weekOutsider.Path)
	assert.Equal(t, seed.OutsiderGroup.ID, weekOutsider.GroupID)

	slipOpen := requireScenario(t, resolved, "slip-open")
	assert.Equal(t, currentSlip, slipOpen.Path)
	assert.Equal(t, seed.SharedGroup.ID, slipOpen.GroupID)

	slipDraft := requireScenario(t, resolved, "slip-draft-solo")
	assert.Equal(t, "/slips/draft", slipDraft.Path)
	assert.Equal(t, "Me", slipDraft.GroupName)

	pickSlate := requireScenario(t, resolved, "pick-slate")
	assert.Equal(t, currentSlip+"/pick", pickSlate.Path)
	pickDetail := requireScenario(t, resolved, "pick-detail")
	assert.Equal(t, currentSlip+"/pick?game="+sandbox.FeaturedGameID, pickDetail.Path)
	signals := requireScenario(t, resolved, "signals")
	assert.Equal(t, currentSlip+"/pick/signals?sig=good_price", signals.Path)
	pickTray := requireScenario(t, resolved, "pick-tray")
	assert.Equal(t, currentSlip+"/pick", pickTray.Path, "the tray is reviewed inside the pick page")
	assert.Equal(t, []string{"click:.ui-dock-bar", "wait:1000"}, pickTray.Actions)

	for id, path := range map[string]string{
		"groups":           "/groups",
		"grading-guide":    "/docs/grading",
		"profile":          "/me",
		"bankroll":         "/bankroll",
		"pickem":           "/pickem",
		"build":            "/build",
		"live":             "/live",
		"record":           "/record",
		"recap":            "/recap",
		"login-signed-out": "/login",
		"slip-midgame":     currentSlip,
		"slip-settled-win": currentSlip,
		"slip-final":       currentSlip,
	} {
		assert.Equal(t, path, requireScenario(t, resolved, id).Path, id)
	}

	fixtures := sandbox.ShowcaseFixtures()
	assert.Equal(t, fixtures["research-crowded"].Path, requireScenario(t, resolved, "research-crowded").Path)
	assert.Equal(t, fixtures["research-wide-markets"].Path,
		requireScenario(t, resolved, "research-wide-markets").Path)

	for id, want := range map[string]parlay.Result{
		"slip-history-won":  parlay.Won,
		"slip-history-lost": parlay.Lost,
	} {
		scenario := requireScenario(t, resolved, id)
		slipID, err := strconv.ParseInt(strings.TrimPrefix(scenario.Path, "/slips/"), 10, 64)
		require.NoError(t, err, id)
		assert.NotEqual(t, seed.Slip.ID, slipID, id)
		slip, err := store.SlipByID(ctx, slipID)
		require.NoError(t, err, id)
		assert.Equal(t, db.SlipGraded, slip.Status, id)
		assert.Equal(t, want, slip.Result, id)
	}

	share := requireScenario(t, resolved, "share-signed-out")
	assert.Empty(t, share.Persona)
	assert.Empty(t, share.Group)
	assert.Zero(t, share.GroupID)
	assert.Empty(t, share.GroupName)
	assert.True(t, strings.HasPrefix(share.Path, "/s/"), share.Path)
	sharedSlip, err := store.SlipByShareToken(ctx, strings.TrimPrefix(share.Path, "/s/"))
	require.NoError(t, err)
	assert.Equal(t, seed.Slip.ID, sharedSlip.ID)
}

func byScenarioID(scenarios []sandbox.ReviewScenario, id string) (sandbox.ReviewScenario, bool) {
	for _, scenario := range scenarios {
		if scenario.ID == id {
			return scenario, true
		}
	}
	return sandbox.ReviewScenario{}, false
}

func requireScenario(t *testing.T, scenarios []sandbox.ReviewScenario, id string) sandbox.ReviewScenario {
	t.Helper()

	scenario, ok := byScenarioID(scenarios, id)
	require.True(t, ok, "scenario %q is missing", id)
	return scenario
}
