package eval

import (
	"math"
	"slices"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/signals"
)

const (
	// DefaultMinPromisingSamples is the minimum settled legs before a tier or
	// cue row is marked Enough to interpret without a sparse warning.
	DefaultMinPromisingSamples = 50
	// DefaultMinPromisingGames is the minimum distinct games before a tier or
	// cue row is marked Enough.
	DefaultMinPromisingGames = 15
	// MinConsensusBooks is the minimum distinct named books required before a
	// canonical leg is included in PromisingSummary.
	MinConsensusBooks = 2
)

var promisingTierDefs = []struct {
	key   string
	label string
}{
	{"none", "0 cues (baseline)"},
	{"1", "1 cue"},
	{"2", "2 cues agree"},
	{"3+", "3+ cues agree"},
}

var promisingStoryDefs = []struct {
	key   string
	label string
}{
	{string(signals.StoryBounceBack), "Bounce-back"},
	{string(signals.StoryCoolOff), "Cool-off"},
	{string(signals.StoryNextManUp), "Next man up"},
	{string(signals.StoryDueVolume), "Due for volume"},
	{string(signals.StoryToughSpot), "Tough spot"},
	{string(signals.StoryRedZone), "Red-zone role"},
	{string(signals.StoryEnvFunnel), "Game script"},
}

var promisingCueDefs = []struct {
	key   string
	label string
}{
	{string(signals.CueLastFive), "Last 5"},
	{string(signals.CueUsage), "Usage"},
	{string(signals.CueDefense), "Defense"},
	{string(signals.CueVacated), "Teammate out"},
	{string(signals.CueGameEnv), "Game script"},
	{string(signals.CueRedZone), "Red zone"},
	{string(signals.CueSeparation), "Separation"},
	{string(signals.CueRevenge), "Revenge"},
}

func legToSignalInput(leg analyzer.Leg) signals.LegInput {
	return signals.LegInput{
		Market:     leg.Market,
		Team:       leg.Team,
		Side:       leg.Side,
		Position:   leg.Position,
		PlayerID:   leg.PlayerID,
		PlayerName: leg.PlayerName,
		Line:       leg.Line,
	}
}

func cueKindsToStrings(cues []signals.Cue) []string {
	if len(cues) == 0 {
		return nil
	}
	out := make([]string, len(cues))
	for i, cue := range cues {
		out[i] = string(cue.Kind)
	}
	return out
}

// ScoreLegStatsCues returns the favorable deterministic research cues for a
// canonical leg in fixed order: last_five, usage, defense, vacated, game_env,
// red_zone.
func ScoreLegStatsCues(leg analyzer.Leg, game analyzer.Game, stats analyzer.PlayerStats) []string {
	return cueKindsToStrings(signals.EvaluatePromising(legToSignalInput(leg), game, stats, false).Cues)
}

type promisingAccum struct {
	key      string
	label    string
	n        int
	games    map[string]struct{}
	total    sums
	byGame   map[string]sums
	won      int
	lost     int
	expSum   float64
	brierSum float64
	unitsPL  float64
}

func newPromisingAccum(key, label string) *promisingAccum {
	return &promisingAccum{
		key:    key,
		label:  label,
		games:  make(map[string]struct{}),
		byGame: make(map[string]sums),
	}
}

func (a *promisingAccum) add(leg EvaluatedLeg) {
	if leg.Result != parlay.Won && leg.Result != parlay.Lost {
		return
	}
	a.n++
	outcome := 0.0
	if leg.Result == parlay.Won {
		a.won++
		outcome = 1.0
		if leg.DecimalOdds > 1 {
			a.unitsPL += leg.DecimalOdds - 1
		}
	} else {
		a.lost++
		a.unitsPL--
	}
	prob := leg.Report.Hit.Prob
	a.expSum += prob
	diff := outcome - prob
	a.brierSum += diff * diff

	obs := sums{1, outcome, prob}
	for k := range a.total {
		a.total[k] += obs[k]
	}
	if leg.GameID != "" {
		a.games[leg.GameID] = struct{}{}
		gs := a.byGame[leg.GameID]
		for k := range gs {
			gs[k] += obs[k]
		}
		a.byGame[leg.GameID] = gs
	}
}

func (a *promisingAccum) finish(minSamples, minGames int) PromisingBucketRow {
	gameCount := len(a.games)
	row := PromisingBucketRow{
		Key:     a.key,
		Label:   a.label,
		N:       a.n,
		Games:   gameCount,
		Won:     a.won,
		Lost:    a.lost,
		UnitsPL: roundTo(a.unitsPL, 2),
		Enough:  a.n >= minSamples && gameCount >= minGames,
	}
	if gameCount > 0 {
		row.LegsPerGame = roundTo(float64(a.n)/float64(gameCount), 1)
	}
	if a.n > 0 {
		expPct := (a.expSum / float64(a.n)) * 100
		actPct := (float64(a.won) / float64(a.n)) * 100
		edgePct := actPct - expPct
		row.ExpectedHitPct = roundTo(expPct, 1)
		row.ActualHitPct = roundTo(actPct, 1)
		row.HitEdgePct = roundTo(edgePct, 1)
		row.ROIPct = roundTo((a.unitsPL/float64(a.n))*100, 1)
		row.BrierScore = roundTo(a.brierSum/float64(a.n), 4)
		if row.Enough {
			if se, _, ok := clusteredErrorWithMin(a.total, a.byGame, ticketGapStat, minGames); ok {
				row.HitEdgeLowPct = roundTo(edgePct-z95*se*100, 1)
				row.HitEdgeHighPct = roundTo(edgePct+z95*se*100, 1)
			}
		}
	}
	return row
}

func buildPromisingSummary(legs []EvaluatedLeg) PromisingSummary {
	tiers := make(map[string]*promisingAccum, len(promisingTierDefs))
	for _, def := range promisingTierDefs {
		tiers[def.key] = newPromisingAccum(def.key, def.label)
	}
	stories := make(map[string]*promisingAccum, len(promisingStoryDefs))
	for _, def := range promisingStoryDefs {
		stories[def.key] = newPromisingAccum(def.key, def.label)
	}
	cues := make(map[string]*promisingAccum, len(promisingCueDefs))
	for _, def := range promisingCueDefs {
		cues[def.key] = newPromisingAccum(def.key, def.label)
	}

	for _, leg := range legs {
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		if leg.BookCount > 0 && leg.BookCount < MinConsensusBooks {
			continue
		}
		cueCount := leg.CueCount
		if cueCount == 0 && len(leg.StatsCues) > 0 {
			cueCount = len(leg.StatsCues)
		}
		switch {
		case cueCount <= 0:
			tiers["none"].add(leg)
		case cueCount == 1:
			// Includes 1-cue Bounce-back exceptions so no settled leg disappears from the tier table.
			tiers["1"].add(leg)
		case cueCount == 2:
			if leg.IsPromising {
				tiers["2"].add(leg)
			}
		default:
			if leg.IsPromising {
				tiers["3+"].add(leg)
			}
		}
		if leg.IsPromising && leg.StoryKind != "" {
			if acc, ok := stories[leg.StoryKind]; ok {
				acc.add(leg)
			}
		}
		for _, def := range promisingCueDefs {
			if slices.Contains(leg.StatsCues, def.key) {
				cues[def.key].add(leg)
			}
		}
	}

	tierRows := make([]PromisingBucketRow, 0, len(promisingTierDefs))
	for _, def := range promisingTierDefs {
		tierRows = append(tierRows, tiers[def.key].finish(DefaultMinPromisingSamples, DefaultMinPromisingGames))
	}
	storyRows := make([]PromisingBucketRow, 0, len(promisingStoryDefs))
	for _, def := range promisingStoryDefs {
		storyRows = append(storyRows, stories[def.key].finish(DefaultMinPromisingSamples, DefaultMinPromisingGames))
	}
	cueRows := make([]PromisingBucketRow, 0, len(promisingCueDefs))
	for _, def := range promisingCueDefs {
		cueRows = append(cueRows, cues[def.key].finish(DefaultMinPromisingSamples, DefaultMinPromisingGames))
	}

	return PromisingSummary{
		MinSamples: DefaultMinPromisingSamples,
		MinGames:   DefaultMinPromisingGames,
		Tiers:      tierRows,
		Stories:    storyRows,
		Cues:       cueRows,
	}
}

func roundTo(v float64, decimals int) float64 {
	factor := math.Pow(10, float64(decimals))
	return math.Round(v*factor) / factor
}

func buildPriorTeamEPA(rows []db.NFLverseTeamWeek, beforeWeek int) map[string]*analyzer.TeamDefenseProfile {
	if len(rows) == 0 || beforeWeek <= 1 {
		return nil
	}
	prior := make([]db.NFLverseTeamWeek, 0, len(rows))
	for _, r := range rows {
		if r.WeekNum < beforeWeek {
			prior = append(prior, r)
		}
	}
	if len(prior) == 0 {
		return nil
	}
	return analyzer.BuildTeamDefenseProfiles(prior)
}

func buildPriorPlayerStats(rows []db.NFLversePlayerWeek, beforeWeek int) map[string]analyzer.PlayerStats {
	if len(rows) == 0 || beforeWeek <= 1 {
		return nil
	}
	byPlayer := make(map[string][]db.NFLversePlayerWeek)
	for _, r := range rows {
		if r.WeekNum < beforeWeek && r.ESPNID != "" {
			byPlayer[r.ESPNID] = append(byPlayer[r.ESPNID], r)
		}
	}
	out := make(map[string]analyzer.PlayerStats, len(byPlayer))
	for id, pRows := range byPlayer {
		slices.SortFunc(pRows, func(a, b db.NFLversePlayerWeek) int {
			return b.WeekNum - a.WeekNum // newest first
		})
		games := map[string][]float64{}
		limit := min(len(pRows), 5)
		for _, r := range pRows[:limit] {
			games[market.PassYds] = append(games[market.PassYds], float64(r.PassYds))
			games[market.PassTDs] = append(games[market.PassTDs], float64(r.PassTDs))
			games[market.RushYds] = append(games[market.RushYds], float64(r.RushYds))
			games[market.RushAtt] = append(games[market.RushAtt], float64(r.Carries))
			games[market.RushRecYds] = append(games[market.RushRecYds], float64(r.RushYds+r.RecYds))
			games[market.RecYds] = append(games[market.RecYds], float64(r.RecYds))
			games[market.Receptions] = append(games[market.Receptions], float64(r.Receptions))
			games[market.KickerPts] = append(games[market.KickerPts], float64(r.KickerPts))
		}
		var sepSum float64
		var sepN int
		formerTeams := make(map[string]int)
		for _, r := range pRows {
			if r.NGSAvgSeparation != nil {
				sepSum += *r.NGSAvgSeparation
				sepN++
			}
			if r.Team != "" {
				formerTeams[r.Team]++
			}
		}
		var avgSep float64
		if sepN > 0 {
			avgSep = sepSum / float64(sepN)
		}
		out[id] = analyzer.PlayerStats{
			Games:           games,
			EWMA:            analyzer.BuildPlayerEWMAUsage(pRows),
			AvgSeparation:   avgSep,
			SeparationGames: sepN,
			FormerTeams:     formerTeams,
		}
	}
	return out
}
