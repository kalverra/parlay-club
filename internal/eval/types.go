// Package eval runs offline, leak-free calibration, payout-efficiency, and
// construction-linter audits over archived pre-kickoff NFL slates.
package eval

import (
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Filter narrows which seasons and weeks LoadMarketSlate evaluates.
type Filter struct {
	Season   int           // 0 = all seasons
	FromWeek int           // 0 = unbounded
	ToWeek   int           // 0 = unbounded
	GamePace time.Duration // optional pause after each final game to yield CPU/SQLite
}

// DefaultMinPairSamples is the default minimum pair count required before
// surfacing a structural market-pair correlation candidate.
const DefaultMinPairSamples = 30

// DefaultMinPairGames is the default minimum distinct game count required
// before surfacing a structural market-pair correlation candidate.
const DefaultMinPairGames = 20

// Options configures optional thresholds for EvaluateSlateWithOptions.
type Options struct {
	MinPairSamples int // defaults to DefaultMinPairSamples (30) when <= 0
}

// MarketFamily groups markets into calibration families.
type MarketFamily string

const (
	// FamilyGameLines groups spreads, moneylines, totals, and team totals.
	FamilyGameLines MarketFamily = "Game Lines"
	// FamilyYardageReceptions groups yardage, receptions, attempts, and TD/kicking volume props.
	FamilyYardageReceptions MarketFamily = "Yardage & Receptions"
	// FamilyAnytimeTD groups anytime touchdown scorer props.
	FamilyAnytimeTD MarketFamily = "Anytime TD"
	// FamilyOther groups any remaining non-standard market.
	FamilyOther MarketFamily = "Other"
)

// MarketFamilyFor maps a market type to its calibration family.
func MarketFamilyFor(market string) MarketFamily {
	switch strings.ToUpper(strings.TrimSpace(market)) {
	case "SPREAD", "ML", "TOTAL", "TEAM_TOTAL":
		return FamilyGameLines
	case "ANYTIME_TD":
		return FamilyAnytimeTD
	case "PASS_YDS", "PASS_TDS", "RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "REC_YDS", "RECEPTIONS", "KICKER_PTS":
		return FamilyYardageReceptions
	default:
		return FamilyOther
	}
}

// EvaluatedLeg pairs one canonical pre-kickoff market leg with its analyzer
// report and settled outcome.
type EvaluatedLeg struct {
	GameID      string
	Season      int
	WeekNum     int
	Leg         analyzer.Leg
	Report      analyzer.LegReport
	Result      parlay.Result
	DecimalOdds float64
	HoldPct     float64 // decimal fraction (e.g. 0.045), 0 when unavailable
	Family      MarketFamily
}

// EvaluatedGame holds one final game's pre-kickoff analyzer snapshot and its
// settled canonical market legs.
type EvaluatedGame struct {
	Game    analyzer.Game
	Season  int
	WeekNum int
	Legs    []EvaluatedLeg
}

// MarketSlate is the leak-free, settled market dataset produced by LoadMarketSlate.
type MarketSlate struct {
	Games    []EvaluatedGame
	Coverage DataCoverage
}

// gameCoverage holds one final game's contribution to DataCoverage.
type gameCoverage struct {
	GamesWithPreKickoffOdds int
	GamesWithBoxscore       int
	RawOddsRows             int
	CanonicalLegs           int
	SettledLegs             int
	WonLegs                 int
	LostLegs                int
	PushLegs                int
	VoidLegs                int
	PendingLegs             int
	NeedsGradingLegs        int
	SettledByMarket         map[string]int
}

func (c *DataCoverage) addGame(gc gameCoverage) {
	c.GamesWithPreKickoffOdds += gc.GamesWithPreKickoffOdds
	c.GamesWithBoxscore += gc.GamesWithBoxscore
	c.RawOddsRows += gc.RawOddsRows
	c.CanonicalLegs += gc.CanonicalLegs
	c.SettledLegs += gc.SettledLegs
	c.WonLegs += gc.WonLegs
	c.LostLegs += gc.LostLegs
	c.PushLegs += gc.PushLegs
	c.VoidLegs += gc.VoidLegs
	c.PendingLegs += gc.PendingLegs
	c.NeedsGradingLegs += gc.NeedsGradingLegs
	for market, count := range gc.SettledByMarket {
		c.SettledByMarket[market] += count
	}
}

// DataCoverage records game, archive, and leg coverage counts so partial
// archive coverage is never silent.
type DataCoverage struct {
	TotalGames              int            `json:"total_games"`
	FinalGames              int            `json:"final_games"`
	GamesWithPreKickoffOdds int            `json:"games_with_pre_kickoff_odds"`
	GamesWithBoxscore       int            `json:"games_with_boxscore"`
	RawOddsRows             int            `json:"raw_odds_rows"`
	CanonicalLegs           int            `json:"canonical_legs"`
	SettledLegs             int            `json:"settled_legs"`
	WonLegs                 int            `json:"won_legs"`
	LostLegs                int            `json:"lost_legs"`
	PushLegs                int            `json:"push_legs"`
	VoidLegs                int            `json:"void_legs"`
	PendingLegs             int            `json:"pending_legs"`
	NeedsGradingLegs        int            `json:"needs_grading_legs"`
	SettledByMarket         map[string]int `json:"settled_by_market"`
}

// CalibrationBucket summarizes expected vs. actual hit rate and Brier score
// for one probability bucket.
type CalibrationBucket struct {
	Label               string  `json:"label"`
	MinProb             float64 `json:"min_prob"`
	MaxProb             float64 `json:"max_prob"`
	N                   int     `json:"n"`
	ExpectedHitPct      float64 `json:"expected_hit_pct"`
	ActualHitPct        float64 `json:"actual_hit_pct"`
	CalibrationErrorPct float64 `json:"calibration_error_pct"`
	BrierScore          float64 `json:"brier_score"`
}

// CalibrationSummary holds overall calibration plus 4-band and 10%-decile
// breakdowns.
type CalibrationSummary struct {
	N                   int                 `json:"n"`
	ExpectedHitPct      float64             `json:"expected_hit_pct"`
	ActualHitPct        float64             `json:"actual_hit_pct"`
	CalibrationErrorPct float64             `json:"calibration_error_pct"`
	BrierScore          float64             `json:"brier_score"`
	Bands               []CalibrationBucket `json:"bands"`
	Deciles             []CalibrationBucket `json:"deciles"`
}

// FamilyCalibration pairs a market family with its CalibrationSummary.
type FamilyCalibration struct {
	Family  MarketFamily       `json:"family"`
	Summary CalibrationSummary `json:"summary"`
}

// PriceTagEfficiencyRow summarizes payout efficiency and hold for one PriceTag.
type PriceTagEfficiencyRow struct {
	Tag         analyzer.PriceTag `json:"tag"`
	DecidedLegs int               `json:"decided_legs"`
	WonLegs     int               `json:"won_legs"`
	LostLegs    int               `json:"lost_legs"`
	HitPct      float64           `json:"hit_pct"`
	AvgHoldPct  float64           `json:"avg_hold_pct"`
	HoldSamples int               `json:"hold_samples"`
	UnitsPL     float64           `json:"units_pl"`
	ROIPct      float64           `json:"roi_pct"`
	AvgOdds     int               `json:"avg_odds"`
}

// LinterCorrelationRow compares empirical joint hit rate against independent
// expectation P(A)*P(B) for synthetic 2-leg pairs triggering one Lint code.
type LinterCorrelationRow struct {
	Code              string  `json:"code"`
	Severity          string  `json:"severity"`
	Pairs             int     `json:"pairs"`
	JointHits         int     `json:"joint_hits"`
	EmpiricalJointPct float64 `json:"empirical_joint_pct"`
	ExpectedJointPct  float64 `json:"expected_joint_pct"`
	LiftPct           float64 `json:"lift_pct"`
}

// PairCorrelationRow summarizes one structural same-game market-pair archetype
// that met the minimum sample threshold and 95% confidence filter.
type PairCorrelationRow struct {
	Archetype         string   `json:"archetype"`
	Direction         string   `json:"direction"`    // "red" or "green"
	Relationship      string   `json:"relationship"` // "same_team", "opp", or "game"
	Pairs             int      `json:"pairs"`
	JointHits         int      `json:"joint_hits"`
	EmpiricalJointPct float64  `json:"empirical_joint_pct"`
	ExpectedJointPct  float64  `json:"expected_joint_pct"`
	LiftPct           float64  `json:"lift_pct"`
	LiftCILowPct      float64  `json:"lift_ci_low_pct"`
	LiftCIHighPct     float64  `json:"lift_ci_high_pct"`
	ZScore            float64  `json:"z_score"`
	CoveredByLinter   bool     `json:"covered_by_linter"`
	CoveredCodes      []string `json:"covered_codes,omitempty"`
}

// PairDiscoverySummary holds discovered same-game Red conflicts and Green
// stacks after minimum-sample and 95% confidence filtering.
type PairDiscoverySummary struct {
	MinSamples          int                  `json:"min_samples"`
	EvaluatedArchetypes int                  `json:"evaluated_archetypes"`
	RedCandidates       []PairCorrelationRow `json:"red_candidates"`
	GreenCandidates     []PairCorrelationRow `json:"green_candidates"`
}

// PolicyBacktestRow summarizes simulated weekly parlay outcomes for one
// deterministic construction policy over archived closing odds.
type PolicyBacktestRow struct {
	Policy           string  `json:"policy"`
	Label            string  `json:"label"`
	LegCount         int     `json:"leg_count"`
	Slips            int     `json:"slips"`
	WonSlips         int     `json:"won_slips"`
	LostSlips        int     `json:"lost_slips"`
	HitPct           float64 `json:"hit_pct"`
	AvgPayoutDecimal float64 `json:"avg_payout_decimal"`
	AvgTicketHoldPct float64 `json:"avg_ticket_hold_pct"`
	HoldSamples      int     `json:"hold_samples"`
	UnitsPL          float64 `json:"units_pl"`
	ROIPct           float64 `json:"roi_pct"`
}

// ParlayGradeRow summarizes settled synthetic 2-6 leg parlays for one
// analyzer Parlay grade letter (A-F).
type ParlayGradeRow struct {
	Grade            string  `json:"grade"`
	Slips            int     `json:"slips"`
	WonSlips         int     `json:"won_slips"`
	LostSlips        int     `json:"lost_slips"`
	HitPct           float64 `json:"hit_pct"`
	AvgPayoutDecimal float64 `json:"avg_payout_decimal"`
	AvgTicketHoldPct float64 `json:"avg_ticket_hold_pct"`
	HoldSamples      int     `json:"hold_samples"`
	UnitsPL          float64 `json:"units_pl"`
	ROIPct           float64 `json:"roi_pct"`
}

// ParlayGradeSummary holds deterministic seeded synthetic 2-6 leg parlay
// outcomes grouped by analyzer Parlay grade (A-F) along with sampling context.
type ParlayGradeSummary struct {
	WeeksEvaluated int              `json:"weeks_evaluated"`
	UniqueGames    int              `json:"unique_games"`
	SampledSlips   int              `json:"sampled_slips"`
	Rows           []ParlayGradeRow `json:"rows"`
}

// Report is the complete offline evaluation output for a MarketSlate.
type Report struct {
	Coverage           DataCoverage            `json:"coverage"`
	OverallCalibration CalibrationSummary      `json:"overall_calibration"`
	FamilyCalibrations []FamilyCalibration     `json:"family_calibrations"`
	PriceTagEfficiency []PriceTagEfficiencyRow `json:"price_tag_efficiency"`
	LinterCorrelations []LinterCorrelationRow  `json:"linter_correlations"`
	PairDiscovery      PairDiscoverySummary    `json:"pair_discovery"`
	PolicyBacktests    []PolicyBacktestRow     `json:"policy_backtests"`
	ParlayGrades       ParlayGradeSummary      `json:"parlay_grades"`
}
