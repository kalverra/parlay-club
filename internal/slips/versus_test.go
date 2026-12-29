package slips_test

import (
	"errors"
	"math"
	"testing"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

func TestVersusPresetsAndSummaries(t *testing.T) {
	t.Parallel()

	presets := slips.VersusPresets()
	if len(presets) != 4 {
		t.Fatalf("expected 4 presets, got %d", len(presets))
	}
	for _, p := range presets {
		if err := p.Rules.Validate(); err != nil {
			t.Fatalf("preset %q invalid: %v", p.ID, err)
		}
		if slips.VersusRuleSummary(p.Rules) == "" {
			t.Fatalf("preset %q empty summary", p.ID)
		}
	}
	if got := slips.VersusRuleSummary(
		db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(40), MaxPct: new(60)},
	); got != "40–60% per leg" {
		t.Fatalf("got %q, want 40–60%% per leg", got)
	}
	if got := slips.VersusRuleSummary(
		db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(55)},
	); got != "≤55% per leg" {
		t.Fatalf("got %q, want ≤55%% per leg", got)
	}
	if got := slips.VersusRuleSummary(
		db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(5), MaxPct: new(20)},
	); got != "5–20% ticket" {
		t.Fatalf("got %q, want 5–20%% ticket", got)
	}
}

func TestResolvePickHitPct(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 11, 8, 17, 0, 0, 0, time.UTC)
	gameID := "2026-w10-buf-kc"
	odds := []db.Odds{
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "BUF", Side: "TEAM", Price: -160, FetchedAt: now},
		{GameID: gameID, Book: "pinnacle", MarketType: "ML", Team: "KC", Side: "TEAM", Price: 140, FetchedAt: now},
	}
	fairProb, _, _, ok := parlay.DevigTwoWayPower(-160, 140)
	if !ok {
		t.Fatal("expected valid two-way devig")
	}
	tests := []struct {
		name     string
		leg      db.Leg
		resolver *analyzer.FairProbResolver
		want     int
		found    bool
	}{
		{
			name: "nil resolver uses implied",
			leg:  db.Leg{MarketType: "SPREAD", Odds: -110},
			want: 52, found: true,
		},
		{
			name:     "empty resolver uses implied",
			leg:      db.Leg{MarketType: "SPREAD", Odds: -110},
			resolver: analyzer.NewFairProbResolver(nil),
			want:     52, found: true,
		},
		{
			name: "sharp benchmark wins over implied",
			leg: db.Leg{
				GameID: new(gameID), MarketType: "ML", Team: new("BUF"),
				Side: new("TEAM"), Odds: -140,
			},
			resolver: analyzer.NewFairProbResolver(odds),
			want:     int(math.Round(fairProb * 100)), found: true,
		},
		{
			name: "unpriced OTHER has no chance",
			leg:  db.Leg{MarketType: "OTHER", Odds: 0},
			want: 0, found: false,
		},
		{
			name: "priced OTHER uses its price",
			leg:  db.Leg{MarketType: "OTHER", Odds: -110},
			want: 52, found: true,
		},
		{
			name: "unpriced priced market has no chance",
			leg:  db.Leg{MarketType: "SPREAD", Odds: 0},
			want: 0, found: false,
		},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			pct, found := slips.ResolvePickHitPct(tc.leg, tc.resolver)
			if found != tc.found {
				t.Fatalf("found = %v, want %v", found, tc.found)
			}
			if pct != tc.want {
				t.Fatalf("pct = %d, want %d", pct, tc.want)
			}
		})
	}
}

func TestValidateVersusLegsPerLeg(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		Mode:          db.SlipModeVersus,
		LegsPerMember: 2,
		Rules: db.VersusRules{
			ChanceRule: db.ChanceRulePerLeg,
			MinPct:     new(40),
			MaxPct:     new(60),
		},
	}

	// -110 implies ~52.4% -> 52% (in range).
	pcts, err := slips.ValidateVersusLegs(slip, nil, []db.Leg{{MarketType: "SPREAD", Odds: -110}}, nil)
	if err != nil {
		t.Fatalf("unexpected error for -110: %v", err)
	}
	if len(pcts) != 1 || pcts[0] == nil || *pcts[0] != 52 {
		t.Fatalf("got pcts %+v, want [52]", pcts)
	}

	// -300 implies 75% (too chalky).
	if _, err := slips.ValidateVersusLegs(
		slip,
		nil,
		[]db.Leg{{MarketType: "MONEYLINE", Odds: -300}},
		nil,
	); !errors.Is(
		err,
		slips.ErrChanceOutOfRange,
	) {
		t.Fatalf("got err %v, want ErrChanceOutOfRange", err)
	}

	// +400 implies 20% (too long).
	if _, err := slips.ValidateVersusLegs(
		slip,
		nil,
		[]db.Leg{{MarketType: "MONEYLINE", Odds: 400}},
		nil,
	); !errors.Is(
		err,
		slips.ErrChanceOutOfRange,
	) {
		t.Fatalf("got err %v, want ErrChanceOutOfRange", err)
	}

	// Unpriced OTHER market must be rejected when a rule is active.
	if _, err := slips.ValidateVersusLegs(
		slip,
		nil,
		[]db.Leg{{MarketType: "OTHER", Odds: 0}},
		nil,
	); !errors.Is(
		err,
		slips.ErrVersusPricedPickRequired,
	) {
		t.Fatalf("got err %v, want ErrVersusPricedPickRequired", err)
	}
}

func TestValidateVersusLegsTicketAndDrift(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		Mode:          db.SlipModeVersus,
		LegsPerMember: 2,
		Rules: db.VersusRules{
			ChanceRule: db.ChanceRuleTicket,
			MinPct:     new(5),
			MaxPct:     new(20),
		},
	}

	// First leg can be anything under ticket rule.
	pcts, err := slips.ValidateVersusLegs(slip, nil, []db.Leg{{MarketType: "SPREAD", Odds: -200}}, nil)
	if err != nil {
		t.Fatalf("leg 1 should pass ticket rule: %v", err)
	}
	if len(pcts) != 1 || pcts[0] == nil || *pcts[0] != 67 {
		t.Fatalf("got leg 1 pct %+v, want 67", pcts)
	}

	// Stored PickHitPct on existing leg (40%) is honored even if odds drifted to -400 (80%).
	existing := []db.Leg{{ID: 1, MarketType: "SPREAD", Odds: -400, PickHitPct: new(40)}}
	// Second leg at +150 implies 40%. Combined = 0.40 * 0.40 = 16% (in 5..20%).
	if _, err := slips.ValidateVersusLegs(
		slip,
		existing,
		[]db.Leg{{MarketType: "MONEYLINE", Odds: 150}},
		nil,
	); err != nil {
		t.Fatalf("expected stored pick_hit_pct to keep ticket valid: %v", err)
	}

	// Second leg at -400 implies 80%. Combined = 0.40 * 0.80 = 32% (above 20%).
	if _, err := slips.ValidateVersusLegs(
		slip,
		existing,
		[]db.Leg{{MarketType: "MONEYLINE", Odds: -400}},
		nil,
	); !errors.Is(
		err,
		slips.ErrTicketChanceOutOfRange,
	) {
		t.Fatalf("got err %v, want ErrTicketChanceOutOfRange", err)
	}

	// FairProbResolver is empty (no benchmarks) -> falls back to implied prob.
	resolver := analyzer.NewFairProbResolver(nil)
	if _, err := slips.ValidateVersusLegs(
		slip,
		existing,
		[]db.Leg{{MarketType: "MONEYLINE", Odds: 150}},
		resolver,
	); err != nil {
		t.Fatalf("expected empty FairProbResolver fallback to succeed: %v", err)
	}
}

func TestValidateVersusLegsOpenAllowsOther(t *testing.T) {
	t.Parallel()

	slip := db.Slip{
		Mode:          db.SlipModeVersus,
		LegsPerMember: 2,
		Rules:         db.VersusRules{ChanceRule: db.ChanceRuleNone},
	}
	pcts, err := slips.ValidateVersusLegs(slip, nil, []db.Leg{{MarketType: "OTHER", Odds: 0}}, nil)
	if err != nil {
		t.Fatalf("open Versus slip should allow unpriced OTHER: %v", err)
	}
	if len(pcts) != 1 || pcts[0] != nil {
		t.Fatalf("got %+v, want [nil]", pcts)
	}
}

func TestRevealAndPicksVisibility(t *testing.T) {
	t.Parallel()

	kickoff := time.Date(2026, time.September, 13, 17, 0, 0, 0, time.UTC)
	games := []db.Game{
		{ID: "g1", Kickoff: kickoff, Status: db.GameScheduled},
		{ID: "g2", Kickoff: kickoff.Add(3 * time.Hour), Status: db.GameScheduled},
	}
	slip := db.Slip{
		Mode:       db.SlipModeVersus,
		SlateScope: db.SlateScopeFullWeek,
		Status:     db.SlipOpen,
	}
	legs := []db.Leg{
		{ID: 1, UserID: 10, Selection: "Bills -3"},
		{ID: 2, UserID: 20, Selection: "Chiefs ML"},
	}

	gotReveal, ok := slips.RevealTime(slip, games)
	if !ok || !gotReveal.Equal(kickoff) {
		t.Fatalf("RevealTime = (%v, %v), want (%v, true)", gotReveal, ok, kickoff)
	}

	store := &countingViewStore{
		legsBySlip:  map[int64][]db.Leg{slip.ID: legs},
		gamesByWeek: map[int64][]db.Game{slip.WeekID: games},
	}

	// Before kickoff: unrevealed.
	before := kickoff.Add(-time.Minute)
	if slips.IsVersusRevealed(slip, games, before) {
		t.Fatal("expected unrevealed before kickoff")
	}
	own, err := slips.LoadPicks(t.Context(), store, slip, 10, before, slips.GamesForReveal)
	if err != nil {
		t.Fatalf("LoadPicks own: %v", err)
	}
	if len(own.Visible) != 1 || own.Visible[0].UserID != 10 {
		t.Fatalf("viewer 10 saw %+v, want only own leg", own.Visible)
	}
	public, err := slips.LoadPicks(t.Context(), store, slip, 0, before, slips.GamesForReveal)
	if err != nil {
		t.Fatalf("LoadPicks public: %v", err)
	}
	if len(public.Visible) != 0 {
		t.Fatalf("public viewer saw %+v, want empty", public.Visible)
	}

	// At kickoff: revealed.
	if !slips.IsVersusRevealed(slip, games, kickoff) {
		t.Fatal("expected revealed at kickoff")
	}
	all, err := slips.LoadPicks(t.Context(), store, slip, 10, kickoff, slips.GamesForReveal)
	if err != nil {
		t.Fatalf("LoadPicks revealed: %v", err)
	}
	if len(all.Visible) != 2 {
		t.Fatalf("revealed viewer saw %d legs, want 2", len(all.Visible))
	}

	// Co-Op is always revealed.
	coop := db.Slip{Mode: db.SlipModeCoOp, SlateScope: db.SlateScopeFullWeek, Status: db.SlipOpen}
	if !slips.IsVersusRevealed(coop, games, before) {
		t.Fatal("expected Co-Op slip always revealed")
	}
}

func versusTestSlip() db.Slip {
	return db.Slip{
		Mode:          db.SlipModeVersus,
		LegsPerMember: 2,
		Rules:         db.VersusRules{ChanceRule: db.ChanceRuleNone},
	}
}

func TestRankVersusSingleCasher(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}
	legs := []db.Leg{
		{UserID: 1, Odds: 100, Result: parlay.Won},
		{UserID: 1, Odds: 100, Result: parlay.Won},
		{UserID: 2, Odds: -110, Result: parlay.Won},
		{UserID: 2, Odds: -110, Result: parlay.Lost},
	}
	got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben}, legs, nil)
	if !got.AllSettled || got.HouseWon {
		t.Fatalf("unexpected flags: AllSettled=%v HouseWon=%v", got.AllSettled, got.HouseWon)
	}
	if len(got.Rows) != 3 {
		t.Fatalf("expected 3 rows, got %d", len(got.Rows))
	}
	if got.Rows[0].Name != "Alice" || got.Rows[0].Rank != 1 {
		t.Fatalf("row 0 = %+v, want Alice #1", got.Rows[0])
	}
	if !got.Rows[1].IsHouse || got.Rows[1].Rank != 2 {
		t.Fatalf("row 1 = %+v, want The House #2", got.Rows[1])
	}
	if got.Rows[2].Name != "Ben" || got.Rows[2].Rank != 3 {
		t.Fatalf("row 2 = %+v, want Ben #3", got.Rows[2])
	}
}

func TestRankVersusTwoCashersLongerOddsFirst(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}
	legs := []db.Leg{
		{UserID: 1, Odds: 100, Result: parlay.Won}, // 2.0 * 2.0 = 4.0
		{UserID: 1, Odds: 100, Result: parlay.Won},
		{UserID: 2, Odds: 150, Result: parlay.Won}, // 2.5 * 2.0 = 5.0
		{UserID: 2, Odds: 100, Result: parlay.Won},
	}
	got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben}, legs, nil)
	if got.Rows[0].Name != "Ben" || got.Rows[0].Rank != 1 {
		t.Fatalf("row 0 = %+v, want Ben #1", got.Rows[0])
	}
	if got.Rows[1].Name != "Alice" || got.Rows[1].Rank != 2 {
		t.Fatalf("row 1 = %+v, want Alice #2", got.Rows[1])
	}
	if !got.Rows[2].IsHouse || got.Rows[2].Rank != 3 {
		t.Fatalf("row 2 = %+v, want The House #3", got.Rows[2])
	}
}

func TestRankVersusHouseWinsAndBustedTies(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}
	cara := db.SlipMember{User: db.User{ID: 3, Name: "Cara"}}
	dan := db.SlipMember{User: db.User{ID: 4, Name: "Dan"}}
	eve := db.SlipMember{User: db.User{ID: 5, Name: "Eve"}}
	legs := []db.Leg{
		// Alice: 1 hit at +100 (2.0), 1 lost
		{UserID: 1, Odds: 100, Result: parlay.Won},
		{UserID: 1, Odds: -110, Result: parlay.Lost},
		// Ben: 1 hit at +200 (3.0), 1 lost -> beats Alice on hit odds
		{UserID: 2, Odds: 200, Result: parlay.Won},
		{UserID: 2, Odds: -110, Result: parlay.Lost},
		// Cara: 1 hit at +200 (3.0), 1 lost -> exact tie with Ben
		{UserID: 3, Odds: 200, Result: parlay.Won},
		{UserID: 3, Odds: -110, Result: parlay.Lost},
		// Dan: 0 hits -> skips rank 3, lands at 4
		{UserID: 4, Odds: -110, Result: parlay.Lost},
		{UserID: 4, Odds: -110, Result: parlay.Lost},
		// Eve: only 1 leg -> DNS
		{UserID: 5, Odds: -110, Result: parlay.Won},
	}
	got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben, cara, dan, eve}, legs, nil)
	if !got.AllSettled || !got.HouseWon {
		t.Fatalf("unexpected flags: AllSettled=%v HouseWon=%v", got.AllSettled, got.HouseWon)
	}
	if len(got.DNS) != 1 || got.DNS[0].User.ID != 5 {
		t.Fatalf("DNS = %+v, want [Eve]", got.DNS)
	}
	want := []struct {
		name string
		rank int
	}{
		{"The House", 1},
		{"Ben", 2},
		{"Cara", 2},
		{"Alice", 4},
		{"Dan", 5},
	}
	if len(got.Rows) != len(want) {
		t.Fatalf("got %d rows, want %d", len(got.Rows), len(want))
	}
	for i, w := range want {
		if got.Rows[i].Name != w.name || got.Rows[i].Rank != w.rank {
			t.Fatalf("row %d = (%q, #%d), want (%q, #%d)", i, got.Rows[i].Name, got.Rows[i].Rank, w.name, w.rank)
		}
	}
}

func TestRankVersusLiveAliveAboveHouse(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}
	cara := db.SlipMember{User: db.User{ID: 3, Name: "Cara"}}
	legs := []db.Leg{
		{UserID: 1, Odds: -110, Result: parlay.Won},
		{UserID: 1, Odds: -110, Result: parlay.Pending},
		{UserID: 2, Odds: -110, Result: parlay.Pending},
		{UserID: 2, Odds: -110, Result: parlay.Pending},
		{UserID: 3, Odds: -110, Result: parlay.Lost},
		{UserID: 3, Odds: -110, Result: parlay.Pending},
	}
	live := map[int64]float64{1: 0.42, 2: 0.65}
	got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben, cara}, legs, live)
	if got.AllSettled {
		t.Fatal("expected AllSettled=false during live play")
	}
	if got.Rows[0].Name != "Ben" || got.Rows[0].Status != slips.VersusStatusAlive || got.Rows[0].Rank != 0 {
		t.Fatalf("row 0 = %+v, want Ben Alive unranked", got.Rows[0])
	}
	if got.Rows[1].Name != "Alice" || got.Rows[1].Status != slips.VersusStatusAlive || got.Rows[1].Rank != 0 {
		t.Fatalf("row 1 = %+v, want Alice Alive unranked", got.Rows[1])
	}
	if !got.Rows[2].IsHouse {
		t.Fatalf("row 2 = %+v, want The House", got.Rows[2])
	}
	if got.Rows[3].Name != "Cara" || got.Rows[3].Status != slips.VersusStatusLost {
		t.Fatalf("row 3 = %+v, want Cara Lost", got.Rows[3])
	}
}

func TestRankVersusPushAndAllPush(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}

	t.Run("push ranks directly below The House", func(t *testing.T) {
		t.Parallel()

		legs := []db.Leg{
			{UserID: 1, Odds: -110, Result: parlay.Push},
			{UserID: 1, Odds: -110, Result: parlay.Void},
			{UserID: 2, Odds: -110, Result: parlay.Won},
			{UserID: 2, Odds: -110, Result: parlay.Lost},
		}
		got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben}, legs, nil)
		if !got.AllSettled || !got.HouseWon {
			t.Fatalf("unexpected flags: AllSettled=%v HouseWon=%v", got.AllSettled, got.HouseWon)
		}
		if !got.Rows[0].IsHouse || got.Rows[0].Rank != 1 {
			t.Fatalf("row 0 = %+v, want The House #1", got.Rows[0])
		}
		if got.Rows[1].Name != "Alice" || got.Rows[1].Status != slips.VersusStatusPush || got.Rows[1].Rank != 2 {
			t.Fatalf("row 1 = %+v, want Alice push #2", got.Rows[1])
		}
		if got.Rows[2].Name != "Ben" || got.Rows[2].Status != slips.VersusStatusLost || got.Rows[2].Rank != 3 {
			t.Fatalf("row 2 = %+v, want Ben lost #3", got.Rows[2])
		}
	})

	t.Run("all push leaves HouseWon false", func(t *testing.T) {
		t.Parallel()

		legs := []db.Leg{
			{UserID: 1, Odds: -110, Result: parlay.Push},
			{UserID: 1, Odds: -110, Result: parlay.Void},
		}
		got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice}, legs, nil)
		if !got.AllSettled || got.HouseWon {
			t.Fatalf("unexpected flags: AllSettled=%v HouseWon=%v", got.AllSettled, got.HouseWon)
		}
	})
}

func TestRankVersusAllBustedWithPendingLegsNotSettled(t *testing.T) {
	t.Parallel()

	alice := db.SlipMember{User: db.User{ID: 1, Name: "Alice"}}
	ben := db.SlipMember{User: db.User{ID: 2, Name: "Ben"}}

	tests := []struct {
		name           string
		remainingState parlay.Result
	}{
		{name: "pending leg", remainingState: parlay.Pending},
		{name: "needs grading leg", remainingState: parlay.NeedsGrading},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			legs := []db.Leg{
				{UserID: 1, Odds: -110, Result: parlay.Lost},
				{UserID: 1, Odds: 120, Result: tc.remainingState},
				{UserID: 2, Odds: -110, Result: parlay.Lost},
				{UserID: 2, Odds: -110, Result: parlay.Won},
			}
			got := slips.RankVersus(versusTestSlip(), []db.SlipMember{alice, ben}, legs, nil)
			if got.AllSettled {
				t.Fatal("expected AllSettled=false while an entered player still has undecided legs")
			}
			if got.HouseWon {
				t.Fatal("expected HouseWon=false while AllSettled is false")
			}
			if !got.Rows[0].IsHouse || got.Rows[0].Rank != 1 {
				t.Fatalf("row 0 = %+v, want The House #1", got.Rows[0])
			}
			if got.Rows[1].Name != "Ben" || got.Rows[1].Status != slips.VersusStatusLost {
				t.Fatalf("row 1 = %+v, want Ben Lost", got.Rows[1])
			}
			if got.Rows[2].Name != "Alice" || got.Rows[2].Status != slips.VersusStatusLost {
				t.Fatalf("row 2 = %+v, want Alice Lost", got.Rows[2])
			}
		})
	}
}
