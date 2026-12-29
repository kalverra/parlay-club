package eval

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"runtime"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const z95 = 1.959963984540054

type pairAccum struct {
	relationship string
	pairs        int
	wonA         int
	wonB         int
	jointHits    int
	expectedSum  float64
	redCodes     map[string]bool
	greenCodes   map[string]bool
}

func (acc *pairAccum) record(wonA, wonB bool, pI, pJ float64, findings []analyzer.LintFinding) {
	acc.pairs++
	if wonA {
		acc.wonA++
	}
	if wonB {
		acc.wonB++
	}
	if wonA && wonB {
		acc.jointHits++
	}
	acc.expectedSum += pI * pJ
	for _, f := range findings {
		switch f.Severity {
		case analyzer.LintRed:
			acc.redCodes[f.Code] = true
		case analyzer.LintGreen:
			acc.greenCodes[f.Code] = true
		}
	}
}

func buildPairDiscovery(slate MarketSlate, minSamples int) PairDiscoverySummary {
	summary, _ := buildPairDiscoveryCtx(context.Background(), slate, minSamples)
	return summary
}

func buildPairDiscoveryCtx(ctx context.Context, slate MarketSlate, minSamples int) (PairDiscoverySummary, error) {
	if minSamples <= 0 {
		minSamples = DefaultMinPairSamples
	}

	accums := make(map[string]*pairAccum)

	for _, g := range slate.Games {
		if err := ctx.Err(); err != nil {
			return PairDiscoverySummary{}, err
		}
		primary := primaryMarketLegs(g.Legs, nil)
		if len(primary) < 2 {
			continue
		}
		favTeam, dogTeam := gameFavDogTeams(g)
		gameMap := map[string]analyzer.Game{g.Game.ID: g.Game}

		for i := range primary {
			for j := i + 1; j < len(primary); j++ {
				legI := primary[i]
				legJ := primary[j]
				pI := legI.Report.Hit.Prob
				pJ := legJ.Report.Hit.Prob
				if !(pI > 0 && pI < 1 && pJ > 0 && pJ < 1) {
					continue
				}

				findings := analyzer.Lint([]analyzer.Leg{legI.Leg, legJ.Leg}, gameMap)
				if hasLintCode(findings, "book_refuses") {
					continue
				}

				archetype, rel, swapped := pairArchetype(legI.Leg, legJ.Leg, favTeam, dogTeam)
				acc := accums[archetype]
				if acc == nil {
					acc = &pairAccum{
						relationship: rel,
						redCodes:     make(map[string]bool),
						greenCodes:   make(map[string]bool),
					}
					accums[archetype] = acc
				}

				wonA := legI.Result == parlay.Won
				wonB := legJ.Result == parlay.Won
				if swapped {
					wonA, wonB = wonB, wonA
				}
				acc.record(wonA, wonB, pI, pJ, findings)
			}
		}
		runtime.Gosched()
	}

	redRows := make([]PairCorrelationRow, 0)
	greenRows := make([]PairCorrelationRow, 0)

	for archetype, acc := range accums {
		if acc.pairs < minSamples || acc.pairs == 0 {
			continue
		}
		n := float64(acc.pairs)
		pHat := float64(acc.jointHits) / n
		indep := (float64(acc.wonA) / n) * (float64(acc.wonB) / n)
		eBar := indep
		if !(eBar > 0 && eBar < 1) {
			eBar = acc.expectedSum / n
		}
		if !(eBar > 0 && eBar < 1) {
			continue
		}

		ciLow, ciHigh := wilsonCI95(pHat, acc.pairs)
		liftLowPct := (ciLow - eBar) * 100
		liftHighPct := (ciHigh - eBar) * 100

		var direction string
		var coveredCodes []string
		switch {
		case liftLowPct > 0:
			direction = "green"
			coveredCodes = sortedMapKeys(acc.greenCodes)
		case liftHighPct < 0:
			direction = "red"
			coveredCodes = sortedMapKeys(acc.redCodes)
		default:
			// 95% confidence interval includes zero.
			continue
		}

		se0 := math.Sqrt(eBar * (1 - eBar) / n)
		zScore := 0.0
		if se0 > 0 {
			zScore = (pHat - eBar) / se0
		}

		row := PairCorrelationRow{
			Archetype:         archetype,
			Direction:         direction,
			Relationship:      acc.relationship,
			Pairs:             acc.pairs,
			JointHits:         acc.jointHits,
			EmpiricalJointPct: pHat * 100,
			ExpectedJointPct:  eBar * 100,
			LiftPct:           (pHat - eBar) * 100,
			LiftCILowPct:      liftLowPct,
			LiftCIHighPct:     liftHighPct,
			ZScore:            zScore,
			CoveredByLinter:   len(coveredCodes) > 0,
			CoveredCodes:      coveredCodes,
		}
		if direction == "red" {
			redRows = append(redRows, row)
		} else {
			greenRows = append(greenRows, row)
		}
	}

	slices.SortFunc(redRows, func(a, b PairCorrelationRow) int {
		if c := cmp.Compare(math.Abs(b.ZScore), math.Abs(a.ZScore)); c != 0 {
			return c
		}
		return cmp.Compare(a.Archetype, b.Archetype)
	})
	slices.SortFunc(greenRows, func(a, b PairCorrelationRow) int {
		if c := cmp.Compare(b.ZScore, a.ZScore); c != 0 {
			return c
		}
		return cmp.Compare(a.Archetype, b.Archetype)
	})

	return PairDiscoverySummary{
		MinSamples:          minSamples,
		EvaluatedArchetypes: len(accums),
		RedCandidates:       redRows,
		GreenCandidates:     greenRows,
	}, nil
}

func wilsonCI95(pHat float64, n int) (low, high float64) {
	if n <= 0 {
		return 0, 1
	}
	nf := float64(n)
	z2 := z95 * z95
	denom := 1 + z2/nf
	center := (pHat + z2/(2*nf)) / denom
	half := (z95 * math.Sqrt((pHat*(1-pHat))/nf+z2/(4*nf*nf))) / denom
	return max(0, center-half), min(1, center+half)
}

func sortedMapKeys(m map[string]bool) []string {
	if len(m) == 0 {
		return nil
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	return keys
}

func gameFavDogTeams(g EvaluatedGame) (favTeam, dogTeam string) {
	for _, leg := range g.Legs {
		if strings.EqualFold(leg.Leg.Market, "SPREAD") && leg.Leg.Line != nil && leg.Leg.Team != "" {
			team := strings.ToUpper(strings.TrimSpace(leg.Leg.Team))
			if *leg.Leg.Line < 0 {
				favTeam = team
			} else if *leg.Leg.Line > 0 {
				dogTeam = team
			}
		}
	}
	if favTeam != "" || dogTeam != "" {
		if favTeam == "" {
			favTeam = otherGameTeam(g.Game, dogTeam)
		}
		if dogTeam == "" {
			dogTeam = otherGameTeam(g.Game, favTeam)
		}
		return favTeam, dogTeam
	}

	bestProb := 0.5
	for _, leg := range g.Legs {
		if strings.EqualFold(leg.Leg.Market, "ML") && leg.Leg.Team != "" && leg.Leg.Odds != 0 {
			team := strings.ToUpper(strings.TrimSpace(leg.Leg.Team))
			if leg.Leg.Odds < 0 && leg.Report.Hit.Prob > bestProb {
				bestProb = leg.Report.Hit.Prob
				favTeam = team
			} else if leg.Leg.Odds > 0 && dogTeam == "" {
				dogTeam = team
			}
		}
	}
	if favTeam != "" && dogTeam == "" {
		dogTeam = otherGameTeam(g.Game, favTeam)
	} else if dogTeam != "" && favTeam == "" {
		favTeam = otherGameTeam(g.Game, dogTeam)
	}
	return favTeam, dogTeam
}

func otherGameTeam(game analyzer.Game, team string) string {
	home := strings.ToUpper(strings.TrimSpace(game.Home))
	away := strings.ToUpper(strings.TrimSpace(game.Away))
	switch strings.ToUpper(strings.TrimSpace(team)) {
	case home:
		return away
	case away:
		return home
	default:
		return ""
	}
}

type legDescriptor struct {
	token string
	tier  int // 0 = team-side (SPREAD/ML), 1 = player/team prop, 2 = game total
	team  string
}

func describeLegForPair(leg analyzer.Leg, favTeam, dogTeam string) legDescriptor {
	market := strings.ToLower(strings.TrimSpace(leg.Market))
	side := strings.ToLower(strings.TrimSpace(leg.Side))
	team := strings.ToUpper(strings.TrimSpace(leg.Team))

	switch market {
	case "spread", "ml":
		prefix := "team"
		switch {
		case team != "" && team == favTeam:
			prefix = "fav"
		case team != "" && team == dogTeam:
			prefix = "dog"
		}
		return legDescriptor{
			token: prefix + "_" + market,
			tier:  0,
			team:  team,
		}
	case "total":
		return legDescriptor{
			token: "total_" + side,
			tier:  2,
			team:  "",
		}
	default:
		return legDescriptor{
			token: market + "_" + side,
			tier:  1,
			team:  team,
		}
	}
}

func pairArchetype(a, b analyzer.Leg, favTeam, dogTeam string) (archetype, relationship string, swapped bool) {
	da := describeLegForPair(a, favTeam, dogTeam)
	db := describeLegForPair(b, favTeam, dogTeam)

	// Canonical order: lower tier first, then lexicographical token.
	if db.tier < da.tier || (db.tier == da.tier && db.token < da.token) {
		da, db = db, da
		swapped = true
	}

	if da.team == "" || db.team == "" {
		return fmt.Sprintf("(%s, %s)", da.token, db.token), "game", swapped
	}
	if da.team == db.team {
		if samePlayer(a, b) {
			return fmt.Sprintf("(%s, same_player_%s)", da.token, db.token), "same_player", swapped
		}
		return fmt.Sprintf("(%s, same_team_%s)", da.token, db.token), "same_team", swapped
	}
	return fmt.Sprintf("(%s, opp_%s)", da.token, db.token), "opp", swapped
}

func hasLintCode(findings []analyzer.LintFinding, code string) bool {
	for _, f := range findings {
		if f.Code == code {
			return true
		}
	}
	return false
}

func legPlayerKey(leg analyzer.Leg) string {
	if leg.PlayerID != "" {
		return "id:" + leg.PlayerID
	}
	if name := db.NormalizePlayerName(leg.PlayerName); name != "" {
		return "name:" + name
	}
	return ""
}

func samePlayer(a, b analyzer.Leg) bool {
	ka := legPlayerKey(a)
	return ka != "" && ka == legPlayerKey(b)
}
