package record

import (
	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/replay"
)

// legHitChance prefers the leg's replayed pre-kickoff chance and falls back to
// the raw price's implied chance when the replay cache has no summary.
func legHitChance(leg db.Leg, grades replay.RecordGrades) analyzer.HitChance {
	if summary, ok := grades.LegSummaries[leg.ID]; ok {
		return analyzer.HitChanceFromReplay(summary.HitChanceProb, summary.NoVig, leg.Odds)
	}
	return analyzer.HitChanceFromPrice(leg.Odds)
}

// matchLegHitChance prefers the replayed chance attached to a Versus match and
// falls back to the leg price's implied chance when it is missing.
func matchLegHitChance(match VersusMemberMatch, leg db.Leg) analyzer.HitChance {
	if hit, ok := match.LegHits[leg.ID]; ok && hit.Percent != "" {
		return hit
	}
	return analyzer.HitChanceFromPrice(leg.Odds)
}

// attachVersusLegHits copies each Versus leg's replayed (or implied fallback)
// chance onto its match history entry.
func attachVersusLegHits(matches map[int64][]VersusMemberMatch, grades replay.RecordGrades) {
	for userID, list := range matches {
		for i := range list {
			hits := make(map[int64]analyzer.HitChance, len(list[i].Legs))
			for _, leg := range list[i].Legs {
				hits[leg.ID] = legHitChance(leg, grades)
			}
			list[i].LegHits = hits
		}
		matches[userID] = list
	}
}
