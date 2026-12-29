package analyzer

import (
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/db"
)

// LintSeverity orders a construction finding from friendliest to loudest.
type LintSeverity int

// The three lint levels. The zero value is Green, so a finding built without a
// severity stays a friendly note.
const (
	// LintGreen is a leg combination that moves together.
	LintGreen LintSeverity = iota
	// LintYellow is a heads-up about a crowded or restricted build.
	LintYellow
	// LintRed is a real construction conflict.
	LintRed
)

// LintFinding is one construction-linter result. A surface renders Title and
// Detail as a banner and scrolls to the legs named in LegIDs.
type LintFinding struct {
	Code     string
	Severity LintSeverity
	Title    string
	Detail   string
	LegIDs   []int64
	SameGame bool // every named leg is in one game
}

// lintSameGameNote is appended once per game to the first Green finding inside
// that game, because the books price the correlation down.
const lintSameGameNote = "Books know these move together, so same-game payouts come in lower than the straight math."

// Lint runs the construction rules over a slip and returns de-duplicated
// findings sorted Red, Yellow, then Green, and by first leg in slip order.
// Legs with an OTHER market, no game, or an unknown game are skipped, matching
// the warning rules.
func Lint(legs []Leg, games map[string]Game) []LintFinding {
	ctx := &lintContext{
		games:          games,
		position:       make(map[int64]int, len(legs)),
		legGame:        make(map[int64]string, len(legs)),
		foldedUnderIDs: make(map[int64]bool),
	}
	for i, leg := range legs {
		ctx.position[leg.ID] = i
		if leg.Market == marketOther || leg.GameID == "" {
			continue
		}
		if _, ok := games[leg.GameID]; !ok {
			continue
		}
		ctx.legGame[leg.ID] = leg.GameID
		ctx.legs = append(ctx.legs, leg)
	}
	return ctx.run()
}

// lintContext is the filtered input shared by every construction rule.
type lintContext struct {
	legs           []Leg
	games          map[string]Game
	position       map[int64]int
	legGame        map[int64]string
	foldedUnderIDs map[int64]bool
}

func (c *lintContext) run() []LintFinding {
	findings := make([]LintFinding, 0, len(c.legs))
	findings = append(findings, c.totalContradiction()...)
	findings = append(findings, c.totalOverContradiction()...)
	findings = append(findings, c.favSpreadUnder()...)
	findings = append(findings, c.passVsRush()...)
	findings = append(findings, c.dogSpreadFavML()...)
	findings = append(findings, c.trailingRB()...)
	findings = append(findings, c.blowoutPassing()...)
	findings = append(findings, c.bookRefuses()...)
	findings = append(findings, c.oneGamePile()...)
	findings = append(findings, c.sameGameParlay()...)
	findings = append(findings, c.tdCluster()...)
	findings = append(findings, c.receiverCluster()...)
	findings = append(findings, c.injuredPlayer()...)
	findings = append(findings, c.weatherOver()...)
	findings = append(findings, c.bookMayRefuse()...)
	findings = append(findings, c.passCatchStack()...)
	findings = append(findings, c.quietGameStack()...)
	findings = append(findings, c.favRBTouchdown()...)
	findings = append(findings, c.dogPassingStack()...)
	findings = append(findings, c.shootoutStack()...)
	findings = append(findings, c.clockDrainStack()...)
	return c.finish(findings)
}

// isFavRunawaySpread reports a favorite spread at -6.5 or shorter.
func isFavRunawaySpread(leg Leg) bool {
	return leg.Market == marketSpread && leg.Line != nil && *leg.Line <= -6.5+lineMatchEpsilon
}

// fav_spread_under: a favorite spread of -6.5 or shorter plus the game total
// under needs the favorite to run away while the scoreboard stays quiet.
func (c *lintContext) favSpreadUnder() []LintFinding {
	var findings []LintFinding
	for _, spread := range c.legs {
		if !isFavRunawaySpread(spread) {
			continue
		}
		unders := sameGameMatches(c.legs, spread, func(leg Leg) bool {
			return leg.Market == marketTotal && leg.Side == sideUnder && !c.foldedUnderIDs[leg.ID]
		})
		if len(unders) == 0 {
			continue
		}
		involved := append([]Leg{spread}, unders...)
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintFavSpreadUnder,
			LintRed,
			"Favorite and the under",
			fmt.Sprintf("%s wants a favorite runaway, but %s wants a quiet game. They cannot both be right.",
				describe([]Leg{spread}, owners), describe(unders, owners)),
			involved,
		))
	}
	return findings
}

// pass_vs_rush: a passing yards over plus a different teammate's rushing over.
func (c *lintContext) passVsRush() []LintFinding {
	var findings []LintFinding
	for _, pass := range c.legs {
		if pass.Market != marketPassYds || pass.Side != sideOver {
			continue
		}
		rush := sameGameMatches(c.legs, pass, func(leg Leg) bool {
			return sameTeam(pass, leg) &&
				(leg.Market == marketRushYds || leg.Market == marketRushAtt) &&
				leg.Side == sideOver && !samePlayer(pass, leg)
		})
		if len(rush) == 0 {
			continue
		}
		involved := append([]Leg{pass}, rush...)
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintPassVsRush,
			LintYellow,
			"Pass and run on one team",
			fmt.Sprintf("%s wants the ball in the air while %s wants carries. Both need a busy offense to get there.",
				describe([]Leg{pass}, owners), describe(rush, owners)),
			involved,
		))
	}
	return findings
}

// dog_spread_fav_ml: an underdog spread plus the opponent's moneyline.
func (c *lintContext) dogSpreadFavML() []LintFinding {
	var findings []LintFinding
	for _, dog := range c.legs {
		if dog.Market != marketSpread || dog.Line == nil || *dog.Line <= 0 {
			continue
		}
		opponent := opponentTeam(c.games, dog)
		if opponent == "" {
			continue
		}
		moneylines := sameGameMatches(c.legs, dog, func(leg Leg) bool {
			return leg.Market == marketML && leg.Team == opponent
		})
		if len(moneylines) == 0 {
			continue
		}
		involved := append([]Leg{dog}, moneylines...)
		owners := mixedOwners(involved)
		if *dog.Line <= middleSpreadMax+lineMatchEpsilon {
			findings = append(findings, c.finding(
				lintDogSpreadFavML,
				LintRed,
				"Dog points and the favorite's moneyline",
				fmt.Sprintf(
					"%s is lining up points, but %s wants the favorite to win outright. The middle has to hold.",
					describe([]Leg{dog}, owners),
					describe(moneylines, owners),
				),
				involved,
			))
			continue
		}
		findings = append(findings, c.finding(
			lintDogSpreadFavMLMiddle,
			LintYellow,
			"Threading the middle",
			fmt.Sprintf(
				"%s wants the underdog close while %s wants the favorite to win outright. There is room in the middle, though both sides need the right margin.",
				describe([]Leg{dog}, owners),
				describe(moneylines, owners),
			),
			involved,
		))
	}
	return findings
}

// trailing_rb: the old correlation predicate, now a Red construction finding.
func (c *lintContext) trailingRB() []LintFinding {
	var findings []LintFinding
	for _, match := range trailingRushMatches(c.legs) {
		involved := match.all()
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintTrailingRB,
			LintRed,
			"Trailing back",
			fmt.Sprintf("%s suggests they will be behind, and trailing teams stop running. %s wants carries.",
				underdogSubject(match.Anchor, owners), describe(match.Legs, owners)),
			involved,
		))
	}
	return findings
}

// total_contradiction: the old correlation predicate, now a Red finding. Any
// same-game favorite spread at -6.5 or shorter folds into this finding so the
// under only charges the Parlay grade once.
func (c *lintContext) totalContradiction() []LintFinding {
	var findings []LintFinding
	for _, match := range totalContradictionMatches(c.legs) {
		conflicting := append([]Leg{}, match.Legs...)
		favSpreads := sameGameMatches(c.legs, match.Anchor, isFavRunawaySpread)
		if len(favSpreads) > 0 {
			c.foldedUnderIDs[match.Anchor.ID] = true
			conflicting = append(conflicting, favSpreads...)
		}
		involved := append([]Leg{match.Anchor}, conflicting...)
		owners := mixedOwners(involved)
		subject := selection(match.Anchor)
		if owners {
			subject = ownedSelection(match.Anchor)
		}
		findings = append(findings, c.finding(
			lintTotalContradiction,
			LintRed,
			"Under and the overs",
			fmt.Sprintf("%s needs a quiet game, but %s need points. One side is going to lose.",
				subject, describe(conflicting, owners)),
			involved,
		))
	}
	return findings
}

// total_over_contradiction: a game total over paired with two or more
// same-game passing, receiving, or team-total unders. Skips when every
// qualifying leg is a team total already covered by book_refuses.
func (c *lintContext) totalOverContradiction() []LintFinding {
	matches := totalOverContradictionMatches(c.legs)
	if len(matches) == 0 {
		return nil
	}
	covered := c.coveredTeamTotalOverIDs()
	var findings []LintFinding
	for _, match := range matches {
		if allCoveredByBookRefuses(match.Legs, covered[match.Anchor.ID]) {
			continue
		}
		involved := match.all()
		owners := mixedOwners(involved)
		subject := selection(match.Anchor)
		if owners {
			subject = ownedSelection(match.Anchor)
		}
		findings = append(findings, c.finding(
			lintTotalOverContradiction,
			LintRed,
			"Over and the unders",
			fmt.Sprintf("%s needs a shootout, but %s want a quiet game. One side is going to lose.",
				subject, describe(match.Legs, owners)),
			involved,
		))
	}
	return findings
}

func (c *lintContext) coveredTeamTotalOverIDs() map[int64]map[int64]bool {
	covered := make(map[int64]map[int64]bool)
	for _, conflict := range teamTotalConflicts(c.legs) {
		var totalOverIDs, teamUnderIDs []int64
		for _, leg := range conflict.Legs {
			switch leg.Market {
			case marketTotal:
				if leg.Side == sideOver {
					totalOverIDs = append(totalOverIDs, leg.ID)
				}
			case marketTeamTotal:
				if leg.Side == sideUnder {
					teamUnderIDs = append(teamUnderIDs, leg.ID)
				}
			}
		}
		for _, gtID := range totalOverIDs {
			if covered[gtID] == nil {
				covered[gtID] = make(map[int64]bool)
			}
			for _, ttID := range teamUnderIDs {
				covered[gtID][ttID] = true
			}
		}
	}
	return covered
}

func allCoveredByBookRefuses(qualifiers []Leg, covered map[int64]bool) bool {
	if len(covered) == 0 {
		return false
	}
	for _, leg := range qualifiers {
		if leg.Market != marketTeamTotal || !covered[leg.ID] {
			return false
		}
	}
	return true
}

// blowout_passing: the old correlation predicate, now a Red finding.
func (c *lintContext) blowoutPassing() []LintFinding {
	var findings []LintFinding
	for _, match := range blowoutPassingMatches(c.legs) {
		involved := match.all()
		owners := mixedOwners(involved)
		subject := selection(match.Anchor)
		if owners {
			subject = ownedSelection(match.Anchor)
		}
		findings = append(findings, c.finding(
			lintBlowoutPassing,
			LintRed,
			"Blowout and passing volume",
			fmt.Sprintf("If %s covers, they run the clock in the fourth. %s needs the ball in the air.",
				subject, describe(match.Legs, owners)),
			involved,
		))
	}
	return findings
}

// book_refuses: combinations DraftKings and FanDuel reject.
func (c *lintContext) bookRefuses() []LintFinding {
	var findings []LintFinding
	for _, conflict := range ineligibleComboConflicts(c.legs) {
		findings = append(findings, c.finding(
			lintBookRefuses,
			LintRed,
			"Books refuse this combo",
			conflict.Message,
			conflict.Legs,
		))
	}
	return findings
}

// one_game_pile: three or more legs in one game on a multi-game slate.
func (c *lintContext) oneGamePile() []LintFinding {
	if len(c.games) <= 1 {
		return nil
	}
	var findings []LintFinding
	seen := make(map[string]bool)
	for _, leg := range c.legs {
		if seen[leg.GameID] {
			continue
		}
		seen[leg.GameID] = true
		group := c.inGame(leg.GameID)
		if len(group) < 3 {
			continue
		}
		title := "Heavy on one game"
		if len(group) == len(c.legs) {
			title = "Everything in one game"
		}
		findings = append(findings, c.finding(
			lintOneGamePile,
			LintYellow,
			title,
			fmt.Sprintf("%d legs in one game: %s. One bad quarter takes them all.",
				len(group), describe(group, mixedOwners(group))),
			group,
		))
	}
	return findings
}

// same_game_parlay: exactly two legs in one game on a multi-game slate. Games
// with three or more legs hand off to one_game_pile.
func (c *lintContext) sameGameParlay() []LintFinding {
	if len(c.games) <= 1 {
		return nil
	}
	var findings []LintFinding
	seen := make(map[string]bool)
	for _, leg := range c.legs {
		if seen[leg.GameID] {
			continue
		}
		seen[leg.GameID] = true
		group := c.inGame(leg.GameID)
		if len(group) != 2 {
			continue
		}
		findings = append(findings, c.finding(
			lintSameGameParlay,
			LintYellow,
			"Same-game parlay tax",
			fmt.Sprintf(
				"2 legs in one game: %s. Books tack extra juice onto same-game combos and cut the payout—split across games to keep the straight math.",
				describe(group, mixedOwners(group)),
			),
			group,
		))
	}
	return findings
}

// td_cluster: two or more anytime touchdown bets on one team.
func (c *lintContext) tdCluster() []LintFinding {
	type teamKey struct {
		game string
		team string
	}
	order := make([]teamKey, 0, len(c.legs))
	byTeam := make(map[teamKey][]Leg)
	for _, leg := range c.legs {
		if leg.Market != marketAnytimeTD || leg.Side != sideYes || leg.Team == "" {
			continue
		}
		key := teamKey{game: leg.GameID, team: leg.Team}
		if _, ok := byTeam[key]; !ok {
			order = append(order, key)
		}
		byTeam[key] = append(byTeam[key], leg)
	}
	var findings []LintFinding
	for _, key := range order {
		group := byTeam[key]
		if len(group) < 2 {
			continue
		}
		findings = append(findings, c.finding(
			lintTDCluster,
			LintYellow,
			"Touchdown cluster",
			fmt.Sprintf("%d touchdown bets on one team: %s. They all need the same end zone.",
				len(group), describe(group, mixedOwners(group))),
			group,
		))
	}
	return findings
}

// receiver_cluster: two or more distinct same-team receivers' overs without a
// quarterback passing over in the same game.
func (c *lintContext) receiverCluster() []LintFinding {
	type teamKey struct {
		game string
		team string
	}
	order := make([]teamKey, 0, len(c.legs))
	byTeam := make(map[teamKey][]Leg)
	for _, leg := range c.legs {
		if !receivingOver(leg) || leg.Team == "" {
			continue
		}
		key := teamKey{game: leg.GameID, team: leg.Team}
		if _, ok := byTeam[key]; !ok {
			order = append(order, key)
		}
		byTeam[key] = append(byTeam[key], leg)
	}
	var findings []LintFinding
	for _, key := range order {
		group := byTeam[key]
		players := make(map[string]bool, len(group))
		for _, leg := range group {
			if pk := playerKey(leg); pk != "" {
				players[pk] = true
			}
		}
		if len(players) < 2 {
			continue
		}
		hasPassOver := slices.ContainsFunc(c.legs, func(leg Leg) bool {
			return leg.GameID == key.game && leg.Team == key.team &&
				(leg.Market == marketPassYds || leg.Market == marketPassTDs) &&
				leg.Side == sideOver
		})
		if hasPassOver {
			continue
		}
		findings = append(findings, c.finding(
			lintReceiverCluster,
			LintYellow,
			"Same passing game",
			fmt.Sprintf(
				"%d receivers on one team (%s) with no quarterback passing over. One quiet day from the passing game sinks them all.",
				len(players),
				describe(group, mixedOwners(group)),
			),
			group,
		))
	}
	return findings
}

// injured_player: pre-kickoff Yellow when a player leg matches an Out, IR, or
// Doubtful injury entry. Multiple props on the same player in a game group into
// one banner.
func (c *lintContext) injuredPlayer() []LintFinding {
	type playerGameKey struct {
		game   string
		player string
	}
	type groupedInjury struct {
		legs   []Leg
		injury Injury
	}
	var order []playerGameKey
	groups := make(map[playerGameKey]*groupedInjury)
	for _, leg := range c.legs {
		pk := playerKey(leg)
		if pk == "" {
			continue
		}
		game, ok := c.games[leg.GameID]
		if !ok || game.Started || len(game.Injuries) == 0 {
			continue
		}
		entry, found := matchSevereInjury(leg, game.Injuries)
		if !found {
			continue
		}
		key := playerGameKey{game: leg.GameID, player: pk}
		grp, exists := groups[key]
		if !exists {
			grp = &groupedInjury{injury: entry}
			groups[key] = grp
			order = append(order, key)
		}
		grp.legs = append(grp.legs, leg)
	}
	var findings []LintFinding
	for _, key := range order {
		grp := groups[key]
		name := playerName(grp.legs[0])
		if name == "" {
			name = grp.injury.FullName
		}
		findings = append(findings, c.finding(
			lintInjuredPlayer,
			LintYellow,
			"Injury check",
			fmt.Sprintf("%s — %s is listed %s. Worth a quick look before kickoff.",
				describe(grp.legs, mixedOwners(grp.legs)), name, strings.TrimSpace(grp.injury.Status)),
			grp.legs,
		))
	}
	return findings
}

func matchSevereInjury(leg Leg, byTeam map[string][]Injury) (Injury, bool) {
	if leg.Team != "" {
		return findSevereInjuryInList(leg, byTeam[leg.Team])
	}
	teams := make([]string, 0, len(byTeam))
	for team := range byTeam {
		teams = append(teams, team)
	}
	slices.Sort(teams)
	for _, team := range teams {
		if entry, ok := findSevereInjuryInList(leg, byTeam[team]); ok {
			return entry, true
		}
	}
	return Injury{}, false
}

func findSevereInjuryInList(leg Leg, injuries []Injury) (Injury, bool) {
	legName := strings.ToLower(strings.TrimSpace(leg.PlayerName))
	for _, entry := range injuries {
		if !isSevereInjuryStatus(entry.Status) {
			continue
		}
		if leg.PlayerID != "" && entry.AthleteID != "" {
			if leg.PlayerID == entry.AthleteID {
				return entry, true
			}
			continue
		}
		if legName != "" && strings.EqualFold(strings.TrimSpace(entry.FullName), legName) {
			return entry, true
		}
	}
	return Injury{}, false
}

func isSevereInjuryStatus(status string) bool {
	switch strings.ToLower(strings.TrimSpace(status)) {
	case "out", "ir", "injured reserve", "doubtful":
		return true
	default:
		return false
	}
}

const (
	weatherSevereWindMPH  = 18.0
	weatherSevereGustMPH  = 28.0
	weatherSeverePrecipIn = 0.15
	weatherFreezingTempF  = 32.0
)

// weather_over: pre-kickoff Yellow when severe outdoor weather pushes against
// passing, receiving, kicking, or total overs in a game. Grouped one banner per
// game.
func (c *lintContext) weatherOver() []LintFinding {
	var order []string
	byGame := make(map[string][]Leg)
	phrases := make(map[string]string)
	for _, leg := range c.legs {
		if !isWeatherSensitiveOver(leg) {
			continue
		}
		game, ok := c.games[leg.GameID]
		if !ok || game.Started || game.Indoor || game.Weather == nil {
			continue
		}
		phrase, exists := phrases[leg.GameID]
		if !exists {
			phrase = severeWeatherPhrase(game.Weather)
			phrases[leg.GameID] = phrase
		}
		if phrase == "" {
			continue
		}
		if _, seen := byGame[leg.GameID]; !seen {
			order = append(order, leg.GameID)
		}
		byGame[leg.GameID] = append(byGame[leg.GameID], leg)
	}
	var findings []LintFinding
	for _, gameID := range order {
		group := byGame[gameID]
		findings = append(findings, c.finding(
			lintWeatherOver,
			LintYellow,
			"Weather heads-up",
			fmt.Sprintf("%s forecast works against %s.",
				phrases[gameID], describe(group, mixedOwners(group))),
			group,
		))
	}
	return findings
}

func isWeatherSensitiveOver(leg Leg) bool {
	if leg.Side != sideOver {
		return false
	}
	switch leg.Market {
	case marketTotal, marketTeamTotal, marketPassYds, marketPassTDs,
		marketRecYds, marketReceptions, marketKickerPts:
		return true
	default:
		return false
	}
}

func severeWeatherPhrase(w *Weather) string {
	if w == nil {
		return ""
	}
	var parts []string
	if w.WindMPH >= weatherSevereWindMPH {
		parts = append(parts, fmt.Sprintf("%.0f mph wind", w.WindMPH))
	}
	if w.GustMPH >= weatherSevereGustMPH {
		parts = append(parts, fmt.Sprintf("%.0f mph gusts", w.GustMPH))
	}
	if w.PrecipIn > 0 && w.TempF > 0 && w.TempF <= weatherFreezingTempF {
		parts = append(parts, fmt.Sprintf("snow and %.0f°F", w.TempF))
	} else if w.PrecipIn >= weatherSeverePrecipIn {
		parts = append(parts, fmt.Sprintf("%.2f in rain", w.PrecipIn))
	}
	if len(parts) == 0 {
		return ""
	}
	phrase := strings.Join(parts, ", ")
	if phrase[0] >= 'a' && phrase[0] <= 'z' {
		return strings.ToUpper(phrase[:1]) + phrase[1:]
	}
	return phrase
}

// book_may_refuse: combinations the books often restrict.
func (c *lintContext) bookMayRefuse() []LintFinding {
	var findings []LintFinding
	for _, conflict := range restrictedComboConflicts(c.legs) {
		findings = append(findings, c.finding(
			lintBookMayRefuse,
			LintYellow,
			"Books may block this combo",
			conflict.Message,
			conflict.Legs,
		))
	}
	return findings
}

// passCatchMatches finds a passing over paired with one or more same-team
// receiving overs.
func passCatchMatches(legs []Leg) []correlationMatch {
	var matches []correlationMatch
	for _, pass := range legs {
		if (pass.Market != marketPassYds && pass.Market != marketPassTDs) || pass.Side != sideOver {
			continue
		}
		receivers := sameGameMatches(legs, pass, func(leg Leg) bool {
			return sameTeam(pass, leg) &&
				(leg.Market == marketRecYds || leg.Market == marketReceptions) &&
				leg.Side == sideOver
		})
		if len(receivers) == 0 {
			continue
		}
		matches = append(matches, correlationMatch{Anchor: pass, Legs: receivers})
	}
	return matches
}

// pass_catch_stack: a passing over plus a same-team receiving over.
func (c *lintContext) passCatchStack() []LintFinding {
	var findings []LintFinding
	for _, match := range passCatchMatches(c.legs) {
		involved := match.all()
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintPassCatchStack,
			LintGreen,
			"Pass-catch stack",
			fmt.Sprintf("%s and %s feed each other. A big day for one is a big day for both.",
				describe([]Leg{match.Anchor}, owners), describe(match.Legs, owners)),
			involved,
		))
	}
	return findings
}

// quiet_game_stack: a passing under plus a same-team receiving under, folding
// in any same-game total under when present.
func (c *lintContext) quietGameStack() []LintFinding {
	var findings []LintFinding
	for _, match := range quietGameStackMatches(c.legs) {
		totals := sameGameMatches(c.legs, match.Anchor, func(leg Leg) bool {
			return leg.Market == marketTotal && leg.Side == sideUnder
		})
		involved := match.all()
		if len(totals) > 0 {
			involved = append(involved, totals...)
		}
		owners := mixedOwners(involved)
		detail := fmt.Sprintf("%s and %s move together. If the passing game stalls, both cash.",
			describe([]Leg{match.Anchor}, owners), describe(match.Legs, owners))
		if len(totals) > 0 {
			detail = fmt.Sprintf("%s, %s, and game %s all want a quiet passing day. One stalled offense wins them all.",
				describe([]Leg{match.Anchor}, owners), describe(match.Legs, owners), describe(totals, owners))
		}
		findings = append(findings, c.finding(
			lintQuietGameStack,
			LintGreen,
			"Quiet-game stack",
			detail,
			involved,
		))
	}
	return findings
}

// dog_passing_stack: a big underdog spread (+6.5 or longer) plus a same-team
// passing or receiving yards over.
func (c *lintContext) dogPassingStack() []LintFinding {
	var findings []LintFinding
	for _, match := range dogPassingMatches(c.legs) {
		involved := match.all()
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintDogPassingStack,
			LintGreen,
			"Underdog air attack",
			fmt.Sprintf("%s usually stays inside the number through the air, right where %s wants to live.",
				describe([]Leg{match.Anchor}, owners), describe(match.Legs, owners)),
			involved,
		))
	}
	return findings
}

// fav_rb_td: a favorite spread or moneyline plus a same-team runner's anytime
// touchdown.
func (c *lintContext) favRBTouchdown() []LintFinding {
	runners := runnerPlayerKeys(c.legs)
	var findings []LintFinding
	for _, fav := range c.legs {
		if fav.Market != marketSpread && fav.Market != marketML {
			continue
		}
		if !clearFavorite(fav) {
			continue
		}
		touchdowns := sameGameMatches(c.legs, fav, func(leg Leg) bool {
			return sameTeam(fav, leg) && leg.Market == marketAnytimeTD && leg.Side == sideYes &&
				runners[playerKey(leg)]
		})
		if len(touchdowns) == 0 {
			continue
		}
		involved := append([]Leg{fav}, touchdowns...)
		owners := mixedOwners(involved)
		findings = append(findings, c.finding(
			lintFavRBTD,
			LintGreen,
			"Favorite and his back",
			fmt.Sprintf("%s should be ahead and running, which is exactly when %s scores.",
				describe([]Leg{fav}, owners), describePlayers(touchdowns, owners)),
			involved,
		))
	}
	return findings
}

// shootout_stack: the old positive-shootout predicate, now a Green finding.
func (c *lintContext) shootoutStack() []LintFinding {
	var findings []LintFinding
	for _, match := range shootoutMatches(c.legs) {
		involved := match.all()
		owners := mixedOwners(involved)
		receiver, total := match.Legs[0], match.Legs[1]
		findings = append(findings, c.finding(
			lintShootoutStack,
			LintGreen,
			"Shootout stack",
			fmt.Sprintf("%s, %s, and game %s all need a track meet. If the game turns into a shootout, they all hit.",
				describe([]Leg{match.Anchor}, owners), describe([]Leg{receiver}, owners), selection(total)),
			involved,
		))
	}
	return findings
}

// clock_drain_stack: the old positive clock-drain predicate, now a Green
// finding.
func (c *lintContext) clockDrainStack() []LintFinding {
	var findings []LintFinding
	for _, match := range clockDrainMatches(c.legs, c.games) {
		var rush, totals []Leg
		for _, leg := range match.Legs {
			switch leg.Market {
			case marketTeamTotal:
				totals = append(totals, leg)
			case marketRushYds, marketRushRecYds, marketRushAtt:
				rush = append(rush, leg)
			}
		}
		involved := match.all()
		owners := mixedOwners(involved)
		subject := selection(match.Anchor)
		if owners {
			subject = ownedSelection(match.Anchor)
		}
		findings = append(findings, c.finding(
			lintClockDrainStack,
			LintGreen,
			"Clock-drain stack",
			fmt.Sprintf("%s covers, %s grinds the clock, and %s stays quiet. One script wins all three.",
				subject, describePlayers(rush, owners), describe(totals, owners)),
			involved,
		))
	}
	return findings
}

// inGame returns every filtered leg in the game, in slip order.
func (c *lintContext) inGame(gameID string) []Leg {
	var group []Leg
	for _, leg := range c.legs {
		if leg.GameID == gameID {
			group = append(group, leg)
		}
	}
	return group
}

// finding builds one result with its legs in slip order and leaves
// de-duplication and the per-game Green payout note to finish.
func (c *lintContext) finding(
	code string,
	severity LintSeverity,
	title, detail string,
	involved []Leg,
) LintFinding {
	ordered := slices.Clone(involved)
	slices.SortStableFunc(ordered, func(left, right Leg) int {
		return c.position[left.ID] - c.position[right.ID]
	})
	ids := make([]int64, 0, len(ordered))
	for _, leg := range ordered {
		ids = append(ids, leg.ID)
	}
	sameGame := len(ordered) >= 2 && ordered[0].GameID != ""
	for _, leg := range ordered[1:] {
		if leg.GameID != ordered[0].GameID {
			sameGame = false
			break
		}
	}
	return LintFinding{
		Code:     code,
		Severity: severity,
		Title:    title,
		Detail:   detail,
		LegIDs:   ids,
		SameGame: sameGame,
	}
}

// finish de-duplicates by code and leg set, sorts Red, Yellow, Green and by
// first leg in slip order, and appends lintSameGameNote to the first Green
// finding in each game.
func (c *lintContext) finish(findings []LintFinding) []LintFinding {
	seen := make(map[string]bool, len(findings))
	out := findings[:0]
	for _, finding := range findings {
		key := finding.Code + "|" + fmt.Sprint(finding.LegIDs)
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, finding)
	}
	slices.SortStableFunc(out, func(left, right LintFinding) int {
		if bySeverity := int(right.Severity) - int(left.Severity); bySeverity != 0 {
			return bySeverity
		}
		if byPosition := c.firstPosition(left) - c.firstPosition(right); byPosition != 0 {
			return byPosition
		}
		return strings.Compare(left.Code, right.Code)
	})
	notedGame := make(map[string]bool)
	for i := range out {
		if out[i].Severity != LintGreen || !out[i].SameGame || len(out[i].LegIDs) == 0 {
			continue
		}
		gameID := c.legGame[out[i].LegIDs[0]]
		if gameID == "" || notedGame[gameID] {
			continue
		}
		out[i].Detail += " " + lintSameGameNote
		notedGame[gameID] = true
	}
	return out
}

// firstPosition is the slip position of a finding's first leg. A finding with
// no legs sorts last.
func (c *lintContext) firstPosition(finding LintFinding) int {
	if len(finding.LegIDs) == 0 {
		return len(c.position) + 1
	}
	if pos, ok := c.position[finding.LegIDs[0]]; ok {
		return pos
	}
	return len(c.position) + 1
}

// isRushingMarket reports a market that names a runner.
func isRushingMarket(market string) bool {
	switch market {
	case marketRushYds, marketRushRecYds, marketRushAtt:
		return true
	default:
		return false
	}
}

// runnerPlayerKeys collects the players the linter treats as runners: anyone
// with a rushing prop on the slip, and anyone whose roster position is a back.
func runnerPlayerKeys(legs []Leg) map[string]bool {
	runners := make(map[string]bool)
	for _, leg := range legs {
		if !isRushingMarket(leg.Market) && db.NormalizePosition(leg.Position) != "RB" {
			continue
		}
		if key := playerKey(leg); key != "" {
			runners[key] = true
		}
	}
	return runners
}

// playerKey identifies a player without confusing two empty names.
func playerKey(leg Leg) string {
	if leg.PlayerID != "" {
		return "id:" + leg.PlayerID
	}
	if name := strings.TrimSpace(leg.PlayerName); name != "" {
		return "name:" + strings.ToLower(name)
	}
	return ""
}
