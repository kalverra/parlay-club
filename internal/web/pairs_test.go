package web_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/rs/zerolog"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/parlay"
	webui "github.com/kalverra/parlay-club/internal/web"
)

const pairsTestArchetype = "(rec_yds_over, same_player_receptions_over)"

func pairsTestEstimate() eval.PairEstimate {
	return eval.PairEstimate{
		Archetype:        pairsTestArchetype,
		Relationship:     "same_player",
		ExpectedJointPct: 20,
		ShrunkLiftPct:    15,
		LiftCILowPct:     12,
		LiftCIHighPct:    18,
		ChanceA:          eval.ChanceRange{LowPct: 40, HighPct: 60},
		ChanceB:          eval.ChanceRange{LowPct: 40, HighPct: 60},
		Pairs:            1268,
		Games:            98,
	}
}

func pairsTestSnapshot(estimates []eval.PairEstimate) *eval.Snapshot {
	return &eval.Snapshot{
		Report: eval.Report{
			PairDiscovery: eval.PairDiscoverySummary{Estimates: estimates},
		},
		Version:    eval.SnapshotVersion,
		ComputedAt: time.Date(2026, 12, 29, 12, 0, 0, 0, time.UTC),
	}
}

func setSlipPairCache(t *testing.T, fixture *slipFixture, cache *eval.ReportCache) {
	t.Helper()
	fixture.deps.EvalCache = cache
	fixture.handler = webui.NewWithDeps(fixture.deps)
}

func setSlipPairReport(t *testing.T, fixture *slipFixture, estimates []eval.PairEstimate) {
	t.Helper()
	cache, _ := newReportCacheForSnapshot(t, pairsTestSnapshot(estimates))
	setSlipPairCache(t, fixture, cache)
}

func addPairsGame(
	t *testing.T,
	fixture *slipFixture,
	id string,
	kickoff time.Time,
	status db.GameStatus,
) db.Game {
	t.Helper()
	game, err := fixture.store.UpsertGame(t.Context(), db.Game{
		ID:         id,
		WeekID:     fixture.week.ID,
		HomeTeam:   "BUF",
		AwayTeam:   "MIA",
		HomeName:   "Buffalo Bills",
		AwayName:   "Miami Dolphins",
		HomeESPNID: "2",
		AwayESPNID: "15",
		Kickoff:    kickoff,
		Status:     status,
		UpdatedAt:  time.Now().UTC(),
	})
	require.NoError(t, err)
	return game
}

func addCoopPairLegs(t *testing.T, fixture *slipFixture, game db.Game) {
	t.Helper()
	legs := []db.Leg{
		{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "REC_YDS",
			Selection:  "Khalil Shakir Over 55.5 Rec Yds",
			Team:       new("BUF"),
			PlayerName: new("Khalil Shakir"),
			PlayerID:   new("espn-shakir"),
			Side:       new("OVER"),
			Line:       new(55.5),
			Odds:       -110,
		},
		{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "RECEPTIONS",
			Selection:  "Khalil Shakir Over 4.5 Receptions",
			Team:       new("BUF"),
			PlayerName: new("Khalil Shakir"),
			PlayerID:   new("espn-shakir"),
			Side:       new("OVER"),
			Line:       new(4.5),
			Odds:       -110,
		},
	}
	for i := range legs {
		addStoredLeg(t, fixture, legs[i])
	}
}

func getSlipPairs(t *testing.T, handler http.Handler, slipID int64) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pairs", slipID),
		nil,
	)
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSlipPairsRouteRendersForOpenAndLockedSlips(t *testing.T) {
	t.Parallel()

	for _, locked := range []bool{false, true} {
		name := "open"
		if locked {
			name = "locked"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture := newSlipFixture(t, 2)
			game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
			addCoopPairLegs(t, fixture, game)
			if locked {
				require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
			}
			setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

			rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
			require.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			text := html.UnescapeString(body)
			assert.Contains(t, body, `data-slip-pairs`)
			assert.Contains(t, body, `<details class="group border-t border-line px-2.5 py-2 sm:px-4" data-slip-pairs>`)
			assert.Contains(t, body, `data-term-tip="correlation"`)
			assert.NotContains(t, body, `data-pair-all`)
			assert.Contains(t, text, "How these legs mix")
			assert.Contains(t, text, "Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions")
			assert.Contains(t, text, "Move together.")
			assert.Contains(t, text, "Pairs like this landed together about 35% of the time. Multiplying says 20%.")
			assert.Contains(t, text, "From 1,268 pairs in 98 past games.")
			assert.Contains(t, text, "These are averages from past games, not this pair's own chance.")
			assert.Contains(t, text, "Your ticket's chance and price still just multiply the legs.")
			assert.Contains(t, text, "Books usually pay less when legs move together.")
			assert.NotContains(t, text, "Legs that pull apart")
		})
	}
}

func TestSlipPairsRouteCopyStates(t *testing.T) {
	t.Parallel()

	t.Run("no clear link", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		estimate := pairsTestEstimate()
		estimate.ShrunkLiftPct = 0
		estimate.LiftCILowPct = -5
		estimate.LiftCIHighPct = 5
		setSlipPairReport(t, fixture, []eval.PairEstimate{estimate})

		rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
		require.Equal(t, http.StatusOK, rec.Code)
		body := rec.Body.String()
		text := html.UnescapeString(body)
		assert.Contains(t, body, `data-pair-all`)
		assert.Contains(t, text, "No strong links between these legs in past games.")
		assert.Contains(t, text, "All 1 pair")
		assert.Contains(
			t,
			text,
			"No clear link in past games: Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions.",
		)
		assert.NotContains(t, text, "Books usually pay less")
		assert.NotContains(t, text, "Move together.")
	})

	t.Run("not measured", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		estimate := pairsTestEstimate()
		estimate.ChanceA = eval.ChanceRange{LowPct: 10, HighPct: 20}
		setSlipPairReport(t, fixture, []eval.PairEstimate{estimate})

		rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
		require.Equal(t, http.StatusOK, rec.Code)
		text := html.UnescapeString(rec.Body.String())
		assert.Contains(t, text, "We haven't seen enough pairs like these to say.")
		assert.Contains(t, text, "All 1 pair")
		assert.Contains(
			t,
			text,
			"Not enough past games like this to say: Khalil Shakir Over 55.5 Rec Yds + Khalil Shakir Over 4.5 Receptions.",
		)
	})
}

func TestSlipPairsRouteAnswersEmptyWhenNotEligible(t *testing.T) {
	t.Parallel()

	assertEmpty := func(t *testing.T, rec *httptest.ResponseRecorder) {
		t.Helper()
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
	}

	t.Run("live", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		game := addPairsGame(t, fixture, "game-pairs", now.Add(-time.Hour), db.GameLive)
		addCoopPairLegs(t, fixture, game)
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
		setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

		assertEmpty(t, getSlipPairs(t, fixture.handler, fixture.slip.ID))
	})

	t.Run("graded", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		require.NoError(t, fixture.store.SetSlipGrade(t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded))
		setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

		assertEmpty(t, getSlipPairs(t, fixture.handler, fixture.slip.ID))
	})

	t.Run("single leg", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game.ID),
			MarketType: "REC_YDS",
			Selection:  "Khalil Shakir Over 55.5 Rec Yds",
			Team:       new("BUF"),
			PlayerName: new("Khalil Shakir"),
			PlayerID:   new("espn-shakir"),
			Side:       new("OVER"),
			Line:       new(55.5),
			Odds:       -110,
		})
		setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

		assertEmpty(t, getSlipPairs(t, fixture.handler, fixture.slip.ID))
	})

	t.Run("cross-game", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game1 := addPairsGame(t, fixture, "game-one", gameKickoff(), db.GameScheduled)
		game2 := addPairsGame(t, fixture, "game-two", gameKickoff(), db.GameScheduled)
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game1.ID),
			MarketType: "REC_YDS",
			Selection:  "Khalil Shakir Over 55.5 Rec Yds",
			Team:       new("BUF"),
			PlayerName: new("Khalil Shakir"),
			PlayerID:   new("espn-shakir"),
			Side:       new("OVER"),
			Line:       new(55.5),
			Odds:       -110,
		})
		addStoredLeg(t, fixture, db.Leg{
			UserID:     fixture.user.ID,
			GameID:     new(game2.ID),
			MarketType: "RECEPTIONS",
			Selection:  "Khalil Shakir Over 4.5 Receptions",
			Team:       new("BUF"),
			PlayerName: new("Khalil Shakir"),
			PlayerID:   new("espn-shakir"),
			Side:       new("OVER"),
			Line:       new(4.5),
			Odds:       -110,
		})
		setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

		assertEmpty(t, getSlipPairs(t, fixture.handler, fixture.slip.ID))
	})
}

func TestSlipPairsRouteOutsiderGetsNotFound(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
	addCoopPairLegs(t, fixture, game)
	setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})

	outsider, err := fixture.store.CreateUserWithIdentity(
		t.Context(), "Cleo", "cleo@example.com", "google-cleo", "")
	require.NoError(t, err)
	outsiderGroup, err := fixture.store.Create(t.Context(), outsider.ID, "Other Club")
	require.NoError(t, err)
	fixture.deps.UserFrom = func(context.Context) (db.User, bool) { return outsider, true }
	fixture.deps.GroupFrom = func(context.Context) (db.Group, bool) { return outsiderGroup, true }
	fixture.deps.GroupsFrom = func(context.Context) []webui.GroupOption {
		return []webui.GroupOption{{ID: outsiderGroup.ID, Name: outsiderGroup.Name, Current: true}}
	}
	fixture.handler = webui.NewWithDeps(fixture.deps)

	pairsRec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
	panelRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(panelRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	assert.Equal(t, http.StatusNotFound, pairsRec.Code)
	assert.Equal(t, panelRec.Code, pairsRec.Code, "outsiders get the same answer loadSlip gives elsewhere")
}

type failingPairReportSource struct{}

func (failingPairReportSource) Load(
	context.Context, string,
) (*eval.Snapshot, string, bool, error) {
	return nil, "", false, errors.New("report storage unavailable")
}

type forbiddenPairReportSource struct {
	t     *testing.T
	calls atomic.Int32
}

func (s *forbiddenPairReportSource) Load(
	context.Context, string,
) (*eval.Snapshot, string, bool, error) {
	s.calls.Add(1)
	s.t.Errorf("the slip page must not load the eval report")
	return nil, "", false, errors.New("report load forbidden")
}

func getSlipPage(t *testing.T, handler http.Handler, slipID int64) *httptest.ResponseRecorder {
	t.Helper()
	rec := httptest.NewRecorder()
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d", slipID),
		nil,
	)
	handler.ServeHTTP(rec, req)
	return rec
}

func TestSlipPageRendersPairsSlotOnlyWhenPreKickoff(t *testing.T) {
	t.Parallel()

	for _, locked := range []bool{false, true} {
		name := "open"
		if locked {
			name = "locked"
		}
		t.Run(name, func(t *testing.T) {
			t.Parallel()

			fixture := newSlipFixture(t, 2)
			game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
			addCoopPairLegs(t, fixture, game)
			if locked {
				require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))
			}

			rec := getSlipPage(t, fixture.handler, fixture.slip.ID)
			require.Equal(t, http.StatusOK, rec.Code)
			body := rec.Body.String()
			assert.Contains(t, body, `data-slip-pairs-slot`)
			assert.Contains(t, body, fmt.Sprintf(`hx-get="/slips/%d/pairs"`, fixture.slip.ID))
			assert.Contains(t, body, `hx-trigger="load"`)
			assert.Contains(t, body, `hx-target="this"`)
			assert.Contains(t, body, `hx-swap="outerHTML"`)
			slotIdx := strings.Index(body, `data-slip-pairs-slot`)
			legIdx := strings.Index(body, `id="slip-leg-`)
			assert.Greater(t, slotIdx, legIdx, "pairs slot should render below legs")
			if locked {
				gameIdx := strings.Index(body, `data-locked-game`)
				assert.Less(t, gameIdx, slotIdx, "locked slip legs should appear before pairs slot")
				if compIdx := strings.Index(body, `data-slip-compounding`); compIdx != -1 {
					assert.Less(t, gameIdx, compIdx, "locked slip legs should appear before compounding card")
				}
			}
		})
	}

	t.Run("live", func(t *testing.T) {
		t.Parallel()

		now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
		fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
		game := addPairsGame(t, fixture, "game-pairs", now.Add(-time.Hour), db.GameLive)
		addCoopPairLegs(t, fixture, game)
		require.NoError(t, fixture.store.SetSlipStatus(t.Context(), fixture.slip.ID, db.SlipLocked))

		rec := getSlipPage(t, fixture.handler, fixture.slip.ID)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `data-slip-pairs-slot`)
	})

	t.Run("graded", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		require.NoError(t, fixture.store.SetSlipGrade(
			t.Context(), fixture.slip.ID, parlay.Won, db.SlipGraded,
		))

		rec := getSlipPage(t, fixture.handler, fixture.slip.ID)
		require.Equal(t, http.StatusOK, rec.Code)
		assert.NotContains(t, rec.Body.String(), `data-slip-pairs-slot`)
	})
}

func TestSlipPageNeverLoadsEvalReport(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
	addCoopPairLegs(t, fixture, game)
	source := &forbiddenPairReportSource{t: t}
	setSlipPairCache(t, fixture, eval.NewReportCache(source))

	rec := getSlipPage(t, fixture.handler, fixture.slip.ID)
	require.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `data-slip-pairs-slot`)
	assert.Zero(t, source.calls.Load(), "the slip page must not touch the eval report")

	panelRec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(panelRec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, fmt.Sprintf("/slips/%d/panel", fixture.slip.ID), nil,
	))
	require.Equal(t, http.StatusOK, panelRec.Code)
	assert.Zero(t, source.calls.Load(), "the slip panel must not touch the eval report")
}

func TestSlipSharePageOmitsPairsSlot(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
	addCoopPairLegs(t, fixture, game)
	setSlipPairReport(t, fixture, []eval.PairEstimate{pairsTestEstimate()})
	token, err := fixture.store.EnsureSlipShareToken(t.Context(), fixture.slip.ID)
	require.NoError(t, err)

	mux := http.NewServeMux()
	mux.Handle("GET /s/{token}", webui.NewShareHandler(fixture.deps))
	rec := httptest.NewRecorder()
	mux.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(), http.MethodGet, "/s/"+token, nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	assert.NotContains(t, rec.Body.String(), `data-slip-pairs-slot`)
	assert.NotContains(t, rec.Body.String(), fmt.Sprintf(`hx-get="/slips/%d/pairs"`, fixture.slip.ID))
}

func TestSlipPairsRouteAnswersEmptyWithoutReport(t *testing.T) {
	t.Parallel()

	t.Run("nil snapshot", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		setSlipPairCache(t, fixture, eval.NewReportCache(nil))

		rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
	})

	t.Run("load error logs a warning", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		var logs bytes.Buffer
		fixture.deps.Logger = zerolog.New(&logs)
		setSlipPairCache(t, fixture, eval.NewReportCache(failingPairReportSource{}))

		rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
		assert.Contains(t, logs.String(), "slip pairs report cache get failed")
	})

	t.Run("empty estimates", func(t *testing.T) {
		t.Parallel()

		fixture := newSlipFixture(t, 2)
		game := addPairsGame(t, fixture, "game-pairs", gameKickoff(), db.GameScheduled)
		addCoopPairLegs(t, fixture, game)
		cache, _ := newReportCacheForSnapshot(t, pairsTestSnapshot(nil))
		setSlipPairCache(t, fixture, cache)

		rec := getSlipPairs(t, fixture.handler, fixture.slip.ID)
		assert.Equal(t, http.StatusOK, rec.Code)
		assert.Empty(t, rec.Body.String())
	})
}

func TestSlipPairsRouteVersusNamesOnlyViewerLegs(t *testing.T) {
	t.Parallel()

	f := newVersusLobbyFixture(t)
	cache, _ := newReportCacheForSnapshot(t, pairsTestSnapshot([]eval.PairEstimate{pairsTestEstimate()}))
	f.evalCache = cache
	slip := f.createVersusSlip(t, 3)

	addPair := func(user db.User, playerID, playerName, selectionPrefix string) {
		for _, leg := range []db.Leg{
			{
				SlipID:     slip.ID,
				UserID:     user.ID,
				GameID:     new(f.game1.ID),
				MarketType: "REC_YDS",
				Selection:  selectionPrefix + " Over 55.5 Rec Yds",
				Team:       new("BUF"),
				PlayerName: new(playerName),
				PlayerID:   new(playerID),
				Side:       new("OVER"),
				Line:       new(55.5),
				Odds:       -110,
			},
			{
				SlipID:     slip.ID,
				UserID:     user.ID,
				GameID:     new(f.game1.ID),
				MarketType: "RECEPTIONS",
				Selection:  selectionPrefix + " Over 4.5 Receptions",
				Team:       new("BUF"),
				PlayerName: new(playerName),
				PlayerID:   new(playerID),
				Side:       new("OVER"),
				Line:       new(4.5),
				Odds:       -110,
			},
		} {
			_, err := f.svc.AddLeg(t.Context(), user.ID, leg)
			require.NoError(t, err)
		}
	}

	addPair(f.ada, "espn-ada", "Ada Secret", "Ada Secret")
	addPair(f.ben, "espn-ben", "Ben Public", "Ben Public")

	checkBen := func(t *testing.T) {
		t.Helper()
		rec := getSlipPairs(t, f.handlerAs(f.ben), slip.ID)
		require.Equal(t, http.StatusOK, rec.Code)
		text := html.UnescapeString(rec.Body.String())
		assert.Contains(t, text, "Ben Public Over 55.5 Rec Yds + Ben Public Over 4.5 Receptions")
		assert.NotContains(t, text, "Ada Secret")
	}

	checkBen(t)

	// A revealed Versus slip that is still not live (no valid entry yet)
	// keeps its readout, and it still reads only the viewer's own legs.
	f.now = f.game1.Kickoff.Add(time.Minute)
	checkBen(t)

	adaRec := getSlipPairs(t, f.handlerAs(f.ada), slip.ID)
	require.Equal(t, http.StatusOK, adaRec.Code)
	adaText := html.UnescapeString(adaRec.Body.String())
	assert.Contains(t, adaText, "Ada Secret Over 55.5 Rec Yds + Ada Secret Over 4.5 Receptions")
	assert.NotContains(t, adaText, "Ben Public")
}
