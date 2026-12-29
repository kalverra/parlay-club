package web

import (
	"context"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/slips"
)

// maxSlipImpactCandidates caps per-request ReviewSlip delta calculations so
// explorer pages stay fast on large slates.
const maxSlipImpactCandidates = 30

// SlipImpactView summarizes how adding one candidate leg changes the active
// target slip (grade delta, cross-game fit, SGP tax, or Red conflict).
type SlipImpactView struct {
	Text          string
	Tone          string // "positive", "warning", "danger", or "muted"
	AlreadyOnSlip bool
}

// BuildSlipOption is one selectable editable slip in the workbench picker.
type BuildSlipOption struct {
	SlipID    int64
	Name      string
	IsDraft   bool
	PickCount int
	Limit     int
	Selected  bool
	Href      string
}

// BuildWorkbenchLeg is one leg listed inside #build-workbench.
type BuildWorkbenchLeg struct {
	ID          int64
	Selection   string
	Odds        string
	OddsValue   int
	PriceChance PriceChanceView
	CanDelete   bool
	DeleteURL   string
	Review      LegReviewView
	LintBadges  []TrayLintBadgeView
}

// BuildWorkbenchView is the persistent #build-workbench partial: a sticky
// bottom dock with slide-up sheet on phones and a right-hand column on desktop.
type BuildWorkbenchView struct {
	Active              bool
	SlipID              int64
	SlipName            string
	IsDraft             bool
	Picked              int
	Limit               int
	OpenHref            string
	NewDraftHref        string
	Combined            string
	CombinedAmerican    string
	CombinedImplied     string
	CombinedPriceChance PriceChanceView
	Legs                []BuildWorkbenchLeg
	Options             []BuildSlipOption
	Review              SlipReviewView
	Breakdown           SlipCompoundingView
	OOB                 bool
}

// buildWorkbench serves GET /build/workbench for live HTMX refreshes and
// slip switching.
func (h *researchHandlers) buildWorkbench(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}
	week, err := h.deps.Store.LatestWeek(ctx)
	if err != nil {
		h.renderPartial(ctx, w, "build-workbench", BuildWorkbenchView{})
		return
	}
	requestedSlipID := parsePositiveInt64(r.URL.Query().Get("slip_id"))
	forceNewDraft := parseBoolFormValue(r.URL.Query().Get("draft"))
	wb, err := h.resolveBuildWorkbench(ctx, week.ID, requestedSlipID, forceNewDraft)
	if err != nil {
		h.deps.Logger.Error().Err(err).Msg("load build workbench")
		http.Error(w, http.StatusText(http.StatusInternalServerError), http.StatusInternalServerError)
		return
	}
	if wb == nil {
		h.renderPartial(ctx, w, "build-workbench", BuildWorkbenchView{})
		return
	}
	wb.OOB = parseBoolFormValue(r.URL.Query().Get("oob"))
	h.renderPartial(ctx, w, "build-workbench", *wb)
}

// resolveBuildWorkbench chooses the target editable slip for the signed-in
// viewer and builds its #build-workbench view. Every slip read goes through
// slips.LoadView / slips.LoadViews so Versus privacy stays enforced.
func (h *researchHandlers) resolveBuildWorkbench(
	ctx context.Context,
	weekID int64,
	requestedSlipID int64,
	forceNewDraft bool,
) (*BuildWorkbenchView, error) {
	wb, _, err := h.resolveBuildWorkbenchWithView(ctx, weekID, requestedSlipID, forceNewDraft)
	return wb, err
}

// resolveBuildWorkbenchWithView returns both the rendered #build-workbench
// view and the privacy-filtered slips.View it was built from.
func (h *researchHandlers) resolveBuildWorkbenchWithView(
	ctx context.Context,
	weekID int64,
	requestedSlipID int64,
	forceNewDraft bool,
) (*BuildWorkbenchView, *slips.View, error) {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return nil, nil, nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return nil, nil, nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil, nil, nil
	}
	now := h.deps.now()

	editableViews, err := loadEditableOpenViews(ctx, h.deps.Store, group.ID, weekID, user.ID, now, nil)
	if err != nil {
		return nil, nil, err
	}
	draftView, err := loadDraftSlipView(ctx, h.deps.Store, group.ID, weekID, user.ID, now, forceNewDraft)
	if err != nil {
		return nil, nil, err
	}

	target := h.pickBuildTarget(
		ctx,
		group.ID,
		weekID,
		user.ID,
		now,
		editableViews,
		draftView,
		requestedSlipID,
		forceNewDraft,
	)
	if target == nil {
		draftView, err = loadDraftSlipView(ctx, h.deps.Store, group.ID, weekID, user.ID, now, true)
		if err != nil {
			return nil, nil, err
		}
		target = draftView
	}

	options := buildSlipOptions(editableViews, draftView, *target)
	wb := buildWorkbenchFromView(ctx, h.deps.Store, *target, user.ID, now, options)
	return &wb, target, nil
}

// resolveBuildTargetView returns the active editable slip view without creating
// a new Draft slip, so passive HTMX filter/search requests stay read-only.
func (h *researchHandlers) resolveBuildTargetView(
	ctx context.Context,
	weekID int64,
	requestedSlipID int64,
) *slips.View {
	if h.deps.Store == nil || h.deps.UserFrom == nil || h.deps.GroupFrom == nil {
		return nil
	}
	user, ok := h.deps.UserFrom(ctx)
	if !ok {
		return nil
	}
	group, ok := h.deps.GroupFrom(ctx)
	if !ok {
		return nil
	}
	now := h.deps.now()
	editableViews, err := loadEditableOpenViews(ctx, h.deps.Store, group.ID, weekID, user.ID, now, nil)
	if err != nil {
		return nil
	}
	draftView, _ := loadDraftSlipView(ctx, h.deps.Store, group.ID, weekID, user.ID, now, false)
	return h.pickBuildTarget(ctx, group.ID, weekID, user.ID, now, editableViews, draftView, requestedSlipID, false)
}

func loadEditableOpenViews(
	ctx context.Context,
	store *db.Store,
	groupID, weekID, userID int64,
	now time.Time,
	weekGames []db.Game,
) ([]slips.View, error) {
	dbStart := time.Now()
	weekSlips, err := store.SlipsForWeek(ctx, groupID, weekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	if weekGames == nil {
		dbStart = time.Now()
		weekGames, err = store.GamesForWeek(ctx, weekID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
	}

	openCandidates := make([]db.Slip, 0, len(weekSlips))
	for _, s := range weekSlips {
		if s.Status == db.SlipOpen {
			openCandidates = append(openCandidates, s)
		}
	}
	if len(openCandidates) == 0 {
		return nil, nil
	}

	dbStart = time.Now()
	loaded, err := slips.LoadViews(
		ctx,
		store,
		openCandidates,
		userID,
		now,
		map[int64][]db.Game{weekID: weekGames},
	)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	editable := make([]slips.View, 0, len(loaded))
	for _, v := range loaded {
		if v.Next.Step == slips.StepPick {
			editable = append(editable, v)
		}
	}
	return editable, nil
}

func loadDraftSlipView(
	ctx context.Context,
	store *db.Store,
	groupID, weekID, userID int64,
	now time.Time,
	create bool,
) (*slips.View, error) {
	var (
		draftSlip db.Slip
		err       error
	)
	dbStart := time.Now()
	if create {
		draftSlip, err = store.FindOrCreateDraftSlip(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			return nil, err
		}
	} else {
		var found bool
		draftSlip, found, err = store.DraftSlipForWeek(ctx, groupID, weekID, userID)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil || !found {
			return nil, err
		}
	}

	dbStart = time.Now()
	dv, err := slips.LoadView(ctx, store, draftSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	return &dv, nil
}

func (h *researchHandlers) pickBuildTarget(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
	editableViews []slips.View,
	draftView *slips.View,
	requestedSlipID int64,
	forceNewDraft bool,
) *slips.View {
	if forceNewDraft {
		return draftView
	}
	if requestedSlipID > 0 {
		for i := range editableViews {
			if editableViews[i].Slip.ID == requestedSlipID {
				return &editableViews[i]
			}
		}
		if draftView != nil && draftView.Slip.ID == requestedSlipID {
			return draftView
		}
		if rv := h.loadRequestedSlipView(ctx, groupID, weekID, userID, now, requestedSlipID); rv != nil {
			return rv
		}
	}
	if len(editableViews) > 0 {
		return &editableViews[0]
	}
	return draftView
}

func (h *researchHandlers) loadRequestedSlipView(
	ctx context.Context,
	groupID, weekID, userID int64,
	now time.Time,
	requestedSlipID int64,
) *slips.View {
	dbStart := time.Now()
	reqSlip, err := h.deps.Store.SlipByID(ctx, requestedSlipID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil || reqSlip.GroupID != groupID || reqSlip.WeekID != weekID || !reqSlip.Status.IsEditable() {
		return nil
	}
	if reqSlip.Status == db.SlipDraft && reqSlip.Name != db.DraftSlipName(userID) {
		return nil
	}
	dbStart = time.Now()
	rv, err := slips.LoadView(ctx, h.deps.Store, reqSlip, userID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil || rv.Next.Step == slips.StepJoin {
		return nil
	}
	return &rv
}

// buildWorkbenchForSlip loads #build-workbench for one specific slip after an
// add or remove mutation. It uses slips.LoadView so Versus privacy holds.
func buildWorkbenchForSlip(
	ctx context.Context,
	deps Dependencies,
	slip db.Slip,
	user db.User,
	group db.Group,
	oob bool,
) (BuildWorkbenchView, error) {
	now := deps.now()
	dbStart := time.Now()
	target, err := slips.LoadView(ctx, deps.Store, slip, user.ID, now)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return BuildWorkbenchView{}, err
	}

	editableViews, _ := loadEditableOpenViews(ctx, deps.Store, group.ID, slip.WeekID, user.ID, now, target.WeekGames)

	var draftView *slips.View
	if slip.Status == db.SlipDraft {
		draftView = &target
	} else {
		draftView, _ = loadDraftSlipView(ctx, deps.Store, group.ID, slip.WeekID, user.ID, now, false)
	}

	options := buildSlipOptions(editableViews, draftView, target)
	wb := buildWorkbenchFromView(ctx, deps.Store, target, user.ID, now, options)
	wb.OOB = oob
	return wb, nil
}

func buildSlipOptions(editable []slips.View, draft *slips.View, active slips.View) []BuildSlipOption {
	activeID := active.Slip.ID
	capLen := len(editable) + 1
	if draft != nil {
		capLen++
	}
	options := make([]BuildSlipOption, 0, capLen)
	foundActive := false
	for _, v := range editable {
		selected := v.Slip.ID == activeID
		if selected {
			foundActive = true
		}
		options = append(options, BuildSlipOption{
			SlipID:    v.Slip.ID,
			Name:      v.Slip.Name,
			IsDraft:   false,
			PickCount: len(v.Mine),
			Limit:     pickLegLimit(v.Slip),
			Selected:  selected,
			Href:      buildSlipSwitchHref(v.Slip.ID),
		})
	}
	if draft != nil {
		selected := draft.Slip.ID == activeID
		if selected {
			foundActive = true
		}
		options = append(options, BuildSlipOption{
			SlipID:    draft.Slip.ID,
			Name:      "Draft slip",
			IsDraft:   true,
			PickCount: len(draft.Mine),
			Limit:     pickLegLimit(draft.Slip),
			Selected:  selected,
			Href:      buildSlipSwitchHref(draft.Slip.ID),
		})
	}
	if !foundActive && activeID > 0 {
		isDraft := active.Slip.Status == db.SlipDraft
		name := active.Slip.Name
		if isDraft {
			name = "Draft slip"
		}
		options = append(options, BuildSlipOption{
			SlipID:    activeID,
			Name:      name,
			IsDraft:   isDraft,
			PickCount: len(active.Mine),
			Limit:     pickLegLimit(active.Slip),
			Selected:  true,
			Href:      buildSlipSwitchHref(activeID),
		})
	}
	return options
}

func buildSlipSwitchHref(slipID int64) string {
	u := url.Values{}
	u.Set("slip_id", strconv.FormatInt(slipID, 10))
	return "/build?" + u.Encode()
}

func buildWorkbenchFromView(
	ctx context.Context,
	store *db.Store,
	view slips.View,
	viewerID int64,
	now time.Time,
	options []BuildSlipOption,
) BuildWorkbenchView {
	slip := view.Slip
	isDraft := slip.Status == db.SlipDraft
	slipName := slip.Name
	if isDraft {
		slipName = "Draft slip"
	}

	past, _ := store.WeekPast(ctx, slip.WeekID, now)
	lockedGames := make(map[string]bool, len(view.Games))
	for _, game := range view.Games {
		if !past && !now.Before(game.Kickoff) {
			lockedGames[game.ID] = true
		}
	}

	names := memberStateNames(view.Members)
	visibleLegs := view.Visible
	sigStart := time.Now()
	reviewed := analyzer.ReviewSlipFromStore(ctx, store, now, slip.WeekID, view.Games, visibleLegs, names)
	AddDBTiming(ctx, time.Since(sigStart))

	review := reviewForOwner(
		newSlipReviewView(reviewed.Review, visibleLegs, names),
		viewerID,
	)
	breakdown := newSlipCompoundingView(reviewed.ForViewer(view.Mine).ChanceBreakdown())
	reportsByID := make(map[int64]analyzer.LegReport, len(reviewed.Review.Legs))
	for _, report := range reviewed.Review.Legs {
		reportsByID[report.LegID] = report
	}

	legs := make([]BuildWorkbenchLeg, 0, len(view.Mine))
	combinedLegs := make([]parlay.Leg, 0, len(view.Mine))
	for _, leg := range view.Mine {
		if leg.Odds != 0 {
			combinedLegs = append(combinedLegs, parlay.Leg{
				Decimal: parlay.AmericanToDecimal(leg.Odds),
				Result:  leg.Result,
			})
		}
		gameLocked := leg.GameID != nil && lockedGames[*leg.GameID]
		oddsStr := "—"
		if leg.Odds != 0 {
			oddsStr = formatOdds(leg.Odds)
		}
		priceChance := newPriceChanceView(leg.Odds, reportsByID[leg.ID].Hit)
		priceChance.Class = "text-xs"
		priceChance.PriceClass = "font-semibold text-ink"
		legs = append(legs, BuildWorkbenchLeg{
			ID:          leg.ID,
			Selection:   leg.Selection,
			Odds:        oddsStr,
			OddsValue:   leg.Odds,
			PriceChance: priceChance,
			CanDelete:   slip.Status.IsEditable() && !gameLocked,
			DeleteURL:   fmt.Sprintf("/legs/%d?from=build", leg.ID),
			Review:      review.Legs[leg.ID],
			LintBadges:  trayLintBadgesForLeg(leg.ID, review.Lints),
		})
	}

	wb := BuildWorkbenchView{
		Active:       true,
		SlipID:       slip.ID,
		SlipName:     slipName,
		IsDraft:      isDraft,
		Picked:       len(view.Mine),
		Limit:        pickLegLimit(slip),
		OpenHref:     fmt.Sprintf("/slips/%d", slip.ID),
		NewDraftHref: "/build?draft=1",
		Legs:         legs,
		Options:      options,
		Review:       review,
		Breakdown:    breakdown,
	}
	if isDraft {
		wb.OpenHref = fmt.Sprintf("/slips/%d/pick", slip.ID)
	}
	if len(combinedLegs) > 0 {
		combined := parlay.CombinedOdds(combinedLegs)
		combinedAmerican := parlay.DecimalToAmerican(combined)
		wb.Combined = fmt.Sprintf("%.2fx", combined)
		wb.CombinedAmerican = formatOdds(combinedAmerican)
		if raw := analyzer.HitChanceFromPrice(combinedAmerican); raw.Percent != "" {
			wb.CombinedImplied = raw.Percent
		}
		chances := make([]analyzer.HitChance, 0, len(view.Mine))
		for _, leg := range view.Mine {
			if leg.Odds == 0 {
				continue
			}
			report, ok := reportsByID[leg.ID]
			if !ok {
				chances = append(chances, analyzer.HitChance{})
				continue
			}
			chances = append(chances, report.Hit)
		}
		wb.CombinedPriceChance = newPriceChanceView(combinedAmerican, analyzer.CombineHitChances(chances))
		wb.CombinedPriceChance.Class = "font-semibold"
	}
	return wb
}

func parsePositiveInt64(raw string) int64 {
	id, err := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

// attachCardSlipImpact enriches explorer cards with direct one-tap add URLs and
// lightweight ReviewSlip deltas against the viewer's active target slip. It
// reads only activeSlip.Visible / activeSlip.Mine so Versus privacy holds.
func attachCardSlipImpact(
	cards []ResearchCardView,
	scoredRows []board.ScoredRow,
	boardGames map[string]analyzer.Game,
	activeSlip *slips.View,
	now time.Time,
) {
	if activeSlip == nil || len(cards) == 0 || !activeSlip.Slip.Status.IsEditable() {
		return
	}

	visibleLegs := activeSlip.Visible
	baseLegs := make([]analyzer.Leg, 0, len(visibleLegs))
	baseGameIDs := make(map[string]bool, len(visibleLegs))
	baseWindows := make(map[string]bool, len(visibleLegs))
	gameKickoffs := make(map[string]time.Time, len(activeSlip.WeekGames))
	for _, g := range activeSlip.WeekGames {
		if !g.Kickoff.IsZero() {
			gameKickoffs[g.ID] = g.Kickoff
		}
	}
	for _, leg := range visibleLegs {
		gid := db.StringValue(leg.GameID)
		baseLegs = append(baseLegs, analyzer.Leg{
			ID:         leg.ID,
			GameID:     gid,
			Market:     leg.MarketType,
			Team:       db.StringValue(leg.Team),
			PlayerName: db.StringValue(leg.PlayerName),
			PlayerID:   db.StringValue(leg.PlayerID),
			Side:       db.StringValue(leg.Side),
			Line:       leg.Line,
			Odds:       leg.Odds,
		})
		if gid != "" {
			baseGameIDs[gid] = true
			if ko := gameKickoffs[gid]; !ko.IsZero() {
				baseWindows[analyzer.PacingLabel(ko)] = true
			} else if g, ok := boardGames[gid]; ok && !g.Kickoff.IsZero() {
				baseWindows[analyzer.PacingLabel(g.Kickoff)] = true
			}
		}
	}

	baseReview := analyzer.ReviewSlip(baseLegs, boardGames)
	baseRed := countRedLints(baseReview.Lints)
	canPick := activeSlip.Next.Step == slips.StepPick
	postURL := ""
	if canPick {
		postURL = fmt.Sprintf("/slips/%d/legs", activeSlip.Slip.ID)
	}
	nextBuf := make([]analyzer.Leg, len(baseLegs)+1)
	copy(nextBuf, baseLegs)

	for i := range cards {
		if i >= len(scoredRows) {
			break
		}
		row := scoredRows[i].Row
		kickedOff := !row.Kickoff.IsZero() && !now.Before(row.Kickoff)
		onSlip := rowMatchesAnyLeg(row, activeSlip.Mine)
		cards[i].AlreadyOnSlip = onSlip
		if canPick && !onSlip && !kickedOff && row.Market != "" && row.Market != "OTHER" {
			cards[i].AddPostURL = postURL
		}
		if i >= maxSlipImpactCandidates {
			continue
		}
		if onSlip {
			cards[i].Impact = &SlipImpactView{
				Text:          "On slip",
				Tone:          "muted",
				AlreadyOnSlip: true,
			}
			continue
		}
		if kickedOff {
			continue
		}
		cand := board.RowToAnalyzerLeg(row)
		cand.ID = -1
		nextBuf[len(baseLegs)] = cand
		after := analyzer.ReviewSlip(nextBuf, boardGames)
		afterRed := countRedLints(after.Lints)

		candKickoff := row.Kickoff
		if candKickoff.IsZero() {
			candKickoff = gameKickoffs[cand.GameID]
		}
		if candKickoff.IsZero() {
			if g, ok := boardGames[cand.GameID]; ok {
				candKickoff = g.Kickoff
			}
		}
		impact := formatSlipImpact(
			baseReview, after, baseRed, afterRed,
			len(baseLegs), cand.GameID, candKickoff, baseGameIDs, baseWindows,
		)
		if impact.Text != "" {
			cards[i].Impact = &impact
		}
	}
}

func rowMatchesAnyLeg(row board.Row, legs []db.Leg) bool {
	return slices.ContainsFunc(legs, row.MatchesLeg)
}

func countRedLints(lints []analyzer.LintFinding) int {
	count := 0
	for _, l := range lints {
		if l.Severity == analyzer.LintRed {
			count++
		}
	}
	return count
}

func formatSlipImpact(
	baseReview, after analyzer.SlipReview,
	baseRed, afterRed int,
	baseCount int,
	candGameID string,
	candKickoff time.Time,
	baseGameIDs, baseWindows map[string]bool,
) SlipImpactView {
	var parts []string
	tone := ""

	baseLetter := baseReview.Parlay.Letter
	afterLetter := after.Parlay.Letter
	if baseLetter != "" && afterLetter != "" && baseLetter != afterLetter {
		parts = append(parts, fmt.Sprintf("Grade %s \u2192 %s", baseLetter, afterLetter))
		if after.Parlay.Score > baseReview.Parlay.Score {
			tone = "positive"
		}
	} else if baseCount == 0 && afterLetter != "" {
		parts = append(parts, "Starts Grade "+afterLetter)
	}

	switch {
	case afterRed > baseRed:
		parts = append(parts, "Red conflict")
		tone = "danger"
	case candGameID != "" && baseGameIDs[candGameID]:
		parts = append(parts, "Same game (SGP tax)")
		if tone != "danger" {
			tone = "warning"
		}
	case baseCount > 0 && candGameID != "":
		parts = append(parts, "Cross-game fit")
		if tone == "" {
			tone = "positive"
		}
	}

	if baseCount > 0 && !candKickoff.IsZero() {
		label := analyzer.PacingLabel(candKickoff)
		if label != "" && !baseWindows[label] {
			parts = append(parts, "Adds "+label)
		}
	}

	return SlipImpactView{
		Text: strings.Join(parts, " \u00b7 "),
		Tone: tone,
	}
}
