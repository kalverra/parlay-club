package web

import (
	"io/fs"
	"regexp"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

// jsRoutePattern matches one entry of clientTimingRoutePatterns in app.js, such
// as `[/^\/slips\/\d+$/, "/slips/{id}"],`.
var jsRoutePattern = regexp.MustCompile(`\[/[^\]]*/, "([^"]+)"\]`)

// TestClientTimingRouteAllowlistMatchesTheBrowser keeps the handler's allowlist
// and the browser's canonical labels from drifting. A label the browser sends
// but the handler refuses drops every sample; a label the handler accepts but
// the browser never sends is dead weight that hides a missing route.
func TestClientTimingRouteAllowlistMatchesTheBrowser(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)

	matches := jsRoutePattern.FindAllStringSubmatch(string(source), -1)
	require.NotEmpty(t, matches, "the browser route allowlist is present")

	browserRoutes := make(map[string]bool, len(matches))
	for _, match := range matches {
		browserRoutes[match[1]] = true
	}

	assert.Len(t, browserRoutes, len(clientTimingRoutes), "both allowlists hold the same routes")
	for route := range browserRoutes {
		assert.True(t, clientTimingRoutes[route], "handler accepts browser route %q", route)
	}
	for route := range clientTimingRoutes {
		assert.True(t, browserRoutes[route], "browser sends handler route %q", route)
	}
}
