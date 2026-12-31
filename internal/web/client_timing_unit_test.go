package web

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

// TestClientTimingRouteAllowlistMatchesTheCanonicalLabels keeps the handler's
// allowlist pinned to the canonical labels the browser sends. A label the
// browser sends but the handler refuses drops every sample; a label the handler
// accepts but the browser never sends is dead weight that hides a missing
// route. The browser behavior test drives every TypeScript route label through
// the handler.
func TestClientTimingRouteAllowlistMatchesTheCanonicalLabels(t *testing.T) {
	t.Parallel()

	labels := []string{
		"/",
		"/groups/{id}/week",
		"/record",
		"/record/parts/{part}",
		"/record/members/{id}",
		"/record/members/{id}/parts/{part}",
		"/build",
		"/games",
		"/games/{id}/props",
		"/players/{id}",
		"/slips/draft",
		"/slips/new",
		"/slips/new/games",
		"/slips/{id}",
		"/slips/{id}/pick",
		"/slips/{id}/pick/results",
		"/slips/{id}/pick/slate",
		"/slips/{id}/pick/detail",
		"/slips/{id}/pick/signals",
		"/slips/{id}/pick/signals/list",
		"/slips/{id}/pick/swap",
		"/slips/{id}/pick/dock",
		"/slips/{id}/pick/players/{id}",
		"/slips/{id}/tray",
		"/slips/{id}/panel",
		"/slips/{id}/pairs",
		"/slips/{id}/highlights",
		"/slips/{id}/export",
		"/slips/{id}/activity",
		"/slips/{id}/share-card",
		"/slips/{id}/wagers/me",
	}

	want := make(map[string]bool, len(labels))
	for _, label := range labels {
		want[label] = true
	}
	assert.Equal(t, want, clientTimingRoutes)
}
