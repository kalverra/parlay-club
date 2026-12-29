package board_test

import (
	"math"
	"strings"
	"testing"

	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/parlay"
)

func almostEqual(a, b float64) bool {
	return math.Abs(a-b) <= 1e-9
}

func TestBoostGoalHelpers(t *testing.T) {
	t.Parallel()

	var empty board.BoostGoal
	if empty.Active() {
		t.Fatal("empty goal should be inactive")
	}
	if empty.NormalizedBook() != "" || empty.BookLabel() != "" || empty.BookShortLabel() != "" {
		t.Fatalf("empty goal book helpers should be empty, got %q %q %q",
			empty.NormalizedBook(), empty.BookLabel(), empty.BookShortLabel())
	}

	unknown := board.BoostGoal{Book: "betmgm"}
	if unknown.Active() {
		t.Fatal("unsupported book should be inactive")
	}

	dk := board.BoostGoal{Book: " DraftKings ", Type: board.BoostType("SGP_PLUS")}
	if !dk.Active() ||
		dk.NormalizedBook() != "draftkings" ||
		dk.BookLabel() != "DraftKings" ||
		dk.BookShortLabel() != "DK" {
		t.Fatalf("unexpected DK helpers: active=%v norm=%q label=%q short=%q",
			dk.Active(), dk.NormalizedBook(), dk.BookLabel(), dk.BookShortLabel())
	}
	if dk.NormalizedType() != board.BoostSGPPlus || dk.NormalizedType().Label() != "SGP+" {
		t.Fatalf("unexpected type: %q %q", dk.NormalizedType(), dk.NormalizedType().Label())
	}

	fd := board.BoostGoal{Book: "fanduel", Type: board.BoostSGP}
	if !fd.Active() || fd.NormalizedBook() != "fanduel" || fd.BookLabel() != "FanDuel" || fd.BookShortLabel() != "FD" {
		t.Fatalf("unexpected FD helpers: active=%v norm=%q label=%q short=%q",
			fd.Active(), fd.NormalizedBook(), fd.BookLabel(), fd.BookShortLabel())
	}
	if fd.NormalizedType().Label() != "SGP" {
		t.Fatalf("unexpected type label: %q", fd.NormalizedType().Label())
	}

	if board.ParseBoostType("") != board.BoostAny || board.ParseBoostType("weird") != board.BoostAny {
		t.Fatal("expected empty/unknown boost type to default to BoostAny")
	}
	if board.BoostAny.Label() != "Any" {
		t.Fatalf("expected Any label, got %q", board.BoostAny.Label())
	}
}

func TestEvaluateBoostGoalInactive(t *testing.T) {
	t.Parallel()

	status := board.EvaluateBoostGoal(board.BoostGoal{BoostPct: 25, MinLegs: 3}, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
	})
	if status.Active || status.Eligible || len(status.Rules) != 0 {
		t.Fatalf("expected empty inactive status, got %+v", status)
	}
}

func TestEvaluateBoostGoalAnyAndPayout(t *testing.T) {
	t.Parallel()

	goal := board.BoostGoal{
		Book:           "draftkings",
		BoostPct:       25,
		Type:           board.BoostAny,
		MinLegs:        3,
		MinCombinedOdd: 300,
	}
	legs := []board.BoostLeg{
		{GameID: "g1", Label: "BUF ML", Odds: -110, DKOdds: 100, FDOdds: -200},
		{GameID: "g2", Label: "KC -3", Odds: -110, DKOdds: 100, FDOdds: -200},
		{GameID: "g3", Label: "SF Over 44.5", Odds: -110, DKOdds: 100, FDOdds: -200},
	}

	status := board.EvaluateBoostGoal(goal, legs)
	if !status.Active || !status.Eligible {
		t.Fatalf("expected eligible status, got %+v", status)
	}
	if status.HasSGP || status.SGPNote != "" {
		t.Fatalf("expected no SGP note for 3 distinct games, got HasSGP=%v note=%q", status.HasSGP, status.SGPNote)
	}
	if status.CombinedAmerican != 700 || !almostEqual(status.CombinedDecimal, 8.0) {
		t.Fatalf("expected +700 (8.0), got +%d (%.4f)", status.CombinedAmerican, status.CombinedDecimal)
	}
	var combinedLabel string
	for _, rule := range status.Rules {
		if rule.Key == "combined_odds" {
			combinedLabel = rule.Label
		}
	}
	if !strings.Contains(combinedLabel, "+700 (13% implied) / +300 min") {
		t.Fatalf("expected combined boost chip to pair its actual price with the implied chance, got %q", combinedLabel)
	}
	// $10 stake at 8.0 straight = $80 return ($70 profit); +25% boost = $97.50 return ($87.50 profit).
	if !almostEqual(status.Stake, parlay.DefaultPreviewStake) {
		t.Fatalf("expected default stake %.2f, got %.2f", parlay.DefaultPreviewStake, status.Stake)
	}
	if !almostEqual(status.StraightReturn, 80.0) || !almostEqual(status.StraightProfit, 70.0) {
		t.Fatalf("unexpected straight payout: return=%.2f profit=%.2f", status.StraightReturn, status.StraightProfit)
	}
	if !almostEqual(status.BoostedReturn, 97.50) || !almostEqual(status.BoostedProfit, 87.50) {
		t.Fatalf("unexpected boosted payout: return=%.2f profit=%.2f", status.BoostedReturn, status.BoostedProfit)
	}

	// Same legs evaluated against FanDuel quotes fail the +300 combined odds floor.
	goal.Book = "fanduel"
	fdStatus := board.EvaluateBoostGoal(goal, legs)
	if fdStatus.Eligible || fdStatus.CombinedPassed {
		t.Fatalf("expected FanDuel quotes to fail combined odds minimum, got %+v", fdStatus)
	}
}

func TestEvaluateBoostGoalSGP(t *testing.T) {
	t.Parallel()

	goal := board.BoostGoal{
		Book:     "fanduel",
		BoostPct: 50,
		Type:     board.BoostSGP,
		MinLegs:  2,
	}

	// 1 leg fails SGP shape and min legs.
	oneLeg := board.EvaluateBoostGoal(goal, []board.BoostLeg{{GameID: "g1", Odds: -110}})
	if oneLeg.Eligible || oneLeg.TypePassed || oneLeg.LegsPassed || oneLeg.HasSGP {
		t.Fatalf("1 leg should fail SGP, got %+v", oneLeg)
	}

	// 2 legs in 1 game pass SGP and emit haircut heads-up.
	twoSame := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
	})
	if !twoSame.Eligible || !twoSame.TypePassed || !twoSame.HasSGP || twoSame.SGPNote == "" {
		t.Fatalf("2 same-game legs should pass SGP with note, got %+v", twoSame)
	}

	// 2 legs in different games fail SGP.
	twoDiff := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g2", Odds: -110},
	})
	if twoDiff.Eligible || twoDiff.TypePassed || twoDiff.HasSGP {
		t.Fatalf("2 different-game legs should fail SGP, got %+v", twoDiff)
	}

	// 2 legs without GameIDs fail SGP.
	twoBlank := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "", Odds: -110},
		{GameID: "", Odds: -110},
	})
	if twoBlank.Eligible || twoBlank.TypePassed || twoBlank.HasSGP {
		t.Fatalf("blank game IDs should fail SGP, got %+v", twoBlank)
	}
}

func TestEvaluateBoostGoalSGPPlus(t *testing.T) {
	t.Parallel()

	goal := board.BoostGoal{
		Book:     "draftkings",
		BoostPct: 25,
		Type:     board.BoostSGPPlus,
		MinLegs:  3,
	}

	// 2 legs in 1 game fails SGP+.
	twoSame := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
	})
	if twoSame.Eligible || twoSame.TypePassed || twoSame.LegsPassed {
		t.Fatalf("2 same-game legs should fail SGP+, got %+v", twoSame)
	}

	// 3 legs in 1 game fails SGP+ (needs another game).
	threeSame := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
	})
	if threeSame.Eligible || threeSame.TypePassed || !threeSame.LegsPassed || !threeSame.HasSGP {
		t.Fatalf("3 same-game legs should fail SGP+, got %+v", threeSame)
	}

	// 3 legs in 3 games fails SGP+ (needs 2+ legs in one game).
	threeDiff := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g2", Odds: -110},
		{GameID: "g3", Odds: -110},
	})
	if threeDiff.Eligible || threeDiff.TypePassed || threeDiff.HasSGP {
		t.Fatalf("3 different-game legs should fail SGP+, got %+v", threeDiff)
	}

	// 2 legs in g1 + 1 leg in g2 passes SGP+.
	valid := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: 120},
		{GameID: "g2", Odds: -110},
	})
	if !valid.Eligible || !valid.TypePassed || !valid.HasSGP || valid.SGPNote == "" {
		t.Fatalf("2+1 SGP+ should pass with SGP note, got %+v", valid)
	}

	// 2 legs in g1 + 1 leg with blank GameID fails SGP+.
	blankThird := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: 120},
		{GameID: "", Odds: -110},
	})
	if blankThird.Eligible || blankThird.TypePassed {
		t.Fatalf("blank third game ID should fail SGP+, got %+v", blankThird)
	}
}

func TestEvaluateBoostGoalPerLegOddsFloor(t *testing.T) {
	t.Parallel()

	goal := board.BoostGoal{
		Book:      "draftkings",
		MinLegOdd: -200,
	}

	// -150 and -200 pass -200 floor; +110 passes -200 floor.
	pass := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Label: "Leg A", Odds: -150},
		{GameID: "g2", Label: "Leg B", Odds: -200},
		{GameID: "g3", Label: "Leg C", Odds: 110},
	})
	if !pass.Eligible || !pass.MinLegOddPassed || len(pass.BelowFloorLegs) != 0 {
		t.Fatalf("expected all legs to pass -200 floor, got %+v", pass)
	}

	// -250 fails -200 floor; book-specific DKOdds overrides fallback Odds.
	fail := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Label: "Safe leg", Odds: -250, DKOdds: -150},
		{GameID: "g2", Label: "Heavy fav", Odds: -250},
		{GameID: "g3", Label: "", Odds: -201},
	})
	if fail.Eligible || fail.MinLegOddPassed {
		t.Fatalf("expected heavy favorites to fail -200 floor, got %+v", fail)
	}
	if len(fail.BelowFloorLegs) != 2 || fail.BelowFloorLegs[0] != "Heavy fav" || fail.BelowFloorLegs[1] != "Leg 3" {
		t.Fatalf("unexpected BelowFloorLegs: %+v", fail.BelowFloorLegs)
	}
}

func TestEvaluateBoostGoalRequiredGame(t *testing.T) {
	t.Parallel()

	// For any/sgp_plus, at least one leg must match RequiredGameID.
	anyGoal := board.BoostGoal{
		Book:           "draftkings",
		Type:           board.BoostSGPPlus,
		RequiredGameID: "g-tnf",
	}
	miss := board.EvaluateBoostGoal(anyGoal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
		{GameID: "g2", Odds: -110},
	})
	if miss.Eligible || miss.GamePassed {
		t.Fatalf("expected missing required game to fail, got %+v", miss)
	}

	hit := board.EvaluateBoostGoal(anyGoal, []board.BoostLeg{
		{GameID: "g-tnf", Odds: -110},
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
	})
	if !hit.Eligible || !hit.GamePassed {
		t.Fatalf("expected required game match to pass, got %+v", hit)
	}

	// For sgp, all legs must be in RequiredGameID.
	sgpGoal := board.BoostGoal{
		Book:           "fanduel",
		Type:           board.BoostSGP,
		RequiredGameID: "g-tnf",
	}
	wrongGame := board.EvaluateBoostGoal(sgpGoal, []board.BoostLeg{
		{GameID: "g1", Odds: -110},
		{GameID: "g1", Odds: -110},
	})
	if wrongGame.Eligible || wrongGame.GamePassed {
		t.Fatalf("SGP in wrong game should fail required game, got %+v", wrongGame)
	}

	rightGame := board.EvaluateBoostGoal(sgpGoal, []board.BoostLeg{
		{GameID: "g-tnf", Odds: -110},
		{GameID: "g-tnf", Odds: -110},
	})
	if !rightGame.Eligible || !rightGame.GamePassed {
		t.Fatalf("SGP in required game should pass, got %+v", rightGame)
	}
}

func TestEvaluateBoostGoalCombinedExactAndEmpty(t *testing.T) {
	t.Parallel()

	goal := board.BoostGoal{
		Book:           "draftkings",
		BoostPct:       30,
		MinCombinedOdd: 300,
	}

	empty := board.EvaluateBoostGoal(goal, nil)
	if empty.Eligible || empty.CombinedPassed || empty.CombinedAmerican != 0 {
		t.Fatalf("empty ticket should not be eligible, got %+v", empty)
	}

	// Two +100 legs combine to exact 4.0 (+300).
	exact := board.EvaluateBoostGoal(goal, []board.BoostLeg{
		{GameID: "g1", Odds: 100},
		{GameID: "g2", Odds: 100},
	})
	if !exact.Eligible || !exact.CombinedPassed || exact.CombinedAmerican != 300 {
		t.Fatalf("exact +300 should pass, got %+v", exact)
	}
	// Custom stake payout check: $20 at +300 (4.0) = $60 straight profit, +30% = $78 profit ($98 return).
	custom := board.EvaluateBoostGoalWithStake(goal, []board.BoostLeg{
		{GameID: "g1", Odds: 100},
		{GameID: "g2", Odds: 100},
	}, 20)
	if !almostEqual(custom.BoostedReturn, 98.0) || !almostEqual(custom.BoostedProfit, 78.0) {
		t.Fatalf("unexpected custom stake boosted payout: return=%.2f profit=%.2f",
			custom.BoostedReturn, custom.BoostedProfit)
	}
}
