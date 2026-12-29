package research

import (
	"context"
	"fmt"
	"math"
	"strings"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
)

// BarOutcome classifies one chart bar relative to the comparison line.
type BarOutcome string

// Supported chart bar outcomes.
const (
	BarOutcomeNeutral BarOutcome = "neutral"
	BarOutcomeOver    BarOutcome = "over"
	BarOutcomeUnder   BarOutcome = "under"
	BarOutcomePush    BarOutcome = "push"
)

// RankTier classifies a defense rank (#1-#10 tough, #11-#22 neutral, #23-#32 soft).
type RankTier string

// Supported defense rank tiers.
const (
	RankTierTough   RankTier = "tough"
	RankTierNeutral RankTier = "neutral"
	RankTierSoft    RankTier = "soft"
)

// DefRank is a semantic defense rank pill without presentation classes.
type DefRank struct {
	Rank  int
	Label string
	Tier  RankTier
}

// BarChart holds a Last-5 bar chart with an optional comparison line.
type BarChart struct {
	HasLine bool
	Line    *float64
	LinePct int
	Bars    []HitBar
}

// HitBar is one game's bar in a last-5 chart.
type HitBar struct {
	Index         int
	Label         string
	SubLabel      string
	Value         float64
	HeightPct     int
	Outcome       BarOutcome
	OpponentLabel string
	OverallDef    *DefRank
	PosDef        *DefRank
	Weather       string
	Line          *float64
	LinePct       int
	BeatOwnLine   *bool
}

type barGameContext struct {
	Weather string
	Line    *float64
}

func buildPlayerChart(
	report *PlayerReport,
	allGames []float64,
	windowGames []float64,
	entries []espn.GameLogEntry,
	comparisonLine *float64,
	sig analyzer.PlayerResearchSignals,
	contexts []barGameContext,
) {
	l5Len := min(5, len(allGames))
	l5 := allGames[:l5Len]
	l5Med := analyzer.Median(l5)
	report.L5Median = &l5Med
	seasonMean := analyzer.Mean(allGames)
	report.SeasonMean = &seasonMean

	minVal, maxVal := l5[0], l5[0]
	for _, v := range l5[1:] {
		if v < minVal {
			minVal = v
		}
		if v > maxVal {
			maxVal = v
		}
	}
	report.L5Min = &minVal
	report.L5Max = &maxVal

	if comparisonLine != nil {
		l5Hits := 0
		for _, v := range l5 {
			if v > *comparisonLine {
				l5Hits++
			}
		}
		report.L5Hits = l5Hits
		report.L5Total = l5Len

		seasonHits := 0
		for _, v := range allGames {
			if v > *comparisonLine {
				seasonHits++
			}
		}
		report.SeasonHits = seasonHits
		report.SeasonTotal = len(allGames)
	}

	windowLen := len(windowGames)
	fallbackLabels := playerChartFallbackLabels(windowLen)

	normPos := db.NormalizePosition(report.Position)
	rawBars := make([]HitBar, 0, windowLen)
	for i := range windowLen {
		srcIdx := windowLen - 1 - i
		val := windowGames[srcIdx]
		bar := HitBar{
			Index: i + 1,
			Label: fallbackLabels[i],
			Value: val,
		}
		if srcIdx < len(entries) {
			entry := entries[srcIdx]
			if oppLabel := formatEntryOpponent(entry); oppLabel != "" {
				bar.OpponentLabel = oppLabel
				bar.Label = oppLabel
			}
			if entry.Opponent != "" {
				if prof := sig.TeamDefProfiles[entry.Opponent]; prof != nil && prof.DefOverallEPARank > 0 {
					bar.OverallDef = newDefRank(
						prof.DefOverallEPARank,
						fmt.Sprintf("Def #%d", prof.DefOverallEPARank),
					)
				}
				if posRank, ok := sig.PosDefRanks[entry.Opponent]; ok && posRank > 0 && normPos != "" {
					bar.PosDef = newDefRank(posRank, fmt.Sprintf("vs %s #%d", normPos, posRank))
				}
			}
		}
		if i < len(contexts) {
			bar.Weather = contexts[i].Weather
			bar.Line = contexts[i].Line
		}
		rawBars = append(rawBars, bar)
	}

	report.PlayerChart = buildBarChart(rawBars, comparisonLine)
	for _, bar := range report.PlayerChart.Bars {
		if bar.BeatOwnLine == nil {
			continue
		}
		report.OwnLineTotal++
		if *bar.BeatOwnLine {
			report.OwnLineHits++
		}
	}
}

func playerChartFallbackLabels(n int) []string {
	labels := make([]string, n)
	for i := range n {
		fromEnd := n - i
		switch {
		case i == n-1:
			labels[i] = "Last"
		case fromEnd <= 5:
			labels[i] = fmt.Sprintf("L%d", fromEnd)
		default:
			labels[i] = fmt.Sprintf("G%d", i+1)
		}
	}
	return labels
}

func buildOppDefenseChart(
	games []analyzer.OppDefenseGame,
	comparisonLine *float64,
	contexts []barGameContext,
) BarChart {
	rawBars := make([]HitBar, 0, len(games))
	for i, g := range games {
		subLabel := fmt.Sprintf("W%d", g.WeekNum)
		if g.Team != "" {
			subLabel = fmt.Sprintf("%s · W%d", g.Team, g.WeekNum)
		}
		bar := HitBar{
			Index:    i + 1,
			Label:    abbreviatePlayerName(g.PlayerName),
			SubLabel: subLabel,
			Value:    g.Value,
		}
		if i < len(contexts) {
			bar.Weather = contexts[i].Weather
			bar.Line = contexts[i].Line
		}
		rawBars = append(rawBars, bar)
	}
	return buildBarChart(rawBars, comparisonLine)
}

func (s *Service) loadPlayerChartContext(
	ctx context.Context,
	report *PlayerReport,
	games []float64,
	entries []espn.GameLogEntry,
	activeMarket, homeBook string,
) []barGameContext {
	if s == nil || s.store == nil || len(games) == 0 {
		return nil
	}
	gameCount := len(games)
	resolvedGames, resolvedIDs := s.resolvePlayerChartGames(ctx, report.Team, entries, gameCount)
	oddsByGame := s.loadChartOddsByGame(ctx, resolvedIDs, activeMarket)
	historicalByGame := s.loadChartHistoricalLinesByGame(ctx, resolvedIDs, activeMarket)
	names := []string{report.Name}
	if extra, err := s.store.PlayerOddsNames(ctx, report.AthleteID); err == nil {
		names = append(names, extra...)
	}
	normName := db.NormalizePlayerName(report.Name)

	contexts := make([]barGameContext, gameCount)
	for i, g := range resolvedGames {
		if g == nil {
			continue
		}
		contexts[i].Weather = formatGameWeather(*g)
		if line, ok := resolveChartPlayerGameLine(
			oddsByGame[g.ID],
			historicalByGame[g.ID],
			report.AthleteID,
			names,
			normName,
			report.Team,
			homeBook,
		); ok {
			v := line
			contexts[i].Line = &v
		}
	}
	return contexts
}

func (s *Service) resolvePlayerChartGames(
	ctx context.Context,
	team string,
	entries []espn.GameLogEntry,
	gameCount int,
) ([]*db.Game, []string) {
	eventIDs := make([]string, 0, gameCount)
	needWeekFallback := false
	for i := range gameCount {
		srcIdx := gameCount - 1 - i
		if srcIdx >= len(entries) {
			continue
		}
		entry := entries[srcIdx]
		if entry.EventID != "" {
			eventIDs = append(eventIDs, entry.EventID)
		} else if entry.Week > 0 && team != "" && entry.Opponent != "" {
			needWeekFallback = true
		}
	}

	var gamesByID map[string]db.Game
	if len(eventIDs) > 0 {
		if loaded, err := s.store.GamesByIDs(ctx, eventIDs); err == nil {
			gamesByID = loaded
		}
	}

	var (
		gamesByWeek map[int64][]db.Game
		season      int
		seasonTypes []int
	)
	if needWeekFallback {
		gamesByWeek, season, seasonTypes = s.loadPlayerChartWeekGames(ctx, entries, gameCount)
	}

	resolved := make([]*db.Game, gameCount)
	resolvedIDs := make([]string, 0, gameCount)
	for i := range gameCount {
		srcIdx := gameCount - 1 - i
		if srcIdx >= len(entries) {
			continue
		}
		if g, ok := matchPlayerChartGame(entries[srcIdx], team, gamesByID, gamesByWeek, season, seasonTypes); ok {
			resolved[i] = &g
			resolvedIDs = append(resolvedIDs, g.ID)
		}
	}
	return resolved, resolvedIDs
}

func (s *Service) loadPlayerChartWeekGames(
	ctx context.Context,
	entries []espn.GameLogEntry,
	gameCount int,
) (map[int64][]db.Game, int, []int) {
	latest, err := s.store.LatestWeek(ctx)
	if err != nil {
		return nil, 0, nil
	}
	seasonTypes := analyzer.NFLverseSeasonTypes(latest.SeasonType)
	var weekIDs []int64
	for i := range gameCount {
		srcIdx := gameCount - 1 - i
		if srcIdx >= len(entries) {
			continue
		}
		entry := entries[srcIdx]
		if entry.EventID == "" && entry.Week > 0 {
			for _, st := range seasonTypes {
				weekIDs = append(weekIDs, db.WeekID(latest.Season, st, entry.Week))
			}
		}
	}
	loaded, err := s.store.GamesForWeeks(ctx, weekIDs)
	if err != nil {
		return nil, latest.Season, seasonTypes
	}
	return groupGamesByWeek(loaded), latest.Season, seasonTypes
}

func matchPlayerChartGame(
	entry espn.GameLogEntry,
	team string,
	gamesByID map[string]db.Game,
	gamesByWeek map[int64][]db.Game,
	season int,
	seasonTypes []int,
) (db.Game, bool) {
	if entry.EventID != "" {
		if g, ok := gamesByID[entry.EventID]; ok {
			return g, true
		}
	}
	if entry.Week > 0 && team != "" && entry.Opponent != "" && len(gamesByWeek) > 0 {
		for _, st := range seasonTypes {
			if g, ok := resolveGameByWeekTeams(
				gamesByWeek,
				db.WeekID(season, st, entry.Week),
				team,
				entry.Opponent,
			); ok {
				return g, true
			}
		}
	}
	return db.Game{}, false
}

func (s *Service) loadOppDefenseChartContext(
	ctx context.Context,
	oppTeam string,
	oppGames []analyzer.OppDefenseGame,
	activeMarket, homeBook string,
) []barGameContext {
	if s == nil || s.store == nil || len(oppGames) == 0 {
		return nil
	}
	latest, err := s.store.LatestWeek(ctx)
	if err != nil {
		return nil
	}

	weekIDs := make([]int64, 0, len(oppGames))
	for _, g := range oppGames {
		if g.WeekNum > 0 && g.SeasonType > 0 {
			weekIDs = append(weekIDs, db.WeekID(latest.Season, g.SeasonType, g.WeekNum))
		}
	}
	loadedGames, err := s.store.GamesForWeeks(ctx, weekIDs)
	if err != nil {
		return nil
	}
	gamesByWeek := groupGamesByWeek(loadedGames)

	resolvedGames := make([]*db.Game, len(oppGames))
	resolvedIDs := make([]string, 0, len(oppGames))
	for i, og := range oppGames {
		if og.WeekNum <= 0 || og.SeasonType <= 0 || og.Team == "" {
			continue
		}
		weekID := db.WeekID(latest.Season, og.SeasonType, og.WeekNum)
		if g, ok := resolveGameByWeekTeams(gamesByWeek, weekID, og.Team, oppTeam); ok {
			resolvedGames[i] = &g
			resolvedIDs = append(resolvedIDs, g.ID)
		}
	}

	oddsByGame := s.loadChartOddsByGame(ctx, resolvedIDs, activeMarket)
	historicalByGame := s.loadChartHistoricalLinesByGame(ctx, resolvedIDs, activeMarket)

	contexts := make([]barGameContext, len(oppGames))
	for i, g := range resolvedGames {
		if g == nil {
			continue
		}
		contexts[i].Weather = formatGameWeather(*g)
		og := oppGames[i]
		if line, ok := resolveChartPlayerGameLine(
			oddsByGame[g.ID],
			historicalByGame[g.ID],
			"",
			[]string{og.PlayerName},
			db.NormalizePlayerName(og.PlayerName),
			og.Team,
			homeBook,
		); ok {
			v := line
			contexts[i].Line = &v
		}
	}
	return contexts
}

func (s *Service) loadChartOddsByGame(
	ctx context.Context,
	gameIDs []string,
	activeMarket string,
) map[string][]db.Odds {
	if activeMarket == "" || len(gameIDs) == 0 {
		return nil
	}
	rows, err := s.store.OddsForGamesMarket(ctx, gameIDs, activeMarket)
	if err != nil || len(rows) == 0 {
		return nil
	}
	byGame := make(map[string][]db.Odds, len(gameIDs))
	for _, r := range rows {
		byGame[r.GameID] = append(byGame[r.GameID], r)
	}
	return byGame
}

func (s *Service) loadChartHistoricalLinesByGame(
	ctx context.Context,
	gameIDs []string,
	activeMarket string,
) map[string][]db.HistoricalLine {
	if activeMarket == "" || len(gameIDs) == 0 {
		return nil
	}
	rows, err := s.store.HistoricalLinesForGamesMarket(ctx, gameIDs, activeMarket)
	if err != nil || len(rows) == 0 {
		return nil
	}
	byGame := make(map[string][]db.HistoricalLine, len(gameIDs))
	for _, r := range rows {
		byGame[r.GameID] = append(byGame[r.GameID], r)
	}
	return byGame
}

func groupGamesByWeek(games []db.Game) map[int64][]db.Game {
	byWeek := make(map[int64][]db.Game, len(games))
	for _, g := range games {
		byWeek[g.WeekID] = append(byWeek[g.WeekID], g)
	}
	return byWeek
}

func resolveGameByWeekTeams(gamesByWeek map[int64][]db.Game, weekID int64, teamA, teamB string) (db.Game, bool) {
	for _, g := range gamesByWeek[weekID] {
		if teamB != "" {
			if (strings.EqualFold(g.HomeTeam, teamA) && strings.EqualFold(g.AwayTeam, teamB)) ||
				(strings.EqualFold(g.AwayTeam, teamA) && strings.EqualFold(g.HomeTeam, teamB)) {
				return g, true
			}
		} else if strings.EqualFold(g.HomeTeam, teamA) || strings.EqualFold(g.AwayTeam, teamA) {
			return g, true
		}
	}
	return db.Game{}, false
}

func resolveChartPlayerGameLine(
	oddsRows []db.Odds,
	historicalRows []db.HistoricalLine,
	athleteID string,
	names []string,
	normName, team, homeBook string,
) (float64, bool) {
	if line, ok := resolvePlayerGameLine(oddsRows, names, normName, team, homeBook); ok {
		return line, true
	}
	return resolveHistoricalPlayerGameLine(historicalRows, athleteID, names, normName, team, homeBook)
}

func resolveHistoricalPlayerGameLine(
	rows []db.HistoricalLine,
	athleteID string,
	names []string,
	normName, team, homeBook string,
) (float64, bool) {
	if athleteID != "" {
		for i := range rows {
			if rows[i].PlayerID == athleteID {
				return rows[i].PreferredLine(homeBook), true
			}
		}
	}
	var fallback *db.HistoricalLine
	for i := range rows {
		r := &rows[i]
		if athleteID != "" && r.PlayerID != "" && r.PlayerID != athleteID {
			continue
		}
		if team != "" && r.Team != "" && !strings.EqualFold(r.Team, team) {
			continue
		}
		if !matchesPlayerCandidate(r.PlayerName, names, normName) {
			continue
		}
		if team != "" && strings.EqualFold(r.Team, team) {
			return r.PreferredLine(homeBook), true
		}
		if fallback == nil {
			fallback = r
		}
	}
	if fallback != nil {
		return fallback.PreferredLine(homeBook), true
	}
	return 0, false
}

func resolvePlayerGameLine(
	rows []db.Odds,
	names []string,
	normName, team, homeBook string,
) (float64, bool) {
	if len(rows) == 0 {
		return 0, false
	}

	homeKey := db.NormalizeBook(homeBook)
	var homeLine *float64
	bookLines := make(map[string]float64)
	bookHasOver := make(map[string]bool)

	for _, r := range rows {
		if r.Line == nil {
			continue
		}
		if team != "" && r.Team != "" && !strings.EqualFold(r.Team, team) {
			continue
		}
		if !matchesPlayerCandidate(r.PlayerName, names, normName) {
			continue
		}
		bookKey := db.NormalizeBook(r.Book)
		isOver := strings.EqualFold(r.Side, "OVER")
		if homeKey != "" && bookKey == homeKey {
			if homeLine == nil || isOver {
				v := *r.Line
				homeLine = &v
			}
		}
		if _, exists := bookLines[bookKey]; !exists || (isOver && !bookHasOver[bookKey]) {
			bookLines[bookKey] = *r.Line
			bookHasOver[bookKey] = isOver
		}
	}

	if homeLine != nil {
		return *homeLine, true
	}
	if len(bookLines) == 0 {
		return 0, false
	}
	lines := make([]float64, 0, len(bookLines))
	for _, line := range bookLines {
		lines = append(lines, line)
	}
	return analyzer.Median(lines), true
}

func matchesPlayerCandidate(oddsName string, candidates []string, normTarget string) bool {
	if normTarget != "" && db.NormalizePlayerName(oddsName) == normTarget {
		return true
	}
	for _, c := range candidates {
		if c != "" && strings.EqualFold(oddsName, c) {
			return true
		}
	}
	return false
}

func buildBarChart(bars []HitBar, comparisonLine *float64) BarChart {
	maxVal := 0.0
	for _, b := range bars {
		if b.Value > maxVal {
			maxVal = b.Value
		}
		if b.Line != nil && *b.Line > maxVal {
			maxVal = *b.Line
		}
	}
	if comparisonLine != nil && *comparisonLine > maxVal {
		maxVal = *comparisonLine
	}
	if maxVal <= 0 {
		maxVal = 1
	}

	out := make([]HitBar, len(bars))
	for i, bar := range bars {
		pct := int(math.Round((bar.Value / maxVal) * 100))
		bar.HeightPct = max(0, min(100, pct))
		if bar.Line != nil {
			linePct := int(math.Round((*bar.Line / maxVal) * 100))
			bar.LinePct = max(0, min(100, linePct))
			beat := bar.Value > *bar.Line
			bar.BeatOwnLine = &beat
		} else {
			bar.LinePct = 0
			bar.BeatOwnLine = nil
		}

		if comparisonLine != nil {
			switch {
			case bar.Value > *comparisonLine:
				bar.Outcome = BarOutcomeOver
			case bar.Value < *comparisonLine:
				bar.Outcome = BarOutcomeUnder
			default:
				bar.Outcome = BarOutcomePush
			}
		} else {
			bar.Outcome = BarOutcomeNeutral
		}
		out[i] = bar
	}

	chart := BarChart{Bars: out}
	if comparisonLine != nil {
		v := *comparisonLine
		linePct := int(math.Round((v / maxVal) * 100))
		chart.HasLine = true
		chart.Line = &v
		chart.LinePct = max(0, min(100, linePct))
	}
	return chart
}

func newDefRank(rank int, label string) *DefRank {
	if rank <= 0 {
		return nil
	}
	tier := RankTierNeutral
	switch {
	case rank <= 10:
		tier = RankTierTough
	case rank >= 23:
		tier = RankTierSoft
	}
	return &DefRank{
		Rank:  rank,
		Label: label,
		Tier:  tier,
	}
}

func formatEntryOpponent(entry espn.GameLogEntry) string {
	opp := strings.TrimSpace(entry.Opponent)
	if opp == "" {
		return ""
	}
	atVs := strings.TrimSpace(entry.AtVs)
	switch atVs {
	case "":
		return opp
	case "@":
		return "@" + opp
	default:
		return atVs + " " + opp
	}
}

func formatGameWeather(game db.Game) string {
	if game.Indoor {
		return "Indoor"
	}
	var parts []string
	if game.TempF != nil {
		parts = append(parts, fmt.Sprintf("%.0f°F", *game.TempF))
	}
	if game.WindMPH != nil {
		parts = append(parts, fmt.Sprintf("%.0f mph", *game.WindMPH))
	}
	return strings.Join(parts, " · ")
}

func abbreviatePlayerName(name string) string {
	parts := strings.Fields(name)
	if len(parts) == 0 {
		return ""
	}
	if len(parts) == 1 {
		return parts[0]
	}
	r, _ := utf8.DecodeRuneInString(parts[0])
	return fmt.Sprintf("%c. %s", r, strings.Join(parts[1:], " "))
}
