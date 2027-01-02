package web

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/signals"
)

func TestSignalsStateRoundTrip(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	slip := db.Slip{Mode: db.SlipModeCoOp}
	want := signalsState{
		pick: pickState{
			Window:   board.WindowSundayEarly,
			RiskMode: board.RiskLongshot,
			Build:    true,
			Now:      now,
			Boost: board.BoostGoal{
				Book:           "draftkings",
				BoostPct:       25,
				Type:           board.BoostSGPPlus,
				MinLegs:        3,
				MinCombinedOdd: 300,
				MinLegOdd:      -200,
				RequiredGameID: "2026-wk9-buf-kc",
			},
		},
		Signal: board.SignalStats,
		Story:  signals.StoryBounceBack,
		Market: board.CategoryReceiving,
		GameID: "2026-wk9-buf-kc",
		Sort:   board.SignalSortChance,
		Limit:  50,
	}
	want = want.normalized()

	pageURL := want.PageURL(42)
	assert.Contains(t, pageURL, "/slips/42/pick/signals?")
	for _, wantPart := range []string{
		"win=sun_early", "risk=longshot", "build=1", "bb=draftkings", "bp=25", "bt=sgp_plus",
		"bl=3", "bo=300", "blo=-200", "bg=2026-wk9-buf-kc", "sig=promising", "story=bounce_back", "mk=receiving",
		"gm=2026-wk9-buf-kc", "by=chance", "n=50",
	} {
		assert.Contains(t, pageURL, wantPart)
	}
	listURL := want.ListURL(42)
	assert.Contains(t, listURL, "/slips/42/pick/signals/list?")
	assert.Contains(t, listURL, "sig=promising")
	assert.Contains(t, listURL, "story=bounce_back")

	// URL -> state round trip.
	req := httptest.NewRequestWithContext(t.Context(), http.MethodGet, pageURL, nil)
	assert.Equal(t, want, parseSignalsState(req, slip, now))

	// Hidden fields -> posted form -> state round trip.
	form := url.Values{}
	for _, field := range want.HiddenFields() {
		form.Set(field.Name, field.Value)
	}
	postReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodPost,
		"/slips/42/legs",
		strings.NewReader(form.Encode()),
	)
	postReq.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	require.NoError(t, postReq.ParseForm())
	assert.Equal(t, want, parseSignalsState(postReq, slip, now))

	// The board's Back link returns to /build for a Build visit and to the pick
	// board otherwise, keeping the board's own kept state.
	back, err := url.Parse(want.BackURL(42))
	require.NoError(t, err)
	assert.Equal(t, "/build", back.Path)
	assert.Equal(t, "42", back.Query().Get("slip_id"))
	assert.Empty(t, back.Query().Get("build"))
	nonBuild := want
	nonBuild.pick.Build = false
	back, err = url.Parse(nonBuild.BackURL(42))
	require.NoError(t, err)
	assert.Equal(t, "/slips/42/pick", back.Path)
	assert.Equal(t, "sun_early", back.Query().Get("win"))
	assert.Equal(t, "longshot", back.Query().Get("risk"))
	assert.Empty(t, back.Query().Get("game"))

	// Changing the tab keeps the window, game, and sort but drops the market
	// and resets the visible count.
	tab := want.WithSignal(board.SignalEV)
	assert.Equal(t, board.SignalEV, tab.Signal)
	assert.Equal(t, board.WindowSundayEarly, tab.pick.Window)
	assert.Equal(t, "2026-wk9-buf-kc", tab.GameID)
	assert.Equal(t, board.SignalSortChance, tab.Sort)
	assert.Empty(t, tab.Market)
	assert.Equal(t, signalsDefaultLimit, tab.Limit)

	// Filter and sort changes reset the visible count.
	assert.Equal(t, signalsDefaultLimit, want.WithMarket(board.CategoryLines).Limit)
	assert.Equal(t, signalsDefaultLimit, want.WithGame("g2").Limit)
	assert.Equal(t, signalsDefaultLimit, want.WithWindow(board.WindowMonday).Limit)
	assert.Equal(t, signalsDefaultLimit, want.WithSort(board.SignalSortKickoff).Limit)
	assert.Equal(t, 75, want.WithMore().Limit)

	// Clearing filters keeps the board state and signal.
	cleared := want.WithClearFilters()
	assert.Empty(t, cleared.Market)
	assert.Empty(t, cleared.GameID)
	assert.Empty(t, cleared.pick.Window)
	assert.Equal(t, board.SignalSortStrength, cleared.Sort)
	assert.Equal(t, signalsDefaultLimit, cleared.Limit)
	assert.Equal(t, board.SignalStats, cleared.Signal)
	assert.Empty(t, cleared.Story)
	assert.Equal(t, "longshot", cleared.values().Get("risk"))
}

func TestSignalsStateDefaultsAndBounds(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 15, 0, 0, 0, time.UTC)
	slip := db.Slip{Mode: db.SlipModeCoOp}

	defaults := parseSignalsState(
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/slips/42/pick/signals", nil),
		slip,
		now,
	)
	assert.Equal(t, board.SignalStats, defaults.Signal)
	assert.Empty(t, defaults.Story)
	assert.Empty(t, defaults.Market)
	assert.Empty(t, defaults.GameID)
	assert.Equal(t, board.SignalSortStrength, defaults.Sort)
	assert.Equal(t, signalsDefaultLimit, defaults.Limit)
	assert.Contains(t, defaults.PageURL(42), "sig=promising")
	assert.NotContains(t, defaults.PageURL(42), "by=")
	assert.NotContains(t, defaults.PageURL(42), "n=")

	// Retired good_price and bogus signal params fall back to Promising Picks.
	for _, rawSig := range []string{"good_price", "bogus"} {
		bad := parseSignalsState(
			httptest.NewRequestWithContext(
				t.Context(), http.MethodGet,
				"/slips/42/pick/signals?sig="+rawSig+"&story=bogus&mk=bogus&by=bogus&n=-1", nil,
			),
			slip,
			now,
		)
		assert.Equal(t, board.SignalStats, bad.Signal, "sig=%s", rawSig)
		assert.Empty(t, bad.Story)
		assert.Empty(t, bad.Market)
		assert.Equal(t, board.SignalSortStrength, bad.Sort)
		assert.Equal(t, signalsDefaultLimit, bad.Limit)
	}

	for _, test := range []struct {
		raw  string
		want int
	}{
		{"1", 25},
		{"25", 25},
		{"26", 50},
		{"999", 1000},
		{"1000", 1000},
		{"1001", 1000},
	} {
		got := parseSignalsState(
			httptest.NewRequestWithContext(
				t.Context(), http.MethodGet, "/slips/42/pick/signals?n="+test.raw, nil,
			),
			slip,
			now,
		)
		assert.Equal(t, test.want, got.Limit, "n=%s", test.raw)
	}

	// Team totals fold into the Lines market bucket.
	folded := parseSignalsState(
		httptest.NewRequestWithContext(
			t.Context(), http.MethodGet, "/slips/42/pick/signals?mk=team_totals", nil,
		),
		slip,
		now,
	)
	assert.Equal(t, board.CategoryLines, folded.Market)
}

func TestSignalReasonWording(t *testing.T) {
	t.Parallel()

	evCases := []struct {
		name   string
		reason board.SignalReason
		want   string
	}{
		{
			name: "ev with fair label",
			reason: board.SignalReason{EV: analyzer.ExpectedValue{
				Valid: true, Positive: true, EVPct: 3.2, FairLabel: "Pinnacle",
			}},
			want: "Pays 3.2% over fair · Pinnacle",
		},
		{
			name:   "ev without fair label",
			reason: board.SignalReason{EV: analyzer.ExpectedValue{Valid: true, Positive: true, EVPct: 4.0}},
			want:   "Pays 4.0% over fair",
		},
	}
	for _, test := range evCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, evReason(test.reason))
		})
	}

	over := board.Row{Side: "OVER"}
	under := board.Row{Side: "UNDER"}
	cueCases := []struct {
		name string
		row  board.Row
		cue  board.StatsCue
		want string
	}{
		{
			name: "last five over majority",
			row:  over,
			cue: board.StatsCue{
				Kind: board.StatsCueLastFive,
				L5:   signals.L5Signal{Hits: 4, Total: 5},
			},
			want: "Over in 4 of last 5",
		},
		{
			name: "last five under majority",
			row:  under,
			cue: board.StatsCue{
				Kind: board.StatsCueLastFive,
				L5:   signals.L5Signal{Hits: 4, Total: 5},
			},
			want: "Under in 4 of last 5",
		},
		{
			name: "last five median when hits not majority",
			row:  over,
			cue: board.StatsCue{
				Kind: board.StatsCueLastFive,
				L5:   signals.L5Signal{Hits: 2, Total: 4, Median: 62},
			},
			want: "Median 62 over last 4",
		},
		{
			name: "usage",
			row:  over,
			cue: board.StatsCue{
				Kind:        board.StatsCueUsage,
				Opportunity: signals.OpportunitySignal{Actual: 62, Expected: 75},
			},
			want: "Averages 62, usage says 75",
		},
		{
			name: "defense",
			row:  over,
			cue: board.StatsCue{
				Kind:    board.StatsCueDefense,
				Defense: signals.DefenseSignal{Opponent: "MIA", Rank: 28, Split: "pass"},
			},
			want: "MIA #28 vs pass",
		},
		{
			name: "separation",
			row:  over,
			cue: board.StatsCue{
				Kind:       board.StatsCueSeparation,
				Separation: signals.SeparationSignal{AvgYards: 3.4, Games: 5},
			},
			want: "3.4 yds avg separation",
		},
		{
			name: "revenge",
			row:  over,
			cue: board.StatsCue{
				Kind:    board.StatsCueRevenge,
				Revenge: signals.RevengeSignal{Opponent: "MIA", PriorGames: 12},
			},
			want: "Revenge game vs former team MIA",
		},
		{
			name: "teammate out",
			row:  over,
			cue: board.StatsCue{
				Kind: board.StatsCueVacated,
				Out:  []string{"Other Receiver"},
			},
			want: "Other Receiver out",
		},
	}
	for _, test := range cueCases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			assert.Equal(t, test.want, statsCueLine(test.row, test.cue))
		})
	}

	pairs := promisingReason(over, board.SignalReason{Cues: []board.StatsCue{
		{Kind: board.StatsCueLastFive, L5: signals.L5Signal{Hits: 4, Total: 5}},
		{Kind: board.StatsCueDefense, Defense: signals.DefenseSignal{Opponent: "MIA", Rank: 28, Split: "pass"}},
	}})
	assert.Equal(t, "Over in 4 of last 5 · MIA #28 vs pass", pairs)

	more := promisingReason(over, board.SignalReason{Cues: []board.StatsCue{
		{Kind: board.StatsCueLastFive, L5: signals.L5Signal{Hits: 4, Total: 5}},
		{Kind: board.StatsCueDefense, Defense: signals.DefenseSignal{Opponent: "MIA", Rank: 28, Split: "pass"}},
		{Kind: board.StatsCueUsage, Opportunity: signals.OpportunitySignal{Actual: 62, Expected: 75}},
	}})
	assert.Equal(t, "Over in 4 of last 5 · MIA #28 vs pass · +1 more", more)
}

func TestPromisingCueChipsKeepEveryCue(t *testing.T) {
	t.Parallel()

	over := board.Row{Side: "OVER"}
	chips := promisingCueChips(over, []board.StatsCue{
		{Kind: board.StatsCueLastFive, L5: signals.L5Signal{Hits: 4, Total: 5}},
		{Kind: board.StatsCueUsage, Opportunity: signals.OpportunitySignal{Actual: 54, Expected: 68}},
		{Kind: board.StatsCueDefense, Defense: signals.DefenseSignal{Opponent: "MIA", Rank: 28, Split: "pass"}},
		{Kind: board.StatsCueVacated, Out: []string{"Other Receiver"}},
	})
	require.Len(t, chips, 4)
	assert.Equal(t, "L5", chips[0].Short)
	assert.Equal(t, "4/5", chips[0].Label)
	assert.Equal(t, "Over in 4 of last 5", chips[0].Title)
	assert.Equal(t, "Usage", chips[1].Short)
	assert.Equal(t, "54→68", chips[1].Label)
	assert.Equal(t, "Def", chips[2].Short)
	assert.Equal(t, "#28 pass", chips[2].Label)
	assert.Equal(t, "Out", chips[3].Short)
	assert.Equal(t, "O. Receiver", chips[3].Label)
}

func TestSignalsStateCueParam(t *testing.T) {
	t.Parallel()

	slip := db.Slip{ID: 7, Status: db.SlipOpen}
	req := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/7/pick/signals?sig=promising&cue=last_five",
		nil,
	)
	state := parseSignalsState(req, slip, time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC))
	assert.Equal(t, board.StatsCueLastFive, state.Cue)
	assert.Contains(t, state.PageURL(7), "cue=last_five")

	// Switching tabs or clearing filters drops cue.
	assert.Empty(t, state.WithSignal(board.SignalEV).Cue)
	assert.Empty(t, state.WithClearFilters().Cue)
	assert.NotContains(t, state.WithSignal(board.SignalEV).PageURL(7), "cue=")

	// Non-promising tab ignores bogus or stray cue param.
	evReq := httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		"/slips/7/pick/signals?sig=ev&cue=last_five",
		nil,
	)
	evState := parseSignalsState(evReq, slip, time.Date(2026, 12, 6, 15, 0, 0, 0, time.UTC))
	assert.Empty(t, evState.Cue)
}

func TestSignalsRowGroupsByStoryKindAndKeepsUnknown(t *testing.T) {
	t.Parallel()

	groupedState := signalsState{
		Signal: board.SignalStats,
		Sort:   board.SignalSortStrength,
	}
	rows := []SignalRowView{
		{Text: "no story"},
		{Text: "custom z", StoryKind: signals.StoryKind("zeta_angle"), StoryLabel: "Zeta angle"},
		{Text: "due", StoryKind: signals.StoryDueVolume, StoryLabel: "Due for volume"},
		{Text: "custom a", StoryKind: signals.StoryKind("alpha_angle"), StoryLabel: "Alpha angle"},
		{Text: "bounce", StoryKind: signals.StoryBounceBack, StoryLabel: "Bounce-back"},
		{Text: "env", StoryKind: signals.StoryEnvFunnel, StoryLabel: "Game script"},
	}

	groups := signalsRowGroups(groupedState, rows)
	require.Len(t, groups, 6)
	keys := make([]string, len(groups))
	labels := make([]string, len(groups))
	for i, g := range groups {
		keys[i] = g.StoryKey
		labels[i] = g.Label
		for _, r := range g.Rows {
			assert.Empty(t, r.StoryLabel, "grouped rows clear duplicate StoryLabel")
		}
	}
	assert.Equal(t, []string{
		string(signals.StoryBounceBack),
		string(signals.StoryDueVolume),
		string(signals.StoryEnvFunnel),
		"alpha_angle",
		"zeta_angle",
		"more",
	}, keys)
	assert.Equal(t, []string{
		"Bounce-back",
		"Due for volume",
		"Game script",
		"Alpha angle",
		"Zeta angle",
		"More picks",
	}, labels)

	// Ungrouped sorts return nil groups.
	assert.Nil(t, signalsRowGroups(signalsState{Signal: board.SignalStats, Sort: board.SignalSortChance}, rows))
	assert.Nil(t, signalsRowGroups(signalsState{Signal: board.SignalEV, Sort: board.SignalSortStrength}, rows))
}

func TestSignalsGroupedHelper(t *testing.T) {
	t.Parallel()

	assert.True(t, signalsGrouped(signalsState{Signal: board.SignalStats, Sort: board.SignalSortStrength}))
	assert.False(t, signalsGrouped(signalsState{Signal: board.SignalStats, Sort: board.SignalSortChance}))
	assert.False(t, signalsGrouped(signalsState{Signal: board.SignalStats, Sort: board.SignalSortKickoff}))
	assert.False(t, signalsGrouped(signalsState{Signal: board.SignalEV, Sort: board.SignalSortStrength}))
}

func TestApplySignalBoostCues(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name          string
		goal          board.BoostGoal
		row           board.Row
		wantBelow     bool
		wantFloorText string
		wantGameMatch bool
	}{
		{
			name: "inactive boost sets nothing",
			goal: board.BoostGoal{},
			row:  board.Row{GameID: "g1", Odds: -300},
		},
		{
			name:          "required game match highlighted",
			goal:          board.BoostGoal{Book: "draftkings", BoostPct: 25, RequiredGameID: "g1"},
			row:           board.Row{GameID: "g1", Odds: -110},
			wantGameMatch: true,
		},
		{
			name: "required game mismatch not highlighted",
			goal: board.BoostGoal{Book: "draftkings", BoostPct: 25, RequiredGameID: "g2"},
			row:  board.Row{GameID: "g1", Odds: -110},
		},
		{
			name:          "book-specific odds below MinLegOdd warns",
			goal:          board.BoostGoal{Book: "draftkings", BoostPct: 25, MinLegOdd: -200},
			row:           board.Row{GameID: "g1", Odds: -150, DK: &board.BookQuote{Book: "draftkings", Odds: -250}},
			wantBelow:     true,
			wantFloorText: "Below -200",
		},
		{
			name: "book-specific odds meeting MinLegOdd passes",
			goal: board.BoostGoal{Book: "draftkings", BoostPct: 25, MinLegOdd: -200},
			row:  board.Row{GameID: "g1", Odds: -250, DK: &board.BookQuote{Book: "draftkings", Odds: -180}},
		},
		{
			name: "plus-money odds meet negative MinLegOdd",
			goal: board.BoostGoal{Book: "fanduel", BoostPct: 30, MinLegOdd: -200},
			row:  board.Row{GameID: "g1", Odds: 120, FD: &board.BookQuote{Book: "fanduel", Odds: 120}},
		},
		{
			name:          "missing quote falls back to row odds",
			goal:          board.BoostGoal{Book: "fanduel", BoostPct: 30, MinLegOdd: -150},
			row:           board.Row{GameID: "g1", Odds: -220},
			wantBelow:     true,
			wantFloorText: "Below -150",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var view SignalRowView
			applySignalBoostCues(&view, tc.goal, tc.row)
			assert.Equal(t, tc.wantBelow, view.BelowBoostFloor)
			assert.Equal(t, tc.wantFloorText, view.BoostFloorLabel)
			assert.Equal(t, tc.wantGameMatch, view.BoostGameMatch)
		})
	}
}

func TestSignalRowSlipFit(t *testing.T) {
	t.Parallel()

	favLine := -7.5
	totalLine := 44.5
	passLine := 245.5
	recLine := 68.5
	games := map[string]analyzer.Game{
		"g1": {ID: "g1", Home: "BUF", Away: "MIA"},
	}

	cases := []struct {
		name      string
		row       board.Row
		legs      []analyzer.Leg
		wantKind  string
		wantLabel string
	}{
		{
			name: "picked row skips slip fit",
			row:  board.Row{GameID: "g1", Picked: 42, ComboWarning: "nope"},
			legs: []analyzer.Leg{{ID: 1, GameID: "g1", Market: "TOTAL", Side: "UNDER", Line: &totalLine}},
		},
		{
			name:      "existing combo warning reports conflict",
			row:       board.Row{GameID: "g1", ComboWarning: "Same-game conflict"},
			wantKind:  "conflict",
			wantLabel: "Conflicts",
		},
		{
			name: "favorite spread vs game under reports conflict",
			row:  board.Row{GameID: "g1", Market: "TOTAL", Side: "UNDER", Line: &totalLine},
			legs: []analyzer.Leg{
				{ID: 1, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &favLine},
			},
			wantKind:  "conflict",
			wantLabel: "Conflicts",
		},
		{
			name: "same-team pass and receiving over reports stack",
			row: board.Row{
				GameID: "g1", Market: "REC_YDS", Team: "BUF", PlayerName: "Khalil Shakir",
				Side: "OVER", Line: &recLine,
			},
			legs: []analyzer.Leg{
				{
					ID: 1, GameID: "g1", Market: "PASS_YDS", Team: "BUF", PlayerName: "Josh Allen",
					Side: "OVER", Line: &passLine,
				},
			},
			wantKind:  "stack",
			wantLabel: "Stacks",
		},
		{
			name: "different game has no cue",
			row:  board.Row{GameID: "g2", Market: "TOTAL", Side: "UNDER", Line: &totalLine},
			legs: []analyzer.Leg{
				{ID: 1, GameID: "g1", Market: "SPREAD", Team: "BUF", Side: "TEAM", Line: &favLine},
			},
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			kind, label, _ := signalRowSlipFit(tc.row, tc.legs, games)
			assert.Equal(t, tc.wantKind, kind)
			assert.Equal(t, tc.wantLabel, label)
		})
	}
}

func TestSignalRowForLeg(t *testing.T) {
	t.Parallel()

	line := 40.5
	otherLine := 41.5
	rows := []board.Row{
		{GameID: "g1", Market: "TOTAL", Side: "UNDER", Line: &line, IsAlt: false},
		{GameID: "g1", Market: "TOTAL", Side: "UNDER", Line: &otherLine, IsAlt: true},
	}

	got, ok := signalRowForLeg(rows, db.Leg{
		GameID:     new("g1"),
		MarketType: "TOTAL",
		Side:       new("UNDER"),
		Line:       &line,
		IsAlt:      false,
	})
	require.True(t, ok)
	assert.InDelta(t, 40.5, *got.Line, 1e-9)

	alt, ok := signalRowForLeg(rows, db.Leg{
		GameID:     new("g1"),
		MarketType: "TOTAL",
		Side:       new("UNDER"),
		Line:       &otherLine,
		IsAlt:      true,
	})
	require.True(t, ok)
	assert.True(t, alt.IsAlt)

	_, ok = signalRowForLeg(rows, db.Leg{
		GameID:     new("g1"),
		MarketType: "TOTAL",
		Side:       new("UNDER"),
		Line:       &otherLine,
		IsAlt:      false,
	})
	assert.False(t, ok)
}

func TestSignalsTabsHideZeroCountsAndShowStoryCategories(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name       string
		state      signalsState
		list       board.SignalList
		wantLabels []string
		wantValues []string
	}{
		{
			name:  "promising with categories and zero EV hides EV",
			state: signalsState{Signal: board.SignalStats},
			list: board.SignalList{
				Counts: map[board.SignalFilter]int{
					board.SignalStats: 3,
					board.SignalEV:    0,
				},
				StoryCounts: map[signals.StoryKind]int{
					signals.StoryBounceBack: 1,
					signals.StoryDueVolume:  2,
				},
			},
			wantLabels: []string{"All", "Bounce-back", "Due for volume"},
			wantValues: []string{"promising", "story:bounce_back", "story:due_volume"},
		},
		{
			name:  "promising with categories and non-zero EV appends EV",
			state: signalsState{Signal: board.SignalStats, Story: signals.StoryBounceBack},
			list: board.SignalList{
				Counts: map[board.SignalFilter]int{
					board.SignalStats: 3,
					board.SignalEV:    2,
				},
				StoryCounts: map[signals.StoryKind]int{
					signals.StoryBounceBack: 1,
					signals.StoryDueVolume:  2,
				},
			},
			wantLabels: []string{"All", "Bounce-back", "Due for volume", "+EV"},
			wantValues: []string{"promising", "story:bounce_back", "story:due_volume", "ev"},
		},
		{
			name:  "zero promising and non-zero EV shows only EV",
			state: signalsState{Signal: board.SignalEV},
			list: board.SignalList{
				Counts: map[board.SignalFilter]int{
					board.SignalStats: 0,
					board.SignalEV:    2,
				},
			},
			wantLabels: []string{"+EV"},
			wantValues: []string{"ev"},
		},
		{
			name:  "all zero returns no tabs",
			state: signalsState{Signal: board.SignalStats},
			list: board.SignalList{
				Counts: map[board.SignalFilter]int{
					board.SignalStats: 0,
					board.SignalEV:    0,
				},
			},
			wantLabels: []string{},
			wantValues: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			tabs := signalsTabs(tc.state, 42, tc.list)
			gotLabels := make([]string, len(tabs))
			gotValues := make([]string, len(tabs))
			for i, tab := range tabs {
				gotLabels[i] = tab.Label
				gotValues[i] = tab.Value
			}
			assert.Equal(t, tc.wantLabels, gotLabels)
			assert.Equal(t, tc.wantValues, gotValues)
		})
	}
}

func TestPickBoardSignalChipsHideZerosAndIncludeStoryCategories(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name        string
		counts      map[board.SignalFilter]int
		storyCounts map[signals.StoryKind]int
		wantValues  []string
	}{
		{
			name: "promising with stories and zero EV",
			counts: map[board.SignalFilter]int{
				board.SignalStats: 3,
				board.SignalEV:    0,
			},
			storyCounts: map[signals.StoryKind]int{
				signals.StoryBounceBack: 1,
				signals.StoryDueVolume:  2,
			},
			wantValues: []string{"promising", "story:bounce_back", "story:due_volume"},
		},
		{
			name: "promising with stories and non-zero EV",
			counts: map[board.SignalFilter]int{
				board.SignalStats: 2,
				board.SignalEV:    1,
			},
			storyCounts: map[signals.StoryKind]int{
				signals.StoryRedZone: 2,
			},
			wantValues: []string{"promising", "story:red_zone", "ev"},
		},
		{
			name: "all zero hides strip",
			counts: map[board.SignalFilter]int{
				board.SignalStats: 0,
				board.SignalEV:    0,
			},
			wantValues: []string{},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			chips := signalChips(42, tc.counts, tc.storyCounts, pickState{})
			gotValues := make([]string, len(chips))
			for i, chip := range chips {
				gotValues[i] = chip.Value
			}
			assert.Equal(t, tc.wantValues, gotValues)
		})
	}
}

func TestSignalsWindowChipsPruneEmptyWindows(t *testing.T) {
	t.Parallel()

	single := signalsWindowChips(signalsState{Signal: board.SignalStats}, 42, board.SignalList{
		Windows: map[board.Window]int{board.WindowSundayNight: 4},
	})
	assert.Empty(t, single, "single populated window hides redundant window filter")

	multi := signalsWindowChips(signalsState{Signal: board.SignalStats}, 42, board.SignalList{
		Windows: map[board.Window]int{
			board.WindowSundayEarly: 3,
			board.WindowSundayLate:  2,
		},
	})
	got := make([]string, len(multi))
	for i, chip := range multi {
		got[i] = chip.Value
	}
	assert.Equal(t, []string{"", string(board.WindowSundayEarly), string(board.WindowSundayLate)}, got)
}

func TestSignalNoteSeparatesSlipFullBadge(t *testing.T) {
	t.Parallel()

	note := signalNoteView(board.SignalStats, "/slips/42/pick/signals", true)
	assert.True(t, note.SlipFull)
	assert.NotContains(t, note.Caveat, "Your slip is full", "slip full renders as separate badge, not truncated prose")
}
