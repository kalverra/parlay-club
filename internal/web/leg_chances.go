package web

import (
	"context"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/replay"
)

// reviewLegHits maps every reviewed leg's Hit chance by leg ID.
func reviewLegHits(reports []analyzer.LegReport) map[int64]analyzer.HitChance {
	hits := make(map[int64]analyzer.HitChance, len(reports))
	for _, report := range reports {
		hits[report.LegID] = report.Hit
	}
	return hits
}

// resolverLegHits resolves each leg through the shared fair-reference seam.
func resolverLegHits(legs []db.Leg, resolver *analyzer.FairProbResolver) map[int64]analyzer.HitChance {
	hits := make(map[int64]analyzer.HitChance, len(legs))
	for _, leg := range legs {
		hits[leg.ID] = resolver.HitChance(leg)
	}
	return hits
}

// cachedLegSummaries reads a graded slip's replayed leg grades without waiting
// for a cold replay cache.
func cachedLegSummaries(
	ctx context.Context,
	store *db.Store,
	cache *replay.Cache,
	slip db.Slip,
) map[int64]replay.LegReviewSummary {
	if cache == nil || store == nil || slip.Status != db.SlipGraded ||
		slip.GroupID <= 0 || slip.WeekID <= 0 {
		return nil
	}
	week, err := store.WeekByID(ctx, slip.WeekID)
	if err != nil || week.Season <= 0 {
		return nil
	}
	grades, ok := cache.GetCached(slip.GroupID, week.Season)
	if !ok {
		return nil
	}
	return grades.LegSummaries
}

// settledLegHits prefers each leg's replayed pre-kickoff chance and falls back
// to the raw price's implied chance when the cache is cold.
func settledLegHits(
	legs []db.Leg,
	summaries map[int64]replay.LegReviewSummary,
) map[int64]analyzer.HitChance {
	hits := make(map[int64]analyzer.HitChance, len(legs))
	for _, leg := range legs {
		if summary, ok := summaries[leg.ID]; ok {
			hits[leg.ID] = analyzer.HitChanceFromReplay(summary.HitChanceProb, summary.NoVig, leg.Odds)
			continue
		}
		hits[leg.ID] = analyzer.HitChanceFromPrice(leg.Odds)
	}
	return hits
}

// combineLegHitsForOdds multiplies the chances of every counting priced leg
// that makes up a combined price.
func combineLegHitsForOdds(legs []db.Leg, hits map[int64]analyzer.HitChance) analyzer.HitChance {
	chances := make([]analyzer.HitChance, 0, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		if parlay.AmericanToDecimal(leg.Odds) <= 1 {
			continue
		}
		hit, ok := hits[leg.ID]
		if !ok || hit.Percent == "" {
			return analyzer.HitChance{}
		}
		chances = append(chances, hit)
	}
	return analyzer.CombineHitChances(chances)
}

// recordLegChance prefers the replayed chance carried by the Record Book and
// falls back to the stored price's implied chance when it is missing.
func recordLegChance(odds int, hit analyzer.HitChance) analyzer.HitChance {
	if hit.Percent == "" && odds != 0 {
		return analyzer.HitChanceFromPrice(odds)
	}
	return hit
}

// priceChanceFromPrice pairs a stored price with its break-even implied chance.
func priceChanceFromPrice(odds int) PriceChanceView {
	return newPriceChanceView(odds, analyzer.HitChanceFromPrice(odds))
}

// withPreGame keeps a settled pair from reading as a live or final result.
func (v PriceChanceView) withPreGameChance() PriceChanceView {
	if v.Chance == "" {
		return v
	}
	return v.withPreGame()
}

// combineLegViewHits combines the chances on rendered leg views. onlyWon limits
// the product to winning legs for a busted Versus ticket's Hit price.
func combineLegViewHits(legs []LegView, onlyWon bool) analyzer.HitChance {
	chances := make([]analyzer.HitChance, 0, len(legs))
	for _, leg := range legs {
		if onlyWon {
			if parlay.Result(leg.Result) != parlay.Won {
				continue
			}
		} else if !parlay.Result(leg.Result).Counts() {
			continue
		}
		if leg.Hit.Percent == "" {
			return analyzer.HitChance{}
		}
		chances = append(chances, leg.Hit)
	}
	return analyzer.CombineHitChances(chances)
}
