package progress

import (
	"math"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

const (
	neutralDriveEP = 1.0
	minEP          = -2.5
	maxEP          = 6.5
)

var teamAbbrevAliases = map[string]string{
	"HST": "HOU",
	"WSH": "WAS",
	"LAR": "LA",
	"JAC": "JAX",
	"BLT": "BAL",
	"CLV": "CLE",
	"ARZ": "ARI",
}

// Situation describes the parsed live possession, down, distance, and field
// position for an in-progress NFL game.
type Situation struct {
	Possession  string // normalized abbrev matching game.HomeTeam or game.AwayTeam
	Down        int    // 1..4, or 0 when only field spot is present
	Distance    int    // yards to first down (or YardsToGoal on "& Goal"), 0 if unknown
	YardsToGoal int    // 1..99 yards to opponent's end zone
	IsGoal      bool
}

func normalizeTeamAbbrev(team string) string {
	t := strings.ToUpper(strings.TrimSpace(team))
	if t == "" {
		return ""
	}
	if canonical, ok := teamAbbrevAliases[t]; ok {
		return canonical
	}
	return t
}

// parseSituation parses games.situation strings formatted by
// espn.parseLiveSituation (e.g. "DAL · 2nd & 9 at HOU 44" or "DAL at HOU 44").
// Returns (Situation{}, false) on nil, empty, unknown teams, or unparseable text.
func parseSituation(raw *string, homeTeam, awayTeam string) (Situation, bool) {
	if raw == nil {
		return Situation{}, false
	}
	s := strings.TrimSpace(*raw)
	if s == "" {
		return Situation{}, false
	}

	homeNorm := normalizeTeamAbbrev(homeTeam)
	awayNorm := normalizeTeamAbbrev(awayTeam)
	if homeNorm == "" || awayNorm == "" || homeNorm == awayNorm {
		return Situation{}, false
	}

	if possPart, rest, hasDot := strings.Cut(s, "·"); hasDot {
		poss := normalizeTeamAbbrev(possPart)
		if poss != homeNorm && poss != awayNorm {
			return Situation{}, false
		}
		return parseDownDistAndSpot(strings.TrimSpace(rest), poss, homeNorm, awayNorm)
	}

	possPart, spotStr, hasAt := cutAt(s)
	if !hasAt {
		return Situation{}, false
	}
	poss := normalizeTeamAbbrev(possPart)
	if poss != homeNorm && poss != awayNorm {
		return Situation{}, false
	}
	yardsToGoal, ok := parseFieldSpot(spotStr, poss, homeNorm, awayNorm)
	if !ok {
		return Situation{}, false
	}
	return Situation{
		Possession:  poss,
		YardsToGoal: yardsToGoal,
	}, true
}

func parseDownDistAndSpot(rest, poss, homeNorm, awayNorm string) (Situation, bool) {
	downDistStr, spotStr, hasAt := cutAt(rest)
	if !hasAt {
		return Situation{}, false
	}
	yardsToGoal, ok := parseFieldSpot(spotStr, poss, homeNorm, awayNorm)
	if !ok {
		return Situation{}, false
	}

	downStr, distStr, hasAmp := strings.Cut(downDistStr, "&")
	if !hasAmp {
		return Situation{}, false
	}
	down, ok := parseDown(downStr)
	if !ok {
		return Situation{}, false
	}

	dist, isGoal, ok := parseDistance(distStr, yardsToGoal)
	if !ok {
		return Situation{}, false
	}

	return Situation{
		Possession:  poss,
		Down:        down,
		Distance:    dist,
		YardsToGoal: yardsToGoal,
		IsGoal:      isGoal,
	}, true
}

func cutAt(s string) (before, after string, ok bool) {
	idx := strings.Index(strings.ToLower(s), " at ")
	if idx < 0 {
		return "", "", false
	}
	return strings.TrimSpace(s[:idx]), strings.TrimSpace(s[idx+4:]), true
}

func parseDown(s string) (int, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "1st":
		return 1, true
	case "2nd":
		return 2, true
	case "3rd":
		return 3, true
	case "4th":
		return 4, true
	default:
		return 0, false
	}
}

func parseDistance(s string, yardsToGoal int) (dist int, isGoal, ok bool) {
	d := strings.ToLower(strings.TrimSpace(s))
	switch d {
	case "goal":
		return yardsToGoal, true, true
	case "inches":
		return 1, false, true
	default:
		n, err := strconv.Atoi(d)
		if err != nil || n <= 0 {
			return 0, false, false
		}
		return n, false, true
	}
}

func parseFieldSpot(spot, poss, homeNorm, awayNorm string) (int, bool) {
	fields := strings.Fields(spot)
	if len(fields) == 1 && fields[0] == "50" {
		return 50, true
	}
	if len(fields) != 2 {
		return 0, false
	}

	side := normalizeTeamAbbrev(fields[0])
	yard, err := strconv.Atoi(fields[1])
	if err != nil || yard < 1 || yard > 50 {
		return 0, false
	}

	opp := awayNorm
	if poss == awayNorm {
		opp = homeNorm
	}

	var yardsToGoal int
	switch side {
	case poss:
		yardsToGoal = 100 - yard
	case opp:
		yardsToGoal = yard
	default:
		return 0, false
	}

	if yardsToGoal < 1 || yardsToGoal > 99 {
		return 0, false
	}
	return yardsToGoal, true
}

var firstDownEPTable = [][2]float64{
	{1, 6.2},
	{5, 5.6},
	{10, 5.0},
	{20, 4.2},
	{35, 3.1},
	{50, 2.1},
	{75, 0.8},
	{90, -0.2},
	{99, -1.2},
}

func baseFirstDownEP(yardsToGoal int) float64 {
	y := clamp(float64(yardsToGoal), 1, 99)
	for i := 1; i < len(firstDownEPTable); i++ {
		x0, y0 := firstDownEPTable[i-1][0], firstDownEPTable[i-1][1]
		x1, y1 := firstDownEPTable[i][0], firstDownEPTable[i][1]
		if y <= x1 {
			t := (y - x0) / (x1 - x0)
			return y0 + t*(y1-y0)
		}
	}
	return firstDownEPTable[len(firstDownEPTable)-1][1]
}

// expectedPoints returns the estimated expected points for the possessing team
// given down, distance, and yards to the opponent's end zone.
func expectedPoints(sit Situation) float64 {
	base := baseFirstDownEP(sit.YardsToGoal)
	var ep float64

	switch sit.Down {
	case 0:
		ep = 0.5*(base-neutralDriveEP) + neutralDriveEP
	case 1:
		ep = base
	case 2:
		ep = base - 0.35 - 0.06*clamp(float64(sit.Distance-5), 0, 15)
	case 3:
		ep = base - 0.95 - 0.10*clamp(float64(sit.Distance-4), 0, 16)
	case 4:
		if sit.YardsToGoal <= 35 {
			fgEP := 2.8 - 1.0*clamp(float64(sit.YardsToGoal-15)/20.0, 0, 1)
			goEP := base - 1.6 - 0.12*clamp(float64(sit.Distance-1), 0, 15)
			ep = math.Max(goEP, fgEP)
		} else {
			// Outside FG range: punt / turnover-on-downs value from +0.3 at opp 36 to -1.4 at own 1.
			ep = 0.3 - 1.7*clamp(float64(sit.YardsToGoal-36)/63.0, 0, 1)
		}
	default:
		ep = base
	}

	return clamp(ep, minEP, maxEP)
}

// effectiveRemainingFraction scales down the remaining game fraction in late Q4
// when the leading team can bleed the clock, while remaining linear in Q1-Q3 and OT.
func effectiveRemainingFraction(game *db.Game, baseRemFrac float64, sit Situation, hasSit bool) float64 {
	if game == nil || game.Status != db.GameLive || game.Period == nil || *game.Period != 4 ||
		game.Clock == nil || game.HomeScore == nil || game.AwayScore == nil {
		return baseRemFrac
	}

	clockSec, ok := parseClockSeconds(*game.Clock)
	if !ok || clockSec > 180 {
		return baseRemFrac
	}

	margin := *game.HomeScore - *game.AwayScore
	if margin == 0 {
		return baseRemFrac
	}

	leader := normalizeTeamAbbrev(game.HomeTeam)
	absMargin := margin
	defTimeouts := game.AwayTimeouts
	if margin < 0 {
		leader = normalizeTeamAbbrev(game.AwayTeam)
		absMargin = -margin
		defTimeouts = game.HomeTimeouts
	}
	leaderHasBall := hasSit && sit.Possession == leader

	bleedFactor := 1.0
	switch {
	case absMargin >= 9:
		floor := 0.35
		if leaderHasBall {
			floor = 0.25
		}
		t := clamp((180.0-clockSec)/90.0, 0, 1)
		bleedFactor = 1.0 - t*(1.0-floor)
	case leaderHasBall:
		startSec, endSec := oneScoreBleedWindow(defTimeouts)
		if clockSec <= startSec {
			t := clamp((startSec-clockSec)/(startSec-endSec), 0, 1)
			bleedFactor = 1.0 - t*(1.0-0.30)
		}
	}

	return clamp(baseRemFrac*bleedFactor, minLiveRemFrac, 1.0)
}

func oneScoreBleedWindow(defTimeouts *int) (startSec, endSec float64) {
	if defTimeouts != nil {
		switch *defTimeouts {
		case 0:
			return 120.0, 95.0
		case 1:
			return 95.0, 65.0
		}
	}
	return 75.0, 40.0
}

func isKickoff(game *db.Game, baseRemFrac float64) bool {
	return game != nil &&
		game.Period != nil && *game.Period == 1 &&
		baseRemFrac >= 0.999 &&
		game.HomeScore != nil && *game.HomeScore == 0 &&
		game.AwayScore != nil && *game.AwayScore == 0
}

// marginEPOffset returns the zero-sum expected-points offset for SPREAD and ML:
// +ep when the leg's team has possession, -ep when the opponent has possession,
// and 0 at kickoff or when situation is unavailable.
func marginEPOffset(sit Situation, hasSit, kickoff bool, legTeam string) float64 {
	if !hasSit || kickoff {
		return 0
	}
	teamNorm := normalizeTeamAbbrev(legTeam)
	if teamNorm == "" {
		return 0
	}
	ep := expectedPoints(sit)
	if sit.Possession == teamNorm {
		return ep
	}
	return -ep
}

// totalEPDelta returns the zero-centered expected-points delta for TOTAL markets.
func totalEPDelta(sit Situation, hasSit, kickoff bool) float64 {
	if !hasSit || kickoff {
		return 0
	}
	return clamp(expectedPoints(sit)-neutralDriveEP, -2.0, 4.5)
}

// teamTotalEPDelta returns the zero-centered expected-points delta for TEAM_TOTAL
// when the leg's team has possession, and 0 otherwise.
func teamTotalEPDelta(sit Situation, hasSit, kickoff bool, legTeam string) float64 {
	if !hasSit || kickoff {
		return 0
	}
	teamNorm := normalizeTeamAbbrev(legTeam)
	if teamNorm == "" || sit.Possession != teamNorm {
		return 0
	}
	return clamp(expectedPoints(sit)-neutralDriveEP, -1.5, 4.5)
}

const (
	minScriptMult = 0.75
	maxScriptMult = 1.25
)

// scriptMultiplier returns a game-script multiplier for player props based on
// the player's team margin and regulation period. Base script adjustments are
// bounded to [0.75, 1.25], and Q4 blowouts (|margin| >= 21) apply a starter-pull
// dampener. Returns 1.0 in Q1, OT, or for non-scripted markets.
func scriptMultiplier(market string, teamMargin, period int) float64 {
	var stageWeight float64
	switch period {
	case 1:
		stageWeight = 0.0
	case 2:
		stageWeight = 0.35
	case 3:
		stageWeight = 0.75
	case 4:
		stageWeight = 1.0
	default:
		return 1.0
	}

	m := clamp(float64(teamMargin)/14.0, -1.0, 1.0)
	mult := 1.0

	switch market {
	case "PASS_YDS", "PASS_TDS", "PASS_COMP", "PASS_ATT", "PASS_INT",
		"REC_YDS", "RECEPTIONS", "TARGETS", "LONGEST_REC":
		mult = 1.0 - 0.22*stageWeight*m
	case "RUSH_YDS", "RUSH_ATT", "LONGEST_RUSH":
		mult = 1.0 + 0.22*stageWeight*m
	case "RUSH_REC_YDS", "PASS_RUSH_YDS":
		mult = 1.0
	case "ANYTIME_TD", "RUSH_TDS", "REC_TDS":
		if period == 4 && teamMargin >= 14 {
			mult = 0.85
		}
	case "KICKER_PTS", "FG_MADE", "XP_MADE":
		if period == 4 {
			if teamMargin <= -10 {
				mult = 0.75
			} else if teamMargin >= 1 && teamMargin <= 13 {
				mult = 1.10
			}
		}
	}

	return clamp(mult, minScriptMult, maxScriptMult) * blowoutDampener(market, teamMargin, period)
}

// blowoutDampener scales down remaining Q4 production when a lopsided margin
// makes starter pulls likely. Overtime and Q1-Q3 return 1.0.
func blowoutDampener(market string, teamMargin, period int) float64 {
	if period != 4 {
		return 1.0
	}
	if teamMargin <= -24 {
		return 0.65
	}
	if teamMargin < 21 {
		return 1.0
	}
	switch market {
	case "RUSH_YDS", "RUSH_ATT", "RUSH_REC_YDS", "PASS_RUSH_YDS", "LONGEST_RUSH":
		return 0.60
	case "PASS_YDS", "PASS_TDS", "PASS_COMP", "PASS_ATT", "PASS_INT",
		"REC_YDS", "RECEPTIONS", "TARGETS", "LONGEST_REC",
		"ANYTIME_TD", "RUSH_TDS", "REC_TDS",
		"KICKER_PTS", "FG_MADE", "XP_MADE":
		if teamMargin >= 28 {
			return 0.25
		}
		return 0.40
	default:
		return 1.0
	}
}

// scoringPropBoost returns the situational scoring boost for a player prop when
// the player's team has possession outside of kickoff.
// For ANYTIME_TD and PASS_TDS it returns the proportional red-zone share (rzShare)
// to multiply by lambdaFull; for KICKER_PTS it returns additive expected points.
func scoringPropBoost(market string, sit Situation, hasSit, kickoff bool, playerTeam string) float64 {
	if !hasSit || kickoff || playerTeam == "" || sit.Possession != playerTeam {
		return 0
	}

	switch market {
	case "ANYTIME_TD":
		if sit.YardsToGoal > 20 {
			return 0
		}
		if sit.Down < 1 || sit.Down > 4 || (sit.Down == 4 && sit.Distance > 2) {
			return 0
		}
		t := clamp(float64(20-sit.YardsToGoal)/17.0, 0, 1)
		rzShare := 0.08 + t*(0.24-0.08)
		if sit.Down == 3 {
			rzShare *= 0.5
		}
		return rzShare

	case "PASS_TDS":
		if sit.YardsToGoal > 20 {
			return 0
		}
		if sit.Down < 1 || sit.Down > 4 || (sit.Down == 4 && sit.Distance > 3) {
			return 0
		}
		t := clamp(float64(20-sit.YardsToGoal)/15.0, 0, 1)
		rzShare := 0.06 + t*(0.18-0.06)
		if sit.Down == 3 {
			rzShare *= 0.5
		}
		return rzShare

	case "KICKER_PTS":
		if sit.YardsToGoal > 35 {
			return 0
		}
		t := clamp(float64(35-sit.YardsToGoal)/30.0, 0, 1)
		switch sit.Down {
		case 1, 2, 3:
			return 0.6 + t*(1.3-0.6)
		case 4:
			if sit.Distance >= 2 || sit.YardsToGoal > 5 {
				return 1.8 + t*(2.5-1.8)
			}
			return 0.6 + t*(1.3-0.6)
		default:
			return 0
		}

	default:
		return 0
	}
}
