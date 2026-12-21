package market_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/kalverra/parlay-club/internal/market"
)

func TestCatalogCompletenessAndInvariants(t *testing.T) {
	t.Parallel()
	all := market.All()
	if len(all) != 28 {
		t.Fatalf("len(All()) = %d, want 28 (27 canonical markets + OTHER)", len(all))
	}

	seenIDs := make(map[string]bool, len(all))
	seenRanks := make(map[int]string, len(all))
	seenAliases := make(map[string]string)

	var playerCount int
	prevRank := -1
	for _, spec := range all {
		if spec.ID == "" {
			t.Fatal("spec with empty ID")
		}
		if seenIDs[spec.ID] {
			t.Fatalf("duplicate market ID %q", spec.ID)
		}
		seenIDs[spec.ID] = true

		if other, dup := seenRanks[spec.DisplayRank]; dup {
			t.Fatalf("duplicate DisplayRank %d shared by %q and %q", spec.DisplayRank, other, spec.ID)
		}
		seenRanks[spec.DisplayRank] = spec.ID

		if spec.DisplayRank < prevRank {
			t.Fatalf("All() not sorted by DisplayRank: %q (%d) after %d", spec.ID, spec.DisplayRank, prevRank)
		}
		prevRank = spec.DisplayRank

		for _, alias := range spec.ParlayAliases {
			key := strings.ToLower(strings.TrimSpace(alias))
			if key == "" {
				t.Fatalf("market %q has empty Parlay alias", spec.ID)
			}
			if other, dup := seenAliases[key]; dup {
				t.Fatalf("alias %q claimed by both %q and %q", key, other, spec.ID)
			}
			seenAliases[key] = spec.ID
			got, ok := market.ResolvePropAlias(key)
			if !ok || got != spec.ID {
				t.Fatalf("ResolvePropAlias(%q) = (%q, %v), want (%q, true)", key, got, ok, spec.ID)
			}
		}

		for _, reqKey := range spec.ParlayRequestKeys {
			got, ok := market.ResolvePropAlias(reqKey)
			if !ok || got != spec.ID {
				t.Fatalf("request key %q for %q does not resolve back to itself: (%q, %v)", reqKey, spec.ID, got, ok)
			}
		}

		if spec.Kind == market.KindPlayerProp {
			playerCount++
			if spec.ShortLabel == "" {
				t.Errorf("player prop %q missing ShortLabel", spec.ID)
			}
			if spec.SectionHeading == "" {
				t.Errorf("player prop %q missing SectionHeading", spec.ID)
			}
			if spec.Category == "" {
				t.Errorf("player prop %q missing Category", spec.ID)
			}
			if spec.ProtectionSide == "" {
				t.Errorf("player prop %q missing ProtectionSide", spec.ID)
			}
			if len(spec.ParlayRequestKeys) == 0 {
				t.Errorf("player prop %q missing ParlayRequestKeys", spec.ID)
			}
			if len(spec.ParlayAliases) == 0 {
				t.Errorf("player prop %q missing ParlayAliases", spec.ID)
			}
			if unit, ok := market.ProgressSegmentUnit(spec.ID, 100); !ok || unit <= 0 {
				t.Errorf("player prop %q ProgressSegmentUnit(_, 100) = (%v, %v), want (>0, true)", spec.ID, unit, ok)
			}
			if spec.ExtractStat == nil {
				t.Errorf("player prop %q missing ExtractStat", spec.ID)
			}
		}
	}

	if playerCount != 23 {
		t.Fatalf("player prop count = %d, want 23", playerCount)
	}
	if ids := market.PlayerPropIDs(); len(ids) != 23 {
		t.Fatalf("len(PlayerPropIDs()) = %d, want 23", len(ids))
	}
}

func TestOddsAPIFallbackAndTargetsExclusion(t *testing.T) {
	t.Parallel()
	want := []string{
		"team_totals",
		"player_pass_yds",
		"player_pass_tds",
		"player_rush_yds",
		"player_rush_attempts",
		"player_rush_reception_yds",
		"player_reception_yds",
		"player_receptions",
		"player_anytime_td",
		"player_kicking_points",
	}
	got := market.OddsAPIFallbackKeys()
	if !slices.Equal(got, want) {
		t.Fatalf("OddsAPIFallbackKeys() = %v, want %v", got, want)
	}

	// Returned slice must be a defensive copy.
	got[0] = "mutated"
	if market.OddsAPIFallbackKeys()[0] != "team_totals" {
		t.Fatal("OddsAPIFallbackKeys() did not return a defensive copy")
	}

	if key, ok := market.OddsAPIKey(market.Targets); ok || key != "" {
		t.Fatalf("OddsAPIKey(TARGETS) = (%q, %v), want (\"\", false)", key, ok)
	}
	if key, ok := market.OddsAPIKey(market.Other); ok || key != "" {
		t.Fatalf("OddsAPIKey(OTHER) = (%q, %v), want (\"\", false)", key, ok)
	}
	if key, ok := market.OddsAPIKey(market.Spread); !ok || key != "spreads" {
		t.Fatalf("OddsAPIKey(SPREAD) = (%q, %v), want (\"spreads\", true)", key, ok)
	}
	if key, ok := market.OddsAPIKey("  ml  "); !ok || key != "h2h" {
		t.Fatalf("OddsAPIKey(\"  ml  \") = (%q, %v), want (\"h2h\", true)", key, ok)
	}
}

func TestParlayPropsRequestParam(t *testing.T) {
	t.Parallel()
	param := market.ParlayPropsRequestParam()
	parts := strings.Split(param, ",")
	seen := make(map[string]bool, len(parts))
	for _, key := range parts {
		if key == "" {
			t.Fatal("empty key in ParlayPropsRequestParam()")
		}
		if seen[key] {
			t.Fatalf("duplicate key %q in ParlayPropsRequestParam()", key)
		}
		seen[key] = true
		if _, ok := market.ResolvePropAlias(key); !ok {
			t.Fatalf("request param key %q does not resolve in ResolvePropAlias", key)
		}
	}
	for _, fallback := range market.OddsAPIFallbackKeys() {
		if !seen[fallback] {
			t.Errorf("fallback key %q missing from ParlayPropsRequestParam()", fallback)
		}
	}
}

func TestLookupAndKindPredicates(t *testing.T) {
	t.Parallel()
	// Lookup normalization
	if spec, ok := market.Lookup("  pass_yds "); !ok || spec.ID != market.PassYds {
		t.Fatalf("Lookup normalization failed: (%+v, %v)", spec, ok)
	}
	if _, ok := market.Lookup("UNKNOWN"); ok {
		t.Fatal("Lookup(UNKNOWN) unexpectedly succeeded")
	}

	// Kind predicates
	if !market.IsKnown(market.Other) || market.IsKnown("BOGUS") {
		t.Fatal("IsKnown mismatch")
	}
	if !market.IsPlayer(market.PassYds) || market.IsPlayer(market.TeamTotal) || market.IsPlayer(market.Spread) {
		t.Fatal("IsPlayer mismatch")
	}
	if !market.IsProp(market.TeamTotal) || !market.IsProp(market.Targets) || market.IsProp(market.Total) {
		t.Fatal("IsProp mismatch")
	}
	if !market.IsTeam(market.Spread) || !market.IsTeam(market.ML) || !market.IsTeam(market.TeamTotal) ||
		market.IsTeam(market.Total) || market.IsTeam(market.PassYds) {
		t.Fatal("IsTeam mismatch")
	}
}

func TestDisplayMetadataAndSegments(t *testing.T) {
	t.Parallel()
	// Display metadata
	if got := market.ShortLabel(market.TacklesAssists); got != "Tackles + Ast" {
		t.Errorf("ShortLabel(TACKLES_ASSISTS) = %q, want %q", got, "Tackles + Ast")
	}
	if got := market.SectionHeading(market.TacklesAssists); got != "Tackles + Assists O/U" {
		t.Errorf("SectionHeading(TACKLES_ASSISTS) = %q, want %q", got, "Tackles + Assists O/U")
	}
	if got := market.CategoryOf("UNKNOWN"); got != market.CategoryLines {
		t.Errorf("CategoryOf(UNKNOWN) = %q, want %q", got, market.CategoryLines)
	}
	if got := market.DisplayRank("UNKNOWN"); got != 99 {
		t.Errorf("DisplayRank(UNKNOWN) = %d, want 99", got)
	}
	if got := market.ProminenceScale(market.PassRushYds); got != 350.0 {
		t.Errorf("ProminenceScale(PASS_RUSH_YDS) = %v, want 350", got)
	}
	if got := market.ProminenceScale(market.AnytimeTD); got != 0 {
		t.Errorf("ProminenceScale(ANYTIME_TD) = %v, want 0", got)
	}

	// ProgressSegmentUnit high-line threshold
	if u, ok := market.ProgressSegmentUnit(market.PassYds, 249.5); !ok || u != 25 {
		t.Errorf("ProgressSegmentUnit(PASS_YDS, 249.5) = (%v, %v), want (25, true)", u, ok)
	}
	if u, ok := market.ProgressSegmentUnit(market.PassYds, 250); !ok || u != 50 {
		t.Errorf("ProgressSegmentUnit(PASS_YDS, 250) = (%v, %v), want (50, true)", u, ok)
	}
	if u, ok := market.ProgressSegmentUnit(market.PassRushYds, 275.5); !ok || u != 50 {
		t.Errorf("ProgressSegmentUnit(PASS_RUSH_YDS, 275.5) = (%v, %v), want (50, true)", u, ok)
	}
	if _, ok := market.ProgressSegmentUnit(market.Spread, 3.5); ok {
		t.Error("ProgressSegmentUnit(SPREAD, 3.5) unexpectedly returned true")
	}
}

func TestDefensePositionAndProtection(t *testing.T) {
	t.Parallel()
	// DefenseEPASplit and InferredPosition
	if got := market.DefenseEPASplit(market.PassYds); got != market.EPASplitPass {
		t.Errorf("DefenseEPASplit(PASS_YDS) = %q, want pass", got)
	}
	if got := market.DefenseEPASplit(market.PassRushYds); got != market.EPASplitRush {
		t.Errorf("DefenseEPASplit(PASS_RUSH_YDS) = %q, want rush", got)
	}
	if got := market.DefenseEPASplit(market.AnytimeTD); got != market.EPASplitNone {
		t.Errorf("DefenseEPASplit(ANYTIME_TD) = %q, want empty", got)
	}
	if got := market.InferredPosition(market.PassComp); got != "QB" {
		t.Errorf("InferredPosition(PASS_COMP) = %q, want QB", got)
	}
	if got := market.InferredPosition(market.RushRecYds); got != "RB" {
		t.Errorf("InferredPosition(RUSH_REC_YDS) = %q, want RB", got)
	}
	if got := market.InferredPosition(market.FGMade); got != "K" {
		t.Errorf("InferredPosition(FG_MADE) = %q, want K", got)
	}
	if got := market.InferredPosition(market.RecYds); got != "" {
		t.Errorf("InferredPosition(REC_YDS) = %q, want empty", got)
	}

	// Protection eligibility
	if !market.IsProtectionEligible(market.AnytimeTD, "") {
		t.Error("ANYTIME_TD with empty side should be protection eligible")
	}
	if !market.IsProtectionEligible(market.AnytimeTD, "yes") {
		t.Error("ANYTIME_TD with YES side should be protection eligible")
	}
	if market.IsProtectionEligible(market.AnytimeTD, "NO") {
		t.Error("ANYTIME_TD with NO side should not be protection eligible")
	}
	if !market.IsProtectionEligible(market.PassYds, "OVER") {
		t.Error("PASS_YDS OVER should be protection eligible")
	}
	if market.IsProtectionEligible(market.PassYds, "UNDER") {
		t.Error("PASS_YDS UNDER should not be protection eligible")
	}
	if market.IsProtectionEligible(market.Spread, "OVER") {
		t.Error("SPREAD should not be protection eligible")
	}
}

func TestPlayerStatExtraction(t *testing.T) {
	t.Parallel()
	stats := market.BoxStats{
		PassingYards:    275,
		PassingTDs:      2,
		Completions:     24,
		PassingAttempts: 36,
		Interceptions:   1,
		RushingYards:    42,
		RushingAttempts: 7,
		LongRushing:     19,
		RushingTDs:      1,
		ReceivingYards:  88,
		Receptions:      6,
		Targets:         9,
		LongReception:   31,
		ReceivingTDs:    2,
		OtherTDs:        1,
		FieldGoalsMade:  2,
		ExtraPointsMade: 3,
		Sacks:           1.5,
		SoloTackles:     5,
		TotalTackles:    8,
	}

	if got := market.AnytimeTDCount(stats); got != 4 {
		t.Fatalf("AnytimeTDCount = %d, want 4 (1 rush + 2 rec + 1 other; no pass)", got)
	}

	cases := []struct {
		id   string
		want float64
	}{
		{market.PassYds, 275},
		{market.PassTDs, 2},
		{market.PassComp, 24},
		{market.PassAtt, 36},
		{market.PassInt, 1},
		{market.PassRushYds, 317},
		{market.RushYds, 42},
		{market.RushAtt, 7},
		{market.RushRecYds, 130},
		{market.LongestRush, 19},
		{market.RushTDs, 1},
		{market.RecYds, 88},
		{market.Receptions, 6},
		{market.Targets, 9},
		{market.LongestRec, 31},
		{market.RecTDs, 2},
		{market.AnytimeTD, 4},
		{market.KickerPts, 9}, // fallback: 2*3 + 3
		{market.FGMade, 2},
		{market.XPMade, 3},
		{market.Sacks, 1.5},
		{market.SoloTackles, 5},
		{market.TacklesAssists, 8},
	}

	for _, tc := range cases {
		got, ok := market.PlayerStat(tc.id, stats)
		if !ok || got != tc.want {
			t.Errorf("PlayerStat(%q) = (%v, %v), want (%v, true)", tc.id, got, ok, tc.want)
		}
	}

	// Explicit TotalKickingPoints overrides computed fallback.
	stats.TotalKickingPoints = 11
	if got, ok := market.PlayerStat(market.KickerPts, stats); !ok || got != 11 {
		t.Errorf("PlayerStat(KICKER_PTS explicit) = (%v, %v), want (11, true)", got, ok)
	}

	if _, ok := market.PlayerStat(market.Spread, stats); ok {
		t.Error("PlayerStat(SPREAD) unexpectedly returned true")
	}
}
