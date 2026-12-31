package web_test

import (
	"fmt"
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
	"github.com/kalverra/parlay-club/internal/eval"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// TestChanceExplainBadgesNeverNestInsideActingControls renders every page
// that carries a Hit chance or combined chance badge, then checks that a free
// badge stays outside buttons, links, summaries, labels, form controls, and
// existing term receipts.
func TestChanceExplainBadgesNeverNestInsideActingControls(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name            string
		render          func(t *testing.T) string
		wantTriggers    bool
		wantReceipt     bool
		wantPayoutShare bool
	}{
		{
			name: "pick board",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				seedStarterPickGames(t, fixture)
				rec := pickBoard(t, fixture, "")
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "build",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				seedStarterPickGames(t, fixture)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/build", nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "slip hub",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				addGameOdds(t, fixture.store, game.ID)
				addStoredLeg(t, fixture, db.Leg{
					UserID:     fixture.user.ID,
					GameID:     new(game.ID),
					MarketType: "ML",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Selection:  "BUF ML",
					Odds:       -110,
				})
				lockSlip(t, fixture)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						fmt.Sprintf("/slips/%d", fixture.slip.ID),
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers:    true,
			wantReceipt:     true,
			wantPayoutShare: true,
		},
		{
			name: "build bet",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				seedBetResearchPlayer(t, fixture, game)
				handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
				values := url.Values{
					"game_id":   {game.ID},
					"market":    {"PASS_YDS"},
					"side":      {"OVER"},
					"team":      {"BUF"},
					"player_id": {"3918298"},
					"from":      {"/build?cat=passing"},
				}
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						"/build/bet?"+values.Encode(),
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
			wantReceipt:  true,
		},
		{
			name: "research",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				seedBetResearchPlayer(t, fixture, game)
				handler := researchHandlerWithRefresher(t, fixture, fixture.user, &researchTestRefresher{})
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						"/build/players/3918298",
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
		},
		{
			name: "Record Book",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				week, err := fixture.store.UpsertWeek(t.Context(), 2025, 2, 1)
				require.NoError(t, err)
				gameID := seedRecordChanceGame(t, fixture, week)
				seedWebGradedSlip(t, fixture, week.ID, "Win +150", parlay.Won, []db.Leg{{
					UserID:     fixture.user.ID,
					GameID:     &gameID,
					MarketType: "ML",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Selection:  "BUF ML",
					Odds:       150,
					Result:     parlay.Won,
				}})
				seedWebGradedSlip(t, fixture, week.ID, "Loss -120", parlay.Lost, []db.Leg{{
					UserID:     fixture.user.ID,
					GameID:     &gameID,
					MarketType: "ML",
					Team:       new("MIA"),
					Side:       new("TEAM"),
					Selection:  "MIA ML",
					Odds:       -120,
					Result:     parlay.Lost,
				}})
				fixture.warmRecordGrades(t, 2025)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						"/record?season=2025",
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "recap",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				ctx := t.Context()
				t0 := time.Date(2026, 9, 20, 17, 0, 0, 0, time.UTC)
				bob, err := fixture.store.CreateUserWithIdentity(
					t.Context(), "Bob", "bob@example.com", "google-bob", "")
				require.NoError(t, err)
				_, err = fixture.store.JoinByToken(ctx, bob.ID, fixture.group.InviteToken)
				require.NoError(t, err)
				week, err := fixture.store.UpsertWeek(ctx, 2026, 2, 2)
				require.NoError(t, err)
				slip, err := fixture.store.CreateSlip(
					ctx, fixture.group.ID, week.ID, nil, "Week 2 Sunday Sweat",
					db.SlateScopeFullWeek, 1, []int64{fixture.user.ID, bob.ID},
				)
				require.NoError(t, err)
				leg1, err := fixture.store.CreateLeg(ctx, db.Leg{
					SlipID: slip.ID, UserID: fixture.user.ID, MarketType: "ML",
					Selection: "BUF ML", Odds: 130,
				})
				require.NoError(t, err)
				require.NoError(t, fixture.store.SetLegResult(ctx, leg1.ID, parlay.Won, fixture.user.Name))
				leg2, err := fixture.store.CreateLeg(ctx, db.Leg{
					SlipID: slip.ID, UserID: bob.ID, MarketType: "ML",
					Selection: "NYJ ML", Odds: 110,
				})
				require.NoError(t, err)
				require.NoError(t, fixture.store.SetLegResult(ctx, leg2.ID, parlay.Lost, bob.Name))
				require.NoError(t, fixture.store.SetSlipGrade(ctx, slip.ID, parlay.Lost, db.SlipGraded))
				handler := pickEmHandler(
					t, fixture.store, fixture.user, &fixture.group, t0.Add(24*time.Hour),
					&spyOddsRefresher{},
				)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(ctx, http.MethodGet, "/recap", nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "market eval",
			render: func(t *testing.T) string {
				t.Helper()
				evalCache, _ := newReportCacheForSnapshot(t, &eval.Snapshot{
					Report:     sampleMarketEvalReport(),
					Version:    eval.SnapshotVersion,
					ComputedAt: time.Date(2026, 11, 22, 20, 30, 0, 0, time.UTC),
				})
				handler := newMarketEvalHandler(t, evalCache)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						"/docs/market-eval",
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "bankroll",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixtureAt(t, 1, bankrollTestNow)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/bankroll", nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "week",
			render: func(t *testing.T) string {
				t.Helper()
				now := time.Date(2026, 11, 1, 12, 0, 0, 0, time.UTC)
				fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
				games := seedUpcomingDraftGames(t, fixture, now.Add(24*time.Hour))
				draft, err := fixture.store.FindOrCreateDraftSlip(
					t.Context(), fixture.group.ID, fixture.week.ID, fixture.user.ID)
				require.NoError(t, err)
				_, err = fixture.store.CreateLeg(t.Context(), db.Leg{
					SlipID:     draft.ID,
					UserID:     fixture.user.ID,
					GameID:     new(games[0].ID),
					MarketType: "ML",
					Team:       new("KC"),
					Selection:  "KC ML",
					Odds:       -110,
				})
				require.NoError(t, err)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						fmt.Sprintf("/groups/%d/week", fixture.group.ID),
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				return rec.Body.String()
			},
			wantTriggers: true,
		},
		{
			name: "Pick-Em",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				now := time.Date(2026, time.November, 8, 12, 0, 0, 0, time.UTC)
				game, err := fixture.store.UpsertGame(t.Context(), db.Game{
					ID:         "g-pickem-guard",
					WeekID:     fixture.week.ID,
					HomeTeam:   "BUF",
					AwayTeam:   "MIA",
					HomeName:   "Buffalo Bills",
					AwayName:   "Miami Dolphins",
					HomeESPNID: "2",
					AwayESPNID: "15",
					Kickoff:    now.Add(2 * time.Hour),
					Status:     db.GameScheduled,
					UpdatedAt:  now,
				})
				require.NoError(t, err)
				addGameOdds(t, fixture.store, game.ID)
				handler := pickEmHandler(
					t, fixture.store, fixture.user, &fixture.group, now, &spyOddsRefresher{},
				)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/pickem", nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				require.Contains(t, body, `data-price-chance`)
				return body
			},
		},
		{
			name: "search",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				addGameOdds(t, fixture.store, game.ID)
				now := gameKickoff().Add(-time.Hour)
				handler := pickHandlerWithGroupRefresher(
					t, fixture, fixture.user, fixture.group, &playerPropSpyRefresher{},
					func() time.Time { return now },
				)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						"/search/results?q=buf+ml&from=%2Fbuild",
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				require.Contains(t, body, `data-universal-search-results`)
				return body
			},
		},
		{
			name: "export",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				exportRows(t, fixture.store, game.ID)
				addStoredLeg(t, fixture, db.Leg{
					UserID:     fixture.user.ID,
					GameID:     new(game.ID),
					MarketType: "ML",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Selection:  "BUF ML",
					Odds:       -110,
				})
				lockSlip(t, fixture)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(
						t.Context(),
						http.MethodGet,
						fmt.Sprintf("/slips/%d/export", fixture.slip.ID),
						nil,
					),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				require.Contains(t, body, `data-price-chance`)
				return body
			},
		},
		{
			name: "share",
			render: func(t *testing.T) string {
				t.Helper()
				now := time.Date(2026, 10, 11, 15, 0, 0, 0, time.UTC)
				store, _, handler := newShareTestSetup(t, now)
				ctx := t.Context()
				user, err := store.CreateUserWithIdentity(
					ctx, "Ada", "ada@example.com", "google-ada", "")
				require.NoError(t, err)
				group, err := store.Create(ctx, user.ID, "Share Club")
				require.NoError(t, err)
				week, err := store.UpsertWeek(ctx, 2026, 2, 6)
				require.NoError(t, err)
				slip, err := store.CreateSlip(
					ctx, group.ID, week.ID, nil, "Week 6 Share",
					db.SlateScopeFullWeek, 1, []int64{user.ID},
				)
				require.NoError(t, err)
				game, err := store.UpsertGame(ctx, db.Game{
					ID:       "share-open-game",
					WeekID:   week.ID,
					HomeTeam: "BUF",
					AwayTeam: "KC",
					Kickoff:  now.Add(2 * time.Hour),
					Status:   db.GameScheduled,
				})
				require.NoError(t, err)
				_, err = store.CreateLeg(ctx, db.Leg{
					SlipID:     slip.ID,
					UserID:     user.ID,
					GameID:     &game.ID,
					MarketType: "ML",
					Team:       new("BUF"),
					Selection:  "BUF ML",
					Odds:       -110,
				})
				require.NoError(t, err)
				token, err := store.EnsureSlipShareToken(ctx, slip.ID)
				require.NoError(t, err)
				rec := httptest.NewRecorder()
				handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				shareFrom := url.QueryEscape("/s/" + token)
				require.Contains(t, body, "?from="+shareFrom, "share badges must return to the public share page")
				require.Contains(t, body, "/docs/market-eval?from="+shareFrom)
				return body
			},
			wantTriggers:    true,
			wantReceipt:     true,
			wantPayoutShare: true,
		},
		{
			name: "versus share",
			render: func(t *testing.T) string {
				t.Helper()
				fixture := newVersusLobbyFixture(t)
				ctx := t.Context()
				slip, _, adaLeg1, _, benLeg1, _ := fixture.createThreePlayerVersusSlip(t)
				token, err := fixture.store.EnsureSlipShareToken(ctx, slip.ID)
				require.NoError(t, err)
				fixture.now = fixture.game1.Kickoff.Add(30 * time.Minute)
				fixture.game1.Status = db.GameLive
				_, err = fixture.store.UpsertGame(ctx, fixture.game1)
				require.NoError(t, err)
				_, err = fixture.svc.SetLegResult(ctx, fixture.ada.ID, adaLeg1.ID, parlay.Pending)
				require.NoError(t, err)
				_, err = fixture.svc.SetLegResult(ctx, fixture.ben.ID, benLeg1.ID, parlay.Lost)
				require.NoError(t, err)
				rec := httptest.NewRecorder()
				fixture.shareHandler().ServeHTTP(
					rec,
					httptest.NewRequestWithContext(ctx, http.MethodGet, "/s/"+token, nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				shareFrom := url.QueryEscape("/s/" + token)
				require.Contains(
					t,
					body,
					"?from="+shareFrom,
					"versus share badges must return to the public share page",
				)
				require.NotContains(
					t,
					body,
					"?from=%2Fslips%2F",
					"versus share badges must not return to the private slip",
				)
				return body
			},
			wantTriggers: true,
		},
		{
			name: "live",
			render: func(t *testing.T) string {
				t.Helper()
				now := time.Date(2026, 11, 8, 19, 0, 0, 0, time.UTC)
				fixture := newSlipFixtureAt(t, 2, func() time.Time { return now })
				game, err := fixture.store.UpsertGame(t.Context(), db.Game{
					ID:        "live-guard-game",
					WeekID:    fixture.week.ID,
					HomeTeam:  "BUF",
					AwayTeam:  "MIA",
					Kickoff:   now.Add(-time.Hour),
					Status:    db.GameLive,
					HomeScore: new(21),
					AwayScore: new(17),
					Period:    new(3),
					Clock:     new("8:42"),
				})
				require.NoError(t, err)
				addStoredLeg(t, fixture, db.Leg{
					UserID:     fixture.user.ID,
					GameID:     new(game.ID),
					MarketType: "ML",
					Team:       new("BUF"),
					Side:       new("TEAM"),
					Selection:  "BUF ML",
					Odds:       -110,
				})
				upcoming, err := fixture.store.UpsertGame(t.Context(), db.Game{
					ID:       "live-guard-upcoming",
					WeekID:   fixture.week.ID,
					HomeTeam: "DAL",
					AwayTeam: "PHI",
					Kickoff:  now.Add(2 * time.Hour),
					Status:   db.GameScheduled,
				})
				require.NoError(t, err)
				addStoredLeg(t, fixture, db.Leg{
					UserID:     fixture.user.ID,
					GameID:     new(upcoming.ID),
					MarketType: "ML",
					Team:       new("DAL"),
					Side:       new("TEAM"),
					Selection:  "DAL ML",
					Odds:       145,
				})
				lockSlip(t, fixture)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(
					rec,
					httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/live", nil),
				)
				require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
				body := rec.Body.String()
				require.Contains(t, body, "?from=%2Flive", "live badges must return to /live")
				return body
			},
			wantTriggers: true,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			body := test.render(t)

			triggers, violations := inspectChanceExplainBadges(body)
			for _, violation := range violations {
				t.Errorf("%s: %s", test.name, violation)
			}
			if test.wantTriggers {
				assert.NotZero(t, triggers, "%s should render at least one free chance trigger", test.name)
			}
			if test.wantReceipt {
				assertChanceExplainReceipt(t, body, test.wantPayoutShare)
			}
		})
	}
}

func TestChanceExplainBadgeGuardFlagsActingAncestors(t *testing.T) {
	t.Parallel()

	trigger := `<a data-chance-explain data-term-drill="hit-chance" href="/docs/glossary#term-hit-chance">52%</a>`
	cases := []struct {
		name string
		html string
		want int
	}{
		{name: "free badge", html: `<span>` + trigger + `</span>`, want: 0},
		{
			name: "free badge inside a disclosure body",
			html: `<details><summary>More</summary><div>` + trigger + `</div></details>`,
			want: 0,
		},
		{name: "inside button", html: `<button>` + trigger + `</button>`, want: 1},
		{name: "inside link", html: `<a href="/x">` + trigger + `</a>`, want: 1},
		{name: "inside summary", html: `<details><summary>` + trigger + `</summary></details>`, want: 1},
		{name: "inside label", html: `<label>` + trigger + `</label>`, want: 1},
		{name: "inside form control", html: `<select><option>` + trigger + `</option></select>`, want: 1},
		{
			name: "inside existing term tip",
			html: `<details data-term-tip="vig"><summary>Vig</summary>` + trigger + `</details>`,
			want: 1,
		},
	}
	for _, test := range cases {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			got, violations := inspectChanceExplainBadges(test.html)
			assert.Equal(t, 1, got)
			assert.Len(t, violations, test.want)
		})
	}
}

var chanceReceiptBodyRE = regexp.MustCompile(`(?s)data-chance-receipt[^>]*>(.*?)</div>`)

func assertChanceExplainReceipt(t *testing.T, body string, wantPayoutShare bool) {
	t.Helper()

	matches := chanceReceiptBodyRE.FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, matches, "expected a Hit chance receipt")
	found := false
	for _, match := range matches {
		receipt := match[1]
		if !strings.Contains(receipt, `data-term-drill="hit-chance"`) {
			continue
		}
		found = true
		assert.Contains(t, receipt, `data-term-drill-link="See how accurate these chances are"`)
		assert.Contains(t, receipt, `data-term-drill-href="/docs/`)
		assert.Contains(t, receipt, `>What hit chance means</a>`)
		assert.Contains(t, receipt, `>See how accurate these chances are</a>`)
		assert.Contains(t, receipt, `data-payout-mult`)
		assert.Contains(t, receipt, "Pays ")
		assert.Regexp(t, `(Fair no-vig chance|Implied from the price)`, receipt)
		if wantPayoutShare {
			assert.Contains(t, receipt, `data-payout-share`)
			assert.Contains(t, receipt, "Carries ")
		}
	}
	assert.True(t, found, "expected a receipt with its lead drill link")
}

type chanceGuardTag struct {
	name  string
	attrs map[string]bool
}

var htmlVoidTags = map[string]bool{
	"area": true, "base": true, "br": true, "col": true, "embed": true,
	"hr": true, "img": true, "input": true, "link": true, "meta": true,
	"param": true, "source": true, "track": true, "wbr": true,
}

// inspectChanceExplainBadges scans rendered HTML for anchors carrying
// data-chance-explain and reports any that sit inside an acting control or an
// existing inline term card.
func inspectChanceExplainBadges(body string) (int, []string) {
	var stack []chanceGuardTag
	var violations []string
	triggers := 0

	for i := 0; i < len(body); {
		offset := strings.IndexByte(body[i:], '<')
		if offset < 0 {
			break
		}
		i += offset
		if strings.HasPrefix(body[i:], "<!--") {
			end := strings.Index(body[i+4:], "-->")
			if end < 0 {
				break
			}
			i += 4 + end + 3
			continue
		}
		if strings.HasPrefix(body[i:], "<!") || strings.HasPrefix(body[i:], "<?") {
			end := findHTMLTagEnd(body, i+2)
			if end < 0 {
				break
			}
			i = end + 1
			continue
		}

		cursor := i + 1
		closing := false
		if cursor < len(body) && body[cursor] == '/' {
			closing = true
			cursor++
		}
		nameStart := cursor
		for cursor < len(body) {
			c := body[cursor]
			if isHTMLSpace(c) || c == '>' || c == '/' {
				break
			}
			cursor++
		}
		name := strings.ToLower(body[nameStart:cursor])
		end := findHTMLTagEnd(body, cursor)
		if end < 0 || name == "" {
			break
		}
		rawAttrs := body[cursor:end]
		i = end + 1

		if closing {
			for len(stack) > 0 {
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if top.name == name {
					break
				}
			}
			continue
		}

		attrs := parseHTMLAttrs(rawAttrs)
		if name == "a" && attrs["data-chance-explain"] {
			triggers++
			for _, ancestor := range stack {
				if isActingChanceAncestor(ancestor) {
					violations = append(violations, fmt.Sprintf(
						"data-chance-explain anchor sits inside <%s>", ancestor.name))
					break
				}
			}
		}

		if name == "script" || name == "style" || name == "textarea" {
			closeNeedle := "</" + name
			index := strings.Index(strings.ToLower(body[i:]), closeNeedle)
			if index < 0 {
				break
			}
			closeEnd := strings.IndexByte(body[i+index:], '>')
			if closeEnd < 0 {
				break
			}
			i += index + closeEnd + 1
			continue
		}
		if strings.HasSuffix(strings.TrimSpace(rawAttrs), "/") || htmlVoidTags[name] {
			continue
		}
		stack = append(stack, chanceGuardTag{name: name, attrs: attrs})
	}
	return triggers, violations
}

func isActingChanceAncestor(tag chanceGuardTag) bool {
	switch tag.name {
	case "button", "summary", "label", "input", "select", "textarea":
		return true
	case "a":
		return tag.attrs["href"]
	case "details":
		return tag.attrs["data-term-tip"]
	default:
		return false
	}
}

func findHTMLTagEnd(s string, from int) int {
	var quote byte
	for i := from; i < len(s); i++ {
		c := s[i]
		if quote != 0 {
			if c == quote {
				quote = 0
			}
			continue
		}
		switch c {
		case '"', '\'':
			quote = c
		case '>':
			return i
		}
	}
	return -1
}

func parseHTMLAttrs(raw string) map[string]bool {
	attrs := map[string]bool{}
	for i := 0; i < len(raw); {
		for i < len(raw) && isHTMLSpace(raw[i]) {
			i++
		}
		if i >= len(raw) || raw[i] == '/' || raw[i] == '>' {
			break
		}
		start := i
		for i < len(raw) && !isHTMLSpace(raw[i]) && raw[i] != '=' && raw[i] != '/' && raw[i] != '>' {
			i++
		}
		name := strings.ToLower(raw[start:i])
		if name == "" {
			i++
			continue
		}
		for i < len(raw) && isHTMLSpace(raw[i]) {
			i++
		}
		if i < len(raw) && raw[i] == '=' {
			i++
			for i < len(raw) && isHTMLSpace(raw[i]) {
				i++
			}
			if i < len(raw) && (raw[i] == '"' || raw[i] == '\'') {
				quote := raw[i]
				i++
				for i < len(raw) && raw[i] != quote {
					i++
				}
				if i < len(raw) {
					i++
				}
			} else {
				for i < len(raw) && !isHTMLSpace(raw[i]) && raw[i] != '>' {
					i++
				}
			}
		}
		attrs[name] = true
	}
	return attrs
}

func isHTMLSpace(c byte) bool {
	return c == ' ' || c == '\t' || c == '\n' || c == '\r' || c == '\f'
}
