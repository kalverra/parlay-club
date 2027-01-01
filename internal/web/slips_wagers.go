package web

import (
	"cmp"
	"context"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/bankroll"
	"github.com/kalverra/parlay-club/internal/board"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/slips"
)

// SGPHaircutView holds the SGP payout haircut receipt shown in My wager.
type SGPHaircutView struct {
	Has       bool
	Summary   string
	BoostNote string
	Tone      string // "warning" or "positive"
}

// WagerView is the signed-in user's logged bet form on a slip.
type WagerView struct {
	SlipID              int64
	HasWager            bool
	FromPlacedPrompt    bool
	Book                string
	Stake               string
	Odds                string
	PriceUnknown        bool
	IsLegacy            bool
	SameGame            bool
	StraightDecimal     float64
	StraightAmerican    int
	StraightPriceChance PriceChanceView
	StraightBook        string
	Boost               string
	ProtectionChecked   bool
	ProtectionFeePct    string
	ProtectionFee       string
	TotalCost           string
	Return              string
	Profit              string
	SGPHaircut          SGPHaircutView
	Bankroll            WagerBankrollView
}

// WagerBankrollView carries the private bankroll suggestion, soft heads-up
// copy, and live-preview data for one My wager form. Configured is false when
// the person has not set up a bankroll yet.
type WagerBankrollView struct {
	Configured       bool
	SuggestedLabel   string
	SuggestedAmount  string
	SuggestedUse     string
	SuggestionNote   string
	LimitHeadsUp     string
	BalanceHeadsUp   string
	ConvictionRated  int
	ConvictionVibes  int
	ConvictionTotal  int
	ConvictionPlayer float64

	Available       float64
	BalanceHeadroom float64
	BalanceApplies  bool
	SizingMode      string
	BaseUnitPct     float64
	BetsPerWeek     int
	PlacedThisWeek  int
	WeeksLeft       int
	FairProb        float64
	LimitApplies    bool
	LimitActive     bool
	LimitPeriod     string
	LimitKind       string
	LimitAmount     float64
	LimitUsed       float64
}

// wager modal. Passing ?prompt=1 switches the header to the post-placed prompt.
// Optional ?book= and ?boost= query parameters prefill new (unsaved) wagers.
func (h *slipHandlers) getWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	prefillBook := (board.BoostGoal{Book: r.URL.Query().Get("book")}).NormalizedBook()
	var prefillBoost float64
	if rawBoost := strings.TrimSpace(r.URL.Query().Get("boost")); rawBoost != "" {
		if parsed, err := strconv.ParseFloat(rawBoost, 64); err == nil &&
			!math.IsNaN(parsed) && !math.IsInf(parsed, 0) && parsed > 0 {
			if parsed > maxBoostPct {
				parsed = maxBoostPct
			}
			prefillBoost = parsed
		}
	}
	view, err := h.wagerViewWithPrefill(r.Context(), slip, user.ID, prefillBook, prefillBoost)
	if err != nil {
		h.serverError(w, err)
		return
	}
	if r.URL.Query().Get("prompt") == "1" {
		view.FromPlacedPrompt = true
	}
	h.renderPartial(w, "slip-wager", view)
}

// setWager saves the signed-in user's personal wager on the slip and renders
// the updated "My wager" partial.
func (h *slipHandlers) setWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := readForm(w, r); err != nil {
		http.Error(w, http.StatusText(http.StatusBadRequest), http.StatusBadRequest)
		return
	}

	stake, err := strconv.ParseFloat(strings.TrimSpace(r.PostForm.Get("stake")), 64)
	if err != nil {
		h.writeFormError(w, "Stake needs to be a number.")
		return
	}
	priceUnknown := r.PostForm.Get("price_unknown") == "1" || r.PostForm.Get("price_unknown") == "on"
	odds := 0
	if !priceUnknown {
		rawOdds := strings.TrimSpace(r.PostForm.Get("odds"))
		if rawOdds == "" {
			h.respondError(w, slips.ErrWagerPriceMissing)
			return
		}
		odds, err = strconv.Atoi(rawOdds)
		if err != nil {
			h.writeFormError(w, "Odds need to be a whole number.")
			return
		}
	}
	boost := 0.0
	if rawBoost := strings.TrimSpace(r.PostForm.Get("boost")); rawBoost != "" {
		boost, err = strconv.ParseFloat(rawBoost, 64)
		if err != nil {
			h.writeFormError(w, "Boost needs to be a number.")
			return
		}
	}
	protectionFee := 0.0
	if rawFee := strings.TrimSpace(r.PostForm.Get("protection_fee")); rawFee != "" {
		protectionFee, err = strconv.ParseFloat(rawFee, 64)
		if err != nil {
			h.writeFormError(w, "Protection fee needs to be a number.")
			return
		}
	}

	book := r.PostForm.Get("book")
	var straightDec float64
	var straightKey string
	loaded, loadErr := slips.LoadView(r.Context(), h.deps.Store, slip, user.ID, h.deps.now())
	if loadErr != nil {
		h.serverError(w, loadErr)
		return
	}
	legs := loaded.Visible
	if slip.Mode.IsVersus() {
		legs = loaded.Mine
	}
	straight, stErr := h.straightTicket(r.Context(), slip.WeekID, legs, book)
	if stErr != nil {
		h.serverError(w, stErr)
		return
	}
	if straight.FullyQuoted {
		straightDec = straight.Decimal
		straightKey = straight.Key
	}

	_, err = h.deps.Slips.SetWager(r.Context(), user.ID, slip.ID, slips.WagerInput{
		Book:             book,
		Stake:            stake,
		Odds:             odds,
		PriceUnknown:     priceUnknown,
		BoostPct:         boost,
		ProtectionFeePct: protectionFee,
		StraightDecimal:  straightDec,
		StraightKey:      straightKey,
	})
	if err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.wagerView(r.Context(), slip, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", `{"slip-updated":true,"wager-saved":true}`)
	h.renderPartial(w, "slip-wager", view)
}

// deleteWager clears the signed-in user's personal wager on the slip and
// renders the reset "My wager" partial.
func (h *slipHandlers) deleteWager(w http.ResponseWriter, r *http.Request) {
	slip, user, _, ok := h.loadSlip(w, r, r.PathValue("id"))
	if !ok {
		return
	}
	if err := h.deps.Slips.DeleteWager(r.Context(), user.ID, slip.ID); err != nil {
		h.respondError(w, err)
		return
	}
	view, err := h.wagerView(r.Context(), slip, user.ID)
	if err != nil {
		h.serverError(w, err)
		return
	}
	w.Header().Set("Hx-Trigger", `{"slip-updated":true,"wager-saved":true}`)
	h.renderPartial(w, "slip-wager", view)
}

// slipProfitPreview formats the viewer's payout preview for non-live,
// non-graded slips with combined odds.
func (h *slipHandlers) slipProfitPreview(
	ctx context.Context,
	viewerID int64,
	hasCombinedOdds, liveMode bool,
	status db.SlipStatus,
	combinedRawDecimal float64,
) (string, error) {
	if !hasCombinedOdds || liveMode || status == db.SlipGraded {
		return "", nil
	}
	previewStake, err := viewerPreviewStake(ctx, h.deps.Store, viewerID)
	if err != nil {
		return "", err
	}
	return parlay.FormatProfitPreview(previewStake, combinedRawDecimal), nil
}

// slipCombinedOdds computes the combined American odds, formatted decimal
// multiplier, and raw decimal multiplier over priced counting (non-void,
// non-push) legs.
func slipCombinedOdds(
	legs []db.Leg,
) (american int, odds, decimal string, rawDecimal float64, ok bool) {
	combinedLegs := make([]parlay.Leg, 0, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() {
			continue
		}
		dec := parlay.AmericanToDecimal(leg.Odds)
		if dec <= 1 {
			continue
		}
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: dec,
			Result:  leg.Result,
		})
	}
	if len(combinedLegs) == 0 {
		return 0, "", "", 0, false
	}
	combined := parlay.CombinedOdds(combinedLegs)
	american = parlay.DecimalToAmerican(combined)
	if combined <= 1 || american == 0 {
		return 0, "", "", 0, false
	}
	return american,
		formatOdds(american),
		fmt.Sprintf("%.2fx", combined),
		combined,
		true
}

// legLivePairShowing reports whether the leg's live Before/Now pair is drawn.
// A scheduled or unavailable leg has no live pair yet.
func legLivePairShowing(live *LegLiveView) bool {
	if live == nil {
		return false
	}
	switch progress.State(live.State) {
	case progress.StateScheduled, progress.StateUnavailable:
		return false
	default:
		return true
	}
}

// legGameFinished reports whether the leg's game is final even if the leg is
// still waiting on a manual grade.
func legGameFinished(leg db.Leg, media legMediaIndex) bool {
	if leg.GameID == nil || *leg.GameID == "" {
		return false
	}
	game, ok := media.games[*leg.GameID]
	return ok && game.Status == db.GameFinal
}

// wagerView builds the "My wager" form for userID on slip, pre-filling any
// saved wager or defaulting odds to the slip's current combined odds. When the
// player has a configured bankroll it also attaches the suggested stake, soft
// limit/balance heads-ups, and the data the browser uses for live previews.
func (h *slipHandlers) wagerView(ctx context.Context, slip db.Slip, userID int64) (WagerView, error) {
	return h.wagerViewWithPrefill(ctx, slip, userID, "", 0)
}

func (h *slipHandlers) wagerViewWithPrefill(
	ctx context.Context,
	slip db.Slip,
	userID int64,
	prefillBook string,
	prefillBoost float64,
) (WagerView, error) {
	now := h.deps.now()
	loaded, err := slips.LoadView(ctx, h.deps.Store, slip, userID, now)
	if err != nil {
		return WagerView{}, err
	}
	legs := loaded.Visible
	if slip.Mode.IsVersus() {
		legs = loaded.Mine
	}
	wager, found, err := h.deps.Store.WagerForUser(ctx, slip.ID, userID)
	if err != nil {
		return WagerView{}, err
	}

	var (
		view         WagerView
		odds         int
		boost        float64
		stake        float64
		feePct       float64
		straight     straightTicketResult
		hasSameGame  = hasSameGameCountingLegs(legs)
		straightBook string
	)
	if found {
		book := ""
		if wager.Book != nil {
			book = *wager.Book
		}
		straight, err = h.straightTicket(ctx, slip.WeekID, legs, book)
		if err != nil {
			return WagerView{}, err
		}
		if db.NormalizeBook(book) != "" {
			straightBook = book
		}
		priceUnknown := wager.PriceSource == db.WagerPriceUnknown
		isLegacy := wager.PriceSource == db.WagerPriceLegacy
		decimal := parlay.AmericanToDecimal(wager.Odds)
		total := parlay.Payout(wager.Stake, decimal, wager.BoostPct)
		netProfit := parlay.NetProfit(wager.Stake, decimal, wager.BoostPct, wager.ProtectionFeePct)
		totalCost := parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
		fee := parlay.ProtectionFee(wager.Stake, wager.ProtectionFeePct)
		oddsStr := strconv.Itoa(wager.Odds)
		returnStr := money(total)
		profitStr := money(netProfit)
		if priceUnknown {
			oddsStr = ""
			returnStr = "–"
			profitStr = "–"
		}
		var haircut SGPHaircutView
		if wager.PriceSource == db.WagerPriceBook &&
			wager.StraightDecimal != nil && *wager.StraightDecimal > 1 &&
			wager.StraightKey != "" && wager.StraightKey == straight.Key &&
			hasSameGame {
			haircut = newSGPHaircutView(book, wager.Odds, decimal, *wager.StraightDecimal, wager.BoostPct)
		}
		odds = wager.Odds
		if priceUnknown {
			odds = parlay.DecimalToAmerican(straight.Decimal)
		}
		boost = wager.BoostPct
		stake = wager.Stake
		feePct = wager.ProtectionFeePct
		straightAmerican := parlay.DecimalToAmerican(straight.Decimal)
		view = WagerView{
			SlipID:              slip.ID,
			HasWager:            true,
			Book:                book,
			Stake:               formatFloat(wager.Stake),
			Odds:                oddsStr,
			PriceUnknown:        priceUnknown,
			IsLegacy:            isLegacy,
			SameGame:            hasSameGame,
			StraightDecimal:     straight.Decimal,
			StraightAmerican:    straightAmerican,
			StraightPriceChance: newPriceChanceView(straightAmerican, analyzer.HitChanceFromPrice(straightAmerican)),
			StraightBook:        straightBook,
			Boost:               formatFloat(wager.BoostPct),
			ProtectionChecked:   wager.ProtectionFeePct > 0,
			ProtectionFeePct:    formatFloat(wager.ProtectionFeePct),
			ProtectionFee:       money(fee),
			TotalCost:           money(totalCost),
			Return:              returnStr,
			Profit:              profitStr,
			SGPHaircut:          haircut,
		}
	} else {
		user, err := h.deps.Store.UserByID(ctx, userID)
		if err != nil {
			return WagerView{}, err
		}
		latest, hasLatest, err := h.deps.Store.LatestWagerForUser(ctx, userID)
		if err != nil {
			return WagerView{}, err
		}
		book := prefillWagerBook(user, latest, hasLatest)
		if prefillBook != "" {
			book = prefillBook
		}
		stakeStr := ""
		if hasLatest && latest.Stake > 0 {
			stakeStr = formatFloat(latest.Stake)
			stake = latest.Stake
		}

		straight, err = h.straightTicket(ctx, slip.WeekID, legs, book)
		if err != nil {
			return WagerView{}, err
		}
		if db.NormalizeBook(book) != "" {
			straightBook = book
		}
		straightAmerican := parlay.DecimalToAmerican(straight.Decimal)
		odds = straightAmerican
		boostStr := "0"
		if prefillBoost > 0 {
			boost = prefillBoost
			boostStr = formatFloat(prefillBoost)
		}
		view = WagerView{
			SlipID:              slip.ID,
			Book:                book,
			Stake:               stakeStr,
			Odds:                "",
			SameGame:            hasSameGame,
			StraightDecimal:     straight.Decimal,
			StraightAmerican:    straightAmerican,
			StraightPriceChance: newPriceChanceView(straightAmerican, analyzer.HitChanceFromPrice(straightAmerican)),
			StraightBook:        straightBook,
			Boost:               boostStr,
		}
	}

	if err := h.attachWagerBankroll(
		ctx, &view, slip, userID, wager, found, legs, loaded.Games, loaded.Members,
		odds, boost, stake, feePct, now,
	); err != nil {
		return WagerView{}, err
	}
	return view, nil
}

// attachWagerBankroll fills the bet-time bankroll suggestion and soft
// heads-ups for one My wager form. It never rejects or alters a wager.
func (h *slipHandlers) attachWagerBankroll(
	ctx context.Context,
	view *WagerView,
	slip db.Slip,
	userID int64,
	saved db.Wager,
	hasSaved bool,
	legs []db.Leg,
	games []db.Game,
	members []slips.MemberState,
	odds int,
	boostPct, stake, feePct float64,
	now time.Time,
) error {
	if h.deps.Store == nil || h.deps.Bankroll == nil {
		return nil
	}
	service := h.deps.Bankroll
	summary, err := service.Summary(ctx, userID, now)
	if err != nil {
		return err
	}
	if !summary.Configured {
		view.Bankroll = WagerBankrollView{Configured: false}
		return nil
	}

	fairProb := 0.0
	var breakdown analyzer.ChanceBreakdown
	if len(legs) > 0 {
		reviewed := analyzer.ReviewSlipFromStore(
			ctx, h.deps.Store, now, slip.WeekID, games, legs, memberStateNames(members),
		)
		breakdown = reviewed.ChanceBreakdown()
		fairProb = breakdown.FairCombinedProb
	}
	conviction := convictionInputFromLegs(legs, breakdown.Steps, userID)
	suggestion := service.Suggest(
		summary,
		parlay.AmericanToDecimal(odds),
		fairProb,
		boostPct,
		conviction,
	)
	candidateOutlay := 0.0
	if stake > 0 {
		candidateOutlay = parlay.TotalOutlay(stake, feePct)
	}

	settings := summary.Settings
	trackedSaved := hasSaved && bankroll.IsTracked(db.BankrollWager{Wager: saved}, settings.TrackedSince)
	balanceApplies := slip.Status != db.SlipGraded && (!hasSaved || trackedSaved)
	limitApplies := !hasSaved || trackedSaved
	if hasSaved && limitApplies && settings.LimitPeriod.Valid() &&
		settings.LimitPeriod != db.LimitPeriodNone {
		start, end := bankroll.LimitWindow(settings.LimitPeriod, now, summary.Weeks)
		limitApplies = !saved.CreatedAt.Before(start) && saved.CreatedAt.Before(end)
	}
	if slip.Status == db.SlipGraded && settings.LimitKind == db.LimitKindLoss {
		limitApplies = false
	}

	limit := bankroll.LimitState{Status: bankroll.LimitStatusOK}
	if limitApplies {
		limit = service.LimitState(summary, candidateOutlay, slip.ID)
	}
	headroom := 0.0
	balanceHeadsUp := ""
	if balanceApplies {
		headroom = wagerBalanceHeadroom(summary, slip)
		balanceHeadsUp = wagerBalanceHeadsUp(headroom, candidateOutlay)
	}

	bank := WagerBankrollView{
		Configured:       true,
		SuggestedLabel:   suggestion.Label,
		SuggestionNote:   suggestion.Note,
		Available:        summary.Balance.Available,
		BalanceHeadroom:  headroom,
		BalanceApplies:   balanceApplies,
		SizingMode:       string(settings.SizingMode),
		BaseUnitPct:      settings.BaseUnitPct,
		BetsPerWeek:      settings.BetsPerWeek,
		FairProb:         fairProb,
		ConvictionRated:  conviction.RatedCount,
		ConvictionVibes:  conviction.VibesCount,
		ConvictionTotal:  conviction.TotalCount,
		ConvictionPlayer: conviction.PlayerCombinedProb,
		LimitApplies:     limitApplies,
		LimitActive:      limit.Active,
		LimitPeriod:      string(settings.LimitPeriod),
		LimitKind:        string(settings.LimitKind),
		LimitUsed:        limit.Used,
		LimitHeadsUp:     limit.Headline,
		BalanceHeadsUp:   balanceHeadsUp,
	}
	if suggestion.Amount > 0 {
		bank.SuggestedAmount = formatInputNumber(suggestion.Amount)
		bank.SuggestedUse = bankroll.FormatDollars(suggestion.Amount)
	}
	if settings.SizingMode == db.SizingModeHorizon {
		bank.PlacedThisWeek = bankroll.PlacedThisWeek(summary.Wagers, settings.TrackedSince, now)
		bank.WeeksLeft = bankroll.HorizonWeeksLeft(settings.HorizonPeriod, now, summary.Weeks)
	}
	if limit.Active {
		bank.LimitAmount = limit.Limit
	}
	view.Bankroll = bank
	return nil
}

// wagerBalanceHeadroom returns the available balance a candidate wager should
// be measured against. An existing open or locked wager on this slip is already
// held in play, so its outlay is added back while previewing that slip.
func wagerBalanceHeadroom(summary bankroll.Summary, slip db.Slip) float64 {
	headroom := summary.Balance.Available
	if slip.Status == db.SlipGraded {
		return headroom
	}
	for _, wager := range summary.Wagers {
		if wager.SlipID != slip.ID || wager.Status == db.SlipGraded {
			continue
		}
		if !bankroll.IsTracked(wager, summary.Settings.TrackedSince) {
			continue
		}
		headroom += parlay.TotalOutlay(wager.Stake, wager.ProtectionFeePct)
	}
	return headroom
}

// wagerBalanceHeadsUp writes a friendly, non-blocking warning when a candidate
// wager outlay runs past the player's available balance.
func wagerBalanceHeadsUp(available, candidateOutlay float64) string {
	if !(candidateOutlay > 0) || math.IsNaN(available) || math.IsInf(available, 0) {
		return ""
	}
	if candidateOutlay <= available+0.005 {
		return ""
	}
	return fmt.Sprintf(
		"Heads up: that's %s over your %s available balance.",
		bankroll.FormatDollars(candidateOutlay-available),
		bankroll.FormatDollars(available),
	)
}

// prefillWagerBook picks the display book name from the viewer's HomeBook,
// falling back to their most recently logged wager's book.
func prefillWagerBook(user db.User, latest db.Wager, hasLatest bool) string {
	if user.HomeBook != nil {
		if label := wagerBookLabel(*user.HomeBook); label != "" {
			return label
		}
	}
	if hasLatest && latest.Book != nil {
		if label := wagerBookLabel(*latest.Book); label != "" {
			return label
		}
		return strings.TrimSpace(*latest.Book)
	}
	return ""
}

func wagerBookLabel(raw string) string {
	switch db.NormalizeBook(raw) {
	case "draftkings":
		return "DraftKings"
	case "fanduel":
		return "FanDuel"
	default:
		return ""
	}
}

type straightTicketResult struct {
	Decimal     float64
	FullyQuoted bool
	Key         string
}

// straightTicket returns the straight combined decimal odds of legs, whether
// the wager's book quoted every counting leg at that leg's exact line, and a
// deterministic key identifying the book and every leg (including voided legs)
// with its line.
func (h *slipHandlers) straightTicket(
	ctx context.Context,
	weekID int64,
	legs []db.Leg,
	book string,
) (straightTicketResult, error) {
	bookKey := db.NormalizeBook(book)
	var byGame map[string][]db.Odds
	if bookKey != "" {
		wantGame := make(map[string]bool, len(legs))
		for _, leg := range legs {
			if leg.GameID != nil {
				wantGame[*leg.GameID] = true
			}
		}
		var err error
		byGame, err = h.weekOddsByGame(ctx, weekID, wantGame)
		if err != nil {
			return straightTicketResult{}, err
		}
	}

	sorted := slices.Clone(legs)
	slices.SortFunc(sorted, func(a, b db.Leg) int {
		return cmp.Compare(a.ID, b.ID)
	})
	var keyBuilder strings.Builder
	keyBuilder.WriteString(bookKey)
	for _, leg := range sorted {
		keyBuilder.WriteByte('|')
		keyBuilder.WriteString(strconv.FormatInt(leg.ID, 10))
		keyBuilder.WriteByte(':')
		if leg.Line != nil {
			keyBuilder.WriteString(strconv.FormatFloat(*leg.Line, 'f', -1, 64))
		}
	}

	combinedLegs := make([]parlay.Leg, 0, len(legs))
	counting := 0
	fullyQuoted := bookKey != ""
	for _, leg := range legs {
		price := leg.Odds
		exactMatch := false
		if bookKey != "" && leg.GameID != nil {
			if row, ok := db.MatchBookOdds(leg, byGame[*leg.GameID], bookKey); ok {
				price = row.Price
				exactMatch = db.SameLine(leg.Line, row.Line)
			}
		}
		if leg.Result.Counts() {
			counting++
			if !exactMatch {
				fullyQuoted = false
			}
		}
		combinedLegs = append(combinedLegs, parlay.Leg{
			Decimal: parlay.AmericanToDecimal(price),
			Result:  leg.Result,
		})
	}
	if counting == 0 {
		fullyQuoted = false
	}
	key := ""
	if bookKey != "" {
		key = keyBuilder.String()
	}
	return straightTicketResult{
		Decimal:     parlay.CombinedOdds(combinedLegs),
		FullyQuoted: fullyQuoted,
		Key:         key,
	}, nil
}

func hasSameGameCountingLegs(legs []db.Leg) bool {
	seen := make(map[string]bool, len(legs))
	for _, leg := range legs {
		if !leg.Result.Counts() || leg.GameID == nil {
			continue
		}
		gameID := strings.TrimSpace(*leg.GameID)
		if gameID == "" {
			continue
		}
		if seen[gameID] {
			return true
		}
		seen[gameID] = true
	}
	return false
}

func newSGPHaircutView(book string, enteredAm int, enteredDec, straightDec, boostPct float64) SGPHaircutView {
	hc := parlay.EvaluateSGPHaircut(enteredDec, straightDec, boostPct)
	if !hc.Show {
		return SGPHaircutView{}
	}
	pct := int(math.Round(hc.CutPct))
	enteredStr := analyzer.FormatOddsWithImplied(enteredAm)
	straightStr := analyzer.FormatOddsWithImplied(parlay.DecimalToAmerican(straightDec))
	trimmedBook := strings.TrimSpace(book)
	summary := fmt.Sprintf("Trimmed this SGP by %d%% vs. straight math (%s vs. %s).", pct, enteredStr, straightStr)
	if trimmedBook != "" {
		summary = fmt.Sprintf(
			"%s trimmed this SGP by %d%% vs. straight math (%s vs. %s).",
			trimmedBook,
			pct,
			enteredStr,
			straightStr,
		)
	}
	view := SGPHaircutView{
		Has:     true,
		Summary: summary,
		Tone:    "warning",
	}
	if boostPct > 0 {
		boostStr := formatFloat(boostPct)
		boostedStr := analyzer.FormatOddsWithImplied(hc.BoostedAmerican)
		if hc.BoostCovered {
			view.BoostNote = fmt.Sprintf("Your %s%% boost covered the cut (%s effective).", boostStr, boostedStr)
			view.Tone = "positive"
		} else {
			view.BoostNote = fmt.Sprintf(
				"Even with your %s%% boost, it trails straight math (%s vs. %s).",
				boostStr,
				boostedStr,
				straightStr,
			)
		}
	}
	return view
}

// formatWagerSummary formats a personal wager as a compact trigger label such
// as "$10 @ +118 (46% implied)".
func formatWagerSummary(wager db.Wager) string {
	stake := formatFloat(wager.Stake)
	if wager.Stake != math.Trunc(wager.Stake) {
		stake = fmt.Sprintf("%.2f", wager.Stake)
	}
	if wager.PriceSource == db.WagerPriceUnknown || wager.Odds == 0 {
		return fmt.Sprintf("$%s, price unknown", stake)
	}
	return fmt.Sprintf("$%s @ %s", stake, analyzer.FormatOddsWithImplied(wager.Odds))
}

func (h *slipHandlers) viewerWagerSummary(ctx context.Context, slipID, viewerID int64) (bool, string, error) {
	if h.deps.Store == nil || viewerID <= 0 {
		return false, "", nil
	}
	wager, found, err := h.deps.Store.WagerForUser(ctx, slipID, viewerID)
	if err != nil || !found {
		return false, "", err
	}
	return true, formatWagerSummary(wager), nil
}
