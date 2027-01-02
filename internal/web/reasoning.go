package web

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// LegReasoningView is the compact estimate, tags, risk, and take shown under a
// leg row, plus whether its owner can open the reasoning sheet.
type LegReasoningView struct {
	Show          bool
	HasContent    bool
	CanEdit       bool
	FromTray      bool
	LegID         int64
	EstimateText  string
	EstimatePct   int
	DeltaText     string
	DeltaNegative bool
	ShowVibes     bool
	ReasonTags    []string
	RiskLabel     string
	Take          string
	CompactSignal string
}

// ReasoningChipView is one confidence chip in the reasoning sheet.
type ReasoningChipView struct {
	Tier       string
	Label      string
	ShortLabel string
	SubLabel   string
	Percent    int
	HasPercent bool
	Selected   bool
	IsCustom   bool
}

// ReasoningOptionView is one checkbox or radio chip in the reasoning sheet.
type ReasoningOptionView struct {
	Code    string
	Label   string
	Checked bool
}

// LegReasoningSheetView is everything the compact reasoning sheet draws.
type LegReasoningSheetView struct {
	LegID            int64
	Selection        string
	Action           string
	FromTray         bool
	HasContent       bool
	HasAnchor        bool
	AnchorPct        int
	AnchorImplied    bool
	AnchorText       string
	SelectedTier     string
	Chips            []ReasoningChipView
	ShowCustom       bool
	CustomPct        int
	ReasonOpts       []ReasoningOptionView
	SelectedTagCount int
	RiskOpts         []ReasoningOptionView
	Take             string
	TakeLen          int
	MaxTags          int
	MaxTake          int
	BelowVegas       bool
	Warning          string
	CanDrop          bool
	DropURL          string
	DropTarget       string
	IncludeState     bool
	NextLegURL       string
	NextLegSelection string
	TicketProb       float64
	LegProb          float64
}

func clampReasoningPct(pct int) int {
	if pct < 1 {
		return 1
	}
	if pct > 99 {
		return 99
	}
	return pct
}

func canEditSlipPitch(viewerIsMember bool, status db.SlipStatus) bool {
	return viewerIsMember && status != db.SlipGraded
}

func belowVegasWarning(est, vegas int) string {
	return fmt.Sprintf(
		"Heads up: you give this %d%%. Vegas says %d%%. You're betting against yourself.",
		est,
		vegas,
	)
}

func reasoningTagLabels(csv string) []string {
	if strings.TrimSpace(csv) == "" {
		return nil
	}
	var labels []string
	for raw := range strings.SplitSeq(csv, ",") {
		if label := slips.ReasonTagLabel(strings.TrimSpace(raw)); label != "" {
			labels = append(labels, label)
		}
	}
	return labels
}

func reasoningTagSet(csv string) map[string]bool {
	set := make(map[string]bool)
	for raw := range strings.SplitSeq(csv, ",") {
		if code := strings.TrimSpace(raw); code != "" {
			set[code] = true
		}
	}
	return set
}

func legReasoningHasContent(leg db.Leg) bool {
	return leg.ConvictionTier != "" ||
		leg.EstHitPct != nil ||
		leg.VegasHitPct != nil ||
		strings.TrimSpace(leg.ReasonTags) != "" ||
		leg.RiskTag != "" ||
		strings.TrimSpace(leg.Take) != ""
}

// buildLegReasoningView maps one stored leg's reasoning into the compact slip
// or tray row summary.
func buildLegReasoningView(
	leg db.Leg,
	viewerID int64,
	ownerFirstName string,
	canEdit, fromTray bool,
) LegReasoningView {
	hasContent := legReasoningHasContent(leg)
	view := LegReasoningView{
		Show:       hasContent || canEdit,
		HasContent: hasContent,
		CanEdit:    canEdit,
		FromTray:   fromTray,
		LegID:      leg.ID,
		ReasonTags: reasoningTagLabels(leg.ReasonTags),
		RiskLabel:  slips.RiskTagLabel(leg.RiskTag),
		Take:       leg.Take,
	}
	if leg.EstHitPct != nil {
		owner := "You"
		if viewerID <= 0 || viewerID != leg.UserID {
			owner = ownerFirstName
			if owner == "" {
				owner = "Player"
			}
		}
		view.EstimatePct = *leg.EstHitPct
		view.EstimateText = fmt.Sprintf("%s: %d%%", owner, *leg.EstHitPct)
		if leg.VegasHitPct != nil {
			delta := *leg.EstHitPct - *leg.VegasHitPct
			switch {
			case delta >= 3:
				view.DeltaText = fmt.Sprintf("+%d pts vs Vegas", delta)
			case delta <= -3:
				view.DeltaText = fmt.Sprintf("%d pts vs Vegas", delta)
				view.DeltaNegative = true
			}
		}
	} else if leg.ConvictionTier == slips.ConvictionVibes {
		view.ShowVibes = true
	}
	view.CompactSignal = buildCompactReasoningSignal(view, leg)
	return view
}

func buildCompactReasoningSignal(view LegReasoningView, leg db.Leg) string {
	var parts []string
	if leg.EstHitPct != nil {
		if leg.VegasHitPct != nil {
			delta := *leg.EstHitPct - *leg.VegasHitPct
			switch {
			case delta >= 3:
				parts = append(parts, fmt.Sprintf("%d%% (+%d)", *leg.EstHitPct, delta))
			case delta <= -3:
				parts = append(parts, fmt.Sprintf("%d%% (%d)", *leg.EstHitPct, delta))
			default:
				parts = append(parts, fmt.Sprintf("%d%%", *leg.EstHitPct))
			}
		} else {
			parts = append(parts, fmt.Sprintf("%d%%", *leg.EstHitPct))
		}
	} else if view.ShowVibes {
		parts = append(parts, "Vibes")
	}
	if len(view.ReasonTags) > 0 {
		parts = append(parts, view.ReasonTags[0])
	} else if view.RiskLabel != "" && len(parts) == 0 {
		parts = append(parts, "Risk: "+view.RiskLabel)
	}
	return strings.Join(parts, " · ")
}

func legPreKickoff(leg db.Leg, games map[string]db.Game, now time.Time) bool {
	gid := db.StringValue(leg.GameID)
	if gid == "" {
		return true
	}
	game, ok := games[gid]
	if !ok {
		return false
	}
	return now.Before(game.Kickoff)
}

// playerEstimateProduct multiplies every counting step's chance, using a saved
// estimate for legs owned by ownerID (all legs when ownerID <= 0) and the
// step's market chance for every other leg, including teammates' legs. Counts
// cover only owned counting legs.
type playerEstimateProductResult struct {
	Prob   float64
	Rated  int
	Vibes  int
	Total  int
	Usable bool
}

func playerEstimateProduct(
	legs []db.Leg,
	steps []analyzer.ChanceStep,
	ownerID int64,
) playerEstimateProductResult {
	var result playerEstimateProductResult
	byID := make(map[int64]db.Leg, len(legs))
	owned := make(map[int64]db.Leg, len(legs))
	for _, leg := range legs {
		byID[leg.ID] = leg
		if !leg.Result.Counts() {
			continue
		}
		if ownerID > 0 && leg.UserID != ownerID {
			continue
		}
		owned[leg.ID] = leg
		result.Total++
		if leg.ConvictionTier == slips.ConvictionVibes {
			result.Vibes++
		}
		if leg.EstHitPct != nil {
			result.Rated++
		}
	}
	if result.Rated == 0 || len(steps) == 0 {
		return result
	}
	player := 1.0
	ratedInSteps := 0
	for _, step := range steps {
		if leg, ok := byID[step.LegID]; ok && !leg.Result.Counts() {
			continue
		}
		prob := step.LegProb
		if leg, ok := owned[step.LegID]; ok && leg.EstHitPct != nil {
			if *leg.EstHitPct < 1 || *leg.EstHitPct > 99 {
				return result
			}
			prob = float64(*leg.EstHitPct) / 100
			ratedInSteps++
		}
		if !(prob > 0 && prob < 1) {
			return result
		}
		player *= prob
	}
	if ratedInSteps != result.Rated || !(player > 0 && player < 1) {
		return result
	}
	result.Prob = player
	result.Usable = true
	return result
}

// applyPlayerEstimateComparison adds the one-line player-estimate summary to
// the existing Hit chance by legs card when at least one counting leg owned by
// ownerID carries a saved estimate.
func applyPlayerEstimateComparison(
	view *SlipCompoundingView,
	breakdown analyzer.ChanceBreakdown,
	legs []db.Leg,
	ownerID int64,
) {
	if view == nil || !view.Show || len(breakdown.Steps) == 0 || len(legs) == 0 {
		return
	}
	product := playerEstimateProduct(legs, breakdown.Steps, ownerID)
	if !product.Usable {
		return
	}
	view.PlayerCompare = true
	view.PlayerCombinedProb = product.Prob
	view.PlayerCompareLine = fmt.Sprintf(
		"Your estimates: %s vs. Vegas %s",
		parlay.FormatChance(product.Prob),
		parlay.FormatChance(breakdown.FairCombinedProb),
	)
}

// convictionInputFromLegs summarizes the counting legs owned by ownerID for
// the bankroll suggestion hook. Teammates' legs still contribute market chance
// to PlayerCombinedProb but never bend the viewer's estimate or vibes trim.
func convictionInputFromLegs(
	legs []db.Leg,
	steps []analyzer.ChanceStep,
	ownerID int64,
) bankroll.ConvictionInput {
	product := playerEstimateProduct(legs, steps, ownerID)
	return bankroll.ConvictionInput{
		RatedCount:         product.Rated,
		VibesCount:         product.Vibes,
		TotalCount:         product.Total,
		PlayerCombinedProb: product.Prob,
	}
}

// legReasoningForm serves the owner's compact reasoning sheet.
func (h *slipHandlers) legReasoningForm(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if leg.UserID != user.ID {
		http.NotFound(w, r)
		return
	}
	slip, err := h.deps.Store.SlipByID(r.Context(), leg.SlipID)
	if err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.buildLegReasoningSheet(
		r.Context(),
		slip,
		leg,
		user.ID,
		r.URL.Query().Get("from") == "tray",
	)
	if err != nil {
		h.serverError(w, err)
		return
	}
	h.renderPartial(w, "leg-reasoning", view)
}

// setLegReasoning replaces one owner's reasoning and refreshes the slip and
// pick tray through their existing update triggers.
func (h *slipHandlers) setLegReasoning(w http.ResponseWriter, r *http.Request) {
	leg, user, ok := h.loadLeg(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if leg.UserID != user.ID {
		http.NotFound(w, r)
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	input, err := reasoningInputFromForm(r.PostForm)
	if err != nil {
		h.respondError(w, err)
		return
	}
	if _, err := h.deps.Slips.SetLegReasoning(r.Context(), user.ID, leg.ID, input); err != nil {
		h.respondError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated, tray-updated")
	w.WriteHeader(http.StatusOK)
}

// setSlipPitch replaces a slip's optional one-line pitch and refreshes the slip panel.
func (h *slipHandlers) setSlipPitch(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}
	if _, err := h.deps.Slips.SetSlipPitch(r.Context(), user.ID, slip.ID, r.PostForm.Get("pitch")); err != nil {
		h.respondError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", "slip-updated")
	w.WriteHeader(http.StatusOK)
}

func reasoningInputFromForm(form url.Values) (slips.ReasoningInput, error) {
	if strings.EqualFold(strings.TrimSpace(form.Get("action")), "clear") {
		return slips.ReasoningInput{}, nil
	}
	var est *int
	if raw := strings.TrimSpace(form.Get("est_hit_pct")); raw != "" {
		value, err := strconv.Atoi(raw)
		if err != nil {
			return slips.ReasoningInput{}, slips.ErrEstimateInvalid
		}
		est = &value
	}
	return slips.ReasoningInput{
		ConvictionTier: strings.TrimSpace(form.Get("conviction_tier")),
		EstHitPct:      est,
		ReasonTags:     form["reason_tags"],
		RiskTag:        strings.TrimSpace(form.Get("risk_tag")),
		Take:           form.Get("take"),
	}, nil
}

func (h *slipHandlers) resolveLegVegasPct(ctx context.Context, leg db.Leg) (int, bool, bool, error) {
	if h.deps.Store == nil {
		return 0, false, false, nil
	}
	var odds []db.Odds
	if gid := db.StringValue(leg.GameID); gid != "" {
		rows, err := h.deps.Store.OddsForGames(ctx, []string{gid})
		if err != nil {
			return 0, false, false, err
		}
		odds = rows
	}
	resolver := analyzer.NewFairProbResolver(odds)
	pct, ok := slips.ResolvePickHitPct(leg, resolver)
	if !ok {
		return 0, false, false, nil
	}
	return pct, true, !resolver.HitChance(leg).NoVig, nil
}

func (h *slipHandlers) buildLegReasoningSheet(
	ctx context.Context,
	slip db.Slip,
	leg db.Leg,
	viewerID int64,
	fromTray bool,
) (LegReasoningSheetView, error) {
	now := h.deps.now()
	anchor, hasAnchor, anchorImplied, err := h.resolveLegVegasPct(ctx, leg)
	if err != nil {
		return LegReasoningSheetView{}, err
	}

	preKickoff := true
	if gid := db.StringValue(leg.GameID); gid != "" {
		kickoff, err := h.deps.Store.GameKickoff(ctx, gid)
		switch {
		case errors.Is(err, db.ErrGameNotFound):
			preKickoff = false
		case err != nil:
			return LegReasoningSheetView{}, err
		default:
			preKickoff = now.Before(kickoff)
		}
	}

	canDrop := false
	if leg.UserID == viewerID && preKickoff {
		switch slip.Status {
		case db.SlipDraft:
			canDrop = true
		case db.SlipOpen:
			canDrop = true
			if slip.Mode.IsVersus() {
				games, err := h.deps.Store.GamesForWeek(ctx, slip.WeekID)
				if err != nil {
					return LegReasoningSheetView{}, err
				}
				if slips.IsVersusRevealed(slip, games, now) {
					canDrop = false
				}
			}
		}
	}

	selectedTier := leg.ConvictionTier
	if selectedTier == slips.ConvictionUnset || selectedTier == slips.ConvictionSame {
		selectedTier = slips.ConvictionVibes
	}
	if !hasAnchor && selectedTier != slips.ConvictionVibes {
		selectedTier = slips.ConvictionVibes
	}

	chips := make([]ReasoningChipView, 0, 5)
	if hasAnchor {
		lessPct := clampReasoningPct(anchor - 5)
		slightPct := clampReasoningPct(anchor + 5)
		strongPct := clampReasoningPct(anchor + 10)
		chips = append(chips,
			ReasoningChipView{
				Tier:       slips.ConvictionLess,
				Label:      fmt.Sprintf("Less -5%% (%d%%)", lessPct),
				ShortLabel: "-5%",
				SubLabel:   fmt.Sprintf("%d%%", lessPct),
				Percent:    lessPct,
				HasPercent: true,
				Selected:   selectedTier == slips.ConvictionLess,
			},
			ReasoningChipView{
				Tier:       slips.ConvictionVibes,
				Label:      fmt.Sprintf("Vibes (%d%%)", anchor),
				ShortLabel: "Vibes",
				SubLabel:   fmt.Sprintf("%d%%", anchor),
				Percent:    anchor,
				HasPercent: true,
				Selected:   selectedTier == slips.ConvictionVibes,
			},
			ReasoningChipView{
				Tier:       slips.ConvictionSlight,
				Label:      fmt.Sprintf("Lean +5%% (%d%%)", slightPct),
				ShortLabel: "+5%",
				SubLabel:   fmt.Sprintf("%d%%", slightPct),
				Percent:    slightPct,
				HasPercent: true,
				Selected:   selectedTier == slips.ConvictionSlight,
			},
			ReasoningChipView{
				Tier:       slips.ConvictionStrong,
				Label:      fmt.Sprintf("Love it +10%% (%d%%)", strongPct),
				ShortLabel: "+10%",
				SubLabel:   fmt.Sprintf("%d%%", strongPct),
				Percent:    strongPct,
				HasPercent: true,
				Selected:   selectedTier == slips.ConvictionStrong,
			},
			ReasoningChipView{
				Tier:       slips.ConvictionCustom,
				Label:      "Custom %",
				ShortLabel: "Custom",
				SubLabel:   "%",
				Selected:   selectedTier == slips.ConvictionCustom,
				IsCustom:   true,
			},
		)
	} else {
		chips = append(chips, ReasoningChipView{
			Tier:       slips.ConvictionVibes,
			Label:      "Vibes",
			ShortLabel: "Vibes",
			SubLabel:   "No line",
			Selected:   selectedTier == slips.ConvictionVibes,
		})
	}

	customPct := anchor
	if selectedTier == slips.ConvictionCustom && leg.EstHitPct != nil {
		customPct = *leg.EstHitPct
	}

	selectedTags := reasoningTagSet(leg.ReasonTags)
	reasonCodes := slips.ReasonTagCodes()
	reasonOpts := make([]ReasoningOptionView, 0, len(reasonCodes))
	selectedTagCount := 0
	for _, code := range reasonCodes {
		checked := selectedTags[code]
		if checked {
			selectedTagCount++
		}
		reasonOpts = append(reasonOpts, ReasoningOptionView{
			Code:    code,
			Label:   slips.ReasonTagLabel(code),
			Checked: checked,
		})
	}
	riskCodes := slips.RiskTagCodes()
	riskOpts := make([]ReasoningOptionView, 0, len(riskCodes))
	for _, code := range riskCodes {
		riskOpts = append(riskOpts, ReasoningOptionView{
			Code:    code,
			Label:   slips.RiskTagLabel(code),
			Checked: leg.RiskTag == code,
		})
	}

	anchorText := ""
	if hasAnchor {
		if anchorImplied {
			anchorText = fmt.Sprintf("Implied from the price: %d%%", anchor)
		} else {
			anchorText = fmt.Sprintf("Vegas Hit chance: %d%%", anchor)
		}
	}

	nextURL, nextSel, ticketProb, legProb := h.reasoningSlipContext(ctx, slip, leg, viewerID, fromTray, now)

	view := LegReasoningSheetView{
		LegID:            leg.ID,
		Selection:        leg.Selection,
		Action:           fmt.Sprintf("/legs/%d/reasoning", leg.ID),
		FromTray:         fromTray,
		HasContent:       legReasoningHasContent(leg),
		HasAnchor:        hasAnchor,
		AnchorPct:        anchor,
		AnchorImplied:    anchorImplied,
		AnchorText:       anchorText,
		SelectedTier:     selectedTier,
		Chips:            chips,
		ShowCustom:       hasAnchor && selectedTier == slips.ConvictionCustom,
		CustomPct:        customPct,
		ReasonOpts:       reasonOpts,
		SelectedTagCount: selectedTagCount,
		RiskOpts:         riskOpts,
		Take:             leg.Take,
		TakeLen:          len([]rune(leg.Take)),
		MaxTags:          slips.MaxReasonTags,
		MaxTake:          slips.MaxReasoningTakeRunes,
		CanDrop:          canDrop,
		DropURL:          fmt.Sprintf("/legs/%d", leg.ID),
		DropTarget:       "#slip-panel",
		NextLegURL:       nextURL,
		NextLegSelection: nextSel,
		TicketProb:       ticketProb,
		LegProb:          legProb,
	}
	if fromTray {
		view.DropURL += "?from=tray"
		view.DropTarget = "#pick-tray"
		view.IncludeState = true
	}
	if leg.EstHitPct != nil && leg.VegasHitPct != nil && *leg.EstHitPct < *leg.VegasHitPct {
		view.BelowVegas = true
		view.Warning = belowVegasWarning(*leg.EstHitPct, *leg.VegasHitPct)
	}
	return view, nil
}

// reasoningSlipContext finds the next editable leg owned by viewerID on the
// same slip (for "Save & next") and computes the ticket/leg market probabilities
// so the sheet can preview combined parlay impact locally.
func (h *slipHandlers) reasoningSlipContext(
	ctx context.Context,
	slip db.Slip,
	current db.Leg,
	viewerID int64,
	fromTray bool,
	now time.Time,
) (nextURL, nextSel string, ticketProb, legProb float64) {
	if h.deps.Store == nil {
		return "", "", 0, 0
	}
	picks, err := slips.LoadPicks(ctx, h.deps.Store, slip, viewerID, now, slips.GamesAlways)
	if err != nil || len(picks.Visible) < 2 {
		return "", "", 0, 0
	}
	allLegs := picks.Visible
	games := make(map[string]db.Game, len(picks.WeekGames))
	for _, g := range picks.WeekGames {
		games[g.ID] = g
	}

	// Find next editable leg owned by viewerID (preferring legs after current).
	var editable []db.Leg
	currentIdx := -1
	for _, l := range allLegs {
		if l.UserID != viewerID {
			continue
		}
		if slip.Status == db.SlipGraded || !legPreKickoff(l, games, now) {
			continue
		}
		if l.ID == current.ID {
			currentIdx = len(editable)
		}
		editable = append(editable, l)
	}
	if len(editable) > 1 && currentIdx >= 0 {
		next := editable[(currentIdx+1)%len(editable)]
		nextURL = fmt.Sprintf("/legs/%d/reasoning", next.ID)
		if fromTray {
			nextURL += "?from=tray"
		}
		nextSel = next.Selection
	}

	// Compute combined ticket probability and this leg's probability when 2+
	// counting legs exist on the slip (for Versus, only viewer's own legs).
	var counting []db.Leg
	gameIDs := make([]string, 0, len(allLegs))
	seenGames := make(map[string]bool)
	for _, l := range allLegs {
		if !l.Result.Counts() {
			continue
		}
		if slip.Mode.IsVersus() && l.UserID != viewerID {
			continue
		}
		counting = append(counting, l)
		if gid := db.StringValue(l.GameID); gid != "" && !seenGames[gid] {
			seenGames[gid] = true
			gameIDs = append(gameIDs, gid)
		}
	}
	if len(counting) < 2 {
		return nextURL, nextSel, 0, 0
	}
	var odds []db.Odds
	if len(gameIDs) > 0 {
		odds, _ = h.deps.Store.OddsForGames(ctx, gameIDs)
	}
	resolver := analyzer.NewFairProbResolver(odds)
	combined := 1.0
	for _, l := range counting {
		prob := resolver.HitChance(l).Prob
		if !(prob > 0 && prob < 1) {
			return nextURL, nextSel, 0, 0
		}
		if l.ID == current.ID {
			legProb = prob
		}
		combined *= prob
	}
	if !(legProb > 0 && legProb < 1) || !(combined > 0 && combined < 1) {
		return nextURL, nextSel, 0, 0
	}
	return nextURL, nextSel, combined, legProb
}

// stripSlipReasoning clears every player-authored reasoning field from a slip
// view before it leaves the club as a public share card.
func stripSlipReasoning(view *SlipView) {
	if view == nil {
		return
	}
	view.Breakdown.PlayerCompare = false
	view.Breakdown.PlayerCompareLine = ""
	view.Breakdown.PlayerCombinedProb = 0
	for i := range view.Members {
		stripLegReasoning(view.Members[i].Legs)
	}
	for i := range view.LockedGames {
		stripLegReasoning(view.LockedGames[i].Legs)
	}
	for i := range view.LiveGames {
		stripLegReasoning(view.LiveGames[i].Legs)
	}
	if view.Versus == nil {
		return
	}
	for i := range view.Versus.Rows {
		row := &view.Versus.Rows[i]
		stripLegReasoning(row.Legs)
		for j := range row.LockedGames {
			stripLegReasoning(row.LockedGames[j].Legs)
		}
		for j := range row.LiveGames {
			stripLegReasoning(row.LiveGames[j].Legs)
		}
	}
	for i := range view.Versus.DNS {
		stripLegReasoning(view.Versus.DNS[i].Legs)
	}
}

func stripLegReasoning(legs []LegView) {
	for i := range legs {
		legs[i].Reasoning = LegReasoningView{}
	}
}
