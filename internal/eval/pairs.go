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
	byGame       map[string]sums
	chanceA      []float64
	chanceB      []float64
	coveredCodes map[string]bool
}

func (acc *pairAccum) record(
	gameID string,
	wonA, wonB bool,
	pA, pB float64,
	tokensEqual bool,
	findings []analyzer.LintFinding,
) {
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
	if tokensEqual {
		acc.chanceA = append(acc.chanceA, pA, pB)
		acc.chanceB = append(acc.chanceB, pA, pB)
	} else {
		acc.chanceA = append(acc.chanceA, pA)
		acc.chanceB = append(acc.chanceB, pB)
	}
	gameSums := acc.byGame[gameID]
	gameSums[0]++
	if wonA && wonB {
		gameSums[1]++
	}
	if wonA {
		gameSums[2]++
	}
	if wonB {
		gameSums[3]++
	}
	acc.byGame[gameID] = gameSums

	for _, f := range findings {
		switch f.Severity {
		case analyzer.LintRed, analyzer.LintGreen:
			acc.coveredCodes[f.Code] = true
		}
	}
}

func (acc *pairAccum) totalSums() sums {
	return sums{
		float64(acc.pairs),
		float64(acc.jointHits),
		float64(acc.wonA),
		float64(acc.wonB),
		0,
		0,
	}
}

func pairLiftStat(s sums) (float64, bool) {
	if s[0] <= 0 {
		return 0, false
	}
	n := s[0]
	hitA := s[2] / n
	hitB := s[3] / n
	return s[1]/n - hitA*hitB, true
}

func buildPairDiscoveryCtx(ctx context.Context, slate MarketSlate, opts Options) (PairDiscoverySummary, error) {
	if opts.MinPairSamples <= 0 {
		opts.MinPairSamples = DefaultMinPairSamples
	}
	if opts.MinPairGames <= 0 {
		opts.MinPairGames = DefaultMinPairGames
	}

	accums := make(map[string]*pairAccum)

	for _, g := range slate.Games {
		if err := ctx.Err(); err != nil {
			return PairDiscoverySummary{}, err
		}
		primary := primaryMarketLegs(g.Legs, nil)
		primary = filterPairLegs(primary)
		if len(primary) < 2 {
			continue
		}
		favTeam, dogTeam := gameFavDogTeams(pairLegsFrom(g.Legs), g.Game.Home, g.Game.Away)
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
						byGame:       make(map[string]sums),
						coveredCodes: make(map[string]bool),
					}
					accums[archetype] = acc
				}

				wonA := legI.Result == parlay.Won
				wonB := legJ.Result == parlay.Won
				pA, pB := pI, pJ
				if swapped {
					wonA, wonB = wonB, wonA
					pA, pB = pB, pA
				}
				acc.record(
					g.Game.ID,
					wonA,
					wonB,
					pA,
					pB,
					pairTokensEqual(legI.Leg, legJ.Leg, favTeam, dogTeam),
					findings,
				)
			}
		}
		runtime.Gosched()
	}

	type rawEstimate struct {
		archetype    string
		relationship string
		acc          *pairAccum
		lift         float64
		se           float64
		games        int
	}

	archetypes := make([]string, 0, len(accums))
	for archetype := range accums {
		archetypes = append(archetypes, archetype)
	}
	slices.Sort(archetypes)

	eligible := make([]rawEstimate, 0, len(archetypes))
	for _, archetype := range archetypes {
		acc := accums[archetype]
		if acc.pairs < opts.MinPairSamples {
			continue
		}
		if len(acc.byGame) < opts.MinPairGames {
			continue
		}
		n := float64(acc.pairs)
		hitA := float64(acc.wonA) / n
		hitB := float64(acc.wonB) / n
		if !(hitA > 0 && hitA < 1 && hitB > 0 && hitB < 1) {
			continue
		}
		lift := float64(acc.jointHits)/n - hitA*hitB
		se, games, ok := clusteredErrorWithMin(acc.totalSums(), acc.byGame, pairLiftStat, opts.MinPairGames)
		if !ok {
			continue
		}
		eligible = append(eligible, rawEstimate{
			archetype:    archetype,
			relationship: acc.relationship,
			acc:          acc,
			lift:         lift,
			se:           se,
			games:        games,
		})
	}

	type tauAccum struct {
		liftSquares float64
		seSquares   float64
		n           int
	}
	tauAccums := make(map[string]*tauAccum)
	for _, row := range eligible {
		acc := tauAccums[row.relationship]
		if acc == nil {
			acc = &tauAccum{}
			tauAccums[row.relationship] = acc
		}
		acc.liftSquares += row.lift * row.lift
		acc.seSquares += row.se * row.se
		acc.n++
	}
	tauSquared := make(map[string]float64, len(tauAccums))
	for rel, acc := range tauAccums {
		n := float64(acc.n)
		tauSquared[rel] = math.Max(0, acc.liftSquares/n-acc.seSquares/n)
	}

	estimates := make([]PairEstimate, 0, len(eligible))
	for _, row := range eligible {
		acc := row.acc
		n := float64(acc.pairs)
		hitA := float64(acc.wonA) / n
		hitB := float64(acc.wonB) / n
		tau2 := tauSquared[row.relationship]
		weight := 0.0
		if tau2 > 0 {
			weight = tau2 / (tau2 + row.se*row.se)
		}
		shrunkLift := weight * row.lift
		shrunkSE := row.se * math.Sqrt(weight)

		estimates = append(estimates, PairEstimate{
			Archetype:         row.archetype,
			Relationship:      row.relationship,
			Pairs:             acc.pairs,
			Games:             row.games,
			JointHits:         acc.jointHits,
			EmpiricalJointPct: float64(acc.jointHits) / n * 100,
			ExpectedJointPct:  hitA * hitB * 100,
			LiftPct:           row.lift * 100,
			ShrunkLiftPct:     shrunkLift * 100,
			LiftCILowPct:      (shrunkLift - z95*shrunkSE) * 100,
			LiftCIHighPct:     (shrunkLift + z95*shrunkSE) * 100,
			ChanceA:           chanceRange(acc.chanceA),
			ChanceB:           chanceRange(acc.chanceB),
			CoveredCodes:      sortedMapKeys(acc.coveredCodes),
		})
	}

	slices.SortFunc(estimates, func(a, b PairEstimate) int {
		return cmp.Compare(a.Archetype, b.Archetype)
	})

	return PairDiscoverySummary{
		MinSamples:          opts.MinPairSamples,
		MinGames:            opts.MinPairGames,
		EvaluatedArchetypes: len(estimates),
		SeenArchetypes:      len(accums),
		Estimates:           estimates,
	}, nil
}

// filterPairLegs drops props whose team is still unknown. A game total is the
// only leg allowed to carry no team into pair estimates.
func filterPairLegs(legs []EvaluatedLeg) []EvaluatedLeg {
	out := make([]EvaluatedLeg, 0, len(legs))
	for _, leg := range legs {
		market := strings.ToUpper(strings.TrimSpace(leg.Leg.Market))
		if market != "TOTAL" && strings.TrimSpace(leg.Leg.Team) == "" {
			continue
		}
		out = append(out, leg)
	}
	return out
}

func pairTokensEqual(a, b analyzer.Leg, favTeam, dogTeam string) bool {
	da := describeLegForPair(a, favTeam, dogTeam)
	db := describeLegForPair(b, favTeam, dogTeam)
	return da.token == db.token
}

// RedCandidates returns estimates whose interval clears zero below it,
// strongest shrunk lift first.
func (s PairDiscoverySummary) RedCandidates() []PairEstimate {
	return s.candidates(func(e PairEstimate) bool {
		return e.LiftCIHighPct < 0
	})
}

// GreenCandidates returns estimates whose interval clears zero above it,
// strongest shrunk lift first.
func (s PairDiscoverySummary) GreenCandidates() []PairEstimate {
	return s.candidates(func(e PairEstimate) bool {
		return e.LiftCILowPct > 0
	})
}

func (s PairDiscoverySummary) candidates(keep func(PairEstimate) bool) []PairEstimate {
	out := make([]PairEstimate, 0)
	for _, estimate := range s.Estimates {
		if keep(estimate) {
			out = append(out, estimate)
		}
	}
	slices.SortFunc(out, func(a, b PairEstimate) int {
		if c := cmp.Compare(math.Abs(b.ShrunkLiftPct), math.Abs(a.ShrunkLiftPct)); c != 0 {
			return c
		}
		return cmp.Compare(a.Archetype, b.Archetype)
	})
	return out
}

func chanceRange(values []float64) ChanceRange {
	if len(values) == 0 {
		return ChanceRange{}
	}
	sorted := slices.Clone(values)
	slices.Sort(sorted)
	return ChanceRange{
		LowPct:  percentileSorted(sorted, 0.05) * 100,
		HighPct: percentileSorted(sorted, 0.95) * 100,
	}
}

func percentileSorted(values []float64, q float64) float64 {
	if len(values) == 0 {
		return 0
	}
	if len(values) == 1 {
		return values[0]
	}
	pos := q * float64(len(values)-1)
	lower := int(math.Floor(pos))
	upper := int(math.Ceil(pos))
	if lower == upper {
		return values[lower]
	}
	frac := pos - float64(lower)
	return values[lower]*(1-frac) + values[upper]*frac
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

// PairLeg is the minimal leg view pair naming needs: the leg itself and its
// hit chance, which is 0 when unknown.
type PairLeg struct {
	Leg    analyzer.Leg
	Chance float64
	Alt    bool
}

func pairLegsFrom(legs []EvaluatedLeg) []PairLeg {
	out := make([]PairLeg, len(legs))
	for i, leg := range legs {
		out[i] = PairLeg{Leg: leg.Leg, Chance: leg.Report.Hit.Prob}
	}
	return out
}

func gameFavDogTeams(legs []PairLeg, home, away string) (favTeam, dogTeam string) {
	for _, leg := range legs {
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
			favTeam = otherGameTeam(home, away, dogTeam)
		}
		if dogTeam == "" {
			dogTeam = otherGameTeam(home, away, favTeam)
		}
		return favTeam, dogTeam
	}

	bestProb := 0.5
	for _, leg := range legs {
		if strings.EqualFold(leg.Leg.Market, "ML") && leg.Leg.Team != "" && leg.Leg.Odds != 0 {
			team := strings.ToUpper(strings.TrimSpace(leg.Leg.Team))
			if leg.Leg.Odds < 0 && leg.Chance > bestProb {
				bestProb = leg.Chance
				favTeam = team
			} else if leg.Leg.Odds > 0 && dogTeam == "" {
				dogTeam = team
			}
		}
	}
	if favTeam != "" && dogTeam == "" {
		dogTeam = otherGameTeam(home, away, favTeam)
	} else if dogTeam != "" && favTeam == "" {
		favTeam = otherGameTeam(home, away, dogTeam)
	}
	return favTeam, dogTeam
}

func otherGameTeam(home, away, team string) string {
	home = strings.ToUpper(strings.TrimSpace(home))
	away = strings.ToUpper(strings.TrimSpace(away))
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
