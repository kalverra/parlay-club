package eval

import (
	"context"
	"math/rand/v2"
	"runtime"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	parlaySampleMinLegs         = 2
	parlaySampleMaxLegs         = 6
	parlayCrossGameWeeklyBudget = 200
	parlaySameGameWeeklyBudget  = 50
	parlayCrossGameMaxAttempts  = parlayCrossGameWeeklyBudget * 8
	parlaySameGameMaxAttempts   = parlaySameGameWeeklyBudget * 10
)

var parlayGradeOrder = []string{"A", "B", "C", "D", "F"}

type indexedLeg struct {
	idx int
	leg EvaluatedLeg
}

type slipKey [parlaySampleMaxLegs]int

func makeSlipKey(legs []indexedLeg) slipKey {
	var key slipKey
	for i := range key {
		key[i] = -1
	}
	for i, l := range legs {
		key[i] = l.idx
	}
	slices.Sort(key[:len(legs)])
	return key
}

type parlayGradeAccum struct {
	grade       string
	slips       int
	won         int
	lost        int
	payoutSum   float64
	holdSum     float64
	holdSamples int
	unitsPL     float64
}

func (a *parlayGradeAccum) add(legs []EvaluatedLeg, hold float64) {
	won := true
	payout := 1.0
	for _, leg := range legs {
		if leg.Result != parlay.Won {
			won = false
		}
		payout *= leg.DecimalOdds
	}

	res := parlay.Lost
	if won {
		res = parlay.Won
		a.won++
	} else {
		a.lost++
	}

	a.slips++
	a.payoutSum += payout
	a.unitsPL += parlay.Units(res, payout)

	if hold > 0 {
		a.holdSum += hold * 100
		a.holdSamples++
	}
}

func (a *parlayGradeAccum) finish() ParlayGradeRow {
	row := ParlayGradeRow{
		Grade:       a.grade,
		Slips:       a.slips,
		WonSlips:    a.won,
		LostSlips:   a.lost,
		HoldSamples: a.holdSamples,
		UnitsPL:     a.unitsPL,
	}
	if a.slips > 0 {
		n := float64(a.slips)
		row.HitPct = 100 * float64(a.won) / n
		row.AvgPayoutDecimal = a.payoutSum / n
		row.ROIPct = 100 * a.unitsPL / n
	}
	if a.holdSamples > 0 {
		row.AvgTicketHoldPct = a.holdSum / float64(a.holdSamples)
	}
	return row
}

// buildParlayGradeSummaryCtx deterministically samples 2-6 leg cross-game and
// same-game parlays per week, grades each using precomputed leg reports and
// holds, and settles them by A-F Parlay grade.
func buildParlayGradeSummaryCtx(ctx context.Context, slate MarketSlate) (ParlayGradeSummary, error) {
	weeks := groupWeeks(slate)

	accums := make(map[string]*parlayGradeAccum, len(parlayGradeOrder))
	for _, g := range parlayGradeOrder {
		accums[g] = &parlayGradeAccum{grade: g}
	}

	sampledWeeks := make(map[weekKey]bool, len(weeks))
	sampledGames := make(map[string]bool, len(slate.Games))
	sampledSlips := 0

	for _, week := range weeks {
		if err := ctx.Err(); err != nil {
			return ParlayGradeSummary{}, err
		}
		//nolint:gosec // Deterministic seeded PRNG required for reproducible synthetic parlay sampling.
		rng := rand.New(rand.NewPCG(uint64(max(week.key.season, 0)), uint64(max(week.key.weekNum, 0))))
		indexedByGame := indexWeekPrimaryLegs(week)

		for k := parlaySampleMinLegs; k <= parlaySampleMaxLegs; k++ {
			if err := ctx.Err(); err != nil {
				return ParlayGradeSummary{}, err
			}
			slips := sampleCrossGameParlays(rng, week, indexedByGame, k)
			slips = append(slips, sampleSameGameParlays(rng, week, indexedByGame, k)...)

			for _, slip := range slips {
				letter, hold, ok := gradeSampledParlay(slip, week.gamesMap)
				if !ok {
					continue
				}
				acc, ok := accums[letter]
				if !ok {
					continue
				}
				acc.add(slip, hold)
				sampledSlips++
				sampledWeeks[week.key] = true
				for _, leg := range slip {
					sampledGames[leg.GameID] = true
				}
			}
		}
		runtime.Gosched()
	}

	rows := make([]ParlayGradeRow, 0, len(parlayGradeOrder))
	for _, g := range parlayGradeOrder {
		rows = append(rows, accums[g].finish())
	}

	return ParlayGradeSummary{
		WeeksEvaluated: len(sampledWeeks),
		UniqueGames:    len(sampledGames),
		SampledSlips:   sampledSlips,
		Rows:           rows,
	}, nil
}

func gradeSampledParlay(slip []EvaluatedLeg, gamesMap map[string]analyzer.Game) (letter string, hold float64, ok bool) {
	rawLegs := make([]analyzer.Leg, len(slip))
	gradedSum := 0
	gradedCount := 0
	pricedCount := 0
	combinedDecimal := 1.0
	for i, leg := range slip {
		rawLegs[i] = leg.Leg
		report := leg.Report
		if report.Value.Tag == "" {
			if game, hasGame := gamesMap[leg.GameID]; hasGame &&
				(len(game.Sharp) > 0 || len(game.SharpByLine) > 0 || len(game.Quotes) > 0) {
				report = analyzer.GradeLeg(leg.Leg, game, true)
			}
		}
		if report.Value.Tag != "" {
			gradedSum += report.Value.Score
			gradedCount++
		}
		decimal := leg.DecimalOdds
		if decimal <= 1 {
			decimal = parlay.AmericanToDecimal(leg.Leg.Odds)
		}
		if decimal > 1 {
			combinedDecimal *= decimal
			pricedCount++
		}
	}
	if gradedCount == 0 {
		return "", 0, false
	}

	redCount := 0
	for _, f := range analyzer.Lint(rawLegs, gamesMap) {
		if f.Severity == analyzer.LintRed {
			redCount++
		}
	}
	hold = ticketHoldPctFromLegs(slip)
	score := analyzer.ScoreParlay(gradedSum, gradedCount, pricedCount, combinedDecimal, hold, redCount)
	return analyzer.ParlayLetter(score), hold, true
}

func indexWeekPrimaryLegs(week weekSlate) map[string][]indexedLeg {
	out := make(map[string][]indexedLeg, len(week.games))
	nextIdx := 0
	for _, g := range week.games {
		legs := week.primary[g.Game.ID]
		if len(legs) == 0 {
			continue
		}
		indexed := make([]indexedLeg, len(legs))
		for i, leg := range legs {
			indexed[i] = indexedLeg{idx: nextIdx, leg: leg}
			nextIdx++
		}
		out[g.Game.ID] = indexed
	}
	return out
}

func sampleCrossGameParlays(
	rng *rand.Rand,
	week weekSlate,
	indexedByGame map[string][]indexedLeg,
	legCount int,
) [][]EvaluatedLeg {
	eligibleGames := make([][]indexedLeg, 0, len(week.games))
	for _, g := range week.games {
		if legs := indexedByGame[g.Game.ID]; len(legs) > 0 {
			eligibleGames = append(eligibleGames, legs)
		}
	}
	if len(eligibleGames) < legCount {
		return nil
	}

	gamePerm := make([]int, len(eligibleGames))
	for i := range gamePerm {
		gamePerm[i] = i
	}

	seen := make(map[slipKey]bool, parlayCrossGameWeeklyBudget)
	slips := make([][]EvaluatedLeg, 0, parlayCrossGameWeeklyBudget)
	picked := make([]indexedLeg, legCount)

	for attempt := 0; attempt < parlayCrossGameMaxAttempts && len(slips) < parlayCrossGameWeeklyBudget; attempt++ {
		for i := range legCount {
			j := i + rng.IntN(len(gamePerm)-i)
			gamePerm[i], gamePerm[j] = gamePerm[j], gamePerm[i]
			gameLegs := eligibleGames[gamePerm[i]]
			picked[i] = gameLegs[rng.IntN(len(gameLegs))]
		}

		key := makeSlipKey(picked)
		if seen[key] {
			continue
		}
		seen[key] = true

		slip := make([]EvaluatedLeg, legCount)
		for i, l := range picked {
			slip[i] = l.leg
		}
		slips = append(slips, slip)
	}
	return slips
}

func sampleSameGameParlays(
	rng *rand.Rand,
	week weekSlate,
	indexedByGame map[string][]indexedLeg,
	legCount int,
) [][]EvaluatedLeg {
	eligibleGames := make([][]indexedLeg, 0, len(week.games))
	maxLegs := 0
	for _, g := range week.games {
		if legs := indexedByGame[g.Game.ID]; len(legs) >= legCount {
			eligibleGames = append(eligibleGames, legs)
			if len(legs) > maxLegs {
				maxLegs = len(legs)
			}
		}
	}
	if len(eligibleGames) == 0 {
		return nil
	}

	legPerm := make([]int, maxLegs)
	seen := make(map[slipKey]bool, parlaySameGameWeeklyBudget)
	slips := make([][]EvaluatedLeg, 0, parlaySameGameWeeklyBudget)
	picked := make([]indexedLeg, legCount)

	for attempt := 0; attempt < parlaySameGameMaxAttempts && len(slips) < parlaySameGameWeeklyBudget; attempt++ {
		gameLegs := eligibleGames[rng.IntN(len(eligibleGames))]
		n := len(gameLegs)
		for i := range n {
			legPerm[i] = i
		}
		for i := range legCount {
			j := i + rng.IntN(n-i)
			legPerm[i], legPerm[j] = legPerm[j], legPerm[i]
			picked[i] = gameLegs[legPerm[i]]
		}

		if !validSameGameCombo(picked) {
			continue
		}

		key := makeSlipKey(picked)
		if seen[key] {
			continue
		}
		seen[key] = true

		slip := make([]EvaluatedLeg, legCount)
		for i, l := range picked {
			slip[i] = l.leg
		}
		slips = append(slips, slip)
	}
	return slips
}

func validSameGameCombo(legs []indexedLeg) bool {
	for i := range legs {
		for j := i + 1; j < len(legs); j++ {
			if legs[i].idx == legs[j].idx || sameGameOpposingLegs(legs[i].leg, legs[j].leg) {
				return false
			}
		}
	}
	return true
}

func sameGameOpposingLegs(a, b EvaluatedLeg) bool {
	if a.GameID != b.GameID {
		return false
	}
	mktA := strings.ToUpper(strings.TrimSpace(a.Leg.Market))
	mktB := strings.ToUpper(strings.TrimSpace(b.Leg.Market))
	if mktA != mktB {
		return false
	}

	switch mktA {
	case "SPREAD", "ML", "TOTAL":
		return true
	case "TEAM_TOTAL":
		return strings.EqualFold(strings.TrimSpace(a.Leg.Team), strings.TrimSpace(b.Leg.Team))
	default:
		playerA := normalizedLegPlayer(a.Leg)
		playerB := normalizedLegPlayer(b.Leg)
		if playerA != "" || playerB != "" {
			return playerA == playerB
		}
		return strings.EqualFold(strings.TrimSpace(a.Leg.Team), strings.TrimSpace(b.Leg.Team))
	}
}

func normalizedLegPlayer(leg analyzer.Leg) string {
	if leg.PlayerID != "" {
		return leg.PlayerID
	}
	return db.NormalizePlayerName(leg.PlayerName)
}
