// Package picks parses, maps, grades, and evaluates external sports picks
// imported from CSV against archived pre-kickoff slates and box scores.
package picks

import (
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// Format keys for built-in pick formats.
const (
	FormatStartOfWeek = "start_of_week"
	FormatPrizePicks  = "prizepicks"
	FormatStraight    = "straight"
	FormatParlay      = "parlay"
)

// Modifier classifies DFS or sportsbook line modifiers.
type Modifier string

// Supported pick modifiers.
const (
	ModifierStandard Modifier = "standard"
	ModifierGoblin   Modifier = "goblin"
	ModifierDemon    Modifier = "demon"
	ModifierPromo    Modifier = "promo"
	ModifierAlt      Modifier = "alt"
)

// IsExcludedDFS reports whether m is a non-standard DFS modifier excluded from
// standard hit-rate and ROI aggregates.
func (m Modifier) IsExcludedDFS() bool {
	switch m {
	case ModifierGoblin, ModifierDemon, ModifierPromo:
		return true
	default:
		return false
	}
}

// Season type constants matching NFL / ESPN conventions.
const (
	SeasonTypeRegular    = 2
	SeasonTypePostseason = 3
)

// Canonical market codes accepted in CSV input.
const (
	MarketPassYds        = "PASS_YDS"
	MarketPassTDs        = "PASS_TDS"
	MarketPassComp       = "PASS_COMP"
	MarketPassAtt        = "PASS_ATT"
	MarketPassINT        = "PASS_INT"
	MarketPassRushYds    = "PASS_RUSH_YDS"
	MarketRushYds        = "RUSH_YDS"
	MarketRushAtt        = "RUSH_ATT"
	MarketRushRecYds     = "RUSH_REC_YDS"
	MarketLongestRush    = "LONGEST_RUSH"
	MarketRushTDs        = "RUSH_TDS"
	MarketRecYds         = "REC_YDS"
	MarketReceptions     = "RECEPTIONS"
	MarketTargets        = "TARGETS"
	MarketLongestRec     = "LONGEST_REC"
	MarketRecTDs         = "REC_TDS"
	MarketAnytimeTD      = "ANYTIME_TD"
	MarketKickerPts      = "KICKER_PTS"
	MarketFGMade         = "FG_MADE"
	MarketXPMade         = "XP_MADE"
	MarketSacks          = "SACKS"
	MarketSoloTackles    = "SOLO_TACKLES"
	MarketTacklesAssists = "TACKLES_ASSISTS"
	MarketSpread         = "SPREAD"
	MarketMoneyline      = "ML"
	MarketTotal          = "TOTAL"
	MarketTeamTotal      = "TEAM_TOTAL"
)

// Canonical pick sides accepted in CSV input.
const (
	SideOver  = "OVER"
	SideUnder = "UNDER"
	SideYes   = "YES"
	SideNo    = "NO"
	SideTeam  = "TEAM"
)

// Pick is a single validated, normalized external pick row loaded from CSV.
type Pick struct {
	Row        int       // 1-based line number in the source CSV
	Source     string    // Origin slug, e.g. "ffballers", "action_network"
	Picker     string    // Analyst or person name
	Format     string    // Registered format key, e.g. "start_of_week", "prizepicks"
	Season     int       // NFL season year
	Week       int       // Week number (1-22)
	SeasonType int       // 2 (regular) or 3 (postseason)
	Player     string    // Player name for player props or line-less calls
	Team       string    // Uppercase team abbreviation
	Position   string    // Optional normalized position (offense, K, or defense)
	Market     string    // Canonical market code; blank for line-less formats
	Side       string    // Canonical side; blank for line-less formats
	Line       *float64  // Numeric line at post time; nil when omitted
	Odds       int       // American odds; 0 when omitted
	Modifier   Modifier  // Normalized modifier (defaults to standard)
	SlipID     string    // Optional ticket grouping identifier
	SlipType   string    // Lowercase payout tier key, e.g. "power_3", "flex_4"
	PostedAt   time.Time // Optional post timestamp (zero when omitted)
	Notes      string    // Free-text memo ignored by evaluation math
}

// GameSlate holds archived pre-kickoff odds for one game so a ProxyMapper can
// resolve a line-less pick onto a concrete market leg.
type GameSlate struct {
	GameID   string
	Season   int
	Week     int
	HomeTeam string
	AwayTeam string
	Legs     []SlateLeg
}

// SlateLeg is a single pre-kickoff market quote available on a GameSlate.
type SlateLeg struct {
	PlayerID   string
	PlayerName string
	Team       string
	Position   string
	Market     string
	Side       string
	Line       *float64
	Odds       int
	FairProb   float64
	IsAlt      bool
}

// MappedLeg is the concrete market leg chosen by a ProxyMapper for a line-less
// pick.
type MappedLeg struct {
	PlayerID   string
	PlayerName string
	Team       string
	Position   string
	Market     string
	Side       string
	Line       *float64
	Odds       int
	FairProb   float64
	ProxyUsed  bool
}

// ProxyMapper resolves a line-less pick (e.g. start_of_week) onto a concrete
// pre-kickoff market leg from the archived game slate.
type ProxyMapper interface {
	Map(pick Pick, slate GameSlate) (MappedLeg, bool)
}

// PayoutModel computes total return multiplier on a 1.0 unit stake and the
// implied per-leg break-even hit rate for a settled slip.
type PayoutModel interface {
	Settle(slipType string, results []parlay.Result, decimalOdds []float64) (returnMult float64, ok bool)
	BreakEvenProb(slipType string) (prob float64, ok bool)
}

func isValidMarket(market string) bool {
	return isPlayerPropMarket(market) || isTeamMarket(market) || market == MarketTotal
}

func isPlayerPropMarket(market string) bool {
	return db.IsPlayerMarket(market)
}

func isTeamMarket(market string) bool {
	switch market {
	case MarketSpread, MarketMoneyline, MarketTeamTotal:
		return true
	default:
		return false
	}
}

func normalizeSide(raw string) (string, bool) {
	switch raw {
	case SideOver, "MORE":
		return SideOver, true
	case SideUnder, "LESS":
		return SideUnder, true
	case SideYes:
		return SideYes, true
	case SideNo:
		return SideNo, true
	case SideTeam:
		return SideTeam, true
	default:
		return "", false
	}
}

func isValidPosition(pos string) bool {
	switch pos {
	case "QB", "RB", "WR", "TE", "K",
		"DE", "DT", "DL", "EDGE", "LB", "ILB", "OLB", "CB", "S", "FS", "SS", "DB", "NT":
		return true
	default:
		return false
	}
}

func normalizeModifier(raw string) (Modifier, bool) {
	if raw == "" {
		return ModifierStandard, true
	}
	m := Modifier(raw)
	switch m {
	case ModifierStandard, ModifierGoblin, ModifierDemon, ModifierPromo, ModifierAlt:
		return m, true
	default:
		return "", false
	}
}
