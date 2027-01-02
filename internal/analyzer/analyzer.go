// Package analyzer runs the sharp-friend checks under a slip. It is pure and
// deterministic: no I/O, no clock, and no LLM calls. The rule spec lives in
// plan/analyzer.md.
package analyzer

import "time"

// Severity orders a warning from quietest to loudest. The zero value is Info,
// so a Warning built without a severity is harmless.
type Severity int

// The three warning levels. Danger sorts first in output.
const (
	// Info is a friendly note.
	Info Severity = iota
	// Warn is a heads-up about a pick that fights the script.
	Warn
	// Danger is a real conflict the slip should probably fix.
	Danger
)

// Warning is one analyzer finding.
type Warning struct {
	Rule     string // stable ID from the rule list
	Severity Severity
	Message  string
	LegIDs   []int64 // legs involved, in slip order
}

// Leg is one slip leg as the analyzer sees it.
type Leg struct {
	ID         int64
	Owner      string // user name, for messages
	GameID     string // "" when unknown
	Market     string // product.md market names
	Team       string // ESPN abbreviation; "" for TOTAL
	PlayerID   string // ESPN athlete ID; "" when unmatched
	PlayerName string
	Position   string // ESPN position abbreviation (e.g. "RB"); "" when unmatched
	Side       string // TEAM, OVER, UNDER, YES
	Line       *float64
	Odds       int // American
}

// Injury is one player's injury status on a game's team injury list,
// optionally enriched with prior nflverse usage and recency history.
type Injury struct {
	AthleteID         string
	FullName          string
	Position          string
	Status            string
	GamesPlayed       int     // prior games played with >= 5 offensive snaps
	AvgSnapPct        float64 // prior mean offense_pct (0..1)
	AvgTargetShare    float64 // prior mean target_share (0..1)
	AvgCarryShare     float64 // prior mean carry_share (0..1)
	ConsecMissedGames int     // consecutive prior team games missed before this week
	HasUsageHistory   bool    // true when team nflverse history was loaded
}

// VacatedImpact summarizes a teammate's expected volume opportunity from
// freshly absent meaningful teammates on the same offense.
type VacatedImpact struct {
	Receiving       bool
	Rushing         bool
	ReceivingOut    []string
	RushingOut      []string
	VacatedTgtShr   float64
	VacatedCarShr   float64
	EmpTargetDelta  float64
	EmpCarryDelta   float64
	EmpWithoutGames int
}

// Game is the slice of a game the analyzer needs: the two teams, kickoff, whether
// it is indoors, the forecast when there is one, optional nflverse team EPA/pace
// profiles, team injury lists, optional sharp-book fair benchmarks, market
// quotes, and cached market-script anchors.
type Game struct {
	ID                string
	Home              string
	Away              string
	Kickoff           time.Time // zero when unknown
	Started           bool      // true once game status leaves scheduled
	Indoor            bool
	Weather           *Weather                            // nil when unknown
	HomeEPA           *TeamDefenseProfile                 // nil when unknown or stale (> 7 days)
	AwayEPA           *TeamDefenseProfile                 // nil when unknown or stale (> 7 days)
	Injuries          map[string][]Injury                 // keyed by team abbreviation (e.g. "BUF")
	VacatedImpact     map[string]map[string]VacatedImpact `json:"-"` // team -> playerID/normName -> impact
	HasVacatedHistory map[string]bool                     `json:"-"` // true for teams with nflverse history loaded
	Sharp             map[SharpKey]SharpQuote             `json:"-"` // nil when no sharp benchmarks are available
	SharpByLine       map[SharpLineKey]SharpQuote         `json:"-"` // nil when no line-keyed benchmarks are available
	Quotes            map[SharpLineKey]MarketQuote        `json:"-"` // nil when no market quotes are available
}

// TeamDefenseProfile holds one team's season-to-date and last-4-week
// offensive/defensive EPA, pace, and league ranks (1..32, where 1 is toughest
// defense, highest offense, fastest pace, or highest pass rate; 0 means unset).
type TeamDefenseProfile struct {
	OffPassEPA           float64
	OffRushEPA           float64
	DefPassEPAAllowed    float64
	DefRushEPAAllowed    float64
	DefOverallEPAAllowed float64
	PlaysPerGame         float64
	PassRate             float64
	SacksAllowedPerGame  float64
	PassRushPerGame      float64

	L4OffPassEPA        float64
	L4OffRushEPA        float64
	L4DefPassEPAAllowed float64
	L4DefRushEPAAllowed float64
	L4PlaysPerGame      float64
	L4PassRate          float64

	OffPassEPARank        int
	OffRushEPARank        int
	DefPassEPAAllowedRank int
	DefRushEPAAllowedRank int
	DefOverallEPARank     int
	PlaysPerGameRank      int
	PassRateRank          int
	SacksAllowedRank      int
	PassRushRank          int
}

// Weather is the forecast for an outdoor game.
type Weather struct {
	WindMPH, GustMPH, PrecipIn, TempF float64
}

// TeamEPA returns the EPA and pace profile for team, or nil when missing or
// the team is not in the game.
func (g Game) TeamEPA(team string) *TeamDefenseProfile {
	switch team {
	case g.Home:
		return g.HomeEPA
	case g.Away:
		return g.AwayEPA
	default:
		return nil
	}
}

// OpponentEPA returns the opposing team's EPA and pace profile for team, or
// nil when missing or the team is not in the game.
func (g Game) OpponentEPA(team string) *TeamDefenseProfile {
	switch team {
	case g.Home:
		return g.AwayEPA
	case g.Away:
		return g.HomeEPA
	default:
		return nil
	}
}

// PlayerEWMAUsage holds exponentially weighted moving averages (most recent
// game weighted highest) of a player's snap, share, volume, efficiency, and
// expected-opportunity metrics. Research uses it to compare a player with the
// closest opposing usage profile.
type PlayerEWMAUsage struct {
	GamesPlayed   int
	HalfLifeWeeks float64
	OffensePct    float64
	TargetShare   float64
	AirYardsShare float64
	WOPR          float64
	CarryShare    float64
	PassAtt       float64
	Carries       float64
	Targets       float64
	Receptions    float64
	PassYds       float64
	RushYds       float64
	RecYds        float64
	PassTDs       float64
	RushTDs       float64
	RecTDs        float64
	RZOpps        float64
	TotalEPA      float64
	CPOE          float64
	ExpPassYds    float64
	ExpRushYds    float64
	ExpRecYds     float64
	ExpReceptions float64
	ExpPassTDs    float64
	ExpRushTDs    float64
	ExpRecTDs     float64
}

// PlayerRoleProfile pairs a player's latest team and position with their EWMA
// usage and opportunity features.
type PlayerRoleProfile struct {
	ESPNID   string
	Team     string
	Position string
	EWMA     *PlayerEWMAUsage
}

// PlayerWeekUsage holds one week of nflverse usage and efficiency for a player.
// Share fields (OffensePct, TargetShare, AirYardsShare) are 0..1 fractions.
type PlayerWeekUsage struct {
	WeekNum       int
	OffensePct    float64
	TargetShare   float64
	AirYardsShare float64
	WOPR          float64
	Carries       int
	Targets       int
	TotalEPA      float64
	RZOpps        int
}

// PlayerUsage holds a matched player's nflverse usage weeks (most recent first)
// and rolling averages. Nil when missing or fewer than 3 games exist.
type PlayerUsage struct {
	Weeks             []PlayerWeekUsage
	Last3SnapAvg      float64
	SeasonSnapAvg     float64
	Last3TargetShare  float64
	SeasonTargetShare float64
	Last3WOPR         float64
	AvgCarries        float64
}

// EffectiveTargetShare returns the higher of Last3TargetShare and
// SeasonTargetShare, falling back to averaging Weeks when precomputed fields
// are zero.
func (u *PlayerUsage) EffectiveTargetShare() float64 {
	best := max(u.Last3TargetShare, u.SeasonTargetShare)
	if best > 0 || len(u.Weeks) == 0 {
		return best
	}
	var sum float64
	for _, w := range u.Weeks {
		sum += w.TargetShare
	}
	return sum / float64(len(u.Weeks))
}

// EffectiveSnapAvg returns the higher of Last3SnapAvg and SeasonSnapAvg,
// falling back to averaging Weeks when precomputed fields are zero.
func (u *PlayerUsage) EffectiveSnapAvg() float64 {
	return max(u.Last3SnapAvg, u.EffectiveSeasonSnapAvg())
}

// EffectiveSeasonSnapAvg returns SeasonSnapAvg, falling back to averaging
// Weeks when precomputed fields are zero.
func (u *PlayerUsage) EffectiveSeasonSnapAvg() float64 {
	if u.SeasonSnapAvg > 0 || len(u.Weeks) == 0 {
		return u.SeasonSnapAvg
	}
	var sum float64
	for _, w := range u.Weeks {
		sum += w.OffensePct
	}
	return sum / float64(len(u.Weeks))
}

// RecentWOPR returns Last3WOPR, falling back to averaging up to 3 most-recent
// Weeks when precomputed fields are zero.
func (u *PlayerUsage) RecentWOPR() float64 {
	if u.Last3WOPR > 0 || len(u.Weeks) == 0 {
		return u.Last3WOPR
	}
	n := min(len(u.Weeks), 3)
	var sum float64
	for _, w := range u.Weeks[:n] {
		sum += w.WOPR
	}
	return sum / float64(n)
}

// AverageCarries returns AvgCarries, falling back to averaging Weeks when
// precomputed fields are zero.
func (u *PlayerUsage) AverageCarries() float64 {
	if u.AvgCarries > 0 || len(u.Weeks) == 0 {
		return u.AvgCarries
	}
	var sum int
	for _, w := range u.Weeks {
		sum += w.Carries
	}
	return float64(sum) / float64(len(u.Weeks))
}

// PlayerStats holds a matched player's position and recent games per market,
// most recent game first, this season only, plus optional nflverse usage.
type PlayerStats struct {
	Position        string // ESPN position abbreviation (e.g. "TE", "WR", "RB")
	Games           map[string][]float64
	Usage           *PlayerUsage
	EWMA            *PlayerEWMAUsage
	AvgSeparation   float64        // mean NGS average separation (yards) across SeparationGames
	SeparationGames int            // count of games with NGS separation data
	FormerTeams     map[string]int // prior games played per ESPN team abbreviation (multi-season)
}
