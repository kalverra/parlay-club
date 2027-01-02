package analyzer

import (
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

const (
	// VacatedMinGamesPlayed is the minimum prior games (>= 5 snaps) required
	// for an injured player to count as a meaningful vacated contributor.
	VacatedMinGamesPlayed = 2
	// VacatedMaxConsecMissed is the maximum consecutive prior team games an
	// injured player may have missed and still count as a fresh absence.
	VacatedMaxConsecMissed = 1
	// VacatedMinOffenseSnaps is the snap floor for counting a game as played.
	VacatedMinOffenseSnaps = 5

	// VacatedMinPlayerTargetShare is the minimum per-player target share for an
	// absent WR/TE to contribute to vacated receiving volume.
	VacatedMinPlayerTargetShare = 0.12
	// VacatedMinTotalTargetShare is the minimum combined fresh vacated target
	// share needed to flag receiving beneficiaries.
	VacatedMinTotalTargetShare = 0.15
	// VacatedMinBeneficiaryTargetShare is the minimum prior target share for a
	// structural (top-3) active WR/TE beneficiary.
	VacatedMinBeneficiaryTargetShare = 0.08
	// VacatedMaxPassRank is the active pass-catcher depth rank cap.
	VacatedMaxPassRank = 3

	// VacatedMinPlayerCarryShare is the minimum per-player carry share for an
	// absent RB to contribute to vacated rushing volume.
	VacatedMinPlayerCarryShare = 0.25
	// VacatedMinTotalCarryShare is the minimum combined fresh vacated carry
	// share needed to flag rushing beneficiaries.
	VacatedMinTotalCarryShare = 0.30
	// VacatedMaxRushRank is the active RB depth rank cap.
	VacatedMaxRushRank = 2

	// VacatedMinQBSnapPct is the minimum snap share for a QB to count as starter.
	VacatedMinQBSnapPct = 0.50

	// VacatedMinEmpGames is the minimum prior "with X" and "without X" games
	// required for an empirical teammate correlation split.
	VacatedMinEmpGames = 2
	// VacatedMinEmpTargetDelta is the minimum empirical target lift without X.
	VacatedMinEmpTargetDelta = 1.5
	// VacatedMinEmpCarryDelta is the minimum empirical carry lift without X.
	VacatedMinEmpCarryDelta = 2.5
)

// LookupVacatedImpact finds a player's computed vacated-usage impact on team
// by athlete ID, falling back to normalized full name.
func (g Game) LookupVacatedImpact(team, playerID, playerName string) (VacatedImpact, bool) {
	byPlayer := g.VacatedImpact[team]
	if len(byPlayer) == 0 {
		return VacatedImpact{}, false
	}
	if playerID != "" {
		if imp, ok := byPlayer[playerID]; ok {
			return imp, true
		}
	}
	if norm := db.NormalizePlayerName(playerName); norm != "" {
		if imp, ok := byPlayer[norm]; ok {
			return imp, true
		}
	}
	return VacatedImpact{}, false
}

// IsInjuryMeaningfulAndFresh reports whether an enriched injury represents a
// meaningful, recently active contributor rather than practice-squad, depth,
// or stale long-term IR noise.
func IsInjuryMeaningfulAndFresh(inj Injury) bool {
	if !inj.HasUsageHistory {
		return true
	}
	if inj.GamesPlayed < VacatedMinGamesPlayed || inj.ConsecMissedGames > VacatedMaxConsecMissed {
		return false
	}
	switch db.NormalizePosition(inj.Position) {
	case "WR", "TE":
		return inj.AvgTargetShare >= VacatedMinPlayerTargetShare
	case "RB":
		return inj.AvgCarryShare >= VacatedMinPlayerCarryShare
	case "QB":
		return inj.AvgSnapPct >= VacatedMinQBSnapPct
	default:
		return false
	}
}

func isOutStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "out", "ir", "injured reserve":
		return true
	default:
		return false
	}
}

func playedVacatedGame(r db.NFLverseVacatedRow) bool {
	if r.OffenseSnaps >= VacatedMinOffenseSnaps {
		return true
	}
	return r.OffenseSnaps == 0 && (r.Targets > 0 || r.Carries > 0 || r.PassAtt > 0)
}

type vacatedWeekStat struct {
	targets int
	carries int
}

type teamPlayerSummary struct {
	id      string
	name    string
	pos     string
	games   int
	snapSum float64
	tsSum   float64
	csSum   float64
	byWeek  map[int]vacatedWeekStat
	avgSnap float64
	avgTS   float64
	avgCS   float64
}

type absentStarter struct {
	id   string
	name string
	pos  string
	ps   *teamPlayerSummary
}

type teamVacatedAbsent struct {
	outIDs      map[string]bool
	absentRec   []absentStarter
	absentRush  []absentStarter
	vacTgtShare float64
	vacCarShare float64
	qbOut       bool
}

// GroupVacatedRowsByTeam buckets compact vacated-usage rows by team in a
// single pass so multi-game enrichment avoids rescanning the full slice per team.
func GroupVacatedRowsByTeam(rows []db.NFLverseVacatedRow) map[string][]db.NFLverseVacatedRow {
	if len(rows) == 0 {
		return nil
	}
	byTeam := make(map[string][]db.NFLverseVacatedRow, 32)
	for _, r := range rows {
		if r.Team == "" {
			continue
		}
		byTeam[r.Team] = append(byTeam[r.Team], r)
	}
	return byTeam
}

// EnrichGameInjuriesFromVacatedRows enriches game.Injuries and populates
// game.VacatedImpact using pre-bucketed compact team rows.
func EnrichGameInjuriesFromVacatedRows(
	game *Game,
	rowsByTeam map[string][]db.NFLverseVacatedRow,
	beforeWeek int,
) {
	if game == nil || len(rowsByTeam) == 0 {
		return
	}
	for _, team := range []string{game.Away, game.Home} {
		if team == "" || len(game.Injuries[team]) == 0 {
			continue
		}
		if teamRows := rowsByTeam[team]; len(teamRows) > 0 {
			enrichTeamVacatedRows(game, team, teamRows, beforeWeek)
		}
	}
}

// EnrichGameInjuriesAndVacated enriches game.Injuries with prior nflverse usage
// and recency stats and populates game.VacatedImpact for active beneficiaries
// on both teams. When beforeWeek > 0, only rows with WeekNum < beforeWeek are
// used (leak-free replay).
func EnrichGameInjuriesAndVacated(game *Game, rows []db.NFLversePlayerWeek, beforeWeek int) {
	if game == nil || len(rows) == 0 {
		return
	}
	for _, team := range []string{game.Away, game.Home} {
		if team == "" {
			continue
		}
		var teamRows []db.NFLverseVacatedRow
		for _, r := range rows {
			if r.Team != team {
				continue
			}
			teamRows = append(teamRows, db.NFLverseVacatedRow{
				ESPNID:       r.ESPNID,
				WeekNum:      r.WeekNum,
				Team:         r.Team,
				PlayerName:   r.PlayerName,
				Position:     r.Position,
				OffenseSnaps: r.OffenseSnaps,
				OffensePct:   r.OffensePct,
				TargetShare:  r.TargetShare,
				CarryShare:   r.CarryShare,
				Targets:      r.Targets,
				Carries:      r.Carries,
				PassAtt:      r.PassAtt,
			})
		}
		if len(teamRows) > 0 {
			enrichTeamVacatedRows(game, team, teamRows, beforeWeek)
		}
	}
}

func enrichTeamVacatedRows(game *Game, team string, rows []db.NFLverseVacatedRow, beforeWeek int) {
	teamWeeks, players, nameToID := summarizeTeamPlayerWeeks(rows, beforeWeek)
	if len(teamWeeks) == 0 {
		return
	}
	if game.HasVacatedHistory == nil {
		game.HasVacatedHistory = make(map[string]bool, 2)
	}
	game.HasVacatedHistory[team] = true

	injs := game.Injuries[team]
	if len(injs) == 0 {
		return
	}

	enrichedInjs, abs := enrichTeamInjuries(injs, players, nameToID, teamWeeks)
	game.Injuries[team] = enrichedInjs

	recOutNames := topAbsentNames(abs.absentRec, func(s absentStarter) float64 { return s.ps.avgTS })
	rushOutNames := topAbsentNames(abs.absentRush, func(s absentStarter) float64 { return s.ps.avgCS })

	hasRecVac := !abs.qbOut && abs.vacTgtShare >= VacatedMinTotalTargetShare && len(recOutNames) > 0
	hasRushVac := abs.vacCarShare >= VacatedMinTotalCarryShare && len(rushOutNames) > 0
	if !hasRecVac && !hasRushVac {
		return
	}

	passRank, rushRank := rankActiveSkillPlayers(players, abs.outIDs)
	teamImpact := buildTeamVacatedImpact(
		players, abs, teamWeeks, passRank, rushRank,
		hasRecVac, hasRushVac, recOutNames, rushOutNames,
	)
	if len(teamImpact) > 0 {
		if game.VacatedImpact == nil {
			game.VacatedImpact = make(map[string]map[string]VacatedImpact, 2)
		}
		game.VacatedImpact[team] = teamImpact
	}
}

func summarizeTeamPlayerWeeks(
	rows []db.NFLverseVacatedRow,
	beforeWeek int,
) ([]int, map[string]*teamPlayerSummary, map[string]string) {
	weekSet := make(map[int]struct{}, 18)
	players := make(map[string]*teamPlayerSummary, 64)
	nameToID := make(map[string]string, 64)

	for _, r := range rows {
		if beforeWeek > 0 && r.WeekNum >= beforeWeek {
			continue
		}
		weekSet[r.WeekNum] = struct{}{}
		pid := r.ESPNID
		if pid == "" {
			pid = db.NormalizePlayerName(r.PlayerName)
		}
		if pid == "" {
			continue
		}
		ps := players[pid]
		if ps == nil {
			ps = &teamPlayerSummary{
				id:     pid,
				name:   r.PlayerName,
				pos:    db.NormalizePosition(r.Position),
				byWeek: make(map[int]vacatedWeekStat, 16),
			}
			players[pid] = ps
		}
		if ps.name == "" && r.PlayerName != "" {
			ps.name = r.PlayerName
		}
		if pos := db.NormalizePosition(r.Position); pos != "" {
			ps.pos = pos
		}
		if norm := db.NormalizePlayerName(r.PlayerName); norm != "" {
			nameToID[norm] = pid
		}
		if playedVacatedGame(r) {
			ps.games++
			ps.snapSum += r.OffensePct
			ps.tsSum += r.TargetShare
			ps.csSum += r.CarryShare
			ps.byWeek[r.WeekNum] = vacatedWeekStat{targets: r.Targets, carries: r.Carries}
		}
	}

	if len(weekSet) == 0 {
		return nil, nil, nil
	}
	teamWeeks := make([]int, 0, len(weekSet))
	for w := range weekSet {
		teamWeeks = append(teamWeeks, w)
	}
	slices.Sort(teamWeeks)

	for _, ps := range players {
		if ps.games > 0 {
			f := float64(ps.games)
			ps.avgSnap = ps.snapSum / f
			ps.avgTS = ps.tsSum / f
			ps.avgCS = ps.csSum / f
		}
	}
	return teamWeeks, players, nameToID
}

func enrichTeamInjuries(
	injs []Injury,
	players map[string]*teamPlayerSummary,
	nameToID map[string]string,
	teamWeeks []int,
) ([]Injury, teamVacatedAbsent) {
	enriched := make([]Injury, len(injs))
	copy(enriched, injs)
	abs := teamVacatedAbsent{
		outIDs: make(map[string]bool),
	}

	for i := range enriched {
		inj := &enriched[i]
		inj.HasUsageHistory = true

		pid, ps := resolvePlayerSummary(inj.AthleteID, inj.FullName, players, nameToID)
		if ps != nil {
			inj.GamesPlayed = ps.games
			inj.AvgSnapPct = ps.avgSnap
			inj.AvgTargetShare = ps.avgTS
			inj.AvgCarryShare = ps.avgCS
			inj.ConsecMissedGames = countConsecMissed(ps.byWeek, teamWeeks)
		} else {
			inj.ConsecMissedGames = len(teamWeeks)
		}

		if !isOutStatus(inj.Status) {
			continue
		}
		if pid != "" {
			abs.outIDs[pid] = true
		}
		if !IsInjuryMeaningfulAndFresh(*inj) || ps == nil {
			continue
		}

		pos := db.NormalizePosition(inj.Position)
		if pos == "" {
			pos = ps.pos
		}
		switch pos {
		case "QB":
			abs.qbOut = true
		case "WR", "TE":
			abs.vacTgtShare += ps.avgTS
			abs.absentRec = append(abs.absentRec, absentStarter{id: pid, name: inj.FullName, pos: pos, ps: ps})
		case "RB":
			abs.vacCarShare += ps.avgCS
			abs.absentRush = append(abs.absentRush, absentStarter{id: pid, name: inj.FullName, pos: pos, ps: ps})
		}
	}
	return enriched, abs
}

func resolvePlayerSummary(
	athleteID, fullName string,
	players map[string]*teamPlayerSummary,
	nameToID map[string]string,
) (string, *teamPlayerSummary) {
	if ps := players[athleteID]; ps != nil {
		return athleteID, ps
	}
	if fullName != "" {
		if resolved, ok := nameToID[db.NormalizePlayerName(fullName)]; ok {
			return resolved, players[resolved]
		}
	}
	return athleteID, nil
}

func topAbsentNames(absent []absentStarter, share func(absentStarter) float64) []string {
	slices.SortFunc(absent, func(a, b absentStarter) int {
		sa, sb := share(a), share(b)
		if sa > sb {
			return -1
		}
		if sa < sb {
			return 1
		}
		return strings.Compare(a.name, b.name)
	})
	names := make([]string, 0, min(len(absent), 2))
	for _, x := range absent {
		if x.name != "" && !slices.Contains(names, x.name) {
			names = append(names, x.name)
			if len(names) == 2 {
				break
			}
		}
	}
	return names
}

func rankActiveSkillPlayers(
	players map[string]*teamPlayerSummary,
	outIDs map[string]bool,
) (map[string]int, map[string]int) {
	var activePass []*teamPlayerSummary
	var activeRush []*teamPlayerSummary
	for pid, ps := range players {
		if outIDs[pid] || ps.games < VacatedMinGamesPlayed {
			continue
		}
		switch ps.pos {
		case "WR", "TE":
			activePass = append(activePass, ps)
		case "RB":
			activeRush = append(activeRush, ps)
		}
	}
	sortByShare := func(list []*teamPlayerSummary, share func(*teamPlayerSummary) float64) map[string]int {
		slices.SortFunc(list, func(a, b *teamPlayerSummary) int {
			sa, sb := share(a), share(b)
			if sa > sb {
				return -1
			}
			if sa < sb {
				return 1
			}
			return strings.Compare(a.id, b.id)
		})
		ranks := make(map[string]int, len(list))
		for i, ps := range list {
			ranks[ps.id] = i + 1
		}
		return ranks
	}
	return sortByShare(activePass, func(p *teamPlayerSummary) float64 { return p.avgTS }),
		sortByShare(activeRush, func(p *teamPlayerSummary) float64 { return p.avgCS })
}

func buildTeamVacatedImpact(
	players map[string]*teamPlayerSummary,
	abs teamVacatedAbsent,
	teamWeeks []int,
	passRank, rushRank map[string]int,
	hasRecVac, hasRushVac bool,
	recOutNames, rushOutNames []string,
) map[string]VacatedImpact {
	teamImpact := make(map[string]VacatedImpact)
	for pid, ps := range players {
		if abs.outIDs[pid] || ps.games < VacatedMinGamesPlayed {
			continue
		}
		var imp VacatedImpact
		if hasRecVac && (ps.pos == "WR" || ps.pos == "TE") {
			bestDelta, bestWithout := bestEmpiricalDelta(ps, abs.absentRec, teamWeeks, true)
			structural := passRank[pid] >= 1 && passRank[pid] <= VacatedMaxPassRank &&
				ps.avgTS >= VacatedMinBeneficiaryTargetShare
			empirical := bestWithout >= VacatedMinEmpGames && bestDelta >= VacatedMinEmpTargetDelta
			if structural || empirical {
				imp.Receiving = true
				imp.ReceivingOut = recOutNames
				imp.VacatedTgtShr = abs.vacTgtShare
				imp.EmpTargetDelta = bestDelta
				imp.EmpWithoutGames = bestWithout
			}
		}
		if hasRushVac && ps.pos == "RB" {
			bestDelta, bestWithout := bestEmpiricalDelta(ps, abs.absentRush, teamWeeks, false)
			structural := rushRank[pid] >= 1 && rushRank[pid] <= VacatedMaxRushRank
			empirical := bestWithout >= VacatedMinEmpGames && bestDelta >= VacatedMinEmpCarryDelta
			if structural || empirical {
				imp.Rushing = true
				imp.RushingOut = rushOutNames
				imp.VacatedCarShr = abs.vacCarShare
				imp.EmpCarryDelta = bestDelta
				if bestWithout > imp.EmpWithoutGames {
					imp.EmpWithoutGames = bestWithout
				}
			}
		}
		if imp.Receiving || imp.Rushing {
			teamImpact[pid] = imp
			if norm := db.NormalizePlayerName(ps.name); norm != "" {
				teamImpact[norm] = imp
			}
		}
	}
	return teamImpact
}

func countConsecMissed(played map[int]vacatedWeekStat, teamWeeks []int) int {
	consec := 0
	for _, teamWeek := range slices.Backward(teamWeeks) {
		if _, ok := played[teamWeek]; ok {
			break
		}
		consec++
	}
	return consec
}

func bestEmpiricalDelta(
	y *teamPlayerSummary,
	absent []absentStarter,
	teamWeeks []int,
	receiving bool,
) (float64, int) {
	var bestDelta float64
	var bestWithout int
	for _, x := range absent {
		if x.ps == nil || x.id == y.id {
			continue
		}
		var withSum, withoutSum float64
		var withN, withoutN int
		for _, w := range teamWeeks {
			yr, yPlayed := y.byWeek[w]
			if !yPlayed {
				continue
			}
			val := float64(yr.carries)
			if receiving {
				val = float64(yr.targets)
			}
			if _, xPlayed := x.ps.byWeek[w]; xPlayed {
				withSum += val
				withN++
			} else {
				withoutSum += val
				withoutN++
			}
		}
		if withN >= VacatedMinEmpGames && withoutN >= VacatedMinEmpGames {
			delta := (withoutSum / float64(withoutN)) - (withSum / float64(withN))
			if delta > bestDelta {
				bestDelta = delta
				bestWithout = withoutN
			}
		}
	}
	return bestDelta, bestWithout
}
