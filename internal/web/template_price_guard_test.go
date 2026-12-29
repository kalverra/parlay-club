package web_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

// TestTemplatesPairEveryPriceWithAChance fails when a template prints an odds
// or price field outside the shared price-chance partial. Hidden inputs,
// input values, data- attributes, scripts, and comments do not count.
func TestTemplatesPairEveryPriceWithAChance(t *testing.T) {
	t.Parallel()

	// Every template prints prices through price-chance; keep the list empty.
	unconverted := map[string]string{}

	verified := make(map[string]bool, len(unconverted))
	err := fs.WalkDir(assets.Templates, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}
		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		hits := templatePricePrints(string(data))
		if len(hits) == 0 {
			return nil
		}
		if _, ok := unconverted[path]; ok {
			verified[path] = true
			return nil
		}
		for _, hit := range hits {
			t.Errorf("%s prints a price outside price-chance: %s", path, hit)
		}
		return nil
	})
	require.NoError(t, err)
	for path, reason := range unconverted {
		assert.NotEmpty(t, reason, "unconverted template %s needs a reason", path)
		assert.True(t, verified[path], "unconverted template %s has no price prints; remove it", path)
	}
}

// TestFormatOddsCallSitesAreListed fails when a Go function calls a raw price
// formatter without a reason. Visible prices go through the price-chance
// constructor; prose prices add their implied chance beside the price. The
// allowlist keeps every remaining raw-price formatter explicit and removes
// stale entries.
func TestFormatOddsCallSitesAreListed(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		"internal/board/board.go:driftPriceInParens":             "prose drift note prints the price with its implied chance beside it",
		"internal/board/board.go:formatOddsWithImplied":          "prose helper pairs a price with its implied chance",
		"internal/board/boost.go:evalBoostLegFloor":              "boost rule labels the minimum leg-odds threshold",
		"internal/board/boost.go:evalBoostMinCombined":           "boost rule pairs the actual combined price with its implied chance and labels the bare minimum threshold",
		"internal/web/build_fits.go:buildAutoFinishView":         "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/build_fits.go:mapBestFitCard":              "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/build_fits.go:mapBestFitPrice":             "legacy spectrum strings stay in the price spectrum input for its markers",
		"internal/web/build_scripts.go:mapGameScriptCard":        "legacy combined Odds string kept beside the rendered CombinedPriceChance pair",
		"internal/web/build_workbench.go:buildWorkbenchFromView": "legacy Odds and CombinedAmerican strings kept beside the rendered PriceChance pairs",
		"internal/web/export.go:exportLinkViews":                 "legacy Price string kept beside the rendered PriceChance pair",
		"internal/web/export.go:exportCopyText":                  "plain-text export copy lists each leg's price for pasting into a sportsbook",
		"internal/web/games.go:gameLineView":                     "legacy Price string kept beside the rendered PriceChance pair",
		"internal/web/market_eval.go:buildPriceTagViews":         "legacy AvgOdds string kept beside the rendered AvgOddsPriceChance pair",
		"internal/web/modes.go:buildVersusBoardView":             "legacy CombinedOdds and HitOdds strings gate the rendered PriceChance pairs",
		"internal/web/pick.go:dockFrom":                          "legacy CombinedAmerican string kept beside the rendered CombinedPriceChance pair",
		"internal/web/pick.go:buildTrayLegs":                     "legacy TrayLegView Odds string kept beside the rendered PriceChance pair",
		"internal/web/pick.go:pickRowView":                       "legacy PickRowView Price string kept beside the rendered PriceChance pair",
		"internal/web/pick.go:pickRowFromLeg":                    "legacy PickRowView Price string kept beside the rendered PriceChance pair",
		"internal/web/player.go:playerResearchOptionView":        "legacy Price string kept beside the rendered PriceChance pair",
		"internal/web/price_chance.go:newPriceChanceView":        "the shared price-chance constructor formats the visible price",
		"internal/web/recap.go:buildRecapPage":                   "legacy CombinedOdds and WinningOdds strings kept beside the rendered PriceChance pairs",
		"internal/web/record.go:buildRecordTransparencyView":     "legacy AvgOdds string kept beside the rendered AvgOddsPriceChance pair",
		"internal/web/record.go:buildHighlightLegView":           "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/record.go:buildRecordWorstBeatView":        "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/record.go:buildMemberBets":                 "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/record.go:buildLeaderboardViews":           "legacy AvgLegOdds string kept beside the rendered AvgLegOddsPriceChance pair",
		"internal/web/record.go:buildVersusMemberMatches":        "legacy CombinedOdds and HitOdds strings gate the rendered PriceChance pairs",
		"internal/web/research.go:researchCards":                 "legacy Odds string kept beside the rendered PriceChance pair",
		"internal/web/slips.go:highlightsView":                   "legacy CombinedOdds string kept beside the rendered CombinedPriceChance pair",
		"internal/web/slips.go:legHighlightView":                 "legacy Price string kept beside the rendered PriceChance pair",
		"internal/web/slips.go:legViews":                         "legacy LegView Odds string kept beside the rendered PriceChance pair",
		"internal/web/slips.go:slipCombinedOdds":                 "combined odds helper returns the formatted price beside the combined PriceChance pair",
		"internal/web/slips.go:formatOddsWithImplied":            "prose wager and SGP copy pairs a price with its implied chance",
		"internal/record/recap.go:formatOddsWithImplied":         "prose recap and tag copy pairs a price with its implied chance",
		"internal/progress/autopsy.go:populateDecidingLeg":       "legacy deciding odds string kept beside the numeric price used by price-chance",
	}
	root := webModuleRoot(t)
	seen := make(map[string]bool, len(allowed))
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			found := false
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if found {
					return false
				}
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				switch fun := call.Fun.(type) {
				case *ast.Ident:
					found = rawPriceFormatterNames[fun.Name]
				case *ast.SelectorExpr:
					found = rawPriceFormatterNames[fun.Sel.Name]
				}
				return !found
			})
			if !found {
				continue
			}
			site := rel + ":" + fn.Name.Name
			seen[site] = true
			if _, ok := allowed[site]; !ok {
				t.Errorf("%s calls formatOdds; render through price-chance, add the implied chance in prose, or add a reasoned entry", site)
			}
		}
		return nil
	})
	require.NoError(t, err)
	assert.NotEmpty(t, seen, "formatOdds scanner found no call sites")
	for site, reason := range allowed {
		assert.NotEmpty(t, reason, "formatOdds site %s needs a reason", site)
		assert.True(t, seen[site], "formatOdds site %s is no longer used; remove it", site)
	}
}

// TestHideChanceIsListed fails when a view hides the chance text without a
// reason. HideChance is only for rows that already show a chance pill.
func TestHideChanceIsListed(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		"internal/web/price_chance.go:withoutChance": "shared helper for rows that already render a chance pill beside the price",
		"internal/web/pick.go:pickRowView":           "pick board cells already render leg-review-inline beside the price",
		"internal/web/pick.go:buildTrayLegs":         "tray rows already render leg-review-pills beside the price",
		"templates/partials.html:slip-panel":         "slip leg rows render leg-review-pills beside the hidden-chance price pair",
		"templates/partials.html:research-explore":   "research cards render leg-review-pills beside the hidden-chance price pair",
		"templates/partials.html:highlight-leg-row":  "highlight rows render leg-review-pills beside the hidden-chance price pair",
		"templates/partials.html:slip-share-view":    "share leg rows render leg-review-pills or live pills beside the hidden-chance price pair",
		"templates/partials.html:player-line-group":  "player prop option cards render leg-review-pills beside the hidden-chance price pair",
		"templates/research_bet.html:content":        "bet page summary and related cards render leg-review-pills beside the hidden-chance price pair",
	}
	root := webModuleRoot(t)
	seen := make(map[string]bool, len(allowed))
	fset := token.NewFileSet()

	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() {
			if path == root {
				return nil
			}
			name := d.Name()
			if strings.HasPrefix(name, ".") || name == "node_modules" || name == "vendor" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		file, err := parser.ParseFile(fset, path, nil, 0)
		if err != nil {
			return err
		}
		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			found := false
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				if found {
					return false
				}
				if isHideChanceTrue(node) {
					found = true
					return false
				}
				return true
			})
			if !found {
				continue
			}
			site := rel + ":" + fn.Name.Name
			seen[site] = true
			if _, ok := allowed[site]; !ok {
				t.Errorf("%s sets HideChance true; add it to the reasoned list or show the chance", site)
			}
		}
		return nil
	})
	require.NoError(t, err)

	defineRE := regexp.MustCompile(`\{\{define "([^"]+)"\}\}`)
	useRE := regexp.MustCompile(`withoutChance`)
	err = fs.WalkDir(assets.Templates, ".", func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil || d.IsDir() || !strings.HasSuffix(path, ".html") {
			return walkErr
		}
		data, err := assets.Templates.ReadFile(path)
		if err != nil {
			return err
		}
		src := string(data)
		defs := defineRE.FindAllStringSubmatchIndex(src, -1)
		found := make(map[string]bool)
		for _, use := range useRE.FindAllStringIndex(src, -1) {
			block := ""
			for _, def := range defs {
				if def[0] <= use[0] {
					block = src[def[2]:def[3]]
				} else {
					break
				}
			}
			found[path+":"+block] = true
		}
		for site := range found {
			seen[site] = true
			if _, ok := allowed[site]; !ok {
				t.Errorf("%s uses withoutChance; add it to the reasoned list or show the chance", site)
			}
		}
		return nil
	})
	require.NoError(t, err)

	for site, reason := range allowed {
		assert.NotEmpty(t, reason, "HideChance site %s needs a reason", site)
		assert.True(t, seen[site], "HideChance site %s is no longer used; remove it", site)
	}
}

func isHideChanceTrue(node ast.Node) bool {
	switch n := node.(type) {
	case *ast.AssignStmt:
		if len(n.Lhs) != 1 || len(n.Rhs) != 1 {
			return false
		}
		sel, ok := n.Lhs[0].(*ast.SelectorExpr)
		if !ok || sel.Sel.Name != "HideChance" {
			return false
		}
		ident, ok := n.Rhs[0].(*ast.Ident)
		return ok && ident.Name == "true"
	case *ast.KeyValueExpr:
		key, ok := n.Key.(*ast.Ident)
		if !ok || key.Name != "HideChance" {
			return false
		}
		ident, ok := n.Value.(*ast.Ident)
		return ok && ident.Name == "true"
	}
	return false
}

func webModuleRoot(t *testing.T) string {
	t.Helper()
	dir, err := os.Getwd()
	require.NoError(t, err)
	for {
		if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
			return dir
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			require.FailNow(t, "could not find go.mod above test directory")
		}
		dir = parent
	}
}

var (
	templateActionRE = regexp.MustCompile(`(?s)\{\{(.*?)\}\}`)
	templateChainRE  = regexp.MustCompile(
		`(?:\$[A-Za-z_][A-Za-z0-9_]*|\.[A-Za-z_][A-Za-z0-9_]*)(?:\.[A-Za-z_][A-Za-z0-9_]*)*`,
	)
	templateStripREs = []*regexp.Regexp{
		regexp.MustCompile(`(?s)<!--.*?-->`),
		regexp.MustCompile(`(?is)<script\b[^>]*>.*?</script>`),
		regexp.MustCompile(`(?is)<input\b[^>]*>`),
		regexp.MustCompile(`(?is)\bdata-[a-z0-9_-]+\s*=\s*"[^"]*"`),
		regexp.MustCompile(`(?is)\bdata-[a-z0-9_-]+\s*=\s*'[^']*'`),
	}
)

var rawPriceFormatterNames = map[string]bool{
	"formatOdds":         true,
	"formatAmericanOdds": true,
	"formatAutopsyOdds":  true,
}

var priceFieldNames = map[string]bool{
	"Odds":                 true,
	"OddsText":             true,
	"OddsValue":            true,
	"Price":                true,
	"CombinedOdds":         true,
	"CombinedAmerican":     true,
	"CombinedImplied":      true,
	"CombinedImpliedHuman": true,
	"FairOdds":             true,
	"OfferedOdds":          true,
	"MedianOdds":           true,
	"BestPrice":            true,
	"ConsensusPrice":       true,
	"HomePrice":            true,
	"AvgOdds":              true,
	"AvgLegOdds":           true,
	"HitOdds":              true,
	"DecidingOdds":         true,
	"Implied":              true,
	"ImpliedHuman":         true,
	"ImpliedChance":        true,
}

func templatePricePrints(src string) []string {
	cleaned := stripTemplateDefine(src, "price-chance")
	for _, re := range templateStripREs {
		cleaned = re.ReplaceAllString(cleaned, "")
	}
	var out []string
	for _, match := range templateActionRE.FindAllStringSubmatch(cleaned, -1) {
		body := strings.TrimSpace(strings.Trim(match[1], "-"))
		if body == "" || isTemplateControl(body) || strings.Contains(body, ":=") {
			continue
		}
		for _, token := range templateChainRE.FindAllString(body, -1) {
			parts := strings.Split(token, ".")
			last := parts[len(parts)-1]
			if priceFieldNames[last] {
				out = append(out, body)
				break
			}
		}
	}
	return out
}

func stripTemplateDefine(src, name string) string {
	marker := `{{define "` + name + `"}}`
	before, after, ok := strings.Cut(src, marker)
	if !ok {
		return src
	}
	rest := after
	next := strings.Index(rest, `{{define "`)
	if next < 0 {
		return before
	}
	return before + rest[next:]
}

func isTemplateControl(body string) bool {
	lower := strings.ToLower(strings.TrimSpace(body))
	switch {
	case strings.HasPrefix(lower, "/*"):
		return true
	case lower == "else" || lower == "end" || lower == "break" || lower == "continue":
		return true
	}
	for _, prefix := range []string{"if ", "if(", "else ", "else if", "range ", "with ", "template ", "define ", "block "} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}
