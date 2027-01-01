package web

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/export"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

type exportBookSpec struct {
	key       string
	label     string
	logoAsset string
}

// exportBooks are the books the export card offers, in the default order it
// draws them. The API keys come from internal/export.
var exportBooks = []exportBookSpec{
	{export.DraftKings, "DraftKings", "logo-draftkings.png"},
	{export.FanDuel, "FanDuel", "logo-fanduel.png"},
}

// exportBooksForHomeBook orders the export card's sportsbooks with the viewer's
// homeBook first when set.
func exportBooksForHomeBook(homeBook string) []exportBookSpec {
	if db.NormalizeBook(homeBook) == export.FanDuel {
		return []exportBookSpec{
			{export.FanDuel, "FanDuel", "logo-fanduel.png"},
			{export.DraftKings, "DraftKings", "logo-draftkings.png"},
		}
	}
	return exportBooks
}

// ExportMemberPlacedView is one member's placed pill in the export card.
type ExportMemberPlacedView struct {
	Name   string
	Placed bool
}

// ExportView is the export card on a locked slip. Locked is false on an open
// slip, where the card draws only its empty refresh wrapper.
type ExportView struct {
	SlipID             int64
	Locked             bool
	Inline             bool
	AllBooksCombined   bool
	CanPlace           bool
	ViewerPlaced       bool
	ViewerHasWager     bool
	ViewerWagerSummary string
	PlacedCount        int
	MemberCount        int
	PlacedMembers      []ExportMemberPlacedView
	Protection         ProtectionAdviceView
	Books              []ExportBookView
	LegDrifts          map[int64]LegDriftView
	MovedLegCount      int
	LinesAtISO         string
	LinesAtLabel       string
	CopyText           string
}

// LegDriftView is an export plan's directional line-drift summary. Leg rows
// render the shared LineMovementView instead; ExportView keeps this map for
// MovedLegCount's quiet "N lines moved since lock" note.
type LegDriftView struct {
	Direction string // "up" or "down"
	Arrow     string // "↑" or "↓"
	Label     string // e.g. "↓ 42.5", "↑ 70.5", "DK ↑ 73.5", or "FD ↓ 41.5"
	Title     string // e.g. "Moved down from 42.5" or "DraftKings moved up to 73.5"
}

// ExportBookView is one sportsbook's part of the card: one combined link when
// the book has a verified format, otherwise one tap per linked leg, plus every
// leg the person has to add by hand.
type ExportBookView struct {
	Label     string
	LogoAsset string
	OpenURL   string
	Linked    []ExportLinkView
	Manual    []ExportManualView
}

// ExportLinkView is one linked leg's tap.
type ExportLinkView struct {
	Selection   string
	URL         string
	Price       string
	PriceChance PriceChanceView
	LineMoved   bool
	DriftNote   string
}

// ExportManualView is one manual leg and the friendly note that says why.
type ExportManualView struct {
	Selection string
	Note      string
}

// export returns the export card partial for SSE refreshes.
func (h *slipHandlers) export(w http.ResponseWriter, r *http.Request) {
	slip, _, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	view, err := h.exportView(r.Context(), slip)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartialCtx(r.Context(), w, "slip-export", view)
}

// exportView loads the slip's legs, their kickoffs, and the odds rows for each
// game, then plans both books from what is stored. It never fetches odds and
// never writes.
func (h *slipHandlers) exportView(ctx context.Context, slip db.Slip) (ExportView, error) {
	view := ExportView{SlipID: slip.ID, Locked: slip.Status == db.SlipLocked}
	if !slip.Mode.IsVersus() && !view.Locked {
		return view, nil
	}

	dbStart := time.Now()
	viewer, hasViewer := h.user(ctx)
	var viewerID int64
	if hasViewer {
		viewerID = viewer.ID
	}
	now := h.deps.now()
	loaded, err := slips.LoadView(ctx, h.deps.Store, slip, viewerID, now)
	if err != nil {
		return ExportView{}, err
	}
	members := slipMemberRows(loaded.Members)
	games := loaded.WeekGames
	legs, locked := scopeExportLegs(loaded.Picks)
	view.Locked = locked
	if !view.Locked {
		AddDBTiming(ctx, time.Since(dbStart))
		return view, nil
	}

	kickoffs := make(map[string]time.Time, len(games))
	for _, game := range games {
		kickoffs[game.ID] = game.Kickoff
	}

	wantGame := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if leg.GameID != nil {
			wantGame[*leg.GameID] = true
		}
	}
	oddsByGame, err := h.weekOddsByGame(ctx, slip.WeekID, wantGame)
	if err != nil {
		return ExportView{}, err
	}
	AddDBTiming(ctx, time.Since(dbStart))
	oddsRows, newest := collectExportOdds(legs, oddsByGame)

	names := make(map[int64]string, len(members))
	for _, member := range members {
		names[member.User.ID] = member.User.Name
	}

	exportLegs := make([]export.Leg, 0, len(legs))
	for _, leg := range legs {
		item := export.Leg{Leg: leg}
		if leg.GameID != nil {
			if kickoff, found := kickoffs[*leg.GameID]; found {
				item.Kickoff = &kickoff
			}
		}
		exportLegs = append(exportLegs, item)
	}

	homeBook := ""
	if hasViewer && viewer.HomeBook != nil {
		homeBook = *viewer.HomeBook
	}
	if hasViewer {
		wagerStart := time.Now()
		hasWager, summary, err := h.viewerWagerSummary(ctx, slip.ID, viewer.ID)
		if err != nil {
			return ExportView{}, err
		}
		AddDBTiming(ctx, time.Since(wagerStart))
		view.ViewerHasWager = hasWager
		view.ViewerWagerSummary = summary
	}

	view.MemberCount = len(members)
	view.PlacedMembers = make([]ExportMemberPlacedView, 0, len(members))
	for _, member := range members {
		placed := member.PlacedAt != nil
		if placed {
			view.PlacedCount++
		}
		if hasViewer && member.User.ID == viewer.ID {
			view.CanPlace = true
			view.ViewerPlaced = placed
		}
		view.PlacedMembers = append(view.PlacedMembers, ExportMemberPlacedView{
			Name:   member.User.Name,
			Placed: placed,
		})
	}

	view.Inline = !loaded.LiveMode

	resolver := analyzer.NewFairProbResolver(oddsRows)
	plans := make([]export.BookPlan, 0, len(exportBooks))
	for _, book := range exportBooksForHomeBook(homeBook) {
		plan := export.Plan(slip, exportLegs, oddsRows, book.key, now)
		plans = append(plans, plan)
		view.Books = append(view.Books, exportBookView(plan, book, resolver))
	}
	view.LegDrifts = mergeExportDrifts(plans)
	view.MovedLegCount = countMovedLegs(legs, view.LegDrifts)
	allCombined := len(view.Books) > 0
	for _, book := range view.Books {
		if book.OpenURL == "" {
			allCombined = false
			break
		}
	}
	view.AllBooksCombined = allCombined

	view.Protection = protectionAdviceView(
		parlay.EvaluateProtection(protectionLegs(legs), parlay.DefaultProtectionFeePct),
	)
	view.CopyText = exportCopyText(legs, names)
	view.LinesAtISO, view.LinesAtLabel = linksNote(newest)
	return view, nil
}

// exportBookView shapes one book's plan and turns each manual reason into a
// short note in the app's voice.
func exportBookView(
	plan export.BookPlan,
	spec exportBookSpec,
	resolver *analyzer.FairProbResolver,
) ExportBookView {
	book := ExportBookView{
		Label:     spec.label,
		LogoAsset: spec.logoAsset,
		OpenURL:   plan.Combined,
	}
	book.Linked = exportLinkViews(plan.Linked, resolver)
	for _, manual := range plan.Manual {
		book.Manual = append(book.Manual, ExportManualView{
			Selection: manual.Leg.Selection,
			Note:      manualNote(manual, spec.label),
		})
	}
	return book
}

func exportLinkViews(
	links []export.LegLink,
	resolver *analyzer.FairProbResolver,
) []ExportLinkView {
	if len(links) == 0 {
		return nil
	}
	out := make([]ExportLinkView, 0, len(links))
	for _, link := range links {
		leg := link.Leg.Leg
		leg.Odds = link.Price
		leg.Line = link.Line
		priceChance := newPriceChanceView(link.Price, resolver.HitChance(leg))
		priceChance.Class = "shrink-0"
		priceChance.PriceClass = "ui-odds"
		priceChance.ChanceClass = "text-xs text-surface-ink-muted"
		out = append(out, ExportLinkView{
			Selection:   link.Leg.Selection,
			URL:         link.URL,
			Price:       formatOdds(link.Price),
			PriceChance: priceChance,
			LineMoved:   link.LineMoved,
			DriftNote:   driftNote(link),
		})
	}
	return out
}

// driftNote formats a concise line-drift callout when a linked leg's live
// sportsbook line differs from the line stored on the slip.
func driftNote(link export.LegLink) string {
	if !link.LineMoved {
		return ""
	}
	bookLine := formatExportLine(link.Leg.MarketType, link.Line)
	slipLine := formatExportLine(link.Leg.MarketType, link.Leg.Line)
	if bookLine != "" && slipLine != "" {
		return fmt.Sprintf("Book at %s · slip %s", bookLine, slipLine)
	}
	if bookLine != "" {
		return "Book at " + bookLine
	}
	return "Line moved"
}

type bookLineDrift struct {
	bookOrder  int
	shortLabel string
	fullLabel  string
	direction  string
	arrow      string
	line       float64
	lineText   string
}

// mergeExportDrifts aggregates live book line moves per leg across planned
// sportsbooks for split-book or post-placement directional indicators.
func mergeExportDrifts(plans []export.BookPlan) map[int64]LegDriftView {
	byLeg := make(map[int64][]bookLineDrift)
	addEntry := func(bookKey string, leg db.Leg, liveLine *float64) {
		if liveLine == nil || leg.Line == nil || db.SameLine(liveLine, leg.Line) {
			return
		}
		lineText := formatExportLine(leg.MarketType, liveLine)
		if lineText == "" {
			return
		}
		dir := "down"
		arrow := "↓"
		if *liveLine > *leg.Line {
			dir = "up"
			arrow = "↑"
		}
		order, shortLabel, fullLabel := driftBookMeta(bookKey)
		byLeg[leg.ID] = append(byLeg[leg.ID], bookLineDrift{
			bookOrder:  order,
			shortLabel: shortLabel,
			fullLabel:  fullLabel,
			direction:  dir,
			arrow:      arrow,
			line:       *liveLine,
			lineText:   lineText,
		})
	}

	for _, plan := range plans {
		for _, link := range plan.Linked {
			if link.LineMoved {
				addEntry(plan.Book, link.Leg.Leg, link.Line)
			}
		}
		for _, manual := range plan.Manual {
			if manual.Reason == export.ReasonLineMoved {
				addEntry(plan.Book, manual.Leg.Leg, manual.Line)
			}
		}
	}

	if len(byLeg) == 0 {
		return nil
	}

	out := make(map[int64]LegDriftView, len(byLeg))
	for legID, entries := range byLeg {
		if len(entries) > 1 && entries[0].bookOrder > entries[1].bookOrder {
			entries[0], entries[1] = entries[1], entries[0]
		}
		if len(entries) == 1 {
			e := entries[0]
			out[legID] = LegDriftView{
				Direction: e.direction,
				Arrow:     e.arrow,
				Label:     fmt.Sprintf("%s %s %s", e.shortLabel, e.arrow, e.lineText),
				Title:     fmt.Sprintf("%s moved %s to %s", e.fullLabel, e.direction, e.lineText),
			}
			continue
		}
		first, second := entries[0], entries[1]
		if db.SameLine(&first.line, &second.line) {
			out[legID] = LegDriftView{
				Direction: first.direction,
				Arrow:     first.arrow,
				Label: fmt.Sprintf(
					"%s & %s %s %s",
					first.shortLabel,
					second.shortLabel,
					first.arrow,
					first.lineText,
				),
				Title: fmt.Sprintf(
					"%s & %s moved %s to %s",
					first.fullLabel,
					second.fullLabel,
					first.direction,
					first.lineText,
				),
			}
			continue
		}
		labels := make([]string, 0, len(entries))
		titles := make([]string, 0, len(entries))
		for _, e := range entries {
			labels = append(labels, fmt.Sprintf("%s %s %s", e.shortLabel, e.arrow, e.lineText))
			titles = append(titles, fmt.Sprintf("%s moved %s to %s", e.fullLabel, e.direction, e.lineText))
		}
		out[legID] = LegDriftView{
			Direction: first.direction,
			Arrow:     first.arrow,
			Label:     strings.Join(labels, " · "),
			Title:     strings.Join(titles, "; "),
		}
	}
	return out
}

func driftBookMeta(bookKey string) (int, string, string) {
	switch bookKey {
	case export.FanDuel:
		return 0, "FD", "FanDuel"
	case export.DraftKings:
		return 1, "DK", "DraftKings"
	default:
		return 2, bookKey, bookKey
	}
}

func countMovedLegs(legs []db.Leg, liveDrifts map[int64]LegDriftView) int {
	if len(legs) == 0 && len(liveDrifts) == 0 {
		return 0
	}
	moved := make(map[int64]struct{}, len(liveDrifts))
	for _, leg := range legs {
		if leg.OriginalLine != nil && leg.Line != nil && !db.SameLine(leg.Line, leg.OriginalLine) {
			moved[leg.ID] = struct{}{}
		}
	}
	for legID := range liveDrifts {
		moved[legID] = struct{}{}
	}
	return len(moved)
}

// formatExportLine formats an optional market line for display, keeping signs on
// spreads while omitting them on totals and props.
func formatExportLine(marketType string, line *float64) string {
	if line == nil {
		return ""
	}
	if marketType == "SPREAD" {
		return signedLine(*line)
	}
	return formatFloat(*line)
}

// manualNote says why a leg needs a hand, in plain words. It never blocks the
// person and never blames them.
func manualNote(manual export.ManualLeg, book string) string {
	switch manual.Reason {
	case export.ReasonNoLink:
		return fmt.Sprintf(
			"Heads up: this pick didn't come with a %s link, so add it by hand.",
			book,
		)
	case export.ReasonLineMoved:
		if line := formatExportLine(manual.Leg.MarketType, manual.Line); line != "" {
			return fmt.Sprintf(
				"Heads up: %s moved this line to %s, so add it by hand at your line.",
				book,
				line,
			)
		}
		return fmt.Sprintf(
			"Heads up: %s moved this line, so add it by hand at your line.",
			book,
		)
	case export.ReasonGameStarted:
		return "Heads up: this game already started, so add it by hand."
	case export.ReasonNoLine:
		if manual.PropsSynced {
			return fmt.Sprintf(
				"Heads up: %s isn't offering this prop right now, so add it by hand if it appears on their board.",
				book,
			)
		}
		return fmt.Sprintf(
			"Heads up: %s has no line for this pick yet, so add it by hand.",
			book,
		)
	default:
		return "Heads up: add this pick by hand."
	}
}

// exportCopyText writes the whole slip as plain text: one line per leg with the
// member, the selection, and the price at lock.
func exportCopyText(legs []db.Leg, names map[int64]string) string {
	lines := make([]string, 0, len(legs))
	for _, leg := range legs {
		name := strings.TrimSpace(names[leg.UserID])
		if name == "" {
			name = "Someone"
		}
		lines = append(lines, fmt.Sprintf("%s: %s (%s)", name, leg.Selection, formatOdds(leg.Odds)))
	}
	return strings.Join(lines, "\n")
}

// linksNote is the "prices may have moved" note the export card shows. It reads
// the newest fetch time among the slip games' odds rows, the same clock the
// Games tab uses.
func linksNote(newest time.Time) (string, string) {
	if newest.IsZero() {
		return "", ""
	}
	newest = newest.UTC()
	return newest.Format(time.RFC3339), newest.Format("3:04 PM") + " UTC"
}

func scopeExportLegs(picks slips.Picks) ([]db.Leg, bool) {
	slip := picks.Slip
	if !slip.Mode.IsVersus() {
		return picks.Visible, slip.Status == db.SlipLocked
	}
	viewerLegs := picks.Mine
	if !picks.Revealed {
		return viewerLegs, slips.IsVersusEntryValid(slip, viewerLegs)
	}
	return viewerLegs, slip.Status != db.SlipOpen && slips.IsVersusEntryValid(slip, viewerLegs)
}

func collectExportOdds(legs []db.Leg, oddsByGame map[string][]db.Odds) ([]db.Odds, time.Time) {
	oddsRows := make([]db.Odds, 0)
	var newest time.Time
	seenGames := make(map[string]bool)
	for _, leg := range legs {
		if leg.GameID == nil || seenGames[*leg.GameID] {
			continue
		}
		seenGames[*leg.GameID] = true
		rows := oddsByGame[*leg.GameID]
		oddsRows = append(oddsRows, rows...)
		for _, row := range rows {
			if row.FetchedAt.After(newest) {
				newest = row.FetchedAt
			}
		}
	}
	return oddsRows, newest
}
