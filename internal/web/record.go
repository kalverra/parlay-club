package web

import (
	"context"
	"fmt"
	"math"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/slips"
)

const (
	recordModeParlays = "parlays"
	recordModeVersus  = "versus"
	recordModePickEm  = "pickem"
)

// RecordPage is the season Record Book screen.
type RecordPage struct {
	Page
	Mode               string
	IsVersus           bool
	HasVersus          bool
	Versus             VersusRecordView
	IsPickEm           bool
	HasPickEm          bool
	PickEm             PickEmRecordView
	GroupName          string
	Period             record.Period
	Seasons            []SeasonOption
	CoOpHref           string
	VersusHref         string
	PickEmHref         string
	HasGroup           bool
	HasSlips           bool
	LatestRecap        *RecapLinkView
	Record             string
	Wins               int
	Losses             int
	Pushes             int
	TotalSlips         int
	UnitsPL            string
	UnitsPositive      bool
	UnitsNegative      bool
	LongestWin         int
	LongestLoss        int
	Leaderboard        []RecordMemberView
	Transparency       RecordTransparencyView
	Slips              []RecordSlipView
	UnitsCurveChart    RecordCurveChartView
	ProcessMatrixChart RecordMatrixChartView
	SkillChalkChart    RecordScatterChartView
	VersusTrendChart   RecordCurveChartView
	PickEmTrendChart   RecordCurveChartView
}

// RecordChartPointView is one interactive SVG point on a Record Book chart.
type RecordChartPointView struct {
	X        float64
	Y        float64
	Tone     string
	DotClass string
	Label    string
	LabelX   float64
	LabelY   float64
	Title    string
	Subtitle string
	Href     string
	Marked   bool
}

// RecordCurveChartView is a template-ready chronological trend line chart.
type RecordCurveChartView struct {
	Show        bool
	ViewBox     string
	PathD       string
	AreaPathD   string
	ZeroY       float64
	HasZeroLine bool
	ZeroLabel   string
	AriaLabel   string
	YMaxLabel   string
	YMinLabel   string
	StartLabel  string
	EndLabel    string
	Points      []RecordChartPointView
}

// RecordMatrixChartView is a template-ready Process vs. Outcome 2x2 scatter.
type RecordMatrixChartView struct {
	Show          bool
	ViewBox       string
	DividerX      float64
	DividerY      float64
	CleanHits     int
	ToughBeats    int
	TotalBailouts int
	BookDonations int
	Points        []RecordChartPointView
}

// RecordScatterChartView is a template-ready Skill vs. Chalk member scatter.
type RecordScatterChartView struct {
	Show        bool
	ViewBox     string
	BreakEvenX1 float64
	BreakEvenY1 float64
	BreakEvenX2 float64
	BreakEvenY2 float64
	XMinLabel   string
	XMaxLabel   string
	YMinLabel   string
	YMaxLabel   string
	Points      []RecordChartPointView
}

// PickEmRecordView holds the Pick-Em season Record Book section rendered when
// GET /record?mode=pickem is active.
type PickEmRecordView struct {
	Record      string
	TotalPicks  int
	WinPct      string
	WeeksPlayed int
	Members     int
	Leaderboard []PickEmMemberView
	WeeklyRows  []PickEmWeekView
}

// PickEmMemberView is one member's row on the Pick-Em leaderboard or profile.
type PickEmMemberView struct {
	UserID      int64
	Rank        int
	Name        string
	Href        string
	Avatar      User
	Record      string
	TotalPicks  int
	Decided     int
	WinPct      string
	Qualified   bool
	WeeksPlayed int
	Streak      string
	StreakPos   bool
	StreakNeg   bool
	LongestWin  int
	LongestLoss int
}

// PickEmWeekView is one week's Pick-Em breakdown across group members.
type PickEmWeekView struct {
	Label      string
	Record     string
	WinPct     string
	TopPickers string
	Members    []PickEmWeekMemberView
}

// PickEmWeekMemberView is one member's graded record in a single Pick-Em week.
type PickEmWeekMemberView struct {
	UserID    int64
	Name      string
	Href      string
	Record    string
	TopPicker bool
}

// PickEmMemberWeekView groups one member's graded Pick-Em picks for a week.
type PickEmMemberWeekView struct {
	Label  string
	Record string
	WinPct string
	Picks  []PickEmMemberPickView
}

// PickEmMemberPickView is one graded Pick-Em pick in a member's pick history.
type PickEmMemberPickView struct {
	GameID       string
	AwayTeam     string
	HomeTeam     string
	AwayLogo     string
	HomeLogo     string
	HasGame      bool
	HasScore     bool
	AwayScore    *int
	HomeScore    *int
	KickoffISO   string
	KickoffLabel string
	PickedTeam   string
	PickedAway   bool
	PickedHome   bool
	Result       string
	ResultClass  string
}

// RecordTransparencyView is the "How the grades held up" section on GET /record.
type RecordTransparencyView struct {
	HasData        bool
	LowSample      bool
	GradedSlips    int
	DecidedLegs    int
	ParlayGrades   []RecordTransparencyGradeView
	PriceTags      []RecordTransparencyPriceView
	HitChanceBands []RecordTransparencyBandView
	HasLinter      bool
	LinterBuckets  []RecordTransparencyLinterView
}

// RecordTransparencyGradeView summarizes one Parlay grade row in the transparency section.
type RecordTransparencyGradeView struct {
	Grade         string
	GradeClass    string
	Slips         int
	Record        string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	AvgHold       string
	CleanHits     int
	ToughBeats    int
	TotalBailouts int
	BookDonations int
}

// RecordTransparencyPriceView summarizes one Price tag row in the transparency section.
type RecordTransparencyPriceView struct {
	Tag           string
	TagClass      string
	DecidedLegs   int
	Record        string
	HitPct        string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	ROIPct        string
	ROIPositive   bool
	ROINegative   bool
	AvgOdds       string
}

// RecordTransparencyBandView summarizes one Hit-chance calibration bucket.
type RecordTransparencyBandView struct {
	Label          string
	DecidedLegs    int
	Record         string
	ExpectedHitPct string
	ActualHitPct   string
}

// RecordTransparencyLinterView summarizes one construction-linter bucket.
type RecordTransparencyLinterView struct {
	Label         string
	ToneClass     string
	Slips         int
	Record        string
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
}

// RecordSlipView is one graded slip in the Record Book's season slip list.
type RecordSlipView struct {
	SlipID         int64
	WeekLabel      string
	SlipName       string
	Mode           ModePresentation
	UnitsPL        string
	Result         string
	ResultClass    string
	Grade          string
	GradeClass     string
	ProcessOutcome ProcessOutcomeView
}

// SeasonOption is one season in the Record Book season selector.
type SeasonOption struct {
	Year    int
	Current bool
}

// RecordMemberView is one member's row on the Record Book leaderboard.
type RecordMemberView struct {
	UserID          int64
	Rank            int
	Name            string
	Href            string
	Avatar          User
	LegsRecord      string
	TotalLegs       int
	DecidedLegs     int
	HitPct          string
	ImpliedLift     string
	Qualified       bool
	AvgLegOdds      string
	TerroristCount  int
	ParlayTerrorist bool
	WagerCount      int
	DollarPL        string
	DollarPositive  bool
	DollarNegative  bool
	Tags            []RecordTagView
}

// RecordTagView is one earned Record Book tag rendered on a member row or profile.
type RecordTagView struct {
	Key         string
	Label       string
	Tone        string
	IsPraise    bool
	Rule        string
	Explanation string
}

// VersusRecordView holds the Versus season Record Book section rendered when
// GET /record?mode=versus is active.
type VersusRecordView struct {
	TotalMatches    int
	GroupBeatsHouse int
	HouseWins       int
	TotalCashers    int
	Leaderboard     []VersusRecordMemberView
	Slips           []VersusRecordSlipView
}

// VersusRecordMemberView is one member's row on the Versus leaderboard or profile.
type VersusRecordMemberView struct {
	UserID         int64
	Rank           int
	Name           string
	Href           string
	Avatar         User
	MatchesEntered int
	Crowns         int
	Cashes         int
	Podiums        int
	LegsRecord     string
	AvgLegsHit     string
	UnitsPL        string
	UnitsPositive  bool
	UnitsNegative  bool
	WagerCount     int
	DollarPL       string
	DollarPositive bool
	DollarNegative bool
}

// VersusRecordSlipView is one graded Versus slip in the season match list.
type VersusRecordSlipView struct {
	SlipID        int64
	WeekLabel     string
	SlipName      string
	Mode          ModePresentation
	RulesSummary  string
	WinnerName    string
	WinnerIsHouse bool
	HouseWon      bool
	EnteredCount  int
	CasherCount   int
	OutcomeStamp  string
	OutcomeClass  string
	Podium        []VersusRecordPodiumPillView
}

// VersusRecordPodiumPillView is one compact podium badge on a Versus slip row.
type VersusRecordPodiumPillView struct {
	Rank    int
	Name    string
	IsHouse bool
	UserID  int64
	Class   string
}

// VersusMemberMatchView is one graded Versus match in a member's season history.
type VersusMemberMatchView struct {
	SlipID       int64
	WeekLabel    string
	SlipName     string
	RulesSummary string
	Rank         int
	StatusLabel  string
	StatusClass  string
	LegsHit      int
	LegsTotal    int
	CombinedOdds string
	HitOdds      string
	Legs         []VersusMemberLegView
}

// VersusMemberLegView is one leg inside a member's Versus match history card.
type VersusMemberLegView struct {
	Selection   string
	MarketLabel string
	Odds        string
	Result      string
	ResultClass string
}

// RecordMemberPage is the member bet history screen at GET /record/members/{id}.
type RecordMemberPage struct {
	Page
	Mode          string
	IsVersus      bool
	IsPickEm      bool
	GroupName     string
	Period        record.Period
	Seasons       []SeasonOption
	CoOpHref      string
	VersusHref    string
	PickEmHref    string
	HasGroup      bool
	Member        RecordMemberView
	Bets          []RecordMemberBetView
	VersusMember  VersusRecordMemberView
	VersusMatches []VersusMemberMatchView
	PickEmMember  PickEmMemberView
	PickEmWeeks   []PickEmMemberWeekView
	TrendChart    RecordCurveChartView
}

// RecordMemberBetView is one graded leg in a member's season bet history.
type RecordMemberBetView struct {
	WeekLabel          string
	SlipID             int64
	SlipName           string
	SlipResult         string
	SlipResultClass    string
	SlipGrade          string
	SlipGradeClass     string
	SlipProcessOutcome ProcessOutcomeView
	Selection          string
	MarketLabel        string
	Odds               string
	Grade              string
	GradeClass         string
	Result             string
	ResultClass        string
	SoleKiller         bool
	NetVotes           int
	NetVotesText       string
	NetVotesPositive   bool
	NetVotesNegative   bool
}

func (h *slipHandlers) recordService() *record.Service {
	if h.deps.Record != nil {
		return h.deps.Record
	}
	if h.deps.Store == nil {
		return nil
	}
	return record.New(h.deps.Store, h.deps.ReplayCache, h.deps.Logger)
}

// RecordBookHref builds a Record Book link that keeps only a known mode and a
// period. The default parlays mode and all-time period are omitted, so every
// caller builds the same canonical URL.
func RecordBookHref(mode string, period record.Period) string {
	return "/record" + recordQuery(mode, period)
}

func recordMemberHref(userID int64, mode string, period record.Period) string {
	return fmt.Sprintf("/record/members/%d", userID) + recordQuery(mode, period)
}

func recordQuery(mode string, period record.Period) string {
	values := url.Values{}
	switch mode = strings.ToLower(strings.TrimSpace(mode)); mode {
	case recordModeVersus, recordModePickEm:
		values.Set("mode", mode)
	}
	if period.Season > 0 {
		values.Set("season", strconv.Itoa(period.Season))
	}
	if len(values) == 0 {
		return ""
	}
	return "?" + values.Encode()
}

func parseRequestedPeriod(w http.ResponseWriter, r *http.Request) (record.Period, bool) {
	raw := strings.TrimSpace(r.URL.Query().Get("season"))
	if raw == "" {
		return record.Period{}, true
	}
	season, err := strconv.Atoi(raw)
	if err != nil || season <= 0 {
		http.Error(w, "invalid season", http.StatusBadRequest)
		return record.Period{}, false
	}
	return record.Period{Season: season}, true
}

func recordPageHrefs(userID int64, period record.Period) (coop, versus, pickem string) {
	href := func(m string) string {
		if userID > 0 {
			return recordMemberHref(userID, m, period)
		}
		return RecordBookHref(m, period)
	}
	return href(recordModeParlays), href(recordModeVersus), href(recordModePickEm)
}

func resolveRecordMode(r *http.Request) string {
	switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("mode"))) {
	case recordModeVersus:
		return recordModeVersus
	case recordModePickEm:
		return recordModePickEm
	default:
		return recordModeParlays
	}
}

// recordBook renders the active group's season Record Book at GET /record?season=.
// Pass ?mode=versus for Versus standings or ?mode=pickem for straight-up Pick-Em standings.
func (h *slipHandlers) recordBook(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	mode := resolveRecordMode(r)
	isVersus := mode == recordModeVersus
	isPickEm := mode == recordModePickEm
	page := h.pageWithTab(r, "Record Book", TabRecord)
	recSvc := h.recordService()
	if recSvc == nil {
		h.renderPageCtx(ctx, w, "record", RecordPage{Page: page, Mode: mode, IsVersus: isVersus, IsPickEm: isPickEm})
		return
	}

	group, ok := h.group(ctx)
	if !ok {
		h.renderPageCtx(ctx, w, "record", RecordPage{Page: page, Mode: mode, IsVersus: isVersus, IsPickEm: isPickEm})
		return
	}

	period, ok := parseRequestedPeriod(w, r)
	if !ok {
		return
	}

	dbStart := time.Now()
	latestRecap, err := h.latestRecapLink(ctx, group.ID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	if isVersus {
		dbStart = time.Now()
		report, err := recSvc.LoadVersusSeason(ctx, group.ID, period)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.serverError(w, err)
			return
		}
		data := buildVersusRecordPage(page, group, report)
		data.LatestRecap = latestRecap
		h.renderPageCtx(ctx, w, "record", data)
		return
	}

	if isPickEm {
		dbStart = time.Now()
		report, err := recSvc.LoadPickEmSeason(ctx, group.ID, period)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.serverError(w, err)
			return
		}
		data := buildPickEmRecordPage(page, group, report)
		data.LatestRecap = latestRecap
		h.renderPageCtx(ctx, w, "record", data)
		return
	}

	dbStart = time.Now()
	report, err := recSvc.LoadSeason(ctx, group.ID, period)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	slipModes, err := h.recordSlipModes(ctx, group.ID, report.Slips)
	if err != nil {
		h.serverError(w, err)
		return
	}
	data := buildRecordPage(page, group, report, slipModes)
	data.Mode = mode
	data.LatestRecap = latestRecap
	h.renderPageCtx(ctx, w, "record", data)
}

// recordSlipModes derives each graded Co-Op slip's display mode from the
// active group membership and the slip's own member list.
func (h *slipHandlers) recordSlipModes(
	ctx context.Context,
	groupID int64,
	entries []record.SlipEntry,
) (map[int64]ModePresentation, error) {
	if h.deps.Store == nil || len(entries) == 0 {
		return nil, nil
	}
	dbStart := time.Now()
	members, err := h.deps.Store.Members(ctx, groupID)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		return nil, err
	}
	slipIDs := make([]int64, len(entries))
	for i, entry := range entries {
		slipIDs[i] = entry.Slip.ID
	}
	counts, err := h.slipMemberCounts(ctx, slipIDs)
	if err != nil {
		return nil, err
	}
	modes := make(map[int64]ModePresentation, len(entries))
	for _, entry := range entries {
		displayMode := slips.EffectiveDisplayMode(entry.Slip, len(members), counts[entry.Slip.ID])
		modes[entry.Slip.ID] = modePresentation(displayMode)
	}
	return modes, nil
}

// recordMember renders one group member's season summary, tags, and newest-first
// graded leg history (or Versus match history / Pick-Em pick history when
// ?mode=versus or ?mode=pickem) at GET /record/members/{id}?season=.
func (h *slipHandlers) recordMember(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	userID, ok := parseID(r.PathValue("id"))
	if !ok {
		http.Error(w, "invalid member id", http.StatusBadRequest)
		return
	}
	recSvc := h.recordService()
	if recSvc == nil {
		http.NotFound(w, r)
		return
	}

	group, ok := h.group(ctx)
	if !ok {
		http.NotFound(w, r)
		return
	}

	period, ok := parseRequestedPeriod(w, r)
	if !ok {
		return
	}

	mode := resolveRecordMode(r)
	if mode == recordModeVersus {
		dbStart := time.Now()
		report, err := recSvc.LoadVersusSeason(ctx, group.ID, period)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.serverError(w, err)
			return
		}
		targetUser, found := report.UserByID(userID)
		if !found {
			http.NotFound(w, r)
			return
		}
		page := h.pageWithTab(r, targetUser.Name+" · Versus Record", TabRecord)
		page.Back = backLink(RecordBookHref(mode, report.Period))
		h.renderPageCtx(ctx, w, "record-member", buildVersusRecordMemberPage(page, group, targetUser, report))
		return
	}

	if mode == recordModePickEm {
		dbStart := time.Now()
		report, err := recSvc.LoadPickEmSeason(ctx, group.ID, period)
		AddDBTiming(ctx, time.Since(dbStart))
		if err != nil {
			h.serverError(w, err)
			return
		}
		targetUser, found := report.UserByID(userID)
		if !found {
			http.NotFound(w, r)
			return
		}
		page := h.pageWithTab(r, targetUser.Name+" · Pick-Em Record", TabRecord)
		page.Back = backLink(RecordBookHref(mode, report.Period))
		h.renderPageCtx(ctx, w, "record-member", buildPickEmRecordMemberPage(page, group, targetUser, report))
		return
	}

	dbStart := time.Now()
	report, err := recSvc.LoadSeason(ctx, group.ID, period)
	AddDBTiming(ctx, time.Since(dbStart))
	if err != nil {
		h.serverError(w, err)
		return
	}

	targetUser, found := report.UserByID(userID)
	if !found {
		http.NotFound(w, r)
		return
	}

	page := h.pageWithTab(r, targetUser.Name+" · Record Book", TabRecord)
	page.Back = backLink(RecordBookHref(mode, report.Period))
	data := buildRecordMemberPage(page, group, targetUser, report)
	data.Mode = mode
	h.renderPageCtx(ctx, w, "record-member", data)
}

func buildRecordPage(
	page Page,
	group db.Group,
	report record.SeasonReport,
	slipModes map[int64]ModePresentation,
) RecordPage {
	period := report.Period
	coop, versus, pickem := recordPageHrefs(0, period)
	return RecordPage{
		Page:          page,
		GroupName:     group.Name,
		Period:        period,
		Seasons:       buildSeasonOptions(report.AllSeasons, period),
		CoOpHref:      coop,
		VersusHref:    versus,
		PickEmHref:    pickem,
		HasGroup:      true,
		HasSlips:      report.Book.TotalSlips > 0,
		Record:        fmt.Sprintf("%d-%d-%d", report.Book.Wins, report.Book.Losses, report.Book.Pushes),
		Wins:          report.Book.Wins,
		Losses:        report.Book.Losses,
		Pushes:        report.Book.Pushes,
		TotalSlips:    report.Book.TotalSlips,
		UnitsPL:       formatUnits(report.Book.UnitsPL),
		UnitsPositive: report.Book.UnitsPL > 0.005,
		UnitsNegative: report.Book.UnitsPL < -0.005,
		LongestWin:    report.Book.LongestWin,
		LongestLoss:   report.Book.LongestLoss,
		Leaderboard:   buildLeaderboardViews(report.Users, report.Book, recordModeParlays, period),
		Transparency:  buildRecordTransparencyView(report.Transparency),
		Slips:         buildRecordSlips(report.Slips, slipModes, period),
		UnitsCurveChart: buildCurveChartView(
			record.BuildUnitsCurve(report.Slips, period),
			"0u",
			"Season cumulative Units P/L curve",
		),
		ProcessMatrixChart: buildMatrixChartView(record.BuildProcessMatrix(report.Slips, period)),
		SkillChalkChart: buildScatterChartView(
			record.BuildSkillChalkScatter(report.Book.Leaderboard, period),
		),
	}
}

func buildCurveChartView(c record.CurveChart, zeroLabel, ariaLabel string) RecordCurveChartView {
	if !c.Show {
		return RecordCurveChartView{}
	}
	return RecordCurveChartView{
		Show:        true,
		ViewBox:     c.ViewBox,
		PathD:       c.PathD,
		AreaPathD:   c.AreaPathD,
		ZeroY:       c.ZeroY,
		HasZeroLine: c.HasZeroLine,
		ZeroLabel:   zeroLabel,
		AriaLabel:   ariaLabel,
		YMaxLabel:   c.YMaxLabel,
		YMinLabel:   c.YMinLabel,
		StartLabel:  c.StartLabel,
		EndLabel:    c.EndLabel,
		Points:      buildChartPointViews(c.Points),
	}
}

func buildMatrixChartView(c record.MatrixChart) RecordMatrixChartView {
	if !c.Show {
		return RecordMatrixChartView{}
	}
	return RecordMatrixChartView{
		Show:          true,
		ViewBox:       c.ViewBox,
		DividerX:      c.DividerX,
		DividerY:      c.DividerY,
		CleanHits:     c.CleanHits,
		ToughBeats:    c.ToughBeats,
		TotalBailouts: c.TotalBailouts,
		BookDonations: c.BookDonations,
		Points:        buildChartPointViews(c.Points),
	}
}

func buildScatterChartView(c record.ScatterChart) RecordScatterChartView {
	if !c.Show {
		return RecordScatterChartView{}
	}
	return RecordScatterChartView{
		Show:        true,
		ViewBox:     c.ViewBox,
		BreakEvenX1: c.BreakEvenX1,
		BreakEvenY1: c.BreakEvenY1,
		BreakEvenX2: c.BreakEvenX2,
		BreakEvenY2: c.BreakEvenY2,
		XMinLabel:   c.XMinLabel,
		XMaxLabel:   c.XMaxLabel,
		YMinLabel:   c.YMinLabel,
		YMaxLabel:   c.YMaxLabel,
		Points:      buildChartPointViews(c.Points),
	}
}

func buildChartPointViews(points []record.ChartPoint) []RecordChartPointView {
	views := make([]RecordChartPointView, 0, len(points))
	for _, p := range points {
		views = append(views, RecordChartPointView{
			X:        p.X,
			Y:        p.Y,
			Tone:     p.Tone,
			DotClass: chartDotClass(p.Tone),
			Label:    p.Label,
			LabelX:   p.X + p.LabelDX,
			LabelY:   p.Y + p.LabelDY,
			Title:    p.Title,
			Subtitle: p.Subtitle,
			Href:     p.Href,
			Marked:   p.Marked,
		})
	}
	return views
}

func chartDotClass(tone string) string {
	switch tone {
	case "positive":
		return "fill-positive stroke-surface"
	case "danger":
		return "fill-danger stroke-surface"
	case "warning":
		return "fill-warning stroke-surface"
	case "accent":
		return "fill-accent stroke-surface"
	default:
		return "fill-ink-muted stroke-surface"
	}
}

func buildRecordTransparencyView(summary record.TransparencySummary) RecordTransparencyView {
	if !summary.HasData() {
		return RecordTransparencyView{}
	}

	parlayGrades := make([]RecordTransparencyGradeView, 0, len(summary.ParlayGrades))
	for _, row := range summary.ParlayGrades {
		pos, neg := unitsSignFlags(row.UnitsPL)
		parlayGrades = append(parlayGrades, RecordTransparencyGradeView{
			Grade:         row.Grade,
			GradeClass:    gradeClass(row.Grade),
			Slips:         row.Slips,
			Record:        formatRecordWLP(row.Wins, row.Losses, row.Pushes),
			UnitsPL:       formatUnits(row.UnitsPL),
			UnitsPositive: pos,
			UnitsNegative: neg,
			AvgHold:       formatPctPtr(row.AvgTicketHoldPct, false),
			CleanHits:     row.ProcessOutcome.CleanHits,
			ToughBeats:    row.ProcessOutcome.ToughBeats,
			TotalBailouts: row.ProcessOutcome.TotalBailouts,
			BookDonations: row.ProcessOutcome.BookDonations,
		})
	}

	priceTags := make([]RecordTransparencyPriceView, 0, len(summary.PriceTags))
	for _, row := range summary.PriceTags {
		uPos, uNeg := unitsSignFlags(row.UnitsPL)
		var rPos, rNeg bool
		if row.ROIPct != nil {
			rPos = *row.ROIPct > 0.05
			rNeg = *row.ROIPct < -0.05
		}
		avgOdds := "–"
		if row.AvgOdds != 0 {
			avgOdds = formatOdds(row.AvgOdds)
		}
		priceTags = append(priceTags, RecordTransparencyPriceView{
			Tag:           string(row.Tag),
			TagClass:      priceTagClass(row.Tag),
			DecidedLegs:   row.DecidedLegs,
			Record:        formatRecordWLP(row.WonLegs, row.LostLegs, 0),
			HitPct:        formatPctPtr(row.HitPct, false),
			UnitsPL:       formatUnits(row.UnitsPL),
			UnitsPositive: uPos,
			UnitsNegative: uNeg,
			ROIPct:        formatPctPtr(row.ROIPct, true),
			ROIPositive:   rPos,
			ROINegative:   rNeg,
			AvgOdds:       avgOdds,
		})
	}

	bands := make([]RecordTransparencyBandView, 0, len(summary.HitChanceBands))
	for _, row := range summary.HitChanceBands {
		bands = append(bands, RecordTransparencyBandView{
			Label:          row.Label,
			DecidedLegs:    row.DecidedLegs,
			Record:         formatRecordWLP(row.WonLegs, row.LostLegs, 0),
			ExpectedHitPct: formatPctPtr(row.ExpectedHitPct, false),
			ActualHitPct:   formatPctPtr(row.ActualHitPct, false),
		})
	}

	linterSpecs := []struct {
		label     string
		toneClass string
		bucket    record.LinterBucket
	}{
		{"With Red warnings", "lint-red", summary.Linter.RedSlips},
		{"Clean builds", "grade-neutral", summary.Linter.CleanSlips},
		{"With Green stacks", "lint-green", summary.Linter.GreenSlips},
	}
	var linterBuckets []RecordTransparencyLinterView
	hasLinter := false
	for _, spec := range linterSpecs {
		if spec.bucket.Slips > 0 {
			hasLinter = true
		}
		pos, neg := unitsSignFlags(spec.bucket.UnitsPL)
		linterBuckets = append(linterBuckets, RecordTransparencyLinterView{
			Label:         spec.label,
			ToneClass:     spec.toneClass,
			Slips:         spec.bucket.Slips,
			Record:        formatRecordWLP(spec.bucket.Wins, spec.bucket.Losses, spec.bucket.Pushes),
			UnitsPL:       formatUnits(spec.bucket.UnitsPL),
			UnitsPositive: pos,
			UnitsNegative: neg,
		})
	}

	return RecordTransparencyView{
		HasData:        true,
		LowSample:      summary.LowSample,
		GradedSlips:    summary.GradedSlips,
		DecidedLegs:    summary.DecidedLegs,
		ParlayGrades:   parlayGrades,
		PriceTags:      priceTags,
		HitChanceBands: bands,
		HasLinter:      hasLinter,
		LinterBuckets:  linterBuckets,
	}
}

func buildRecordSlips(
	entries []record.SlipEntry,
	slipModes map[int64]ModePresentation,
	period record.Period,
) []RecordSlipView {
	views := make([]RecordSlipView, 0, len(entries))
	for _, entry := range entries {
		var gClass string
		if entry.ParlayGrade != "" {
			gClass = gradeClass(entry.ParlayGrade)
		}
		mode, ok := slipModes[entry.Slip.ID]
		if !ok {
			mode = modePresentation(slips.DisplayModeCoOp)
		}
		views = append(views, RecordSlipView{
			SlipID:         entry.Slip.ID,
			WeekLabel:      recordWeekLabel(entry.Week, period),
			SlipName:       entry.Slip.Name,
			Mode:           mode,
			UnitsPL:        formatUnits(entry.UnitsPL),
			Result:         string(entry.Slip.Result),
			ResultClass:    resultClass(string(entry.Slip.Result)),
			Grade:          entry.ParlayGrade,
			GradeClass:     gClass,
			ProcessOutcome: newProcessOutcomeView(entry.ProcessOutcome),
		})
	}
	return views
}

func buildRecordMemberPage(
	page Page,
	group db.Group,
	targetUser db.User,
	report record.SeasonReport,
) RecordMemberPage {
	period := report.Period
	leaderboard := buildLeaderboardViews(report.Users, report.Book, recordModeParlays, period)
	member := RecordMemberView{
		UserID:     targetUser.ID,
		Name:       targetUser.Name,
		Href:       recordMemberHref(targetUser.ID, recordModeParlays, period),
		Avatar:     NewUser(targetUser),
		LegsRecord: "0-0",
		HitPct:     "–",
		AvgLegOdds: "–",
		DollarPL:   "–",
	}
	for _, row := range leaderboard {
		if row.UserID == targetUser.ID {
			member = row
			break
		}
	}

	coop, versus, pickem := recordPageHrefs(targetUser.ID, period)
	memberBets := report.MemberBets(targetUser.ID)
	return RecordMemberPage{
		Page:       page,
		GroupName:  group.Name,
		Period:     period,
		Seasons:    buildSeasonOptions(report.AllSeasons, period),
		CoOpHref:   coop,
		VersusHref: versus,
		PickEmHref: pickem,
		HasGroup:   true,
		Member:     member,
		Bets:       buildMemberBets(memberBets, period),
		TrendChart: buildCurveChartView(
			record.BuildMemberTrend(record.MemberTrendInput{
				Mode:     recordModeParlays,
				Period:   period,
				CoOpBets: memberBets,
			}),
			"0u",
			"Member Co-Op cumulative flat-unit profit and loss curve",
		),
	}
}

func buildMemberBets(memberBets []record.MemberBet, period record.Period) []RecordMemberBetView {
	bets := make([]RecordMemberBetView, 0, len(memberBets))
	for _, bet := range memberBets {
		var slipGradeClass string
		if bet.SlipGrade != "" {
			slipGradeClass = gradeClass(bet.SlipGrade)
		}
		var gClass string
		if bet.LegGrade != "" {
			gClass = priceTagClass(analyzer.PriceTag(bet.LegGrade))
		}
		var netVotesText string
		if bet.NetVotes != 0 {
			netVotesText = fmt.Sprintf("%+d", bet.NetVotes)
		}

		bets = append(bets, RecordMemberBetView{
			WeekLabel:          recordWeekLabel(bet.Week, period),
			SlipID:             bet.Slip.ID,
			SlipName:           bet.Slip.Name,
			SlipResult:         string(bet.Slip.Result),
			SlipResultClass:    resultClass(string(bet.Slip.Result)),
			SlipGrade:          bet.SlipGrade,
			SlipGradeClass:     slipGradeClass,
			SlipProcessOutcome: newProcessOutcomeView(bet.SlipProcessOutcome),
			Selection:          bet.Leg.Selection,
			MarketLabel:        researchMarketLabel(bet.Leg.MarketType),
			Odds:               formatOdds(bet.Leg.Odds),
			Grade:              bet.LegGrade,
			GradeClass:         gClass,
			Result:             string(bet.Leg.Result),
			ResultClass:        resultClass(string(bet.Leg.Result)),
			SoleKiller:         bet.SoleKiller,
			NetVotes:           bet.NetVotes,
			NetVotesText:       netVotesText,
			NetVotesPositive:   bet.NetVotes > 0,
			NetVotesNegative:   bet.NetVotes < 0,
		})
	}
	return bets
}

func buildSeasonOptions(allSeasons []int, period record.Period) []SeasonOption {
	seasonYears := slices.Clone(allSeasons)
	if period.Season > 0 && !slices.Contains(seasonYears, period.Season) {
		seasonYears = append(seasonYears, period.Season)
		slices.SortFunc(seasonYears, func(a, b int) int { return b - a })
	}
	seasons := make([]SeasonOption, 0, len(seasonYears)+1)
	seasons = append(seasons, SeasonOption{
		Year:    0,
		Current: period.IsAllTime(),
	})
	for _, year := range seasonYears {
		seasons = append(seasons, SeasonOption{
			Year:    year,
			Current: year == period.Season,
		})
	}
	return seasons
}

func buildLeaderboardViews(
	users []db.User,
	book record.Book,
	mode string,
	period record.Period,
) []RecordMemberView {
	userByID := make(map[int64]db.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	leaderboard := make([]RecordMemberView, 0, len(book.Leaderboard))
	for i, row := range book.Leaderboard {
		u, ok := userByID[row.UserID]
		if !ok {
			u = db.User{ID: row.UserID, Name: row.Name, AvatarColor: db.AvatarColor(row.AvatarColor)}
		}
		legsRecord := fmt.Sprintf("%d-%d", row.WonLegs, row.LostLegs)
		if row.PushLegs > 0 {
			legsRecord = fmt.Sprintf("%d-%d-%d", row.WonLegs, row.LostLegs, row.PushLegs)
		}

		hitPct := "–"
		qualified := false
		if row.HitPct != nil {
			hitPct = fmt.Sprintf("%.1f%%", *row.HitPct)
			qualified = true
		}

		impliedLift := ""
		if row.ImpliedLift != nil {
			impliedLift = fmt.Sprintf("%+.1f pts", *row.ImpliedLift)
		}

		avgOdds := "–"
		if row.AvgLegOdds != 0 {
			avgOdds = formatOdds(row.AvgLegOdds)
		}

		dollarPL := "–"
		var dollarPos, dollarNeg bool
		if row.DollarPL != nil {
			dollarPL = formatSignedMoney(*row.DollarPL)
			dollarPos = *row.DollarPL > 0.005
			dollarNeg = *row.DollarPL < -0.005
		}

		tags := make([]RecordTagView, 0, len(row.Tags))
		for _, tag := range row.Tags {
			tags = append(tags, RecordTagView{
				Key:         tag.Key,
				Label:       tag.Label,
				Tone:        string(tag.Tone),
				IsPraise:    tag.Tone == record.TagTonePraise,
				Rule:        tag.Rule,
				Explanation: tag.Explanation,
			})
		}

		leaderboard = append(leaderboard, RecordMemberView{
			UserID:          row.UserID,
			Rank:            i + 1,
			Name:            row.Name,
			Href:            recordMemberHref(row.UserID, mode, period),
			Avatar:          NewUser(u),
			LegsRecord:      legsRecord,
			TotalLegs:       row.TotalLegs,
			DecidedLegs:     row.DecidedLegs,
			HitPct:          hitPct,
			ImpliedLift:     impliedLift,
			Qualified:       qualified,
			AvgLegOdds:      avgOdds,
			TerroristCount:  row.TerroristCount,
			ParlayTerrorist: row.ParlayTerrorist,
			WagerCount:      row.WagerCount,
			DollarPL:        dollarPL,
			DollarPositive:  dollarPos,
			DollarNegative:  dollarNeg,
			Tags:            tags,
		})
	}
	return leaderboard
}

func recordWeekLabel(week db.Week, period record.Period) string {
	var label string
	switch week.SeasonType {
	case 1:
		label = fmt.Sprintf("Preseason Week %d", week.WeekNum)
	case 3:
		switch week.WeekNum {
		case 1:
			label = "Wild Card"
		case 2:
			label = "Divisional"
		case 3:
			label = "Conference"
		case 4, 5:
			label = "Super Bowl"
		default:
			label = fmt.Sprintf("Postseason Week %d", week.WeekNum)
		}
	default:
		label = weekLabel(week)
	}
	if label == "" {
		return ""
	}
	if period.IsAllTime() && week.Season > 0 {
		return fmt.Sprintf("%d · %s", week.Season, label)
	}
	return label
}

func formatRecordWLP(wins, losses, pushes int) string {
	if pushes > 0 {
		return fmt.Sprintf("%d-%d-%d", wins, losses, pushes)
	}
	return fmt.Sprintf("%d-%d", wins, losses)
}

func formatPctPtr(p *float64, signed bool) string {
	if p == nil {
		return "–"
	}
	if signed {
		return fmt.Sprintf("%+.1f%%", *p)
	}
	return fmt.Sprintf("%.1f%%", *p)
}

func unitsSignFlags(units float64) (pos, neg bool) {
	return units > 0.005, units < -0.005
}

func formatUnits(value float64) string {
	if math.Abs(value) < 0.005 {
		return "0.00u"
	}
	return fmt.Sprintf("%+.2fu", value)
}

func buildPickEmRecordPage(
	page Page,
	group db.Group,
	report record.PickEmSeasonReport,
) RecordPage {
	period := report.Period
	coop, versus, pickemHref := recordPageHrefs(0, period)
	view := buildPickEmRecordView(report.Record, report.Users, period)
	return RecordPage{
		Page:       page,
		Mode:       recordModePickEm,
		IsPickEm:   true,
		HasPickEm:  report.Record.GroupTotals.TotalPicks > 0,
		PickEm:     view,
		CoOpHref:   coop,
		VersusHref: versus,
		PickEmHref: pickemHref,
		PickEmTrendChart: buildCurveChartView(
			record.BuildPickEmTrend(report.Record.WeeklyRows, period),
			"50%",
			"Pick-Em weekly group win percentage curve",
		),
		GroupName: group.Name,
		Period:    period,
		Seasons:   buildSeasonOptions(report.AllSeasons, period),
		HasGroup:  true,
	}
}

func buildPickEmRecordView(rec pickem.Record, users []db.User, period record.Period) PickEmRecordView {
	userByID := make(map[int64]db.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	leaderboard := make([]PickEmMemberView, 0, len(rec.Leaderboard))
	for i, row := range rec.Leaderboard {
		u, ok := userByID[row.UserID]
		if !ok {
			u = db.User{ID: row.UserID, Name: row.Name, AvatarColor: db.AvatarColor(row.AvatarColor)}
		}
		leaderboard = append(leaderboard, buildPickEmMemberView(i+1, u, row, period))
	}

	weeklyRows := make([]PickEmWeekView, 0, len(rec.WeeklyRows))
	for _, wk := range rec.WeeklyRows {
		memberRows := make([]PickEmWeekMemberView, 0, len(wk.Members))
		for _, m := range wk.Members {
			memberRows = append(memberRows, PickEmWeekMemberView{
				UserID:    m.UserID,
				Name:      m.Name,
				Href:      recordMemberHref(m.UserID, recordModePickEm, period),
				Record:    formatRecordWLP(m.Wins, m.Losses, m.Pushes),
				TopPicker: m.TopPicker,
			})
		}
		weeklyRows = append(weeklyRows, PickEmWeekView{
			Label:      pickemWeekLabel(wk.Week, wk.Label, period),
			Record:     formatRecordWLP(wk.Totals.Wins, wk.Totals.Losses, wk.Totals.Pushes),
			WinPct:     formatPctPtr(wk.Totals.WinPct, false),
			TopPickers: strings.Join(wk.TopPickers, ", "),
			Members:    memberRows,
		})
	}

	return PickEmRecordView{
		Record:      formatRecordWLP(rec.GroupTotals.Wins, rec.GroupTotals.Losses, rec.GroupTotals.Pushes),
		TotalPicks:  rec.GroupTotals.TotalPicks,
		WinPct:      formatPctPtr(rec.GroupTotals.WinPct, false),
		WeeksPlayed: len(rec.WeeklyRows),
		Members:     len(rec.Leaderboard),
		Leaderboard: leaderboard,
		WeeklyRows:  weeklyRows,
	}
}

func buildPickEmMemberView(rank int, u db.User, row pickem.MemberRow, period record.Period) PickEmMemberView {
	return PickEmMemberView{
		UserID:      row.UserID,
		Rank:        rank,
		Name:        row.Name,
		Href:        recordMemberHref(row.UserID, recordModePickEm, period),
		Avatar:      NewUser(u),
		Record:      formatRecordWLP(row.Wins, row.Losses, row.Pushes),
		TotalPicks:  row.TotalPicks,
		Decided:     row.Decided,
		WinPct:      formatPctPtr(row.WinPct, false),
		Qualified:   row.WinPct != nil,
		WeeksPlayed: row.WeeksPlayed,
		Streak:      formatPickEmStreak(row.CurrentStreak),
		StreakPos:   row.CurrentStreak > 0,
		StreakNeg:   row.CurrentStreak < 0,
		LongestWin:  row.LongestWin,
		LongestLoss: row.LongestLoss,
	}
}

func pickemWeekLabel(week db.Week, label string, period record.Period) string {
	if label == "" {
		return ""
	}
	if period.IsAllTime() && week.Season > 0 {
		return fmt.Sprintf("%d · %s", week.Season, label)
	}
	return label
}

func buildPickEmRecordMemberPage(
	page Page,
	group db.Group,
	targetUser db.User,
	report record.PickEmSeasonReport,
) RecordMemberPage {
	period := report.Period
	memberView := PickEmMemberView{
		UserID: targetUser.ID,
		Name:   targetUser.Name,
		Href:   recordMemberHref(targetUser.ID, recordModePickEm, period),
		Avatar: NewUser(targetUser),
		Record: "0-0",
		WinPct: "–",
		Streak: "–",
	}
	for i, row := range report.Record.Leaderboard {
		if row.UserID == targetUser.ID {
			memberView = buildPickEmMemberView(i+1, targetUser, row, period)
			break
		}
	}

	history := report.Record.MemberHistory[targetUser.ID]
	weeks := make([]PickEmMemberWeekView, 0, len(history))
	for _, wk := range history {
		picks := make([]PickEmMemberPickView, 0, len(wk.Picks))
		for _, item := range wk.Picks {
			pv := PickEmMemberPickView{
				GameID:      item.Pick.GameID,
				HasGame:     item.HasGame,
				PickedTeam:  item.PickedTeam,
				Result:      string(item.Result),
				ResultClass: resultClass(string(item.Result)),
			}
			if item.HasGame {
				pv.AwayTeam = item.Game.AwayTeam
				pv.HomeTeam = item.Game.HomeTeam
				pv.AwayLogo = db.StringValue(item.Game.AwayLogo)
				pv.HomeLogo = db.StringValue(item.Game.HomeLogo)
				pv.AwayScore = item.Game.AwayScore
				pv.HomeScore = item.Game.HomeScore
				pv.HasScore = item.Game.AwayScore != nil && item.Game.HomeScore != nil
				pv.KickoffISO = kickoffISO(item.Game.Kickoff)
				if !item.Game.Kickoff.IsZero() {
					pv.KickoffLabel = item.Game.Kickoff.In(eastern).Format("Mon Jan 2, 3:04 PM") + " ET"
				}
				pv.PickedAway = item.PickedTeam == item.Game.AwayTeam
				pv.PickedHome = item.PickedTeam == item.Game.HomeTeam
			}
			picks = append(picks, pv)
		}
		weeks = append(weeks, PickEmMemberWeekView{
			Label:  pickemWeekLabel(wk.Week, wk.Label, period),
			Record: formatRecordWLP(wk.Totals.Wins, wk.Totals.Losses, wk.Totals.Pushes),
			WinPct: formatPctPtr(wk.Totals.WinPct, false),
			Picks:  picks,
		})
	}

	coop, versus, pickemHref := recordPageHrefs(targetUser.ID, period)
	return RecordMemberPage{
		Page:         page,
		Mode:         recordModePickEm,
		IsPickEm:     true,
		GroupName:    group.Name,
		Period:       period,
		Seasons:      buildSeasonOptions(report.AllSeasons, period),
		CoOpHref:     coop,
		VersusHref:   versus,
		PickEmHref:   pickemHref,
		HasGroup:     true,
		Member:       RecordMemberView{UserID: targetUser.ID, Name: targetUser.Name, Avatar: NewUser(targetUser)},
		PickEmMember: memberView,
		PickEmWeeks:  weeks,
		TrendChart: buildCurveChartView(
			record.BuildMemberTrend(record.MemberTrendInput{
				Mode:        recordModePickEm,
				Period:      period,
				PickEmWeeks: history,
			}),
			"50%",
			"Member Pick-Em weekly win percentage curve",
		),
	}
}

func formatPickEmStreak(streak int) string {
	switch {
	case streak > 0:
		return fmt.Sprintf("W%d", streak)
	case streak < 0:
		return fmt.Sprintf("L%d", -streak)
	default:
		return "–"
	}
}

func buildVersusRecordPage(
	page Page,
	group db.Group,
	report record.VersusSeasonReport,
) RecordPage {
	period := report.Period
	coop, versus, pickemHref := recordPageHrefs(0, period)
	return RecordPage{
		Page:       page,
		Mode:       recordModeVersus,
		IsVersus:   true,
		HasVersus:  report.Book.TotalMatches > 0,
		Versus:     buildVersusRecordView(report.Book, report.Users, period),
		CoOpHref:   coop,
		VersusHref: versus,
		PickEmHref: pickemHref,
		VersusTrendChart: buildCurveChartView(
			record.BuildVersusTrend(report.Book.Slips, period),
			"0",
			"Versus cumulative Club versus House score curve",
		),
		GroupName: group.Name,
		Period:    period,
		Seasons:   buildSeasonOptions(report.AllSeasons, period),
		HasGroup:  true,
	}
}

func buildVersusRecordView(book record.VersusBook, users []db.User, period record.Period) VersusRecordView {
	userByID := make(map[int64]db.User, len(users))
	for _, u := range users {
		userByID[u.ID] = u
	}

	leaderboard := make([]VersusRecordMemberView, 0, len(book.Leaderboard))
	for i, row := range book.Leaderboard {
		u, ok := userByID[row.UserID]
		if !ok {
			u = db.User{ID: row.UserID, Name: row.Name, AvatarColor: db.AvatarColor(row.AvatarColor)}
		}
		leaderboard = append(leaderboard, buildVersusMemberView(i+1, u, row, period))
	}

	slipViews := make([]VersusRecordSlipView, 0, len(book.Slips))
	for _, entry := range book.Slips {
		podium := make([]VersusRecordPodiumPillView, 0, len(entry.Podium))
		for _, p := range entry.Podium {
			class := "border-line bg-surface-2 text-ink-muted"
			switch {
			case p.IsHouse && entry.HouseWon:
				class = "border-danger bg-danger-soft text-danger-ink font-semibold"
			case p.IsHouse:
				class = "border-line-strong bg-surface-2 text-ink font-semibold"
			case p.Status == slips.VersusStatusWon:
				class = "border-positive bg-positive-soft text-positive-ink font-medium"
			}
			podium = append(podium, VersusRecordPodiumPillView{
				Rank:    p.Rank,
				Name:    p.Name,
				IsHouse: p.IsHouse,
				UserID:  p.UserID,
				Class:   class,
			})
		}
		outcomeStamp, outcomeClass := versusOutcomeStamp(entry)
		slipViews = append(slipViews, VersusRecordSlipView{
			SlipID:        entry.Slip.ID,
			WeekLabel:     recordWeekLabel(entry.Week, period),
			SlipName:      entry.Slip.Name,
			Mode:          modePresentation(slips.DisplayModeVersus),
			RulesSummary:  entry.RulesSummary,
			WinnerName:    entry.WinnerName,
			WinnerIsHouse: entry.WinnerIsHouse,
			HouseWon:      entry.HouseWon,
			EnteredCount:  entry.EnteredCount,
			CasherCount:   entry.CasherCount,
			OutcomeStamp:  outcomeStamp,
			OutcomeClass:  outcomeClass,
			Podium:        podium,
		})
	}

	return VersusRecordView{
		TotalMatches:    book.TotalMatches,
		GroupBeatsHouse: book.GroupBeatsHouse,
		HouseWins:       book.HouseWins,
		TotalCashers:    book.TotalCashers,
		Leaderboard:     leaderboard,
		Slips:           slipViews,
	}
}

func versusOutcomeStamp(entry record.VersusSlipEntry) (label, class string) {
	switch {
	case entry.WinnerIsHouse:
		return "HOUSE", resultClass(string(parlay.Lost))
	case entry.CasherCount > 0:
		return fmt.Sprintf("1ST / %d", entry.EnteredCount), resultClass(string(parlay.Won))
	case entry.EnteredCount > 0:
		return "PUSH", resultClass(string(parlay.Push))
	default:
		return "HOUSE", resultClass(string(parlay.Lost))
	}
}

func buildVersusMemberView(
	rank int,
	u db.User,
	row record.VersusMemberRow,
	period record.Period,
) VersusRecordMemberView {
	uPos, uNeg := unitsSignFlags(row.UnitsPL)
	dollarPL := "–"
	var dollarPos, dollarNeg bool
	if row.DollarPL != nil {
		dollarPL = formatSignedMoney(*row.DollarPL)
		dollarPos = *row.DollarPL > 0.005
		dollarNeg = *row.DollarPL < -0.005
	}
	return VersusRecordMemberView{
		UserID:         row.UserID,
		Rank:           rank,
		Name:           row.Name,
		Href:           recordMemberHref(row.UserID, recordModeVersus, period),
		Avatar:         NewUser(u),
		MatchesEntered: row.MatchesEntered,
		Crowns:         row.Crowns,
		Cashes:         row.Cashes,
		Podiums:        row.Podiums,
		LegsRecord:     fmt.Sprintf("%d/%d", row.LegsHit, row.LegsTotal),
		AvgLegsHit:     fmt.Sprintf("%.1f", row.AvgLegsHit),
		UnitsPL:        formatUnits(row.UnitsPL),
		UnitsPositive:  uPos,
		UnitsNegative:  uNeg,
		WagerCount:     row.WagerCount,
		DollarPL:       dollarPL,
		DollarPositive: dollarPos,
		DollarNegative: dollarNeg,
	}
}

func buildVersusRecordMemberPage(
	page Page,
	group db.Group,
	targetUser db.User,
	report record.VersusSeasonReport,
) RecordMemberPage {
	period := report.Period
	memberView := VersusRecordMemberView{
		UserID:     targetUser.ID,
		Name:       targetUser.Name,
		Href:       recordMemberHref(targetUser.ID, recordModeVersus, period),
		Avatar:     NewUser(targetUser),
		LegsRecord: "0/0",
		AvgLegsHit: "0.0",
		UnitsPL:    "0.00u",
		DollarPL:   "–",
	}
	for i, row := range report.Book.Leaderboard {
		if row.UserID == targetUser.ID {
			memberView = buildVersusMemberView(i+1, targetUser, row, period)
			break
		}
	}

	coop, versus, pickemHref := recordPageHrefs(targetUser.ID, period)
	matches := report.MemberMatches(targetUser.ID)
	return RecordMemberPage{
		Page:          page,
		Mode:          recordModeVersus,
		IsVersus:      true,
		GroupName:     group.Name,
		Period:        period,
		Seasons:       buildSeasonOptions(report.AllSeasons, period),
		CoOpHref:      coop,
		VersusHref:    versus,
		PickEmHref:    pickemHref,
		HasGroup:      true,
		Member:        RecordMemberView{UserID: targetUser.ID, Name: targetUser.Name, Avatar: NewUser(targetUser)},
		VersusMember:  memberView,
		VersusMatches: buildVersusMemberMatches(matches, period),
		TrendChart: buildCurveChartView(
			record.BuildMemberTrend(record.MemberTrendInput{
				Mode:          recordModeVersus,
				Period:        period,
				VersusMatches: matches,
			}),
			"0u",
			"Member Versus cumulative flat-unit profit and loss curve",
		),
	}
}

func buildVersusMemberMatches(
	matches []record.VersusMemberMatch,
	period record.Period,
) []VersusMemberMatchView {
	views := make([]VersusMemberMatchView, 0, len(matches))
	for _, m := range matches {
		statusLabel := "Lost to House"
		statusClass := resultClass(string(parlay.Lost))
		switch {
		case m.BeatHouse:
			statusLabel = "Beat The House"
			statusClass = resultClass(string(parlay.Won))
		case m.Pushed:
			statusLabel = "Push"
			statusClass = resultClass(string(parlay.Push))
		}

		combinedOdds := ""
		if m.CombinedDecimal > 1.0001 {
			combinedOdds = formatOdds(parlay.DecimalToAmerican(m.CombinedDecimal))
		}
		hitOdds := ""
		if !m.BeatHouse && !m.Pushed && m.LegsHit > 0 && m.HitDecimal > 1.0001 {
			hitOdds = formatOdds(parlay.DecimalToAmerican(m.HitDecimal))
		}

		legs := make([]VersusMemberLegView, 0, len(m.Legs))
		for _, leg := range m.Legs {
			legs = append(legs, VersusMemberLegView{
				Selection:   leg.Selection,
				MarketLabel: researchMarketLabel(leg.MarketType),
				Odds:        formatOdds(leg.Odds),
				Result:      string(leg.Result),
				ResultClass: resultClass(string(leg.Result)),
			})
		}

		views = append(views, VersusMemberMatchView{
			SlipID:       m.Slip.ID,
			WeekLabel:    recordWeekLabel(m.Week, period),
			SlipName:     m.Slip.Name,
			RulesSummary: m.RulesSummary,
			Rank:         m.Rank,
			StatusLabel:  statusLabel,
			StatusClass:  statusClass,
			LegsHit:      m.LegsHit,
			LegsTotal:    m.LegsTotal,
			CombinedOdds: combinedOdds,
			HitOdds:      hitOdds,
			Legs:         legs,
		})
	}
	return views
}

func formatSignedMoney(value float64) string {
	if math.Abs(value) < 0.005 {
		return "$0.00"
	}
	if value < 0 {
		return fmt.Sprintf("-$%.2f", -value)
	}
	return fmt.Sprintf("+$%.2f", value)
}
