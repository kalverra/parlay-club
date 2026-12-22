package refresh

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/export"
)

// syncUnplacedLegLines persists pre-kickoff book line moves into SQLite for
// non-graded slips where no member has marked placed yet. A move is persisted
// only when DraftKings and FanDuel agree on the new line or only one book
// quotes the market; split-book disagreements and post-placement slips are left
// untouched.
func (s *Service) syncUnplacedLegLines(ctx context.Context, weekID int64) error {
	games, err := s.store.GamesForWeek(ctx, weekID)
	if err != nil {
		return fmt.Errorf("games for week %d: %w", weekID, err)
	}
	if len(games) == 0 {
		return nil
	}
	gamesByID := make(map[string]db.Game, len(games))
	for _, g := range games {
		gamesByID[g.ID] = g
	}

	slipIDs, err := s.store.SlipIDsForWeek(ctx, weekID)
	if err != nil {
		return fmt.Errorf("slip ids for week %d: %w", weekID, err)
	}
	if len(slipIDs) == 0 {
		return nil
	}

	weekOdds, err := s.store.OddsForWeek(ctx, weekID)
	if err != nil {
		return fmt.Errorf("odds for week %d: %w", weekID, err)
	}
	if len(weekOdds) == 0 {
		return nil
	}
	oddsByGame := make(map[string][]db.Odds)
	for _, row := range weekOdds {
		oddsByGame[row.GameID] = append(oddsByGame[row.GameID], row)
	}

	now := s.now()
	for _, slipID := range slipIDs {
		if err := s.syncSlipLegLines(ctx, slipID, gamesByID, oddsByGame, now); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) syncSlipLegLines(
	ctx context.Context,
	slipID int64,
	gamesByID map[string]db.Game,
	oddsByGame map[string][]db.Odds,
	now time.Time,
) error {
	slip, err := s.store.SlipByID(ctx, slipID)
	if err != nil {
		return fmt.Errorf("load slip %d: %w", slipID, err)
	}
	if slip.Status == db.SlipGraded {
		return nil
	}

	members, err := s.store.SlipMembers(ctx, slipID)
	if err != nil {
		return fmt.Errorf("load slip %d members: %w", slipID, err)
	}
	placedByUser, skipSlip := placedUsersForSlip(slip, members)
	if skipSlip {
		return nil
	}

	legs, err := s.store.LegsForSlip(ctx, slipID)
	if err != nil {
		return fmt.Errorf("load slip %d legs: %w", slipID, err)
	}

	exportLegs, slipOdds := collectSyncableLegs(slip, legs, placedByUser, gamesByID, oddsByGame, now)
	if len(exportLegs) == 0 || len(slipOdds) == 0 {
		return nil
	}

	// export.Plan requires SlipLocked; pass a locked copy so open unplaced slips
	// also follow the canonical book-matching rules.
	planSlip := slip
	planSlip.Status = db.SlipLocked

	dkPlan := export.Plan(planSlip, exportLegs, slipOdds, export.DraftKings, now)
	fdPlan := export.Plan(planSlip, exportLegs, slipOdds, export.FanDuel, now)

	matchedByLeg := make(map[int64][]export.LegLink, len(exportLegs))
	for _, link := range dkPlan.Linked {
		if link.Line != nil {
			matchedByLeg[link.Leg.ID] = append(matchedByLeg[link.Leg.ID], link)
		}
	}
	for _, link := range fdPlan.Linked {
		if link.Line != nil {
			matchedByLeg[link.Leg.ID] = append(matchedByLeg[link.Leg.ID], link)
		}
	}

	for _, el := range exportLegs {
		leg := el.Leg
		matched := matchedByLeg[leg.ID]
		if len(matched) == 0 {
			continue
		}
		liveLine := *matched[0].Line
		if !allSameLine(matched, liveLine) {
			continue
		}
		if db.SameLine(&liveLine, leg.Line) {
			continue
		}

		orig := leg.OriginalLine
		if orig == nil {
			orig = leg.Line
		}
		if db.SameLine(&liveLine, orig) {
			orig = nil
		}

		newSelection := replaceSelectionLine(leg.Selection, leg.MarketType, *leg.Line, liveLine)
		if err := s.store.SyncLegLine(ctx, leg.ID, liveLine, newSelection, matched[0].Price, orig); err != nil {
			return fmt.Errorf("sync leg %d line: %w", leg.ID, err)
		}
	}
	return nil
}

func placedUsersForSlip(slip db.Slip, members []db.SlipMember) (map[int64]bool, bool) {
	placedByUser := make(map[int64]bool, len(members))
	for _, m := range members {
		if m.PlacedAt == nil {
			continue
		}
		if !slip.Mode.IsVersus() {
			return nil, true
		}
		placedByUser[m.User.ID] = true
	}
	return placedByUser, false
}

func collectSyncableLegs(
	slip db.Slip,
	legs []db.Leg,
	placedByUser map[int64]bool,
	gamesByID map[string]db.Game,
	oddsByGame map[string][]db.Odds,
	now time.Time,
) ([]export.Leg, []db.Odds) {
	var (
		exportLegs []export.Leg
		slipOdds   []db.Odds
		seenGames  = make(map[string]bool)
	)
	for _, leg := range legs {
		if slip.Mode.IsVersus() && placedByUser[leg.UserID] {
			continue
		}
		if leg.GameID == nil || leg.MarketType == "OTHER" || leg.Line == nil || leg.IsAlt {
			continue
		}
		game, ok := gamesByID[*leg.GameID]
		if !ok || game.Status != db.GameScheduled || !now.Before(game.Kickoff) {
			continue
		}
		exportLegs = append(exportLegs, export.Leg{
			Leg:     leg,
			Kickoff: &game.Kickoff,
		})
		if !seenGames[game.ID] {
			seenGames[game.ID] = true
			slipOdds = append(slipOdds, oddsByGame[game.ID]...)
		}
	}
	return exportLegs, slipOdds
}

func allSameLine(links []export.LegLink, target float64) bool {
	for _, link := range links[1:] {
		if !db.SameLine(link.Line, &target) {
			return false
		}
	}
	return true
}

// replaceSelectionLine swaps the standalone formatted oldLine token in
// selection with the formatted newLine token, preserving player names, team
// codes, and unrelated numbers.
func replaceSelectionLine(selection, marketType string, oldLine, newLine float64) string {
	oldToken := formatLineToken(marketType, oldLine)
	newToken := formatLineToken(marketType, newLine)
	if oldToken == "" || oldToken == newToken {
		return selection
	}

	for idx := len(selection); idx > 0; {
		pos := strings.LastIndex(selection[:idx], oldToken)
		if pos < 0 {
			break
		}
		end := pos + len(oldToken)
		if isTokenBoundaryBefore(selection, pos) && isTokenBoundaryAfter(selection, end) {
			return selection[:pos] + newToken + selection[end:]
		}
		idx = pos
	}
	return selection
}

func formatLineToken(marketType string, line float64) string {
	formatted := strconv.FormatFloat(line, 'f', -1, 64)
	if marketType == "SPREAD" && line > 0 {
		return "+" + formatted
	}
	return formatted
}

func isTokenBoundaryBefore(s string, pos int) bool {
	if pos == 0 {
		return true
	}
	r, _ := utf8.DecodeLastRuneInString(s[:pos])
	return unicode.IsSpace(r)
}

func isTokenBoundaryAfter(s string, end int) bool {
	if end == len(s) {
		return true
	}
	r, _ := utf8.DecodeRuneInString(s[end:])
	return unicode.IsSpace(r)
}
