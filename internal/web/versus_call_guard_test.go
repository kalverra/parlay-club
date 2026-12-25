package web

import (
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// TestWebDoesNotReadRawSlipLegs scans the non-test files in internal/web and
// internal/research for calls or method values that read raw legs. Viewer-facing
// handlers and templates must ask internal/slips for a Picks or View instead.
func TestWebDoesNotReadRawSlipLegs(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		"slips.go:loadLeg":                   "loadLeg checks LegVisible before returning a leg",
		"slips.go:resolveVisibleLeg":         "resolveVisibleLeg checks group membership and LegVisible before research uses market and line",
		"manage.go:evaluateSlipManageImpact": "slip settings counts and status booleans only",
		"manage.go:buildManageSlipPage":      "slip settings counts and game flags only",
	}

	var files []string
	for _, dir := range []string{".", filepath.Join("..", "research")} {
		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		for _, entry := range entries {
			name := entry.Name()
			if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
				continue
			}
			files = append(files, filepath.Join(dir, name))
		}
	}

	fset := token.NewFileSet()
	checked := 0
	verified := make(map[string]bool, len(allowed))

	for _, path := range files {
		file, err := parser.ParseFile(fset, path, nil, 0)
		require.NoError(t, err)

		var stack []ast.Node
		enclosing := ""
		ast.Inspect(file, func(node ast.Node) bool {
			if node == nil {
				if len(stack) == 0 {
					return true
				}
				top := stack[len(stack)-1]
				stack = stack[:len(stack)-1]
				if _, ok := top.(*ast.FuncDecl); ok {
					enclosing = ""
				}
				return true
			}
			stack = append(stack, node)
			if fn, ok := node.(*ast.FuncDecl); ok {
				enclosing = fn.Name.Name
			}
			selector, ok := node.(*ast.SelectorExpr)
			if !ok {
				return true
			}
			switch selector.Sel.Name {
			case "LegsForSlip", "LegsForSlips", "LegByID", "SlipsWithLegsForWeek":
				checked++
				fnName := enclosing
				if fnName == "" {
					fnName = "<package>"
				}
				key := fmt.Sprintf("%s:%s", filepath.ToSlash(path), fnName)
				if reason, ok := allowed[key]; ok {
					assert.NotEmpty(t, reason, "allowlist entry %s needs a reason", key)
					verified[key] = true
					return true
				}
				position := fset.Position(selector.Pos())
				t.Errorf(
					"raw leg read %s at %s:%d; use slips.LoadPicks, LoadView, LoadViews, or LegVisible instead",
					selector.Sel.Name,
					filepath.ToSlash(position.Filename),
					position.Line,
				)
			}
			return true
		})
	}

	require.NotZero(t, checked, "call guard found no raw leg reads; scanner may be broken")
	for key := range allowed {
		assert.True(t, verified[key], "allowlist entry %s has no matching call; remove it", key)
	}
}
