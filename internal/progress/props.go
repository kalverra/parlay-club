package progress

import (
	"fmt"
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/grader"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

const (
	poissonSearchIters = 20
	maxPoissonLambda   = 20.0
)

type propSpec struct {
	cv        float64
	monotonic bool
	unit      string
}

var propSpecs = map[string]propSpec{
	"PASS_YDS":  {cv: 0.30, monotonic: false, unit: "yds"},
	"PASS_COMP": {cv: 0.25, monotonic: true, unit: "comp"},
	"PASS_ATT":  {cv: 0.22, monotonic: true, unit: "att"},
	// Combined pass+rush yards can move down on sacks/negative rushes, so it is
	// non-monotonic like standalone yardage.
	"PASS_RUSH_YDS": {cv: 0.28, monotonic: false, unit: "yds"},
	"RUSH_YDS":      {cv: 0.45, monotonic: false, unit: "yds"},
	"REC_YDS":       {cv: 0.50, monotonic: false, unit: "yds"},
	// Combined scrimmage yards move up and down with every snap, so they are
	// non-monotonic like standalone yardage but carry slightly less relative
	// variance than either component alone.
	"RUSH_REC_YDS":    {cv: 0.40, monotonic: false, unit: "yds"},
	"RUSH_ATT":        {cv: 0.30, monotonic: true, unit: "att"},
	"LONGEST_RUSH":    {cv: 0.55, monotonic: true, unit: "yds"},
	"RECEPTIONS":      {cv: 0.40, monotonic: true, unit: "rec"},
	"TARGETS":         {cv: 0.35, monotonic: true, unit: "tgts"},
	"LONGEST_REC":     {cv: 0.50, monotonic: true, unit: "yds"},
	"KICKER_PTS":      {cv: 0.45, monotonic: true, unit: "pts"},
	"SACKS":           {cv: 0.70, monotonic: true, unit: "sacks"},
	"SOLO_TACKLES":    {cv: 0.40, monotonic: true, unit: "tkl"},
	"TACKLES_ASSISTS": {cv: 0.35, monotonic: true, unit: "tkl"},
}

var discreteCountUnits = map[string]string{
	"PASS_TDS": "TD",
	"RUSH_TDS": "TD",
	"REC_TDS":  "TD",
	"PASS_INT": "INT",
	"FG_MADE":  "FG",
	"XP_MADE":  "XP",
}

func evaluatePlayerProp(
	market string,
	leg db.Leg,
	game *db.Game,
	box *espn.BoxScore,
	preProb, p0, remFrac, elapsed float64,
	sit Situation,
	hasSit, kickoff bool,
	clockLabel string,
) LegProgress {
	side := strings.ToUpper(strings.TrimSpace(derefString(leg.Side)))
	if market == "ANYTIME_TD" {
		if side == "" {
			side = "YES"
		}
		if side != "YES" && side != "NO" {
			return unavailableLeg(market, leg.Line, preProb, clockLabel)
		}
	} else {
		if leg.Line == nil {
			return unavailableLeg(market, nil, preProb, clockLabel)
		}
		if side != "OVER" && side != "UNDER" {
			return unavailableLeg(market, leg.Line, preProb, clockLabel)
		}
	}

	playerID := strings.TrimSpace(derefString(leg.PlayerID))
	normName := db.NormalizePlayerName(derefString(leg.PlayerName))
	if playerID == "" && normName == "" {
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	}

	if box == nil || !box.HasStats {
		return LegProgress{
			State:       StateLive,
			ProgressPct: 0,
			Tone:        toneNeutral,
			StatLabel:   "Live · stats pending",
			ClockLabel:  clockLabel,
			PreGameProb: preProb,
			LiveProb:    preProb,
			Counts:      true,
			HasLive:     true,
			Segments:    uniformSegments(market, leg.Line, 0, toneNeutral),
		}
	}

	team := derefString(leg.Team)
	if strings.TrimSpace(team) == "" {
		_, team = db.StripPlayerTag(derefString(leg.PlayerName))
	}
	// Absent players in a populated live box score evaluate with 0 stats rather
	// than voiding before the game is final.
	player, found := grader.FindPlayer(box.Players, playerID, normName, team)

	playerTeam := resolvePlayerTeam(leg, player, found, game)
	scriptMult := 1.0
	if !kickoff && game != nil && game.Period != nil {
		if margin, ok := playerTeamMargin(playerTeam, game); ok {
			scriptMult = scriptMultiplier(market, margin, *game.Period)
		}
	}
	boost := scoringPropBoost(market, sit, hasSit, kickoff, playerTeam)

	if market == "ANYTIME_TD" {
		return evaluateAnytimeTD(player, leg.Line, side, preProb, p0, remFrac, scriptMult, boost, clockLabel)
	}
	if unit, ok := discreteCountUnits[market]; ok {
		cur, ok := grader.PlayerMarketStat(market, player)
		if !ok {
			return unavailableLeg(market, leg.Line, preProb, clockLabel)
		}
		return evaluateDiscreteCountProp(
			market,
			cur,
			*leg.Line,
			unit,
			side,
			preProb,
			p0,
			remFrac,
			scriptMult,
			boost,
			clockLabel,
		)
	}

	spec, ok := propSpecs[market]
	if !ok {
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	}
	cur, ok := grader.PlayerMarketStat(market, player)
	if !ok {
		return unavailableLeg(market, leg.Line, preProb, clockLabel)
	}

	line := *leg.Line
	statLabel := fmt.Sprintf("%s / %s %s", formatFloat(cur), formatFloat(line), spec.unit)
	sigmaFull := spec.cv * math.Max(line, 1.0)
	muDelta := 0.0
	if market == "KICKER_PTS" {
		muDelta = boost
	}
	var lp LegProgress
	if spec.monotonic {
		lp = evaluateMonotonicNormalTotal(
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
	} else {
		lp = evaluateNormalOverUnder(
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
	if unit, ok := propSegmentUnit(market, line); ok {
		lp.Segments = buildPropSegments(cur, line, side, lp.Tone, unit)
	}
	return lp
}

func resolvePlayerTeam(leg db.Leg, player espn.PlayerBoxStats, found bool, game *db.Game) string {
	if game == nil {
		return ""
	}
	homeNorm := normalizeTeamAbbrev(game.HomeTeam)
	awayNorm := normalizeTeamAbbrev(game.AwayTeam)
	if homeNorm == "" || awayNorm == "" {
		return ""
	}

	_, tagTeam := db.StripPlayerTag(derefString(leg.PlayerName))
	candidates := []string{derefString(leg.Team)}
	if found {
		candidates = append(candidates, player.TeamAbbrev)
	}
	candidates = append(candidates, tagTeam)

	for _, c := range candidates {
		norm := normalizeTeamAbbrev(c)
		if norm != "" && (norm == homeNorm || norm == awayNorm) {
			return norm
		}
	}
	return ""
}

func playerTeamMargin(playerTeam string, game *db.Game) (int, bool) {
	if playerTeam == "" || game == nil || game.HomeScore == nil || game.AwayScore == nil {
		return 0, false
	}
	switch playerTeam {
	case normalizeTeamAbbrev(game.HomeTeam):
		return *game.HomeScore - *game.AwayScore, true
	case normalizeTeamAbbrev(game.AwayTeam):
		return *game.AwayScore - *game.HomeScore, true
	default:
		return 0, false
	}
}

func evaluateAnytimeTD(
	player espn.PlayerBoxStats,
	line *float64,
	side string,
	preProb, p0, remFrac, scriptMult, rzShare float64,
	clockLabel string,
) LegProgress {
	curTDs := grader.AnytimeTDCount(player)
	target := db.TDTarget(line)
	statLabel := fmt.Sprintf("%d TD", curTDs)
	if target >= 2 {
		statLabel = fmt.Sprintf("%d / %d TD", curTDs, target)
	}
	if curTDs >= target {
		lp := earlyMonotonicResult(side == "YES", preProb, statLabel, clockLabel)
		if target >= 2 {
			lp.Segments = uniformSegments("ANYTIME_TD", line, 100, lp.Tone)
		}
		return lp
	}

	p0Yes := p0
	if side == "NO" {
		p0Yes = 1.0 - p0
	}
	var pYes float64
	if target == 1 {
		lambdaFull := -math.Log(1.0 - p0Yes)
		lambdaRem := lambdaFull*remFrac*scriptMult + rzShare*lambdaFull
		pYes = 1.0 - math.Exp(-lambdaRem)
	} else {
		lambdaFull := solvePoissonLambda(target, p0Yes)
		lambdaRem := lambdaFull*remFrac*scriptMult + rzShare*lambdaFull
		pYes = poissonTail(target-curTDs, lambdaRem)
	}

	var liveProb float64
	var progressPct float64
	if side == "YES" {
		liveProb = clamp(pYes, minLiveProb, maxLiveProb)
		if target >= 2 {
			progressPct = clamp(float64(curTDs)/float64(target)*100, 0, 100)
		}
	} else {
		liveProb = clamp(1.0-pYes, minLiveProb, maxLiveProb)
		if target >= 2 {
			progressPct = clamp(float64(target-curTDs)/float64(target)*100, 0, 100)
		} else {
			progressPct = 100
		}
	}

	tone := liveTone(liveProb, p0)
	segs := []BarSegment{{FillPct: clamp(progressPct, 0, 100), Tone: tone}}
	if target >= 2 {
		segs = buildPropSegments(float64(curTDs), float64(target)-0.5, "OVER", tone, 1)
	}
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
		Segments:    segs,
	}
}

func evaluateDiscreteCountProp(
	market string,
	cur, line float64,
	unit, side string,
	preProb, p0, remFrac, scriptMult, rzShare float64,
	clockLabel string,
) LegProgress {
	statLabel := fmt.Sprintf("%s / %s %s", formatFloat(cur), formatFloat(line), unit)
	if cur > line {
		lp := earlyMonotonicResult(side == "OVER", preProb, statLabel, clockLabel)
		lp.Segments = uniformSegments(market, &line, 100, lp.Tone)
		return lp
	}

	var liveProb float64
	var progressPct float64

	if side == "OVER" {
		kFull := max(int(math.Floor(line))+1, 1)
		lambdaFull := solvePoissonLambda(kFull, p0)
		needed := int(math.Floor(line-cur)) + 1
		lambdaRem := lambdaFull*remFrac*scriptMult + rzShare*lambdaFull
		liveProb = clamp(poissonTail(needed, lambdaRem), minLiveProb, maxLiveProb)
		if line > 0 {
			progressPct = clamp(cur/line*100, 0, 100)
		}
	} else {
		kFull := max(int(math.Ceil(line)), 1)
		lambdaFull := solvePoissonLambda(kFull, 1.0-p0)
		needed := int(math.Ceil(line - cur))
		lambdaRem := lambdaFull*remFrac*scriptMult + rzShare*lambdaFull
		liveProb = clamp(1.0-poissonTail(needed, lambdaRem), minLiveProb, maxLiveProb)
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
		Segments:    buildPropSegments(cur, line, side, tone, 1),
	}
}

func propSegmentUnit(market string, line float64) (float64, bool) {
	switch market {
	case "RECEPTIONS", "TARGETS", "PASS_TDS", "RUSH_TDS", "REC_TDS",
		"PASS_INT", "FG_MADE", "XP_MADE", "SACKS", "SOLO_TACKLES", "TACKLES_ASSISTS":
		return 1, true
	case "REC_YDS", "RUSH_YDS", "RUSH_REC_YDS":
		return 10, true
	case "PASS_YDS", "PASS_RUSH_YDS":
		if line >= 250 {
			return 50, true
		}
		return 25, true
	case "RUSH_ATT", "PASS_COMP", "PASS_ATT", "LONGEST_RUSH", "LONGEST_REC":
		return 5, true
	case "KICKER_PTS":
		return 3, true
	default:
		return 0, false
	}
}

func uniformSegments(market string, line *float64, fillPct float64, tone string) []BarSegment {
	count := 1
	if market == "ANYTIME_TD" {
		count = db.TDTarget(line)
	} else if line != nil && *line > 0 {
		if unit, ok := propSegmentUnit(market, *line); ok {
			count = max(int(math.Ceil(*line/unit)), 1)
		}
	}
	segs := make([]BarSegment, count)
	for i := range segs {
		segs[i] = BarSegment{FillPct: fillPct, Tone: tone}
	}
	return segs
}

func buildPropSegments(cur, line float64, side, liveTone string, unit float64) []BarSegment {
	if line <= 0 || unit <= 0 {
		return []BarSegment{{FillPct: 0, Tone: liveTone}}
	}
	count := max(int(math.Ceil(line/unit)), 1)
	segs := make([]BarSegment, count)

	tone := liveTone
	if side == "UNDER" {
		switch {
		case cur >= line:
			tone = toneLost
		case cur > 0.75*line:
			tone = toneTrailing
		default:
			tone = toneOnTrack
		}
	}

	if cur >= line {
		for i := range segs {
			segs[i] = BarSegment{FillPct: 100, Tone: tone}
		}
		return segs
	}

	for i := range segs {
		segStart := float64(i) * unit
		fill := clamp((cur-segStart)/unit*100, 0, 100)
		segs[i] = BarSegment{FillPct: fill, Tone: tone}
	}
	return segs
}

// solvePoissonLambda solves P(Poisson(lambda) >= k) = targetProb via bounded
// binary search.
func solvePoissonLambda(k int, targetProb float64) float64 {
	lo, hi := 0.0, maxPoissonLambda
	for range poissonSearchIters {
		mid := 0.5 * (lo + hi)
		if poissonTail(k, mid) < targetProb {
			lo = mid
		} else {
			hi = mid
		}
	}
	return 0.5 * (lo + hi)
}

// poissonTail returns P(X >= k) for X ~ Poisson(lambda).
func poissonTail(k int, lambda float64) float64 {
	if k <= 0 {
		return 1.0
	}
	if lambda <= 0 {
		return 0.0
	}
	term := math.Exp(-lambda)
	cdf := term
	for i := 1; i < k; i++ {
		term *= lambda / float64(i)
		cdf += term
	}
	return clamp(1.0-cdf, 0.0, 1.0)
}
