package web_test

import (
	"io/fs"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	assets "github.com/kalverra/parlay-club/web"
)

// engagementSection isolates the browser engagement module from app.js.
func engagementSection(t *testing.T) string {
	t.Helper()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	start := strings.Index(script, "// Engagement tracking.")
	require.NotEqual(t, -1, start, "the engagement module is present")
	end := strings.Index(script[start:], "// Client timing telemetry.")
	require.NotEqual(t, -1, end, "the client timing module still follows it")
	return script[start : start+end]
}

func TestAppJSTracksActiveEngagementTime(t *testing.T) {
	t.Parallel()

	section := engagementSection(t)

	for _, want := range []string{
		`const engagementEndpoint = "/engagement"`,
		"engagementVersion",
		"engagementIdleTimeoutMs = 3 * 60 * 1000",
		"engagementFlushIntervalMs = 5 * 60 * 1000",
		"engagementMaxBeaconActiveMs = 10 * 60 * 1000",
		`"visibilitychange"`,
		`"pagehide"`,
		`"pointerdown"`,
		`"touchstart"`,
		`"scroll"`,
		`"keydown"`,
		"engagementLastActivityAt + engagementIdleTimeoutMs",
		"htmx:afterSwap",
		"popstate",
		"flushEngagement()",
		"navigator.sendBeacon",
		"new Blob([body], { type: \"application/json\" })",
		`v: engagementVersion`,
		"path,",
		"active_ms:",
		"taps,",
	} {
		assert.Contains(t, section, want)
	}

	assert.NotContains(t, section, "fetch(", "a failed beacon is not retried")
	assert.NotContains(t, section, "setInterval", "flush timing runs only while active")
}

func TestAppJSCapsEngagementPayloadAndTaps(t *testing.T) {
	t.Parallel()

	section := engagementSection(t)

	for _, want := range []string{
		"engagementMaxPayloadBytes",
		"engagementMaxDistinctTaps = 40",
		"engagementMaxTapCount = 200",
		"engagementTaps.size >= engagementMaxDistinctTaps",
		"current >= engagementMaxTapCount",
		"recordEngagementTap(name)",
		"recordEngagementTap(control.getAttribute(\"data-track\") || \"\")",
		`target.closest("[data-track]")`,
		"engagementMaxBeaconActiveMs",
	} {
		assert.Contains(t, section, want)
	}
}

func TestAppJSKeepsEngagementFreeOfUserData(t *testing.T) {
	t.Parallel()

	section := engagementSection(t)

	for _, unwanted := range []string{
		"navigator.userAgent",
		"document.cookie",
		"localStorage",
		"location.search",
		"textContent",
		"email",
		"player_name",
		"user_id",
	} {
		assert.NotContains(t, section, unwanted)
	}
}

func TestAppJSCountsSelectsOnChangeOnly(t *testing.T) {
	t.Parallel()

	section := engagementSection(t)

	assert.Contains(t, section, `for (const eventName of ["click", "change"])`)
	assert.Contains(t, section, `(control instanceof HTMLSelectElement) !== (event.type === "change")`)
}

func TestAppJSFlushesEngagementBeforeSignOut(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)

	assert.Regexp(t, `flushEngagement\(\);\s+form\.submit\(\);`, string(source))
}
