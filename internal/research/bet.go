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

// BetRequest selects one cached bet selection, optional exact line, and viewer
// home book for LoadBet.
type BetRequest struct {
	Selection db.SelectionKey
	WantLine  *float64
	HomeBook  string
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

// TeamBetContext is the cached game context for a game-market bet.
type TeamBetContext struct {
	GameID      string
	Matchup     string
	Venue       string
	Weather     string
	Indoor      bool
	Kickoff     time.Time
	BetTeam     string
	MarketLabel string
	MarketValue string
	Teams       []TeamEPAContext
	Injuries    []TeamInjuries
}

// TeamEPAContext holds one team's offensive and defensive EPA ranks.
type TeamEPAContext struct {
	Team       string
	Logo       string
	HasEPA     bool
	OffPass    string
	OffRush    string
	DefPass    string
	DefRush    string
	DefOverall string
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

	odds, err := s.store.OddsForGame(ctx, game.ID)
	if err != nil {
		s.logger.Error().Err(err).Str("game_id", game.ID).Msg("load odds for bet research")
		return out
	}
	roster, _ := s.store.RosterForTeams(ctx, []string{game.HomeTeam, game.AwayTeam})
	var rows []board.Row
	var bet *board.Row
	if req.WantLine != nil {
		allRows := board.BuildDualBookWithAlts([]db.Game{game}, odds, roster, req.HomeBook, nil, now)
		rows = make([]board.Row, 0, len(allRows))
		for i := range allRows {
			if !allRows[i].IsAlt {
				rows = append(rows, allRows[i])
			}
			if bet == nil &&
				db.SameSelection(req.Selection, betRowSelection(allRows[i])) &&
				db.SameLine(allRows[i].Line, req.WantLine) {
				bet = &allRows[i]
			}
		}
	} else {
		rows = board.BuildDualBook([]db.Game{game}, odds, roster, req.HomeBook, nil, now)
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
	out.Pricing = BuildPricing(pricingOdds, *bet, game, req.HomeBook)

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
				HomeBook:  req.HomeBook,
			}); err == nil {
				out.Player = player
			}
		}
	} else {
		if gameReport, err := s.LoadGame(ctx, game.ID); err == nil {
			out.TeamContext = buildTeamBetContext(game, gameReport, *bet, analyzedGame)
		}
	}

	out.Story = BuildLineStory(game, *bet, out.Player, out.TeamContext, analyzedGame, stats[bet.PlayerID])
	out.PropBar = BuildPropBar(*bet, out.Player)
	return out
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
	view.Teams = []TeamEPAContext{
		teamEPAContext(game.AwayTeam, db.StringValue(game.AwayLogo), analyzed),
		teamEPAContext(game.HomeTeam, db.StringValue(game.HomeLogo), analyzed),
	}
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
		return "Moneyline", strings.TrimSpace(row.Team + " " + formatOdds(row.Odds))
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
