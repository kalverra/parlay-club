package web

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
	"github.com/kalverra/parlay-club/internal/pickem"
	"github.com/kalverra/parlay-club/internal/record"
	"github.com/kalverra/parlay-club/internal/replay"
)

const (
	recordModeParlays = "parlays"
	recordModePickEm  = "pickem"
)

// RecordPage is the season Record Book screen.
type RecordPage struct {
	Page
	Mode          string
	IsPickEm      bool
	HasPickEm     bool
	PickEm        PickEmRecordView
	GroupName     string
	Season        int
	Seasons       []SeasonOption
	HasGroup      bool
	HasSlips      bool
	Record        string
	Wins          int
	Losses        int
	Pushes        int
	TotalSlips    int
	UnitsPL       string
	UnitsPositive bool
	UnitsNegative bool
	LongestWin    int
	LongestLoss   int
	Leaderboard   []RecordMemberView
	Transparency  RecordTransparencyView
	Slips         []RecordSlipView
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

// RecordMemberPage is the member bet history screen at GET /record/members/{id}.
type RecordMemberPage struct {
	Page
	Mode         string
	IsPickEm     bool
	GroupName    string
	Season       int
	Seasons      []SeasonOption
	HasGroup     bool
	Member       RecordMemberView
	Bets         []RecordMemberBetView
	PickEmMember PickEmMemberView
	PickEmWeeks  []PickEmMemberWeekView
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

type recordSeasonData struct {
	season       int
	allSeasons   []int
	slips        []db.GradedSlip
	legs         []db.Leg
	users        []db.User
	grades       replay.RecordGrades
	votes        map[int64]int
	book         record.Book
	transparency record.TransparencySummary
}

type pickEmRecordSeasonData struct {
	season     int
	allSeasons []int
	users      []db.User
	rec        pickem.Record
}

func resolveRecordMode(r *http.Request) string {
	if strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), recordModePickEm) {
		return recordModePickEm
	}
	return recordModeParlays
}

// recordBook renders the active group's season Record Book at GET /record?season=.
// Pass ?mode=pickem to view the straight-up Pick-Em standings instead of parlays.
func (h *slipHandlers) recordBook(w http.ResponseWriter, r *http.Request) {
	mode := resolveRecordMode(r)
	isPickEm := mode == recordModePickEm
	page := h.pageWithTab(r, "Record Book", TabRecord)
	if h.deps.Store == nil {
		h.renderPage(w, "record", RecordPage{Page: page, Mode: mode, IsPickEm: isPickEm})
		return
	}

	group, ok := h.group(r.Context())
	if !ok {
		h.renderPage(w, "record", RecordPage{Page: page, Mode: mode, IsPickEm: isPickEm})
		return
	}

	if isPickEm {
		loaded, ok := h.loadPickEmRecordSeasonData(w, r, group.ID)
		if !ok {
			return
		}
		h.renderPage(w, "record", buildPickEmRecordPage(page, group, loaded))
		return
	}

	loaded, ok := h.loadRecordSeasonData(w, r, group.ID)
	if !ok {
		return
	}

	data := buildRecordPage(page, group, loaded)
	data.Mode = mode
	h.renderPage(w, "record", data)
}

// recordMember renders one group member's season summary, tags, and newest-first
// graded leg history (or Pick-Em pick history when ?mode=pickem) at
// GET /record/members/{id}?season=.
func (h *slipHandlers) recordMember(w http.ResponseWriter, r *http.Request) {
	userID, ok := parseID(r.PathValue("id"))
	if !ok {
		http.Error(w, "invalid member id", http.StatusBadRequest)
		return
	}
	if h.deps.Store == nil {
		http.NotFound(w, r)
		return
	}

	group, ok := h.group(r.Context())
	if !ok {
		http.NotFound(w, r)
		return
	}

	mode := resolveRecordMode(r)
	if mode == recordModePickEm {
		loaded, ok := h.loadPickEmRecordSeasonData(w, r, group.ID)
		if !ok {
			return
		}
		targetUser, found := findUserByID(loaded.users, userID)
		if !found {
			http.NotFound(w, r)
			return
		}
		page := h.pageWithTab(r, targetUser.Name+" · Pick-Em Record", TabRecord)
		h.renderPage(w, "record-member", buildPickEmRecordMemberPage(page, group, targetUser, loaded))
		return
	}

	loaded, ok := h.loadRecordSeasonData(w, r, group.ID)
	if !ok {
		return
	}

	targetUser, found := findUserByID(loaded.users, userID)
	if !found {
		http.NotFound(w, r)
		return
	}

	page := h.pageWithTab(r, targetUser.Name+" · Record Book", TabRecord)
	data := buildRecordMemberPage(page, group, targetUser, loaded)
	data.Mode = mode
	h.renderPage(w, "record-member", data)
}

func (h *slipHandlers) loadPickEmRecordSeasonData(
	w http.ResponseWriter,
	r *http.Request,
	groupID int64,
) (*pickEmRecordSeasonData, bool) {
	ctx := r.Context()
	allSeasons, err := h.deps.Store.PickEmSeasonsForGroup(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}

	selectedSeason, ok := h.resolveRecordSeason(w, r, allSeasons, allSeasons)
	if !ok {
		return nil, false
	}

	picks, err := h.deps.Store.PickEmPicksForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}

	users, err := h.deps.Store.Members(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	userSeen := make(map[int64]struct{}, len(users))
	for _, u := range users {
		userSeen[u.ID] = struct{}{}
	}

	gameIDSet := make(map[string]struct{}, len(picks))
	gameIDs := make([]string, 0, len(picks))
	for _, item := range picks {
		if _, exists := gameIDSet[item.Pick.GameID]; !exists {
			gameIDSet[item.Pick.GameID] = struct{}{}
			gameIDs = append(gameIDs, item.Pick.GameID)
		}
		if _, exists := userSeen[item.Pick.UserID]; !exists {
			userSeen[item.Pick.UserID] = struct{}{}
			u, err := h.deps.Store.UserByID(ctx, item.Pick.UserID)
			if err != nil {
				if !errors.Is(err, db.ErrUserNotFound) {
					h.serverError(w, err)
					return nil, false
				}
				continue
			}
			users = append(users, u)
		}
	}

	var games []db.Game
	if len(gameIDs) > 0 {
		gamesMap, err := h.deps.Store.GamesByIDs(ctx, gameIDs)
		if err != nil {
			h.serverError(w, err)
			return nil, false
		}
		games = make([]db.Game, 0, len(gamesMap))
		for _, g := range gamesMap {
			games = append(games, g)
		}
	}

	pickEmMembers := make([]pickem.Member, 0, len(users))
	for _, u := range users {
		pickEmMembers = append(pickEmMembers, pickem.Member{
			ID:          u.ID,
			Name:        u.Name,
			AvatarColor: string(u.AvatarColor),
		})
	}

	rec := pickem.BuildRecord(selectedSeason, picks, games, pickEmMembers)
	return &pickEmRecordSeasonData{
		season:     selectedSeason,
		allSeasons: allSeasons,
		users:      users,
		rec:        rec,
	}, true
}

func (h *slipHandlers) loadRecordSeasonData(
	w http.ResponseWriter,
	r *http.Request,
	groupID int64,
) (*recordSeasonData, bool) {
	ctx := r.Context()
	allSeasons, err := h.deps.Store.SeasonsForGroup(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	gradedSeasons, err := h.deps.Store.GradedSeasonsForGroup(ctx, groupID)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}

	selectedSeason, ok := h.resolveRecordSeason(w, r, allSeasons, gradedSeasons)
	if !ok {
		return nil, false
	}

	slips, err := h.deps.Store.GradedSlipsForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	legs, err := h.deps.Store.GradedLegsForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	users, err := h.deps.Store.RecordUsersForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	wagers, err := h.deps.Store.WagersForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}
	votes, err := h.deps.Store.VotesForGroupSeason(ctx, groupID, selectedSeason)
	if err != nil {
		h.serverError(w, err)
		return nil, false
	}

	grades := h.loadRecordGrades(ctx, groupID, selectedSeason)
	recSlips, recLegs := toRecordSlipsAndLegs(slips, legs, grades.Legs, votes)
	book := buildRecordBook(selectedSeason, recSlips, recLegs, users, wagers)
	transparency := record.BuildTransparency(recSlips, recLegs, grades)
	return &recordSeasonData{
		season:       selectedSeason,
		allSeasons:   allSeasons,
		slips:        slips,
		legs:         legs,
		users:        users,
		grades:       grades,
		votes:        votes,
		book:         book,
		transparency: transparency,
	}, true
}

func (h *slipHandlers) loadRecordGrades(
	ctx context.Context,
	groupID int64,
	season int,
) replay.RecordGrades {
	if h.deps.ReplayCache == nil || groupID <= 0 || season <= 0 {
		return replay.RecordGrades{}
	}
	grades, err := h.deps.ReplayCache.GetOrCompute(ctx, h.deps.Store, groupID, season)
	if err != nil {
		h.deps.Logger.Warn().
			Err(err).
			Int64("group_id", groupID).
			Int("season", season).
			Msg("record book: replay grades")
		return replay.RecordGrades{}
	}
	return grades
}

// resolveRecordSeason picks the season to display from ?season=, falling back
// to the latest season with GRADED slips, any season with slips, the latest
// loaded week, or the current year.
func (h *slipHandlers) resolveRecordSeason(
	w http.ResponseWriter,
	r *http.Request,
	allSeasons []int,
	gradedSeasons []int,
) (int, bool) {
	if raw := strings.TrimSpace(r.URL.Query().Get("season")); raw != "" {
		season, err := strconv.Atoi(raw)
		if err != nil || season <= 0 {
			http.Error(w, "invalid season", http.StatusBadRequest)
			return 0, false
		}
		return season, true
	}

	if len(gradedSeasons) > 0 {
		return gradedSeasons[0], true
	}
	if len(allSeasons) > 0 {
		return allSeasons[0], true
	}

	week, hasWeek, ok := h.latestWeek(w, r)
	if !ok {
		return 0, false
	}
	if hasWeek {
		return week.Season, true
	}
	return h.deps.now().Year(), true
}

func toRecordSlipsAndLegs(
	slips []db.GradedSlip,
	legs []db.Leg,
	legGrades map[int64]string,
	votes map[int64]int,
) ([]record.Slip, []record.Leg) {
	recSlips := make([]record.Slip, 0, len(slips))
	for _, gs := range slips {
		recSlips = append(recSlips, record.Slip{
			ID:         gs.Slip.ID,
			Season:     gs.Week.Season,
			SeasonType: gs.Week.SeasonType,
			WeekNum:    gs.Week.WeekNum,
			CreatedAt:  gs.Slip.CreatedAt,
			Status:     string(gs.Slip.Status),
			Result:     gs.Slip.Result,
		})
	}

	recLegs := make([]record.Leg, 0, len(legs))
	for _, leg := range legs {
		recLegs = append(recLegs, record.Leg{
			ID:       leg.ID,
			SlipID:   leg.SlipID,
			UserID:   leg.UserID,
			Odds:     leg.Odds,
			Result:   leg.Result,
			Grade:    legGrades[leg.ID],
			NetVotes: votes[leg.ID],
		})
	}

	return recSlips, recLegs
}

func buildRecordBook(
	season int,
	recSlips []record.Slip,
	recLegs []record.Leg,
	users []db.User,
	wagers []db.Wager,
) record.Book {
	recMembers := make([]record.Member, 0, len(users))
	for _, u := range users {
		recMembers = append(recMembers, record.Member{
			ID:          u.ID,
			Name:        u.Name,
			AvatarColor: string(u.AvatarColor),
		})
	}

	recWagers := make([]record.Wager, 0, len(wagers))
	for _, wager := range wagers {
		recWagers = append(recWagers, record.Wager{
			SlipID:           wager.SlipID,
			UserID:           wager.UserID,
			Stake:            wager.Stake,
			Odds:             wager.Odds,
			BoostPct:         wager.BoostPct,
			ProtectionFeePct: wager.ProtectionFeePct,
		})
	}

	return record.Build(season, recSlips, recLegs, recMembers, recWagers)
}

func buildRecordPage(
	page Page,
	group db.Group,
	loaded *recordSeasonData,
) RecordPage {
	return RecordPage{
		Page:          page,
		GroupName:     group.Name,
		Season:        loaded.season,
		Seasons:       buildSeasonOptions(loaded.allSeasons, loaded.season),
		HasGroup:      true,
		HasSlips:      loaded.book.TotalSlips > 0,
		Record:        fmt.Sprintf("%d-%d-%d", loaded.book.Wins, loaded.book.Losses, loaded.book.Pushes),
		Wins:          loaded.book.Wins,
		Losses:        loaded.book.Losses,
		Pushes:        loaded.book.Pushes,
		TotalSlips:    loaded.book.TotalSlips,
		UnitsPL:       formatUnits(loaded.book.UnitsPL),
		UnitsPositive: loaded.book.UnitsPL > 0.005,
		UnitsNegative: loaded.book.UnitsPL < -0.005,
		LongestWin:    loaded.book.LongestWin,
		LongestLoss:   loaded.book.LongestLoss,
		Leaderboard:   buildLeaderboardViews(loaded.users, loaded.book),
		Transparency:  buildRecordTransparencyView(loaded.transparency),
		Slips:         buildRecordSlips(loaded.slips, loaded.grades.Slips),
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

func buildRecordSlips(slips []db.GradedSlip, slipGrades map[int64]string) []RecordSlipView {
	views := make([]RecordSlipView, 0, len(slips))
	for _, gs := range slices.Backward(slips) {
		grade := slipGrades[gs.Slip.ID]
		var gClass string
		if grade != "" {
			gClass = gradeClass(grade)
		}
		views = append(views, RecordSlipView{
			SlipID:         gs.Slip.ID,
			WeekLabel:      recordWeekLabel(gs.Week),
			SlipName:       gs.Slip.Name,
			Result:         string(gs.Slip.Result),
			ResultClass:    resultClass(string(gs.Slip.Result)),
			Grade:          grade,
			GradeClass:     gClass,
			ProcessOutcome: newProcessOutcomeView(analyzer.ClassifyProcessResult(grade, gs.Slip.Result)),
		})
	}
	return views
}

func buildRecordMemberPage(
	page Page,
	group db.Group,
	targetUser db.User,
	loaded *recordSeasonData,
) RecordMemberPage {
	leaderboard := buildLeaderboardViews(loaded.users, loaded.book)
	member := RecordMemberView{
		UserID:     targetUser.ID,
		Name:       targetUser.Name,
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

	return RecordMemberPage{
		Page:      page,
		GroupName: group.Name,
		Season:    loaded.season,
		Seasons:   buildSeasonOptions(loaded.allSeasons, loaded.season),
		HasGroup:  true,
		Member:    member,
		Bets:      buildMemberBets(targetUser.ID, loaded),
	}
}

func buildMemberBets(userID int64, loaded *recordSeasonData) []RecordMemberBetView {
	legsBySlip := make(map[int64][]db.Leg, len(loaded.slips))
	for _, leg := range loaded.legs {
		legsBySlip[leg.SlipID] = append(legsBySlip[leg.SlipID], leg)
	}

	bets := make([]RecordMemberBetView, 0)
	// GradedSlipsForGroupSeason returns oldest first; iterate in reverse for newest first.
	for _, gs := range slices.Backward(loaded.slips) {
		slipLegs := legsBySlip[gs.Slip.ID]
		soleKillerLegID := soleKillerLeg(gs.Slip.Result, slipLegs)
		wLabel := recordWeekLabel(gs.Week)
		slipGrade := loaded.grades.Slips[gs.Slip.ID]
		var slipGradeClass string
		if slipGrade != "" {
			slipGradeClass = gradeClass(slipGrade)
		}
		slipOutcome := newProcessOutcomeView(analyzer.ClassifyProcessResult(slipGrade, gs.Slip.Result))

		for _, leg := range slipLegs {
			if leg.UserID != userID {
				continue
			}
			grade := loaded.grades.Legs[leg.ID]
			var gClass string
			if grade != "" {
				gClass = priceTagClass(analyzer.PriceTag(grade))
			}
			netVotes := loaded.votes[leg.ID]
			var netVotesText string
			if netVotes != 0 {
				netVotesText = fmt.Sprintf("%+d", netVotes)
			}

			bets = append(bets, RecordMemberBetView{
				WeekLabel:          wLabel,
				SlipID:             gs.Slip.ID,
				SlipName:           gs.Slip.Name,
				SlipResult:         string(gs.Slip.Result),
				SlipResultClass:    resultClass(string(gs.Slip.Result)),
				SlipGrade:          slipGrade,
				SlipGradeClass:     slipGradeClass,
				SlipProcessOutcome: slipOutcome,
				Selection:          leg.Selection,
				MarketLabel:        researchMarketLabel(leg.MarketType),
				Odds:               formatOdds(leg.Odds),
				Grade:              grade,
				GradeClass:         gClass,
				Result:             string(leg.Result),
				ResultClass:        resultClass(string(leg.Result)),
				SoleKiller:         leg.ID == soleKillerLegID,
				NetVotes:           netVotes,
				NetVotesText:       netVotesText,
				NetVotesPositive:   netVotes > 0,
				NetVotesNegative:   netVotes < 0,
			})
		}
	}
	return bets
}

func soleKillerLeg(slipResult parlay.Result, slipLegs []db.Leg) int64 {
	if slipResult != parlay.Lost {
		return 0
	}
	var lostID int64
	lostCount := 0
	for _, leg := range slipLegs {
		if leg.Result == parlay.Lost {
			lostID = leg.ID
			lostCount++
			if lostCount > 1 {
				return 0
			}
		}
	}
	if lostCount == 1 {
		return lostID
	}
	return 0
}

func buildSeasonOptions(allSeasons []int, selectedSeason int) []SeasonOption {
	seasonYears := slices.Clone(allSeasons)
	if len(seasonYears) > 0 && !slices.Contains(seasonYears, selectedSeason) {
		seasonYears = append(seasonYears, selectedSeason)
		slices.SortFunc(seasonYears, func(a, b int) int { return b - a })
	}
	seasons := make([]SeasonOption, 0, len(seasonYears))
	for _, year := range seasonYears {
		seasons = append(seasons, SeasonOption{
			Year:    year,
			Current: year == selectedSeason,
		})
	}
	return seasons
}

func buildLeaderboardViews(users []db.User, book record.Book) []RecordMemberView {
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

func findUserByID(users []db.User, userID int64) (db.User, bool) {
	for _, u := range users {
		if u.ID == userID {
			return u, true
		}
	}
	return db.User{}, false
}

func recordWeekLabel(week db.Week) string {
	switch week.SeasonType {
	case 1:
		return fmt.Sprintf("Preseason Week %d", week.WeekNum)
	case 3:
		switch week.WeekNum {
		case 1:
			return "Wild Card"
		case 2:
			return "Divisional"
		case 3:
			return "Conference"
		case 4, 5:
			return "Super Bowl"
		default:
			return fmt.Sprintf("Postseason Week %d", week.WeekNum)
		}
	default:
		return weekLabel(week)
	}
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
	loaded *pickEmRecordSeasonData,
) RecordPage {
	view := buildPickEmRecordView(loaded.rec, loaded.users)
	return RecordPage{
		Page:      page,
		Mode:      recordModePickEm,
		IsPickEm:  true,
		HasPickEm: loaded.rec.GroupTotals.TotalPicks > 0,
		PickEm:    view,
		GroupName: group.Name,
		Season:    loaded.season,
		Seasons:   buildSeasonOptions(loaded.allSeasons, loaded.season),
		HasGroup:  true,
	}
}

func buildPickEmRecordView(rec pickem.Record, users []db.User) PickEmRecordView {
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
		leaderboard = append(leaderboard, buildPickEmMemberView(i+1, u, row))
	}

	weeklyRows := make([]PickEmWeekView, 0, len(rec.WeeklyRows))
	for _, wk := range rec.WeeklyRows {
		memberRows := make([]PickEmWeekMemberView, 0, len(wk.Members))
		for _, m := range wk.Members {
			memberRows = append(memberRows, PickEmWeekMemberView{
				UserID:    m.UserID,
				Name:      m.Name,
				Record:    formatRecordWLP(m.Wins, m.Losses, m.Pushes),
				TopPicker: m.TopPicker,
			})
		}
		weeklyRows = append(weeklyRows, PickEmWeekView{
			Label:      wk.Label,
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

func buildPickEmMemberView(rank int, u db.User, row pickem.MemberRow) PickEmMemberView {
	return PickEmMemberView{
		UserID:      row.UserID,
		Rank:        rank,
		Name:        row.Name,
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

func buildPickEmRecordMemberPage(
	page Page,
	group db.Group,
	targetUser db.User,
	loaded *pickEmRecordSeasonData,
) RecordMemberPage {
	memberView := PickEmMemberView{
		UserID: targetUser.ID,
		Name:   targetUser.Name,
		Avatar: NewUser(targetUser),
		Record: "0-0",
		WinPct: "–",
		Streak: "–",
	}
	for i, row := range loaded.rec.Leaderboard {
		if row.UserID == targetUser.ID {
			memberView = buildPickEmMemberView(i+1, targetUser, row)
			break
		}
	}

	history := loaded.rec.MemberHistory[targetUser.ID]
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
			Label:  wk.Label,
			Record: formatRecordWLP(wk.Totals.Wins, wk.Totals.Losses, wk.Totals.Pushes),
			WinPct: formatPctPtr(wk.Totals.WinPct, false),
			Picks:  picks,
		})
	}

	return RecordMemberPage{
		Page:         page,
		Mode:         recordModePickEm,
		IsPickEm:     true,
		GroupName:    group.Name,
		Season:       loaded.season,
		Seasons:      buildSeasonOptions(loaded.allSeasons, loaded.season),
		HasGroup:     true,
		Member:       RecordMemberView{UserID: targetUser.ID, Name: targetUser.Name, Avatar: NewUser(targetUser)},
		PickEmMember: memberView,
		PickEmWeeks:  weeks,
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

func formatSignedMoney(value float64) string {
	if math.Abs(value) < 0.005 {
		return "$0.00"
	}
	if value < 0 {
		return fmt.Sprintf("-$%.2f", -value)
	}
	return fmt.Sprintf("+$%.2f", value)
}
