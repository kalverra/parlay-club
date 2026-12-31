package web_test

import (
	"bytes"
	"image/png"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	webui "github.com/kalverra/parlay-club/internal/web"
	assets "github.com/kalverra/parlay-club/web"
)

func TestAssetURL(t *testing.T) {
	t.Parallel()

	url := webui.AssetURL("app.css")
	assert.Regexp(t, `^/static/app\.css\?v=[0-9a-f]{10}$`, url)
	assert.NotEqual(t, url, webui.AssetURL("app.js"))
	assert.Equal(t, "/static/missing.css", webui.AssetURL("missing.css"))
}

func TestStaticHandlerServesForAYear(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/app.css", nil))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "public, max-age=31536000, immutable", recorder.Header().Get("Cache-Control"))
	assert.Equal(t, "text/css; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.NotEmpty(t, recorder.Body.String())
}

func TestStaticHandlerIgnoresVersionQuery(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(
		t.Context(),
		http.MethodGet,
		webui.AssetURL("app.js"),
		nil,
	))

	assert.Equal(t, http.StatusOK, recorder.Code)
	assert.Equal(t, "text/javascript; charset=utf-8", recorder.Header().Get("Content-Type"))
	assert.NotEmpty(t, recorder.Body.String())
}

func TestStaticHandlerMissingFile(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/missing.css", nil))

	assert.Equal(t, http.StatusNotFound, recorder.Code)
}

func TestAppJSKeepsThePickSlateScroll(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	assert.Contains(t, script, `querySelectorAll<HTMLElement>("[data-keep-scroll]")`)
	assert.Contains(t, script, "window.scrollY")
	assert.Contains(t, script, "window.scrollTo")
	assert.Contains(t, script, `"pick-detail"`)
	assert.Contains(t, script, "htmx:beforeSwap", "the handler saves the slate's place")
	assert.Contains(t, script, "htmx:afterSwap", "the handler restores it after the swap")
}

func TestAppJSPreviewStakeSyncsTheDockAndSheet(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`const payoutStakeBtn = target.closest("[data-payout-stake]");`,
		`const container = payoutStakeBtn.closest("[data-payout]");`,
		"savePreviewStake(stake);",
		"applyPreviewStake(container, stake);",
		"function applyPreviewStake(container: Element | null, stake: number): void {",
		`document.querySelectorAll<HTMLElement>("[data-payout]")`,
		`container.getAttribute("data-decimal-odds")`,
		`container.querySelector("[data-payout-label]")`,
		`container.querySelector("[data-payout-profit]")`,
		"function restoreTrayPayoutStake(root: Element | Document | null): void {",
		`scope.querySelectorAll<HTMLElement>("[data-payout]")`,
		"restoreTrayPayoutStake(swapRoot);",
		"restoreTrayPayoutStake(document);",
	} {
		assert.Contains(t, script, want)
	}

	for _, gone := range []string{
		"data-tray-payout",
		"data-payout-preview",
		"formatPayoutPreviewLine",
	} {
		assert.NotContains(t, script, gone)
	}

	assert.Equal(t, 1, strings.Count(script, "function formatPreviewDollars(amount: number): string"),
		"the bar and the sheet share one dollar formatter")
}

func TestAppJSReservesThePickDockHeight(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`"--dock-reserve"`,
		`".ui-pick-dock"`,
		`".ui-dock-bar"`,
		`"nav.ui-tab-bar"`,
		"ResizeObserver",
		"function measureDockReserve()",
		"function observeDockReserve()",
		"observeDockReserve();",
	} {
		assert.Contains(t, script, want)
	}
}

func TestAppJSLoadsShareCaptureFromBodyAndDropsBugModal(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`document.body?.getAttribute("data-html2canvas-src")`,
		"html2canvas",
		`"image/png"`,
		"loadHtml2Canvas()",
		"hideClosedDetailsInClone",
		"htmx:beforeSwap",
	} {
		assert.Contains(t, script, want)
	}

	for _, gone := range []string{
		`"bug-report-trigger"`,
		`"bug-report-dialog"`,
		`"bug-report-form"`,
		`"bug-report-error"`,
		`"bug-preview-slot"`,
		`"bug-preview"`,
		`"bug-input-screenshot"`,
		`"bug-input-page-url"`,
		`"bug-input-screen-size"`,
		`"bug-input-user-agent"`,
		"data-bug-dialog-close",
		"showBugReportError",
		"handleBugReportFailure",
	} {
		assert.NotContains(t, script, gone)
	}
}

func TestAppJSPausesAndResumesLiveEventSource(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		"liveIdleTimeoutMs = 3 * 60 * 1000",
		`"pointerdown"`,
		`"keydown"`,
		`"scroll"`,
		`"touchstart"`,
		`"htmx:beforeRequest"`,
		`"visibilitychange"`,
		`"focus"`,
		`"pagehide"`,
		"passive: true",
		"pauseLive",
		"resumeLive",
		"refreshLive",
	} {
		assert.Contains(t, script, want)
	}
}

func TestAppJSRegistersTheServiceWorker(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	assert.Contains(t, script, `navigator.serviceWorker.register("/sw.js")`)
	assert.Contains(t, script, `"serviceWorker" in navigator`, "browsers without a worker skip registration")
}

func TestAppJSHonorsTheLiveStateFrame(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`addEventListener("live-state"`,
		"JSON.parse",
		"liveServerLive",
		"shouldArmLiveIdleTimer(liveURL, document.hidden, liveIdlePaused, liveServerLive)",
		"data-live-label",
		`querySelectorAll<HTMLElement>("[data-live-status]")`,
		`querySelectorAll<HTMLElement>("[data-live-resume]")`,
		`"Reconnecting…"`,
		`"paused"`,
	} {
		assert.Contains(t, script, want)
	}

	assert.Contains(t, script, "clearLiveIdleTimer()", "a live window cancels the idle timer")
}

func TestAppJSReappliesLiveStatusAfterSwaps(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	start := strings.Index(script, "export function initLiveStream")
	require.NotEqual(t, -1, start, "the live stream module exists")
	stream := script[start:]
	after := strings.Index(stream, `ctx.bus.on("htmx:afterSwap"`)
	require.NotEqual(t, -1, after, "the swap handler exists")
	rest := stream[after:]
	end := strings.Index(rest, `ctx.bus.on("htmx:oobAfterSwap"`)
	require.NotEqual(t, -1, end, "the out-of-band handler closes the swap handler")

	assert.Contains(t, rest[:end], "renderLiveStatus()", "a swapped partial gets the live state back")
}

func TestAppJSSwapsSlipShellWhenLiveModeFlips(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	assert.Contains(t, script, `section[data-live-mode]`)
	assert.Contains(t, script, `getAttribute("data-live-mode")`)
	assert.Contains(t, script, `target: "#slip-shell"`)
	assert.Contains(t, script, `select: "#slip-shell"`)
	assert.Contains(t, script, `swap: "outerHTML"`)
	assert.NotContains(t, script, `window.location.reload()`, "a live-mode flip swaps the shell in place")
}

func TestAppJSWakesTheStreamAtKickoff(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	assert.Contains(t, script, `data-next-kickoff`)
	assert.Contains(t, script, `kickoffWakeWindowMs = 6 * 60 * 60 * 1000`)
	assert.Contains(t, script, "kickoffWakeDelayMs")
	assert.Contains(t, script, "closeLive();")
	assert.Contains(t, script, "resetLiveIdleTimer();")
	assert.Contains(t, script, "scheduleKickoffWake()", "the page arms the wake-up on load")
}

func TestAppJSFlashesChangedLiveValues(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`"data-live-key"`,
		"snapshotLiveValues",
		"rememberLiveValues",
		"takeLiveValues",
		`liveFlashClass = "live-flash"`,
		"flashLiveChanges",
		"animationend",
		"animationcancel",
	} {
		assert.Contains(t, script, want)
	}

	before := strings.Index(script, `ctx.bus.on("htmx:beforeSwap"`)
	require.NotEqual(t, -1, before, "the swap handler snapshots old values")
	after := strings.Index(script, `ctx.bus.on("htmx:afterSwap"`)
	require.NotEqual(t, -1, after, "the swap handler flashes new values")
	assert.Contains(t, script[before:after], "rememberLiveValues(")
	assert.Contains(t, script[after:], "flashLiveChanges(")
}

func TestAppJSSharesSlipCardAndLink(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`"slip-share-dialog"`,
		`"slip-share-card"`,
		`"slip-share-feedback"`,
		`"[data-share-open]"`,
		`"[data-close-share-sheet]"`,
		`"[data-share-copy-link]"`,
		`"[data-share-card-image]"`,
		`"[data-share-feedback]"`,
		`"data-share-target"`,
		`"data-share-filename"`,
		`"data-share-title"`,
		`"data-share-feedback"`,
		`resolveShareFeedback(button)`,
		`loadHtml2Canvas()`,
		`"image/png"`,
		`navigator.share`,
		`navigator.canShare`,
		`copyText(url)`,
		`downloadBlob(blob, filename)`,
		`link.download = filename`,
		`hideClosedDetailsInClone`,
		`onclone: hideClosedDetailsInClone`,
	} {
		assert.Contains(t, script, want)
	}

	cssSource, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	assert.Contains(t, string(cssSource), "details:not([open])>:not(summary){display:none}")
}

func TestStaticCSSStacksOpenPlayPopovers(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, `[data-play-marker-wrap][data-play-open=true]{z-index:30}`)
}

func TestStaticCSSStylesChanceExplainLinks(t *testing.T) {
	t.Parallel()

	cssRaw, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(cssRaw)

	assert.Contains(t, style, "[data-chance-explain]")
}

func TestStaticCSSFlashesChangedLiveValues(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, "@keyframes live-flash")
	assert.Contains(t, style, ".live-flash")
	assert.Contains(t, style, "prefers-reduced-motion")
}

func TestStaticCSSPulsesLiveChartDot(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, "@keyframes slip-chart-pulse")
	assert.Contains(t, style, ".slip-chart-pulse")
	assert.Contains(t, style, "prefers-reduced-motion")
}

func TestAppJSControlsSlipChartScrubbing(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`[data-slip-chart] svg`,
		`[data-chart-readout]`,
		`[data-chart-legend]`,
		`data-chart-points`,
		`data-leg-points`,
		`findNearestScrubPoint`,
		`formatScrubReadout`,
		`showChartScrub`,
		`hideChartScrub`,
		`"pointerdown"`,
		`"pointermove"`,
		`"pointerup"`,
		`"pointercancel"`,
		`"pointerout"`,
	} {
		assert.Contains(t, script, want)
	}
}

func TestAppJSAndCSSSupportRecordChartInspection(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`[data-record-chart]`,
		`[data-chart-point]`,
		`[data-chart-popover]`,
		`is-active`,
		`pointerenter`,
		`pointerleave`,
		`focusin`,
		`focusout`,
		`Escape`,
		`View \u2192`,
		`positionRecordChartPopover`,
		`closeRecordChartPopover`,
		`htmx:beforeSwap`,
	} {
		assert.Contains(t, script, want)
	}

	cssRaw, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(cssRaw)

	for _, want := range []string{
		`[data-record-chart]`,
		`[data-chart-point]`,
		`.is-active`,
		`:focus-visible`,
		`[data-chart-popover]`,
		`var(--accent)`,
		`prefers-reduced-motion`,
	} {
		assert.Contains(t, style, want)
	}
}

func TestStaticHasTheInstallIcons(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		size int
	}{
		{name: "icon-180.png", size: 180},
		{name: "icon-192.png", size: 192},
		{name: "icon-512.png", size: 512},
		{name: "icon-maskable-512.png", size: 512},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()

			source, err := fs.ReadFile(assets.Static, "static/"+test.name)
			require.NoError(t, err)

			icon, err := png.Decode(bytes.NewReader(source))
			require.NoError(t, err)

			bounds := icon.Bounds()
			assert.Equal(t, test.size, bounds.Dx())
			assert.Equal(t, test.size, bounds.Dy())
		})
	}
}

func TestAppJSFormatsTimesOnSwappedRoot(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	assert.Contains(t, script, `root.matches("time[datetime]")`)
	assert.Contains(t, script, "export function swappedRoot(event: SwapEventLike | null | undefined")
	assert.Contains(t, script, "formatTimes(swapRoot)")
	assert.Contains(t, script, "formatTimes(swappedRoot(event))")
}

func TestAppJSWiresUniversalSearchDialog(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`document.getElementById("universal-search-dialog")`,
		`document.getElementById("universal-search-trigger")`,
		`document.getElementById("universal-search-q")`,
		`document.getElementById("universal-search-results")`,
		`document.getElementById("pick-state")`,
		"function universalSearchURLWithLiveBoost(rawURL: string): string {",
		`universalSearchBoostParams = ["bb", "bp", "bt", "bl", "bo", "blo", "bg"]`,
		`universalSearchInput.addEventListener("htmx:configRequest"`,
		`event.detail.path = liveURL`,
		`universalSearchResults.setAttribute("data-search-results-url", liveURL)`,
		`fromURL.searchParams.append(param, liveBoost[param])`,
		`parsed.searchParams.set("from", fromURL.pathname + fromURL.search)`,
		"function openUniversalSearch(trigger: Element | null | undefined): void {",
		"function closeUniversalSearch()",
		"openModalSheet(universalSearchDialog, trigger || universalSearchTrigger)",
		"closeModalSheet(universalSearchDialog)",
		`htmx.trigger(document.body, "search-open")`,
		`universalSearchInput.value = ""`,
		`[data-close-search-dialog]`,
		`[data-close-search-on-add]`,
		`[data-search-option]`,
		"function anyOtherDialogOpen(dialog: Element): boolean {",
		"function isEditableShortcutTarget(target: unknown): boolean {",
		`event.key.toLowerCase() === "k"`,
		`event.key === "/"`,
		`input, textarea, select, [contenteditable]`,
		`"ArrowDown"`,
		`"ArrowUp"`,
		`"Enter"`,
		`"Escape"`,
		"activeSearchOption.click()",
		"options[next].focus({ preventScroll: true })",
		`universalSearchDialog.addEventListener("cancel"`,
		`document.body.addEventListener("search-leg-added"`,
		`showToast("Added to your slip.", "success")`,
		"function modalTriggerOutsideSearch(trigger: Element | null): Element | null {",
		"const sheetTrigger = modalTriggerOutsideSearch(modalRequestTrigger(event))",
		"closeUniversalSearch();\n      openBetAddDialog",
		"closeUniversalSearch();\n      openSwapSheet",
	} {
		assert.Contains(t, script, want)
	}

	assert.NotContains(t, script, "universalSearchDialog.showModal",
		"header search opens through the shared modal sheet guard")
	searchStart := strings.Index(script, "// Header search.")
	searchEnd := strings.Index(script, "function resolveShareFeedback")
	require.NotEqual(t, -1, searchStart)
	require.NotEqual(t, -1, searchEnd)
	require.Greater(t, searchEnd, searchStart)
	assert.NotContains(t, script[searchStart:searchEnd], "aria-activedescendant",
		"header search moves DOM focus to the active option instead of a dangling active descendant")
	assert.Equal(t, 1, strings.Count(script, ".showModal()"),
		"openModalSheet stays the one place that opens modal sheets")
}

func TestStaticCSSStagesSheetMotionAndStrips(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	for _, want := range []string{
		"dialog.leg-sheet",
		"overscroll-behavior:contain",
		"@starting-style",
		"dialog.leg-sheet::backdrop",
		"dialog.leg-sheet[open]",
		"dialog.leg-sheet[open]::backdrop",
		"ui-disclosure-chevron",
		"ui-strip",
		"scroll-snap-type:x proximity",
		"prefers-reduced-motion",
	} {
		assert.Contains(t, style, want)
	}
}

func TestTemplatesUseSharedStripsAndDisclosureChevrons(t *testing.T) {
	t.Parallel()

	partialsRaw, err := fs.ReadFile(assets.Templates, "templates/partials.html")
	require.NoError(t, err)
	partials := string(partialsRaw)
	for _, want := range []string{
		`class="ui-strip flex snap-x items-stretch gap-2.5 overflow-x-auto pb-2 pr-1" data-featured-shelf-strip`,
		`class="ui-strip no-scrollbar -mx-1 mt-1 overflow-x-auto" aria-label="Markets"`,
		`aria-label="Signals" data-signal-filters`,
		`aria-label="Compare leg hit chance"`,
		`class="ui-disclosure-body mt-1.5 w-full rounded-lg border border-line bg-surface-2 px-3 py-2 text-xs" data-book-cut-receipt`,
		"ui-disclosure-chevron",
	} {
		assert.Contains(t, partials, want)
	}
	assert.NotContains(t, partials, "group-open:rotate-180",
		"disclosure chevrons use the reduced-motion-safe shared transition")

	pickemRaw, err := fs.ReadFile(assets.Templates, "templates/pickem.html")
	require.NoError(t, err)
	assert.Contains(t, string(pickemRaw),
		`class="ui-strip -mx-1 flex gap-1.5 overflow-x-auto px-1 pb-1" aria-label="Choose week"`)

	layoutRaw, err := fs.ReadFile(assets.Templates, "templates/layout.html")
	require.NoError(t, err)
	assert.Contains(t, string(layoutRaw), "ui-disclosure-chevron")
}

func TestStaticHandlerStaysInsideStaticDir(t *testing.T) {
	t.Parallel()

	handler := webui.StaticHandler()

	for _, path := range []string{"/static/../go.mod", "/static/..%2Fgo.mod", "/static/../../etc/passwd"} {
		recorder := httptest.NewRecorder()
		handler.ServeHTTP(recorder, httptest.NewRequestWithContext(t.Context(), http.MethodGet, path, nil))

		assert.NotEqual(t, http.StatusOK, recorder.Code, "path %s escaped the static dir", path)
	}
}

func TestAppJSOptimisticLegSelection(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		"pendingOptimisticPicks",
		"ui-ticket-cell--picked",
		"setOptimisticCellState",
		"revertOptimisticCellState",
		"findSwitchSiblingCell",
		`"htmx:beforeRequest"`,
		`"htmx:afterRequest"`,
		`"htmx:beforeSwap"`,
		`"htmx:afterSwap"`,
		"button.ui-ticket-cell, button.ui-market-btn",
		"button.ui-ticket-cell--picked, button.ui-market-btn--picked",
		"ui-market-btn--picked",
		"ui-market-btn--good",
		"ui-market-btn--fair",
		"ui-market-btn--ripoff",
	} {
		assert.Contains(t, script, want)
	}
}

func TestAppJSToastsSupportSuccessAndErrorTones(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`function showToast(message: string, tone = "error"): void {`,
		`const success = tone === "success";`,
		`toast.setAttribute("role", success ? "status" : "alert")`,
		`"border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink"`,
		`"border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink"`,
		`showToast("Notifications are on for this device.", "success")`,
		`showToast("Notifications are off for this device.", "success")`,
		`showToast("Sent. Check this device.", "success")`,
	} {
		assert.Contains(t, script, want)
	}
}

func TestAppJSPulsesConfirmationsAndMarksPendingTaps(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`confirmPulseClass = "ui-confirm-pulse"`,
		"function triggerConfirmPulse(element: Element): void {",
		`[data-confirm-pulse]`,
		`getAttribute("data-dock-picked")`,
		"function syncPickDockPulse(root: Element | Document): void {",
		"function handleConfirmPulseSwap(event: HtmxEvent): void {",
		`tapPendingClass = "ui-tap-pending"`,
		`element.setAttribute("aria-busy", "true")`,
		`element.removeAttribute("aria-busy")`,
		"function tapPendingTargets(detail: HtmxEventDetail): HTMLElement[] {",
		"function clearTapPending(entry: PendingTapEntry): void {",
		`if (!isUserTapOrWrite(detail))`,
		"const triggerType = String((triggeringEvent && triggeringEvent.type) || \"\").toLowerCase()",
		`triggerType === "input"`,
		`triggerType === "search"`,
		"event.preventDefault();",
		"pendingTapRequests",
	} {
		assert.Contains(t, script, want)
	}

	guard := strings.Index(script, "function tapPendingTargets(detail: HtmxEventDetail): HTMLElement[] {")
	require.NotEqual(t, -1, guard)
	before := strings.Index(script[guard:], `if (!isUserTapOrWrite(detail))`)
	require.NotEqual(t, -1, before, "pending feedback is gated to user-initiated requests")
	apply := strings.Index(script[guard:], `element.classList.add(tapPendingClass)`)
	require.NotEqual(t, -1, apply)
	assert.Less(t, before, apply, "background requests skip the pending state")

	afterSwap := strings.Index(script, `document.addEventListener("htmx:afterSwap", (event: HtmxEvent) => {`)
	require.NotEqual(t, -1, afterSwap)
	assert.Contains(t, script[afterSwap:], "handleConfirmPulseSwap(event)")
	assert.Contains(t, script[afterSwap:], "syncPickDockPulse(swapRoot)")
}

func TestStaticCSSPulsesMutationConfirmations(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, "@keyframes ui-confirm-pulse")
	assert.Contains(t, style, ".ui-confirm-pulse")
	assert.Contains(t, style, "prefers-reduced-motion")
	assert.Contains(t, style, ".ui-tap-pending")
}

func TestTemplatesMarkConfirmPulseTargets(t *testing.T) {
	t.Parallel()

	tests := []struct {
		file     string
		anchors  []string
		contains []string
	}{
		{
			file:    "partials.html",
			anchors: []string{`data-notification-switch="{{.Kind}}"`},
			contains: []string{
				`data-dock-picked="{{.Picked}}"`,
			},
		},
		{
			file:    "profile.html",
			anchors: []string{`class="space-y-2.5 sm:space-y-4"`},
		},
		{
			file:    "bankroll.html",
			anchors: []string{`id="bankroll-content"`},
		},
		{
			file:    "pickem.html",
			anchors: []string{`data-pickem-game="{{.GameID}}"`},
		},
		{
			file: "groups.html",
			anchors: []string{
				`class="ui-card ui-card-pad space-y-3 sm:space-y-4"`,
				`hx-post="/groups"`,
			},
		},
	}

	for _, test := range tests {
		t.Run(test.file, func(t *testing.T) {
			t.Parallel()

			raw, err := fs.ReadFile(assets.Templates, "templates/"+test.file)
			require.NoError(t, err)
			source := string(raw)

			for _, want := range test.contains {
				assert.Contains(t, source, want)
			}
			for _, anchor := range test.anchors {
				pattern := regexp.MustCompile(`(?s)<[a-zA-Z][^>]*` + regexp.QuoteMeta(anchor) + `[^>]*>`)
				tag := pattern.FindString(source)
				require.NotEmpty(t, tag, "expected an opening tag carrying %s", anchor)
				assert.Regexp(t, `\bdata-confirm-pulse\b`, tag,
					"the element carrying %s should confirm its mutation with a pulse", anchor)
			}
		})
	}
}

// clientTimingSection isolates the browser telemetry module at the end of
// app.js, so an assertion about what it sends cannot match unrelated code.
func clientTimingSection(t *testing.T) string {
	t.Helper()

	script := clientSource(t)

	start := strings.Index(script, "// Client timing telemetry.")
	require.NotEqual(t, -1, start, "the client timing module is present")
	return script[start:]
}

func TestAppJSPairsHTMXTapsWithTheirSwap(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, want := range []string{
		`"htmx:beforeRequest"`,
		`"htmx:afterSwap"`,
		"requestConfig",
		"takeClientTimingTap(detail.elt)",
		"clientTimingRequests.set(xhr",
		"const clientTimingRequests = new WeakMap<object, ClientTimingRequest>()",
		"const settled = event.target",
		"!(settled instanceof Element) || !settled.isConnected",
		"afterNextPaint(",
		`kind: "htmx"`,
		`basis: "swap-paint"`,
		"navigator.sendBeacon",
	} {
		assert.Contains(t, section, want)
	}

	assert.NotContains(t, section, "detail.target.isConnected",
		"an outerHTML swap detaches detail.target, so liveness comes from the settled element")
	assert.GreaterOrEqual(t, strings.Count(section, "requestAnimationFrame("), 2,
		"the report waits two frames so the swap has painted")
}

func TestAppJSReportsFullPageNavigationPhases(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, want := range []string{
		"sessionStorage",
		`"pc_tap_start"`,
		"performance.timeOrigin",
		`"first-contentful-paint"`,
		`basis: fcpMs === undefined ? "dcl" : "fcp"`,
		"domContentLoadedEventEnd",
		"loadEventEnd",
		`kind: "navigation"`,
		`"a[href]"`,
		"defaultPrevented",
		"event.metaKey",
		"path === window.location.pathname",
		"stored.path !== window.location.pathname",
	} {
		assert.Contains(t, section, want)
	}

	assert.Contains(t, section, `window.addEventListener("load", report`, "a slow load still reports")
	assert.Contains(t, section, "setTimeout(report, 5000)", "the report does not wait on load forever")
}

func TestAppJSOnlySamplesUserInitiatedRequests(t *testing.T) {
	t.Parallel()

	script := clientSource(t)
	section := clientTimingSection(t)

	for _, want := range []string{
		"export const userRequestTriggers: ReadonlySet<string> = new Set([",
		"export function isUserGetRequest(detail: HtmxEventDetail | null | undefined): boolean {",
		"background refresh",
		`verb !== "get"`,
		"return userRequestTriggers.has(type);",
	} {
		assert.Contains(t, script, want)
	}

	for _, want := range []string{
		`"pointerdown"`,
		`"keydown"`,
		"return isUserGetRequest(detail);",
		"if (!clientTimingIsUserRequest(detail))",
	} {
		assert.Contains(t, section, want)
	}

	assert.NotContains(t, script, "clientTimingBackgroundTriggers",
		"the user-trigger allowlist is the only rule")
	assert.NotContains(t, section, "clientTimingUserTriggers",
		"client timing reuses the shared user-trigger helper")

	guard := strings.Index(section, "if (!clientTimingIsUserRequest(detail))")
	claim := strings.Index(section, "clientTimingRequests.set(xhr")
	require.NotEqual(t, -1, guard, "the user-request guard exists")
	require.NotEqual(t, -1, claim, "the request claims a tap start")
	assert.Less(t, guard, claim, "a request is dropped before it can claim a tap start")
}

func TestTemplatesPinErrorHandlingHooks(t *testing.T) {
	t.Parallel()

	layout, err := fs.ReadFile(assets.Templates, "templates/layout.html")
	require.NoError(t, err)
	assert.Contains(t, string(layout), `<meta name="htmx-config" content='{"timeout":30000}'>`)
	assert.NotContains(t, string(layout), `id="bug-report-trigger"`)
	assert.NotContains(t, string(layout), `{{template "bug-report-dialog" .}}`)

	partials, err := fs.ReadFile(assets.Templates, "templates/partials.html")
	require.NoError(t, err)
	assert.NotContains(t, string(partials), `id="bug-report-dialog"`)
	assert.NotContains(t, string(partials), `id="bug-report-form"`)
	assert.Contains(t, string(partials), `id="header-bankroll-link"`)

	recordParts, err := fs.ReadFile(assets.Templates, "templates/record_parts.html")
	require.NoError(t, err)
	assert.Contains(t, string(recordParts), `data-record-lazy data-own-error data-record-section=`)
}

func TestAppJSRetriesFailedLoadOnceDisclosures(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		"function loadOnceTarget(event: HtmxEvent): HTMLElement | null {",
		`hasAttribute("data-load-once")`,
		`target.dataset.loaded === "1"`,
		"event.preventDefault();",
		`target.dataset.loaded = "1";`,
		"function resetFailedDisclosure(event: HtmxEvent): void {",
		`document.body.addEventListener("htmx:responseError", resetFailedDisclosure);`,
		`document.body.addEventListener("htmx:sendError", resetFailedDisclosure);`,
		`document.body.addEventListener("htmx:timeout", resetFailedDisclosure);`,
	} {
		assert.Contains(t, script, want)
	}

	partials, err := fs.ReadFile(assets.Templates, "templates/partials.html")
	require.NoError(t, err)
	assert.NotContains(t, string(partials), `hx-trigger="click once"`)
	assert.Equal(t, 6, strings.Count(string(partials), "data-load-once"))

	recordParts, err := fs.ReadFile(assets.Templates, "templates/record_parts.html")
	require.NoError(t, err)
	assert.Contains(t, string(recordParts), `hx-trigger="click once"`,
		"the Record Book disclosure keeps its own retry UI")
}

func TestStaticHostsFontsUnder100KB(t *testing.T) {
	t.Parallel()

	fontFiles := []string{
		"barlow-condensed-v13-latin-600.woff2",
		"barlow-condensed-v13-latin-700.woff2",
		"ibm-plex-mono-v23-latin-400.woff2",
		"ibm-plex-mono-v23-latin-500.woff2",
		"ibm-plex-mono-v23-latin-600.woff2",
		"space-grotesk-v22-latin-500-700.woff2",
	}
	licenses := []string{
		"barlow-condensed-OFL.txt",
		"ibm-plex-mono-OFL.txt",
		"space-grotesk-OFL.txt",
	}

	handler := webui.StaticHandler()
	var total int
	for _, name := range fontFiles {
		data, err := fs.ReadFile(assets.Static, "static/"+name)
		require.NoError(t, err)
		require.True(t, bytes.HasPrefix(data, []byte("wOF2")), "%s is not a valid woff2 file", name)
		total += len(data)

		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, httptest.NewRequestWithContext(t.Context(), http.MethodGet, "/static/"+name, nil))
		assert.Equal(t, http.StatusOK, rec.Code, name)
		assert.Equal(t, "public, max-age=31536000, immutable", rec.Header().Get("Cache-Control"), name)
	}
	assert.Less(t, total, 100*1024, "total font size must stay under 100 KB")

	for _, name := range licenses {
		data, err := fs.ReadFile(assets.Static, "static/"+name)
		require.NoError(t, err)
		assert.NotEmpty(t, data, name)
	}

	cssRaw, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	css := string(cssRaw)
	assert.NotContains(t, css, "fonts.googleapis.com")
	assert.NotContains(t, css, "fonts.gstatic.com")
	assert.Contains(t, css, "font-display:swap")
	for _, name := range fontFiles {
		assert.Contains(t, css, "/static/"+name)
	}
}

func TestTemplatesDoNotReferenceGoogleFonts(t *testing.T) {
	t.Parallel()

	entries, err := fs.ReadDir(assets.Templates, "templates")
	require.NoError(t, err)
	require.NotEmpty(t, entries)

	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := fs.ReadFile(assets.Templates, "templates/"+entry.Name())
		require.NoError(t, err)
		content := string(raw)
		assert.NotContains(t, content, "fonts.googleapis.com", entry.Name())
		assert.NotContains(t, content, "fonts.gstatic.com", entry.Name())
	}
}

func TestMinimumTextSizeFloor(t *testing.T) {
	t.Parallel()

	textSizePattern := regexp.MustCompile(`text-\[([0-9]+(?:\.[0-9]+)?)(px|rem|em)\]`)
	checkFile := func(name, content string) {
		for _, match := range textSizePattern.FindAllStringSubmatch(content, -1) {
			val, err := strconv.ParseFloat(match[1], 64)
			require.NoError(t, err, "%s: %s", name, match[0])
			px := val
			if match[2] == "rem" || match[2] == "em" {
				px = val * 16
			}
			assert.GreaterOrEqual(t, px, 11.0, "%s uses %s below the 11px floor", name, match[0])
		}
	}

	entries, err := fs.ReadDir(assets.Templates, "templates")
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		raw, err := fs.ReadFile(assets.Templates, "templates/"+entry.Name())
		require.NoError(t, err)
		checkFile("web/templates/"+entry.Name(), string(raw))
	}

	goFS := os.DirFS(".")
	goEntries, err := fs.ReadDir(goFS, ".")
	require.NoError(t, err)
	for _, entry := range goEntries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		raw, err := fs.ReadFile(goFS, name)
		require.NoError(t, err)
		checkFile("internal/web/"+name, string(raw))
	}

	checkFile("web/client", clientSource(t))

	cssRaw, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	assert.Contains(t, string(cssRaw), "--text-2xs:.6875rem", "app.css must define text-2xs at 11px")
}

func TestAppJSKeepsClientTimingLabelsCanonical(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, want := range []string{
		"clientTimingRoutePatterns",
		`"/groups/{id}/week"`,
		`"/slips/{id}/pick/results"`,
		"const clientTimingRoutes = new Set(",
		"!clientTimingRoutes.has(payload.route)",
		"v: clientTimingVersion",
		"clientTimingMaxDurationMs",
	} {
		assert.Contains(t, section, want)
	}

	assert.NotRegexp(t, `"/[^"]*\d`, section, "no route label carries a raw ID")
}

func TestAppJSSendsOneBoundedClientTimingBeacon(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, want := range []string{
		`const clientTimingEndpoint = "/client-timing"`,
		`new Blob([body], { type: "application/json" })`,
		"clientTimingMaxPayloadBytes",
	} {
		assert.Contains(t, section, want)
	}

	assert.NotContains(t, section, "fetch(", "a failed beacon is not retried")
	assert.NotContains(t, section, "setInterval", "nothing polls for a second attempt")
}

func TestAppJSDropsStaleClientTimings(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, want := range []string{
		"clientTimingMaxTapAgeMs",
		"Date.now() - tap.wall > clientTimingMaxTapAgeMs",
		"age <= clientTimingMaxTapAgeMs",
		"performance.timeOrigin - stored.at",
		"sinceTap >= 0 && sinceTap <= clientTimingMaxDurationMs",
		"origin + Number(time) - stored.tap",
	} {
		assert.Contains(t, section, want)
	}
}

func TestAppJSKeepsClientTimingsFreeOfUserData(t *testing.T) {
	t.Parallel()

	section := clientTimingSection(t)

	for _, unwanted := range []string{
		"navigator.userAgent",
		"document.cookie",
		"localStorage",
		"location.search",
		"textContent",
		"email",
		"player_name",
	} {
		assert.NotContains(t, section, unwanted)
	}
}

func TestAppJSPreservesLivePanelStateAcrossSwaps(t *testing.T) {
	t.Parallel()

	script := clientSource(t)

	for _, want := range []string{
		`liveFilterAliveStorageKey = "pc_live_filter_alive"`,
		"liveSlipOpenOverrides = new Map<string, boolean>()",
		"readSessionFlag(liveFilterAliveStorageKey",
		"writeSessionFlag(liveFilterAliveStorageKey",
		"export function snapshotLivePanelState(",
		"export function applyLiveFilterAlive(panelState: LivePanelState, panel: HTMLElement | null): void {",
		"export function restoreLivePanelState(",
		`"details[data-live-slip-card] > summary"`,
		`if (!summary || target.closest("a"))`,
		`liveSlipOpenOverrides.set(slipID, !card.hasAttribute("open"))`,
		`"details[data-live-leg-research][open]"`,
		`"details[data-live-leg-research]"`,
		`"[data-live-filter-alive]"`,
		`button.setAttribute("aria-pressed", liveFilterAlive ? "true" : "false")`,
		`card.hidden = liveFilterAlive && !isAlive`,
		`state === "alive" || state === "upcoming"`,
		`card.setAttribute("open", "")`,
		`card.removeAttribute("open")`,
		`details.setAttribute("open", "")`,
	} {
		assert.Contains(t, script, want)
	}

	start := strings.Index(script, "// Keep /live UI state")
	require.NotEqual(t, -1, start)
	end := strings.Index(script[start:], "// Live updates.")
	require.NotEqual(t, -1, end)
	panel := script[start : start+end]
	before := strings.Index(panel, `ctx.bus.on("htmx:beforeSwap"`)
	require.NotEqual(t, -1, before)
	after := strings.Index(panel, `ctx.bus.on("htmx:afterSwap"`)
	require.NotEqual(t, -1, after)
	assert.Contains(t, panel[before:after], "snapshotLivePanelState(state, detail.target || null)")
	assert.Contains(
		t,
		panel[after:],
		"restoreLivePanelState(state, detail.target instanceof Element ? detail.target : null, swappedRoot(event))",
	)
}
