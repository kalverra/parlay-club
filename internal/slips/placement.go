package slips

import (
	"context"
	"fmt"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
)

// placementBooks returns the book keys to try when capturing a placement
// snapshot. A member's home book wins; with no home book, FanDuel and
// DraftKings keep the snapshot tied to a real market quote.
func placementBooks(homeBook string) []string {
	if book := db.NormalizeBook(homeBook); book != "" {
		return []string{book}
	}
	return []string{"fanduel", "draftkings"}
}

// capturePlacementSnapshots records the quote each target leg would carry for
// userID at placedAt. Co-Op captures every leg on the slip; Versus captures
// only userID's own legs, so opponent picks never enter the snapshot.
func capturePlacementSnapshots(
	ctx context.Context,
	tx *db.Store,
	slip db.Slip,
	userID int64,
	placedAt time.Time,
) error {
	legs, err := tx.LegsForSlip(ctx, slip.ID)
	if err != nil {
		return err
	}
	if slip.Mode.IsVersus() {
		legs = legsForUser(legs, userID)
	}
	if len(legs) == 0 {
		return nil
	}

	user, err := tx.UserByID(ctx, userID)
	if err != nil {
		return err
	}
	homeBook := ""
	if user.HomeBook != nil {
		homeBook = *user.HomeBook
	}
	books := placementBooks(homeBook)

	oddsRows, err := placementOddsForLegs(ctx, tx, legs)
	if err != nil {
		return err
	}
	oddsByGame := make(map[string][]db.Odds)
	for _, row := range oddsRows {
		oddsByGame[row.GameID] = append(oddsByGame[row.GameID], row)
	}
	resolver := analyzer.NewFairProbResolver(oddsRows)

	snapshots := make([]db.LegPlacementSnapshot, 0, len(legs))
	for _, leg := range legs {
		quoteLeg, book := placementQuote(leg, oddsByGame[db.StringValue(leg.GameID)], books)
		snapshots = append(snapshots, db.LegPlacementSnapshot{
			LegID:    leg.ID,
			Book:     book,
			Line:     quoteLeg.Line,
			Price:    quoteLeg.Odds,
			HitPct:   placementHitPct(quoteLeg, resolver),
			PlacedAt: placedAt,
		})
	}
	return tx.UpsertLegPlacementSnapshots(ctx, slip.ID, userID, snapshots)
}

func placementOddsForLegs(ctx context.Context, tx *db.Store, legs []db.Leg) ([]db.Odds, error) {
	seen := make(map[string]struct{}, len(legs))
	gameIDs := make([]string, 0, len(legs))
	for _, leg := range legs {
		id := db.StringValue(leg.GameID)
		if id == "" {
			continue
		}
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		gameIDs = append(gameIDs, id)
	}
	if len(gameIDs) == 0 {
		return nil, nil
	}
	return tx.OddsForGames(ctx, gameIDs)
}

// placementQuote resolves the live quote for leg, trying books in order and
// falling back to the leg's stored line and price when no quote exists.
func placementQuote(leg db.Leg, odds []db.Odds, books []string) (db.Leg, string) {
	for _, book := range books {
		row, ok := db.MatchBookOdds(leg, odds, book)
		if !ok || row.Price == 0 {
			continue
		}
		quote := leg
		quote.Line = row.Line
		quote.Odds = row.Price
		return quote, db.NormalizeBook(row.Book)
	}
	return leg, ""
}

func placementHitPct(leg db.Leg, resolver *analyzer.FairProbResolver) *int {
	chance := resolver.HitChance(leg)
	if !(chance.Prob > 0 && chance.Prob < 1) {
		chance = analyzer.HitChanceFromPrice(leg.Odds)
	}
	pct, ok := probToPct(chance.Prob)
	if !ok {
		return nil
	}
	return &pct
}

func loadViewerPlacementSnapshots(
	ctx context.Context,
	s ViewStore,
	slipID, viewerID int64,
) (map[int64]db.LegPlacementSnapshot, error) {
	if viewerID <= 0 {
		return nil, nil
	}
	snapshots, err := s.LegPlacementSnapshotsForSlipUser(ctx, slipID, viewerID)
	if err != nil {
		return nil, fmt.Errorf("load placement snapshots for slip %d: %w", slipID, err)
	}
	return snapshots, nil
}
