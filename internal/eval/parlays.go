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

type cutBandAccum struct {
	band        string
	slips       int
	won         int
	lost        int
	payoutSum   float64
	cutSum      float64
	holdSamples int
	unitsPL     float64
}

func (a *cutBandAccum) add(legs []EvaluatedLeg, hold float64) {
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
		a.cutSum += hold * 100
		a.holdSamples++
	}
}

func (a *cutBandAccum) finish() CutBandRow {
	row := CutBandRow{
		Band:        a.band,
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
		row.AvgCutPct = a.cutSum / float64(a.holdSamples)
	}
	return row
}

// buildCutBandSummaryCtx deterministically samples 2-6 leg cross-game and
// same-game parlays per week, totals each ticket's book cut from precomputed
// leg reports and holds, and settles them by cut band.
func buildCutBandSummaryCtx(ctx context.Context, slate MarketSlate) (CutBandSummary, error) {
	weeks := groupWeeks(slate)

	accums := make([]cutBandAccum, len(analyzer.CutBandLabels))
	for i, label := range analyzer.CutBandLabels {
		accums[i] = cutBandAccum{band: label}
	}

	sampledWeeks := make(map[weekKey]bool, len(weeks))
	sampledGames := make(map[string]bool, len(slate.Games))
	sampledSlips := 0

	for _, week := range weeks {
		if err := ctx.Err(); err != nil {
			return CutBandSummary{}, err
		}
		//nolint:gosec // Deterministic seeded PRNG required for reproducible synthetic parlay sampling.
		rng := rand.New(rand.NewPCG(uint64(max(week.key.season, 0)), uint64(max(week.key.weekNum, 0))))
		indexedByGame := indexWeekPrimaryLegs(week)

		for k := parlaySampleMinLegs; k <= parlaySampleMaxLegs; k++ {
			if err := ctx.Err(); err != nil {
				return CutBandSummary{}, err
			}
			slips := sampleCrossGameParlays(rng, week, indexedByGame, k)
			slips = append(slips, sampleSameGameParlays(rng, week, indexedByGame, k)...)

			for _, slip := range slips {
				band, hold, ok := sampleParlayBand(slip, week.gamesMap)
				if !ok {
					continue
				}
				accums[band].add(slip, hold)
				sampledSlips++
				sampledWeeks[week.key] = true
				for _, leg := range slip {
					sampledGames[leg.GameID] = true
				}
			}
		}
		runtime.Gosched()
	}

	rows := make([]CutBandRow, len(accums))
	for i := range accums {
		rows[i] = accums[i].finish()
	}

	return CutBandSummary{
		WeeksEvaluated: len(sampledWeeks),
		UniqueGames:    len(sampledGames),
		SampledSlips:   sampledSlips,
		Rows:           rows,
	}, nil
}

func sampleParlayBand(slip []EvaluatedLeg, gamesMap map[string]analyzer.Game) (band int, hold float64, ok bool) {
	// Counting grades keeps the sampled slip set identical to the old A–F report.
	gradedCount := 0
	for _, leg := range slip {
		report := leg.Report
		if report.Value.Tag == "" {
			if game, hasGame := gamesMap[leg.GameID]; hasGame &&
				(len(game.Sharp) > 0 || len(game.SharpByLine) > 0 || len(game.Quotes) > 0) {
				report = analyzer.GradeLeg(leg.Leg, game, true)
			}
		}
		if report.Value.Tag != "" {
			gradedCount++
		}
	}
	if gradedCount == 0 {
		return 0, 0, false
	}

	hold = ticketHoldPctFromLegs(slip)
	return analyzer.CutBandIndex(max(hold, 0)), hold, true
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
