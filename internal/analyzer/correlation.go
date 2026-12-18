package analyzer

// correlationMatch is one correlation predicate hit: the anchor leg and the
// other legs on the slip that move with it. Predicates return matches in slip
// order and always keep the anchor separate from the legs it matches.
type correlationMatch struct {
	Anchor Leg
	Legs   []Leg
}

// all returns the anchor and its matches as one list in slip order.
func (m correlationMatch) all() []Leg {
	return append([]Leg{m.Anchor}, m.Legs...)
}

// sameGameMatches returns the legs in anchor's game, other than anchor itself,
// that keep approves, in slip order. It is the standalone form of
// (*analysis).matching, so predicates can serve both the old warnings and the
// construction linter.
func sameGameMatches(legs []Leg, anchor Leg, keep func(Leg) bool) []Leg {
	var matches []Leg
	for _, leg := range legs {
		if leg.ID == anchor.ID || !sameGame(anchor, leg) {
			continue
		}
		if keep(leg) {
			matches = append(matches, leg)
		}
	}
	return matches
}

// opponentTeam returns the other team in the leg's game, or "" when the leg's
// team is not one of the two.
func opponentTeam(games map[string]Game, leg Leg) string {
	game, ok := games[leg.GameID]
	if !ok {
		return ""
	}
	switch leg.Team {
	case game.Home:
		return game.Away
	case game.Away:
		return game.Home
	default:
		return ""
	}
}

// blowoutPassingMatches finds favorite spreads of a touchdown or more paired
// with a passing or receiving yards over on that same team.
func blowoutPassingMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, spread := range legs {
		if spread.Market != marketSpread || spread.Line == nil || *spread.Line > blowoutSpread {
			continue
		}
		props := sameGameMatches(legs, spread, func(leg Leg) bool {
			return sameTeam(spread, leg) && passOrRecYardsOver(leg)
		})
		if len(props) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: spread, Legs: props})
	}
	return matches
}

// trailingRushMatches finds underdogs that ask for a trailing script paired
// with a rushing over on that same team.
func trailingRushMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, dog := range legs {
		if !trailingUnderdog(dog) {
			continue
		}
		props := sameGameMatches(legs, dog, func(leg Leg) bool {
			return sameTeam(dog, leg) && rushOver(leg)
		})
		if len(props) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: dog, Legs: props})
	}
	return matches
}

// totalContradictionMatches finds a game total under sharing its game with two
// or more legs that need points.
func totalContradictionMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, under := range legs {
		if under.Market != marketTotal || under.Side != sideUnder {
			continue
		}
		qualifiers := sameGameMatches(legs, under, needsPoints)
		if len(qualifiers) < 2 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: under, Legs: qualifiers})
	}
	return matches
}

// totalOverContradictionMatches finds a game total over sharing its game with
// two or more legs that want a quiet passing or scoring game.
func totalOverContradictionMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, over := range legs {
		if over.Market != marketTotal || over.Side != sideOver {
			continue
		}
		qualifiers := sameGameMatches(legs, over, wantsQuietGame)
		if len(qualifiers) < 2 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: over, Legs: qualifiers})
	}
	return matches
}

// quietGameStackMatches finds a passing under paired with one or more same-team
// receiving unders by a different player.
func quietGameStackMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, pass := range legs {
		if (pass.Market != marketPassYds && pass.Market != marketPassTDs) || pass.Side != sideUnder {
			continue
		}
		receivers := sameGameMatches(legs, pass, func(leg Leg) bool {
			return sameTeam(pass, leg) &&
				(leg.Market == marketRecYds || leg.Market == marketReceptions) &&
				leg.Side == sideUnder && !samePlayer(pass, leg)
		})
		if len(receivers) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: pass, Legs: receivers})
	}
	return matches
}

// dogPassingMatches finds big underdog spreads (+6.5 or longer) paired with a
// same-team passing or receiving yards over.
func dogPassingMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, spread := range legs {
		if spread.Market != marketSpread || spread.Line == nil || *spread.Line < dogPassingSpread-lineMatchEpsilon {
			continue
		}
		props := sameGameMatches(legs, spread, func(leg Leg) bool {
			return sameTeam(spread, leg) && passOrRecYardsOver(leg)
		})
		if len(props) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: spread, Legs: props})
	}
	return matches
}

// clockDrainMatches finds a favorite spread, a same-team rushing over, and the
// opponent's team total under: one quiet, run-heavy script wins all three.
func clockDrainMatches(legs []Leg, games map[string]Game) []correlationMatch {
	var matches []correlationMatch
	for _, spread := range legs {
		if !favorite(spread) || spread.Market != marketSpread {
			continue
		}
		opponent := opponentTeam(games, spread)
		if opponent == "" {
			continue
		}
		rush := sameGameMatches(legs, spread, func(leg Leg) bool {
			return sameTeam(spread, leg) && rushOver(leg)
		})
		totals := sameGameMatches(legs, spread, func(leg Leg) bool {
			return leg.Market == marketTeamTotal && leg.Side == sideUnder && leg.Team == opponent
		})
		if len(rush) == 0 || len(totals) == 0 {
			continue
		}
		involved := append(append([]Leg{}, rush...), totals...)
		matches = append(matches, correlationMatch{Anchor: spread, Legs: involved})
	}
	return matches
}

// shootoutMatches finds a passing yards over, a different same-team receiver's
// over, and a game total over: one track meet wins all three.
func shootoutMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, pass := range legs {
		if pass.Market != marketPassYds || pass.Side != sideOver {
			continue
		}
		receivers := sameGameMatches(legs, pass, func(leg Leg) bool {
			return sameTeam(pass, leg) && receivingOver(leg) && !samePlayer(pass, leg)
		})
		if len(receivers) == 0 {
			continue
		}
		totals := sameGameMatches(legs, pass, func(leg Leg) bool {
			return leg.Market == marketTotal && leg.Side == sideOver
		})
		if len(totals) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{
			Anchor: pass,
			Legs:   []Leg{receivers[0], totals[0]},
		})
	}
	return matches
}

// needsPoints reports a leg that wants a high-scoring game.
func needsPoints(leg Leg) bool {
	return leg.Market == marketAnytimeTD || passingOrReceivingOver(leg)
}

// wantsQuietGame reports an under on passing, receiving, or a team total.
// Rushing unders are excluded because pass-heavy shootouts often hit overs
// while rushing goes under.
func wantsQuietGame(leg Leg) bool {
	if leg.Side != sideUnder {
		return false
	}
	switch leg.Market {
	case marketPassYds, marketPassTDs, marketRecYds, marketReceptions, marketTeamTotal:
		return true
	default:
		return false
	}
}
