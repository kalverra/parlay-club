package web

import (
	"context"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/progress"
	"github.com/kalverra/parlay-club/internal/record"
)

// RecapLinkView is the slim entry link rendered on week overview and Record
// Book headers when a group has at least one settled week.
type RecapLinkView struct {
	Label string
	Href  string
}

// RecapWeekOption is one settled week in the Weekly Club Recap switcher.
type RecapWeekOption struct {
	ID      int64
	Label   string
	Current bool
}

// RecapPage is the cross-mode Weekly Club Recap screen at GET /recap?week=.
type RecapPage struct {
	Page
	HasGroup  bool
	HasRecap  bool
	GroupName string
	WeekID    int64
	WeekLabel string
	Weeks     []RecapWeekOption
	CoOp      RecapCoOpView
	Versus    RecapVersusView
	PickEm    RecapPickEmView
	Awards    []RecapAwardView
}

// RecapAwardView is one earned Weekly Superlative card.
type RecapAwardView struct {
	Code       string
	Title      string
	Tone       string
	ToneClass  string
	WinnerName string
	StatLine   string
	Detail     string
	SlipID     int64
}

// RecapCoOpView summarizes graded Co-Op slips for the recapped week.
type RecapCoOpView struct {
	Has           bool
	TotalSlips    int
	Record        string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	Slips         []RecapCoOpSlipView
}

// RecapCoOpSlipView is one settled Co-Op slip row inside the weekly recap.
type RecapCoOpSlipView struct {
	SlipID              int64
	Name                string
	Result              string
	ResultClass         string
	CombinedOdds        string
	CombinedPriceChance PriceChanceView
	CutShort            string
	ProcessOutcome      ProcessOutcomeView
	Autopsy             progress.SweatAutopsy
}

// RecapVersusView summarizes graded Versus matches for the recapped week.
type RecapVersusView struct {
	Has             bool
	TotalMatches    int
	GroupBeatsHouse int
	HouseWins       int
	TotalCashers    int
	Matches         []RecapVersusMatchView
}

// RecapVersusMatchView is one settled Versus match row inside the weekly recap.
type RecapVersusMatchView struct {
	SlipID             int64
	Name               string
	RulesSummary       string
	WinnerName         string
	WinnerIsHouse      bool
	WinningOdds        string
	WinningPriceChance PriceChanceView
	CasherCount        int
	EnteredCount       int
	HouseWon           bool
}

// RecapPickEmView summarizes decided Pick-Em picks for the recapped week.
type RecapPickEmView struct {
	Has        bool
	TotalPicks int
	Record     string
	HitPct     string
	TopPickers string
	TopRecord  string
}

func parseRequestedWeekID(w http.ResponseWriter, r *http.Request) (int64, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("week"))
	if raw == "" {
		return 0, true
	}
	id, err := strconv.ParseInt(raw, 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "invalid week", http.StatusBadRequest)
		return 0, false
	}
	return id, true
}

func (h *slipHandlers) latestRecapLink(ctx context.Context, groupID int64) (*RecapLinkView, error) {
	if h.deps.Store == nil {
		return nil, nil
	}
	settled, err := h.deps.Store.SettledWeeksForGroup(ctx, groupID)
	if err != nil {
		return nil, err
	}
	if len(settled) == 0 {
		return nil, nil
	}
	latest := settled[0]
	return &RecapLinkView{
		Label: weekLabel(latest) + " Recap",
		Href:  fmt.Sprintf("/recap?week=%d", latest.ID),
	}, nil
}

// weeklyRecap renders the active group's cross-mode Weekly Club Recap at
// GET /recap?week=. It reads SQLite and cached replay grades only and never
// triggers metered syncs.
func (h *slipHandlers) weeklyRecap(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	page := h.pageWithTab(r, "Weekly Recap", TabRecord)
	page.Back = backLink("/record")
	recSvc := h.recordService()
	if recSvc == nil {
		h.renderPageCtx(ctx, w, "recap", RecapPage{Page: page})
		return
	}

	group, ok := h.group(ctx)
	if !ok {
		h.renderPageCtx(ctx, w, "recap", RecapPage{Page: page})
		return
	}

	requestedWeekID, ok := parseRequestedWeekID(w, r)
	if !ok {
		return
	}

	dbStart := time.Now()
	recap, err := recSvc.LoadWeeklyRecap(ctx, group.ID, requestedWeekID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	if requestedWeekID > 0 && recap.Week.ID == 0 {
		http.NotFound(w, r)
		return
	}

	if len(recap.SettledWeeks) == 0 || recap.Week.ID == 0 {
		h.renderPageCtx(ctx, w, "recap", RecapPage{
			Page:      page,
			HasGroup:  true,
			GroupName: group.Name,
		})
		return
	}

	page.Title = weekLabel(recap.Week) + " Recap"
	page.WeekLabel = weekLabel(recap.Week)
	h.renderPageCtx(ctx, w, "recap", buildRecapPage(page, group, recap))
}

func buildRecapPage(page Page, group db.Group, recap record.WeeklyRecap) RecapPage {
	weeks := make([]RecapWeekOption, 0, len(recap.SettledWeeks))
	for _, wk := range recap.SettledWeeks {
		weeks = append(weeks, RecapWeekOption{
			ID:      wk.ID,
			Label:   weekLabel(wk),
			Current: wk.ID == recap.Week.ID,
		})
	}

	unitsPos, unitsNeg := unitsSignFlags(recap.CoOp.UnitsPL)
	coopSlips := make([]RecapCoOpSlipView, 0, len(recap.CoOp.Slips))
	for _, s := range recap.CoOp.Slips {
		oddsStr := ""
		var combinedPrice PriceChanceView
		if s.CombinedOdds != 0 {
			oddsStr = formatOdds(s.CombinedOdds)
			combinedPrice = priceChanceFromPrice(s.CombinedOdds)
			combinedPrice.Class = "text-surface-ink-muted"
			combinedPrice.PriceClass = "ui-odds"
		}
		cutShort := ""
		if s.Checked {
			cutShort = analyzer.CutShort(s.CutShare)
		}
		coopSlips = append(coopSlips, RecapCoOpSlipView{
			SlipID:              s.Slip.ID,
			Name:                s.Slip.Name,
			Result:              string(s.Slip.Result),
			ResultClass:         recapResultClass(s.Slip.Result),
			CombinedOdds:        oddsStr,
			CombinedPriceChance: combinedPrice,
			CutShort:            cutShort,
			ProcessOutcome:      newProcessOutcomeView(s.ProcessOutcome),
			Autopsy:             s.Autopsy,
		})
	}

	versusMatches := make([]RecapVersusMatchView, 0, len(recap.Versus.Matches))
	for _, m := range recap.Versus.Matches {
		winningOdds := ""
		var winningPrice PriceChanceView
		if m.WinningOdds != 0 {
			winningOdds = formatOdds(m.WinningOdds)
			winningPrice = priceChanceFromPrice(m.WinningOdds)
			winningPrice.Class = "text-xs text-surface-ink-muted"
			winningPrice.PriceClass = "ui-odds"
		}
		versusMatches = append(versusMatches, RecapVersusMatchView{
			SlipID:             m.Slip.ID,
			Name:               m.Slip.Name,
			RulesSummary:       m.RulesSummary,
			WinnerName:         m.WinnerName,
			WinnerIsHouse:      m.WinnerIsHouse,
			WinningOdds:        winningOdds,
			WinningPriceChance: winningPrice,
			CasherCount:        m.CasherCount,
			EnteredCount:       m.EnteredCount,
			HouseWon:           m.HouseWon,
		})
	}

	pickEm := RecapPickEmView{
		Has:        recap.PickEm.TotalPicks > 0,
		TotalPicks: recap.PickEm.TotalPicks,
		Record:     formatRecordWLP(recap.PickEm.Wins, recap.PickEm.Losses, recap.PickEm.Pushes),
		HitPct:     fmt.Sprintf("%.1f%%", recap.PickEm.HitPct),
		TopPickers: strings.Join(recap.PickEm.TopPickers, ", "),
	}
	if recap.PickEm.TopDecided > 0 {
		pickEm.TopRecord = fmt.Sprintf("%d-%d", recap.PickEm.TopWins, recap.PickEm.TopDecided-recap.PickEm.TopWins)
	}

	awards := make([]RecapAwardView, 0, len(recap.Awards))
	for _, a := range recap.Awards {
		awards = append(awards, RecapAwardView{
			Code:       string(a.Code),
			Title:      a.Title,
			Tone:       a.Tone,
			ToneClass:  recapAwardToneClass(a.Tone),
			WinnerName: a.WinnerName,
			StatLine:   a.StatLine,
			Detail:     a.Detail,
			SlipID:     a.SlipID,
		})
	}

	return RecapPage{
		Page:      page,
		HasGroup:  true,
		HasRecap:  true,
		GroupName: group.Name,
		WeekID:    recap.Week.ID,
		WeekLabel: weekLabel(recap.Week),
		Weeks:     weeks,
		CoOp: RecapCoOpView{
			Has:           recap.CoOp.TotalSlips > 0,
			TotalSlips:    recap.CoOp.TotalSlips,
			Record:        formatRecordWLP(recap.CoOp.Wins, recap.CoOp.Losses, recap.CoOp.Pushes),
			UnitsPL:       formatUnits(recap.CoOp.UnitsPL),
			UnitsPositive: unitsPos,
			UnitsNegative: unitsNeg,
			Slips:         coopSlips,
		},
		Versus: RecapVersusView{
			Has:             recap.Versus.TotalMatches > 0,
			TotalMatches:    recap.Versus.TotalMatches,
			GroupBeatsHouse: recap.Versus.GroupBeatsHouse,
			HouseWins:       recap.Versus.HouseWins,
			TotalCashers:    recap.Versus.TotalCashers,
			Matches:         versusMatches,
		},
		PickEm: pickEm,
		Awards: awards,
	}
}

func recapResultClass(result parlay.Result) string {
	switch result {
	case parlay.Won:
		return "border-positive bg-positive-soft text-positive-ink"
	case parlay.Lost:
		return "border-danger bg-danger-soft text-danger-ink"
	case parlay.Push:
		return "border-warning bg-warning-soft text-warning-ink"
	default:
		return "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	}
}

func recapAwardToneClass(tone string) string {
	switch tone {
	case "praise":
		return "border-positive bg-positive-soft text-positive-ink"
	case "wild":
		return "border-warning bg-warning-soft text-warning-ink"
	case "roast":
		return "border-danger bg-danger-soft text-danger-ink"
	default:
		return "border-line-strong bg-surface-2 text-surface-2-ink-muted"
	}
}
