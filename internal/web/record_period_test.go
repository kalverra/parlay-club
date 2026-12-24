package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

type recordPeriodFixture struct {
	*slipFixture
	bob db.User
}

func newRecordPeriodFixture(t *testing.T) *recordPeriodFixture {
	t.Helper()
	ctx := t.Context()
	f := newSlipFixture(t, 2)

	bob, err := f.store.CreateUserWithIdentity(ctx, "Bob", "bob-period@example.com", "google-bob-period", "")
	require.NoError(t, err)
	_, err = f.store.JoinByToken(ctx, bob.ID, f.group.InviteToken)
	require.NoError(t, err)

	wk25a, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	wk25b, err := f.store.UpsertWeek(ctx, 2025, 2, 2)
	require.NoError(t, err)
	wk26a, err := f.store.UpsertWeek(ctx, 2026, 2, 1)
	require.NoError(t, err)

	coopSlip := func(week db.Week, name string, result parlay.Result, userID int64, odds int) db.Slip {
		slip, slipErr := f.store.CreateSlip(
			ctx, f.group.ID, week.ID, nil, name, db.SlateScopeFullWeek, 1, []int64{userID},
		)
		require.NoError(t, slipErr)
		leg, legErr := f.store.CreateLeg(ctx, db.Leg{
			SlipID: slip.ID, UserID: userID, MarketType: "ML", Selection: name + " pick", Odds: odds,
		})
		require.NoError(t, legErr)
		require.NoError(t, f.store.SetLegResult(ctx, leg.ID, result, "Grader"))
		require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, result, db.SlipGraded))
		return slip
	}
	s25Loss := coopSlip(wk25a, "2025 Loss", parlay.Lost, f.user.ID, 100)
	s25Win := coopSlip(wk25b, "2025 Win", parlay.Won, f.user.ID, 200)
	s26Win := coopSlip(wk26a, "2026 Win", parlay.Won, f.user.ID, 100)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: s25Loss.ID, UserID: f.user.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: s25Win.ID, UserID: f.user.ID, Stake: 10, Odds: 200})
	require.NoError(t, err)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: s26Win.ID, UserID: f.user.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)

	versusSlip := func(
		week db.Week,
		name string,
		adaResult, bobResult parlay.Result,
		adaOdds, bobOdds int,
	) db.Slip {
		slip, slipErr := f.store.CreateSlipWithOptions(
			ctx, f.group.ID, week.ID, nil, name, db.SlateScopeSundayMain, 1,
			[]int64{f.user.ID, bob.ID},
			db.SlipCreateOptions{
				Mode:  db.SlipModeVersus,
				Rules: db.VersusRules{ChanceRule: db.ChanceRuleNone},
			},
		)
		require.NoError(t, slipErr)
		for _, spec := range []struct {
			userID int64
			sel    string
			odds   int
			res    parlay.Result
		}{
			{f.user.ID, name + " Ada", adaOdds, adaResult},
			{bob.ID, name + " Bob", bobOdds, bobResult},
		} {
			leg, legErr := f.store.CreateLeg(ctx, db.Leg{
				SlipID: slip.ID, UserID: spec.userID, MarketType: "ML", Selection: spec.sel, Odds: spec.odds,
			})
			require.NoError(t, legErr)
			require.NoError(t, f.store.SetLegResult(ctx, leg.ID, spec.res, "Grader"))
		}
		slipResult := parlay.Lost
		if adaResult == parlay.Won {
			slipResult = parlay.Won
		}
		require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, slipResult, db.SlipGraded))
		return slip
	}
	v25 := versusSlip(wk25a, "Versus 2025", parlay.Won, parlay.Lost, 100, -110)
	v26 := versusSlip(wk26a, "Versus 2026", parlay.Lost, parlay.Won, -110, 120)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: v25.ID, UserID: f.user.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)
	_, err = f.store.UpsertWager(ctx, db.Wager{SlipID: v26.ID, UserID: f.user.ID, Stake: 10, Odds: 100})
	require.NoError(t, err)

	pickEmWeek := func(week db.Week, gameID, adaTeam string) {
		homeScore, awayScore := 24, 17
		_, gameErr := f.store.UpsertGame(ctx, db.Game{
			ID:        gameID,
			WeekID:    week.ID,
			HomeTeam:  "BUF",
			AwayTeam:  "KC",
			Kickoff:   time.Date(week.Season, 9, 7, 17, 0, 0, 0, time.UTC),
			Status:    db.GameFinal,
			HomeScore: &homeScore,
			AwayScore: &awayScore,
		})
		require.NoError(t, gameErr)
		adaPick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, f.user.ID, adaTeam, time.Now(),
		)
		require.NoError(t, pickErr)
		bobTeam := "BUF"
		adaResult, bobResult := parlay.Won, parlay.Lost
		if adaTeam == "BUF" {
			bobTeam = "KC"
		} else {
			adaResult, bobResult = parlay.Lost, parlay.Won
		}
		bobPick, pickErr := f.store.UpsertPickEmPick(
			ctx, f.group.ID, week.ID, gameID, bob.ID, bobTeam, time.Now(),
		)
		require.NoError(t, pickErr)
		_, gradeErr := f.store.GradePickEmPicks(ctx, []db.PickEmGradeUpdate{
			{ID: adaPick.ID, Result: adaResult},
			{ID: bobPick.ID, Result: bobResult},
		})
		require.NoError(t, gradeErr)
	}
	pickEmWeek(wk25a, "pk-period-web-25", "BUF")
	pickEmWeek(wk26a, "pk-period-web-26", "BUF")

	return &recordPeriodFixture{slipFixture: f, bob: bob}
}

// addQualifyingCoOpSlips gives both members enough decided legs for the
// Skill vs. Chalk chart to render its member links.
func (f *recordPeriodFixture) addQualifyingCoOpSlips(t *testing.T) {
	t.Helper()
	ctx := t.Context()
	week, err := f.store.UpsertWeek(ctx, 2025, 2, 1)
	require.NoError(t, err)
	for _, userID := range []int64{f.user.ID, f.bob.ID} {
		for i := range 6 {
			slip, slipErr := f.store.CreateSlip(
				ctx, f.group.ID, week.ID, nil, fmt.Sprintf("Qualify %d-%d", userID, i),
				db.SlateScopeFullWeek, 1, []int64{userID},
			)
			require.NoError(t, slipErr)
			leg, legErr := f.store.CreateLeg(ctx, db.Leg{
				SlipID: slip.ID, UserID: userID, MarketType: "ML",
				Selection: fmt.Sprintf("Qualify pick %d", i), Odds: -110,
			})
			require.NoError(t, legErr)
			require.NoError(t, f.store.SetLegResult(ctx, leg.ID, parlay.Won, "Grader"))
			require.NoError(t, f.store.SetSlipGrade(ctx, slip.ID, parlay.Won, db.SlipGraded))
		}
	}
}

func (f *recordPeriodFixture) get(t *testing.T, path string) string {
	t.Helper()
	rec := httptest.NewRecorder()
	f.handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))
	require.Equal(t, http.StatusOK, rec.Code)
	return html.UnescapeString(rec.Body.String())
}

func (f *recordPeriodFixture) getPart(t *testing.T, path string) string {
	t.Helper()
	return html.UnescapeString(getRecordPart(t, f.slipFixture, path).Body.String())
}

func TestRecordBookAllTimeTwoSeasonsAllModes(t *testing.T) {
	t.Parallel()
	f := newRecordPeriodFixture(t)
	adaID := f.user.ID

	// Co-Op all time combines both seasons and carries the streak across the year.
	all := f.get(t, "/record")
	assert.Contains(t, all, "All time")
	assert.Contains(t, all, `<option value="" selected>All time</option>`)
	assert.Contains(t, all, "2-1-0")
	assert.Contains(t, all, "3 graded slips")
	assert.Contains(t, all, "+2.00u")
	assert.Contains(t, all, "+$20.00")
	assert.Contains(t, all, "2025 · Week 1")
	assert.Contains(t, all, "2025 · Week 2")
	assert.Contains(t, all, "2026 · Week 1")
	assert.Contains(t, all, "2025 Loss")
	assert.Contains(t, all, "2025 Win")
	assert.Contains(t, all, "2026 Win")
	assert.Contains(t, all, fmt.Sprintf(`href="/record/members/%d"`, adaID))
	assert.Contains(t, all, `href="/record"`)
	assert.Contains(t, all, `href="/record?mode=versus"`)
	assert.Contains(t, all, `href="/record?mode=pickem"`)

	season25 := f.get(t, "/record?season=2025")
	assert.Contains(t, season25, "2025 season")
	assert.Contains(t, season25, `<option value="2025" selected>2025 Season</option>`)
	assert.Contains(t, season25, "1-1-0")
	assert.Contains(t, season25, "2 graded slips")
	assert.Contains(t, season25, "+1.00u")
	assert.Contains(t, season25, "+$10.00")
	assert.Contains(t, season25, "2025 Loss")
	assert.Contains(t, season25, "2025 Win")
	assert.NotContains(t, season25, "2026 Win")
	assert.NotContains(t, season25, "2025 · Week 1")
	assert.Contains(t, season25, fmt.Sprintf(`href="/record/members/%d?season=2025"`, adaID))
	assert.Contains(t, season25, `href="/record?mode=versus&season=2025"`)

	season26 := f.get(t, "/record?season=2026")
	assert.Contains(t, season26, "1-0-0")
	assert.Contains(t, season26, "1 graded slip")
	assert.Contains(t, season26, "+1.00u")
	assert.Contains(t, season26, "+$10.00")
	assert.Contains(t, season26, "2026 Win")
	assert.NotContains(t, season26, "2025 Win")

	// Member Co-Op page keeps the period and loads its history lazily.
	memberAll := f.get(t, fmt.Sprintf("/record/members/%d", adaID))
	assertBackLink(t, memberAll, "/record")
	assert.Contains(t, memberAll, "All time")
	assert.Contains(t, memberAll, "3 graded legs")
	assert.Contains(t, memberAll, `data-record-section="history"`)
	assert.Contains(t, memberAll, fmt.Sprintf(`hx-get="/record/members/%d/parts/history"`, adaID))
	memberAllHistory := f.getPart(t, fmt.Sprintf("/record/members/%d/parts/history", adaID))
	assert.Contains(t, memberAllHistory, "2025 · Week 1")
	assert.Contains(t, memberAllHistory, "2026 · Week 1")
	member25 := f.get(t, fmt.Sprintf("/record/members/%d?season=2025", adaID))
	assertBackLink(t, member25, "/record?season=2025")
	assert.Contains(t, member25, "2 graded legs")
	assert.Contains(t, member25, fmt.Sprintf(`hx-get="/record/members/%d/parts/history?season=2025"`, adaID))
	assert.NotContains(t, member25, "2026 Win")
	member25History := f.getPart(t, fmt.Sprintf("/record/members/%d/parts/history?season=2025", adaID))
	assert.Contains(t, member25History, "2025 Win")
	assert.NotContains(t, member25History, "2026 Win")
	assert.NotContains(t, member25History, "2025 · Week 1")

	// Versus all time combines both rounds; named season trims it.
	versusAll := f.get(t, "/record?mode=versus")
	assert.Contains(t, versusAll, "All time")
	assert.Contains(t, versusAll, "Versus 2025")
	assert.Contains(t, versusAll, "Versus 2026")
	assert.Contains(t, versusAll, "2025 · Week 1")
	assert.Contains(t, versusAll, "2026 · Week 1")
	assert.Contains(t, versusAll, "$0.00")
	assert.Contains(t, versusAll, fmt.Sprintf(`href="/record/members/%d?mode=versus"`, adaID))
	versus25 := f.get(t, "/record?mode=versus&season=2025")
	assert.Contains(t, versus25, "2025 season")
	assert.Contains(t, versus25, "Versus 2025")
	assert.NotContains(t, versus25, "Versus 2026")
	assert.Contains(t, versus25, "+$10.00")
	assert.NotContains(t, versus25, "2025 · Week 1")
	assert.Contains(t, versus25, fmt.Sprintf(`href="/record/members/%d?mode=versus&season=2025"`, adaID))
	versus26 := f.get(t, "/record?mode=versus&season=2026")
	assert.Contains(t, versus26, "Versus 2026")
	assert.NotContains(t, versus26, "Versus 2025")
	assert.Contains(t, versus26, "-$10.00")

	versusMemberAll := f.get(t, fmt.Sprintf("/record/members/%d?mode=versus", adaID))
	assertBackLink(t, versusMemberAll, "/record?mode=versus")
	assert.Contains(t, versusMemberAll, fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=versus"`, adaID))
	versusMemberAllHistory := f.getPart(
		t, fmt.Sprintf("/record/members/%d/parts/history?mode=versus", adaID),
	)
	assert.Contains(t, versusMemberAllHistory, "Versus 2025")
	assert.Contains(t, versusMemberAllHistory, "Versus 2026")
	assert.Contains(t, versusMemberAllHistory, "2025 · Week 1")
	assert.Contains(t, versusMemberAllHistory, "2026 · Week 1")
	versusMember25 := f.get(t, fmt.Sprintf("/record/members/%d?mode=versus&season=2025", adaID))
	assertBackLink(t, versusMember25, "/record?mode=versus&season=2025")
	assert.Contains(
		t,
		versusMember25,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=versus&season=2025"`, adaID),
	)
	versusMember25History := f.getPart(
		t, fmt.Sprintf("/record/members/%d/parts/history?mode=versus&season=2025", adaID),
	)
	assert.Contains(t, versusMember25History, "Versus 2025")
	assert.NotContains(t, versusMember25History, "Versus 2026")

	// Pick-Em all time combines both weekly slates.
	pickEmAll := f.get(t, "/record?mode=pickem")
	assert.Contains(t, pickEmAll, "All time")
	assert.Contains(t, pickEmAll, "2-2")
	assert.Contains(t, pickEmAll, "4 graded picks")
	assert.Contains(t, pickEmAll, "2025 · Week 1")
	assert.Contains(t, pickEmAll, "2026 · Week 1")
	assert.Contains(t, pickEmAll, fmt.Sprintf(`href="/record/members/%d?mode=pickem"`, adaID))
	pickEm25 := f.get(t, "/record?mode=pickem&season=2025")
	assert.Contains(t, pickEm25, "2025 season")
	assert.Contains(t, pickEm25, "1-1")
	assert.Contains(t, pickEm25, "2 graded picks")
	assert.NotContains(t, pickEm25, "2025 · Week 1")
	assert.Contains(t, pickEm25, fmt.Sprintf(`href="/record/members/%d?mode=pickem&season=2025"`, adaID))
	pickEm26 := f.get(t, "/record?mode=pickem&season=2026")
	assert.Contains(t, pickEm26, "1-1")
	assert.Contains(t, pickEm26, "2 graded picks")

	pickEmMemberAll := f.get(t, fmt.Sprintf("/record/members/%d?mode=pickem", adaID))
	assertBackLink(t, pickEmMemberAll, "/record?mode=pickem")
	assert.Contains(t, pickEmMemberAll, fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=pickem"`, adaID))
	pickEmMemberAllHistory := f.getPart(
		t, fmt.Sprintf("/record/members/%d/parts/history?mode=pickem", adaID),
	)
	assert.Contains(t, pickEmMemberAllHistory, "2025 · Week 1")
	assert.Contains(t, pickEmMemberAllHistory, "2026 · Week 1")
	pickEmMember25 := f.get(t, fmt.Sprintf("/record/members/%d?mode=pickem&season=2025", adaID))
	assertBackLink(t, pickEmMember25, "/record?mode=pickem&season=2025")
	assert.Contains(
		t,
		pickEmMember25,
		fmt.Sprintf(`hx-get="/record/members/%d/parts/history?mode=pickem&season=2025"`, adaID),
	)
	pickEmMember25History := f.getPart(
		t, fmt.Sprintf("/record/members/%d/parts/history?mode=pickem&season=2025", adaID),
	)
	assert.Contains(t, pickEmMember25History, "Week 1")
	assert.NotContains(t, pickEmMember25History, "2026 · Week 1")

	// The group week snapshot link names its single season.
	weekBody := f.get(t, fmt.Sprintf("/groups/%d/week", f.group.ID))
	assert.Contains(t, weekBody, `href="/record?season=2026"`)
}

func expectedRecordLink(path, mode, season string) string {
	values := url.Values{}
	if mode != "" {
		values.Set("mode", mode)
	}
	if season != "" {
		values.Set("season", season)
	}
	if len(values) == 0 {
		return path
	}
	return path + "?" + values.Encode()
}

var (
	hrefPattern      = regexp.MustCompile(`href="([^"]+)"`)
	dataHrefPattern  = regexp.MustCompile(`data-href="([^"]+)"`)
	formPattern      = regexp.MustCompile(`(?s)<form\b[^>]*action="([^"]+)"[^>]*>(.*?)</form>`)
	hiddenModeRE     = regexp.MustCompile(`<input type="hidden" name="mode" value="([^"]+)">`)
	selectedOptionRE = regexp.MustCompile(`<option value="([^"]*)" selected>`)
)

func TestRecordBookLinksKeepPeriodAndMode(t *testing.T) {
	t.Parallel()
	f := newRecordPeriodFixture(t)
	f.addQualifyingCoOpSlips(t)
	adaID := f.user.ID

	modes := []struct {
		name  string
		query string
	}{
		{"parlays", ""},
		{"versus", "versus"},
		{"pickem", "pickem"},
	}
	periods := []struct {
		name   string
		season string
	}{
		{"all-time", ""},
		{"2025", "2025"},
	}

	groupHref := func(mode, season string) string {
		return expectedRecordLink("/record", mode, season)
	}
	memberHref := func(mode, season string) string {
		return expectedRecordLink(fmt.Sprintf("/record/members/%d", adaID), mode, season)
	}

	for _, m := range modes {
		for _, p := range periods {
			t.Run(m.name+"_"+p.name, func(t *testing.T) {
				t.Parallel()
				groupQuery := ""
				if m.query != "" || p.season != "" {
					values := url.Values{}
					if m.query != "" {
						values.Set("mode", m.query)
					}
					if p.season != "" {
						values.Set("season", p.season)
					}
					groupQuery = "?" + values.Encode()
				}
				groupBody := f.get(t, "/record"+groupQuery)
				memberBody := f.get(t, fmt.Sprintf("/record/members/%d%s", adaID, groupQuery))

				// Every mode switch carries the period.
				assert.Contains(t, groupBody, `href="`+groupHref("", p.season)+`"`)
				assert.Contains(t, groupBody, `href="`+groupHref("versus", p.season)+`"`)
				assert.Contains(t, groupBody, `href="`+groupHref("pickem", p.season)+`"`)
				assert.Contains(t, memberBody, `href="`+memberHref("", p.season)+`"`)
				assert.Contains(t, memberBody, `href="`+memberHref("versus", p.season)+`"`)
				assert.Contains(t, memberBody, `href="`+memberHref("pickem", p.season)+`"`)
				assertBackLink(t, memberBody, groupHref(m.query, p.season))

				checkLinks := func(body string, groupPage bool) {
					mainStart := strings.Index(body, "<main")
					require.Positive(t, mainStart)
					mainStart = strings.Index(body[mainStart:], ">") + mainStart + 1
					mainEnd := strings.Index(body[mainStart:], "</main>")
					require.Positive(t, mainEnd)
					content := body[mainStart : mainStart+mainEnd]

					checkedMemberLinks := 0
					for _, match := range hrefPattern.FindAllStringSubmatch(content, -1) {
						raw := match[1]
						parsed, err := url.Parse(raw)
						require.NoError(t, err)
						if !strings.HasPrefix(parsed.Path, "/record") {
							continue
						}
						q := parsed.Query()
						if p.season != "" {
							assert.Equal(t, p.season, q.Get("season"), "link %s must keep season", raw)
						} else {
							assert.Empty(t, q.Get("season"), "all-time link %s must omit season", raw)
						}
						if groupPage {
							if parsed.Path == "/record" {
								assert.Contains(
									t,
									[]string{"", "versus", "pickem"},
									q.Get("mode"),
									"mode switch %s",
									raw,
								)
							} else if strings.HasPrefix(parsed.Path, "/record/members/") {
								checkedMemberLinks++
								assert.Equal(t, m.query, q.Get("mode"), "member link %s must keep mode", raw)
							}
						} else if parsed.Path == "/record" {
							assert.Equal(t, m.query, q.Get("mode"), "back link %s must keep mode", raw)
						}
					}
					if groupPage {
						assert.Positive(t, checkedMemberLinks, "group page should link to members")
					}

					checkedChartLinks := 0
					for _, match := range dataHrefPattern.FindAllStringSubmatch(content, -1) {
						raw := match[1]
						parsed, err := url.Parse(raw)
						require.NoError(t, err)
						if !strings.HasPrefix(parsed.Path, "/record") {
							continue
						}
						checkedChartLinks++
						q := parsed.Query()
						if p.season != "" {
							assert.Equal(t, p.season, q.Get("season"), "chart link %s must keep season", raw)
						} else {
							assert.Empty(t, q.Get("season"), "chart all-time link %s must omit season", raw)
						}
						if strings.HasPrefix(parsed.Path, "/record/members/") {
							assert.Equal(t, m.query, q.Get("mode"), "chart link %s must keep mode", raw)
						}
					}
					if groupPage && m.name == "parlays" {
						assert.Positive(t, checkedChartLinks, "Co-Op group page should include chart member links")
					}

					for _, match := range formPattern.FindAllStringSubmatch(content, -1) {
						action := match[1]
						form := match[2]
						if !strings.HasPrefix(action, "/record") {
							continue
						}
						assert.Empty(t, mustParseQuery(t, action).Get("season"),
							"form action %s should leave season to the select", action)
						if m.query == "" {
							assert.Empty(t, hiddenModeRE.FindStringSubmatch(form),
								"Co-Op form should omit mode")
						} else {
							hidden := hiddenModeRE.FindStringSubmatch(form)
							require.Len(t, hidden, 2, "form must carry mode")
							assert.Equal(t, m.query, hidden[1])
						}
						selected := selectedOptionRE.FindStringSubmatch(form)
						require.Len(t, selected, 2, "form must select an option")
						assert.Equal(t, p.season, selected[1])
					}
				}
				checkLinks(groupBody, true)
				checkLinks(memberBody, false)
			})
		}
	}
}

func mustParseQuery(t *testing.T, raw string) url.Values {
	t.Helper()
	parsed, err := url.Parse(raw)
	require.NoError(t, err)
	return parsed.Query()
}
