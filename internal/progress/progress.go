package progress

import (
	"fmt"
	"math"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// State represents the live or settled evaluation state of a leg or slip.
type State string

// The evaluation states a leg or slip can carry.
const (
	StateScheduled   State = "SCHEDULED"
	StateLive        State = "LIVE"
	StateCashed      State = "CASHED"
	StateBusted      State = "BUSTED"
	StatePush        State = "PUSH"
	StateVoid        State = "VOID"
	StateUnavailable State = "UNAVAILABLE"
)

const (
	toneWon      = "won"
	toneOnTrack  = "on_track"
	toneTrailing = "trailing"
	toneLost     = "lost"
	toneNeutral  = "neutral"

	sigmaMargin        = 13.5
	sigmaGameTotal     = 13.5
	sigmaTeamTotal     = 9.5
	downsideYardsSigma = 5.0

	probTrendDeadband = 0.005
	trendUp           = "up"
	trendDown         = "down"
	trendFlat         = "flat"

	paceStartElapsed = 0.25
	paceRampSpan     = 0.50
	maxPaceWeight    = 0.20
	minPaceScale     = 0.40
	maxPaceScale     = 1.80
)

// BarSegment represents a single segment in a segmented progress bar.
type BarSegment struct {
	FillPct float64 // 0..100 fill width within this segment
	Tone    string  // "won", "on_track", "trailing", "lost", "neutral"
}

// LegProgress describes the live or settled progress and hit probability of
// one parlay leg.
type LegProgress struct {
	State           State
	ProgressPct     float64 // 0..100 fill width
	GameProgressPct float64 // 0 (SCHEDULED), (1-remFrac)*100 (LIVE), 100 (FINAL)
	Tone            string  // "won", "on_track", "trailing", "lost", "neutral"
	StatLabel       string  // e.g. "182 / 245.5 yds", "BUF 21-17 (+7.5)"
	PlayerStatLine  string  // e.g. "5 rec, 7 tgt, 68 rec yds · 1 rush, 4 rush yds"
	ClockLabel      string  // e.g. "Q3 8:42", "Halftime", "Final"
	PreGameProb     float64 // 0..1 from FairProb override or parlay.ImpliedProb(leg.Odds)
	LiveProb        float64 // 0..1 updated hit probability
	ProbDelta       float64 // LiveProb - PreGameProb (0 for PUSH/VOID)
	ProbTrend       string  // "up", "down", "flat"
	Counts          bool    // false for PUSH/VOID
	HasLive         bool    // true when live/settled progress UI should show
	Segments        []BarSegment
}

// SlipProgress describes the aggregate live or settled progress and hit
// probability of a parlay slip.
type SlipProgress struct {
	Show           bool
	State          State   // LIVE, CASHED, BUSTED, PUSH, SCHEDULED
	ProgressPct    float64 // 0..100 aggregate fill width
	Tone           string  // "won", "on_track", "trailing", "lost", "neutral"
	Summary        string  // e.g. "2/4 hit · 1 live"
	PreGameProb    float64 // product of counting pre-game implied probs
	LiveProb       float64 // product of counting live probs
	ProbDelta      float64 // LiveProb - PreGameProb
	ProbTrend      string  // "up", "down", "flat"
	HitCount       int
	LiveCount      int
	ScheduledCount int // counting legs still SCHEDULED
	LostCount      int
	TotalCount     int
	Segments       []BarSegment
}

// EvalOptions configures optional overrides for EvaluateLegWithOptions.
type EvalOptions struct {
	// FairProb overrides the pre-game implied probability anchor when strictly
	// within (0, 1). Zero (or out of range) falls back to parlay.ImpliedProb(leg.Odds).
	FairProb float64
}

// EvaluateLeg computes the live or settled progress and hit probability for a
// single leg given its game state and optional ESPN box score.
func EvaluateLeg(leg db.Leg, game *db.Game, box *espn.BoxScore) LegProgress {
	return EvaluateLegWithOptions(leg, game, box, EvalOptions{})
}

// EvaluateLegWithOptions computes the live or settled progress and hit
// probability for a single leg using optional evaluation overrides.
func EvaluateLegWithOptions(leg db.Leg, game *db.Game, box *espn.BoxScore, opts EvalOptions) LegProgress {
	lp := evaluateLeg(leg, game, box, opts)
	lp.PlayerStatLine = playerStatLineForLeg(leg, box)
	lp.GameProgressPct = gameProgressPct(game)
	lp.ProbDelta, lp.ProbTrend = probDeltaAndTrend(lp.PreGameProb, lp.LiveProb, lp.Counts)
	return lp
}

func evaluateLeg(leg db.Leg, game *db.Game, box *espn.BoxScore, opts EvalOptions) LegProgress {
	preProb := parlay.ImpliedProb(leg.Odds)
	if opts.FairProb > 0 && opts.FairProb < 1 {
		preProb = opts.FairProb
	}
	clockLabel := ""
	if game != nil {
		clockLabel = ClockLabel(game.Status, game.Period, game.Clock)
	}

	market := strings.ToUpper(strings.TrimSpace(leg.MarketType))

	if settled, ok := evaluateSettled(leg, market, preProb, clockLabel); ok {
		return settled
	}

	if game == nil || game.Status == db.GameScheduled {
		return LegProgress{
			State:       StateScheduled,
			Tone:        toneNeutral,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    preProb,
			Counts:      true,
			Segments:    uniformSegments(market, leg.Line, 0, toneNeutral),
		}
	}

	if game.Status != db.GameLive {
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	}

	baseRemFrac := RemainingFraction(game.Status, game.Period, game.Clock)
	elapsed := 1.0 - baseRemFrac
	sit, hasSit := parseSituation(game.Situation, game.HomeTeam, game.AwayTeam)
	kickoff := isKickoff(game, baseRemFrac)
	effRemFrac := effectiveRemainingFraction(game, baseRemFrac, sit, hasSit)
	p0 := anchorProb(preProb)

	switch market {
	case "SPREAD":
		epOffset := marginEPOffset(sit, hasSit, kickoff, derefString(leg.Team))
		return evaluateSpread(leg, game, preProb, p0, effRemFrac, epOffset, clockLabel)
	case "ML":
		epOffset := marginEPOffset(sit, hasSit, kickoff, derefString(leg.Team))
		return evaluateMoneyline(leg, game, preProb, p0, effRemFrac, epOffset, clockLabel)
	case "TOTAL":
		epDelta := totalEPDelta(sit, hasSit, kickoff)
		return evaluateTotal(leg, game, preProb, p0, effRemFrac, elapsed, epDelta, clockLabel)
	case "TEAM_TOTAL":
		epDelta := teamTotalEPDelta(sit, hasSit, kickoff, derefString(leg.Team))
		return evaluateTeamTotal(leg, game, preProb, p0, effRemFrac, elapsed, epDelta, clockLabel)
	case "OTHER":
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	default:
		if db.IsPlayerMarket(market) {
			return evaluatePlayerProp(
				market,
				leg,
				game,
				box,
				preProb,
				p0,
				effRemFrac,
				elapsed,
				sit,
				hasSit,
				kickoff,
				clockLabel,
			)
		}
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	}
}

func evaluateSettled(leg db.Leg, market string, preProb float64, clockLabel string) (LegProgress, bool) {
	switch leg.Result {
	case parlay.Won:
		return LegProgress{
			State:       StateCashed,
			ProgressPct: 100,
			Tone:        toneWon,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    1.0,
			Counts:      true,
			HasLive:     true,
			Segments:    uniformSegments(market, leg.Line, 100, toneWon),
		}, true
	case parlay.Lost:
		return LegProgress{
			State:       StateBusted,
			ProgressPct: 0,
			Tone:        toneLost,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    0.0,
			Counts:      true,
			HasLive:     true,
			Segments:    uniformSegments(market, leg.Line, 100, toneLost),
		}, true
	case parlay.Push:
		return LegProgress{
			State:       StatePush,
			ProgressPct: 0,
			Tone:        toneNeutral,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    0.0,
			Counts:      false,
			HasLive:     true,
			Segments:    uniformSegments(market, leg.Line, 0, toneNeutral),
		}, true
	case parlay.Void:
		return LegProgress{
			State:       StateVoid,
			ProgressPct: 0,
			Tone:        toneNeutral,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    0.0,
			Counts:      false,
			HasLive:     true,
			Segments:    uniformSegments(market, leg.Line, 0, toneNeutral),
		}, true
	default:
		return LegProgress{}, false
	}
}

func unavailableLeg(market string, line *float64, preProb float64, clockLabel string) LegProgress {
	return LegProgress{
		State:       StateUnavailable,
		Tone:        toneNeutral,
		ClockLabel:  clockLabel,
		PreGameProb: preProb,
		LiveProb:    preProb,
		Counts:      true,
		Segments:    uniformSegments(market, line, 0, toneNeutral),
	}
}

func evaluateSpread(leg db.Leg, game *db.Game, preProb, p0, remFrac, epOffset float64, clockLabel string) LegProgress {
	if leg.Line == nil {
		return unavailableLeg("SPREAD", nil, preProb, clockLabel)
	}
	team := derefString(leg.Team)
	teamScore, oppScore, ok := teamScores(team, game)
	if !ok {
		return unavailableLeg("SPREAD", leg.Line, preProb, clockLabel)
	}

	line := *leg.Line
	liveProb := marginLiveProb(float64(teamScore-oppScore), line, epOffset, p0, remFrac)
	tone := liveTone(liveProb, p0)
	pct := liveProb * 100
	statLabel := fmt.Sprintf(
		"%s %d-%d (%s)",
		strings.ToUpper(strings.TrimSpace(team)),
		teamScore,
		oppScore,
		formatSignedFloat(line),
	)
	return LegProgress{
		State:       StateLive,
		ProgressPct: pct,
		Tone:        tone,
		StatLabel:   statLabel,
		ClockLabel:  clockLabel,
		PreGameProb: preProb,
		LiveProb:    liveProb,
		Counts:      true,
		HasLive:     true,
		Segments:    []BarSegment{{FillPct: clamp(pct, 0, 100), Tone: tone}},
	}
}

func evaluateMoneyline(
	leg db.Leg,
	game *db.Game,
	preProb, p0, remFrac, epOffset float64,
	clockLabel string,
) LegProgress {
	team := derefString(leg.Team)
	teamScore, oppScore, ok := teamScores(team, game)
	if !ok {
		return unavailableLeg("ML", leg.Line, preProb, clockLabel)
	}

	liveProb := marginLiveProb(float64(teamScore-oppScore), 0, epOffset, p0, remFrac)
	tone := liveTone(liveProb, p0)
	pct := liveProb * 100
	return LegProgress{
		State:       StateLive,
		ProgressPct: pct,
		Tone:        tone,
		StatLabel:   fmt.Sprintf("%s %d-%d", strings.ToUpper(strings.TrimSpace(team)), teamScore, oppScore),
		ClockLabel:  clockLabel,
		PreGameProb: preProb,
		LiveProb:    liveProb,
		Counts:      true,
		HasLive:     true,
		Segments:    []BarSegment{{FillPct: clamp(pct, 0, 100), Tone: tone}},
	}
}

func marginLiveProb(rawMargin, line, epOffset, p0, remFrac float64) float64 {
	muFull := -line + sigmaMargin*normInv(p0)
	muRem := muFull * remFrac
	sigmaRem := sigmaMargin * math.Sqrt(remFrac)
	cur := rawMargin + line
	return clamp(normCDF((cur+muRem+epOffset)/sigmaRem), minLiveProb, maxLiveProb)
}

func evaluateTotal(
	leg db.Leg,
	game *db.Game,
	preProb, p0, remFrac, elapsed, epDelta float64,
	clockLabel string,
) LegProgress {
	if leg.Line == nil || game.HomeScore == nil || game.AwayScore == nil {
		return unavailableLeg("TOTAL", leg.Line, preProb, clockLabel)
	}
	side := strings.ToUpper(strings.TrimSpace(derefString(leg.Side)))
	if side != "OVER" && side != "UNDER" {
		return unavailableLeg("TOTAL", leg.Line, preProb, clockLabel)
	}

	cur := float64(*game.HomeScore + *game.AwayScore)
	line := *leg.Line
	statLabel := fmt.Sprintf("%s / %s pts", formatFloat(cur), formatFloat(line))
	return evaluateMonotonicNormalTotal(
		cur,
		line,
		side,
		sigmaGameTotal,
		preProb,
		p0,
		remFrac,
		elapsed,
		1.0,
		epDelta,
		statLabel,
		clockLabel,
	)
}

func evaluateTeamTotal(
	leg db.Leg,
	game *db.Game,
	preProb, p0, remFrac, elapsed, epDelta float64,
	clockLabel string,
) LegProgress {
	if leg.Line == nil {
		return unavailableLeg("TEAM_TOTAL", nil, preProb, clockLabel)
	}
	side := strings.ToUpper(strings.TrimSpace(derefString(leg.Side)))
	if side != "OVER" && side != "UNDER" {
		return unavailableLeg("TEAM_TOTAL", leg.Line, preProb, clockLabel)
	}
	team := derefString(leg.Team)
	teamScore, _, ok := teamScores(team, game)
	if !ok {
		return unavailableLeg("TEAM_TOTAL", leg.Line, preProb, clockLabel)
	}

	cur := float64(teamScore)
	line := *leg.Line
	statLabel := fmt.Sprintf("%s %d / %s pts", strings.ToUpper(strings.TrimSpace(team)), teamScore, formatFloat(line))
	return evaluateMonotonicNormalTotal(
		cur,
		line,
		side,
		sigmaTeamTotal,
		preProb,
		p0,
		remFrac,
		elapsed,
		1.0,
		epDelta,
		statLabel,
		clockLabel,
	)
}

func evaluateMonotonicNormalTotal(
	cur, line float64,
	side string,
	sigmaFull, preProb, p0, remFrac, elapsed, scriptMult, muDelta float64,
	statLabel, clockLabel string,
) LegProgress {
	if cur > line {
		return earlyMonotonicResult(side == "OVER", preProb, statLabel, clockLabel)
	}
	return evaluateNormalOverUnder(
		cur,
		line,
		side,
		sigmaFull,
		preProb,
		p0,
		remFrac,
		elapsed,
		scriptMult,
		muDelta,
		statLabel,
		clockLabel,
	)
}

func earlyMonotonicResult(won bool, preProb float64, statLabel, clockLabel string) LegProgress {
	if won {
		return LegProgress{
			State:       StateCashed,
			ProgressPct: 100,
			Tone:        toneWon,
			StatLabel:   statLabel,
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    1.0,
			Counts:      true,
			HasLive:     true,
			Segments:    []BarSegment{{FillPct: 100, Tone: toneWon}},
		}
	}
	return LegProgress{
		State:       StateBusted,
		ProgressPct: 0,
		Tone:        toneLost,
		StatLabel:   statLabel,
		ClockLabel:  clockLabel,
		PreGameProb: preProb,
		LiveProb:    0.0,
		Counts:      true,
		HasLive:     true,
		Segments:    []BarSegment{{FillPct: 100, Tone: toneLost}},
	}
}

func evaluateNormalOverUnder(
	cur, line float64,
	side string,
	sigmaFull, preProb, p0, remFrac, elapsed, scriptMult, muDelta float64,
	statLabel, clockLabel string,
) LegProgress {
	sigmaRem := sigmaFull * math.Sqrt(remFrac)
	if cur > line {
		// Once a non-monotonic yardage total has already cleared the line,
		// only net negative remaining yards can pull it back under, so cap
		// the remaining standard deviation to a realistic negative-play range.
		sigmaRem = min(sigmaRem, downsideYardsSigma*math.Sqrt(remFrac))
	}
	var liveProb float64
	var progressPct float64

	if side == "OVER" {
		muFull := line + sigmaFull*normInv(p0)
		muEff := blendObservedPace(muFull, cur, elapsed)
		muRem := muEff*remFrac*scriptMult + muDelta
		liveProb = clamp(normCDF((cur+muRem-line)/sigmaRem), minLiveProb, maxLiveProb)
		if line > 0 {
			progressPct = clamp(cur/line*100, 0, 100)
		}
	} else {
		muFull := line - sigmaFull*normInv(p0)
		muEff := blendObservedPace(muFull, cur, elapsed)
		muRem := muEff*remFrac*scriptMult + muDelta
		liveProb = clamp(normCDF((line-cur-muRem)/sigmaRem), minLiveProb, maxLiveProb)
		if line > 0 {
			progressPct = clamp((line-cur)/line*100, 0, 100)
		}
	}

	tone := liveTone(liveProb, p0)
	return LegProgress{
		State:       StateLive,
		ProgressPct: progressPct,
		Tone:        tone,
		StatLabel:   statLabel,
		ClockLabel:  clockLabel,
		PreGameProb: preProb,
		LiveProb:    liveProb,
		Counts:      true,
		HasLive:     true,
		Segments:    []BarSegment{{FillPct: clamp(progressPct, 0, 100), Tone: tone}},
	}
}

// blendObservedPace blends a bounded 0-20% observed-pace estimate into the
// pre-game full-game mean once at least 25% of the game has elapsed.
func blendObservedPace(muFull, cur, elapsed float64) float64 {
	if elapsed < paceStartElapsed || muFull <= 0 {
		return muFull
	}
	obsFull := clamp(cur/elapsed, minPaceScale*muFull, maxPaceScale*muFull)
	w := maxPaceWeight * clamp((elapsed-paceStartElapsed)/paceRampSpan, 0, 1)
	return (1-w)*muFull + w*obsFull
}

func liveTone(liveProb, p0 float64) string {
	if liveProb >= p0 {
		return toneOnTrack
	}
	return toneTrailing
}

func teamScores(team string, game *db.Game) (teamScore, oppScore int, ok bool) {
	if game == nil || game.HomeScore == nil || game.AwayScore == nil {
		return 0, 0, false
	}
	t := normalizeTeamAbbrev(team)
	if t == "" {
		return 0, 0, false
	}
	switch t {
	case normalizeTeamAbbrev(game.HomeTeam):
		return *game.HomeScore, *game.AwayScore, true
	case normalizeTeamAbbrev(game.AwayTeam):
		return *game.AwayScore, *game.HomeScore, true
	default:
		return 0, 0, false
	}
}

func derefString(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func formatFloat(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

func formatSignedFloat(v float64) string {
	if v > 0 {
		return "+" + formatFloat(v)
	}
	return formatFloat(v)
}

func gameProgressPct(game *db.Game) float64 {
	if game == nil {
		return 0
	}
	return clamp((1.0-RemainingFraction(game.Status, game.Period, game.Clock))*100, 0, 100)
}

func probDeltaAndTrend(preProb, liveProb float64, counts bool) (float64, string) {
	if !counts {
		return 0, trendFlat
	}
	delta := liveProb - preProb
	switch {
	case delta > probTrendDeadband:
		return delta, trendUp
	case delta < -probTrendDeadband:
		return delta, trendDown
	default:
		return delta, trendFlat
	}
}
