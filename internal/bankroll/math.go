// Package bankroll holds the pure bankroll math and the thin service that
// reconciles one player's private bankroll from SQLite.
package bankroll

import (
	"fmt"
	"math"
	"time"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// balanceEpsilon is the smallest balance delta worth recording as an entry.
const balanceEpsilon = 0.005

// Balance is the reconciled state of one user's private bankroll.
type Balance struct {
	ManualTotal    float64
	SettledWagerPL float64
	InPlay         float64
	TotalBalance   float64
	Available      float64
	UnpricedWins   int
}

// IsTracked reports whether wager was logged at or after trackedSince. Wagers
// from before bankroll tracking (zero CreatedAt or created before trackedSince)
// never affect the balance or limit windows.
func IsTracked(wager db.BankrollWager, trackedSince time.Time) bool {
	if wager.CreatedAt.IsZero() {
		return false
	}
	if trackedSince.IsZero() {
		return true
	}
	return !wager.CreatedAt.UTC().Before(trackedSince.UTC())
}

// PersonalResult returns the settled result from the user's point of view for a
// wager on a graded slip. Co-Op wagers use the slip result. Versus wagers
// evaluate the user's own legs: any LOST leg loses, all counting legs WON wins,
// and all pushed or voided legs push. Zero legs or ungraded legs return
// ok=false so they are ignored.
func PersonalResult(wager db.BankrollWager) (parlay.Result, bool) {
	if wager.Mode.IsVersus() {
		return versusPersonalResult(wager.OwnLegs)
	}
	switch wager.Result {
	case parlay.Won, parlay.Lost, parlay.Push, parlay.Void:
		return wager.Result, true
	default:
		return "", false
	}
}

func versusPersonalResult(legs []db.Leg) (parlay.Result, bool) {
	if len(legs) == 0 {
		return "", false
	}
	won := 0
	for _, leg := range legs {
		switch leg.Result {
		case parlay.Lost:
			return parlay.Lost, true
		case parlay.Won:
			won++
		case parlay.Push, parlay.Void:
		default:
			return "", false
		}
	}
	if won == 0 {
		return parlay.Push, true
	}
	return parlay.Won, true
}

// ComputeBalance reconciles manual entries and tracked wagers into total and
// available balances. Settled wagers on graded slips move into total balance
// through their exact WagerPL; open and locked wagers hold their total outlay
// in play until the slip grades.
func ComputeBalance(
	wagers []db.BankrollWager,
	entries []db.BankrollEntry,
	trackedSince time.Time,
) Balance {
	var balance Balance
	for _, entry := range entries {
		balance.ManualTotal += entry.Amount
	}
	for _, wager := range wagers {
		if !IsTracked(wager, trackedSince) {
			continue
		}
		if wager.Status == db.SlipGraded {
			result, ok := PersonalResult(wager)
			if !ok {
				continue
			}
			if result == parlay.Won && wager.Odds == 0 {
				balance.UnpricedWins++
			}
			decimal := parlay.AmericanToDecimal(wager.Odds)
			balance.SettledWagerPL += parlay.WagerPL(
				result,
				wager.Stake,
				decimal,
				wager.BoostPct,
				wager.ProtectionFeePct,
			)
			continue
		}
		balance.InPlay += parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
	}
	balance.TotalBalance = balance.ManualTotal + balance.SettledWagerPL
	balance.Available = balance.TotalBalance - balance.InPlay
	return balance
}

// FormatDollars formats a signed dollar amount compactly: whole dollars when
// cents are .00 ("$10", "-$12"), otherwise two decimals ("$26.40"). Non-finite
// inputs return "".
func FormatDollars(amount float64) string {
	if math.IsNaN(amount) || math.IsInf(amount, 0) {
		return ""
	}
	if amount < 0 {
		return "-" + parlay.FormatDollars(-amount)
	}
	return parlay.FormatDollars(amount)
}

// RoundFriendly rounds a suggested stake to friendly increments: $0.50 below
// $5, $1 from $5 through $50, and $5 above $50. When the available bankroll is
// positive the result is at least min($1, available) and never exceeds
// available; a non-positive available bankroll returns 0.
func RoundFriendly(amount, available float64) float64 {
	if !(available > 0) || math.IsNaN(available) || math.IsInf(available, 0) {
		return 0
	}
	if !(amount > 0) || math.IsNaN(amount) || math.IsInf(amount, 0) {
		amount = 0
	}
	capped := math.Min(amount, available)
	var step float64
	switch {
	case capped < 5:
		step = 0.50
	case capped <= 50:
		step = 1
	default:
		step = 5
	}
	rounded := math.Round(capped/step) * step
	floor := math.Min(1, available)
	if rounded < floor {
		rounded = floor
	}
	if rounded > available {
		rounded = available
	}
	return math.Round(rounded*100) / 100
}

func formatUnits(units float64) string {
	if !(units > 0) || math.IsNaN(units) || math.IsInf(units, 0) {
		return ""
	}
	rounded := math.Round(units*100) / 100
	if math.Abs(rounded*10-math.Round(rounded*10)) < 1e-9 {
		return fmt.Sprintf("%.1fu", rounded)
	}
	return fmt.Sprintf("%.2fu", rounded)
}

func clampFloat(value, low, high float64) float64 {
	return math.Max(low, math.Min(value, high))
}
