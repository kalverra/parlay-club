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
	idx := strings.Index(fullHTML, "data-highlight-leg")
	require.NotEqual(t, -1, idx, "expected a highlight leg row")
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
	req := httptest.NewRequestWithContext(
		t.Context(),
		form.method,
		form.target,
		strings.NewReader(form.values.Encode()),
	)
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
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
	t.Skip("failing test confirmed in Task 1; remove skip when #pick-state lands in Phase 2")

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
	t.Skip("failing test confirmed in Task 1; remove skip when #pick-state lands in Phase 2")

	fixture := newSlipFixture(t, 2)
	game := addGame(t, fixture, gameKickoff())
	seedAGradeBoardForHubTest(t, fixture, game)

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
	t.Skip("failing test confirmed in Task 1; remove skip when pickState and #pick-state land")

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
	t.Skip("failing test confirmed in Task 1; remove skip when pickState lands in Task 2")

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
