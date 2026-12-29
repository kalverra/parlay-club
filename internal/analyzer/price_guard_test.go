package analyzer_test

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestOnlyTheAnalyzerTurnsPricesIntoChances scans non-test Go files and fails
// when code outside internal/analyzer calls the two-way de-vig helpers, or when
// code outside internal/analyzer and internal/parlay calls a raw implied
// probability helper without a reasoned allowlist entry.
func TestOnlyTheAnalyzerTurnsPricesIntoChances(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		"internal/bankroll/sizing.go":     "Kelly stake sizing falls back to a raw price when no fair probability is supplied",
		"internal/board/board.go":         "popularity sorting uses a price's implied chance as a prominence input",
		"internal/board/explorer.go":      "research explorer card implied percent is converted to the shared price-chance display in Phase 3",
		"internal/eval/loader.go":         "offline eval canonicalizes archived odds rows by raw implied price validity",
		"internal/eval/picks/evaluate.go": "offline pick eval groups closing odds and resolves default break-even from a pick's own price",
		"internal/eval/policies.go":       "weekly policy backtest estimates fair chance from raw implied price when no fair hit chance is stored",
		"internal/progress/progress.go":   "live progress falls back to the leg price's implied chance when no fair probability is passed",
		"internal/record/patterns.go":     "Record Book vs odds lift compares results with the price actually paid",
		"internal/record/record.go":       "Record Book vs odds lift compares results with the price actually paid",
		"internal/research/builder.go":    "research price spectrum markers plot raw implied prices against the market and fair price",
		"internal/sandbox/snapshots.go":   "sandbox live-probability snapshot seeding multiplies raw pre-game implied chances",
		"internal/web/build_fits.go":      "Phase 2: Best Fits card implied label moves to the shared price-chance display",
		"internal/web/build_workbench.go": "Phase 2: Build dock combined implied chance moves to the shared price-chance display",
		"internal/web/pick.go":            "Phase 2: pick board and dock implied labels move to the shared price-chance display",
		"internal/web/player.go":          "Phase 3: player research option implied label moves to a resolved HitChance",
		"internal/web/research.go":        "Phase 3: research cards, bet preview, and book snapshots move to a resolved HitChance",
		"internal/web/slips.go":           "Phase 3: slip, combo, and share implied labels move to a resolved HitChance",
	}

	devigNames := map[string]bool{
		"DevigTwoWay":      true,
		"DevigTwoWayPower": true,
	}
	impliedNames := map[string]bool{
		"ImpliedProb":        true,
		"DecimalImpliedProb": true,
	}

	root := moduleRoot(t)
	fset := token.NewFileSet()
	verified := make(map[string]bool, len(allowed))
	checked := 0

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
			return fmt.Errorf("parse %s: %w", rel, err)
		}
		importName := parlayImportName(file)
		if importName == "" {
			return nil
		}
		ast.Inspect(file, func(node ast.Node) bool {
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			ident, ok := selector.X.(*ast.Ident)
			if !ok || ident.Name != importName {
				return true
			}
			name := selector.Sel.Name
			if devigNames[name] {
				if strings.HasPrefix(rel, "internal/analyzer/") {
					return true
				}
				checked++
				t.Errorf(
					"%s calls parlay.%s at line %d; de-vig only in internal/analyzer behind ResolveFairRef and HitChance",
					rel,
					name,
					fset.Position(selector.Pos()).Line,
				)
				return true
			}
			if !impliedNames[name] {
				return true
			}
			checked++
			if strings.HasPrefix(rel, "internal/analyzer/") {
				return true
			}
			reason, ok := allowed[rel]
			if !ok {
				t.Errorf(
					"%s calls parlay.%s at line %d; use analyzer.HitChanceFromPrice or add a reasoned allowlist entry",
					rel,
					name,
					fset.Position(selector.Pos()).Line,
				)
				return true
			}
			assert.NotEmpty(t, reason, "allowlist entry %s needs a reason", rel)
			verified[rel] = true
			return true
		})
		return nil
	})
	require.NoError(t, err)
	require.NotZero(t, checked, "price guard found no price-to-chance calls; scanner may be broken")
	for file, reason := range allowed {
		assert.NotEmpty(t, reason, "allowlist entry %s needs a reason", file)
		assert.True(t, verified[file], "allowlist entry %s has no matching call; remove it", file)
	}
}

func parlayImportName(file *ast.File) string {
	for _, imp := range file.Imports {
		path, err := strconv.Unquote(imp.Path.Value)
		if err != nil || path != "github.com/kalverra/parlay-club/internal/parlay" {
			continue
		}
		if imp.Name != nil {
			return imp.Name.Name
		}
		return "parlay"
	}
	return ""
}

func moduleRoot(t *testing.T) string {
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
