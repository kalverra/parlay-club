package eval

import (
	"cmp"
	"math"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// PairState says what the published pair estimates know about one same-game
// pair on a slip.
type PairState string

const (
	// PairLinked means the pair moves together or apart by a clear amount.
	PairLinked PairState = "linked"
	// PairNoLink means the pair was measured and shows no clear link.
	PairNoLink PairState = "no_link"
	// PairNotMeasured means the pair is too unlike anything in the estimates.
	PairNotMeasured PairState = "not_measured"
)

// PairRead is the estimate-backed readout for one same-game pair, with leg IDs
// in slip order.
type PairRead struct {
	A, B            int64
	State           PairState
	ExpectedPct     float64
	LowPct, HighPct float64 // expected plus the lift interval, clamped to 0-100
	ObservedPct     float64 // expected plus the shrunk lift
	Pairs, Games    int
}

// ReadPairs reads every same-game pair on a slip against the published pair
// estimates, using the games' home and away teams to name the side a slip's
// own legs do not. Pairs the linter says books refuse are omitted.
func ReadPairs(legs []PairLeg, games []db.Game, estimates []PairEstimate) []PairRead {
	byArchetype := make(map[string]PairEstimate, len(estimates))
	for _, estimate := range estimates {
		byArchetype[estimate.Archetype] = estimate
	}

	gameByID := make(map[string]analyzer.Game, len(games))
	for _, game := range games {
		gameByID[game.ID] = analyzer.Game{
			ID:   game.ID,
			Home: game.HomeTeam,
			Away: game.AwayTeam,
		}
	}
	byGame := make(map[string][]PairLeg)
	for _, leg := range legs {
		if leg.Leg.GameID == "" {
			continue
		}
		if _, ok := gameByID[leg.Leg.GameID]; !ok {
			gameByID[leg.Leg.GameID] = analyzer.Game{ID: leg.Leg.GameID}
		}
		byGame[leg.Leg.GameID] = append(byGame[leg.Leg.GameID], leg)
	}

	type favDog struct{ fav, dog string }
	teamsByGame := make(map[string]favDog, len(byGame))

	type linkedRead struct {
		read  PairRead
		lifth float64
	}
	var linked []linkedRead
	var noLink, notMeasured []PairRead

	for i := range legs {
		a := legs[i]
		for j := i + 1; j < len(legs); j++ {
			b := legs[j]
			if a.Leg.GameID == "" || a.Leg.GameID != b.Leg.GameID {
				continue
			}
			if hasBookRefuses(analyzer.Lint([]analyzer.Leg{a.Leg, b.Leg}, gameByID)) {
				continue
			}

			read := PairRead{A: a.Leg.ID, B: b.Leg.ID, State: PairNotMeasured}
			if !pairLegsMeasurable(a, b) {
				notMeasured = append(notMeasured, read)
				continue
			}

			teams, ok := teamsByGame[a.Leg.GameID]
			if !ok {
				game := gameByID[a.Leg.GameID]
				teams.fav, teams.dog = slipFavDogTeams(byGame[a.Leg.GameID], game.Home, game.Away)
				teamsByGame[a.Leg.GameID] = teams
			}
			archetype, _, swapped := pairArchetype(a.Leg, b.Leg, teams.fav, teams.dog)
			estimate, ok := byArchetype[archetype]
			if !ok || !chancesInRange(a, b, estimate, swapped) {
				notMeasured = append(notMeasured, read)
				continue
			}

			observed := estimate.ExpectedJointPct + estimate.ShrunkLiftPct
			read.State = pairLinkedState(
				estimate.ShrunkLiftPct,
				estimate.LiftCILowPct,
				estimate.LiftCIHighPct,
				estimate.ExpectedJointPct,
				observed,
			)
			read.ExpectedPct = estimate.ExpectedJointPct
			read.ObservedPct = observed
			read.LowPct = clampPct(estimate.ExpectedJointPct + estimate.LiftCILowPct)
			read.HighPct = clampPct(estimate.ExpectedJointPct + estimate.LiftCIHighPct)
			read.Pairs = estimate.Pairs
			read.Games = estimate.Games
			if read.State == PairLinked {
				linked = append(linked, linkedRead{read: read, lifth: estimate.ShrunkLiftPct})
				continue
			}
			noLink = append(noLink, read)
		}
	}

	slices.SortStableFunc(linked, func(a, b linkedRead) int {
		return cmp.Compare(math.Abs(b.lifth), math.Abs(a.lifth))
	})
	out := make([]PairRead, 0, len(linked)+len(noLink)+len(notMeasured))
	for _, entry := range linked {
		out = append(out, entry.read)
	}
	out = append(out, noLink...)
	out = append(out, notMeasured...)
	return out
}

func slipFavDogTeams(legs []PairLeg, home, away string) (favTeam, dogTeam string) {
	main := make([]PairLeg, 0, len(legs))
	for _, leg := range legs {
		if strings.EqualFold(strings.TrimSpace(leg.Leg.Market), market.Spread) && leg.Alt {
			continue
		}
		main = append(main, leg)
	}
	return gameFavDogTeams(main, home, away)
}

func pairLegsMeasurable(a, b PairLeg) bool {
	return pairLegMeasurable(a) && pairLegMeasurable(b)
}

func pairLegMeasurable(leg PairLeg) bool {
	marketType := strings.ToUpper(strings.TrimSpace(leg.Leg.Market))
	if marketType == "" || marketType == market.Other {
		return false
	}
	if marketType != market.Total && strings.TrimSpace(leg.Leg.Team) == "" {
		return false
	}
	if !(leg.Chance > 0 && leg.Chance < 1) {
		return false
	}
	if marketType == market.Spread && leg.Alt {
		return false
	}
	return true
}

func chancesInRange(a, b PairLeg, estimate PairEstimate, swapped bool) bool {
	chanceA := a.Chance * 100
	chanceB := b.Chance * 100
	if swapped {
		chanceA, chanceB = chanceB, chanceA
	}
	return chanceA >= estimate.ChanceA.LowPct && chanceA <= estimate.ChanceA.HighPct &&
		chanceB >= estimate.ChanceB.LowPct && chanceB <= estimate.ChanceB.HighPct
}

func pairLinkedState(shrunkLift, ciLow, ciHigh, expected, observed float64) PairState {
	clearsZero := ciLow > 0 || ciHigh < 0
	if !clearsZero || math.Abs(shrunkLift) < 2 {
		return PairNoLink
	}
	if math.Round(expected) == math.Round(observed) {
		return PairNoLink
	}
	return PairLinked
}

func clampPct(v float64) float64 {
	return min(max(v, 0), 100)
}
