package record

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/replay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// WeeklyAwardCode identifies a deterministic Weekly Club Recap superlative.
type WeeklyAwardCode string

// Supported Weekly Club Recap superlative codes.
const (
	AwardWeeklyMVP             WeeklyAwardCode = "weekly_mvp"
	AwardCardiologistNightmare WeeklyAwardCode = "cardiologist_nightmare"
	AwardBrutalBeat            WeeklyAwardCode = "brutal_beat"
	AwardWeeklyTerrorist       WeeklyAwardCode = "weekly_terrorist"
	AwardHouseSlayer           WeeklyAwardCode = "house_slayer"
)

const (
	weeklyMVPMinDecidedLegs  = 2
	weeklyMVPFallbackMinOdds = 120
	cardiologistMaxTroughPct = 35
	brutalBeatMinPeakPct     = 50
)

// WeeklyAward is one earned superlative card on the Weekly Club Recap.
type WeeklyAward struct {
	Code       WeeklyAwardCode
	Title      string
	Tone       string // "praise", "wild", or "roast"
	WinnerName string
	StatLine   string
	Detail     string
	SlipID     int64 // optional drill-down link
}

// WeeklyCoOpSlip summarizes one graded Co-Op (or single-player) slip inside a
// Weekly Club Recap.
type WeeklyCoOpSlip struct {
	Slip           db.Slip
	ParlayGrade    string
	ParlayScore    int
	UnitsPL        float64
	ProcessOutcome analyzer.ProcessOutcome
	CombinedOdds   int
	Autopsy        progress.SweatAutopsy
}

// WeeklyCoOpSummary rolls up all graded Co-Op slips for a week.
type WeeklyCoOpSummary struct {
	TotalSlips int
	Wins       int
	Losses     int
	Pushes     int
	UnitsPL    float64
	Slips      []WeeklyCoOpSlip // newest-first
}

// WeeklyVersusMatch summarizes one graded Versus match inside a Weekly Club
// Recap.
type WeeklyVersusMatch struct {
	Slip           db.Slip
	RulesSummary   string
	WinnerName     string
	WinnerIsHouse  bool
	WinnerUserID   int64
	WinningOdds    int
	WinningDecimal float64
	CasherCount    int
	EnteredCount   int
	HouseWon       bool
}

// WeeklyVersusSummary rolls up all graded Versus matches for a week.
type WeeklyVersusSummary struct {
	TotalMatches    int
	GroupBeatsHouse int
	HouseWins       int
	TotalCashers    int
	Matches         []WeeklyVersusMatch // newest-first
}

// WeeklyPickEmSummary rolls up all decided Pick-Em picks for a week.
type WeeklyPickEmSummary struct {
	TotalPicks int
	Wins       int
	Losses     int
	Pushes     int
	HitPct     float64
	TopPickers []string
	TopWins    int
	TopDecided int
}

// WeeklyRecap holds a group's cross-mode recap and deterministic superlatives
// for one settled week.
type WeeklyRecap struct {
	Week         db.Week
	SettledWeeks []db.Week // newest-first
	CoOp         WeeklyCoOpSummary
	Versus       WeeklyVersusSummary
	PickEm       WeeklyPickEmSummary
	Awards       []WeeklyAward
}

type mvpLegEntry struct {
	userID int64
	name   string
	slipID int64
	leg    db.Leg
	dec    float64
}

type mvpMemberStats struct {
	userID     int64
	name       string
	won        int
	lost       int
	bestWinDec float64
	bestWinLeg db.Leg
	hasBestWin bool
}

type terroristStats struct {
	userID         int64
	name           string
	count          int
	maxCombinedDec float64
	worstLeg       string
	worstOdds      string
	worstSlipID    int64
}

type houseSlayerCandidate struct {
	userID int64
	name   string
	slipID int64
	slip   db.Slip
	dec    float64
}

// BuildWeeklyRecap computes the cross-mode Weekly Club Recap and deterministic
// Weekly Superlatives for week from preloaded graded slips, live probability
// snapshots, Pick-Em picks, users, and replay grades.
func BuildWeeklyRecap(
	week db.Week,
	settledWeeks []db.Week,
	slipsWithLegs []db.SlipWithLegs,
	snapshotsBySlip map[int64][]db.LiveProbSnapshot,
	pickEmPicks []db.PickEmPick,
	users []db.User,
	grades replay.RecordGrades,
) WeeklyRecap {
	recap := WeeklyRecap{
		Week:         week,
		SettledWeeks: settledWeeks,
		CoOp: WeeklyCoOpSummary{
			Slips: make([]WeeklyCoOpSlip, 0),
		},
		Versus: WeeklyVersusSummary{
			Matches: make([]WeeklyVersusMatch, 0),
		},
		Awards: make([]WeeklyAward, 0),
	}

	usersByID := indexUsers(users)
	userNames := make(map[int64]string, len(users))
	for _, u := range users {
		userNames[u.ID] = u.Name
	}

	lookupName := func(userID int64) string {
		if name := strings.TrimSpace(userNames[userID]); name != "" {
			return name
		}
		return fmt.Sprintf("Member %d", userID)
	}

	// Sort newest-first so Co-Op and Versus lists match Record Book ordering.
	sorted := slices.Clone(slipsWithLegs)
	slices.SortFunc(sorted, func(a, b db.SlipWithLegs) int {
		if c := b.Slip.CreatedAt.Compare(a.Slip.CreatedAt); c != 0 {
			return c
		}
		return cmp.Compare(b.Slip.ID, a.Slip.ID)
	})

	mvpByUser := make(map[int64]*mvpMemberStats)
	var winningLegs []mvpLegEntry
	terrorists := make(map[int64]*terroristStats)
	var slayerCandidates []houseSlayerCandidate

	for _, sw := range sorted {
		if sw.Slip.Status != db.SlipGraded {
			continue
		}

		if sw.Slip.Mode.IsVersus() {
			match, cashers := buildWeeklyVersusMatch(week, sw, usersByID, lookupName)
			recap.Versus.TotalMatches++
			if match.CasherCount > 0 {
				recap.Versus.GroupBeatsHouse++
				recap.Versus.TotalCashers += match.CasherCount
			} else if match.HouseWon {
				recap.Versus.HouseWins++
			}
			recap.Versus.Matches = append(recap.Versus.Matches, match)
			slayerCandidates = append(slayerCandidates, cashers...)

			recordMVPLegs(sw.Slip.ID, sw.Legs, mvpByUser, &winningLegs, lookupName)
			continue
		}

		if sw.Slip.Result != parlay.Won && sw.Slip.Result != parlay.Lost && sw.Slip.Result != parlay.Push {
			continue
		}

		recLegs := make([]Leg, 0, len(sw.Legs))
		parlayLegs := make([]parlay.Leg, 0, len(sw.Legs))
		for _, leg := range sw.Legs {
			recLegs = append(recLegs, Leg{
				ID:     leg.ID,
				SlipID: leg.SlipID,
				UserID: leg.UserID,
				Odds:   leg.Odds,
				Result: leg.Result,
				Grade:  grades.Legs[leg.ID],
			})
			parlayLegs = append(parlayLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  leg.Result,
			})
		}

		combinedDec := parlay.CombinedOdds(parlayLegs)
		unitsPL := slipUnitsPL(sw.Slip.Result, recLegs)
		slipGrade := grades.Slips[sw.Slip.ID]
		parlayScore := grades.SlipSummaries[sw.Slip.ID].ParlayScore
		outcome := analyzer.ClassifyProcessResult(slipGrade, sw.Slip.Result)
		autopsy := progress.BuildSweatAutopsy(sw.Slip, sw.Legs, userNames, snapshotsBySlip[sw.Slip.ID])

		recap.CoOp.TotalSlips++
		switch sw.Slip.Result {
		case parlay.Won:
			recap.CoOp.Wins++
		case parlay.Lost:
			recap.CoOp.Losses++
		case parlay.Push:
			recap.CoOp.Pushes++
		}
		recap.CoOp.UnitsPL += unitsPL
		recap.CoOp.Slips = append(recap.CoOp.Slips, WeeklyCoOpSlip{
			Slip:           sw.Slip,
			ParlayGrade:    slipGrade,
			ParlayScore:    parlayScore,
			UnitsPL:        unitsPL,
			ProcessOutcome: outcome,
			CombinedOdds:   parlay.DecimalToAmerican(combinedDec),
			Autopsy:        autopsy,
		})

		recordMVPLegs(sw.Slip.ID, sw.Legs, mvpByUser, &winningLegs, lookupName)

		if sw.Slip.Result == parlay.Lost && autopsy.SoleKillerUserID != 0 {
			st := terrorists[autopsy.SoleKillerUserID]
			if st == nil {
				st = &terroristStats{
					userID: autopsy.SoleKillerUserID,
					name:   lookupName(autopsy.SoleKillerUserID),
				}
				terrorists[autopsy.SoleKillerUserID] = st
			}
			st.count++
			if combinedDec > st.maxCombinedDec || (combinedDec == st.maxCombinedDec && sw.Slip.ID < st.worstSlipID) {
				st.maxCombinedDec = combinedDec
				st.worstLeg = autopsy.DecidingLeg
				st.worstOdds = formatOddsWithImplied(autopsy.DecidingPrice)
				st.worstSlipID = sw.Slip.ID
			}
		}
	}

	recap.PickEm = buildWeeklyPickEmSummary(pickEmPicks, lookupName)

	if award, ok := pickWeeklyMVP(mvpByUser, winningLegs); ok {
		recap.Awards = append(recap.Awards, award)
	}
	if award, ok := pickCardiologistNightmare(recap.CoOp.Slips); ok {
		recap.Awards = append(recap.Awards, award)
	}
	if award, ok := pickBrutalBeat(recap.CoOp.Slips); ok {
		recap.Awards = append(recap.Awards, award)
	}
	if award, ok := pickWeeklyTerrorist(terrorists); ok {
		recap.Awards = append(recap.Awards, award)
	}
	if award, ok := pickHouseSlayer(slayerCandidates); ok {
		recap.Awards = append(recap.Awards, award)
	}

	return recap
}

func buildWeeklyVersusMatch(
	week db.Week,
	sw db.SlipWithLegs,
	usersByID map[int64]db.User,
	lookupName func(int64) string,
) (WeeklyVersusMatch, []houseSlayerCandidate) {
	candidates, _ := versusCandidates(sw.Legs, usersByID)
	standings := slips.RankVersus(sw.Slip, candidates, sw.Legs, nil)
	entry := buildVersusSlipEntry(db.GradedSlip{Slip: sw.Slip, Week: week}, standings)

	match := WeeklyVersusMatch{
		Slip:          sw.Slip,
		RulesSummary:  entry.RulesSummary,
		WinnerName:    entry.WinnerName,
		WinnerIsHouse: entry.WinnerIsHouse,
		CasherCount:   entry.CasherCount,
		EnteredCount:  entry.EnteredCount,
		HouseWon:      entry.HouseWon,
	}

	var cashers []houseSlayerCandidate
	for _, row := range standings.Rows {
		if row.IsHouse || row.Status != slips.VersusStatusWon {
			continue
		}
		cashers = append(cashers, houseSlayerCandidate{
			userID: row.User.ID,
			name:   lookupName(row.User.ID),
			slipID: sw.Slip.ID,
			slip:   sw.Slip,
			dec:    row.CombinedDecimal,
		})
		if row.Rank == 1 && match.WinnerUserID == 0 {
			match.WinnerUserID = row.User.ID
			match.WinningDecimal = row.CombinedDecimal
			match.WinningOdds = parlay.DecimalToAmerican(row.CombinedDecimal)
		}
	}

	return match, cashers
}

func recordMVPLegs(
	slipID int64,
	legs []db.Leg,
	byUser map[int64]*mvpMemberStats,
	winningLegs *[]mvpLegEntry,
	lookupName func(int64) string,
) {
	for _, leg := range legs {
		if leg.Result != parlay.Won && leg.Result != parlay.Lost {
			continue
		}
		st := byUser[leg.UserID]
		if st == nil {
			st = &mvpMemberStats{
				userID: leg.UserID,
				name:   lookupName(leg.UserID),
			}
			byUser[leg.UserID] = st
		}
		if leg.Result == parlay.Won {
			st.won++
			dec := parlay.AmericanToDecimal(leg.Odds)
			if !st.hasBestWin || dec > st.bestWinDec || (dec == st.bestWinDec && leg.ID < st.bestWinLeg.ID) {
				st.hasBestWin = true
				st.bestWinDec = dec
				st.bestWinLeg = leg
			}
			*winningLegs = append(*winningLegs, mvpLegEntry{
				userID: leg.UserID,
				name:   st.name,
				slipID: slipID,
				leg:    leg,
				dec:    dec,
			})
		} else {
			st.lost++
		}
	}
}

func buildWeeklyPickEmSummary(picks []db.PickEmPick, lookupName func(int64) string) WeeklyPickEmSummary {
	type pickerCount struct {
		userID int64
		name   string
		wins   int
		losses int
	}

	var summary WeeklyPickEmSummary
	byUser := make(map[int64]*pickerCount)

	for _, p := range picks {
		if p.Result != parlay.Won && p.Result != parlay.Lost && p.Result != parlay.Push {
			continue
		}
		summary.TotalPicks++
		switch p.Result {
		case parlay.Won:
			summary.Wins++
		case parlay.Lost:
			summary.Losses++
		case parlay.Push:
			summary.Pushes++
		}
		if p.Result == parlay.Push {
			continue
		}
		pc := byUser[p.UserID]
		if pc == nil {
			pc = &pickerCount{userID: p.UserID, name: lookupName(p.UserID)}
			byUser[p.UserID] = pc
		}
		if p.Result == parlay.Won {
			pc.wins++
		} else {
			pc.losses++
		}
	}

	decided := summary.Wins + summary.Losses
	if decided > 0 {
		summary.HitPct = float64(summary.Wins) / float64(decided) * 100
	}

	var bestWins, bestDecided int
	var top []*pickerCount
	for _, pc := range byUser {
		if pc.wins == 0 {
			continue
		}
		pcDecided := pc.wins + pc.losses
		cmpRes := 0
		if len(top) > 0 {
			// Compare wins first, then Hit% via exact cross-multiplication.
			if c := cmp.Compare(pc.wins, bestWins); c != 0 {
				cmpRes = c
			} else {
				cmpRes = cmp.Compare(pc.wins*bestDecided, bestWins*pcDecided)
			}
		}
		if len(top) == 0 || cmpRes > 0 {
			bestWins = pc.wins
			bestDecided = pcDecided
			top = []*pickerCount{pc}
		} else if cmpRes == 0 {
			top = append(top, pc)
		}
	}
	slices.SortFunc(top, func(a, b *pickerCount) int {
		if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
			return c
		}
		return cmp.Compare(a.userID, b.userID)
	})
	summary.TopWins = bestWins
	summary.TopDecided = bestDecided
	for _, pc := range top {
		summary.TopPickers = append(summary.TopPickers, pc.name)
	}
	return summary
}

func pickWeeklyMVP(byUser map[int64]*mvpMemberStats, winningLegs []mvpLegEntry) (WeeklyAward, bool) {
	var qualified []*mvpMemberStats
	for _, st := range byUser {
		if st.won+st.lost >= weeklyMVPMinDecidedLegs {
			qualified = append(qualified, st)
		}
	}
	if len(qualified) > 0 {
		slices.SortFunc(qualified, func(a, b *mvpMemberStats) int {
			aDecided := a.won + a.lost
			bDecided := b.won + b.lost
			// Highest Hit% via cross-multiplication.
			if c := cmp.Compare(b.won*aDecided, a.won*bDecided); c != 0 {
				return c
			}
			// Longest winning leg odds.
			if c := cmp.Compare(b.bestWinDec, a.bestWinDec); c != 0 {
				return c
			}
			// Most won legs.
			if c := cmp.Compare(b.won, a.won); c != 0 {
				return c
			}
			if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
				return c
			}
			return cmp.Compare(a.userID, b.userID)
		})
		w := qualified[0]
		decided := w.won + w.lost
		pct := int(float64(w.won)/float64(decided)*100 + 0.5)
		detail := ""
		if w.hasBestWin {
			detail = fmt.Sprintf(
				"Best hit: %s at %s",
				w.bestWinLeg.Selection,
				formatOddsWithImplied(w.bestWinLeg.Odds),
			)
		}
		return WeeklyAward{
			Code:       AwardWeeklyMVP,
			Title:      "Weekly MVP",
			Tone:       "praise",
			WinnerName: w.name,
			StatLine:   fmt.Sprintf("%d-%d (%d%%) across decided legs", w.won, w.lost, pct),
			Detail:     detail,
		}, true
	}

	var dogs []mvpLegEntry
	for _, entry := range winningLegs {
		if entry.leg.Odds >= weeklyMVPFallbackMinOdds {
			dogs = append(dogs, entry)
		}
	}
	if len(dogs) == 0 {
		return WeeklyAward{}, false
	}
	slices.SortFunc(dogs, func(a, b mvpLegEntry) int {
		if c := cmp.Compare(b.dec, a.dec); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
			return c
		}
		return cmp.Compare(a.leg.ID, b.leg.ID)
	})
	best := dogs[0]
	return WeeklyAward{
		Code:       AwardWeeklyMVP,
		Title:      "Weekly MVP",
		Tone:       "praise",
		WinnerName: best.name,
		StatLine:   "Longest hit of the week: " + formatOddsWithImplied(best.leg.Odds),
		Detail:     best.leg.Selection,
		SlipID:     best.slipID,
	}, true
}

func pickCardiologistNightmare(coopSlips []WeeklyCoOpSlip) (WeeklyAward, bool) {
	var best *WeeklyCoOpSlip
	for i := range coopSlips {
		s := &coopSlips[i]
		if s.Slip.Result != parlay.Won || !s.Autopsy.HasSnapshots {
			continue
		}
		if s.Autopsy.ExtremePct > cardiologistMaxTroughPct {
			continue
		}
		if best == nil ||
			s.Autopsy.ExtremePct < best.Autopsy.ExtremePct ||
			(s.Autopsy.ExtremePct == best.Autopsy.ExtremePct && s.Autopsy.SwingDeltaPct > best.Autopsy.SwingDeltaPct) ||
			(s.Autopsy.ExtremePct == best.Autopsy.ExtremePct &&
				s.Autopsy.SwingDeltaPct == best.Autopsy.SwingDeltaPct &&
				s.Slip.ID < best.Slip.ID) {
			best = s
		}
	}
	if best == nil {
		return WeeklyAward{}, false
	}

	stat := fmt.Sprintf("Dipped to %d%% and still cashed", best.Autopsy.ExtremePct)
	if best.Autopsy.ExtremeClock != "" {
		stat = fmt.Sprintf("Dipped to %d%% in %s and still cashed", best.Autopsy.ExtremePct, best.Autopsy.ExtremeClock)
	}
	detail := best.Autopsy.Headline
	if best.Autopsy.SwingNote != "" {
		detail = best.Autopsy.SwingNote
	}
	return WeeklyAward{
		Code:       AwardCardiologistNightmare,
		Title:      "Cardiologist's Nightmare",
		Tone:       "wild",
		WinnerName: best.Slip.Name,
		StatLine:   stat,
		Detail:     detail,
		SlipID:     best.Slip.ID,
	}, true
}

func pickBrutalBeat(coopSlips []WeeklyCoOpSlip) (WeeklyAward, bool) {
	var best *WeeklyCoOpSlip
	for i := range coopSlips {
		s := &coopSlips[i]
		if s.Slip.Result != parlay.Lost || !s.Autopsy.HasSnapshots {
			continue
		}
		if s.Autopsy.ExtremePct < brutalBeatMinPeakPct {
			continue
		}
		if best == nil ||
			s.Autopsy.ExtremePct > best.Autopsy.ExtremePct ||
			(s.Autopsy.ExtremePct == best.Autopsy.ExtremePct && s.Autopsy.SwingDeltaPct < best.Autopsy.SwingDeltaPct) ||
			(s.Autopsy.ExtremePct == best.Autopsy.ExtremePct &&
				s.Autopsy.SwingDeltaPct == best.Autopsy.SwingDeltaPct &&
				s.Slip.ID < best.Slip.ID) {
			best = s
		}
	}
	if best == nil {
		return WeeklyAward{}, false
	}

	stat := fmt.Sprintf("Peaked at %d%% before it unraveled", best.Autopsy.ExtremePct)
	switch {
	case best.Autopsy.HasSwing && best.Autopsy.SwingNote != "" && best.Autopsy.ExtremeClock != "":
		stat = fmt.Sprintf(
			"Peaked at %d%% in %s, then %d%% on %s",
			best.Autopsy.ExtremePct,
			best.Autopsy.ExtremeClock,
			best.Autopsy.SwingDeltaPct,
			best.Autopsy.SwingNote,
		)
	case best.Autopsy.HasSwing && best.Autopsy.SwingNote != "":
		stat = fmt.Sprintf(
			"Peaked at %d%%, then %d%% on %s",
			best.Autopsy.ExtremePct,
			best.Autopsy.SwingDeltaPct,
			best.Autopsy.SwingNote,
		)
	case best.Autopsy.ExtremeClock != "":
		stat = fmt.Sprintf(
			"Peaked at %d%% in %s before it unraveled",
			best.Autopsy.ExtremePct,
			best.Autopsy.ExtremeClock,
		)
	}

	detail := best.Autopsy.Headline
	if best.Autopsy.SoleKillerUserID != 0 && best.Autopsy.DecidingLeg != "" {
		detail = "Sole killer: " + best.Autopsy.DecidingLeg
	}
	return WeeklyAward{
		Code:       AwardBrutalBeat,
		Title:      "Brutal Beat",
		Tone:       "roast",
		WinnerName: best.Slip.Name,
		StatLine:   stat,
		Detail:     detail,
		SlipID:     best.Slip.ID,
	}, true
}

func pickWeeklyTerrorist(byUser map[int64]*terroristStats) (WeeklyAward, bool) {
	if len(byUser) == 0 {
		return WeeklyAward{}, false
	}
	var winners []*terroristStats
	for _, st := range byUser {
		if len(winners) == 0 ||
			st.count > winners[0].count ||
			(st.count == winners[0].count && st.maxCombinedDec > winners[0].maxCombinedDec) {
			winners = []*terroristStats{st}
		} else if st.count == winners[0].count && st.maxCombinedDec == winners[0].maxCombinedDec {
			winners = append(winners, st)
		}
	}
	slices.SortFunc(winners, func(a, b *terroristStats) int {
		if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
			return c
		}
		return cmp.Compare(a.userID, b.userID)
	})

	names := make([]string, 0, len(winners))
	details := make([]string, 0, len(winners))
	for _, w := range winners {
		names = append(names, w.name)
		legText := w.worstLeg
		if w.worstOdds != "" {
			legText = fmt.Sprintf("%s at %s", w.worstLeg, w.worstOdds)
		}
		details = append(details, legText)
	}

	count := winners[0].count
	stat := "1 sole killer"
	if count > 1 {
		stat = fmt.Sprintf("%d sole killers", count)
	}
	detail := details[0]
	if len(details) > 1 {
		detail = strings.Join(details, " · ")
	}
	return WeeklyAward{
		Code:       AwardWeeklyTerrorist,
		Title:      "Terrorist of the Week",
		Tone:       "roast",
		WinnerName: strings.Join(names, " & "),
		StatLine:   stat,
		Detail:     detail,
		SlipID:     winners[0].worstSlipID,
	}, true
}

func pickHouseSlayer(candidates []houseSlayerCandidate) (WeeklyAward, bool) {
	if len(candidates) == 0 {
		return WeeklyAward{}, false
	}
	slices.SortFunc(candidates, func(a, b houseSlayerCandidate) int {
		if c := cmp.Compare(b.dec, a.dec); c != 0 {
			return c
		}
		if c := strings.Compare(strings.ToLower(a.name), strings.ToLower(b.name)); c != 0 {
			return c
		}
		if c := cmp.Compare(a.userID, b.userID); c != 0 {
			return c
		}
		return cmp.Compare(a.slipID, b.slipID)
	})
	best := candidates[0]
	odds := formatOddsWithImplied(parlay.DecimalToAmerican(best.dec))
	return WeeklyAward{
		Code:       AwardHouseSlayer,
		Title:      "House Slayer",
		Tone:       "praise",
		WinnerName: best.name,
		StatLine:   fmt.Sprintf("Cashed %s vs. The House", odds),
		Detail:     best.slip.Name,
		SlipID:     best.slipID,
	}, true
}

// formatOddsWithImplied prints a price with its break-even implied chance for
// prose recap and tag copy, such as "+145 (41% implied)".
func formatOddsWithImplied(odds int) string {
	price := formatAmericanOdds(odds)
	if price == "" {
		return ""
	}
	if chance := analyzer.HitChanceFromPrice(odds); chance.Percent != "" {
		return price + " (" + chance.Percent + " implied)"
	}
	return price
}

func formatAmericanOdds(odds int) string {
	if odds == 0 {
		return ""
	}
	if odds > 0 {
		return fmt.Sprintf("+%d", odds)
	}
	return strconv.Itoa(odds)
}
