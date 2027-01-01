// Package record computes the Record Book for a group and period from its graded
// slips, legs, members, and logged wagers. It provides both a pure,
// deterministic aggregation core (Build, BuildTransparency) and a store-backed
// Service that loads period data and replay grades.
package record

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// MinDecidedLegs is the minimum number of decided (WON + LOST) legs a member
// needs before their Hit% is ranked on the leaderboard.
const MinDecidedLegs = 6

// Slip is one graded slip in the period paired with its week coordinates.
type Slip struct {
	ID         int64
	Season     int
	SeasonType int
	WeekNum    int
	CreatedAt  time.Time
	Status     string
	Result     parlay.Result
}

// Leg is one pick on a slip.
type Leg struct {
	ID       int64
	SlipID   int64
	UserID   int64
	Odds     int
	Result   parlay.Result
	Grade    string
	NetVotes int
}

// Member is one group member who may appear on the leaderboard.
type Member struct {
	ID          int64
	Name        string
	AvatarColor string
}

// Wager is one member's logged bet on a slip.
type Wager struct {
	SlipID           int64
	UserID           int64
	Stake            float64
	Odds             int
	BoostPct         float64
	ProtectionFeePct float64
}

// Book is the computed Record Book for one group and period.
type Book struct {
	// Season is the NFL season covered; 0 means all time.
	Season      int
	TotalSlips  int
	Wins        int
	Losses      int
	Pushes      int
	UnitsPL     float64
	LongestWin  int
	LongestLoss int
	CurrentWin  int
	CurrentLoss int
	Leaderboard []MemberRow
}

// MemberRow is one member's period summary on the Record Book leaderboard.
type MemberRow struct {
	UserID            int64
	Name              string
	AvatarColor       string
	TotalLegs         int
	WonLegs           int
	LostLegs          int
	PushLegs          int
	VoidLegs          int
	DecidedLegs       int
	HitPct            *float64
	ImpliedLift       *float64
	AvgLegOdds        int
	CurrentWinStreak  int
	CurrentLossStreak int
	TerroristCount    int
	ParlayTerrorist   bool
	WagerCount        int
	UnpricedWins      int
	DollarPL          *float64
	Tags              []Tag
}

// Build computes the Record Book for season (0 means all time) from a group's
// graded slips, legs, members, and wagers. Non-graded slips (and legs or wagers on them) are
// ignored.
func Build(season int, slips []Slip, legs []Leg, members []Member, wagers []Wager) Book {
	book := Book{
		Season:      season,
		Leaderboard: make([]MemberRow, 0),
	}

	graded := filterAndSortSlips(slips)
	if len(graded) == 0 {
		return book
	}

	gradedByID := make(map[int64]Slip, len(graded))
	legsBySlip := make(map[int64][]Leg, len(graded))
	for _, s := range graded {
		gradedByID[s.ID] = s
	}
	for _, leg := range legs {
		if _, ok := gradedByID[leg.SlipID]; !ok {
			continue
		}
		legsBySlip[leg.SlipID] = append(legsBySlip[leg.SlipID], leg)
	}
	for slipID, slipLegs := range legsBySlip {
		slices.SortStableFunc(slipLegs, func(a, b Leg) int {
			return cmp.Compare(a.ID, b.ID)
		})
		legsBySlip[slipID] = slipLegs
	}

	memberByID := make(map[int64]Member, len(members))
	for _, m := range members {
		memberByID[m.ID] = m
	}

	stats := make(map[int64]*memberStats)
	ensureMember := func(userID int64) *memberStats {
		if st, ok := stats[userID]; ok {
			return st
		}
		m, ok := memberByID[userID]
		if !ok {
			m = Member{
				ID:   userID,
				Name: fmt.Sprintf("Member %d", userID),
			}
		}
		st := &memberStats{member: m}
		stats[userID] = st
		return st
	}

	accumulateSlips(&book, graded, legsBySlip, ensureMember)
	accumulateWagers(wagers, gradedByID, stats)

	rows := buildLeaderboardRows(stats)
	sortLeaderboard(rows)
	book.Leaderboard = rows
	return book
}

func accumulateSlips(
	book *Book,
	graded []Slip,
	legsBySlip map[int64][]Leg,
	ensureMember func(int64) *memberStats,
) {
	for _, s := range graded {
		book.TotalSlips++
		switch s.Result {
		case parlay.Won:
			book.Wins++
			book.CurrentWin++
			book.CurrentLoss = 0
			if book.CurrentWin > book.LongestWin {
				book.LongestWin = book.CurrentWin
			}
		case parlay.Lost:
			book.Losses++
			book.CurrentLoss++
			book.CurrentWin = 0
			if book.CurrentLoss > book.LongestLoss {
				book.LongestLoss = book.CurrentLoss
			}
		case parlay.Push:
			book.Pushes++
			book.CurrentWin = 0
			book.CurrentLoss = 0
		}

		slipLegs := legsBySlip[s.ID]
		parlayLegs := make([]parlay.Leg, 0, len(slipLegs))
		for _, leg := range slipLegs {
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  leg.Result,
			})

			st := ensureMember(leg.UserID)
			st.totalLegs++
			switch leg.Result {
			case parlay.Won:
				st.wonLegs++
				st.addOdds(leg.Odds)
				st.recordDecidedLeg(leg, true)
				st.currentWinStreak++
				st.currentLossStreak = 0
			case parlay.Lost:
				st.lostLegs++
				st.addOdds(leg.Odds)
				st.recordDecidedLeg(leg, false)
				st.currentLossStreak++
				st.currentWinStreak = 0
			case parlay.Push:
				st.pushLegs++
				st.addOdds(leg.Odds)
			case parlay.Void:
				st.voidLegs++
			}
		}

		book.UnitsPL += parlay.Units(s.Result, parlay.CombinedOdds(parlayLegs))

		if killer, ok := soleKillerLeg(s.Result, slipLegs); ok {
			ensureMember(killer.UserID).terroristCount++
		}
	}
}

// soleKillerLeg returns the single losing leg on a LOST slip, if any.
func soleKillerLeg(result parlay.Result, legs []Leg) (Leg, bool) {
	if result != parlay.Lost {
		return Leg{}, false
	}
	var lost Leg
	lostCount := 0
	for _, leg := range legs {
		if leg.Result == parlay.Lost {
			lost = leg
			lostCount++
			if lostCount > 1 {
				return Leg{}, false
			}
		}
	}
	if lostCount == 1 {
		return lost, true
	}
	return Leg{}, false
}

// soleKillerLegID returns the ID of the single losing leg on a LOST slip, or 0
// when the slip did not lose or had multiple losing legs.
func soleKillerLegID(result parlay.Result, legs []Leg) int64 {
	killer, ok := soleKillerLeg(result, legs)
	if !ok {
		return 0
	}
	return killer.ID
}

func accumulateWagers(wagers []Wager, gradedByID map[int64]Slip, stats map[int64]*memberStats) {
	for _, w := range wagers {
		s, ok := gradedByID[w.SlipID]
		if !ok {
			continue
		}
		st, hasLeg := stats[w.UserID]
		if !hasLeg {
			continue
		}
		st.wagerCount++
		if s.Result == parlay.Won && w.Odds == 0 {
			st.unpricedWins++
		}
		dec := parlay.AmericanToDecimal(w.Odds)
		st.dollarPL += parlay.WagerPL(s.Result, w.Stake, dec, w.BoostPct, w.ProtectionFeePct)
	}
}

func buildLeaderboardRows(stats map[int64]*memberStats) []MemberRow {
	maxTerrorist := 0
	for _, st := range stats {
		if st.terroristCount > maxTerrorist {
			maxTerrorist = st.terroristCount
		}
	}

	rows := make([]MemberRow, 0, len(stats))
	for _, st := range stats {
		decided := st.wonLegs + st.lostLegs
		var hitPct *float64
		if decided >= MinDecidedLegs {
			pct := float64(st.wonLegs) / float64(decided) * 100
			hitPct = &pct
		}

		var impliedLift *float64
		var meanImpliedPct float64
		if hitPct != nil && st.impliedCount > 0 {
			meanImpliedPct = st.impliedProbSum / float64(st.impliedCount) * 100
			lift := *hitPct - meanImpliedPct
			impliedLift = &lift
		}

		var avgOdds int
		if st.oddsCount > 0 {
			avgOdds = parlay.DecimalToAmerican(st.oddsDecimalSum / float64(st.oddsCount))
		}

		var dollarPL *float64
		if st.wagerCount > 0 {
			val := st.dollarPL
			dollarPL = &val
		}

		row := MemberRow{
			UserID:            st.member.ID,
			Name:              st.member.Name,
			AvatarColor:       st.member.AvatarColor,
			TotalLegs:         st.totalLegs,
			WonLegs:           st.wonLegs,
			LostLegs:          st.lostLegs,
			PushLegs:          st.pushLegs,
			VoidLegs:          st.voidLegs,
			DecidedLegs:       decided,
			HitPct:            hitPct,
			ImpliedLift:       impliedLift,
			AvgLegOdds:        avgOdds,
			CurrentWinStreak:  st.currentWinStreak,
			CurrentLossStreak: st.currentLossStreak,
			TerroristCount:    st.terroristCount,
			ParlayTerrorist:   maxTerrorist > 0 && st.terroristCount == maxTerrorist,
			WagerCount:        st.wagerCount,
			UnpricedWins:      st.unpricedWins,
			DollarPL:          dollarPL,
		}
		row.Tags = evaluateTags(row, st, meanImpliedPct)
		rows = append(rows, row)
	}
	return rows
}

type memberStats struct {
	member            Member
	totalLegs         int
	wonLegs           int
	lostLegs          int
	pushLegs          int
	voidLegs          int
	oddsDecimalSum    float64
	oddsCount         int
	impliedProbSum    float64
	impliedCount      int
	goodFairDecided   int
	goodFairWon       int
	ripOffDecided     int
	ripOffWon         int
	dogDecided        int
	dogWon            int
	downvotedDecided  int
	downvotedWon      int
	upvotedDecided    int
	upvotedWon        int
	currentWinStreak  int
	currentLossStreak int
	terroristCount    int
	wagerCount        int
	unpricedWins      int
	dollarPL          float64
}

func (st *memberStats) recordDecidedLeg(leg Leg, won bool) {
	if prob := parlay.ImpliedProb(leg.Odds); prob > 0 {
		st.impliedProbSum += prob
		st.impliedCount++
	}

	if tag, ok := analyzer.ParsePriceTag(leg.Grade); ok {
		switch tag {
		case analyzer.PriceTagGood, analyzer.PriceTagFair:
			st.goodFairDecided++
			if won {
				st.goodFairWon++
			}
		case analyzer.PriceTagRipOff:
			st.ripOffDecided++
			if won {
				st.ripOffWon++
			}
		}
	}

	if leg.Odds >= 120 {
		st.dogDecided++
		if won {
			st.dogWon++
		}
	}

	if leg.NetVotes < 0 {
		st.downvotedDecided++
		if won {
			st.downvotedWon++
		}
	} else if leg.NetVotes > 0 {
		st.upvotedDecided++
		if won {
			st.upvotedWon++
		}
	}
}

func (st *memberStats) addOdds(american int) {
	dec := parlay.AmericanToDecimal(american)
	if dec <= 1 {
		return
	}
	st.oddsDecimalSum += dec
	st.oddsCount++
}

func filterAndSortSlips(slips []Slip) []Slip {
	out := make([]Slip, 0, len(slips))
	for _, s := range slips {
		if s.Status != "" && s.Status != "GRADED" {
			continue
		}
		if s.Result != parlay.Won && s.Result != parlay.Lost && s.Result != parlay.Push {
			continue
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Slip) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
			return c
		}
		if c := cmp.Compare(a.WeekNum, b.WeekNum); c != 0 {
			return c
		}
		if c := a.CreatedAt.Compare(b.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(a.ID, b.ID)
	})
	return out
}

func sortLeaderboard(rows []MemberRow) {
	slices.SortFunc(rows, func(a, b MemberRow) int {
		aQual := a.HitPct != nil
		bQual := b.HitPct != nil
		if aQual != bQual {
			if aQual {
				return -1
			}
			return 1
		}
		if aQual && bQual {
			if c := cmp.Compare(*b.HitPct, *a.HitPct); c != 0 {
				return c
			}
		}
		if c := cmp.Compare(b.WonLegs, a.WonLegs); c != 0 {
			return c
		}
		if c := cmp.Compare(b.DecidedLegs, a.DecidedLegs); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
}
