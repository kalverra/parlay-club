package web_test

import (
	"fmt"
	"html"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/ingest/archive"
	"github.com/kalverra/parlay-club/internal/parlay"
	assets "github.com/kalverra/parlay-club/web"
)

func TestRecordBookEmptyStateAndInvalidSeason(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "Record Book")
	assert.Contains(t, body, "All time")
	assert.Contains(t, body, "No graded slips yet.")
	assertBackLink(t, body, fmt.Sprintf("/groups/%d/week", f.group.ID))

	named := httptest.NewRecorder()
	f.handler.ServeHTTP(
		named,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?season=2026", nil),
	)
	require.Equal(t, http.StatusOK, named.Code)
	assert.Contains(t, html.UnescapeString(named.Body.String()), "No graded slips yet for the 2026 season.")

	bad := httptest.NewRecorder()
	f.handler.ServeHTTP(bad, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?season=abc", nil))
	assert.Equal(t, http.StatusBadRequest, bad.Code)
}

func TestRecordBookSeasonSelectionLeaderboardAndGroupIsolation(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	// Create a second member in the group.
	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob@example.com", "google-bob", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	// Create a second group and a graded slip in it to verify group isolation.
	otherGroup, err := f.store.Create(ctx, bob.ID, "Other Crew")
	require.NoError(t, err)

	// 2025 season: 2 graded slips (1 WON, 1 LOST where Bob is sole loser).
	wk2025_1, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wk2025_2, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)

	slip25Win, err := f.store.CreateSlip(
		ctx, f.group.ID, wk2025_1.ID, nil, "Week 1", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	for i := range 6 {
		l, err := f.store.CreateLeg(ctx, db.Leg{
			SlipID: slip25Win.ID, UserID: f.user.ID, MarketType: "ML", Selection: fmt.Sprintf("Pick %d", i), Odds: -110,
		})
		require.NoError(t, err)
		require.NoError(t, f.store.SetLegResult(ctx, l.ID, parlay.Won, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slip25Win.ID, parlay.Won, db.SlipGraded))

	slip25Loss, err := f.store.CreateSlip(
		ctx, f.group.ID, wk2025_2.ID, nil, "Week 2", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	lAdaWin, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip25Loss.ID, UserID: f.user.ID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, lAdaWin.ID, parlay.Won, f.user.Name))
	lBobLoss, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip25Loss.ID, UserID: bob.ID, MarketType: "ML", Selection: "NYJ ML", Odds: 120,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, lBobLoss.ID, parlay.Lost, bob.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip25Loss.ID, parlay.Lost, db.SlipGraded))

	// Log wagers for Ada on 2025 slips; Bob logs none ("–").
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: slip25Win.ID, UserID: f.user.ID, Stake: 20, Odds: 200})
	require.NoError(t, err)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: slip25Loss.ID, UserID: f.user.ID, Stake: 10, Odds: 300})
	require.NoError(t, err)

	// Other group's graded slip in 2025 must not leak into f.group.
	otherSlip, err := f.store.CreateSlip(
		ctx, otherGroup.ID, wk2025_1.ID, nil, "Other", db.SlateScopeFullWeek, 1, []int64{bob.ID},
	)
	require.NoError(t, err)
	require.NoError(t, f.store.SetSlipGrade(ctx, otherSlip.ID, parlay.Won, db.SlipGraded))

	// Named 2025 season shows its graded slips; 2026 only has an OPEN slip.
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, "2025 season")
	assert.Contains(t, body, `<option value="2025" selected>2025 Season</option>`)
	assert.Contains(t, body, `<option value="2026">2026 Season</option>`)
	assert.Contains(t, body, "1-1-0")
	assert.Contains(t, body, "2 graded slips")
	assert.Contains(t, body, "+$30.00")
	assert.Contains(t, body, "100.0%")
	assert.Contains(t, body, "Parlay Terrorist")
	assert.Contains(t, body, "Ball Knower")
	assert.Contains(t, body, "Heater")
	assert.Contains(t, body, "Bob")
	assert.Contains(t, body, "7-0")
	assert.Contains(t, body, "0-1")
	assert.Contains(t, body, fmt.Sprintf(`href="/record/members/%d?season=2025"`, f.user.ID))
	assert.Contains(t, body, fmt.Sprintf(`href="/record/members/%d?season=2025"`, bob.ID))
	assert.Contains(t, body, `data-tag-explain`)
	assert.Contains(t, body, `data-tag-label="Parlay Terrorist"`)
	assert.Contains(t, body, `data-tag-tone="insult"`)
	assert.Contains(t, body, `data-tag-rule=`)
	assert.Contains(t, body, `data-tag-label="Heater"`)
	assert.Contains(t, body, `data-tag-tone="praise"`)
	assert.Contains(t, body, `<dialog id="tag-explain-dialog" class="leg-sheet"`)
	assert.Contains(t, body, `data-close-tag-explain`)

	// Tag buttons must never be nested inside member <a> links.
	for rest := body; ; {
		idx := strings.Index(rest, `href="/record/members/`)
		if idx < 0 {
			break
		}
		rest = rest[idx:]
		end := strings.Index(rest, "</a>")
		require.Positive(t, end)
		assert.NotContains(t, rest[:end], "<button")
		rest = rest[end:]
	}

	// ?season=2026 switches to 2026 and shows the empty state for 2026.
	rec2026 := httptest.NewRecorder()
	f.handler.ServeHTTP(rec2026, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2026", nil))
	require.Equal(t, http.StatusOK, rec2026.Code)
	body2026 := html.UnescapeString(rec2026.Body.String())
	assert.Contains(t, body2026, "2026 season")
	assert.Contains(t, body2026, "No graded slips yet for the 2026 season.")
}

func TestRecordBookVotesAndGradesFailSoft(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-votes@example.com", "google-bob-votes", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	wk, err := f.store.UpsertWeek(ctx, 2025, 2, 3)
	require.NoError(t, err)
	slip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk.ID, nil, "Week 3", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)

	// Ada wins 3 downvoted picks -> earns "Told You So" via VotesForGroupSeason.
	for i := range 3 {
		leg, err := f.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: f.user.ID, MarketType: "ML", Selection: fmt.Sprintf("Underdog %d", i), Odds: -110,
		})
		require.NoError(t, err)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, f.user.Name))
		require.NoError(t, f.store.SetLegVote(ctx, leg.ID, bob.ID, -1, time.Now()))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	// Even without archived pre-kickoff games/odds (so ReplayCache has no grades),
	// GET /record fails soft and renders non-grade tags like "Told You So".
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `data-tag-label="Told You So"`)
	assert.Contains(t, body, `Won 3 of 3 net-downvoted picks (100.0%).`)
}

func TestRecordBookTransparencyHiddenWhenReplayEmpty(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	wk, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	slip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk.ID, nil, "No-Leg Slip", db.SlateScopeFullWeek, 1, []int64{f.user.ID},
	)
	require.NoError(t, err)
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, "1-0-0")
	assert.NotContains(t, body, "How the grades held up")
	assert.NotContains(t, body, `data-transparency-section`)
}

func TestRecordBookMatchesAppJSTagExplainIDs(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)

	matches := regexp.MustCompile(`getElementById\("(tag-explain-[^"]+)"\)`).FindAllStringSubmatch(string(source), -1)
	require.NotEmpty(t, matches)

	f := newSlipFixture(t, 2)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	assert.Contains(t, body, `<dialog id="tag-explain-dialog" class="leg-sheet"`)
	assert.Contains(t, body, `data-close-tag-explain`)
	for _, match := range matches {
		id := match[1]
		assert.Contains(
			t,
			body,
			`id="`+id+`"`,
			"app.js references #%s which is missing from rendered /record page",
			id,
		)
	}
}

func TestRecordMemberHistoryScopingAndRendering(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-member@example.com", "google-bob-member", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	// Outsider belongs only to a different group and must never be accessible via f.group.
	outsider, err := f.store.CreateUserWithIdentity(ctx, "Outsider", "outsider@example.com", "google-outsider", "")
	require.NoError(t, err)
	otherGroup, err := f.store.Create(ctx, outsider.ID, "Other Crew")
	require.NoError(t, err)

	wkReg1, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wkReg2, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)
	wkWildCard, err := f.store.UpsertWeek(ctx, 2025, 3, 1)
	require.NoError(t, err)

	// Slip 1 (Week 1): Bob has 1 winning leg.
	slip1, err := f.store.CreateSlip(
		ctx, f.group.ID, wkReg1.ID, nil, "Week 1", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	leg1, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip1.ID, UserID: bob.ID, MarketType: "ML", Selection: "BUF ML", Odds: -115,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, leg1.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip1.ID, parlay.Won, db.SlipGraded))

	// Slip 2 (Week 2): Bob is the sole losing leg on a lost slip + receives a downvote.
	slip2, err := f.store.CreateSlip(
		ctx, f.group.ID, wkReg2.ID, nil, "Week 2", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	legAdaWin, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip2.ID, UserID: f.user.ID, MarketType: "SPREAD", Selection: "KC -3.5", Odds: -110,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, legAdaWin.ID, parlay.Won, f.user.Name))
	legBobSoleLoss, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip2.ID, UserID: bob.ID, MarketType: "PASS_YDS", Selection: "Josh Allen Over 255.5", Odds: 120,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, legBobSoleLoss.ID, parlay.Lost, f.user.Name))
	require.NoError(t, f.store.SetLegVote(ctx, legBobSoleLoss.ID, f.user.ID, -1, time.Now()))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip2.ID, parlay.Lost, db.SlipGraded))

	// Slip 3 (Wild Card): newest slip, Bob wins a leg.
	slip3, err := f.store.CreateSlip(
		ctx, f.group.ID, wkWildCard.ID, nil, "Wild Card Parlay", db.SlateScopeFullWeek, 1, []int64{bob.ID},
	)
	require.NoError(t, err)
	leg3, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip3.ID, UserID: bob.ID, MarketType: "TOTAL", Selection: "Over 47.5", Odds: -105,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, leg3.ID, parlay.Won, bob.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip3.ID, parlay.Won, db.SlipGraded))

	// Other group's slip for outsider must not leak.
	otherSlip, err := f.store.CreateSlip(
		ctx, otherGroup.ID, wkReg1.ID, nil, "Secret Slip", db.SlateScopeFullWeek, 1, []int64{outsider.ID},
	)
	require.NoError(t, err)
	otherLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: otherSlip.ID, UserID: outsider.ID, MarketType: "ML", Selection: "MIA ML", Odds: 150,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, otherLeg.ID, parlay.Won, outsider.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, otherSlip.ID, parlay.Won, db.SlipGraded))

	// 400 on bad member ID or bad season.
	badID := httptest.NewRecorder()
	f.handler.ServeHTTP(badID, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record/members/abc", nil))
	assert.Equal(t, http.StatusBadRequest, badID.Code)

	badSeason := httptest.NewRecorder()
	f.handler.ServeHTTP(
		badSeason,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/record/members/%d?season=abc", bob.ID), nil),
	)
	assert.Equal(t, http.StatusBadRequest, badSeason.Code)

	// 404 when probing a user outside the active group.
	notFound := httptest.NewRecorder()
	outsiderURL := fmt.Sprintf("/record/members/%d?season=2025", outsider.ID)
	f.handler.ServeHTTP(notFound, httptest.NewRequestWithContext(ctx, http.MethodGet, outsiderURL, nil))
	assert.Equal(t, http.StatusNotFound, notFound.Code)

	// 200 on Bob's member history for 2025.
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/record/members/%d?season=2025", bob.ID), nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assertBackLink(t, body, "/record?season=2025")
	assert.Contains(t, body, `href="/record?season=2025"`)
	assert.Contains(t, body, fmt.Sprintf(`action="/record/members/%d"`, bob.ID))
	assert.Contains(t, body, "Bob")
	assert.Contains(t, body, "2025 season")
	assert.Contains(t, body, "2-1")
	assert.Contains(t, body, "3 graded legs")
	assert.Contains(t, body, `data-tag-label="Parlay Terrorist"`)
	assert.Contains(t, body, `<dialog id="tag-explain-dialog" class="leg-sheet"`)
	assert.Contains(t, body, `data-record-section="history"`)
	assert.Contains(t, body, fmt.Sprintf(`hx-get="/record/members/%d/parts/history?season=2025"`, bob.ID))
	assert.Contains(t, body, `data-record-chart="member-coop-trend"`)
	assert.Contains(t, body, fmt.Sprintf(`data-href="/slips/%d"`, slip1.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/slips/%d"`, slip2.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/slips/%d"`, slip3.ID))
	assert.NotContains(t, body, "Bet history")
	assert.NotContains(t, body, `data-record-chart="member-versus-trend"`)
	assert.NotContains(t, body, `data-record-chart="member-pickem-trend"`)
	assert.NotContains(t, body, "Secret Slip")
	assert.NotContains(t, body, "KC -3.5")

	historyBody := html.UnescapeString(
		getRecordPart(
			t, f, fmt.Sprintf("/record/members/%d/parts/history?season=2025", bob.ID),
		).Body.String(),
	)
	assert.Contains(t, historyBody, "Sole killer")
	assert.Contains(t, historyBody, "-1 votes")
	assert.Contains(t, historyBody, "Pass Yds")
	assert.Contains(t, historyBody, "+120")
	assert.Contains(t, historyBody, fmt.Sprintf(`href="/slips/%d"`, slip1.ID))
	assert.Contains(t, historyBody, fmt.Sprintf(`href="/slips/%d"`, slip2.ID))
	assert.Contains(t, historyBody, fmt.Sprintf(`href="/slips/%d"`, slip3.ID))

	// Verify newest-first ordering inside the bet history list: Wild Card (slip3) -> Week 2 (slip2) -> Week 1 (slip1).
	listStart := strings.Index(historyBody, `id="record-history-list"`)
	require.Positive(t, listStart)
	listBody := historyBody[listStart:]
	idx3 := strings.Index(listBody, "Over 47.5")
	idx2 := strings.Index(listBody, "Josh Allen Over 255.5")
	idx1 := strings.Index(listBody, "BUF ML")
	require.Positive(t, idx3)
	require.Positive(t, idx2)
	require.Positive(t, idx1)
	assert.Less(t, idx3, idx2)
	assert.Less(t, idx2, idx1)

	// Empty state for a season with no graded legs for Bob.
	rec2026 := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec2026,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/record/members/%d?season=2026", bob.ID), nil),
	)
	require.Equal(t, http.StatusOK, rec2026.Code)
	body2026 := html.UnescapeString(rec2026.Body.String())
	assert.Contains(t, body2026, "No graded legs for Bob in the 2026 season.")
	assert.NotContains(t, body2026, `data-record-chart=`)
}

func TestProcessOutcomeBadgesOnSettledSlipAndRecordViews(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	wk, err := f.store.UpsertWeek(ctx, 2025, 2, 4)
	require.NoError(t, err)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:       "g-2025-4",
		WeekID:   wk.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  time.Date(2025, 9, 28, 17, 0, 0, 0, time.UTC),
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)
	kickoff := time.Date(2025, 9, 28, 17, 0, 0, 0, time.UTC)
	linesBody := `[
		{
			"id": "g-2025-4",
			"commence_time": "2025-09-28T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "h2h",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110},
							{"name": "Miami Dolphins", "price": -110}
						]
					}]
				}
			]
		}
	]`
	require.NoError(t, f.store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(linesBody),
	}))

	// 1-leg slip at a fair price -> clean check -> Lost => Tough Beat.
	toughSlip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk.ID, nil, "Chalk Tough Beat", db.SlateScopeFullWeek, 1, []int64{f.user.ID},
	)
	require.NoError(t, err)
	for i := range 1 {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID:     toughSlip.ID,
			UserID:     f.user.ID,
			GameID:     new("g-2025-4"),
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  fmt.Sprintf("BUF ML %d", i+1),
			Odds:       -110,
		})
		require.NoError(t, legErr)
		res := parlay.Won
		if i == 0 {
			res = parlay.Lost
		}
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, res, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, toughSlip.ID, parlay.Lost, db.SlipGraded))

	// Opposing ML legs on the same game, priced well past the market -> a
	// conflict callout -> Lost => Book Donation.
	donationSlip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk.ID, nil, "Same Game Conflict", db.SlateScopeFullWeek, 2, []int64{f.user.ID},
	)
	require.NoError(t, err)
	legBuf, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID:     donationSlip.ID,
		UserID:     f.user.ID,
		GameID:     new("g-2025-4"),
		MarketType: "ML",
		Team:       new("BUF"),
		Selection:  "BUF ML",
		Odds:       -800,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, legBuf.ID, parlay.Won, f.user.Name))
	legMia, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID:     donationSlip.ID,
		UserID:     f.user.ID,
		GameID:     new("g-2025-4"),
		MarketType: "ML",
		Team:       new("MIA"),
		Selection:  "MIA ML",
		Odds:       500,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, legMia.ID, parlay.Lost, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, donationSlip.ID, parlay.Lost, db.SlipGraded))

	// Settled slip card (/slips/{id}) renders the Process vs. Outcome stamp and non-green LOST status.
	toughRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		toughRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", toughSlip.ID), nil),
	)
	require.Equal(t, http.StatusOK, toughRec.Code)
	toughBody := html.UnescapeString(toughRec.Body.String())
	assert.Contains(t, toughBody, `data-process-outcome="tough_beat"`)
	assert.Contains(t, toughBody, "Tough Beat")
	assert.Contains(t, toughBody, "Nothing flagged, and it missed. Most parlays do.")
	assert.Contains(t, toughBody, "badge-lost")

	donationRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		donationRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/slips/%d", donationSlip.ID), nil),
	)
	require.Equal(t, http.StatusOK, donationRec.Code)
	donationBody := html.UnescapeString(donationRec.Body.String())
	assert.Contains(t, donationBody, `data-process-outcome="book_donation"`)
	assert.Contains(t, donationBody, "Book Donation")
	assert.Contains(t, donationBody, "We flagged a problem, and it missed.")
	assert.Contains(t, donationBody, "badge-lost")

	// /record keeps the grade report and slip history closed until opened.
	recRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		recRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil),
	)
	require.Equal(t, http.StatusOK, recRec.Code)
	recBody := html.UnescapeString(recRec.Body.String())
	assert.Contains(t, recBody, `data-record-section="report"`)
	assert.Contains(t, recBody, `data-record-section="history"`)
	assert.Contains(t, recBody, `hx-get="/record/parts/report?season=2025"`)
	assert.Contains(t, recBody, `hx-get="/record/parts/history?season=2025"`)
	assert.NotContains(t, recBody, `data-transparency-section`)
	assert.NotContains(t, recBody, `data-match-log-row`)

	// The history part renders the graded slip list with Cut chips and Process vs. Outcome stamps.
	historyBody := html.UnescapeString(getRecordPart(t, f, "/record/parts/history?season=2025").Body.String())
	assert.Contains(t, historyBody, `data-record-history="coop"`)
	assert.Contains(t, historyBody, "Chalk Tough Beat")
	assert.Contains(t, historyBody, "Same Game Conflict")
	assert.Contains(t, historyBody, `data-process-outcome="tough_beat"`)
	assert.Contains(t, historyBody, `data-process-outcome="book_donation"`)
	assert.Contains(t, historyBody, "Tough Beat")
	assert.Contains(t, historyBody, "Nothing flagged, and it missed. Most parlays do.")
	assert.Contains(t, historyBody, "Book Donation")
	assert.Contains(t, historyBody, "We flagged a problem, and it missed.")
	assert.Contains(t, historyBody, "Cut ~$5")
	assert.Contains(t, historyBody, "Cut <$1")
	assert.NotContains(t, historyBody, "Parlay A")
	assert.NotContains(t, historyBody, "Parlay D")

	// The report part renders the grade report low-sample note and all 4 rollups.
	reportPartBody := html.UnescapeString(getRecordPart(t, f, "/record/parts/report?season=2025").Body.String())
	assert.Contains(t, reportPartBody, `data-transparency-section`)
	assert.Contains(t, reportPartBody, `data-transparency-low-sample`)
	assert.Contains(t, reportPartBody, "Small sample so far (2 graded slips, 3 decided legs)")
	assert.Contains(t, reportPartBody, "By book’s cut")
	assert.Contains(t, reportPartBody, "under $10")
	assert.Contains(t, reportPartBody, "$10–19")
	assert.Contains(t, reportPartBody, "$20–29")
	assert.Contains(t, reportPartBody, "$30 and up")
	assert.NotContains(t, reportPartBody, "Parlay grade")
	assert.Contains(t, reportPartBody, "By Price tag")
	assert.Contains(t, reportPartBody, "Hit-chance calibration")
	assert.Contains(t, reportPartBody, "Construction checks")
	assert.Contains(t, reportPartBody, "With Red warnings")
	assert.Contains(t, reportPartBody, "Clean builds")
	assert.Contains(t, reportPartBody, "With Green stacks")
	assert.Contains(t, reportPartBody, "45–65%")
	assert.Contains(t, reportPartBody, "<25%")
	assert.Contains(t, reportPartBody, "This group")
	assert.Contains(t, reportPartBody, `href="/docs/market-eval?from=/record"`)
	assert.Contains(t, reportPartBody, "See how the math held up across the NFL")

	// /record/members/{id} renders Cut chips and Process vs. Outcome stamps on the member's bet cards.
	memRec := httptest.NewRecorder()
	memURL := fmt.Sprintf("/record/members/%d?season=2025", f.user.ID)
	f.handler.ServeHTTP(
		memRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, memURL, nil),
	)
	require.Equal(t, http.StatusOK, memRec.Code)
	memBody := html.UnescapeString(memRec.Body.String())
	assert.Contains(t, memBody, `data-record-section="history"`)
	assert.Contains(t, memBody, fmt.Sprintf(`hx-get="/record/members/%d/parts/history?season=2025"`, f.user.ID))
	memHistory := html.UnescapeString(
		getRecordPart(
			t, f, fmt.Sprintf("/record/members/%d/parts/history?season=2025", f.user.ID),
		).Body.String(),
	)
	assert.Contains(t, memHistory, "Chalk Tough Beat")
	assert.Contains(t, memHistory, "Same Game Conflict")
	assert.Contains(t, memHistory, `data-process-outcome="tough_beat"`)
	assert.Contains(t, memHistory, `data-process-outcome="book_donation"`)
	assert.Contains(t, memHistory, "Tough Beat")
	assert.Contains(t, memHistory, "Nothing flagged, and it missed. Most parlays do.")
	assert.Contains(t, memHistory, "Book Donation")
	assert.Contains(t, memHistory, "We flagged a problem, and it missed.")
	assert.Contains(t, memHistory, "Cut ~$5")
	assert.Contains(t, memHistory, "Cut <$1")
	assert.NotContains(t, memHistory, "Parlay A")
	assert.NotContains(t, memHistory, "Parlay D")

	// /recap shows the same Cut chips and Process vs. Outcome stamps.
	recapRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		recapRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/recap?week=%d", wk.ID), nil),
	)
	require.Equal(t, http.StatusOK, recapRec.Code)
	recapBody := html.UnescapeString(recapRec.Body.String())
	assert.Contains(t, recapBody, "Cut ~$5")
	assert.Contains(t, recapBody, "Cut <$1")
	assert.Contains(t, recapBody, "Tough Beat")
	assert.Contains(t, recapBody, "Book Donation")
	assert.NotContains(t, recapBody, "Parlay A")
	assert.NotContains(t, recapBody, "Parlay D")
}

func TestRecordBookDollarPLWithAndWithoutProtectionFee(t *testing.T) {
	t.Parallel()

	cases := []struct {
		name              string
		result            parlay.Result
		wantUnprotectedPL string
		wantProtectedPL   string
	}{
		{
			name:              "WON",
			result:            parlay.Won,
			wantUnprotectedPL: "+$40.00",
			wantProtectedPL:   "+$39.70",
		},
		{
			name:              "LOST",
			result:            parlay.Lost,
			wantUnprotectedPL: "-$10.00",
			wantProtectedPL:   "-$10.30",
		},
		{
			name:              "PUSH",
			result:            parlay.Push,
			wantUnprotectedPL: "$0.00",
			wantProtectedPL:   "-$0.30",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			f := newSlipFixture(t, 2)
			ctx := t.Context()

			bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-prot@example.com", "google-bob-prot", "")
			require.NoError(t, err)
			_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
			require.NoError(t, err)

			wk, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
			require.NoError(t, err)
			slip, err := f.store.CreateSlip(
				ctx, f.group.ID, wk.ID, nil, "Week 1", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
			)
			require.NoError(t, err)

			legAda, err := f.store.CreateLeg(ctx, db.Leg{
				SlipID: slip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
			})
			require.NoError(t, err)
			require.NoError(t, f.store.SetLegResult(ctx, legAda.ID, tc.result, f.user.Name))

			legBob, err := f.store.CreateLeg(ctx, db.Leg{
				SlipID: slip.ID, UserID: bob.ID, MarketType: "ML", Selection: "KC ML", Odds: 150,
			})
			require.NoError(t, err)
			require.NoError(t, f.store.SetLegResult(ctx, legBob.ID, tc.result, bob.Name))

			require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, tc.result, db.SlipGraded))

			// Ada logs without protection fee (0%); Bob logs with 3% protection fee.
			_, err = f.store.UpsertWager(ctx, db.Wager{
				SlipID: slip.ID, UserID: f.user.ID, Stake: 10, Odds: 400, ProtectionFeePct: 0,
			})
			require.NoError(t, err)
			_, err = f.store.UpsertWager(ctx, db.Wager{
				SlipID: slip.ID, UserID: bob.ID, Stake: 10, Odds: 400, ProtectionFeePct: 3,
			})
			require.NoError(t, err)

			rec := httptest.NewRecorder()
			f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
			require.Equal(t, http.StatusOK, rec.Code)
			body := html.UnescapeString(rec.Body.String())

			assert.Contains(t, body, tc.wantUnprotectedPL)
			assert.Contains(t, body, tc.wantProtectedPL)

			// Member detail page also reflects Bob's protected DollarPL.
			memRec := httptest.NewRecorder()
			memURL := fmt.Sprintf("/record/members/%d?season=2025", bob.ID)
			f.handler.ServeHTTP(
				memRec,
				httptest.NewRequestWithContext(ctx, http.MethodGet, memURL, nil),
			)
			require.Equal(t, http.StatusOK, memRec.Code)
			assert.Contains(t, html.UnescapeString(memRec.Body.String()), tc.wantProtectedPL)
		})
	}
}

func TestRecordBookPickEmEmptyStateAndInvalidSeason(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?mode=pickem&season=2026", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `data-record-mode-toggle`)
	assert.Contains(t, body, `href="/record?season=2026"`)
	assert.Contains(t, body, `href="/record?mode=pickem&season=2026"`)
	assert.Contains(t, body, "No graded Pick-Em picks yet for the 2026 season.")
	assert.Contains(t, body, `href="/pickem"`)

	bad := httptest.NewRecorder()
	f.handler.ServeHTTP(
		bad,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?mode=pickem&season=abc", nil),
	)
	assert.Equal(t, http.StatusBadRequest, bad.Code)
}

func TestRecordBookPickEmToggleAndParlayIsolation(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-pickem-rec@example.com", "google-bob-pickem-rec", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	outsider, err := f.store.CreateUserWithIdentity(
		ctx,
		"Eve",
		"eve-pickem-rec@example.com",
		"google-eve-pickem-rec",
		"",
	)
	require.NoError(t, err)

	// Graded 2025 parlay slip: 1-0-0, +1.00u.
	wk1, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wk2, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)

	slip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk1.ID, nil, "Parlay Week 1", db.SlateScopeFullWeek, 1, []int64{f.user.ID},
	)
	require.NoError(t, err)
	leg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: slip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))

	// Seed 6 final games across two weeks for Pick-Em qualification.
	score24, score17, score20 := 24, 17, 20
	kickoffBase := time.Date(2025, time.September, 7, 17, 0, 0, 0, time.UTC)
	games := make([]db.Game, 0, 6)
	for i := range 6 {
		wk := wk1
		if i >= 3 {
			wk = wk2
		}
		homeScore, awayScore := &score24, &score17
		if i == 5 {
			homeScore, awayScore = &score20, &score20
		}
		g := db.Game{
			ID:        fmt.Sprintf("pk-rec-g%d", i+1),
			WeekID:    wk.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   kickoffBase.Add(time.Duration(i) * time.Hour),
			Status:    db.GameFinal,
			HomeScore: homeScore,
			AwayScore: awayScore,
		}
		_, err = f.store.UpsertGame(ctx, g)
		require.NoError(t, err)
		games = append(games, g)
	}

	// Ada: 5 WON, 1 PUSH (not qualified, 5 decided). Bob: 4 WON, 2 LOST (Wait: g6 is PUSH so 3W/2L).
	// Make Ada pick BUF on g1-g6; Bob picks KC on g1-g2, BUF on g3-g5.
	var updates []db.PickEmGradeUpdate
	for i, g := range games {
		adaPick, err := f.store.UpsertPickEmPick(
			ctx,
			f.group.ID,
			g.WeekID,
			g.ID,
			f.user.ID,
			"BUF",
			g.Kickoff.Add(-time.Hour),
		)
		require.NoError(t, err)
		adaRes := parlay.Won
		if i == 5 {
			adaRes = parlay.Push
		}
		updates = append(updates, db.PickEmGradeUpdate{ID: adaPick.ID, Result: adaRes})

		bobTeam := "BUF"
		bobRes := parlay.Won
		if i < 2 {
			bobTeam = "KC"
			bobRes = parlay.Lost
		} else if i == 5 {
			bobRes = parlay.Push
		}
		bobPick, err := f.store.UpsertPickEmPick(
			ctx,
			f.group.ID,
			g.WeekID,
			g.ID,
			bob.ID,
			bobTeam,
			g.Kickoff.Add(-time.Hour),
		)
		require.NoError(t, err)
		updates = append(updates, db.PickEmGradeUpdate{ID: bobPick.ID, Result: bobRes})
	}
	_, err = f.store.GradePickEmPicks(ctx, updates)
	require.NoError(t, err)

	// 1. Parlay Record Book must remain completely isolated from Pick-Em picks.
	parlayRec := httptest.NewRecorder()
	f.handler.ServeHTTP(parlayRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, parlayRec.Code)
	parlayBody := html.UnescapeString(parlayRec.Body.String())
	assert.Contains(t, parlayBody, "1-0-0")
	assert.Contains(t, parlayBody, "1 graded slip")
	assert.Contains(t, parlayBody, "+1.00u")
	assert.NotContains(t, parlayBody, "data-pickem-leaderboard")
	assert.NotContains(t, parlayBody, "Pick-Em leaderboard")

	// 2. Pick-Em Record Book shows Pick-Em stats, weekly breakdown, and no parlay slip info.
	spy := &spyOddsRefresher{}
	pickEmH := pickEmHandler(t, f.store, f.user, &f.group, kickoffBase.Add(48*time.Hour), spy)
	pickEmRec := httptest.NewRecorder()
	pickEmH.ServeHTTP(
		pickEmRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?mode=pickem&season=2025", nil),
	)
	require.Equal(t, http.StatusOK, pickEmRec.Code)
	pickEmBody := html.UnescapeString(pickEmRec.Body.String())
	assert.Contains(t, pickEmBody, "data-pickem-leaderboard")
	assert.Contains(t, pickEmBody, "8-2-2")
	assert.Contains(t, pickEmBody, "12 graded picks")
	assert.Contains(t, pickEmBody, "80.0%")
	assert.Contains(t, pickEmBody, "5-0-1")
	assert.Contains(t, pickEmBody, "3-2-1")
	assert.Contains(t, pickEmBody, fmt.Sprintf(`href="/record/members/%d?mode=pickem&season=2025"`, f.user.ID))
	assert.Contains(t, pickEmBody, `data-record-chart="pickem-trend"`)
	assert.Contains(t, pickEmBody, `viewBox="0 0 320 124"`)
	assert.Contains(t, pickEmBody, `>50%</text>`)
	assert.Contains(t, pickEmBody, `hx-get="/record/parts/history?mode=pickem&season=2025"`)
	assert.NotContains(t, pickEmBody, "data-pickem-weekly")
	assert.NotContains(t, pickEmBody, `data-record-chart="units-curve"`)
	assert.NotContains(t, pickEmBody, `data-record-chart="versus-trend"`)
	assert.NotContains(t, pickEmBody, "Parlay Week 1")
	assert.NotContains(t, pickEmBody, "Units P/L")
	pickEmHistory := html.UnescapeString(
		getRecordPart(t, f, "/record/parts/history?mode=pickem&season=2025").Body.String(),
	)
	assert.Contains(t, pickEmHistory, "data-pickem-weekly")
	assert.Contains(t, pickEmHistory, "Week 2")
	assert.Contains(t, pickEmHistory, "Week 1")
	assert.NotContains(t, pickEmHistory, "Parlay Week 1")
	assert.Empty(t, spy.calls, "Pick-Em Record Book must not trigger metered odds calls")

	// 3. Member Pick-Em history page renders member's graded picks and scores.
	memRec := httptest.NewRecorder()
	memURL := fmt.Sprintf("/record/members/%d?mode=pickem&season=2025", f.user.ID)
	pickEmH.ServeHTTP(memRec, httptest.NewRequestWithContext(ctx, http.MethodGet, memURL, nil))
	require.Equal(t, http.StatusOK, memRec.Code)
	memBody := html.UnescapeString(memRec.Body.String())
	assertBackLink(t, memBody, "/record?mode=pickem&season=2025")
	assert.Contains(t, memBody, `href="/record?mode=pickem&season=2025"`)
	assert.Contains(t, memBody, "5-0-1")
	assert.Contains(t, memBody, `data-record-section="history"`)
	assert.Contains(
		t,
		memBody,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=pickem&season=2025"`, f.user.ID),
	)
	assert.Contains(t, memBody, `data-record-chart="member-pickem-trend"`)
	assert.Contains(t, memBody, `>50%</text>`)
	assert.NotContains(t, memBody, `data-pickem-history`)
	assert.NotContains(t, memBody, `data-record-chart="member-coop-trend"`)
	assert.NotContains(t, memBody, `data-record-chart="member-versus-trend"`)
	memHistory := html.UnescapeString(
		getRecordPart(
			t, f, fmt.Sprintf("/record/members/%d/parts/history?mode=pickem&season=2025", f.user.ID),
		).Body.String(),
	)
	assert.Contains(t, memHistory, `data-pickem-history`)
	assert.Contains(t, memHistory, "Picked")
	assert.Contains(t, memHistory, "BUF")
	assert.Contains(t, memHistory, "WON")
	assert.Contains(t, memHistory, "PUSH")
	assert.Empty(t, spy.calls)

	// 4. Non-member returns 404.
	outsiderRec := httptest.NewRecorder()
	outsiderURL := fmt.Sprintf("/record/members/%d?mode=pickem&season=2025", outsider.ID)
	pickEmH.ServeHTTP(outsiderRec, httptest.NewRequestWithContext(ctx, http.MethodGet, outsiderURL, nil))
	assert.Equal(t, http.StatusNotFound, outsiderRec.Code)
}

func TestRecordBookVersusEmptyStateAndInvalidSeason(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)

	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		rec,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?mode=versus&season=2026", nil),
	)
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())
	assert.Contains(t, body, `data-record-mode-toggle`)
	assert.Contains(t, body, `>Co-Op</a>`)
	assert.Contains(t, body, `>Versus</a>`)
	assert.Contains(t, body, `>Pick-Em</a>`)
	assert.Contains(t, body, `href="/record?season=2026"`)
	assert.Contains(t, body, `href="/record?mode=versus&season=2026"`)
	assert.Contains(t, body, `href="/record?mode=pickem&season=2026"`)
	assert.Contains(t, body, "No graded Versus matches yet for the 2026 season.")
	assert.Contains(t, body, `href="/slips/new"`)

	bad := httptest.NewRecorder()
	f.handler.ServeHTTP(
		bad,
		httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/record?mode=versus&season=abc", nil),
	)
	assert.Equal(t, http.StatusBadRequest, bad.Code)
}

func TestRecordBookVersusToggleIsolationAndMemberHistory(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-versus-rec@example.com", "google-bob-versus-rec", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	outsider, err := f.store.CreateUserWithIdentity(
		ctx,
		"Eve",
		"eve-versus-rec@example.com",
		"google-eve-versus-rec",
		"",
	)
	require.NoError(t, err)

	wk1, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wk2, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)

	// Graded Co-Op slip in Week 1: must not leak into Versus.
	coopSlip, err := f.store.CreateSlip(
		ctx, f.group.ID, wk1.ID, nil, "Co-Op Week 1", db.SlateScopeFullWeek, 1, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	coopLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: coopSlip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "PHI ML", Odds: 100,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, coopLeg.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, coopSlip.ID, parlay.Won, db.SlipGraded))

	// Graded Versus slip 1 (Week 1): Ada cashes (2/2) -> beats The House; Bob busts (1/2).
	vSlip1, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		wk1.ID,
		nil,
		"Versus Duel 1",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.user.ID, bob.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRulePerLeg, MinPct: new(40), MaxPct: new(60)},
		},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		odds   int
		res    parlay.Result
	}{
		{f.user.ID, "BUF ML", 100, parlay.Won},
		{f.user.ID, "KC ML", 100, parlay.Won},
		{bob.ID, "DET ML", 100, parlay.Won},
		{bob.ID, "NYJ ML", 100, parlay.Lost},
	} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: vSlip1.ID, UserID: spec.userID, MarketType: "ML", Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.res, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, vSlip1.ID, parlay.Won, db.SlipGraded))

	// Ada logs a wager on Versus Duel 1 (+$30.00 net profit at +300).
	_, err = f.store.UpsertWager(ctx, db.Wager{
		SlipID: vSlip1.ID, UserID: f.user.ID, Stake: 10, Odds: 300,
	})
	require.NoError(t, err)

	// Graded Versus slip 2 (Week 2): nobody cashes -> The House wins 1st.
	vSlip2, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		wk2.ID,
		nil,
		"Versus Duel 2",
		db.SlateScopeFullWeek,
		1,
		[]int64{f.user.ID, bob.ID},
		db.SlipCreateOptions{
			Mode:  db.SlipModeVersus,
			Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone},
		},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		sel    string
		odds   int
		res    parlay.Result
	}{
		{f.user.ID, "SF ML", -110, parlay.Lost},
		{bob.ID, "DAL ML", 120, parlay.Lost},
	} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: vSlip2.ID, UserID: spec.userID, MarketType: "ML", Selection: spec.sel, Odds: spec.odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.res, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, vSlip2.ID, parlay.Lost, db.SlipGraded))

	// 1. Co-Op Record Book must ignore both Versus slips.
	coopRec := httptest.NewRecorder()
	f.handler.ServeHTTP(coopRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, coopRec.Code)
	coopBody := html.UnescapeString(coopRec.Body.String())
	assert.Contains(t, coopBody, "1-0-0")
	assert.Contains(t, coopBody, "1 graded slip")
	assert.NotContains(t, coopBody, "data-versus-leaderboard")
	assert.NotContains(t, coopBody, "Versus Duel 1")

	// 2. Versus Record Book shows House summary, leaderboard, and newest-first slip list.
	vRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		vRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?mode=versus&season=2025", nil),
	)
	require.Equal(t, http.StatusOK, vRec.Code)
	vBody := html.UnescapeString(vRec.Body.String())
	assert.Contains(t, vBody, "data-versus-summary")
	assert.Contains(t, vBody, "data-versus-leaderboard")
	assert.Contains(t, vBody, "Group beat House")
	assert.Contains(t, vBody, "The House wins")
	assert.Contains(t, vBody, "Total cashers")
	assert.Contains(t, vBody, "+$30.00")
	assert.Contains(t, vBody, "+2.00u")
	assert.Contains(t, vBody, fmt.Sprintf(`href="/record/members/%d?mode=versus&season=2025"`, f.user.ID))
	assert.Contains(t, vBody, `data-record-chart="versus-trend"`)
	assert.Contains(t, vBody, `viewBox="0 0 320 124"`)
	assert.Contains(t, vBody, fmt.Sprintf(`data-href="/slips/%d"`, vSlip1.ID))
	assert.Contains(t, vBody, fmt.Sprintf(`data-href="/slips/%d"`, vSlip2.ID))
	assert.Contains(t, vBody, `hx-get="/record/parts/history?mode=versus&season=2025"`)
	assert.NotContains(t, vBody, "data-versus-slips")
	assert.NotContains(t, vBody, `data-record-chart="units-curve"`)
	assert.NotContains(t, vBody, `data-record-chart="pickem-trend"`)
	assert.NotContains(t, vBody, "Co-Op Week 1")
	assert.NotContains(t, vBody, "PHI ML")

	// The history part renders the newest-first Versus slip list.
	vHistory := html.UnescapeString(
		getRecordPart(t, f, "/record/parts/history?mode=versus&season=2025").Body.String(),
	)
	assert.Contains(t, vHistory, "data-versus-slips")
	assert.Contains(t, vHistory, "Versus Duel 1")
	assert.Contains(t, vHistory, "Versus Duel 2")
	assert.Contains(t, vHistory, "Winner: The House")
	assert.Contains(t, vHistory, "Winner: "+f.user.Name)
	slipsStart := strings.Index(vHistory, "data-versus-slips")
	require.Positive(t, slipsStart)
	slipsBody := vHistory[slipsStart:]
	idx2 := strings.Index(slipsBody, "Versus Duel 2")
	idx1 := strings.Index(slipsBody, "Versus Duel 1")
	require.Positive(t, idx2)
	require.Positive(t, idx1)
	assert.Less(t, idx2, idx1)

	// 3. Member Versus history page renders entered matches, legs, and House badges.
	memRec := httptest.NewRecorder()
	memURL := fmt.Sprintf("/record/members/%d?mode=versus&season=2025", f.user.ID)
	f.handler.ServeHTTP(memRec, httptest.NewRequestWithContext(ctx, http.MethodGet, memURL, nil))
	require.Equal(t, http.StatusOK, memRec.Code)
	memBody := html.UnescapeString(memRec.Body.String())
	assertBackLink(t, memBody, "/record?mode=versus&season=2025")
	assert.Contains(t, memBody, `href="/record?mode=versus&season=2025"`)
	assert.Contains(t, memBody, "+$30.00")
	assert.Contains(t, memBody, `data-record-section="history"`)
	assert.Contains(
		t,
		memBody,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=versus&season=2025"`, f.user.ID),
	)
	assert.Contains(t, memBody, `data-record-chart="member-versus-trend"`)
	assert.Contains(t, memBody, fmt.Sprintf(`data-href="/slips/%d"`, vSlip1.ID))
	assert.Contains(t, memBody, fmt.Sprintf(`data-href="/slips/%d"`, vSlip2.ID))
	assert.NotContains(t, memBody, `data-versus-history`)
	assert.NotContains(t, memBody, `data-record-chart="member-coop-trend"`)
	assert.NotContains(t, memBody, `data-record-chart="member-pickem-trend"`)
	assert.NotContains(t, memBody, "PHI ML")
	memHistory := html.UnescapeString(
		getRecordPart(
			t, f, fmt.Sprintf("/record/members/%d/parts/history?mode=versus&season=2025", f.user.ID),
		).Body.String(),
	)
	assert.Contains(t, memHistory, `data-versus-history`)
	assert.Contains(t, memHistory, "Beat The House")
	assert.Contains(t, memHistory, "Lost to House")
	assert.Contains(t, memHistory, "BUF ML")
	assert.Contains(t, memHistory, "SF ML")
	assert.NotContains(t, memHistory, "PHI ML")

	// 4. Non-member returns 404 on Versus member history.
	outsiderRec := httptest.NewRecorder()
	outsiderURL := fmt.Sprintf("/record/members/%d?mode=versus&season=2025", outsider.ID)
	f.handler.ServeHTTP(outsiderRec, httptest.NewRequestWithContext(ctx, http.MethodGet, outsiderURL, nil))
	assert.Equal(t, http.StatusNotFound, outsiderRec.Code)
}

func TestRecordBookCoOpChartsPopulatedAndLowSample(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-coop-charts@example.com", "google-bob-coop-charts", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	wk1, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wk2, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)
	wkLow, err := f.store.UpsertWeek(ctx, 2024, 2, 1)
	require.NoError(t, err)

	kickoff := time.Date(2025, 9, 7, 17, 0, 0, 0, time.UTC)
	kickoff2 := time.Date(2025, 9, 14, 17, 0, 0, 0, time.UTC)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:       "g-charts-2025-1",
		WeekID:   wk1.ID,
		HomeTeam: "BUF",
		AwayTeam: "MIA",
		HomeName: "Buffalo Bills",
		AwayName: "Miami Dolphins",
		Kickoff:  kickoff,
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:       "g-charts-2025-2",
		WeekID:   wk2.ID,
		HomeTeam: "KC",
		AwayTeam: "NYJ",
		HomeName: "Kansas City Chiefs",
		AwayName: "New York Jets",
		Kickoff:  kickoff2,
		Status:   db.GameFinal,
		Indoor:   true,
	})
	require.NoError(t, err)
	linesBody := `[
		{
			"id": "g-charts-2025-1",
			"commence_time": "2025-09-07T17:00:00Z",
			"home_team": "Buffalo Bills",
			"away_team": "Miami Dolphins",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "h2h",
						"outcomes": [
							{"name": "Buffalo Bills", "price": -110},
							{"name": "Miami Dolphins", "price": -110}
						]
					}]
				}
			]
		},
		{
			"id": "g-charts-2025-2",
			"commence_time": "2025-09-14T17:00:00Z",
			"home_team": "Kansas City Chiefs",
			"away_team": "New York Jets",
			"bookmakers": [
				{
					"key": "pinnacle",
					"markets": [{
						"key": "h2h",
						"outcomes": [
							{"name": "Kansas City Chiefs", "price": -110},
							{"name": "New York Jets", "price": -110}
						]
					}]
				}
			]
		}
	]`
	require.NoError(t, f.store.SaveAPIResponse(ctx, archive.Record{
		Source:    "odds",
		Key:       db.ArchiveOddsLinesKey,
		Method:    "GET",
		URL:       "https://example.test/odds",
		Status:    200,
		FetchedAt: kickoff.Add(-30 * time.Minute),
		Body:      []byte(linesBody),
	}))

	// Populated 2025 season: 2 replay-graded slips and 2 qualified members (6+ decided legs each).
	slipWin, err := f.store.CreateSlip(
		ctx, f.group.ID, wk1.ID, nil, "Charts Win", db.SlateScopeFullWeek, 5, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	for i := range 6 {
		legAda, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID:     slipWin.ID,
			UserID:     f.user.ID,
			GameID:     new("g-charts-2025-1"),
			MarketType: "ML",
			Team:       new("BUF"),
			Side:       new("TEAM"),
			Selection:  fmt.Sprintf("BUF ML %d", i+1),
			Odds:       -110,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, legAda.ID, parlay.Won, f.user.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slipWin.ID, parlay.Won, db.SlipGraded))

	slipLoss, err := f.store.CreateSlip(
		ctx, f.group.ID, wk2.ID, nil, "Charts Loss", db.SlateScopeFullWeek, 5, []int64{f.user.ID, bob.ID},
	)
	require.NoError(t, err)
	for i := range 6 {
		res := parlay.Lost
		if i < 2 {
			res = parlay.Won
		}
		legBob, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID:     slipLoss.ID,
			UserID:     bob.ID,
			GameID:     new("g-charts-2025-2"),
			MarketType: "ML",
			Team:       new("NYJ"),
			Side:       new("TEAM"),
			Selection:  fmt.Sprintf("NYJ ML %d", i+1),
			Odds:       110,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, legBob.ID, res, bob.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, slipLoss.ID, parlay.Lost, db.SlipGraded))

	// Low-sample 2024 season: 1 graded slip and 1 member -> all charts must stay hidden.
	slipLow, err := f.store.CreateSlip(
		ctx, f.group.ID, wkLow.ID, nil, "Solo Slip", db.SlateScopeFullWeek, 1, []int64{f.user.ID},
	)
	require.NoError(t, err)
	legLow, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID:     slipLow.ID,
		UserID:     f.user.ID,
		MarketType: "ML",
		Selection:  "KC ML",
		Odds:       -110,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, legLow.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, slipLow.ID, parlay.Won, db.SlipGraded))

	// 1. Populated season renders all three inline SVG charts with drill-down links.
	f.warmRecordGrades(t, 2025)
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2025", nil))
	require.Equal(t, http.StatusOK, rec.Code)
	body := html.UnescapeString(rec.Body.String())

	assert.Contains(t, body, `data-record-chart="units-curve"`)
	assert.Contains(t, body, `data-record-chart="skill-chalk"`)
	assert.Contains(t, body, `data-chart-point`)
	assert.Contains(t, body, `data-chart-popover`)
	assert.Contains(t, body, `viewBox="0 0 320 124"`)
	assert.Contains(t, body, `viewBox="0 0 320 168"`)
	assert.Contains(t, body, fmt.Sprintf(`data-href="/slips/%d"`, slipWin.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/slips/%d"`, slipLoss.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/record/members/%d?season=2025"`, f.user.ID))
	assert.Contains(t, body, fmt.Sprintf(`data-href="/record/members/%d?season=2025"`, bob.ID))
	assert.Contains(t, body, "Beating Vegas")
	assert.Contains(t, body, "Donating")

	reportBody := html.UnescapeString(getRecordPart(t, f, "/record/parts/report?season=2025").Body.String())
	assert.Contains(t, reportBody, `data-record-chart="process-matrix"`)
	assert.Contains(t, reportBody, `viewBox="0 0 320 160"`)
	assert.Contains(t, reportBody, "Flagged")
	assert.Contains(t, reportBody, "Not flagged")
	assert.Contains(t, reportBody, "position inside a column is the book’s cut")
	assert.NotContains(t, reportBody, "B/C 73")
	assert.NotContains(t, reportBody, "Parlay score")

	// 2. Low-sample season hides all three charts cleanly with no empty chart boxes.
	recLow := httptest.NewRecorder()
	f.handler.ServeHTTP(recLow, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2024", nil))
	require.Equal(t, http.StatusOK, recLow.Code)
	bodyLow := html.UnescapeString(recLow.Body.String())

	assert.Contains(t, bodyLow, "1-0-0")
	assert.NotContains(t, bodyLow, `data-record-chart="units-curve"`)
	assert.NotContains(t, bodyLow, `data-record-chart="skill-chalk"`)
	assert.NotContains(t, bodyLow, `data-record-chart="process-matrix"`)
	assert.NotContains(t, bodyLow, `data-chart-popover`)
	reportLow := html.UnescapeString(getRecordPart(t, f, "/record/parts/report?season=2024").Body.String())
	assert.NotContains(t, reportLow, `data-record-chart="process-matrix"`)
}

func TestRecordAndWeekMatchLogEmblemsAndOutcomeStamps(t *testing.T) {
	t.Parallel()

	f := newModeWebFixture(t, true)
	ctx := t.Context()

	// Multi-member graded Co-Op slip -> CO emblem.
	coopSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		f.week.ID,
		nil,
		"Team Ticket",
		db.SlateScopeSundayMain,
		1,
		[]int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	for _, userID := range []int64{f.ada.ID, f.ben.ID} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: coopSlip.ID, UserID: userID, MarketType: "ML", Selection: "BUF ML", Odds: -110,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, f.ada.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, coopSlip.ID, parlay.Won, db.SlipGraded))

	// One-member Co-Op slip in a multi-person group -> 1P emblem.
	soloSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		f.week.ID,
		nil,
		"Solo Flyer",
		db.SlateScopeSundayMain,
		1,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	soloLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: soloSlip.ID, UserID: f.ada.ID, MarketType: "ML", Selection: "KC ML", Odds: 100,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, soloLeg.ID, parlay.Lost, f.ada.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, soloSlip.ID, parlay.Lost, db.SlipGraded))

	// Graded Versus round where The House takes 1st -> HOUSE stamp.
	houseSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		f.week.ID,
		nil,
		"House Round",
		db.SlateScopeSundayMain,
		1,
		[]int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, userID := range []int64{f.ada.ID, f.ben.ID} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: houseSlip.ID, UserID: userID, MarketType: "ML", Selection: "SF ML", Odds: 100,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Lost, f.ada.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, houseSlip.ID, parlay.Lost, db.SlipGraded))

	// Graded Versus round where Ada cashes -> 1ST / 2 stamp.
	adaSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		f.week.ID,
		nil,
		"Ada Round",
		db.SlateScopeSundayMain,
		1,
		[]int64{f.ada.ID, f.ben.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus, Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone}},
	)
	require.NoError(t, err)
	for _, spec := range []struct {
		userID int64
		result parlay.Result
	}{
		{f.ada.ID, parlay.Won},
		{f.ben.ID, parlay.Lost},
	} {
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: adaSlip.ID, UserID: spec.userID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.result, f.ada.Name))
	}
	require.NoError(t, f.store.SetSlipGrade(ctx, adaSlip.ID, parlay.Won, db.SlipGraded))

	weekRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		weekRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("/groups/%d/week", f.group.ID), nil),
	)
	require.Equal(t, http.StatusOK, weekRec.Code)
	weekBody := html.UnescapeString(weekRec.Body.String())
	assert.Contains(t, weekBody, `data-match-log="recent"`)
	assert.Contains(t, weekBody, `data-match-log-row`)
	assert.Contains(t, weekBody, `class="ui-mode-emblem ui-mode-emblem--log"`)
	assert.Contains(t, weekBody, `data-mode="coop"`)
	assert.Contains(t, weekBody, `data-mode="single_player"`)
	assert.Contains(t, weekBody, `data-mode="versus"`)
	assert.Contains(t, weekBody, `>CO</span>`)
	assert.Contains(t, weekBody, `>1P</span>`)
	assert.Contains(t, weekBody, `>VS</span>`)
	assert.Contains(t, weekBody, `data-outcome-stamp="won"`)
	assert.Contains(t, weekBody, `data-outcome-stamp="lost"`)
	assert.Contains(t, weekBody, `>HOUSE</span>`)
	assert.Contains(t, weekBody, `>1ST / 2</span>`)
	assert.Contains(t, weekBody, "Team Ticket")
	assert.Contains(t, weekBody, "Solo Flyer")

	recRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		recRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?season=2026", nil),
	)
	require.Equal(t, http.StatusOK, recRec.Code)
	recBody := html.UnescapeString(recRec.Body.String())
	assert.Contains(t, recBody, `hx-get="/record/parts/history?season=2026"`)
	assert.NotContains(t, recBody, `data-match-log="coop"`)
	recHistory := html.UnescapeString(
		getRecordPartFromHandler(t, f.handler, "/record/parts/history?season=2026").Body.String(),
	)
	assert.Contains(t, recHistory, `data-match-log="coop"`)
	assert.Contains(t, recHistory, `data-match-log-row`)
	assert.Contains(t, recHistory, `data-mode="coop"`)
	assert.Contains(t, recHistory, `data-mode="single_player"`)
	assert.Contains(t, recHistory, `>CO</span>`)
	assert.Contains(t, recHistory, `>1P</span>`)
	assert.Contains(t, recHistory, `data-outcome-stamp`)
	assert.Contains(t, recHistory, "WON")
	assert.Contains(t, recHistory, "LOST")
	assert.Contains(t, recHistory, "Team Ticket")
	assert.Contains(t, recHistory, "Solo Flyer")

	versusRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		versusRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?mode=versus&season=2026", nil),
	)
	require.Equal(t, http.StatusOK, versusRec.Code)
	versusBody := html.UnescapeString(versusRec.Body.String())
	assert.Contains(t, versusBody, `hx-get="/record/parts/history?mode=versus&season=2026"`)
	assert.NotContains(t, versusBody, `data-match-log="versus"`)
	versusHistory := html.UnescapeString(
		getRecordPartFromHandler(t, f.handler, "/record/parts/history?mode=versus&season=2026").Body.String(),
	)
	assert.Contains(t, versusHistory, `data-match-log="versus"`)
	assert.Contains(t, versusHistory, `data-match-log-row`)
	assert.Contains(t, versusHistory, `data-mode="versus"`)
	assert.Contains(t, versusHistory, `>VS</span>`)
	assert.Contains(t, versusHistory, `>HOUSE</span>`)
	assert.Contains(t, versusHistory, `>1ST / 2</span>`)
	assert.Contains(t, versusHistory, "Winner: The House")
	assert.Contains(t, versusHistory, "Winner: "+f.ada.Name)
	assert.Contains(t, versusHistory, "House Round")
	assert.Contains(t, versusHistory, "Ada Round")
}

func TestRecordBookModeAndMemberTrendChartsLowSample(t *testing.T) {
	t.Parallel()

	f := newSlipFixture(t, 2)
	ctx := t.Context()

	wk, err := f.store.UpsertWeek(ctx, 2024, 2, 1)
	require.NoError(t, err)

	// 1 graded Versus match -> both versus-trend and member-versus-trend stay hidden.
	vSlip, err := f.store.CreateSlipWithOptions(
		ctx,
		f.group.ID,
		wk.ID,
		nil,
		"Solo Versus",
		db.SlateScopeFullWeek,
		1,
		[]int64{f.user.ID},
		db.SlipCreateOptions{Mode: db.SlipModeVersus},
	)
	require.NoError(t, err)
	vLeg, err := f.store.CreateLeg(ctx, db.Leg{
		SlipID: vSlip.ID, UserID: f.user.ID, MarketType: "ML", Selection: "BUF ML", Odds: 100,
	})
	require.NoError(t, err)
	require.NoError(t, f.store.SetLegResult(ctx, vLeg.ID, parlay.Won, f.user.Name))
	require.NoError(t, f.store.SetSlipGrade(ctx, vSlip.ID, parlay.Won, db.SlipGraded))

	// 1 graded Pick-Em week -> both pickem-trend and member-pickem-trend stay hidden.
	score24, score17 := 24, 17
	kickoff := time.Date(2024, time.September, 8, 17, 0, 0, 0, time.UTC)
	_, err = f.store.UpsertGame(ctx, db.Game{
		ID:        "pk-low-g1",
		WeekID:    wk.ID,
		HomeTeam:  "BUF",
		AwayTeam:  "KC",
		Kickoff:   kickoff,
		Status:    db.GameFinal,
		HomeScore: &score24,
		AwayScore: &score17,
	})
	require.NoError(t, err)
	pick, err := f.store.UpsertPickEmPick(
		ctx,
		f.group.ID,
		wk.ID,
		"pk-low-g1",
		f.user.ID,
		"BUF",
		kickoff.Add(-time.Hour),
	)
	require.NoError(t, err)
	_, err = f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{{ID: pick.ID, Result: parlay.Won}})
	require.NoError(t, err)

	vRec := httptest.NewRecorder()
	f.handler.ServeHTTP(
		vRec,
		httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?mode=versus&season=2024", nil),
	)
	require.Equal(t, http.StatusOK, vRec.Code)
	assert.NotContains(t, html.UnescapeString(vRec.Body.String()), `data-record-chart=`)

	vMemRec := httptest.NewRecorder()
	vMemURL := fmt.Sprintf("/record/members/%d?mode=versus&season=2024", f.user.ID)
	f.handler.ServeHTTP(vMemRec, httptest.NewRequestWithContext(ctx, http.MethodGet, vMemURL, nil))
	require.Equal(t, http.StatusOK, vMemRec.Code)
	assert.NotContains(t, html.UnescapeString(vMemRec.Body.String()), `data-record-chart=`)

	pickEmH := pickEmHandler(t, f.store, f.user, &f.group, kickoff.Add(24*time.Hour), &spyOddsRefresher{})
	pRec := httptest.NewRecorder()
	pickEmH.ServeHTTP(pRec, httptest.NewRequestWithContext(ctx, http.MethodGet, "/record?mode=pickem&season=2024", nil))
	require.Equal(t, http.StatusOK, pRec.Code)
	assert.NotContains(t, html.UnescapeString(pRec.Body.String()), `data-record-chart=`)

	pMemRec := httptest.NewRecorder()
	pMemURL := fmt.Sprintf("/record/members/%d?mode=pickem&season=2024", f.user.ID)
	pickEmH.ServeHTTP(pMemRec, httptest.NewRequestWithContext(ctx, http.MethodGet, pMemURL, nil))
	require.Equal(t, http.StatusOK, pMemRec.Code)
	assert.NotContains(t, html.UnescapeString(pMemRec.Body.String()), `data-record-chart=`)
}
