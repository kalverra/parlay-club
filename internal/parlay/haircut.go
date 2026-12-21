package parlay

import "math"

const (
	minSGPHaircutPct = 2.0
	haircutFloatEps  = 1e-9
)

// SGPHaircut compares a sportsbook's same-game parlay odds against straight
// combined decimal odds and reports any meaningful payout cut plus whether a
// profit boost covers it.
type SGPHaircut struct {
	Show            bool
	CutPct          float64
	BoostCovered    bool
	BoostedAmerican int
}

// EvaluateSGPHaircut computes the payout cut percentage between enteredDec
// (the sportsbook's quoted SGP odds) and straightDec (the straight product of
// counting legs). Cuts smaller than 2% set Show=false to ignore minor rounding
// noise across books.
func EvaluateSGPHaircut(enteredDec, straightDec, boostPct float64) SGPHaircut {
	if !(enteredDec > 1 && straightDec > 1) ||
		math.IsInf(enteredDec, 0) || math.IsInf(straightDec, 0) ||
		enteredDec >= straightDec {
		return SGPHaircut{}
	}

	cutPct := (1 - enteredDec/straightDec) * 100
	if cutPct+haircutFloatEps < minSGPHaircutPct {
		return SGPHaircut{}
	}

	out := SGPHaircut{
		Show:   true,
		CutPct: cutPct,
	}
	if boostPct > 0 && !math.IsInf(boostPct, 0) {
		boostedDec := Payout(1, enteredDec, boostPct)
		out.BoostCovered = boostedDec >= straightDec
		out.BoostedAmerican = DecimalToAmerican(boostedDec)
	}
	return out
}
