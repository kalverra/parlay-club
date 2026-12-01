package web

import (
	"fmt"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/kalverra/parlay-club/internal/analyzer"
	"github.com/kalverra/parlay-club/internal/db"
	"github.com/kalverra/parlay-club/internal/parlay"
)

// AnalyzerLegView is one leg a lint finding names, with the person who owns it.
type AnalyzerLegView struct {
	LegID     int64
	OwnerID   int64
	Owner     string
	Selection string
}

// AnalyzerGuidePage is the in-app grading guide, built from the same catalog
// the engine scores with.
type AnalyzerGuidePage struct {
	Page
	BackURL  string
	Nav      []DocsNavView
	Sections []GuideEntryView
	Value    []GuideEntryView
	Parlay   []GuideEntryView
	Lints    []GuideLintView
}

// GuideEntryView is one catalog row: a section, a Value row, or a Parlay row.
type GuideEntryView struct {
	Code   string
	Label  string
	Rule   string
	Points string
	Anchor string
}

// GuideLintView is one construction-lint row grouped under its severity.
type GuideLintView struct {
	Code     string
	Severity string
	Class    string
	Label    string
	Rule     string
	Anchor   string
}

// analyzerGuide serves GET /analyzer/guide and GET /docs/grading from
// analyzer.Catalog().
func (h *slipHandlers) analyzerGuide(w http.ResponseWriter, r *http.Request) {
	backURL := safeReturnPath(r.URL.Query().Get("from"))

	page := AnalyzerGuidePage{
		Page:    h.pageWithTab(r, "Grading & Analyzer Guide", TabDocs),
		BackURL: backURL,
		Nav:     docsNav("grading", backURL),
	}
	for _, entry := range analyzer.Catalog() {
		switch entry.Kind {
		case analyzer.CatalogSection:
			page.Sections = append(page.Sections, guideEntryView(entry))
		case analyzer.CatalogValue:
			page.Value = append(page.Value, guideEntryView(entry))
		case analyzer.CatalogParlay:
			page.Parlay = append(page.Parlay, guideEntryView(entry))
		case analyzer.CatalogLint:
			page.Lints = append(page.Lints, GuideLintView{
				Code:     entry.Code,
				Severity: entry.Severity,
				Class:    analyzerSeverityClass(entry.Severity),
				Label:    entry.Label,
				Rule:     entry.Rule,
				Anchor:   entry.Anchor,
			})
		}
	}

	h.renderPage(w, "analyzer-guide", page)
}

func guideEntryView(entry analyzer.CatalogEntry) GuideEntryView {
	return GuideEntryView{
		Code:   entry.Code,
		Label:  entry.Label,
		Rule:   entry.Rule,
		Points: entry.Points,
		Anchor: entry.Anchor,
	}
}

// ProcessOutcomeView is the post-game Process vs. Outcome badge for a settled slip.
type ProcessOutcomeView struct {
	Has     bool
	Key     string
	Label   string
	Summary string
	Class   string
}

func newProcessOutcomeView(po analyzer.ProcessOutcome) ProcessOutcomeView {
	if po.Key == "" {
		return ProcessOutcomeView{}
	}
	return ProcessOutcomeView{
		Has:     true,
		Key:     po.Key,
		Label:   po.Label,
		Summary: po.Summary,
		Class:   processOutcomeClass(po.Tone),
	}
}

func processOutcomeClass(tone string) string {
	switch tone {
	case "positive":
		return "bg-positive-soft text-positive-ink"
	case "warn":
		return "bg-warning-soft text-warning-ink"
	case "bad":
		return "bg-danger-soft text-danger-ink"
	default:
		return "bg-surface-2 text-ink-muted"
	}
}

func gradeClass(letter string) string {
	switch letter {
	case "A":
		return "grade-a"
	case "B":
		return "grade-b"
	case "C":
		return "grade-c"
	case "D":
		return "grade-d"
	case "F":
		return "grade-f"
	default:
		return "grade-neutral"
	}
}

// legModel is the nfelo chip beside a leg's odds. A spread shows the model's
// number from the leg team's side; a moneyline shows the model's win
// probability. Anything else, or a game without model data, has no chip.
func legModel(leg db.Leg, games map[string]analyzer.Game) string {
	if leg.Team == nil || leg.GameID == nil {
		return ""
	}
	game, ok := games[*leg.GameID]
	if !ok || game.Nfelo == nil {
		return ""
	}
	switch leg.MarketType {
	case "SPREAD":
		spread, ok := game.ModelSpread(*leg.Team)
		if !ok {
			return ""
		}
		return "nfelo " + formatModelSpread(spread)
	case "ML":
		probability, ok := game.ModelWinProb(*leg.Team)
		if !ok {
			return ""
		}
		return fmt.Sprintf("nfelo %d%%", int(math.Round(probability*100)))
	default:
		return ""
	}
}

// formatModelSpread prints a model spread with one decimal and a plus on a
// positive number.
func formatModelSpread(spread float64) string {
	text := strconv.FormatFloat(spread, 'f', 1, 64)
	if spread > 0 {
		return "+" + text
	}
	return text
}

// analyzerSeverityClass colors a lint severity tag on the guide.
func analyzerSeverityClass(severity string) string {
	switch strings.ToLower(strings.TrimSpace(severity)) {
	case "red":
		return "lint-red"
	case "yellow":
		return "lint-yellow"
	default:
		return "lint-green"
	}
}

// safeReturnPath keeps a same-site back link, dropping anything absolute,
// protocol-relative, or control-laden so a redirect cannot leave the app.
func safeReturnPath(raw string) string {
	if raw == "" || !strings.HasPrefix(raw, "/") || strings.HasPrefix(raw, "//") {
		return ""
	}
	if strings.ContainsRune(raw, '\\') {
		return ""
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return ""
		}
	}
	if colon := strings.IndexByte(raw, ':'); colon != -1 {
		if slash := strings.IndexByte(raw[1:], '/'); slash == -1 || colon < slash+1 {
			return ""
		}
	}
	parsed, err := url.Parse(raw)
	if err != nil || parsed.IsAbs() || parsed.Host != "" {
		return ""
	}
	return raw
}

// formatImpliedHuman names a probability as an implied percentage.
func formatImpliedHuman(prob float64) string {
	pct := parlay.FormatChance(prob)
	if pct == "" {
		return ""
	}
	return pct + " implied"
}
