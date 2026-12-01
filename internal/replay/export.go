package replay

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// ExportedLine is one per-book pre-kickoff odds row emitted in JSONL format by
// ExportMarketLines for offline real-line training and calibration.
type ExportedLine struct {
	Season        int              `json:"season"`
	Week          int              `json:"week"`
	WeekType      string           `json:"week_type"`
	GameID        string           `json:"game_id"`
	Kickoff       time.Time        `json:"kickoff"`
	FetchedAt     time.Time        `json:"fetched_at"`
	Market        string           `json:"market"`
	ESPNID        string           `json:"espn_id,omitempty"`
	PlayerName    string           `json:"player_name,omitempty"`
	Team          string           `json:"team,omitempty"`
	Side          string           `json:"side"`
	Line          *float64         `json:"line,omitempty"`
	Book          string           `json:"book"`
	Price         int              `json:"price"`
	OppositePrice *int             `json:"opposite_price,omitempty"`
	FairRef       analyzer.FairRef `json:"fair_ref"`
	Result        string           `json:"result"`
	Push          bool             `json:"push"`
	ArchiveKey    string           `json:"archive_key"`
	ArchiveHash   string           `json:"archive_hash"`
}

// ExportLinesSummary reports joined and dropped row counts from ExportMarketLines.
type ExportLinesSummary struct {
	Joined      int            `json:"joined"`
	Dropped     int            `json:"dropped"`
	DropReasons map[string]int `json:"drop_reasons,omitempty"`
	Weeks       int            `json:"weeks"`
	Games       int            `json:"games"`
}

func (s *ExportLinesSummary) recordDrop(reason string) {
	s.Dropped++
	if s.DropReasons == nil {
		s.DropReasons = make(map[string]int)
	}
	s.DropReasons[reason]++
}

// ExportMarketLines replays archived pre-kickoff odds in market mode and emits
// one JSONL row per (selection, book, line) with opposite price at the same
// line, FairRef, graded result, pre-kickoff fetched_at, and archive provenance.
func ExportMarketLines(
	ctx context.Context,
	store *db.Store,
	filter ReplayFilter,
	w io.Writer,
) (ExportLinesSummary, error) {
	if filter.Mode != "" && filter.Mode != ModeMarket {
		return ExportLinesSummary{}, fmt.Errorf("export lines requires market mode, got %q", filter.Mode)
	}

	allWeeks, err := store.Weeks(ctx)
	if err != nil {
		return ExportLinesSummary{}, fmt.Errorf("load weeks: %w", err)
	}
	weeks := filterWeeks(allWeeks, filter)

	bw := bufio.NewWriter(w)
	enc := json.NewEncoder(bw)
	enc.SetEscapeHTML(false)

	var summary ExportLinesSummary
	for _, week := range weeks {
		weekGames, err := store.GamesForWeek(ctx, week.ID)
		if err != nil {
			return summary, fmt.Errorf("load week %d games: %w", week.ID, err)
		}
		if !hasFinalGame(weekGames) {
			continue
		}

		weekJoinedBefore := summary.Joined
		if err := exportMarketWeek(ctx, store, week, weekGames, enc, &summary); err != nil {
			return summary, err
		}
		if summary.Joined > weekJoinedBefore {
			summary.Weeks++
		}
	}

	if err := bw.Flush(); err != nil {
		return summary, fmt.Errorf("flush exported lines: %w", err)
	}
	return summary, nil
}

func hasFinalGame(games []db.Game) bool {
	for _, g := range games {
		if g.Status == db.GameFinal {
			return true
		}
	}
	return false
}

func exportMarketWeek(
	ctx context.Context,
	store *db.Store,
	week db.Week,
	weekGames []db.Game,
	enc *json.Encoder,
	summary *ExportLinesSummary,
) error {
	_, gameIDs := indexWeekGames(weekGames)
	nflverseData := loadPriorNFLverse(ctx, store, week, nil)
	nfeloByGame, err := store.NfeloForGames(ctx, gameIDs)
	if err != nil {
		nfeloByGame = nil
	}

	matchGames := buildMatchGames(weekGames)
	linesCache := make(map[string]decodedLinesSnapshot)
	marketGrader := NewMarketGrader(ctx, store, week)
	weekType := weekTypeLabel(week.SeasonType)

	for _, g := range weekGames {
		if g.Status != db.GameFinal || g.Kickoff.IsZero() {
			continue
		}
		injuries, _, rosterPlayers, _ := loadArchivedGameInjuries(ctx, store, g)
		archivedRows, hasArchived := loadPreKickoffGameOddsWithProvenance(
			ctx, store, g, matchGames, rosterPlayers, nflverseData.playersByTeam, linesCache,
		)
		if !hasArchived || len(archivedRows) == 0 {
			continue
		}

		converted := buildBasePreKickoffGame(g, nfeloByGame, nflverseData)
		if len(injuries) > 0 {
			converted.Injuries = injuries
		}
		preKickoffOdds := make([]db.Odds, len(archivedRows))
		for i, ar := range archivedRows {
			preKickoffOdds[i] = ar.odds
		}
		attachPreKickoffOddsSignals(&converted, g, preKickoffOdds)

		oppIdx := buildOppositePriceIndex(archivedRows)
		gameEmitted := false

		for _, ar := range archivedRows {
			row, dropReason := buildExportedLine(ctx, store, marketGrader, week, weekType, g, converted, ar, oppIdx)
			if dropReason != "" {
				summary.recordDrop(dropReason)
				continue
			}
			if err := enc.Encode(row); err != nil {
				return fmt.Errorf("encode exported line: %w", err)
			}
			summary.Joined++
			gameEmitted = true
		}
		if gameEmitted {
			summary.Games++
		}
	}
	return nil
}

func buildExportedLine(
	ctx context.Context,
	store *db.Store,
	marketGrader *MarketGrader,
	week db.Week,
	weekType string,
	game db.Game,
	analyzerGame analyzer.Game,
	ar archivedOddsRow,
	oppIdx oppositePriceIndex,
) (ExportedLine, string) {
	market := strings.ToUpper(strings.TrimSpace(ar.odds.MarketType))
	if !isSupportedMarket(market) {
		return ExportedLine{}, "unsupported_market"
	}
	if ar.odds.Price == 0 || parlay.AmericanToDecimal(ar.odds.Price) <= 1 {
		return ExportedLine{}, "invalid_odds"
	}
	if marketRequiresLine(market) && ar.odds.Line == nil {
		return ExportedLine{}, "missing_line"
	}
	if !ar.fetchedAt.Before(game.Kickoff) {
		return ExportedLine{}, "post_kickoff"
	}

	espnID := strings.TrimSpace(ar.playerID)
	if db.IsPlayerMarket(market) && espnID == "" {
		return ExportedLine{}, "missing_player_id"
	}

	side := strings.ToUpper(strings.TrimSpace(ar.odds.Side))
	team := strings.ToUpper(strings.TrimSpace(ar.odds.Team))
	leg := analyzer.Leg{
		GameID:     game.ID,
		Market:     market,
		Team:       team,
		PlayerID:   espnID,
		PlayerName: ar.odds.PlayerName,
		Side:       side,
		Line:       ar.odds.Line,
		Odds:       ar.odds.Price,
	}

	resStr, isPush, ok := gradeExportedResult(marketGrader.GradeLeg(ctx, store, game, leg))
	if !ok {
		return ExportedLine{}, "ungraded"
	}

	fairRef := analyzer.ResolveFairRef(leg, analyzerGame)
	oppPrice := oppIdx.find(ar.odds)

	return ExportedLine{
		Season:        week.Season,
		Week:          week.WeekNum,
		WeekType:      weekType,
		GameID:        game.ID,
		Kickoff:       game.Kickoff.UTC(),
		FetchedAt:     ar.fetchedAt.UTC(),
		Market:        market,
		ESPNID:        espnID,
		PlayerName:    ar.odds.PlayerName,
		Team:          team,
		Side:          side,
		Line:          ar.odds.Line,
		Book:          strings.ToLower(strings.TrimSpace(ar.odds.Book)),
		Price:         ar.odds.Price,
		OppositePrice: oppPrice,
		FairRef:       fairRef,
		Result:        resStr,
		Push:          isPush,
		ArchiveKey:    ar.archiveKey,
		ArchiveHash:   ar.archiveHash,
	}, ""
}

func gradeExportedResult(res parlay.Result) (result string, push, ok bool) {
	switch res {
	case parlay.Won:
		return "hit", false, true
	case parlay.Lost:
		return "miss", false, true
	case parlay.Push:
		return "push", true, true
	default:
		return "", false, false
	}
}

type oppOUKey struct {
	book       string
	market     string
	team       string
	playerNorm string
	lineScaled int64
	side       string
}

type oppTeamEntry struct {
	team       string
	hasLine    bool
	lineScaled int64
	price      int
}

type oppBookMarketKey struct {
	book   string
	market string
}

type oppositePriceIndex struct {
	ou       map[oppOUKey]int
	teamSide map[oppBookMarketKey][]oppTeamEntry
}

func scaleLine(line float64) int64 {
	return int64(math.Round(line * 1e6))
}

func buildOppositePriceIndex(rows []archivedOddsRow) oppositePriceIndex {
	idx := oppositePriceIndex{
		ou:       make(map[oppOUKey]int),
		teamSide: make(map[oppBookMarketKey][]oppTeamEntry),
	}
	for _, ar := range rows {
		o := ar.odds
		if o.Price == 0 || parlay.AmericanToDecimal(o.Price) <= 1 {
			continue
		}
		book := strings.ToLower(strings.TrimSpace(o.Book))
		market := strings.ToUpper(strings.TrimSpace(o.MarketType))
		side := strings.ToUpper(strings.TrimSpace(o.Side))
		team := strings.ToUpper(strings.TrimSpace(o.Team))

		switch {
		case (side == "OVER" || side == "UNDER") && o.Line != nil:
			k := oppOUKey{
				book:       book,
				market:     market,
				team:       team,
				playerNorm: db.NormalizePlayerName(o.PlayerName),
				lineScaled: scaleLine(*o.Line),
				side:       side,
			}
			if _, exists := idx.ou[k]; !exists {
				idx.ou[k] = o.Price
			}
		case market == "ML" && o.Line == nil && team != "":
			bm := oppBookMarketKey{book: book, market: market}
			idx.teamSide[bm] = append(idx.teamSide[bm], oppTeamEntry{
				team:  team,
				price: o.Price,
			})
		case market == "SPREAD" && o.Line != nil && team != "":
			bm := oppBookMarketKey{book: book, market: market}
			idx.teamSide[bm] = append(idx.teamSide[bm], oppTeamEntry{
				team:       team,
				hasLine:    true,
				lineScaled: scaleLine(*o.Line),
				price:      o.Price,
			})
		}
	}
	return idx
}

func (idx oppositePriceIndex) find(o db.Odds) *int {
	book := strings.ToLower(strings.TrimSpace(o.Book))
	market := strings.ToUpper(strings.TrimSpace(o.MarketType))
	side := strings.ToUpper(strings.TrimSpace(o.Side))
	team := strings.ToUpper(strings.TrimSpace(o.Team))

	switch {
	case (side == "OVER" || side == "UNDER") && o.Line != nil:
		oppSide := "UNDER"
		if side == "UNDER" {
			oppSide = "OVER"
		}
		k := oppOUKey{
			book:       book,
			market:     market,
			team:       team,
			playerNorm: db.NormalizePlayerName(o.PlayerName),
			lineScaled: scaleLine(*o.Line),
			side:       oppSide,
		}
		if p, ok := idx.ou[k]; ok {
			return &p
		}
	case market == "ML" && o.Line == nil && team != "":
		bm := oppBookMarketKey{book: book, market: market}
		for _, entry := range idx.teamSide[bm] {
			if entry.team != team && !entry.hasLine {
				p := entry.price
				return &p
			}
		}
	case market == "SPREAD" && o.Line != nil && team != "":
		bm := oppBookMarketKey{book: book, market: market}
		wantLine := scaleLine(-*o.Line)
		for _, entry := range idx.teamSide[bm] {
			if entry.team != team && entry.hasLine && entry.lineScaled == wantLine {
				p := entry.price
				return &p
			}
		}
	}
	return nil
}
