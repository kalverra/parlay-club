package slips

import (
	"errors"
	"fmt"
	"math"
	"sort"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

const (
	versusMinPct = 1
	versusMaxPct = 99
	versusTieEps = 1e-9
)

// Errors returned by Versus rule validation.
var (
	// ErrVersusPricedPickRequired is returned when a Hit chance rule is active and
	// a leg has no usable price (such as an unpriced OTHER market).
	ErrVersusPricedPickRequired = errors.New("this Versus slip needs a priced pick to check Hit chance")
	// ErrChanceOutOfRange is returned when a per_leg pick falls outside the
	// slip's configured Hit chance bounds.
	ErrChanceOutOfRange = errors.New("that pick's Hit chance is outside this Versus slip's rules")
	// ErrTicketChanceOutOfRange is returned when a completed Versus ticket's
	// combined Hit chance falls outside the slip's configured bounds.
	ErrTicketChanceOutOfRange = errors.New("your ticket's combined Hit chance is outside this Versus slip's rules")
)

// VersusPreset describes a one-tap Versus Hit chance rule preset.
type VersusPreset struct {
	ID          string
	Name        string
	Description string
	Rules       db.VersusRules
}

// VersusPresets returns the built-in Versus rule presets.
func VersusPresets() []VersusPreset {
	return []VersusPreset{
		{
			ID:          "open",
			Name:        "Open",
			Description: "No Hit chance limit",
			Rules:       db.VersusRules{ChanceRule: db.ChanceRuleNone},
		},
		{
			ID:          "coin_flip",
			Name:        "Coin-Flip Duel",
			Description: "40–60% per leg",
			Rules:       db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(40), MaxPct: new(60)},
		},
		{
			ID:          "no_heavy_chalk",
			Name:        "No Heavy Chalk",
			Description: "≤55% per leg",
			Rules:       db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MaxPct: new(55)},
		},
		{
			ID:          "longshot_shootout",
			Name:        "Longshot Shootout",
			Description: "5–20% ticket",
			Rules:       db.VersusRules{ChanceRule: db.ChanceRuleTicket, MinPct: new(5), MaxPct: new(20)},
		},
	}
}

// VersusRuleSummary formats rules as a short badge string for lobbies, pick
// boards, and Record Book rows.
func VersusRuleSummary(rules db.VersusRules) string {
	if rules.ChanceRule == "" || rules.ChanceRule == db.ChanceRuleNone {
		return "Open"
	}
	scope := "per leg"
	if rules.ChanceRule == db.ChanceRuleTicket {
		scope = "ticket"
	}
	switch {
	case rules.MinPct != nil && rules.MaxPct != nil:
		return fmt.Sprintf("%d–%d%% %s", *rules.MinPct, *rules.MaxPct, scope)
	case rules.MinPct != nil:
		return fmt.Sprintf("≥%d%% %s", *rules.MinPct, scope)
	case rules.MaxPct != nil:
		return fmt.Sprintf("≤%d%% %s", *rules.MaxPct, scope)
	default:
		return "Open"
	}
}

// PctInBounds reports whether pct falls within rules' inclusive min/max bounds.
func PctInBounds(pct int, rules db.VersusRules) bool {
	if rules.MinPct != nil && pct < *rules.MinPct {
		return false
	}
	if rules.MaxPct != nil && pct > *rules.MaxPct {
		return false
	}
	return true
}

func clampPct(pct int) int {
	if pct < versusMinPct {
		return versusMinPct
	}
	if pct > versusMaxPct {
		return versusMaxPct
	}
	return pct
}

func probToPct(prob float64) (int, bool) {
	if !(prob > 0 && prob < 1) || math.IsNaN(prob) || math.IsInf(prob, 0) {
		return 0, false
	}
	return clampPct(int(math.Round(prob * 100))), true
}

// ResolvePickHitPct computes a leg's whole-percent Hit chance (1..99) using the
// cached FairProbResolver, falling back to parlay.ImpliedProb(leg.Odds). It
// returns false for unpriced OTHER legs (MarketType == "OTHER" && Odds == 0) or
// legs with no usable probability.
func ResolvePickHitPct(leg db.Leg, resolver *analyzer.FairProbResolver) (int, bool) {
	if leg.MarketType == "OTHER" && leg.Odds == 0 {
		return 0, false
	}
	candidate := leg
	candidate.ID = 0
	if resolver != nil {
		if probs := resolver.ForLegs([]db.Leg{candidate}); len(probs) > 0 {
			if pct, ok := probToPct(probs[0]); ok {
				return pct, true
			}
		}
	}
	if leg.Odds == 0 {
		return 0, false
	}
	return probToPct(parlay.ImpliedProb(leg.Odds))
}

func storedOrResolvedHitPct(leg db.Leg, resolver *analyzer.FairProbResolver) (int, bool) {
	if leg.PickHitPct != nil {
		return clampPct(*leg.PickHitPct), true
	}
	return ResolvePickHitPct(leg, resolver)
}

func combinedTicketPct(pcts []int) (int, bool) {
	if len(pcts) == 0 {
		return 0, false
	}
	prod := 1.0
	for _, pct := range pcts {
		p := clampPct(pct)
		prod *= float64(p) / 100.0
	}
	if math.IsNaN(prod) || math.IsInf(prod, 0) || prod <= 0 {
		return 0, false
	}
	return clampPct(int(math.Round(prod * 100))), true
}

// TicketHitPct returns the combined whole-percent Hit chance (1..99) across
// legs, preferring each leg's stored PickHitPct so line drift never shifts
// already-picked Versus entries.
func TicketHitPct(legs []db.Leg) (int, bool) {
	if len(legs) == 0 {
		return 0, false
	}
	pcts := make([]int, 0, len(legs))
	for _, leg := range legs {
		pct, ok := storedOrResolvedHitPct(leg, nil)
		if !ok {
			return 0, false
		}
		pcts = append(pcts, pct)
	}
	return combinedTicketPct(pcts)
}

// ValidateVersusLegs checks a member's existing legs (excluding any leg being
// replaced) plus candidate new/edited legs against slip.Rules. It returns the
// computed pick_hit_pct for each candidate leg in order.
//
// Existing legs with PickHitPct set keep their stored percentage so later line
// drift never invalidates earlier picks. When ChanceRule is ticket, intermediate
// counts below LegsPerMember are allowed and combined Hit chance is enforced
// once existingLegs+candidateLegs reaches LegsPerMember.
func ValidateVersusLegs(
	slip db.Slip,
	existingLegs []db.Leg,
	candidateLegs []db.Leg,
	resolver *analyzer.FairProbResolver,
) ([]*int, error) {
	out := make([]*int, len(candidateLegs))
	if !slip.Mode.IsVersus() || slip.Rules.ChanceRule == "" || slip.Rules.ChanceRule == db.ChanceRuleNone {
		if slip.Mode.IsVersus() {
			for i, leg := range candidateLegs {
				if pct, ok := ResolvePickHitPct(leg, resolver); ok {
					out[i] = new(pct)
				}
			}
		}
		return out, nil
	}

	if err := slip.Rules.Validate(); err != nil {
		return nil, err
	}

	for i, leg := range candidateLegs {
		pct, ok := ResolvePickHitPct(leg, resolver)
		if !ok {
			return nil, ErrVersusPricedPickRequired
		}
		if slip.Rules.ChanceRule == db.ChanceRulePerLeg && !PctInBounds(pct, slip.Rules) {
			return nil, fmt.Errorf("%w: %d%% is outside %s", ErrChanceOutOfRange, pct, VersusRuleSummary(slip.Rules))
		}
		out[i] = new(pct)
	}

	if slip.Rules.ChanceRule == db.ChanceRuleTicket && len(existingLegs)+len(candidateLegs) == slip.LegsPerMember {
		pcts := make([]int, 0, len(existingLegs)+len(candidateLegs))
		for _, leg := range existingLegs {
			pct, ok := storedOrResolvedHitPct(leg, resolver)
			if !ok {
				return nil, ErrVersusPricedPickRequired
			}
			pcts = append(pcts, pct)
		}
		for _, pct := range out {
			pcts = append(pcts, *pct)
		}
		ticketPct, ok := combinedTicketPct(pcts)
		if !ok {
			return nil, ErrVersusPricedPickRequired
		}
		if !PctInBounds(ticketPct, slip.Rules) {
			return nil, fmt.Errorf(
				"%w: %d%% is outside %s",
				ErrTicketChanceOutOfRange,
				ticketPct,
				VersusRuleSummary(slip.Rules),
			)
		}
	}

	return out, nil
}

// IsVersusEntryValid reports whether memberLegs forms a complete, rule-valid
// Versus entry for slip, using stored PickHitPct values whenever present.
func IsVersusEntryValid(slip db.Slip, memberLegs []db.Leg) bool {
	if slip.LegsPerMember <= 0 || len(memberLegs) != slip.LegsPerMember {
		return false
	}
	if slip.Rules.ChanceRule == "" || slip.Rules.ChanceRule == db.ChanceRuleNone {
		return true
	}
	if err := slip.Rules.Validate(); err != nil {
		return false
	}
	pcts := make([]int, 0, len(memberLegs))
	for _, leg := range memberLegs {
		pct, ok := storedOrResolvedHitPct(leg, nil)
		if !ok {
			return false
		}
		if slip.Rules.ChanceRule == db.ChanceRulePerLeg && !PctInBounds(pct, slip.Rules) {
			return false
		}
		pcts = append(pcts, pct)
	}
	if slip.Rules.ChanceRule == db.ChanceRuleTicket {
		ticketPct, ok := combinedTicketPct(pcts)
		if !ok || !PctInBounds(ticketPct, slip.Rules) {
			return false
		}
	}
	return true
}

// RevealTime returns the simultaneous kickoff reveal timestamp for a Versus
// slip, which is the earliest kickoff among its scoped games.
func RevealTime(slip db.Slip, games []db.Game) (time.Time, bool) {
	return FirstKickoff(slip, games)
}

// revealPending reports whether slip is an open Versus slip whose entries are
// still hidden until reveal.
func revealPending(slip db.Slip) bool {
	return slip.Mode.IsVersus() && slip.Status == db.SlipOpen
}

// IsVersusRevealed reports whether all Versus entries on slip are visible.
// Non-Versus slips are always revealed. A Versus slip reveals once its status
// leaves OPEN or once its scoped FirstKickoff has arrived.
func IsVersusRevealed(slip db.Slip, games []db.Game, now time.Time) bool {
	if !revealPending(slip) {
		return true
	}
	first, ok := RevealTime(slip, games)
	if !ok {
		return false
	}
	return !now.Before(first)
}

// VisibleLegsForViewer filters legs to what viewerID is allowed to see at now.
// When the slip is revealed (or Co-Op), all legs are returned. On an unrevealed
// Versus slip, only viewerID's own legs are returned (and none when viewerID <= 0).
func VisibleLegsForViewer(slip db.Slip, legs []db.Leg, games []db.Game, viewerID int64, now time.Time) []db.Leg {
	if IsVersusRevealed(slip, games, now) {
		return legs
	}
	if viewerID <= 0 || len(legs) == 0 {
		return nil
	}
	out := make([]db.Leg, 0, slip.LegsPerMember)
	for _, leg := range legs {
		if leg.UserID == viewerID {
			out = append(out, leg)
		}
	}
	return out
}

// VersusEntryStatus names where a player's ticket (or The House) sits on a
// Versus leaderboard.
type VersusEntryStatus string

// The statuses a VersusStandingRow can carry.
const (
	VersusStatusWon   VersusEntryStatus = "won"
	VersusStatusAlive VersusEntryStatus = "alive"
	VersusStatusHouse VersusEntryStatus = "house"
	VersusStatusPush  VersusEntryStatus = "push"
	VersusStatusLost  VersusEntryStatus = "lost"
)

// VersusStandingRow is one row on a Versus leaderboard, either an entered
// member or the permanent synthetic The House row.
type VersusStandingRow struct {
	Rank            int
	IsHouse         bool
	User            db.User
	Name            string
	Status          VersusEntryStatus
	CombinedDecimal float64
	HitDecimal      float64
	LegsHit         int
	LegsTotal       int
	LiveHitProb     float64
}

// VersusStandings holds the ordered leaderboard rows (always including The
// House), separate DNS members, and aggregate settled flags.
type VersusStandings struct {
	Rows       []VersusStandingRow
	DNS        []db.SlipMember
	AllSettled bool
	HouseWon   bool
}

// RankVersus evaluates every entered member's ticket, places The House between
// cashers/alive entries and pushed/busted entries, and moves incomplete or
// rule-invalid members to DNS.
//
// Standard competition ranking (1, 2, 2, 4) is used:
//   - Cashers rank 1..K above The House by CombinedDecimal DESC.
//   - Alive entries (live only) sit above The House by LiveHitProb DESC (Rank 0).
//   - The House gets rank K + 1.
//   - Pushed entries rank directly below The House (K + 2).
//   - Busted entries rank below The House and pushes by LegsHit DESC, then
//     HitDecimal DESC (combined odds of WON legs only; 1.0 when 0 legs hit).
func RankVersus(
	slip db.Slip,
	members []db.SlipMember,
	legs []db.Leg,
	liveEvalByUser map[int64]float64,
) VersusStandings {
	legsByUser := make(map[int64][]db.Leg, len(members))
	for _, leg := range legs {
		legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
	}

	var (
		cashers    []VersusStandingRow
		alive      []VersusStandingRow
		pushes     []VersusStandingRow
		busted     []VersusStandingRow
		dns        []db.SlipMember
		anyPending bool
	)

	for _, member := range members {
		mLegs := legsByUser[member.User.ID]
		if !IsVersusEntryValid(slip, mLegs) {
			dns = append(dns, member)
			continue
		}

		row, hasPending := evaluateVersusEntry(member, mLegs, liveEvalByUser[member.User.ID])
		if hasPending {
			anyPending = true
		}
		switch row.Status {
		case VersusStatusWon:
			cashers = append(cashers, row)
		case VersusStatusAlive:
			alive = append(alive, row)
		case VersusStatusPush:
			pushes = append(pushes, row)
		case VersusStatusLost:
			busted = append(busted, row)
		}
	}

	sort.SliceStable(cashers, func(i, j int) bool {
		if math.Abs(cashers[i].CombinedDecimal-cashers[j].CombinedDecimal) > versusTieEps {
			return cashers[i].CombinedDecimal > cashers[j].CombinedDecimal
		}
		return compareNameUser(cashers[i], cashers[j])
	})
	for i := range cashers {
		if i > 0 && math.Abs(cashers[i].CombinedDecimal-cashers[i-1].CombinedDecimal) <= versusTieEps {
			cashers[i].Rank = cashers[i-1].Rank
		} else {
			cashers[i].Rank = i + 1
		}
	}

	sort.SliceStable(alive, func(i, j int) bool {
		if math.Abs(alive[i].LiveHitProb-alive[j].LiveHitProb) > versusTieEps {
			return alive[i].LiveHitProb > alive[j].LiveHitProb
		}
		return compareNameUser(alive[i], alive[j])
	})

	houseRank := len(cashers) + 1
	house := VersusStandingRow{
		Rank:    houseRank,
		IsHouse: true,
		Name:    "The House",
		Status:  VersusStatusHouse,
	}

	sort.SliceStable(pushes, func(i, j int) bool {
		return compareNameUser(pushes[i], pushes[j])
	})
	for i := range pushes {
		pushes[i].Rank = houseRank + 1
	}

	sort.SliceStable(busted, func(i, j int) bool {
		if busted[i].LegsHit != busted[j].LegsHit {
			return busted[i].LegsHit > busted[j].LegsHit
		}
		if math.Abs(busted[i].HitDecimal-busted[j].HitDecimal) > versusTieEps {
			return busted[i].HitDecimal > busted[j].HitDecimal
		}
		return compareNameUser(busted[i], busted[j])
	})
	bustedOffset := houseRank + len(pushes) + 1
	for i := range busted {
		if i > 0 &&
			busted[i].LegsHit == busted[i-1].LegsHit &&
			math.Abs(busted[i].HitDecimal-busted[i-1].HitDecimal) <= versusTieEps {
			busted[i].Rank = busted[i-1].Rank
		} else {
			busted[i].Rank = bustedOffset + i
		}
	}

	enteredCount := len(cashers) + len(alive) + len(pushes) + len(busted)
	allSettled := enteredCount > 0 && !anyPending

	rows := make([]VersusStandingRow, 0, enteredCount+1)
	rows = append(rows, cashers...)
	rows = append(rows, alive...)
	rows = append(rows, house)
	rows = append(rows, pushes...)
	rows = append(rows, busted...)

	return VersusStandings{
		Rows:       rows,
		DNS:        dns,
		AllSettled: allSettled,
		HouseWon:   allSettled && len(cashers) == 0 && len(busted) > 0,
	}
}

func evaluateVersusEntry(member db.SlipMember, memberLegs []db.Leg, liveHitProb float64) (VersusStandingRow, bool) {
	parlayLegs := make([]parlay.Leg, 0, len(memberLegs))
	hitLegs := make([]parlay.Leg, 0, len(memberLegs))
	var won, lost, pending int

	for _, leg := range memberLegs {
		dec := parlay.AmericanToDecimal(leg.Odds)
		if dec <= 0 {
			dec = 1
		}
		pLeg := parlay.Leg{Decimal: dec, Result: leg.Result}
		parlayLegs = append(parlayLegs, pLeg)

		switch leg.Result {
		case parlay.Won:
			won++
			hitLegs = append(hitLegs, pLeg)
		case parlay.Lost:
			lost++
		case parlay.Pending, parlay.NeedsGrading:
			pending++
		}
	}

	status := VersusStatusAlive
	switch {
	case lost > 0:
		status = VersusStatusLost
	case pending == 0 && won > 0:
		status = VersusStatusWon
	case pending == 0:
		status = VersusStatusPush
	}

	return VersusStandingRow{
		User:            member.User,
		Name:            member.User.Name,
		Status:          status,
		CombinedDecimal: parlay.CombinedOdds(parlayLegs),
		HitDecimal:      parlay.CombinedOdds(hitLegs),
		LegsHit:         won,
		LegsTotal:       len(memberLegs),
		LiveHitProb:     liveHitProb,
	}, pending > 0
}

func compareNameUser(a, b VersusStandingRow) bool {
	if a.Name != b.Name {
		return a.Name < b.Name
	}
	return a.User.ID < b.User.ID
}
