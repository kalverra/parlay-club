package research

import (
	"context"
	"fmt"
	"math"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// Supported default modes for the recent team form chart.
const (
	TeamFormModeMargin = "margin"
	TeamFormModeTotal  = "total"
)

// EPAMatchupSide is one offense or defense side of a head-to-head EPA pairing.
type EPAMatchupSide struct {
	Team      string
	Rank      int
	RankLabel string
	BarPct    int
	Tier      RankTier
	HasEPA    bool
}

// EPAMatchupRow pairs one offense against the opposing defense for an EPA phase.
type EPAMatchupRow struct {
	Key     string
	Label   string
	Phase   string
	Offense EPAMatchupSide
	Defense EPAMatchupSide
}

// TeamFormBar is one settled game in a team's recent-form bar chart. Total is
// combined game points, or the focus team's score for a team-total chart.
type TeamFormBar struct {
	Index         int
	GameID        string
	Team          string
	Opponent      string
	Label         string
	OpponentLabel string
	TeamScore     int
	OppScore      int
	Margin        int
	Total         int
	MarginPct     int
	TotalPct      int
	MarginOutcome BarOutcome
	TotalOutcome  BarOutcome
	ClosingSpread *float64
	ATSOutcome    BarOutcome
	ATSLabel      string
	ClosingTotal  *float64
	OUOutcome     BarOutcome
	OULabel       string
}

// TeamFormChart holds the last five settled games for a team bet's focus team
// (or the home/away pair for a game total), rendered as scoring margins and
// game totals. Team-total bets plot the focus team's own scoring in the total
// bars instead of combined game points.
type TeamFormChart struct {
	DefaultMode        string
	TotalHeading       string
	Team               string
	Opponent           string
	TargetLine         string
	HasTargetLine      bool
	TargetLineValue    *float64
	MarginBars         []TeamFormBar
	TotalBars          []TeamFormBar
	MarginSummary      string
	TotalSummary       string
	OpponentATSSummary string
}

func buildEPAMatchups(teams []TeamEPAContext) []EPAMatchupRow {
	if len(teams) < 2 {
		return nil
	}
	away, home := teams[0], teams[1]
	if !away.HasEPA && !home.HasEPA {
		return nil
	}
	return []EPAMatchupRow{
		newEPAMatchupRow(
			"away_off_pass_vs_home_def_pass",
			"Away Off Pass vs Home Def Pass",
			"pass",
			away.Team, away.OffPassRank,
			home.Team, home.DefPassRank,
		),
		newEPAMatchupRow(
			"away_off_rush_vs_home_def_rush",
			"Away Off Rush vs Home Def Rush",
			"rush",
			away.Team, away.OffRushRank,
			home.Team, home.DefRushRank,
		),
		newEPAMatchupRow(
			"home_off_pass_vs_away_def_pass",
			"Home Off Pass vs Away Def Pass",
			"pass",
			home.Team, home.OffPassRank,
			away.Team, away.DefPassRank,
		),
		newEPAMatchupRow(
			"home_off_rush_vs_away_def_rush",
			"Home Off Rush vs Away Def Rush",
			"rush",
			home.Team, home.OffRushRank,
			away.Team, away.DefRushRank,
		),
	}
}

func newEPAMatchupRow(
	key, label, phase string,
	offenseTeam string, offenseRank int,
	defenseTeam string, defenseRank int,
) EPAMatchupRow {
	return EPAMatchupRow{
		Key:     key,
		Label:   label,
		Phase:   phase,
		Offense: newEPAMatchupSide(offenseTeam, offenseRank),
		Defense: newEPAMatchupSide(defenseTeam, defenseRank),
	}
}

func newEPAMatchupSide(team string, rank int) EPAMatchupSide {
	side := EPAMatchupSide{Team: team}
	if rank <= 0 {
		side.RankLabel = "—"
		return side
	}
	clamped := max(1, min(32, rank))
	side.Rank = clamped
	side.RankLabel = fmt.Sprintf("#%d", clamped)
	side.BarPct = epaRankBarPct(clamped)
	side.Tier = rankTierForRank(clamped)
	side.HasEPA = true
	return side
}

// epaRankBarPct maps an EPA rank to a 0-100 bar width where #1 is longest.
func epaRankBarPct(rank int) int {
	if rank <= 0 {
		return 0
	}
	clamped := max(1, min(32, rank))
	return int(math.Round(float64(32-clamped) / 31 * 100))
}

func rankTierForRank(rank int) RankTier {
	switch {
	case rank <= 0:
		return ""
	case rank <= 10:
		return RankTierTough
	case rank >= 23:
		return RankTierSoft
	default:
		return RankTierNeutral
	}
}

// TeamStyleSide is one team's value on a pace, pass-rate, protection, or
// pass-rush metric with its league rank.
type TeamStyleSide struct {
	Team       string
	Label      string
	ValueLabel string
	Rank       int
	RankLabel  string
	BarPct     int
	HasValue   bool
}

// TeamStyleRow pairs two teams' values on one style metric for diverging bars.
type TeamStyleRow struct {
	Key      string
	Label    string
	TermSlug string
	Left     TeamStyleSide
	Right    TeamStyleSide
}

// TeamStyleMatchup holds the away and home pace, pass-rate, and pass-rush
// versus protection pairings for a game.
type TeamStyleMatchup struct {
	PaceRows     []TeamStyleRow
	PassRushRows []TeamStyleRow
}

func loadTeamStyleMatchup(game db.Game, analyzed analyzer.Game) *TeamStyleMatchup {
	return buildTeamStyleMatchup(game, analyzed.HomeEPA, analyzed.AwayEPA)
}

func buildTeamStyleMatchup(
	game db.Game,
	home, away *analyzer.TeamDefenseProfile,
) *TeamStyleMatchup {
	if game.AwayTeam == "" || game.HomeTeam == "" || home == nil || away == nil {
		return nil
	}

	playsRank := func(profile *analyzer.TeamDefenseProfile) int {
		if profile == nil || profile.PlaysPerGame <= 0 {
			return 0
		}
		return profile.PlaysPerGameRank
	}
	passRateRank := func(profile *analyzer.TeamDefenseProfile) int {
		if profile == nil || profile.PassRate <= 0 {
			return 0
		}
		return profile.PassRateRank
	}
	sacksRank := func(profile *analyzer.TeamDefenseProfile) int {
		if profile == nil || profile.SacksAllowedPerGame <= 0 {
			return 0
		}
		return profile.SacksAllowedRank
	}
	passRushRank := func(profile *analyzer.TeamDefenseProfile) int {
		if profile == nil || profile.PassRushPerGame <= 0 {
			return 0
		}
		return profile.PassRushRank
	}

	var out TeamStyleMatchup
	awayPlays, homePlays := playsRank(away), playsRank(home)
	if awayPlays > 0 || homePlays > 0 {
		out.PaceRows = append(out.PaceRows, newTeamStyleRow(
			"pace_plays", "Plays/gm", "pace",
			game.AwayTeam, "Plays/gm", formatStyleValue(away.PlaysPerGame, ""), awayPlays,
			game.HomeTeam, "Plays/gm", formatStyleValue(home.PlaysPerGame, ""), homePlays,
		))
	}
	awayPassRate, homePassRate := passRateRank(away), passRateRank(home)
	if awayPassRate > 0 || homePassRate > 0 {
		out.PaceRows = append(out.PaceRows, newTeamStyleRow(
			"pace_pass_rate", "Pass %", "pass-rate",
			game.AwayTeam, "Pass %", formatStyleValue(away.PassRate*100, "%"), awayPassRate,
			game.HomeTeam, "Pass %", formatStyleValue(home.PassRate*100, "%"), homePassRate,
		))
	}

	awaySacks, homeSacks := sacksRank(away), sacksRank(home)
	awayRush, homeRush := passRushRank(away), passRushRank(home)
	if awaySacks > 0 || homeRush > 0 {
		out.PassRushRows = append(out.PassRushRows, newTeamStyleRow(
			"away_ol_vs_home_pass_rush",
			"Away O-Line vs Home Pass Rush",
			"pass-rush",
			game.AwayTeam, "Sacks allowed/gm", formatStyleValue(away.SacksAllowedPerGame, ""), awaySacks,
			game.HomeTeam, "Sacks + QB hits/gm", formatStyleValue(home.PassRushPerGame, ""), homeRush,
		))
	}
	if homeSacks > 0 || awayRush > 0 {
		out.PassRushRows = append(out.PassRushRows, newTeamStyleRow(
			"home_ol_vs_away_pass_rush",
			"Home O-Line vs Away Pass Rush",
			"pass-rush",
			game.HomeTeam, "Sacks allowed/gm", formatStyleValue(home.SacksAllowedPerGame, ""), homeSacks,
			game.AwayTeam, "Sacks + QB hits/gm", formatStyleValue(away.PassRushPerGame, ""), awayRush,
		))
	}
	if len(out.PaceRows) == 0 && len(out.PassRushRows) == 0 {
		return nil
	}
	return &out
}

func newTeamStyleRow(
	key, label, termSlug string,
	leftTeam, leftLabel, leftValue string, leftRank int,
	rightTeam, rightLabel, rightValue string, rightRank int,
) TeamStyleRow {
	return TeamStyleRow{
		Key:      key,
		Label:    label,
		TermSlug: termSlug,
		Left:     newTeamStyleSide(leftTeam, leftLabel, leftValue, leftRank),
		Right:    newTeamStyleSide(rightTeam, rightLabel, rightValue, rightRank),
	}
}

func newTeamStyleSide(team, label, value string, rank int) TeamStyleSide {
	side := TeamStyleSide{
		Team:       team,
		Label:      label,
		ValueLabel: value,
	}
	if rank <= 0 {
		side.RankLabel = "—"
		side.ValueLabel = "—"
		return side
	}
	clamped := max(1, min(32, rank))
	side.Rank = clamped
	side.RankLabel = fmt.Sprintf("#%d", clamped)
	side.BarPct = epaRankBarPct(clamped)
	side.HasValue = true
	return side
}

func formatStyleValue(value float64, suffix string) string {
	if suffix == "%" {
		return fmt.Sprintf("%.0f%%", value)
	}
	return fmt.Sprintf("%.1f", value)
}

func (s *Service) loadTeamFormChart(
	ctx context.Context,
	game db.Game,
	row board.Row,
) *TeamFormChart {
	if s == nil || s.store == nil {
		return nil
	}
	settled, err := s.store.SettledGamesBeforeWeek(ctx, game.WeekID)
	if err != nil || len(settled) == 0 {
		return nil
	}

	interested := []string{game.HomeTeam, game.AwayTeam, strings.TrimSpace(row.Team)}
	gameIDs := make([]string, 0, len(settled))
	for _, g := range settled {
		for _, team := range interested {
			if team != "" && teamInGame(g, team) {
				gameIDs = append(gameIDs, g.ID)
				break
			}
		}
	}
	if len(gameIDs) == 0 {
		return nil
	}

	historical, err := s.store.HistoricalLinesForGamesMarket(ctx, gameIDs, "")
	if err != nil {
		historical = nil
	}
	return buildTeamFormChart(game, row, settled, historical)
}

type teamFormTarget struct {
	mode       string
	label      string
	hasLabel   bool
	value      *float64
	marginLine float64
	hasMargin  bool
	totalLine  float64
	hasTotal   bool
	teamTotal  bool
}

type teamFormCounts struct {
	marginWins      int
	marginLosses    int
	marginPushes    int
	totalOvers      int
	totalUnders     int
	totalPushes     int
	marginHasRecord bool
}

func resolveTeamFormTarget(marketType string, line *float64) teamFormTarget {
	target := teamFormTarget{mode: TeamFormModeMargin}
	if marketType == market.Total || marketType == market.TeamTotal {
		target.mode = TeamFormModeTotal
	}
	switch marketType {
	case market.Spread:
		if line != nil {
			target.hasMargin = true
			target.marginLine = *line
			target.label = signedLineText(line)
			target.hasLabel = true
			v := *line
			target.value = &v
		}
	case market.ML:
		zero := 0.0
		target.hasMargin = true
		target.label = "0"
		target.hasLabel = true
		target.value = &zero
	case market.Total, market.TeamTotal:
		if line != nil {
			target.hasTotal = true
			target.teamTotal = marketType == market.TeamTotal
			target.totalLine = *line
			target.label = formatNumber(*line)
			target.hasLabel = true
			v := *line
			target.value = &v
		}
	default:
		if line != nil {
			target.label = formatNumber(*line)
			target.hasLabel = true
			v := *line
			target.value = &v
		}
	}
	return target
}

func buildTeamFormChart(
	game db.Game,
	row board.Row,
	settled []db.Game,
	historical []db.HistoricalLine,
) *TeamFormChart {
	focus := strings.TrimSpace(row.Team)
	marketType := strings.ToUpper(strings.TrimSpace(row.Market))

	games := make([]db.Game, 0, len(settled))
	subjects := make([]string, 0, len(settled))
	for _, g := range settled {
		if g.HomeScore == nil || g.AwayScore == nil {
			continue
		}
		subject, ok := teamFormSubject(g, game, focus)
		if !ok {
			continue
		}
		games = append(games, g)
		subjects = append(subjects, subject)
	}
	if len(games) > 5 {
		start := len(games) - 5
		games = games[start:]
		subjects = subjects[start:]
	}
	if len(games) < 2 {
		return nil
	}

	target := resolveTeamFormTarget(marketType, row.Line)
	historicalByGame := indexHistoricalTeamLines(historical)
	marginBars := make([]TeamFormBar, 0, len(games))
	totalBars := make([]TeamFormBar, 0, len(games))
	var counts teamFormCounts
	for i, g := range games {
		bar := buildTeamFormBar(i+1, g, subjects[i], target, historicalByGame[g.ID])
		marginBars = append(marginBars, bar)
		totalBars = append(totalBars, bar)
		counts.add(bar, target)
	}
	scaleTeamFormBars(marginBars, totalBars)
	marginSummary, totalSummary := teamFormSummaries(marketType, target, marginBars, totalBars, counts)

	opponent := currentOpponent(game, focus)
	opponentATS := buildOpponentATSSummary(opponent, settled, historicalByGame)

	totalHeading := "Game totals"
	if target.teamTotal {
		totalHeading = "Team totals"
	}

	return &TeamFormChart{
		DefaultMode:        target.mode,
		TotalHeading:       totalHeading,
		Team:               focus,
		Opponent:           opponent,
		TargetLine:         target.label,
		HasTargetLine:      target.hasLabel,
		TargetLineValue:    target.value,
		MarginBars:         marginBars,
		TotalBars:          totalBars,
		MarginSummary:      marginSummary,
		TotalSummary:       totalSummary,
		OpponentATSSummary: opponentATS,
	}
}

func buildTeamFormBar(
	index int,
	g db.Game,
	subject string,
	target teamFormTarget,
	hg *historicalTeamLines,
) TeamFormBar {
	homeScore, awayScore := *g.HomeScore, *g.AwayScore
	var teamScore, oppScore int
	var opponent string
	var isHome bool
	if strings.EqualFold(g.HomeTeam, subject) {
		teamScore, oppScore = homeScore, awayScore
		opponent = g.AwayTeam
		isHome = true
	} else {
		teamScore, oppScore = awayScore, homeScore
		opponent = g.HomeTeam
	}
	margin := teamScore - oppScore
	total := homeScore + awayScore
	plotTotal := total
	if target.teamTotal {
		plotTotal = teamScore
	}
	label := "vs " + opponent
	if !isHome {
		label = "@ " + opponent
	}
	bar := TeamFormBar{
		Index:         index,
		GameID:        g.ID,
		Team:          subject,
		Opponent:      opponent,
		Label:         label,
		OpponentLabel: label,
		TeamScore:     teamScore,
		OppScore:      oppScore,
		Margin:        margin,
		Total:         plotTotal,
		MarginOutcome: BarOutcomeNeutral,
		TotalOutcome:  BarOutcomeNeutral,
		ATSOutcome:    BarOutcomeNeutral,
		OUOutcome:     BarOutcomeNeutral,
	}
	if target.hasMargin {
		bar.MarginOutcome = outcomeForThreshold(float64(margin)+target.marginLine, 0)
	}
	if target.hasTotal {
		bar.TotalOutcome = outcomeForThreshold(float64(plotTotal), target.totalLine)
	}
	hg.apply(&bar, subject, margin, total)
	if target.teamTotal {
		// The cached closing total is a combined game line, so it no longer
		// matches a team-total bar plotted from the team's own score.
		bar.ClosingTotal = nil
		bar.OUOutcome = BarOutcomeNeutral
		bar.OULabel = ""
	}
	return bar
}

func (h *historicalTeamLines) apply(bar *TeamFormBar, subject string, margin, total int) {
	if h == nil {
		return
	}
	if spread, ok := h.spreadFor(subject); ok {
		v := spread
		bar.ClosingSpread = &v
		bar.ATSOutcome = outcomeForThreshold(float64(margin)+spread, 0)
		bar.ATSLabel = atsOutcomeLabel(bar.ATSOutcome)
	}
	if h.total != nil {
		v := *h.total
		bar.ClosingTotal = &v
		bar.OUOutcome = outcomeForThreshold(float64(total), v)
		bar.OULabel = ouOutcomeLabel(bar.OUOutcome)
	}
}

func (c *teamFormCounts) add(bar TeamFormBar, target teamFormTarget) {
	if target.hasMargin {
		c.marginHasRecord = true
		countOutcome(bar.MarginOutcome, &c.marginWins, &c.marginLosses, &c.marginPushes)
	}
	if target.hasTotal {
		countOutcome(bar.TotalOutcome, &c.totalOvers, &c.totalUnders, &c.totalPushes)
	}
}

func teamFormSummaries(
	marketType string,
	target teamFormTarget,
	marginBars, totalBars []TeamFormBar,
	counts teamFormCounts,
) (string, string) {
	var marginSum, totalSum int
	for _, bar := range marginBars {
		marginSum += bar.Margin
	}
	for _, bar := range totalBars {
		totalSum += bar.Total
	}
	avgMargin := float64(marginSum) / float64(len(marginBars))
	avgTotal := float64(totalSum) / float64(len(totalBars))

	marginSummary := fmt.Sprintf("L%d avg %+.1f", len(marginBars), avgMargin)
	if counts.marginHasRecord {
		record := formatOutcomeRecord(counts.marginWins, counts.marginLosses, counts.marginPushes)
		marginSummary = fmt.Sprintf("%s · avg %+.1f", record, avgMargin)
		if marketType == market.Spread && target.label != "" {
			marginSummary = fmt.Sprintf("%s vs %s · avg %+.1f", record, target.label, avgMargin)
		}
	}
	totalSummary := fmt.Sprintf("L%d avg %.1f", len(totalBars), avgTotal)
	if target.hasTotal {
		record := formatOutcomeRecord(counts.totalOvers, counts.totalUnders, counts.totalPushes)
		totalSummary = fmt.Sprintf("%s O/U %s · avg %.1f", record, target.label, avgTotal)
	}
	return marginSummary, totalSummary
}

func currentOpponent(game db.Game, focus string) string {
	if focus == "" {
		return ""
	}
	switch {
	case strings.EqualFold(focus, game.HomeTeam):
		return game.AwayTeam
	case strings.EqualFold(focus, game.AwayTeam):
		return game.HomeTeam
	default:
		return ""
	}
}

func teamFormSubject(g, current db.Game, focus string) (string, bool) {
	if focus != "" {
		if teamInGame(g, focus) {
			return focus, true
		}
		return "", false
	}
	switch {
	case teamInGame(g, current.HomeTeam):
		return current.HomeTeam, true
	case teamInGame(g, current.AwayTeam):
		return current.AwayTeam, true
	default:
		return "", false
	}
}

func teamInGame(g db.Game, team string) bool {
	if team == "" {
		return false
	}
	return strings.EqualFold(g.HomeTeam, team) || strings.EqualFold(g.AwayTeam, team)
}

type historicalTeamLines struct {
	spreads map[string]float64
	total   *float64
}

func (h *historicalTeamLines) spreadFor(team string) (float64, bool) {
	if h == nil || len(h.spreads) == 0 || team == "" {
		return 0, false
	}
	for key, line := range h.spreads {
		if strings.EqualFold(key, team) {
			return line, true
		}
	}
	return 0, false
}

func indexHistoricalTeamLines(lines []db.HistoricalLine) map[string]*historicalTeamLines {
	if len(lines) == 0 {
		return nil
	}
	byGame := make(map[string]*historicalTeamLines)
	for _, line := range lines {
		hg := byGame[line.GameID]
		if hg == nil {
			hg = &historicalTeamLines{spreads: make(map[string]float64)}
			byGame[line.GameID] = hg
		}
		switch strings.ToUpper(strings.TrimSpace(line.MarketType)) {
		case market.Spread:
			team := strings.TrimSpace(line.Team)
			if team == "" {
				continue
			}
			if _, exists := hg.spreads[team]; !exists {
				hg.spreads[team] = line.Line
			}
		case market.Total:
			if hg.total == nil {
				v := line.Line
				hg.total = &v
			}
		}
	}
	return byGame
}

func outcomeForThreshold(value, threshold float64) BarOutcome {
	switch {
	case value > threshold:
		return BarOutcomeOver
	case value < threshold:
		return BarOutcomeUnder
	default:
		return BarOutcomePush
	}
}

func countOutcome(outcome BarOutcome, wins, losses, pushes *int) {
	switch outcome {
	case BarOutcomeOver:
		(*wins)++
	case BarOutcomeUnder:
		(*losses)++
	case BarOutcomePush:
		(*pushes)++
	}
}

func formatOutcomeRecord(wins, losses, pushes int) string {
	if pushes > 0 {
		return fmt.Sprintf("%d-%d-%d", wins, losses, pushes)
	}
	return fmt.Sprintf("%d-%d", wins, losses)
}

func atsOutcomeLabel(outcome BarOutcome) string {
	switch outcome {
	case BarOutcomeOver:
		return "Cover"
	case BarOutcomeUnder:
		return "No cover"
	case BarOutcomePush:
		return "Push"
	default:
		return ""
	}
}

func ouOutcomeLabel(outcome BarOutcome) string {
	switch outcome {
	case BarOutcomeOver:
		return "Over"
	case BarOutcomeUnder:
		return "Under"
	case BarOutcomePush:
		return "Push"
	default:
		return ""
	}
}

func buildOpponentATSSummary(
	opponent string,
	settled []db.Game,
	historicalByGame map[string]*historicalTeamLines,
) string {
	if opponent == "" || len(settled) == 0 {
		return ""
	}
	oppGames := make([]db.Game, 0, 5)
	for _, g := range settled {
		if g.HomeScore == nil || g.AwayScore == nil || !teamInGame(g, opponent) {
			continue
		}
		oppGames = append(oppGames, g)
	}
	if len(oppGames) > 5 {
		oppGames = oppGames[len(oppGames)-5:]
	}
	if len(oppGames) == 0 {
		return ""
	}

	var wins, losses, pushes, lined int
	for _, g := range oppGames {
		hg := historicalByGame[g.ID]
		spread, ok := hg.spreadFor(opponent)
		if !ok {
			continue
		}
		lined++
		margin := *g.AwayScore - *g.HomeScore
		if strings.EqualFold(g.HomeTeam, opponent) {
			margin = *g.HomeScore - *g.AwayScore
		}
		outcome := outcomeForThreshold(float64(margin)+spread, 0)
		countOutcome(outcome, &wins, &losses, &pushes)
	}
	if lined == 0 || lined < len(oppGames) {
		return ""
	}
	return fmt.Sprintf("%s %s ATS L%d", opponent, formatOutcomeRecord(wins, losses, pushes), lined)
}

func scaleTeamFormBars(marginBars, totalBars []TeamFormBar) {
	maxMargin := 0
	for _, bar := range marginBars {
		if abs := int(math.Abs(float64(bar.Margin))); abs > maxMargin {
			maxMargin = abs
		}
	}
	if maxMargin <= 0 {
		maxMargin = 1
	}
	for i := range marginBars {
		pct := int(math.Round(math.Abs(float64(marginBars[i].Margin)) / float64(maxMargin) * 100))
		marginBars[i].MarginPct = max(0, min(100, pct))
	}

	maxTotal := 0
	for _, bar := range totalBars {
		if bar.Total > maxTotal {
			maxTotal = bar.Total
		}
	}
	if maxTotal <= 0 {
		maxTotal = 1
	}
	for i := range totalBars {
		pct := int(math.Round(float64(totalBars[i].Total) / float64(maxTotal) * 100))
		totalBars[i].TotalPct = max(0, min(100, pct))
	}
}
