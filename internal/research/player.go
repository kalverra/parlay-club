package research

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/espn"
	"github.com/kalverra/parlay-club/internal/market"
)

// Player chart window values supported by LoadPlayer.
const (
	WindowL5     = "l5"
	WindowL10    = "l10"
	WindowSeason = "season"
)

// NormalizeWindow folds a window query value to one of the supported player
// chart windows, defaulting to L5.
func NormalizeWindow(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case WindowL10:
		return WindowL10
	case WindowSeason:
		return WindowSeason
	default:
		return WindowL5
	}
}

// PlayerRequest selects the athlete, optional leg market/line and explicit
// market/line overrides, chart window, and viewer home book for LoadPlayer.
type PlayerRequest struct {
	AthleteID string
	LegMarket string
	LegLine   *float64
	Market    string
	Line      *float64
	Window    string
	HomeBook  string
}

// PlayerReport holds cached player hit bars, matchup context, usage tiles,
// and opponent-defense signals without URLs or presentation classes.
type PlayerReport struct {
	AthleteID          string
	Name               string
	Team               string
	Position           string
	Jersey             string
	HeadshotURL        string
	TeamLogo           string
	InjuryStatus       string
	GamesPlayed        int
	Window             string
	ActiveMarket       string
	ActiveMarketName   string
	ComparisonLine     *float64
	L5Median           *float64
	SeasonMean         *float64
	L5Hits             int
	L5Total            int
	SeasonHits         int
	SeasonTotal        int
	OwnLineHits        int
	OwnLineTotal       int
	L5Min              *float64
	L5Max              *float64
	PlayerChart        BarChart
	CorrelatedStats    []CorrelatedStat
	ExpectedVsActual   *ExpectedVsActual
	PassIntExpectation *PassIntExpectation
	OppDefenseTitle    string
	OppOverallRank     int
	OppPosRank         int
	OppOverallDef      *DefRank
	OppPosDef          *DefRank
	OppDefenseChart    *BarChart
	Matchup            *MatchupContext
	UsageTiles         []UsageTile
	AvailableMarkets   []MarketOption
}

// MatchupContext holds this week's game context for the player's team.
type MatchupContext struct {
	GameID        string
	Opponent      string
	OpponentLabel string
	OpponentLogo  string
	Spread        *float64
	GameTotal     *float64
	Weather       string
}

// UsageTileKey identifies a usage tile's metric independently of its display
// label so sparkline attachment survives copy changes.
type UsageTileKey string

// Stable usage tile metric keys.
const (
	UsageTileKeyPassAtt       UsageTileKey = "pass_att_per_game"
	UsageTileKeyEPA           UsageTileKey = "epa_per_game"
	UsageTileKeyCarries       UsageTileKey = "carries_per_game"
	UsageTileKeySnapPct       UsageTileKey = "snap_pct"
	UsageTileKeyTargets       UsageTileKey = "targets_per_game"
	UsageTileKeyRZOpps        UsageTileKey = "rz_opps_per_game"
	UsageTileKeyTargetShare   UsageTileKey = "target_share"
	UsageTileKeyAirYardsShare UsageTileKey = "air_yards_share"
	UsageTileKeyWOPR          UsageTileKey = "wopr"

	UsageTileKeyTimeToThrow    UsageTileKey = "ngs_time_to_throw"
	UsageTileKeyTightWindow    UsageTileKey = "ngs_tight_window_pct"
	UsageTileKeyADOT           UsageTileKey = "ngs_adot"
	UsageTileKeyExpPassInts    UsageTileKey = "exp_pass_ints"
	UsageTileKeySeparation     UsageTileKey = "ngs_separation"
	UsageTileKeyAirYards       UsageTileKey = "air_yards"
	UsageTileKeyYAC            UsageTileKey = "yac"
	UsageTileKeyYACPlus        UsageTileKey = "ngs_yac_above_exp"
	UsageTileKeyExplosivePlays UsageTileKey = "rec_20"
	UsageTileKeyStackedBox     UsageTileKey = "ngs_stacked_box_pct"
	UsageTileKeyRYOE           UsageTileKey = "ngs_ryoe_per_att"
	UsageTileKeyExplosiveRuns  UsageTileKey = "rush_20"
	UsageTileKeyDefSnapPct     UsageTileKey = "def_snap_pct"
)

// UsageTile is one position-tailored stat tile in the research card.
type UsageTile struct {
	Key       UsageTileKey
	Label     string
	Value     string
	TermSlug  string
	Sparkline []float64
}

// MarketOption is one selectable market for an athlete without URLs.
type MarketOption struct {
	Market string
	Label  string
	Active bool
}

// LoadPlayer builds the PlayerReport for one athlete from cached data, falling
// back to cached nflverse weekly stats when ESPN game logs are missing or lack
// the active market.
func (s *Service) LoadPlayer(ctx context.Context, req PlayerRequest) (*PlayerReport, error) {
	player, playerErr := s.store.RosterPlayerByID(ctx, req.AthleteID)
	gamelog, logErr := s.store.PlayerGameLog(ctx, req.AthleteID)
	pWeeks := s.loadNFLversePlayerWeeks(ctx, req.AthleteID)

	if playerErr != nil && logErr != nil && len(pWeeks) == 0 {
		return nil, db.ErrPlayerNotFound
	}

	report := &PlayerReport{
		AthleteID:    req.AthleteID,
		Name:         player.FullName,
		Team:         player.Team,
		Position:     player.Position,
		Jersey:       player.Jersey,
		HeadshotURL:  player.HeadshotURL,
		InjuryStatus: strings.TrimSpace(player.InjuryStatus),
		Window:       NormalizeWindow(req.Window),
	}
	if len(pWeeks) > 0 {
		if report.Name == "" {
			report.Name = pWeeks[0].PlayerName
		}
		if report.Team == "" {
			report.Team = pWeeks[0].Team
		}
		if report.Position == "" {
			report.Position = pWeeks[0].Position
		}
	}
	if report.Name == "" {
		report.Name = "Athlete #" + req.AthleteID
	}

	var logos map[string]string
	if loadedLogos, err := s.store.TeamLogos(ctx); err == nil {
		logos = loadedLogos
		if report.Team != "" {
			report.TeamLogo = logos[report.Team]
		}
	}

	var markets map[string][]float64
	var entries []espn.GameLogEntry
	if logErr == nil {
		report.GamesPlayed = gamelog.GamesPlayed
		_ = json.Unmarshal([]byte(gamelog.StatsJSON), &markets)
		if gamelog.GamesJSON != "" {
			_ = json.Unmarshal([]byte(gamelog.GamesJSON), &entries)
		}
	}

	nflvMarkets, nflvEntries := buildNFLverseResearchGameLog(pWeeks, report.Position)
	if len(markets) == 0 && len(nflvMarkets) > 0 {
		markets = nflvMarkets
		entries = nflvEntries
		if report.GamesPlayed == 0 {
			report.GamesPlayed = len(pWeeks)
		}
	}

	optionMarkets := markets
	if len(nflvMarkets) > 0 {
		optionMarkets = make(map[string][]float64, len(markets)+len(nflvMarkets))
		for k, v := range nflvMarkets {
			if len(v) > 0 {
				optionMarkets[k] = v
			}
		}
		for k, v := range markets {
			if len(v) > 0 {
				optionMarkets[k] = v
			}
		}
	}

	activeMarket, comparisonLine := s.resolveMarketAndLine(
		ctx, req.AthleteID, player, report.Position, optionMarkets, req.LegMarket, req.LegLine, req.Market, req.Line,
	)

	report.ActiveMarket = activeMarket
	report.ActiveMarketName = db.MarketLabel(activeMarket)
	if report.ActiveMarketName == "" {
		report.ActiveMarketName = activeMarket
	}
	if comparisonLine != nil {
		v := *comparisonLine
		report.ComparisonLine = &v
	}

	report.AvailableMarkets = buildMarketOptions(optionMarkets, activeMarket)

	s.populateMatchupContext(ctx, report, logos)
	report.PassIntExpectation = buildPassIntExpectation(pWeeks)
	sig := s.populateNFLverseResearch(ctx, report, activeMarket, comparisonLine, req.HomeBook, pWeeks)
	report.UsageTiles = attachUsageSparklines(report.UsageTiles, pWeeks)

	chartGames := markets[activeMarket]
	chartEntries := entries
	if len(chartGames) == 0 && len(nflvMarkets[activeMarket]) > 0 {
		chartGames = nflvMarkets[activeMarket]
		chartEntries = nflvEntries
		if report.GamesPlayed == 0 {
			report.GamesPlayed = len(pWeeks)
		}
	}
	if len(chartGames) > 0 {
		windowGames, windowEntries := slicePlayerWindow(chartGames, chartEntries, report.Window)
		barCtx := s.loadPlayerChartContext(ctx, report, windowGames, windowEntries, activeMarket, req.HomeBook)
		buildPlayerChart(report, chartGames, windowGames, windowEntries, comparisonLine, sig, barCtx)
		buildCorrelatedStats(report, pWeeks, windowEntries, activeMarket)
	}

	return report, nil
}

// slicePlayerWindow trims a most-recent-first game log to the requested chart
// window. Entries stay aligned to the front of the game log.
func slicePlayerWindow(
	games []float64,
	entries []espn.GameLogEntry,
	window string,
) ([]float64, []espn.GameLogEntry) {
	count := len(games)
	switch NormalizeWindow(window) {
	case WindowL10:
		count = min(10, count)
	case WindowSeason:
	default:
		count = min(5, count)
	}
	return games[:count], entries[:min(count, len(entries))]
}

func (s *Service) loadNFLversePlayerWeeks(ctx context.Context, athleteID string) []db.NFLversePlayerWeek {
	if athleteID == "" || s.store == nil {
		return nil
	}
	week, err := s.store.LatestWeek(ctx)
	if err != nil {
		return nil
	}
	seasonTypes := analyzer.NFLverseSeasonTypes(week.SeasonType)
	rows, err := s.store.NFLversePlayerWeeksForPlayerTypes(ctx, athleteID, week.Season, seasonTypes...)
	if err != nil || len(rows) == 0 {
		return nil
	}
	return rows
}

func nflverseSupportedMarkets() []string {
	supported := make([]string, 0, 14)
	for _, id := range market.PlayerPropIDs() {
		switch id {
		case market.PassYds, market.PassTDs, market.PassAtt, market.PassRushYds,
			market.RushYds, market.RushAtt, market.RushRecYds, market.RushTDs,
			market.RecYds, market.Receptions, market.RecTDs, market.Targets,
			market.AnytimeTD, market.KickerPts:
			supported = append(supported, id)
		}
	}
	return supported
}

func buildNFLverseResearchGameLog(
	rows []db.NFLversePlayerWeek,
	position string,
) (map[string][]float64, []espn.GameLogEntry) {
	if len(rows) == 0 {
		return nil, nil
	}
	normPos := db.NormalizePosition(position)
	if normPos == "" {
		normPos = db.NormalizePosition(rows[0].Position)
	}

	supported := nflverseSupportedMarkets()
	n := len(rows)
	all := make(map[string][]float64, len(supported))
	for _, m := range supported {
		all[m] = make([]float64, 0, n)
	}
	entries := make([]espn.GameLogEntry, 0, n)
	hasNonZero := make(map[string]bool, len(supported))
	for _, r := range rows {
		box := market.BoxStats{
			PassingYards:       r.PassYds,
			PassingTDs:         r.PassTDs,
			PassingAttempts:    r.PassAtt,
			RushingYards:       r.RushYds,
			RushingAttempts:    r.Carries,
			RushingTDs:         r.RushTDs,
			ReceivingYards:     r.RecYds,
			Receptions:         r.Receptions,
			Targets:            r.Targets,
			ReceivingTDs:       r.RecTDs,
			TotalKickingPoints: r.KickerPts,
		}
		for _, m := range supported {
			v, ok := market.PlayerStat(m, box)
			if !ok {
				continue
			}
			all[m] = append(all[m], v)
			if v != 0 {
				hasNonZero[m] = true
			}
		}
		entries = append(entries, espn.GameLogEntry{
			Week:     r.WeekNum,
			Opponent: r.Opponent,
		})
	}

	markets := make(map[string][]float64, len(all))
	for _, m := range positionPrimaryMarkets(normPos) {
		if vals, ok := all[m]; ok {
			markets[m] = vals
		}
	}
	for m, vals := range all {
		if hasNonZero[m] {
			markets[m] = vals
		}
	}
	if len(markets) == 0 {
		markets = all
	}
	return markets, entries
}

func positionPrimaryMarkets(normPos string) []string {
	var out []string
	for _, id := range market.PlayerPropIDs() {
		cat := market.CategoryOf(id)
		switch normPos {
		case "QB":
			if cat == market.CategoryPassing ||
				(cat == market.CategoryRushing && id != market.RushRecYds) ||
				cat == market.CategoryTDs {
				out = append(out, id)
			}
		case "RB":
			if cat == market.CategoryRushing || cat == market.CategoryReceiving || cat == market.CategoryTDs {
				out = append(out, id)
			}
		case "WR", "TE":
			if cat == market.CategoryReceiving || cat == market.CategoryTDs {
				out = append(out, id)
			}
		case "K":
			if cat == market.CategoryKicking {
				out = append(out, id)
			}
		case "DE", "DT", "DL", "EDGE", "LB", "ILB", "OLB", "CB", "S", "FS", "SS", "DB", "NT":
			if cat == market.CategoryDefense {
				out = append(out, id)
			}
		}
	}
	return out
}

func (s *Service) populateMatchupContext(
	ctx context.Context,
	report *PlayerReport,
	logos map[string]string,
) {
	if report.Team == "" {
		return
	}
	week, err := s.store.LatestWeek(ctx)
	if err != nil {
		return
	}
	weekGames, err := s.store.GamesForWeek(ctx, week.ID)
	if err != nil {
		return
	}

	var game *db.Game
	var opp string
	var isHome bool
	for i := range weekGames {
		g := &weekGames[i]
		switch report.Team {
		case g.HomeTeam:
			game = g
			opp = g.AwayTeam
			isHome = true
		case g.AwayTeam:
			game = g
			opp = g.HomeTeam
			isHome = false
		}
		if game != nil {
			break
		}
	}
	if game == nil || opp == "" {
		return
	}

	oppLabel := "@ " + opp
	if isHome {
		oppLabel = "vs " + opp
	}
	mc := &MatchupContext{
		GameID:        game.ID,
		Opponent:      opp,
		OpponentLabel: oppLabel,
		OpponentLogo:  logos[opp],
		Weather:       formatGameWeather(*game),
	}

	if oddsRows, err := s.store.OddsForGame(ctx, game.ID); err == nil {
		for _, o := range oddsRows {
			if o.Line == nil {
				continue
			}
			if mc.Spread == nil && o.MarketType == market.Spread && o.Team == report.Team {
				v := *o.Line
				mc.Spread = &v
			}
			if mc.GameTotal == nil && o.MarketType == market.Total {
				v := *o.Line
				mc.GameTotal = &v
			}
			if mc.Spread != nil && mc.GameTotal != nil {
				break
			}
		}
	}

	report.Matchup = mc
}

func (s *Service) populateNFLverseResearch(
	ctx context.Context,
	report *PlayerReport,
	activeMarket string,
	comparisonLine *float64,
	homeBook string,
	weeks []db.NFLversePlayerWeek,
) analyzer.PlayerResearchSignals {
	sig := analyzer.LoadPlayerResearchSignals(
		ctx, s.store, s.currentTime(), report.AthleteID, report.Team, report.Position, activeMarket,
	)
	var oppDefLabel, oppDefRank string
	if sig.OppDefRank > 0 {
		if sig.OppDefSplit == "rush" {
			oppDefLabel = "Opp Rush Def"
		} else {
			oppDefLabel = "Opp Pass Def"
		}
		oppDefRank = fmt.Sprintf("#%d vs %s", sig.OppDefRank, sig.Opponent)
	}

	report.UsageTiles = buildUsageTiles(
		report.Position, sig, oppDefLabel, oppDefRank, activeMarket, report.Window, weeks,
	)

	normPos := db.NormalizePosition(report.Position)
	oppRoleLabel := sig.OppRoleLabel
	if oppRoleLabel == "" {
		oppRoleLabel = normPos
	}
	if sig.Opponent != "" && oppRoleLabel != "" && report.ActiveMarketName != "" {
		report.OppDefenseTitle = fmt.Sprintf(
			"%s Defense · Last 5 vs %s · %s",
			sig.Opponent,
			oppRoleLabel,
			report.ActiveMarketName,
		)
	}
	if sig.OppOverallDefRank > 0 {
		report.OppOverallRank = sig.OppOverallDefRank
		report.OppOverallDef = newDefRank(sig.OppOverallDefRank, fmt.Sprintf("Def #%d", sig.OppOverallDefRank))
	}
	if sig.OppPosDefRank > 0 && normPos != "" {
		report.OppPosRank = sig.OppPosDefRank
		report.OppPosDef = newDefRank(sig.OppPosDefRank, fmt.Sprintf("vs %s #%d", normPos, sig.OppPosDefRank))
	}
	if len(sig.OppDefenseL5) > 0 {
		oppCtx := s.loadOppDefenseChartContext(ctx, sig.Opponent, sig.OppDefenseL5, activeMarket, homeBook)
		chart := buildOppDefenseChart(sig.OppDefenseL5, comparisonLine, oppCtx)
		report.OppDefenseChart = &chart
	}

	return sig
}

func (s *Service) resolveMarketAndLine(
	ctx context.Context,
	athleteID string,
	player db.RosterPlayer,
	position string,
	markets map[string][]float64,
	legMarket string,
	legLine *float64,
	marketParam string,
	lineParam *float64,
) (string, *float64) {
	activeMarket := marketParam
	var comparisonLine *float64
	if lineParam != nil {
		v := *lineParam
		comparisonLine = &v
	}

	if activeMarket == "" && legMarket != "" {
		activeMarket = legMarket
	}

	if activeMarket == "" && (player.FullName != "" || athleteID != "") {
		prop, ok, err := s.store.LatestPropForPlayer(ctx, athleteID, player.FullName, player.Team)
		if err == nil && ok {
			if prop.MarketType != "" {
				activeMarket = prop.MarketType
			}
			if comparisonLine == nil && prop.Line != nil {
				v := *prop.Line
				comparisonLine = &v
			}
		}
	}

	if activeMarket == "" && len(markets) > 0 {
		activeMarket = defaultResearchMarket(position, markets)
	}

	if comparisonLine == nil && legLine != nil && (legMarket == "" || legMarket == activeMarket) {
		v := *legLine
		comparisonLine = &v
	}

	if comparisonLine == nil && activeMarket != "" && (player.FullName != "" || athleteID != "") {
		prop, ok, err := s.store.LatestPropForPlayerMarket(
			ctx, athleteID, player.FullName, player.Team, activeMarket,
		)
		if err == nil && ok && prop.Line != nil {
			v := *prop.Line
			comparisonLine = &v
		}
	}

	return activeMarket, comparisonLine
}

func defaultResearchMarket(position string, markets map[string][]float64) string {
	for _, m := range positionPrimaryMarkets(db.NormalizePosition(position)) {
		if len(markets[m]) > 0 {
			return m
		}
	}
	for _, m := range market.PlayerPropIDs() {
		if len(markets[m]) > 0 {
			return m
		}
	}
	for m, vals := range markets {
		if len(vals) > 0 {
			return m
		}
	}
	return ""
}

func buildMarketOptions(
	markets map[string][]float64,
	activeMarket string,
) []MarketOption {
	standardMarkets := market.PlayerPropIDs()
	var options []MarketOption
	for _, m := range standardMarkets {
		if len(markets[m]) == 0 {
			continue
		}
		label := db.MarketLabel(m)
		if label == "" {
			label = m
		}
		options = append(options, MarketOption{
			Market: m,
			Label:  label,
			Active: m == activeMarket,
		})
	}
	return options
}

// attachUsageSparklines adds the last five nflverse weekly values to each
// usage tile that maps to a tracked metric. Weeks without nflverse rows leave
// Sparkline nil so the view degrades without an empty chart.
func attachUsageSparklines(tiles []UsageTile, weeks []db.NFLversePlayerWeek) []UsageTile {
	if len(tiles) == 0 || len(weeks) == 0 {
		return tiles
	}
	sorted := append([]db.NFLversePlayerWeek(nil), weeks...)
	slices.SortStableFunc(sorted, func(a, b db.NFLversePlayerWeek) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
			return c
		}
		return cmp.Compare(a.WeekNum, b.WeekNum)
	})
	if len(sorted) > 5 {
		sorted = sorted[len(sorted)-5:]
	}
	out := make([]UsageTile, 0, len(tiles))
	for _, tile := range tiles {
		if extract, ok := usageSparklineExtractor(tile.Key); ok {
			series := make([]float64, 0, len(sorted))
			for _, w := range sorted {
				series = append(series, extract(w))
			}
			tile.Sparkline = series
		}
		out = append(out, tile)
	}
	return out
}

func usageSparklineExtractor(key UsageTileKey) (func(db.NFLversePlayerWeek) float64, bool) {
	switch key {
	case UsageTileKeyPassAtt:
		return func(w db.NFLversePlayerWeek) float64 { return float64(w.PassAtt) }, true
	case UsageTileKeyEPA:
		return func(w db.NFLversePlayerWeek) float64 { return w.TotalEPA }, true
	case UsageTileKeyCarries:
		return func(w db.NFLversePlayerWeek) float64 { return float64(w.Carries) }, true
	case UsageTileKeySnapPct:
		return func(w db.NFLversePlayerWeek) float64 { return w.OffensePct }, true
	case UsageTileKeyTargets:
		return func(w db.NFLversePlayerWeek) float64 { return float64(w.Targets) }, true
	case UsageTileKeyRZOpps:
		return func(w db.NFLversePlayerWeek) float64 { return float64(w.RZOpps) }, true
	case UsageTileKeyTargetShare:
		return func(w db.NFLversePlayerWeek) float64 { return w.TargetShare }, true
	case UsageTileKeyAirYardsShare:
		return func(w db.NFLversePlayerWeek) float64 { return w.AirYardsShare }, true
	case UsageTileKeyWOPR:
		return func(w db.NFLversePlayerWeek) float64 { return w.WOPR }, true
	case UsageTileKeyDefSnapPct:
		return func(w db.NFLversePlayerWeek) float64 { return w.DefensePct }, true
	default:
		return nil, false
	}
}

func buildUsageTiles(
	position string,
	sig analyzer.PlayerResearchSignals,
	oppDefLabel, oppDefRank string,
	activeMarket, window string,
	weeks []db.NFLversePlayerWeek,
) []UsageTile {
	if !sig.HasUsage && sig.OppDefRank <= 0 && len(weeks) == 0 {
		return nil
	}

	advanced := buildMarketUsageTiles(activeMarket, window, weeks)
	base := buildBaseUsageTiles(position, sig, oppDefLabel, oppDefRank)
	return mergeUsageTiles(advanced, base)
}

func mergeUsageTiles(advanced, base []UsageTile) []UsageTile {
	const maxUsageTiles = 4
	out := make([]UsageTile, 0, maxUsageTiles)
	seen := make(map[UsageTileKey]struct{}, maxUsageTiles)
	add := func(tiles []UsageTile) {
		for _, tile := range tiles {
			if len(out) >= maxUsageTiles {
				return
			}
			if tile.Key != "" {
				if _, ok := seen[tile.Key]; ok {
					continue
				}
				seen[tile.Key] = struct{}{}
			}
			out = append(out, tile)
		}
	}
	add(advanced)
	add(base)
	return out
}

func buildBaseUsageTiles(
	position string,
	sig analyzer.PlayerResearchSignals,
	oppDefLabel, oppDefRank string,
) []UsageTile {
	normPos := db.NormalizePosition(position)
	if sig.HasUsage {
		switch normPos {
		case "QB":
			label := oppDefLabel
			if label == "" {
				label = "Opp Def"
			}
			rank := oppDefRank
			if rank == "" {
				rank = "--"
			}
			return []UsageTile{
				{Key: UsageTileKeyPassAtt, Label: "Pass Att/g (L3)", Value: fmt.Sprintf("%.1f", sig.PassAttPerGame)},
				{Key: UsageTileKeyEPA, Label: "EPA/g (L3)", Value: fmt.Sprintf("%.1f", sig.EPAPerGame)},
				{Key: UsageTileKeyCarries, Label: "Rush Att/g (L3)", Value: fmt.Sprintf("%.1f", sig.CarriesPerGame)},
				{Label: label, Value: rank},
			}
		case "RB":
			return []UsageTile{
				{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: fmt.Sprintf("%.0f%%", sig.SnapPct*100)},
				{Key: UsageTileKeyCarries, Label: "Carries/g (L3)", Value: fmt.Sprintf("%.1f", sig.CarriesPerGame)},
				{Key: UsageTileKeyTargets, Label: "Targets/g (L3)", Value: fmt.Sprintf("%.1f", sig.TargetsPerGame)},
				{Key: UsageTileKeyRZOpps, Label: "RZ Opps/g", Value: fmt.Sprintf("%.1f", sig.RZOppsPerGame)},
			}
		case "WR", "TE":
			return []UsageTile{
				{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: fmt.Sprintf("%.0f%%", sig.SnapPct*100)},
				{
					Key:   UsageTileKeyTargetShare,
					Label: "Target share",
					Value: fmt.Sprintf("%.1f%%", sig.TargetShare*100),
				},
				{
					Key:   UsageTileKeyAirYardsShare,
					Label: "Air Yards %",
					Value: fmt.Sprintf("%.1f%%", sig.AirYardsShare*100),
				},
				{Key: UsageTileKeyWOPR, Label: "WOPR", Value: fmt.Sprintf("%.2f", sig.WOPR)},
			}
		}
	}

	var tiles []UsageTile
	if sig.HasUsage && sig.SnapPct > 0 {
		tiles = append(
			tiles,
			UsageTile{Key: UsageTileKeySnapPct, Label: "Snap % (L3)", Value: fmt.Sprintf("%.0f%%", sig.SnapPct*100)},
		)
	}
	if sig.OppDefRank > 0 {
		label := oppDefLabel
		if label == "" {
			label = "Opp Def"
		}
		tiles = append(tiles, UsageTile{Label: label, Value: oppDefRank})
	}
	return tiles
}

// buildMarketUsageTiles emits the 1-4 advanced tiles that explain the active
// market. Each metric needs at least two weeks with data in the active window
// so a single outlier or a legacy zero-filled row never turns into a tile.
func buildMarketUsageTiles(
	activeMarket, window string,
	weeks []db.NFLversePlayerWeek,
) []UsageTile {
	if len(weeks) == 0 {
		return nil
	}
	windowWeeks := usageWindowWeeks(weeks, window)

	type metric struct {
		key      UsageTileKey
		label    string
		termSlug string
		extract  func(db.NFLversePlayerWeek) (float64, bool)
		present  func(db.NFLversePlayerWeek) bool
		format   func(float64) string
	}
	ngs := func(get func(db.NFLversePlayerWeek) *float64) func(db.NFLversePlayerWeek) (float64, bool) {
		return func(w db.NFLversePlayerWeek) (float64, bool) {
			v := get(w)
			if v == nil {
				return 0, false
			}
			return *v, true
		}
	}
	ngsPresent := func(get func(db.NFLversePlayerWeek) *float64) func(db.NFLversePlayerWeek) bool {
		return func(w db.NFLversePlayerWeek) bool { return get(w) != nil }
	}
	intExtract := func(get func(db.NFLversePlayerWeek) int) func(db.NFLversePlayerWeek) (float64, bool) {
		return func(w db.NFLversePlayerWeek) (float64, bool) {
			return float64(get(w)), true
		}
	}
	nonzeroPresent := func(get func(db.NFLversePlayerWeek) int) func(db.NFLversePlayerWeek) bool {
		return func(w db.NFLversePlayerWeek) bool { return get(w) != 0 }
	}
	floatExtract := func(get func(db.NFLversePlayerWeek) float64) func(db.NFLversePlayerWeek) (float64, bool) {
		return func(w db.NFLversePlayerWeek) (float64, bool) {
			return get(w), true
		}
	}
	positivePresent := func(get func(db.NFLversePlayerWeek) float64) func(db.NFLversePlayerWeek) bool {
		return func(w db.NFLversePlayerWeek) bool { return get(w) > 0 }
	}

	timeToThrow := metric{
		key: UsageTileKeyTimeToThrow, label: "Time to Throw", termSlug: "time-to-throw",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSTimeToThrow }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSTimeToThrow }),
		format:  func(v float64) string { return fmt.Sprintf("%.2fs", v) },
	}
	tightWindow := metric{
		key: UsageTileKeyTightWindow, label: "Tight-Window %", termSlug: "tight-window-pct",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSAggressiveness }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSAggressiveness }),
		format:  func(v float64) string { return fmt.Sprintf("%.0f%%", v) },
	}
	adot := metric{
		key: UsageTileKeyADOT, label: "aDOT", termSlug: "adot",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSIntendedAirYards }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSIntendedAirYards }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f yd", v) },
	}
	expInts := metric{
		key: UsageTileKeyExpPassInts, label: "Exp INTs", termSlug: "expected-interceptions",
		extract: floatExtract(func(w db.NFLversePlayerWeek) float64 { return w.ExpPassInts }),
		present: positivePresent(func(w db.NFLversePlayerWeek) float64 { return w.ExpPassInts }),
		format:  func(v float64) string { return fmt.Sprintf("%.2f", v) },
	}
	separation := metric{
		key: UsageTileKeySeparation, label: "Separation", termSlug: "separation",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSAvgSeparation }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSAvgSeparation }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f yd", v) },
	}
	airYards := metric{
		key: UsageTileKeyAirYards, label: "Air Yards", termSlug: "air-yards",
		extract: intExtract(func(w db.NFLversePlayerWeek) int { return w.RecAirYards }),
		present: nonzeroPresent(func(w db.NFLversePlayerWeek) int { return w.RecAirYards }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f", v) },
	}
	yac := metric{
		key: UsageTileKeyYAC, label: "YAC", termSlug: "yac",
		extract: intExtract(func(w db.NFLversePlayerWeek) int { return w.RecYAC }),
		present: nonzeroPresent(func(w db.NFLversePlayerWeek) int { return w.RecYAC }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f", v) },
	}
	yacPlus := metric{
		key: UsageTileKeyYACPlus, label: "YAC+", termSlug: "yac-over-expected",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSYACAboveExp }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSYACAboveExp }),
		format:  func(v float64) string { return fmt.Sprintf("%+.1f", v) },
	}
	explosivePlays := metric{
		key: UsageTileKeyExplosivePlays, label: "20+ Yd Plays", termSlug: "explosive-plays",
		extract: intExtract(func(w db.NFLversePlayerWeek) int { return w.Rec20 }),
		present: nonzeroPresent(func(w db.NFLversePlayerWeek) int { return w.Rec20 }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f", v) },
	}
	stackedBox := metric{
		key: UsageTileKeyStackedBox, label: "Stacked Box %", termSlug: "stacked-box",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSStackedBoxPct }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSStackedBoxPct }),
		format:  func(v float64) string { return fmt.Sprintf("%.0f%%", v) },
	}
	ryoe := metric{
		key: UsageTileKeyRYOE, label: "RYOE/Att", termSlug: "ryoe",
		extract: ngs(func(w db.NFLversePlayerWeek) *float64 { return w.NGSRYOEPerAtt }),
		present: ngsPresent(func(w db.NFLversePlayerWeek) *float64 { return w.NGSRYOEPerAtt }),
		format:  func(v float64) string { return fmt.Sprintf("%+.2f", v) },
	}
	explosiveRuns := metric{
		key: UsageTileKeyExplosiveRuns, label: "20+ Yd Runs", termSlug: "explosive-plays",
		extract: intExtract(func(w db.NFLversePlayerWeek) int { return w.Rush20 }),
		present: nonzeroPresent(func(w db.NFLversePlayerWeek) int { return w.Rush20 }),
		format:  func(v float64) string { return fmt.Sprintf("%.1f", v) },
	}
	defSnapPct := metric{
		key: UsageTileKeyDefSnapPct, label: "Def Snap %", termSlug: "def-snap-share",
		extract: floatExtract(func(w db.NFLversePlayerWeek) float64 { return w.DefensePct }),
		present: positivePresent(func(w db.NFLversePlayerWeek) float64 { return w.DefensePct }),
		format:  func(v float64) string { return fmt.Sprintf("%.0f%%", v*100) },
	}

	marketID := strings.ToUpper(strings.TrimSpace(activeMarket))
	var metrics []metric
	switch marketID {
	case market.PassYds, market.PassAtt, market.PassComp, market.PassTDs,
		market.PassInt, market.PassRushYds:
		metrics = []metric{timeToThrow, tightWindow, adot}
		if marketID == market.PassInt {
			metrics = append(metrics, expInts)
		}
	case market.RecYds, market.Receptions, market.Targets, market.LongestRec, market.RecTDs:
		metrics = []metric{separation, airYards}
		if marketID == market.LongestRec {
			metrics = append(metrics, explosivePlays)
		}
		metrics = append(metrics, yac, yacPlus)
	case market.RushYds, market.RushAtt, market.LongestRush, market.RushTDs, market.RushRecYds:
		metrics = []metric{stackedBox, ryoe}
		if marketID == market.LongestRush {
			metrics = append(metrics, explosiveRuns)
		}
	case market.Sacks, market.SoloTackles, market.TacklesAssists:
		metrics = []metric{defSnapPct}
	default:
		return nil
	}

	tiles := make([]UsageTile, 0, len(metrics))
	for _, m := range metrics {
		present := 0
		for _, w := range windowWeeks {
			if m.present(w) {
				present++
			}
		}
		if present < 2 {
			continue
		}
		var (
			sum   float64
			count int
		)
		for _, w := range windowWeeks {
			v, ok := m.extract(w)
			if !ok {
				continue
			}
			sum += v
			count++
		}
		if count == 0 {
			continue
		}
		tiles = append(tiles, UsageTile{
			Key:      m.key,
			Label:    m.label,
			Value:    m.format(sum / float64(count)),
			TermSlug: m.termSlug,
		})
	}
	return tiles
}

func usageWindowWeeks(weeks []db.NFLversePlayerWeek, window string) []db.NFLversePlayerWeek {
	sorted := append([]db.NFLversePlayerWeek(nil), weeks...)
	slices.SortStableFunc(sorted, func(a, b db.NFLversePlayerWeek) int {
		if c := cmp.Compare(a.Season, b.Season); c != 0 {
			return c
		}
		if c := cmp.Compare(a.SeasonType, b.SeasonType); c != 0 {
			return c
		}
		return cmp.Compare(a.WeekNum, b.WeekNum)
	})
	count := len(sorted)
	switch NormalizeWindow(window) {
	case WindowL10:
		count = min(10, count)
	case WindowSeason:
	default:
		count = min(5, count)
	}
	return sorted[len(sorted)-count:]
}
