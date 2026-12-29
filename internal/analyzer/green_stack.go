package analyzer

// IsGreenStackCode reports whether code names one of the five Green stack
// findings: pass-catch, quiet-game, underdog air attack, shootout, or
// clock-drain.
func IsGreenStackCode(code string) bool {
	switch code {
	case lintPassCatchStack, lintQuietGameStack, lintDogPassingStack,
		lintShootoutStack, lintClockDrainStack:
		return true
	default:
		return false
	}
}

// GreenStackShape reports whether legs have the market shape of any Green
// stack finding without running the full construction linter. Legs need unique
// IDs so same-game matching can exclude each anchor.
func GreenStackShape(legs []Leg, games map[string]Game) bool {
	if len(legs) < 2 {
		return false
	}
	if len(passCatchMatches(legs)) > 0 ||
		len(quietGameStackMatches(legs)) > 0 ||
		len(dogPassingMatches(legs)) > 0 {
		return true
	}
	return GreenStackTripleShape(legs, games)
}

// GreenStackTripleShape reports whether legs have the three-leg shape of a
// shootout or clock-drain Green stack.
func GreenStackTripleShape(legs []Leg, games map[string]Game) bool {
	if len(legs) < 3 {
		return false
	}
	return len(shootoutMatches(legs)) > 0 || len(clockDrainMatches(legs, games)) > 0
}
