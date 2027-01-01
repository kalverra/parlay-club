package record

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// VersusSeasonReport holds a group's loaded Versus Record Book, newest-first
// match list, and pre-indexed per-member Versus match history.
type VersusSeasonReport struct {
	Period        Period
	AllSeasons    []int
	Users         []db.User
	Book          VersusBook
	memberMatches map[int64][]VersusMemberMatch
	profiles      map[int64]Profile
	usersByID     map[int64]db.User
}

// MemberMatches returns the user's newest-first entered Versus match history
// for the season.
func (r VersusSeasonReport) MemberMatches(userID int64) []VersusMemberMatch {
	return r.memberMatches[userID]
}

// Profile returns the member's pure Versus highlight profile for the period.
func (r VersusSeasonReport) Profile(userID int64) Profile {
	return r.profiles[userID]
}

// GroupClosestCall returns the single closest call across all group members.
func (r VersusSeasonReport) GroupClosestCall() (ProfileLeg, bool) {
	return BestClosestCall(r.profiles)
}

// GroupBestBet returns the single best bet across all group members.
func (r VersusSeasonReport) GroupBestBet() (ProfileLeg, bool) {
	return BestBestBet(r.profiles)
}

// GroupWorstBeat returns the single worst beat across all group members and
// the user whose profile supplied it.
func (r VersusSeasonReport) GroupWorstBeat() (WorstBeat, int64, bool) {
	return WorstWorstBeat(r.profiles)
}

// UserByID looks up a user present in the Versus season report.
func (r VersusSeasonReport) UserByID(userID int64) (db.User, bool) {
	u, ok := r.usersByID[userID]
	return u, ok
}

// VersusBook holds the aggregated Versus standings for one group and NFL
// season.
type VersusBook struct {
	Season          int
	TotalMatches    int
	GroupBeatsHouse int
	HouseWins       int
	TotalCashers    int
	Leaderboard     []VersusMemberRow
	Slips           []VersusSlipEntry // newest-first
}

// VersusMemberRow is one member's season summary on the Versus leaderboard.
type VersusMemberRow struct {
	UserID         int64
	Name           string
	AvatarColor    string
	MatchesEntered int
	Crowns         int
	Cashes         int
	Podiums        int
	LegsHit        int
	LegsTotal      int
	AvgLegsHit     float64
	UnitsPL        float64
	WagerCount     int
	UnpricedWins   int
	DollarPL       *float64
}

// VersusPodiumPill is one compact podium badge on a graded Versus slip row.
type VersusPodiumPill struct {
	Rank    int
	Name    string
	IsHouse bool
	UserID  int64
	Status  slips.VersusEntryStatus
}

// VersusSlipEntry is one graded Versus slip in the season match list.
type VersusSlipEntry struct {
	Slip          db.Slip
	Week          db.Week
	RulesSummary  string
	WinnerName    string
	WinnerIsHouse bool
	Podium        []VersusPodiumPill
	EnteredCount  int
	CasherCount   int
	HouseWon      bool
}

// VersusMemberMatch is one graded Versus match in a member's season history.
type VersusMemberMatch struct {
	Slip            db.Slip
	Week            db.Week
	RulesSummary    string
	Rank            int
	Status          slips.VersusEntryStatus
	BeatHouse       bool
	Pushed          bool
	LegsHit         int
	LegsTotal       int
	CombinedDecimal float64
	HitDecimal      float64
	Legs            []db.Leg
}

type versusMemberStats struct {
	user           db.User
	matchesEntered int
	crowns         int
	cashes         int
	podiums        int
	legsHit        int
	legsTotal      int
	unitsPL        float64
	wagerCount     int
	unpricedWins   int
	dollarPL       float64
}

// BuildVersus computes the Versus Record Book and per-member match history for
// season from graded Versus slips, legs, users, and logged wagers. Non-graded
// slips, Co-Op slips, and DNS (incomplete/rule-invalid) entries are ignored.
func BuildVersus(
	season int,
	gradedSlips []db.GradedSlip,
	legs []db.Leg,
	users []db.User,
	wagers []db.Wager,
) (VersusBook, map[int64][]VersusMemberMatch) {
	book := VersusBook{
		Season:      season,
		Leaderboard: make([]VersusMemberRow, 0),
		Slips:       make([]VersusSlipEntry, 0),
	}
	memberMatches := make(map[int64][]VersusMemberMatch)

	sorted := filterAndSortVersusSlips(gradedSlips)
	if len(sorted) == 0 {
		return book, memberMatches
	}

	usersByID := indexUsers(users)
	legsBySlip := make(map[int64][]db.Leg, len(sorted))
	for _, leg := range legs {
		legsBySlip[leg.SlipID] = append(legsBySlip[leg.SlipID], leg)
	}
	for slipID, slipLegs := range legsBySlip {
		slices.SortStableFunc(slipLegs, func(a, b db.Leg) int {
			return cmp.Compare(a.ID, b.ID)
		})
		legsBySlip[slipID] = slipLegs
	}

	wagersBySlip := make(map[int64][]db.Wager, len(sorted))
	for _, w := range wagers {
		wagersBySlip[w.SlipID] = append(wagersBySlip[w.SlipID], w)
	}

	stats := make(map[int64]*versusMemberStats)
	ensureStats := func(u db.User) *versusMemberStats {
		if st, ok := stats[u.ID]; ok {
			return st
		}
		st := &versusMemberStats{user: u}
		stats[u.ID] = st
		return st
	}

	// Iterate newest-first so Slips and memberMatches are ordered newest-first.
	for _, gs := range slices.Backward(sorted) {
		slipLegs := legsBySlip[gs.Slip.ID]
		candidates, legsByUser := versusCandidates(slipLegs, usersByID)
		standings := slips.RankVersus(gs.Slip, candidates, slipLegs, nil)

		entry := buildVersusSlipEntry(gs, standings)
		book.TotalMatches++
		if entry.CasherCount > 0 {
			book.GroupBeatsHouse++
			book.TotalCashers += entry.CasherCount
		} else if standings.HouseWon {
			book.HouseWins++
		}
		book.Slips = append(book.Slips, entry)

		enteredResultByUser := make(map[int64]parlay.Result, entry.EnteredCount)
		for _, row := range standings.Rows {
			if row.IsHouse {
				continue
			}
			res := versusRowResult(row.Status)
			enteredResultByUser[row.User.ID] = res

			st := ensureStats(row.User)
			st.matchesEntered++
			if row.Rank == 1 {
				st.crowns++
			}
			if row.Status == slips.VersusStatusWon {
				st.cashes++
			}
			if row.Rank >= 1 && row.Rank <= 3 {
				st.podiums++
			}
			st.legsHit += row.LegsHit
			st.legsTotal += row.LegsTotal
			st.unitsPL += parlay.Units(res, row.CombinedDecimal)

			memberMatches[row.User.ID] = append(memberMatches[row.User.ID], VersusMemberMatch{
				Slip:            gs.Slip,
				Week:            gs.Week,
				RulesSummary:    entry.RulesSummary,
				Rank:            row.Rank,
				Status:          row.Status,
				BeatHouse:       row.Status == slips.VersusStatusWon,
				Pushed:          row.Status == slips.VersusStatusPush,
				LegsHit:         row.LegsHit,
				LegsTotal:       row.LegsTotal,
				CombinedDecimal: row.CombinedDecimal,
				HitDecimal:      row.HitDecimal,
				Legs:            legsByUser[row.User.ID],
			})
		}

		for _, w := range wagersBySlip[gs.Slip.ID] {
			res, entered := enteredResultByUser[w.UserID]
			if !entered {
				continue
			}
			st, ok := stats[w.UserID]
			if !ok {
				continue
			}
			st.wagerCount++
			if res == parlay.Won && w.Odds == 0 {
				st.unpricedWins++
			}
			dec := parlay.AmericanToDecimal(w.Odds)
			st.dollarPL += parlay.WagerPL(res, w.Stake, dec, w.BoostPct, w.ProtectionFeePct)
		}
	}

	rows := make([]VersusMemberRow, 0, len(stats))
	for _, st := range stats {
		var avgLegs float64
		if st.matchesEntered > 0 {
			avgLegs = float64(st.legsHit) / float64(st.matchesEntered)
		}
		var dollarPL *float64
		if st.wagerCount > 0 {
			val := st.dollarPL
			dollarPL = &val
		}
		rows = append(rows, VersusMemberRow{
			UserID:         st.user.ID,
			Name:           st.user.Name,
			AvatarColor:    string(st.user.AvatarColor),
			MatchesEntered: st.matchesEntered,
			Crowns:         st.crowns,
			Cashes:         st.cashes,
			Podiums:        st.podiums,
			LegsHit:        st.legsHit,
			LegsTotal:      st.legsTotal,
			AvgLegsHit:     avgLegs,
			UnitsPL:        st.unitsPL,
			WagerCount:     st.wagerCount,
			UnpricedWins:   st.unpricedWins,
			DollarPL:       dollarPL,
		})
	}
	sortVersusLeaderboard(rows)
	book.Leaderboard = rows

	return book, memberMatches
}

func filterAndSortVersusSlips(slipsIn []db.GradedSlip) []db.GradedSlip {
	out := make([]db.GradedSlip, 0, len(slipsIn))
	for _, gs := range slipsIn {
		if !gs.Slip.Mode.IsVersus() {
			continue
		}
		if gs.Slip.Status != "" && gs.Slip.Status != db.SlipGraded {
			continue
		}
		out = append(out, gs)
	}
	slices.SortFunc(out, func(a, b db.GradedSlip) int {
		if c := cmp.Compare(a.Week.Season, b.Week.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Week.SeasonType, b.Week.SeasonType); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Week.WeekNum, b.Week.WeekNum); c != 0 {
			return c
		}
		if c := a.Slip.CreatedAt.Compare(b.Slip.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.Slip.ID, b.Slip.ID)
	})
	return out
}

func versusCandidates(
	slipLegs []db.Leg,
	usersByID map[int64]db.User,
) ([]db.SlipMember, map[int64][]db.Leg) {
	seen := make(map[int64]struct{})
	legsByUser := make(map[int64][]db.Leg)
	candidates := make([]db.SlipMember, 0)

	for _, leg := range slipLegs {
		legsByUser[leg.UserID] = append(legsByUser[leg.UserID], leg)
		if _, ok := seen[leg.UserID]; ok {
			continue
		}
		seen[leg.UserID] = struct{}{}
		u, ok := usersByID[leg.UserID]
		if !ok {
			u = db.User{
				ID:   leg.UserID,
				Name: fmt.Sprintf("Member %d", leg.UserID),
			}
		}
		candidates = append(candidates, db.SlipMember{User: u})
	}
	return candidates, legsByUser
}

// BuildVersusSlipEntry ranks one graded Versus slip's entered players and The
// House from its legs and group users.
func BuildVersusSlipEntry(gs db.GradedSlip, legs []db.Leg, users []db.User) VersusSlipEntry {
	sortedLegs := slices.Clone(legs)
	slices.SortStableFunc(sortedLegs, func(a, b db.Leg) int {
		return cmp.Compare(a.ID, b.ID)
	})
	candidates, _ := versusCandidates(sortedLegs, indexUsers(users))
	standings := slips.RankVersus(gs.Slip, candidates, sortedLegs, nil)
	return buildVersusSlipEntry(gs, standings)
}

func buildVersusSlipEntry(gs db.GradedSlip, standings slips.VersusStandings) VersusSlipEntry {
	entry := VersusSlipEntry{
		Slip:         gs.Slip,
		Week:         gs.Week,
		RulesSummary: slips.VersusRuleSummary(gs.Slip.Rules),
		HouseWon:     standings.HouseWon,
		Podium:       make([]VersusPodiumPill, 0, 3),
	}

	var firstRow *slips.VersusStandingRow
	for i := range standings.Rows {
		row := &standings.Rows[i]
		if !row.IsHouse {
			entry.EnteredCount++
			if row.Status == slips.VersusStatusWon {
				entry.CasherCount++
			}
		}
		if firstRow == nil && row.Rank == 1 {
			firstRow = row
		}
		if len(entry.Podium) < 3 {
			entry.Podium = append(entry.Podium, VersusPodiumPill{
				Rank:    row.Rank,
				Name:    row.Name,
				IsHouse: row.IsHouse,
				UserID:  row.User.ID,
				Status:  row.Status,
			})
		}
	}

	switch {
	case entry.CasherCount > 0 && firstRow != nil && !firstRow.IsHouse:
		entry.WinnerName = firstRow.Name
	case standings.HouseWon:
		entry.WinnerName = "The House"
		entry.WinnerIsHouse = true
	case entry.EnteredCount > 0:
		entry.WinnerName = "Push"
	default:
		entry.WinnerName = "The House"
		entry.WinnerIsHouse = true
	}

	return entry
}

func versusRowResult(status slips.VersusEntryStatus) parlay.Result {
	switch status {
	case slips.VersusStatusWon:
		return parlay.Won
	case slips.VersusStatusPush:
		return parlay.Push
	default:
		return parlay.Lost
	}
}

func sortVersusLeaderboard(rows []VersusMemberRow) {
	slices.SortFunc(rows, func(a, b VersusMemberRow) int {
		if c := cmp.Compare(b.Crowns, a.Crowns); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Cashes, a.Cashes); c != 0 {
			return c
		}
		if c := cmp.Compare(b.UnitsPL, a.UnitsPL); c != 0 {
			return c
		}
		if c := cmp.Compare(b.AvgLegsHit, a.AvgLegsHit); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
}
