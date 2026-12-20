package pickem

import (
	"cmp"
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// MinDecidedPicks is the minimum number of decided (WON + LOST) picks a
// member needs before their WinPct is ranked on the Pick-Em leaderboard.
const MinDecidedPicks = 6

// Member is one group member who may appear on the Pick-Em leaderboard.
type Member struct {
	ID          int64
	Name        string
	AvatarColor string
}

// Record is the computed Pick-Em season record for one group and NFL season.
type Record struct {
	Season        int
	GroupTotals   Totals
	Leaderboard   []MemberRow
	WeeklyRows    []WeekRow
	MemberHistory map[int64][]MemberWeekHistory
}

// Totals summarizes graded straight-up picks across the group or a single week.
type Totals struct {
	TotalPicks int
	Wins       int
	Losses     int
	Pushes     int
	Decided    int
	WinPct     *float64
}

// MemberRow is one member's season summary on the Pick-Em leaderboard.
type MemberRow struct {
	UserID            int64
	Name              string
	AvatarColor       string
	TotalPicks        int
	Wins              int
	Losses            int
	Pushes            int
	Decided           int
	WinPct            *float64
	WeeksPlayed       int
	CurrentWinStreak  int
	CurrentLossStreak int
	CurrentStreak     int
	LongestWin        int
	LongestLoss       int
}

// WeekRow is one week's Pick-Em breakdown across group members.
type WeekRow struct {
	Week       db.Week
	Label      string
	Totals     Totals
	Members    []WeekMemberRow
	TopPickers []string
}

// WeekMemberRow is one member's graded record in a single week.
type WeekMemberRow struct {
	UserID      int64
	Name        string
	AvatarColor string
	Wins        int
	Losses      int
	Pushes      int
	Decided     int
	WinPct      *float64
	TopPicker   bool
}

// MemberWeekHistory groups one member's graded Pick-Em picks for a single week.
type MemberWeekHistory struct {
	Week   db.Week
	Label  string
	Totals Totals
	Picks  []MemberPickHistory
}

// MemberPickHistory is one graded Pick-Em pick paired with its game details.
type MemberPickHistory struct {
	Pick       db.PickEmPick
	Game       db.Game
	HasGame    bool
	PickedTeam string
	Result     parlay.Result
}

// WeekLabel formats a human-readable label for a Pick-Em week.
func WeekLabel(week db.Week) string {
	switch week.SeasonType {
	case 1:
		return fmt.Sprintf("Preseason Week %d", week.WeekNum)
	case 3:
		switch week.WeekNum {
		case 1:
			return "Wild Card"
		case 2:
			return "Divisional"
		case 3:
			return "Conference"
		case 4, 5:
			return "Super Bowl"
		default:
			return fmt.Sprintf("Postseason Week %d", week.WeekNum)
		}
	default:
		return fmt.Sprintf("Week %d", week.WeekNum)
	}
}

// BuildRecord computes the Pick-Em season record from graded picks, games, and
// group members. It is pure and deterministic: no database, HTTP, or clock
// access. Non-graded picks (PENDING or invalid results) are ignored. When
// season > 0, picks from other seasons are ignored.
func BuildRecord(season int, picks []db.SeasonPickEmPick, games []db.Game, members []Member) Record {
	rec := Record{
		Season:        season,
		Leaderboard:   make([]MemberRow, 0),
		WeeklyRows:    make([]WeekRow, 0),
		MemberHistory: make(map[int64][]MemberWeekHistory),
	}

	gamesByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gamesByID[g.ID] = g
	}

	graded := filterAndSortGradedPicks(season, picks, gamesByID)
	if len(graded) == 0 {
		return rec
	}

	memberByID := make(map[int64]Member, len(members))
	for _, m := range members {
		memberByID[m.ID] = m
	}

	ensureMember := func(userID int64) Member {
		if m, ok := memberByID[userID]; ok {
			return m
		}
		m := Member{
			ID:   userID,
			Name: fmt.Sprintf("Member %d", userID),
		}
		memberByID[userID] = m
		return m
	}

	statsByUser := make(map[int64]*memberAccum)
	weeksByID := make(map[int64]*weekAccum)
	historyByUser := make(map[int64]map[int64]*memberWeekAccum)

	for _, item := range graded {
		p := item.Pick
		w := item.Week
		member := ensureMember(p.UserID)

		addResult(&rec.GroupTotals, p.Result)

		st := statsByUser[p.UserID]
		if st == nil {
			st = &memberAccum{
				member: member,
				weeks:  make(map[int64]struct{}),
			}
			statsByUser[p.UserID] = st
		}
		st.record(w.ID, p.Result)

		wa := weeksByID[w.ID]
		if wa == nil {
			wa = &weekAccum{
				week:    w,
				members: make(map[int64]*weekMemberAccum),
			}
			weeksByID[w.ID] = wa
		}
		addResult(&wa.totals, p.Result)
		wma := wa.members[p.UserID]
		if wma == nil {
			wma = &weekMemberAccum{member: member}
			wa.members[p.UserID] = wma
		}
		wma.record(p.Result)

		userWeeks := historyByUser[p.UserID]
		if userWeeks == nil {
			userWeeks = make(map[int64]*memberWeekAccum)
			historyByUser[p.UserID] = userWeeks
		}
		mwa := userWeeks[w.ID]
		if mwa == nil {
			mwa = &memberWeekAccum{week: w}
			userWeeks[w.ID] = mwa
		}
		addResult(&mwa.totals, p.Result)
		game, hasGame := gamesByID[p.GameID]
		mwa.picks = append(mwa.picks, MemberPickHistory{
			Pick:       p,
			Game:       game,
			HasGame:    hasGame,
			PickedTeam: p.PickedTeam,
			Result:     p.Result,
		})
	}

	rec.GroupTotals.finalize()
	rec.Leaderboard = buildPickEmLeaderboard(statsByUser)
	rec.WeeklyRows = buildWeeklyRows(weeksByID)
	rec.MemberHistory = buildMemberHistory(historyByUser, gamesByID)
	return rec
}

func filterAndSortGradedPicks(
	season int,
	picks []db.SeasonPickEmPick,
	gamesByID map[string]db.Game,
) []db.SeasonPickEmPick {
	out := make([]db.SeasonPickEmPick, 0, len(picks))
	for _, item := range picks {
		if season > 0 && item.Week.Season != season {
			continue
		}
		if !isGradedResult(item.Pick.Result) {
			continue
		}
		out = append(out, item)
	}

	slices.SortFunc(out, func(a, b db.SeasonPickEmPick) int {
		if c := compareWeeksAsc(a.Week, b.Week); c != 0 {
			return c
		}
		if c := compareGamesForOrder(a.Pick.GameID, b.Pick.GameID, gamesByID); c != 0 {
			return c
		}
		if c := cmp.Compare(a.Pick.UserID, b.Pick.UserID); c != 0 {
			return c
		}
		return cmp.Compare(a.Pick.ID, b.Pick.ID)
	})
	return out
}

func isGradedResult(r parlay.Result) bool {
	return r == parlay.Won || r == parlay.Lost || r == parlay.Push
}

func compareWeeksAsc(a, b db.Week) int {
	if c := cmp.Compare(a.Season, b.Season); c != 0 {
		return c
	}
	if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
		return c
	}
	if c := cmp.Compare(a.WeekNum, b.WeekNum); c != 0 {
		return c
	}
	return cmp.Compare(a.ID, b.ID)
}

func compareWeeksDesc(a, b db.Week) int {
	return compareWeeksAsc(b, a)
}

func compareGamesForOrder(aID, bID string, gamesByID map[string]db.Game) int {
	ga, okA := gamesByID[aID]
	gb, okB := gamesByID[bID]
	if okA && okB {
		if c := ga.Kickoff.Compare(gb.Kickoff); c != 0 {
			return c
		}
	}
	return cmp.Compare(aID, bID)
}

func addResult(t *Totals, r parlay.Result) {
	t.TotalPicks++
	switch r {
	case parlay.Won:
		t.Wins++
		t.Decided++
	case parlay.Lost:
		t.Losses++
		t.Decided++
	case parlay.Push:
		t.Pushes++
	}
}

func (t *Totals) finalize() {
	if t.Decided > 0 {
		pct := float64(t.Wins) / float64(t.Decided) * 100
		t.WinPct = &pct
	}
}

func winPctPtr(wins, decided, minDecided int) *float64 {
	if decided <= 0 || decided < minDecided {
		return nil
	}
	pct := float64(wins) / float64(decided) * 100
	return &pct
}

type memberAccum struct {
	member      Member
	weeks       map[int64]struct{}
	totalPicks  int
	wins        int
	losses      int
	pushes      int
	currentWin  int
	currentLoss int
	longestWin  int
	longestLoss int
}

func (m *memberAccum) record(weekID int64, r parlay.Result) {
	m.weeks[weekID] = struct{}{}
	m.totalPicks++
	switch r {
	case parlay.Won:
		m.wins++
		m.currentWin++
		m.currentLoss = 0
		if m.currentWin > m.longestWin {
			m.longestWin = m.currentWin
		}
	case parlay.Lost:
		m.losses++
		m.currentLoss++
		m.currentWin = 0
		if m.currentLoss > m.longestLoss {
			m.longestLoss = m.currentLoss
		}
	case parlay.Push:
		m.pushes++
		m.currentWin = 0
		m.currentLoss = 0
	}
}

func buildPickEmLeaderboard(statsByUser map[int64]*memberAccum) []MemberRow {
	rows := make([]MemberRow, 0, len(statsByUser))
	for _, st := range statsByUser {
		decided := st.wins + st.losses
		currentStreak := 0
		if st.currentWin > 0 {
			currentStreak = st.currentWin
		} else if st.currentLoss > 0 {
			currentStreak = -st.currentLoss
		}

		rows = append(rows, MemberRow{
			UserID:            st.member.ID,
			Name:              st.member.Name,
			AvatarColor:       st.member.AvatarColor,
			TotalPicks:        st.totalPicks,
			Wins:              st.wins,
			Losses:            st.losses,
			Pushes:            st.pushes,
			Decided:           decided,
			WinPct:            winPctPtr(st.wins, decided, MinDecidedPicks),
			WeeksPlayed:       len(st.weeks),
			CurrentWinStreak:  st.currentWin,
			CurrentLossStreak: st.currentLoss,
			CurrentStreak:     currentStreak,
			LongestWin:        st.longestWin,
			LongestLoss:       st.longestLoss,
		})
	}

	slices.SortFunc(rows, func(a, b MemberRow) int {
		aQual := a.WinPct != nil
		bQual := b.WinPct != nil
		if aQual != bQual {
			if aQual {
				return -1
			}
			return 1
		}
		if aQual && bQual {
			if c := cmp.Compare(*b.WinPct, *a.WinPct); c != 0 {
				return c
			}
		}
		if c := cmp.Compare(b.Wins, a.Wins); c != 0 {
			return c
		}
		if c := cmp.Compare(b.Decided, a.Decided); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
			return c
		}
		return cmp.Compare(a.UserID, b.UserID)
	})
	return rows
}

type weekAccum struct {
	week    db.Week
	totals  Totals
	members map[int64]*weekMemberAccum
}

type weekMemberAccum struct {
	member Member
	wins   int
	losses int
	pushes int
}

func (w *weekMemberAccum) record(r parlay.Result) {
	switch r {
	case parlay.Won:
		w.wins++
	case parlay.Lost:
		w.losses++
	case parlay.Push:
		w.pushes++
	}
}

func buildWeeklyRows(weeksByID map[int64]*weekAccum) []WeekRow {
	rows := make([]WeekRow, 0, len(weeksByID))
	for _, wa := range weeksByID {
		wa.totals.finalize()

		memberRows := make([]WeekMemberRow, 0, len(wa.members))
		maxWins := 0
		for _, wma := range wa.members {
			decided := wma.wins + wma.losses
			if wma.wins > maxWins {
				maxWins = wma.wins
			}
			memberRows = append(memberRows, WeekMemberRow{
				UserID:      wma.member.ID,
				Name:        wma.member.Name,
				AvatarColor: wma.member.AvatarColor,
				Wins:        wma.wins,
				Losses:      wma.losses,
				Pushes:      wma.pushes,
				Decided:     decided,
				WinPct:      winPctPtr(wma.wins, decided, 1),
			})
		}

		slices.SortFunc(memberRows, func(a, b WeekMemberRow) int {
			if c := cmp.Compare(b.Wins, a.Wins); c != 0 {
				return c
			}
			if c := cmp.Compare(a.Losses, b.Losses); c != 0 {
				return c
			}
			if c := strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)); c != 0 {
				return c
			}
			return cmp.Compare(a.UserID, b.UserID)
		})

		var topPickers []string
		if maxWins > 0 {
			for i := range memberRows {
				if memberRows[i].Wins == maxWins {
					memberRows[i].TopPicker = true
					topPickers = append(topPickers, memberRows[i].Name)
				}
			}
		}

		rows = append(rows, WeekRow{
			Week:       wa.week,
			Label:      WeekLabel(wa.week),
			Totals:     wa.totals,
			Members:    memberRows,
			TopPickers: topPickers,
		})
	}

	slices.SortFunc(rows, func(a, b WeekRow) int {
		return compareWeeksDesc(a.Week, b.Week)
	})
	return rows
}

type memberWeekAccum struct {
	week   db.Week
	totals Totals
	picks  []MemberPickHistory
}

func buildMemberHistory(
	historyByUser map[int64]map[int64]*memberWeekAccum,
	gamesByID map[string]db.Game,
) map[int64][]MemberWeekHistory {
	out := make(map[int64][]MemberWeekHistory, len(historyByUser))
	for userID, weeksMap := range historyByUser {
		weeks := make([]MemberWeekHistory, 0, len(weeksMap))
		for _, mwa := range weeksMap {
			mwa.totals.finalize()
			slices.SortFunc(mwa.picks, func(a, b MemberPickHistory) int {
				if c := compareGamesForOrder(a.Pick.GameID, b.Pick.GameID, gamesByID); c != 0 {
					return c
				}
				return cmp.Compare(a.Pick.ID, b.Pick.ID)
			})
			weeks = append(weeks, MemberWeekHistory{
				Week:   mwa.week,
				Label:  WeekLabel(mwa.week),
				Totals: mwa.totals,
				Picks:  mwa.picks,
			})
		}
		slices.SortFunc(weeks, func(a, b MemberWeekHistory) int {
			return compareWeeksDesc(a.Week, b.Week)
		})
		out[userID] = weeks
	}
	return out
}
