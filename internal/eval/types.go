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
	MinPairGames   int // defaults to DefaultMinPairGames (20) when <= 0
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
	BookCount   int // distinct named books quoting this canonical line
	StatsCues   []string
	CueCount    int
	StoryKind   string
	IsPromising bool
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

// ChanceRange is the middle 90% of predicted leg chances seen for one side of
// a pair archetype, stored as percentages.
type ChanceRange struct {
	LowPct  float64 `json:"low_pct"`
	HighPct float64 `json:"high_pct"`
}

// PairEstimate summarizes one structural same-game market-pair archetype that
// met the minimum pair and game thresholds.
type PairEstimate struct {
	Archetype         string      `json:"archetype"`
	Relationship      string      `json:"relationship"` // "same_player", "same_team", "opp", or "game"
	Pairs             int         `json:"pairs"`
	Games             int         `json:"games"`
	JointHits         int         `json:"joint_hits"`
	EmpiricalJointPct float64     `json:"empirical_joint_pct"`
	ExpectedJointPct  float64     `json:"expected_joint_pct"`
	LiftPct           float64     `json:"lift_pct"`
	ShrunkLiftPct     float64     `json:"shrunk_lift_pct"`
	LiftCILowPct      float64     `json:"lift_ci_low_pct"`
	LiftCIHighPct     float64     `json:"lift_ci_high_pct"`
	ChanceA           ChanceRange `json:"chance_a"`
	ChanceB           ChanceRange `json:"chance_b"`
	CoveredCodes      []string    `json:"covered_codes,omitempty"`
}

// PairDiscoverySummary holds one shrunk lift estimate per scored same-game pair
// archetype. RedCandidates and GreenCandidates are derived views.
type PairDiscoverySummary struct {
	MinSamples          int            `json:"min_samples"`
	MinGames            int            `json:"min_games"`
	EvaluatedArchetypes int            `json:"evaluated_archetypes"`
	SeenArchetypes      int            `json:"seen_archetypes"`
	Estimates           []PairEstimate `json:"estimates"`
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

// CutBandRow summarizes settled synthetic 2-6 leg parlays for one book-cut
// band for the market report.
type CutBandRow struct {
	Band             string  `json:"band"`
	Slips            int     `json:"slips"`
	WonSlips         int     `json:"won_slips"`
	LostSlips        int     `json:"lost_slips"`
	HitPct           float64 `json:"hit_pct"`
	AvgPayoutDecimal float64 `json:"avg_payout_decimal"`
	AvgCutPct        float64 `json:"avg_cut_pct"`
	HoldSamples      int     `json:"hold_samples"`
	UnitsPL          float64 `json:"units_pl"`
	ROIPct           float64 `json:"roi_pct"`
}

// CutBandSummary holds deterministic seeded synthetic 2-6 leg parlay
// outcomes grouped by book-cut band along with sampling context.
type CutBandSummary struct {
	WeeksEvaluated int          `json:"weeks_evaluated"`
	UniqueGames    int          `json:"unique_games"`
	SampledSlips   int          `json:"sampled_slips"`
	Rows           []CutBandRow `json:"rows"`
}

// TicketGap summarizes predicted versus actual hit rate for one ticket scope.
type TicketGap struct {
	Tickets     int     `json:"tickets"`
	Games       int     `json:"games"`
	Won         int     `json:"won"`
	ExpectedPct float64 `json:"expected_pct"`
	ActualPct   float64 `json:"actual_pct"`
	GapPct      float64 `json:"gap_pct"`
	LowPct      float64 `json:"low_pct"`
	HighPct     float64 `json:"high_pct"`
	Enough      bool    `json:"enough"`
}

// TicketCalibrationRow compares same-game and cross-game ticket gaps for one
// lean and leg-count group. ExcessPct is the same-game gap minus the
// cross-game gap, with an interval computed on that difference itself.
type TicketCalibrationRow struct {
	Lean       string    `json:"lean"`
	Size       string    `json:"size"`
	Same       TicketGap `json:"same"`
	Cross      TicketGap `json:"cross"`
	ExcessPct  float64   `json:"excess_pct"`
	ExcessLow  float64   `json:"excess_low_pct"`
	ExcessHigh float64   `json:"excess_high_pct"`
	Enough     bool      `json:"enough"`
}

// TicketChanceBucket summarizes ticket calibration for one predicted-chance
// bucket within a lean and scope.
type TicketChanceBucket struct {
	Lean   string    `json:"lean"`
	Scope  string    `json:"scope"`
	Label  string    `json:"label"`
	MinPct float64   `json:"min_pct"`
	MaxPct float64   `json:"max_pct"`
	Gap    TicketGap `json:"gap"`
}

// TicketCalibration summarizes same-game and cross-game synthetic ticket
// outcomes by lean, leg-count group, and predicted-chance bucket.
type TicketCalibration struct {
	WeeksEvaluated int                    `json:"weeks_evaluated"`
	Rows           []TicketCalibrationRow `json:"rows"`
	Buckets        []TicketChanceBucket   `json:"buckets"`
}

// PromisingBucketRow summarizes calibration and payout metrics for one
// Promising Picks tier (by cue count) or individual cue.
type PromisingBucketRow struct {
	Key            string  `json:"key"`
	Label          string  `json:"label"`
	N              int     `json:"n"`
	Games          int     `json:"games"`
	LegsPerGame    float64 `json:"legs_per_game"`
	Won            int     `json:"won"`
	Lost           int     `json:"lost"`
	ExpectedHitPct float64 `json:"expected_hit_pct"`
	ActualHitPct   float64 `json:"actual_hit_pct"`
	HitEdgePct     float64 `json:"hit_edge_pct"`
	HitEdgeLowPct  float64 `json:"hit_edge_low_pct"`
	HitEdgeHighPct float64 `json:"hit_edge_high_pct"`
	UnitsPL        float64 `json:"units_pl"`
	ROIPct         float64 `json:"roi_pct"`
	BrierScore     float64 `json:"brier_score"`
	Enough         bool    `json:"enough"`
}

// PromisingSummary summarizes Promising Picks performance by cue-count tier,
// narrative story angle, and individual deterministic cue.
type PromisingSummary struct {
	MinSamples int                  `json:"min_samples"`
	MinGames   int                  `json:"min_games"`
	Tiers      []PromisingBucketRow `json:"tiers"`
	Stories    []PromisingBucketRow `json:"stories"`
	Cues       []PromisingBucketRow `json:"cues"`
}

// Report is the complete offline evaluation output for a MarketSlate.
type Report struct {
	Coverage           DataCoverage            `json:"coverage"`
	OverallCalibration CalibrationSummary      `json:"overall_calibration"`
	FamilyCalibrations []FamilyCalibration     `json:"family_calibrations"`
	PriceTagEfficiency []PriceTagEfficiencyRow `json:"price_tag_efficiency"`
	Promising          PromisingSummary        `json:"promising"`
	LinterCorrelations []LinterCorrelationRow  `json:"linter_correlations"`
	PairDiscovery      PairDiscoverySummary    `json:"pair_discovery"`
	PolicyBacktests    []PolicyBacktestRow     `json:"policy_backtests"`
	CutBands           CutBandSummary          `json:"cut_bands"`
	TicketCalibration  TicketCalibration       `json:"ticket_calibration"`
}
