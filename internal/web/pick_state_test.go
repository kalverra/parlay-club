package web_test

import (
	"fmt"
	"html"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kalverra/parlay-club/internal/db"
)

var (
	formBlockRe   = regexp.MustCompile(`(?s)<form\b([^>]*)>(.*?)</form>`)
	inputTagRe    = regexp.MustCompile(`(?s)<input\b([^>]*)/?>`)
	attrRe        = regexp.MustCompile(`([a-zA-Z_:][a-zA-Z0-9_.:-]*)="([^"]*)"`)
	divByIDReTmpl = `(?s)<div\b[^>]*\bid="%s"[^>]*>(.*?)</div>`
	inputByIDRe   = `(?s)<input\b[^>]*\bid="%s"[^>]*>`
)

type parsedForm struct {
	method string
	target string
	values url.Values
}

func htmlAttrs(tagAttrs string) map[string]string {
	out := make(map[string]string)
	for _, m := range attrRe.FindAllStringSubmatch(tagAttrs, -1) {
		out[m[1]] = html.UnescapeString(m[2])
	}
	return out
}

func addInputs(dst url.Values, fragment string) {
	for _, m := range inputTagRe.FindAllStringSubmatch(fragment, -1) {
		attrs := htmlAttrs(m[1])
		name := attrs["name"]
		if name == "" {
			continue
		}
		dst.Add(name, attrs["value"])
	}
}

// collectIncludeValues gathers inputs from every #id selector in hx-include,
// supporting both single <input id="..."> elements and container <div id="...">
// blocks such as #pick-state.
func collectIncludeValues(dst url.Values, fullHTML, include string) {
	if strings.TrimSpace(include) == "" {
		return
	}
	for sel := range strings.SplitSeq(include, ",") {
		sel = strings.TrimSpace(sel)
		if !strings.HasPrefix(sel, "#") {
			continue
		}
		id := regexp.QuoteMeta(strings.TrimPrefix(sel, "#"))
		if re := regexp.MustCompile(fmt.Sprintf(inputByIDRe, id)); re.MatchString(fullHTML) {
			for _, raw := range re.FindAllString(fullHTML, -1) {
				addInputs(dst, raw)
			}
			continue
		}
		if re := regexp.MustCompile(fmt.Sprintf(divByIDReTmpl, id)); re.MatchString(fullHTML) {
			if m := re.FindStringSubmatch(fullHTML); len(m) > 1 {
				addInputs(dst, m[1])
			}
		}
	}
}

func findForm(t *testing.T, fullHTML, methodAttr, pathPrefix string) parsedForm {
	t.Helper()
	return findFormWithField(t, fullHTML, methodAttr, pathPrefix, "", "")
}

func findFormWithField(t *testing.T, fullHTML, methodAttr, pathPrefix, fieldName, fieldVal string) parsedForm {
	t.Helper()
	for _, m := range formBlockRe.FindAllStringSubmatch(fullHTML, -1) {
		attrs := htmlAttrs(m[1])
		action := attrs[methodAttr]
		if action == "" || !strings.HasPrefix(action, pathPrefix) {
			continue
		}
		method := strings.ToUpper(strings.TrimPrefix(methodAttr, "hx-"))
		vals := url.Values{}
		addInputs(vals, m[2])
		if fieldName != "" && vals.Get(fieldName) != fieldVal {
			continue
		}
		collectIncludeValues(vals, fullHTML, attrs["hx-include"])
		return parsedForm{method: method, target: action, values: vals}
	}
	t.Fatalf("no form with %s starting with %q (field %s=%q) found", methodAttr, pathPrefix, fieldName, fieldVal)
	return parsedForm{}
}

func findHighlightForm(t *testing.T, fullHTML, slipLegsPath string) parsedForm {
	t.Helper()
	idx := strings.Index(fullHTML, "data-best-fit-card")
	require.NotEqual(t, -1, idx, "expected a featured best-fit card")
	section := fullHTML[idx:]
	for _, m := range formBlockRe.FindAllStringSubmatch(section, -1) {
		attrs := htmlAttrs(m[1])
		action := attrs["hx-post"]
		if action != slipLegsPath {
			continue
		}
		vals := url.Values{}
		addInputs(vals, m[2])
		collectIncludeValues(vals, fullHTML, attrs["hx-include"])
		return parsedForm{method: http.MethodPost, target: action, values: vals}
	}
	t.Fatalf("no highlight form posting to %q found", slipLegsPath)
	return parsedForm{}
}

func submitForm(t *testing.T, handler http.Handler, form parsedForm) *httptest.ResponseRecorder {
	t.Helper()
	target := form.target
	var body *strings.Reader
	if form.method == http.MethodGet || form.method == http.MethodDelete {
		// HTMX sends hx-include values as query parameters on GET and DELETE.
		parsed, err := url.Parse(target)
		require.NoError(t, err)
		q := parsed.Query()
		for k, vs := range form.values {
			for _, v := range vs {
				q.Add(k, v)
			}
		}
		parsed.RawQuery = q.Encode()
		target = parsed.String()
		body = strings.NewReader("")
	} else {
		body = strings.NewReader(form.values.Encode())
	}
	req := httptest.NewRequestWithContext(t.Context(), form.method, target, body)
	if form.method != http.MethodGet && form.method != http.MethodDelete {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	req.Header.Set("Hx-Request", "true")
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	return rec
}

func newEligibleVersusSlip(t *testing.T, f *versusPickFixture) db.Slip {
	t.Helper()
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"Coin-Flip Duel",
		db.SlateScopeFullWeek,
		2,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{
			Mode: db.SlipModeVersus,
			Rules: db.VersusRules{
				ChanceRule: db.ChanceRulePerLeg,
				MinPct:     new(40),
				MaxPct:     new(60),
			},
		},
	)
	require.NoError(t, err)
	return slip
}

// Reset 1: adding, swapping, or removing a leg in the grade view drops "eligible only".
func TestPickGradeViewKeepsEligibleOnLegMutations(t *testing.T) {
	t.Parallel()

	t.Run("add", func(t *testing.T) {
		t.Parallel()

		f := newVersusPickFixture(t)
		slip := newEligibleVersusSlip(t, f)
		h := f.handlerAs(f.ada)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&eligible=1", slip.ID, f.game.ID),
			nil,
		))
		require.Equal(t, http.StatusOK, rec.Code)
		pageHTML := rec.Body.String()
		require.Contains(t, pageHTML, "Showing eligible only")

		form := findFormWithField(t, pageHTML, "hx-post", fmt.Sprintf("/slips/%d/legs", slip.ID), "from", "detail")
		resp := submitForm(t, h, form)
		require.Equal(t, http.StatusOK, resp.Code)

		assert.Equal(t, "1", form.values.Get("eligible"), "add form must submit eligible=1")
		assert.Contains(t, resp.Body.String(), "Showing eligible only")
		assert.NotContains(t, resp.Body.String(), "data-outside-rules")
	})

	t.Run("swap", func(t *testing.T) {
		t.Parallel()

		f := newVersusPickFixture(t)
		slip := newEligibleVersusSlip(t, f)
		leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
			SlipID:     slip.ID,
			UserID:     f.ada.ID,
			GameID:     new(f.game.ID),
			MarketType: "TOTAL",
			Side:       new("OVER"),
			Line:       new(47.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		h := f.handlerAs(f.ada)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&eligible=1", slip.ID, f.game.ID),
			nil,
		))
		require.Equal(t, http.StatusOK, rec.Code)
		pageHTML := rec.Body.String()
		require.Contains(t, pageHTML, "Showing eligible only")

		form := findFormWithField(t, pageHTML, "hx-put", fmt.Sprintf("/legs/%d", leg.ID), "from", "detail")
		resp := submitForm(t, h, form)
		require.Equal(t, http.StatusOK, resp.Code)

		assert.Equal(t, "1", form.values.Get("eligible"), "swap form must submit eligible=1")
		assert.Contains(t, resp.Body.String(), "Showing eligible only")
		assert.NotContains(t, resp.Body.String(), "data-outside-rules")
	})

	t.Run("remove", func(t *testing.T) {
		t.Parallel()

		f := newVersusPickFixture(t)
		slip := newEligibleVersusSlip(t, f)
		leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
			SlipID:     slip.ID,
			UserID:     f.ada.ID,
			GameID:     new(f.game.ID),
			MarketType: "SPREAD",
			Team:       new("BUF"),
			Side:       new("SPREAD"),
			Line:       new(-2.5),
			Odds:       -110,
		})
		require.NoError(t, err)
		h := f.handlerAs(f.ada)

		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, httptest.NewRequestWithContext(
			t.Context(),
			http.MethodGet,
			fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&eligible=1", slip.ID, f.game.ID),
			nil,
		))
		require.Equal(t, http.StatusOK, rec.Code)
		pageHTML := rec.Body.String()
		require.Contains(t, pageHTML, "Showing eligible only")

		form := findForm(t, pageHTML, "hx-delete", fmt.Sprintf("/legs/%d", leg.ID))
		resp := submitForm(t, h, form)
		require.Equal(t, http.StatusOK, resp.Code)

		assert.Equal(t, "1", form.values.Get("eligible"), "remove form must submit eligible=1")
		assert.Contains(t, resp.Body.String(), "Showing eligible only")
		assert.NotContains(t, resp.Body.String(), "data-outside-rules")
	})
}

// Reset 2: adding a highlight drops the team filter and the grouping.
func TestPickHighlightAddKeepsTeamAndGroup(t *testing.T) {
	t.Parallel()

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)
	addStoredLeg(t, fixture, db.Leg{
		UserID:     fixture.user.ID,
		GameID:     new(game.ID),
		MarketType: "PASS_YDS",
		Team:       new("BUF"),
		PlayerID:   new("p-allen"),
		PlayerName: new("Josh Allen"),
		Side:       new("OVER"),
		Line:       new(245.5),
		Odds:       -105,
		Selection:  "Josh Allen Over 245.5 Pass Yds",
	})

	rec := httptest.NewRecorder()
	fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&tf=%s", fixture.slip.ID, game.ID, game.HomeTeam),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	pageHTML := rec.Body.String()

	form := findHighlightForm(t, pageHTML, fmt.Sprintf("/slips/%d/legs", fixture.slip.ID))
	assert.Equal(t, game.HomeTeam, form.values.Get("tf"), "highlight add must submit tf")
	assert.Equal(t, "grade", form.values.Get("group"), "highlight add must submit group")

	resp := submitForm(t, fixture.handler, form)
	require.Equal(t, http.StatusOK, resp.Code)
	body := resp.Body.String()
	assert.Contains(t, body, fmt.Sprintf(`name="tf" value="%s"`, game.HomeTeam))
	assert.Contains(t, body, `name="group" value="grade"`)
}

// Reset 3: the swap sheet drops the team filter.
func TestPickSwapSheetKeepsTeamFilter(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip, err := f.store.CreateSlipWithOptions(
		t.Context(),
		f.group.ID,
		f.week.ID,
		&f.ada.ID,
		"One-Leg Swap",
		db.SlateScopeFullWeek,
		1,
		[]int64{f.ada.ID},
		db.SlipCreateOptions{Mode: db.SlipModeCoOp},
	)
	require.NoError(t, err)
	h := f.handlerAs(f.ada)

	leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
		SlipID:     slip.ID,
		UserID:     f.ada.ID,
		GameID:     new(f.game.ID),
		MarketType: "SPREAD",
		Team:       new(f.game.AwayTeam),
		Side:       new("SPREAD"),
		Line:       new(2.5),
		Odds:       -110,
	})
	require.NoError(t, err)

	swapQuery := url.Values{
		"game_id": {f.game.ID},
		"market":  {"SPREAD"},
		"team":    {f.game.HomeTeam},
		"side":    {"SPREAD"},
		"line":    {"-2.5"},
		"odds":    {"-110"},
		"text":    {f.game.HomeTeam + " -2.5"},
		"group":   {"grade"},
		"tf":      {f.game.HomeTeam},
		"game":    {f.game.ID},
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/swap?%s", slip.ID, swapQuery.Encode()),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)

	form := findForm(t, rec.Body.String(), "hx-put", fmt.Sprintf("/legs/%d", leg.ID))
	assert.Equal(t, f.game.HomeTeam, form.values.Get("tf"), "swap sheet form must keep tf")

	resp := submitForm(t, h, form)
	require.Equal(t, http.StatusOK, resp.Code)
	assert.Contains(t, resp.Body.String(), fmt.Sprintf(`name="tf" value="%s"`, f.game.HomeTeam))
}

// Reset 4: a search drops the team filter from the page address, so a reload loses it.
func TestPickSearchPushURLKeepsTeamFilter(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip := newEligibleVersusSlip(t, f)
	h := f.handlerAs(f.ada)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf("/slips/%d/pick/results?game=%s&tf=BUF&q=buf", slip.ID, f.game.ID),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)

	pushURL := rec.Header().Get("Hx-Push-Url")
	require.NotEmpty(t, pushURL)
	parsed, err := url.Parse(pushURL)
	require.NoError(t, err)
	assert.Equal(t, "BUF", parsed.Query().Get("tf"), "Hx-Push-Url must keep tf")
}

func TestPickTemplatesUseSharedInclude(t *testing.T) {
	t.Parallel()

	raw, err := os.ReadFile("../../web/templates/partials_pick.html")
	require.NoError(t, err)
	content := string(raw)

	// Every <form> or <button> that writes to #pick-body or #pick-detail must
	// include #pick-state so no filter is dropped on a mutation or refresh.
	tagRe := regexp.MustCompile(`(?s)<(form|button)\b([^>]*)>`)
	foundWrite := 0
	for _, m := range tagRe.FindAllStringSubmatch(content, -1) {
		attrs := htmlAttrs(m[2])
		isWrite := attrs["hx-post"] != "" || attrs["hx-put"] != "" || attrs["hx-delete"] != ""
		target := attrs["hx-target"]
		targetsPick := strings.Contains(target, "#pick-body") || strings.Contains(target, "#pick-detail")
		if !isWrite || !targetsPick {
			continue
		}
		foundWrite++
		include := attrs["hx-include"]
		assert.Contains(t, include, "#pick-state",
			"%s targeting %q (post=%q put=%q delete=%q) must include #pick-state",
			m[1], target, attrs["hx-post"], attrs["hx-put"], attrs["hx-delete"])
	}
	assert.GreaterOrEqual(t, foundWrite, 6, "expected to inspect all pick write forms and buttons")

	// Every pick control includes only #pick-state now that search is retired.
	assert.Contains(t, content, `hx-include="#pick-state"`)
	assert.NotContains(t, content, `hx-include="#pick-cat, #pick-tf, #pick-win, #pick-sort, #pick-group, #pick-game"`)
	assert.NotContains(t, content, `hx-include="#pick-q`)
	assert.NotContains(t, content, `id="pick-q"`)
	assert.NotContains(t, content, `id="pick-detail-q"`)
	assert.NotContains(t, content, `pick/suggest`)
}

func TestPickActionsPreserveFullState(t *testing.T) {
	t.Parallel()

	type stateExpect struct {
		group    string
		cat      string
		tf       string
		win      string
		sort     string
		eligible string
	}

	assertStateInputs := func(t *testing.T, body string, want stateExpect) {
		t.Helper()
		re := regexp.MustCompile(fmt.Sprintf(divByIDReTmpl, "pick-state"))
		match := re.FindStringSubmatch(body)
		require.Greater(t, len(match), 1, "response must render #pick-state")
		vals := url.Values{}
		addInputs(vals, match[1])
		assert.Equal(t, want.group, vals.Get("group"), "group")
		assert.Equal(t, want.cat, vals.Get("cat"), "cat")
		assert.Equal(t, want.tf, vals.Get("tf"), "tf")
		assert.Equal(t, want.win, vals.Get("win"), "win")
		assert.Equal(t, want.sort, vals.Get("sort"), "sort")
		assert.Equal(t, want.eligible, vals.Get("eligible"), "eligible")
	}

	tests := []struct {
		name string
		run  func(t *testing.T) (string, stateExpect)
	}{
		{
			name: "refresh",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				f := newVersusPickFixture(t)
				slip := newEligibleVersusSlip(t, f)
				h := f.handlerAs(f.ada)
				query := fmt.Sprintf(
					"game=%s&group=grade&cat=lines&tf=BUF&win=sun_early&sort=hit&eligible=1",
					f.game.ID,
				)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf("/slips/%d/pick?%s", slip.ID, query),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)

				req := httptest.NewRequestWithContext(
					t.Context(),
					http.MethodPost,
					fmt.Sprintf("/slips/%d/pick/refresh", slip.ID),
					strings.NewReader(query+"&q=buf"),
				)
				req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
				req.Header.Set("Hx-Request", "true")
				resp := httptest.NewRecorder()
				h.ServeHTTP(resp, req)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group:    "grade",
					cat:      "lines",
					tf:       "BUF",
					win:      "sun_early",
					sort:     "hit",
					eligible: "1",
				}
			},
		},
		{
			name: "add",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				f := newVersusPickFixture(t)
				slip := newEligibleVersusSlip(t, f)
				h := f.handlerAs(f.ada)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf(
						"/slips/%d/pick?game=%s&group=grade&cat=lines&tf=BUF&sort=hit&eligible=1",
						slip.ID,
						f.game.ID,
					),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				form := findFormWithField(
					t,
					rec.Body.String(),
					"hx-post",
					fmt.Sprintf("/slips/%d/legs", slip.ID),
					"from",
					"detail",
				)
				resp := submitForm(t, h, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group:    "grade",
					cat:      "lines",
					tf:       "BUF",
					sort:     "hit",
					eligible: "1",
				}
			},
		},
		{
			name: "swap",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				f := newVersusPickFixture(t)
				slip := newEligibleVersusSlip(t, f)
				leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
					SlipID:     slip.ID,
					UserID:     f.ada.ID,
					GameID:     new(f.game.ID),
					MarketType: "TOTAL",
					Side:       new("OVER"),
					Line:       new(47.5),
					Odds:       -110,
				})
				require.NoError(t, err)
				h := f.handlerAs(f.ada)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf("/slips/%d/pick?game=%s&group=grade&cat=lines&sort=hit&eligible=1", slip.ID, f.game.ID),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				form := findFormWithField(
					t,
					rec.Body.String(),
					"hx-put",
					fmt.Sprintf("/legs/%d", leg.ID),
					"from",
					"detail",
				)
				resp := submitForm(t, h, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group:    "grade",
					cat:      "lines",
					sort:     "hit",
					eligible: "1",
				}
			},
		},
		{
			name: "remove",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				f := newVersusPickFixture(t)
				slip := newEligibleVersusSlip(t, f)
				leg, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
					SlipID:     slip.ID,
					UserID:     f.ada.ID,
					GameID:     new(f.game.ID),
					MarketType: "SPREAD",
					Team:       new("BUF"),
					Side:       new("SPREAD"),
					Line:       new(-2.5),
					Odds:       -110,
				})
				require.NoError(t, err)
				h := f.handlerAs(f.ada)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf(
						"/slips/%d/pick?game=%s&group=grade&cat=lines&tf=BUF&sort=hit&eligible=1",
						slip.ID,
						f.game.ID,
					),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				form := findForm(t, rec.Body.String(), "hx-delete", fmt.Sprintf("/legs/%d", leg.ID))
				resp := submitForm(t, h, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group:    "grade",
					cat:      "lines",
					tf:       "BUF",
					sort:     "hit",
					eligible: "1",
				}
			},
		},
		{
			name: "highlight add",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				seedAGradeBoardForHubTest(t, fixture, game)
				addStoredLeg(t, fixture, db.Leg{
					UserID:     fixture.user.ID,
					GameID:     new(game.ID),
					MarketType: "PASS_YDS",
					Team:       new("BUF"),
					PlayerID:   new("p-allen"),
					PlayerName: new("Josh Allen"),
					Side:       new("OVER"),
					Line:       new(245.5),
					Odds:       -105,
					Selection:  "Josh Allen Over 245.5 Pass Yds",
				})
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf(
						"/slips/%d/pick?game=%s&group=grade&tf=%s&sort=hit",
						fixture.slip.ID,
						game.ID,
						game.HomeTeam,
					),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				form := findHighlightForm(t, rec.Body.String(), fmt.Sprintf("/slips/%d/legs", fixture.slip.ID))
				resp := submitForm(t, fixture.handler, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group: "grade",
					tf:    game.HomeTeam,
					sort:  "hit",
				}
			},
		},
		{
			name: "batch add",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				fixture := newSlipFixture(t, 2)
				game := addGame(t, fixture, gameKickoff())
				seedAGradeBoardForHubTest(t, fixture, game)
				rec := httptest.NewRecorder()
				fixture.handler.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf(
						"/slips/%d/pick?group=grade&tf=%s&sort=hit",
						fixture.slip.ID,
						game.HomeTeam,
					),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				form := findFormWithField(
					t,
					rec.Body.String(),
					"hx-post",
					fmt.Sprintf("/slips/%d/legs/batch", fixture.slip.ID),
					"from",
					"pick",
				)
				resp := submitForm(t, fixture.handler, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group: "grade",
					tf:    game.HomeTeam,
					sort:  "hit",
				}
			},
		},
		{
			name: "sync line",
			run: func(t *testing.T) (string, stateExpect) {
				t.Helper()
				f := newVersusPickFixture(t)
				slip := newEligibleVersusSlip(t, f)
				_, err := f.svc.AddLeg(t.Context(), f.ada.ID, db.Leg{
					SlipID:     slip.ID,
					UserID:     f.ada.ID,
					GameID:     new(f.game.ID),
					MarketType: "SPREAD",
					Team:       new("BUF"),
					Side:       new("SPREAD"),
					Line:       new(-3.5),
					Odds:       -110,
				})
				require.NoError(t, err)
				h := f.handlerAs(f.ada)
				rec := httptest.NewRecorder()
				h.ServeHTTP(rec, httptest.NewRequestWithContext(
					t.Context(),
					http.MethodGet,
					fmt.Sprintf(
						"/slips/%d/pick?game=%s&group=grade&cat=lines&tf=BUF&sort=hit&eligible=1",
						slip.ID,
						f.game.ID,
					),
					nil,
				))
				require.Equal(t, http.StatusOK, rec.Code)
				idx := strings.Index(rec.Body.String(), `data-track="sync-line"`)
				require.NotEqual(t, -1, idx, "expected a drifted leg with a Sync line button")
				before := rec.Body.String()[:idx]
				formStart := strings.LastIndex(before, "<form")
				require.NotEqual(t, -1, formStart)
				form := findFormWithField(t, rec.Body.String()[formStart:], "hx-put", "/legs/", "from", "detail")
				// Collect #pick-state from the full page HTML.
				collectIncludeValues(form.values, rec.Body.String(), "#pick-state")
				resp := submitForm(t, h, form)
				require.Equal(t, http.StatusOK, resp.Code)
				return resp.Body.String(), stateExpect{
					group:    "grade",
					cat:      "lines",
					tf:       "BUF",
					sort:     "hit",
					eligible: "1",
				}
			},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			body, want := tc.run(t)
			assertStateInputs(t, body, want)
		})
	}
}

func TestPickSlatePreservesTeamAndEligible(t *testing.T) {
	t.Parallel()

	f := newVersusPickFixture(t)
	slip := newEligibleVersusSlip(t, f)
	h := f.handlerAs(f.ada)

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		fmt.Sprintf(
			"/slips/%d/pick/slate?game=%s&group=grade&cat=lines&tf=BUF&win=sun_early&sort=hit&eligible=1",
			slip.ID,
			f.game.ID,
		),
		nil,
	))
	require.Equal(t, http.StatusOK, rec.Code)
	body := rec.Body.String()

	re := regexp.MustCompile(fmt.Sprintf(divByIDReTmpl, "pick-state"))
	match := re.FindStringSubmatch(body)
	require.Greater(t, len(match), 1, "slate response must render #pick-state")
	vals := url.Values{}
	addInputs(vals, match[1])
	assert.Equal(t, "BUF", vals.Get("tf"), "#pick-state must preserve tf")
	assert.Equal(t, "1", vals.Get("eligible"), "#pick-state must preserve eligible")
	assert.Equal(t, "grade", vals.Get("group"), "#pick-state must preserve group")
	assert.Equal(t, "lines", vals.Get("cat"), "#pick-state must preserve cat")
	assert.Equal(t, "sun_early", vals.Get("win"), "#pick-state must preserve win")
	assert.Equal(t, "hit", vals.Get("sort"), "#pick-state must preserve sort")

	// Window chips and game card links must keep eligible=1 so refreshing the slate
	// does not silently drop it when a user clicks a link next.
	linkRe := regexp.MustCompile(`href="(/slips/\d+/pick\?[^"]*)"`)
	links := linkRe.FindAllStringSubmatch(body, -1)
	require.NotEmpty(t, links, "slate response must include pick links")
	for _, m := range links {
		parsed, err := url.Parse(html.UnescapeString(m[1]))
		require.NoError(t, err)
		assert.Equal(t, "1", parsed.Query().Get("eligible"), "slate link %s must preserve eligible=1", m[1])
	}
}
