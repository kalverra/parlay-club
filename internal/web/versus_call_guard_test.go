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

// TestWebDoesNotReadRawSlipLegs scans the non-test files in internal/web for
// calls to the raw leg reads. Viewer-facing handlers and templates must ask
// internal/slips for a Picks or View instead.
func TestWebDoesNotReadRawSlipLegs(t *testing.T) {
	t.Parallel()

	allowed := map[string]string{
		"slips.go:loadLeg":                   "loadLeg checks LegVisible before returning a leg",
		"manage.go:evaluateSlipManageImpact": "slip settings counts and status booleans only",
		"manage.go:buildManageSlipPage":      "slip settings counts and game flags only",
	}

	entries, err := os.ReadDir(".")
	require.NoError(t, err)

	fset := token.NewFileSet()
	checked := 0
	verified := make(map[string]bool, len(allowed))

	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, err := parser.ParseFile(fset, name, nil, 0)
		require.NoError(t, err)

		for _, decl := range file.Decls {
			fn, ok := decl.(*ast.FuncDecl)
			if !ok || fn.Body == nil {
				continue
			}
			ast.Inspect(fn.Body, func(node ast.Node) bool {
				call, ok := node.(*ast.CallExpr)
				if !ok {
					return true
				}
				selector, ok := call.Fun.(*ast.SelectorExpr)
				if !ok {
					return true
				}
				switch selector.Sel.Name {
				case "LegsForSlip", "LegsForSlips", "LegByID":
					checked++
					key := fmt.Sprintf("%s:%s", filepath.Base(name), fn.Name.Name)
					if reason, ok := allowed[key]; ok {
						assert.NotEmpty(t, reason, "allowlist entry %s needs a reason", key)
						verified[key] = true
						return true
					}
					position := fset.Position(call.Pos())
					t.Errorf(
						"raw leg read %s at %s:%d; use slips.LoadPicks, LoadView, LoadViews, or LegVisible instead",
						selector.Sel.Name,
						filepath.Base(position.Filename),
						position.Line,
					)
				}
				return true
			})
		}
	}

	require.NotZero(t, checked, "call guard found no raw leg reads; scanner may be broken")
	for key := range allowed {
		assert.True(t, verified[key], "allowlist entry %s has no matching call; remove it", key)
	}
}
