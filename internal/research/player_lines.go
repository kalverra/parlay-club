package research

import (
	"context"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/slips"
)

// PlayerLinesRequest describes a standalone or slip-scoped player lines load.
type PlayerLinesRequest struct {
	WeekID      int64
	PlayerID    string
	HomeBook    string
	Slip        *db.Slip // nil for standalone /players/{id}
	ViewerID    int64    // signed-in viewer when Slip != nil
	Mine        []db.Leg // viewer's legs when Slip != nil
	AllSlipLegs []db.Leg // every slip leg; the load drops picks ViewerID may not see yet
	ScoreRows   bool     // true on standalone or open slip
}

// PlayerLinesReport holds a built player lines model plus the loaded week games
// and dual-book rows so slip pick views can build their dock without re-querying.
type PlayerLinesReport struct {
	NotFound bool
	Model    board.PlayerLinesView
	AllGames []db.Game
	Rows     []board.Row
}

// PlayerGameProbe reports whether a player resolves to a game and whether that
// game has already kicked off.
type PlayerGameProbe struct {
	NotFound    bool
	Game        db.Game
	GameStarted bool
}

// LoadPlayerLines loads cached week games, odds, roster, and board signals for
// one canonical player and builds their dual-book lines model.
func (s *Service) LoadPlayerLines(ctx context.Context, req PlayerLinesRequest) (PlayerLinesReport, error) {
	allGames, err := s.store.GamesForWeek(ctx, req.WeekID)
	if err != nil {
		return PlayerLinesReport{}, err
	}
	games := allGames
	if req.Slip != nil {
		games = slips.FilterGamesForSlip(allGames, *req.Slip)
	}
	roster, err := s.store.RosterForTeams(ctx, uniqueTeams(games))
	if err != nil {
		return PlayerLinesReport{}, err
	}

	now := s.currentTime()
	loaded, err := s.boardLoader().LoadWeek(ctx, board.WeekRequest{
		WeekID:      req.WeekID,
		AllGames:    allGames,
		Games:       games,
		Roster:      roster,
		HomeBook:    req.HomeBook,
		Mine:        req.Mine,
		Now:         now,
		IncludeAlts: true,
		WithSignals: req.ScoreRows,
	})
	if err != nil {
		return PlayerLinesReport{}, err
	}
	rows := loaded.Rows
	// Combo warnings name the legs they clash with, so an unrevealed Versus slip
	// must only compare against the viewer's own picks.
	warningLegs := req.AllSlipLegs
	if req.Slip != nil {
		warningLegs = slips.VisibleLegsForViewer(*req.Slip, req.AllSlipLegs, games, req.ViewerID, now)
	}
	signals := s.boardSignalsForPlayer(ctx, req.WeekID, req.PlayerID, roster, warningLegs, now)

	model := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: req.PlayerID,
		Games:    games,
		Rows:     rows,
		Roster:   roster,
		Signals:  signals,
		Now:      now,
	})
	if model.NotFound {
		return PlayerLinesReport{NotFound: true}, nil
	}
	return PlayerLinesReport{
		Model:    model,
		AllGames: allGames,
		Rows:     rows,
	}, nil
}

// ProbePlayerGame resolves a player's game within a week (optionally filtered to
// a slip's game window) without loading odds or board signals.
func (s *Service) ProbePlayerGame(
	ctx context.Context,
	weekID int64,
	slip *db.Slip,
	playerID string,
) (PlayerGameProbe, error) {
	allGames, err := s.store.GamesForWeek(ctx, weekID)
	if err != nil {
		return PlayerGameProbe{}, err
	}
	games := allGames
	if slip != nil {
		games = slips.FilterGamesForSlip(allGames, *slip)
	}
	roster, err := s.store.RosterForTeams(ctx, uniqueTeams(games))
	if err != nil {
		return PlayerGameProbe{}, err
	}
	probe := board.BuildPlayerLines(board.PlayerLinesInput{
		PlayerID: playerID,
		Games:    games,
		Roster:   roster,
		Now:      s.currentTime(),
	})
	return PlayerGameProbe{
		NotFound:    probe.NotFound,
		Game:        probe.Game,
		GameStarted: probe.GameStarted,
	}, nil
}

func (s *Service) boardSignalsForPlayer(
	ctx context.Context,
	weekID int64,
	playerID string,
	roster []db.RosterPlayer,
	legs []db.Leg,
	now time.Time,
) board.BoardSignals {
	positionByID := make(map[string]string, len(roster))
	for _, player := range roster {
		if player.Position != "" {
			positionByID[player.AthleteID] = db.NormalizePosition(player.Position)
		}
	}
	slipLegs := make([]analyzer.Leg, 0, len(legs))
	for _, leg := range legs {
		aLeg := analyzer.LegFromDB(leg, "")
		if aLeg.Position == "" && aLeg.PlayerID != "" {
			aLeg.Position = positionByID[aLeg.PlayerID]
		}
		slipLegs = append(slipLegs, aLeg)
	}
	teamEPA, playerUsage := analyzer.LoadGameSignals(ctx, s.store, now, weekID, []string{playerID})
	signals := board.BoardSignals{
		TeamEPA:  teamEPA,
		SlipLegs: slipLegs,
	}
	if len(playerUsage) > 0 {
		signals.PlayerUsage = playerUsage
	}
	return signals
}
