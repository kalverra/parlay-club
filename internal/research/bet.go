package research

import (
	"context"
	"errors"
	"fmt"
	"math"
	"slices"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/market"
)

// BetRequest selects one cached bet selection, optional exact line, chart
// window, and viewer home book for LoadBet.
type BetRequest struct {
	Selection           db.SelectionKey
	WantLine            *float64
	Window              string
	HomeBook            string
	IncludeFormChart    bool
	IncludeStyleMatchup bool
}

// BetReport holds the cached game, matched dual-book row, analyzer report,
// multi-book pricing, deterministic story, prop bar, and player or team context
// for one bet selection.
type BetReport struct {
	Missing        bool
	MissingMessage string
	Game           db.Game
	Rows           []board.Row
	Bet            board.Row
	AnalyzedGame   analyzer.Game
	HasGame        bool
	Stats          map[string]analyzer.PlayerStats
	Report         analyzer.LegReport
	Pricing        BetPricing
	Story          BetStory
	PropBar        *PropBar
	Player         *PlayerReport
	TeamContext    *TeamBetContext
}

// TeamContextOptions selects the optional team research blocks a caller wants
// to load for one game.
type TeamContextOptions struct {
	IncludeFormChart    bool
	IncludeStyleMatchup bool
}

// TeamBetContext is the cached game context for a game-market bet.
type TeamBetContext struct {
	GameID       string
	Matchup      string
	Venue        string
	Weather      string
	Indoor       bool
	Kickoff      time.Time
	BetTeam      string
	MarketLabel  string
	MarketValue  string
	MarketOdds   int
	Teams        []TeamEPAContext
	EPAMatchups  []EPAMatchupRow
	StyleMatchup *TeamStyleMatchup
	FormChart    *TeamFormChart
	Injuries     []TeamInjuries
}

// TeamEPAContext holds one team's offensive and defensive EPA ranks.
type TeamEPAContext struct {
	Team           string
	Logo           string
	HasEPA         bool
	OffPass        string
	OffRush        string
	DefPass        string
	DefRush        string
	DefOverall     string
	OffPassRank    int
	OffRushRank    int
	DefPassRank    int
	DefRushRank    int
	DefOverallRank int
}

// LoadBet loads the cached game, dual-book row, analyzer signals, pricing,
// player or team context, deterministic story, and prop bar for one selection
// without triggering paid sportsbook syncs.
func (s *Service) LoadBet(ctx context.Context, req BetRequest) BetReport {
	out := BetReport{
		Missing:        true,
		MissingMessage: "We couldn't match that bet to this week's cached lines.",
	}
	if s == nil || s.store == nil || req.Selection.GameID == "" || req.Selection.MarketType == "" {
		return out
	}

	game, err := s.store.GameByID(ctx, req.Selection.GameID)
	if errors.Is(err, db.ErrGameNotFound) {
		return out
	}
	if err != nil {
		s.logger.Error().Err(err).Str("game_id", req.Selection.GameID).Msg("load game for bet research")
		out.MissingMessage = "We couldn't load that game's cached odds."
		return out
	}
	now := s.currentTime()
	if !now.Before(game.Kickoff) {
		out.MissingMessage = "That game has kicked off, so its cached lines are closed."
		return out
	}

	loaded, err := s.boardLoader().LoadGame(ctx, board.GameRequest{
		Game:        &game,
		HomeBook:    req.HomeBook,
		Now:         now,
		IncludeAlts: req.WantLine != nil,
	})
	if err != nil {
		s.logger.Error().Err(err).Str("game_id", game.ID).Msg("load odds for bet research")
		return out
	}
	odds := loaded.Odds
	var rows []board.Row
	var bet *board.Row
	if req.WantLine != nil {
		rows = make([]board.Row, 0, len(loaded.Rows))
		for i := range loaded.Rows {
			if !loaded.Rows[i].IsAlt {
				rows = append(rows, loaded.Rows[i])
			}
			if bet == nil &&
				db.SameSelection(req.Selection, betRowSelection(loaded.Rows[i])) &&
				db.SameLine(loaded.Rows[i].Line, req.WantLine) {
				bet = &loaded.Rows[i]
			}
		}
	} else {
		rows = loaded.Rows
		for i := range rows {
			if db.SameSelection(req.Selection, betRowSelection(rows[i])) {
				bet = &rows[i]
				break
			}
		}
	}
	if bet == nil {
		return out
	}

	games, stats := analyzer.LoadBoardSignals(
		ctx, s.store, now, game.WeekID, []db.Game{game}, rowPlayerIDs([]board.Row{*bet}),
	)
	analyzedGame, hasGame := games[game.ID]
	report := analyzer.GradeLeg(board.RowToAnalyzerLeg(*bet), analyzedGame, hasGame)

	pricingOdds := make([]db.Odds, 0, len(odds))
	for _, o := range odds {
		if req.WantLine != nil {
			if db.SameLine(o.Line, bet.Line) {
				pricingOdds = append(pricingOdds, o)
			}
		} else if !o.IsAlt {
			pricingOdds = append(pricingOdds, o)
		}
	}

	out.Missing = false
	out.MissingMessage = ""
	out.Game = game
	out.Rows = rows
	out.Bet = *bet
	out.AnalyzedGame = analyzedGame
	out.HasGame = hasGame
	out.Stats = stats
	out.Report = report
	out.Pricing = BuildPricing(pricingOdds, *bet, req.HomeBook, report.Hit, report.EV.Valid)

	if db.IsPlayerMarket(bet.Market) {
		playerID := bet.PlayerID
		if playerID == "" {
			playerID = req.Selection.PlayerID
		}
		if playerID != "" {
			if player, err := s.LoadPlayer(ctx, PlayerRequest{
				AthleteID: playerID,
				Market:    bet.Market,
				Line:      cloneFloatPtr(bet.Line),
				Window:    req.Window,
				HomeBook:  req.HomeBook,
			}); err == nil {
				out.Player = player
			}
		}
	} else {
		if gameReport, err := s.LoadGame(ctx, game.ID); err == nil {
			out.TeamContext = buildTeamBetContext(game, gameReport, *bet, analyzedGame)
			if req.IncludeStyleMatchup {
				out.TeamContext.StyleMatchup = loadTeamStyleMatchup(game, analyzedGame)
			}
			if req.IncludeFormChart {
				out.TeamContext.FormChart = s.loadTeamFormChart(ctx, game, *bet)
			}
		}
	}

	out.Story = BuildLineStory(game, *bet, out.Player, out.TeamContext, analyzedGame, stats[bet.PlayerID])
	out.PropBar = BuildPropBar(*bet, out.Player)
	return out
}

// LoadTeamContext builds cached game EPA, weather, and injury context for a
// team/game-market leg without requiring pre-kickoff odds rows.
func (s *Service) LoadTeamContext(
	ctx context.Context,
	gameID, marketType, team, side string,
	line *float64,
	odds int,
	opts TeamContextOptions,
) (*TeamBetContext, error) {
	if s == nil || s.store == nil || gameID == "" {
		return nil, db.ErrGameNotFound
	}
	game, err := s.store.GameByID(ctx, gameID)
	if err != nil {
		return nil, err
	}
	games, _ := analyzer.LoadBoardSignals(ctx, s.store, s.now(), game.WeekID, []db.Game{game}, nil)
	analyzedGame := games[game.ID]
	gameReport, _ := s.LoadGame(ctx, game.ID)
	row := board.Row{
		GameID: game.ID,
		Market: marketType,
		Team:   team,
		Side:   side,
		Line:   cloneFloatPtr(line),
		Odds:   odds,
	}
	view := buildTeamBetContext(game, gameReport, row, analyzedGame)
	if opts.IncludeStyleMatchup {
		view.StyleMatchup = loadTeamStyleMatchup(game, analyzedGame)
	}
	if opts.IncludeFormChart {
		view.FormChart = s.loadTeamFormChart(ctx, game, row)
	}
	return view, nil
}

func betRowSelection(row board.Row) db.SelectionKey {
	return db.SelectionKey{
		GameID:     row.GameID,
		MarketType: row.Market,
		Team:       row.Team,
		PlayerName: row.PlayerName,
		PlayerID:   row.PlayerID,
		Side:       row.Side,
	}
}

func rowPlayerIDs(rows []board.Row) []string {
	ids := make([]string, 0, len(rows))
	for _, row := range rows {
		if row.PlayerID == "" || slices.Contains(ids, row.PlayerID) {
			continue
		}
		ids = append(ids, row.PlayerID)
	}
	return ids
}

func buildTeamBetContext(
	game db.Game,
	gameReport *GameReport,
	row board.Row,
	analyzed analyzer.Game,
) *TeamBetContext {
	view := &TeamBetContext{
		GameID:  game.ID,
		Matchup: gameTitle(game),
		Venue:   db.StringValue(game.VenueName),
		Weather: betWeatherText(game),
		Indoor:  game.Indoor,
		Kickoff: game.Kickoff,
		BetTeam: row.Team,
	}
	if gameReport != nil {
		view.Injuries = gameReport.Injuries
	}
	view.MarketLabel, view.MarketValue = betMarketLine(row)
	if row.Market == market.ML {
		view.MarketOdds = row.Odds
	}
	view.Teams = []TeamEPAContext{
		teamEPAContext(game.AwayTeam, db.StringValue(game.AwayLogo), analyzed),
		teamEPAContext(game.HomeTeam, db.StringValue(game.HomeLogo), analyzed),
	}
	view.EPAMatchups = buildEPAMatchups(view.Teams)
	return view
}

func teamEPAContext(team, logo string, analyzed analyzer.Game) TeamEPAContext {
	ctx := TeamEPAContext{Team: team, Logo: logo}
	profile := analyzed.TeamEPA(team)
	if profile == nil {
		return ctx
	}
	ctx.HasEPA = true
	ctx.OffPass = betRank(profile.OffPassEPARank)
	ctx.OffRush = betRank(profile.OffRushEPARank)
	ctx.DefPass = betRank(profile.DefPassEPAAllowedRank)
	ctx.DefRush = betRank(profile.DefRushEPAAllowedRank)
	ctx.DefOverall = betRank(profile.DefOverallEPARank)
	ctx.OffPassRank = profile.OffPassEPARank
	ctx.OffRushRank = profile.OffRushEPARank
	ctx.DefPassRank = profile.DefPassEPAAllowedRank
	ctx.DefRushRank = profile.DefRushEPAAllowedRank
	ctx.DefOverallRank = profile.DefOverallEPARank
	return ctx
}

func betRank(rank int) string {
	if rank <= 0 {
		return "—"
	}
	return fmt.Sprintf("#%d", rank)
}

func betMarketLine(row board.Row) (string, string) {
	var line string
	if row.Line != nil {
		line = formatNumber(*row.Line)
	}
	switch row.Market {
	case market.Spread:
		return "Spread", strings.TrimSpace(row.Team + " " + signedLineText(row.Line))
	case market.ML:
		return "Moneyline", strings.TrimSpace(row.Team)
	case market.Total:
		return "Total", strings.TrimSpace(betSideLabel(row.Side) + " " + line)
	case market.TeamTotal:
		return "Team total", strings.TrimSpace(row.Team + " " + betSideLabel(row.Side) + " " + line)
	default:
		if label := db.MarketLabel(row.Market); label != "" {
			return label, line
		}
		return row.Market, line
	}
}

func signedLineText(line *float64) string {
	if line == nil {
		return ""
	}
	if *line > 0 {
		return "+" + formatNumber(*line)
	}
	return formatNumber(*line)
}

func betSideLabel(side string) string {
	switch side {
	case "OVER":
		return "Over"
	case "UNDER":
		return "Under"
	case "YES":
		return "Yes"
	case "TEAM":
		return ""
	default:
		return side
	}
}

func betWeatherText(game db.Game) string {
	if game.Indoor {
		return "Indoor"
	}
	var parts []string
	if game.TempF != nil {
		parts = append(parts, fmt.Sprintf("%.0f°F", *game.TempF))
	}
	if game.WindMPH != nil {
		parts = append(parts, fmt.Sprintf("%.0f mph wind", *game.WindMPH))
	}
	if game.WindGustMPH != nil {
		parts = append(parts, fmt.Sprintf("%.0f mph gusts", *game.WindGustMPH))
	}
	if game.PrecipIN != nil && *game.PrecipIN > 0 {
		parts = append(parts, fmt.Sprintf("%.2f in rain", *game.PrecipIN))
	}
	return strings.Join(parts, " · ")
}

func formatNumber(val float64) string {
	if val == math.Trunc(val) {
		return fmt.Sprintf("%.0f", val)
	}
	return fmt.Sprintf("%.1f", val)
}
