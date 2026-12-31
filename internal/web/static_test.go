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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `querySelectorAll("[data-keep-scroll]")`)
	assert.Contains(t, script, "window.scrollY")
	assert.Contains(t, script, "window.scrollTo")
	assert.Contains(t, script, `"pick-detail"`)
	assert.Contains(t, script, "htmx:beforeSwap", "the handler saves the slate's place")
	assert.Contains(t, script, "htmx:afterSwap", "the handler restores it after the swap")
}

func TestAppJSOpensAndClosesThePickDock(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `"pick-tray-body"`, "the sheet opens once its tray lands")
	assert.Contains(t, script, `"pick-tray-sheet"`, "the sheet shell is wired up")
	assert.Contains(t, script, "data-close-dock", "the sheet has a close control")
}

func TestAppJSPreviewStakeSyncsTheDockAndSheet(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`const payoutStakeBtn = target.closest("[data-payout-stake]");`,
		`const container = payoutStakeBtn.closest("[data-payout]");`,
		"savePreviewStake(stake);",
		"applyPreviewStake(container, stake);",
		"function applyPreviewStake(container, stake)",
		`document.querySelectorAll("[data-payout]")`,
		`container.getAttribute("data-decimal-odds")`,
		`container.querySelector("[data-payout-label]")`,
		`container.querySelector("[data-payout-profit]")`,
		"function restoreTrayPayoutStake(root)",
		`scope.querySelectorAll("[data-payout]")`,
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

	assert.Equal(t, 1, strings.Count(script, "function formatPreviewDollars(amount)"),
		"the bar and the sheet share one dollar formatter")
}

func TestAppJSReservesThePickDockHeight(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `navigator.serviceWorker.register("/sw.js")`)
	assert.Contains(t, script, `"serviceWorker" in navigator`, "browsers without a worker skip registration")
}

func TestAppJSHonorsTheLiveStateFrame(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`addEventListener("live-state"`,
		"JSON.parse",
		"liveServerLive",
		"|| liveServerLive)",
		"data-live-label",
		`querySelectorAll("[data-live-status]")`,
		`querySelectorAll("[data-live-resume]")`,
		`"Reconnecting…"`,
		`"paused"`,
	} {
		assert.Contains(t, script, want)
	}

	assert.Contains(t, script, "clearLiveIdleTimer()", "a live window cancels the idle timer")
}

func TestAppJSReappliesLiveStatusAfterSwaps(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	start := strings.Index(script, `document.addEventListener("htmx:afterSwap"`)
	require.NotEqual(t, -1, start, "the swap handler exists")
	rest := script[start:]
	end := strings.Index(rest, `document.addEventListener("htmx:oobAfterSwap"`)
	require.NotEqual(t, -1, end, "the out-of-band handler closes the swap handler")

	assert.Contains(t, rest[:end], "renderLiveStatus()", "a swapped partial gets the live state back")
}

func TestAppJSSwapsSlipShellWhenLiveModeFlips(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `section[data-live-mode]`)
	assert.Contains(t, script, `getAttribute("data-live-mode")`)
	assert.Contains(t, script, `target: "#slip-shell"`)
	assert.Contains(t, script, `select: "#slip-shell"`)
	assert.Contains(t, script, `swap: "outerHTML"`)
	assert.NotContains(t, script, `window.location.reload()`, "a live-mode flip swaps the shell in place")
}

func TestAppJSWakesTheStreamAtKickoff(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `data-next-kickoff`)
	assert.Contains(t, script, `kickoffWakeWindowMs = 6 * 60 * 60 * 1000`)
	assert.Contains(t, script, "kickoffWakeDelayMs")
	assert.Contains(t, script, "closeLive();")
	assert.Contains(t, script, "resetLiveIdleTimer();")
	assert.Contains(t, script, "scheduleKickoffWake()", "the page arms the wake-up on load")
}

func TestAppJSFlashesChangedLiveValues(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	before := strings.Index(script, `document.addEventListener("htmx:beforeSwap"`)
	require.NotEqual(t, -1, before, "the swap handler snapshots old values")
	assert.Contains(t, script[before:], "rememberLiveValues(")

	after := strings.Index(script, `document.addEventListener("htmx:afterSwap"`)
	require.NotEqual(t, -1, after, "the swap handler flashes new values")
	assert.Contains(t, script[after:], "flashLiveChanges(")
}

func TestAppJSSharesSlipCardAndLink(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

func TestAppJSControlsTimelinePlayPopovers(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`"[data-play-marker-wrap]"`,
		`"[data-play-marker]"`,
		`"[data-play-popover]"`,
		`"data-play-open"`,
		`"aria-expanded"`,
		`"pointerover"`,
		`"pointerout"`,
		`"focusin"`,
		`"focusout"`,
		`"pointerdown"`,
		`"Escape"`,
		`"htmx:beforeSwap"`,
		"openPlayPopover",
		"closePlayPopover",
		"clampPlayPopover",
		"getBoundingClientRect",
	} {
		assert.Contains(t, script, want)
	}
}

func TestStaticCSSStacksOpenPlayPopovers(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	style := string(source)

	assert.Contains(t, style, `[data-play-marker-wrap][data-play-open=true]{z-index:30}`)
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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	jsRaw, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(jsRaw)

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	assert.Contains(t, script, `root.matches("time[datetime]")`)
	assert.Contains(t, script, "function swappedRoot(event)")
	assert.Contains(t, script, "formatTimes(swapRoot)")
	assert.Contains(t, script, "formatTimes(swappedRoot(event))")
}

func TestAppJSSyncsOverflowingStrips(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		"function syncStripOverflow(root)",
		`strip.setAttribute("data-strip-scrollable", "")`,
		`strip.removeAttribute("data-strip-scrollable")`,
		"syncStripOverflow(document);",
		"syncStripOverflow(swapRoot);",
		`document.addEventListener("htmx:afterSettle", () => {`,
	} {
		assert.Contains(t, script, want)
	}

	assert.Regexp(
		t,
		`(?s)document\.addEventListener\("DOMContentLoaded", \(\) => \{.*?syncStripOverflow\(document\);`,
		script,
		"strip overflow syncing should run on load",
	)
	assert.Regexp(
		t,
		`(?s)document\.addEventListener\("htmx:afterSwap", \(event\) => \{.*?syncStripOverflow\(swapRoot\);`,
		script,
		"strip overflow syncing should run after swaps",
	)
	assert.Regexp(
		t,
		`(?s)document\.addEventListener\("htmx:oobAfterSwap", \(event\) => \{.*?syncStripOverflow\(document\);`,
		script,
		"strip overflow syncing should run after out-of-band swaps",
	)
	assert.Regexp(
		t,
		`(?s)document\.addEventListener\(\s*"toggle",\s*\(event\) => \{\s*if \(event\.target instanceof HTMLDetailsElement\) \{\s*syncStripOverflow\(event\.target\);`,
		script,
		"disclosure toggles should re-measure strips in capture phase",
	)
}

func TestAppJSSharesModalSheetFocusLifecycle(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		"function openModalSheet(dialog, trigger)",
		"function closeModalSheet(dialog)",
		"function modalFocusTarget(dialog)",
		"function restoreModalFocus(dialog)",
		"function wireModalSheetClose(dialog)",
		"function modalTriggerFallbackSelector(trigger)",
		`trigger.getAttribute("data-modal-return")`,
		`dialog.querySelector("[data-modal-focus]")`,
		`dialog.querySelector("[autofocus]")`,
		`'input:not([type="hidden"]):not([disabled]), select:not([disabled]), textarea:not([disabled])'`,
		`heading.setAttribute("tabindex", "-1")`,
		`field.classList.contains("sr-only")`,
		`field.closest(".hidden, [hidden]")`,
		`focus({ preventScroll: true })`,
		`dialog.addEventListener("close", () => restoreModalFocus(dialog))`,
		"function clearSheetBodyAfterClose(dialog, clearBody)",
		"clearSheetBodyAfterClose(legSheet, clearLegSheet)",
		"modalFallbackSelectors",
		"document.querySelector(fallbackSelector)",
		"modalRequestTriggers",
		"modalRequestTrigger(event)",
		"openLegSheet(sheetTrigger)",
		"openSwapSheet(sheetTrigger)",
		"openDockSheet(sheetTrigger)",
		"openBetAddDialog(sheetTrigger)",
		"openWagerDialog(sheetTrigger)",
		"openModalSheet(legSheet, trigger)",
		"closeModalSheet(legSheet)",
		"openModalSheet(swapSheet, trigger)",
		"closeModalSheet(swapSheet)",
		"openModalSheet(dockSheet, trigger)",
		"closeModalSheet(dockSheet)",
		"openModalSheet(betAddDialog, trigger)",
		"closeModalSheet(betAddDialog)",
		"openModalSheet(wagerDialog, trigger)",
		"closeModalSheet(wagerDialog)",
		"openModalSheet(sandboxDrawerDialog, trigger || sandboxDrawerTrigger)",
		"closeModalSheet(sandboxDrawerDialog)",
	} {
		assert.Contains(t, script, want)
	}

	assert.Equal(t, 1, strings.Count(script, ".showModal()"),
		"openModalSheet is the one place that opens modal sheets")
}

func TestAppJSWiresUniversalSearchDialog(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`document.getElementById("universal-search-dialog")`,
		`document.getElementById("universal-search-trigger")`,
		`document.getElementById("universal-search-q")`,
		`document.getElementById("universal-search-results")`,
		`document.getElementById("pick-state")`,
		"function universalSearchURLWithLiveBoost(rawURL)",
		`universalSearchBoostParams = ["bb", "bp", "bt", "bl", "bo", "blo", "bg"]`,
		`universalSearchInput.addEventListener("htmx:configRequest"`,
		`event.detail.path = liveURL`,
		`universalSearchResults.setAttribute("data-search-results-url", liveURL)`,
		`fromURL.searchParams.append(param, liveBoost[param])`,
		`parsed.searchParams.set("from", fromURL.pathname + fromURL.search)`,
		"function openUniversalSearch(trigger)",
		"function closeUniversalSearch()",
		"openModalSheet(universalSearchDialog, trigger || universalSearchTrigger)",
		"closeModalSheet(universalSearchDialog)",
		`htmx.trigger(document.body, "search-open")`,
		`universalSearchInput.value = ""`,
		`[data-close-search-dialog]`,
		`[data-close-search-on-add]`,
		`[data-search-option]`,
		"function anyOtherDialogOpen(dialog)",
		"function isEditableShortcutTarget(target)",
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
		"function modalTriggerOutsideSearch(trigger)",
		"const sheetTrigger = modalTriggerOutsideSearch(modalRequestTrigger(event))",
		"closeUniversalSearch();\n    openBetAddDialog",
		"closeUniversalSearch();\n    openSwapSheet",
	} {
		assert.Contains(t, script, want)
	}

	assert.NotContains(t, script, "universalSearchDialog.showModal",
		"header search opens through the shared modal sheet guard")
	searchStart := strings.Index(script, "// Header search.")
	searchEnd := strings.Index(script, "const wagerDialog = document.getElementById")
	require.NotEqual(t, -1, searchStart)
	require.NotEqual(t, -1, searchEnd)
	require.Greater(t, searchEnd, searchStart)
	assert.NotContains(t, script[searchStart:searchEnd], "aria-activedescendant",
		"header search moves DOM focus to the active option instead of a dangling active descendant")
	assert.Equal(t, 1, strings.Count(script, ".showModal()"),
		"openModalSheet stays the one place that opens modal sheets")
}

func TestAppJSClampsTermTipsInsideTheViewport(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		"termTipViewportMargin = 8",
		`details.querySelector("[data-term-tip-body]")`,
		"function showTermTipBody(details)",
		"function hideTermTipBody(details)",
		"body.showPopover()",
		"body.hidePopover()",
		"function positionTermTipBody(details)",
		"function resetTermTipBody(details)",
		"function clampOpenTermTips()",
		`document.querySelectorAll("details[data-term-tip][open]")`,
		`event.target.matches("details[data-term-tip]")`,
		"anchor.getBoundingClientRect()",
		"termTipAnchors.get(details)",
		"window.innerWidth",
		"body.style.left = `${Math.round(left)}px`",
		"body.style.top = `${Math.round(top)}px`",
		"positionTermTipBody(event.target);",
		"resetTermTipBody(event.target);",
		"clampOpenTermTips();",
	} {
		assert.Contains(t, script, want)
	}

	clampStart := strings.Index(script, "function positionTermTipBody(details)")
	require.NotEqual(t, -1, clampStart)
	clampEnd := strings.Index(script[clampStart:], "function resetTermTipBody(details)")
	require.NotEqual(t, -1, clampEnd)
	assert.Contains(t, script[clampStart:clampStart+clampEnd], "window.innerHeight",
		"positioning clamps vertically inside the viewport")

	reduced := strings.Index(script, `event.target.matches("details[data-term-tip]")`)
	require.NotEqual(t, -1, reduced)
	overflow := strings.Index(script, "syncStripOverflow(event.target);")
	require.NotEqual(t, -1, overflow)
	assert.Less(t, overflow, reduced, "strip measurement runs before term-tip clamping")
}

func TestAppJSDrillsInAndDismissesTermTips(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`termRegistryURL = "/docs/terms.json"`,
		"let termRegistryPromise = null",
		"function loadTermRegistry()",
		"if (!termRegistryPromise)",
		"fetch(termRegistryURL, { credentials: \"same-origin\" })",
		"return response.json();",
		"const termTipStacks = new WeakMap()",
		"function snapshotTermTip(details)",
		`function termTipStateFromEntry(slug, entry, contextKey = "")`,
		"function ensureTermTipCard(details)",
		"function renderTermTipState(details, state, stack)",
		"function applyTermTipVisitedGuard(details, stack)",
		"function resetTermTipCard(details)",
		"function closeTermTip(details)",
		"function backTermTip(details)",
		"async function drillTermTip(details, link)",
		"async function openStandaloneTermTip(link)",
		"function createStandaloneTermTip(slug, entry, anchor)",
		"function termHrefWithFrom(href)",
		"function rewriteTermHrefs(root)",
		"openStandaloneTermTip(drill)",
		`target.closest("[data-term-drill]")`,
		`target.closest("[data-term-tip-close]")`,
		`target.closest("[data-term-tip-back]")`,
		"event.preventDefault();",
		"drillTermTip(details, drill)",
		"backTermTip(details)",
		"positionTermTipBody(details);",
		"termTipStacks.delete(details);",
		"function closeOffscreenTermTips()",
		"closeOffscreenTermTips();",
		"rect.bottom < 0 || rect.top > window.innerHeight",
	} {
		assert.Contains(t, script, want)
	}

	assert.Contains(t, script, "const visited = new Set(stack.map((item) => item.slug))")
	assert.Contains(t, script, `if (!visited.has(slug))`)
	assert.Contains(t, script, "link.replaceWith(span)")
	assert.Contains(t, script, "back.hidden = !parent")
	assert.Contains(t, script, "Back to ${parent.title}")
	assert.Contains(t, script, "applyTermTipVisitedGuard(details, currentStack)")
	assert.Contains(t, script, "renderTermTipState(details, state, currentStack)")
	assert.Contains(t, script, "clampOpenTermTips();")
	assert.Contains(t, script, `data-term-tip-body popover="manual"`,
		"inline and floating explainer bodies opt into the top layer")
	assert.Contains(t, script, "showTermTipBody(details);",
		"standalone explainers open in the top layer before clamping")
	assert.Contains(t, script, "hideTermTipBody(details);",
		"closing an explainer removes it from the top layer")

	assert.Contains(t, script, `document.addEventListener("click", (event) => {`)
	assert.Contains(t, script, "closeTermTip(tip)")
	assert.Contains(t, script, "resetTermTipCard(event.target)")
	assert.Contains(t, script, "resetTermTipCard(details)")
	assert.Contains(t, script, "if (!tip.contains(target))",
		"tap-outside closes run in an independent document click listener")
	assert.Contains(t, script, "const hadFocus = details.contains(document.activeElement)")
	assert.Contains(t, script, "summary.focus({ preventScroll: true })")

	back := strings.Index(script, "function backTermTip(details)")
	require.NotEqual(t, -1, back)
	drill := strings.Index(script, "async function drillTermTip(details, link)")
	require.NotEqual(t, -1, drill)
	assert.Contains(t, script[back:drill], "focusWasInCard",
		"Back restores focus when hiding the back button")
	assert.Contains(t, script[back:drill], `title.setAttribute("tabindex", "-1")`,
		"Back moves lost focus to the title")
	assert.Contains(t, script[drill:], "loadTermRegistry()",
		"drilling in lazily fetches the registry")
	assert.Contains(t, script[drill:], "window.location.assign(href)",
		"a failed fetch falls back to the glossary link")
	assert.Contains(t, script[drill:], "applyTermTipVisitedGuard(details, currentStack)",
		"the swap blocks cycles through visited terms")
	assert.Contains(t, script[drill:], "positionTermTipBody(details);",
		"the swapped card is re-clamped")
	assert.Contains(t, script[drill:], "backButton.focus()",
		"a drill swap moved the focused trigger to the back control")
	assert.Contains(t, script[drill:], "termHrefWithFrom(",
		"drill fallbacks keep the current screen as the return path")
	assert.Contains(t, script[drill:], "registry[slug]",
		"standalone drill cards read entries from the shared term registry")
	assert.Contains(t, script[drill:], `details.setAttribute("data-term-tip-floating", "")`,
		"standalone drill links open a floating explainer card anchored to the link")
	assert.Contains(t, script[drill:], "`<summary hidden></summary>",
		"floating cards suppress the browser's implied disclosure marker")
	assert.Contains(t, script[drill:], "termTipAnchors.set(details, anchor);",
		"floating cards position against their source link")
	toggle := strings.Index(script, `"toggle",`)
	require.NotEqual(t, -1, toggle)
	toggleHandler := script[toggle:]
	toggleEnd := strings.Index(toggleHandler, `document.addEventListener("click"`)
	require.NotEqual(t, -1, toggleEnd)
	toggleHandler = toggleHandler[:toggleEnd]
	assert.Contains(t, toggleHandler, `event.target.matches("[data-term-tip-floating]")`,
		"closing a floating card through toggle removes it from the DOM")
	assert.Contains(t, toggleHandler, "event.target.remove();",
		"a closed floating card cannot linger as an orphan")
}

func TestAppJSStandaloneTermTipUsesContextAndExtraLink(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	start := strings.Index(script, "// Inline term explainers")
	require.NotEqual(t, -1, start, "the inline term explainer block exists")
	end := strings.Index(script[start:], "// Edge-fade cues")
	require.NotEqual(t, -1, end, "the term explainer block closes before strip overflow")
	termTips := script[start : start+end]

	for _, want := range []string{
		`data-term-drill-context`,
		`data-term-drill-link`,
		`data-term-drill-href`,
		`entry.contexts[contextKey]`,
		`link.setAttribute("data-term-tip-link", "");`,
		`link.setAttribute("href", item.href);`,
		"rewriteTermHrefs(body);",
		`url.pathname !== "/docs"`,
		"context.innerHTML = state.contextHtml;",
		`document.addEventListener("htmx:beforeSwap", () => {`,
		`details[data-term-tip][data-term-tip-floating]`,
		"closeTermTip(tip);",
	} {
		assert.Contains(t, termTips, want)
	}

	openStart := strings.Index(termTips, "async function openStandaloneTermTip(link)")
	require.NotEqual(t, -1, openStart)
	closeStart := strings.Index(termTips[openStart:], "function positionTermTipBody(details)")
	require.NotEqual(t, -1, closeStart)
	openBody := termTips[openStart : openStart+closeStart]

	for _, want := range []string{
		`const contextKey = link.getAttribute("data-term-drill-context") || "";`,
		`const extraLabel = link.getAttribute("data-term-drill-link") || "";`,
		`const extraHref = link.getAttribute("data-term-drill-href") || "";`,
		"termTipStateFromEntry(slug, entry, contextKey)",
		`root.links = [{ label: extraLabel, href: extraHref }];`,
		"renderTermTipState(details, root, stack)",
	} {
		assert.Contains(t, openBody, want)
	}

	stateStart := strings.Index(termTips, `function termTipStateFromEntry(slug, entry, contextKey = "")`)
	require.NotEqual(t, -1, stateStart)
	renderStart := strings.Index(termTips[stateStart:], "function renderTermTipState(details, state, stack)")
	require.NotEqual(t, -1, renderStart)
	assert.Contains(t, termTips[stateStart:stateStart+renderStart], "termTipContextHtml(entry, contextKey)")
}

func TestAppJSGuardsStandaloneTermTipsInsideActingControls(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	handlerStart := strings.Index(script, `document.addEventListener("click", (event) => {`)
	require.NotEqual(t, -1, handlerStart, "the term explainer click handler exists")
	handler := script[handlerStart:]

	standaloneStart := strings.Index(handler, "if (!details) {")
	require.NotEqual(t, -1, standaloneStart, "the standalone trigger branch exists")
	standalone := handler[standaloneStart:]

	closeStart := strings.Index(standalone, `if (target.closest("[data-term-tip-close]"))`)
	require.NotEqual(t, -1, closeStart, "the close control branch closes the standalone branch")
	standalone = standalone[:closeStart]

	guardedCall := `drill.parentElement.closest(`
	require.Contains(t, standalone, guardedCall)
	require.Contains(t, standalone,
		`"button, a[href], summary, label, input, select, textarea, details[data-term-tip]"`,
		"the guard covers buttons, links, summaries, labels, form controls, and disclosures")

	guard := strings.Index(standalone, guardedCall)
	open := strings.Index(standalone, "openStandaloneTermTip(drill)")
	require.NotEqual(t, -1, open, "the standalone branch opens a card")
	assert.Less(t, guard, open, "an acting ancestor is checked before the card-opening path")

	guardedBlock := standalone[guard:open]
	prevent := strings.Index(guardedBlock, "event.preventDefault();")
	returned := strings.Index(guardedBlock, "return;")
	require.NotEqual(t, -1, prevent, "the guarded branch prevents the trigger's own navigation")
	require.NotEqual(t, -1, returned, "the guarded branch returns before opening a card")
	assert.Less(t, prevent, returned,
		"the guarded branch prevents navigation before returning the tap to its control")

	cssRaw, err := fs.ReadFile(assets.Static, "static/app.css")
	require.NoError(t, err)
	assert.Contains(t, string(cssRaw), "[data-chance-explain]")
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
		`aria-label="Signal filters" data-signal-filters`,
		`aria-label="Compare leg hit chance"`,
		`class="ui-disclosure-body mt-1.5 w-full rounded-lg border border-line bg-surface-2 px-3 py-2 text-xs" data-parlay-receipt`,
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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`function showToast(message, tone = "error")`,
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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`confirmPulseClass = "ui-confirm-pulse"`,
		"function triggerConfirmPulse(element)",
		`[data-confirm-pulse]`,
		`getAttribute("data-dock-picked")`,
		"function syncPickDockPulse(root)",
		"function handleConfirmPulseSwap(event)",
		`tapPendingClass = "ui-tap-pending"`,
		`element.setAttribute("aria-busy", "true")`,
		`element.removeAttribute("aria-busy")`,
		"function tapPendingTargets(detail)",
		"function clearTapPending(entry)",
		`if (!isUserTapOrWrite(detail))`,
		"const triggerType = String((triggeringEvent && triggeringEvent.type) || \"\").toLowerCase()",
		`triggerType === "input"`,
		`triggerType === "search"`,
		"event.preventDefault();",
		"pendingTapRequests",
	} {
		assert.Contains(t, script, want)
	}

	guard := strings.Index(script, "function tapPendingTargets(detail)")
	require.NotEqual(t, -1, guard)
	before := strings.Index(script[guard:], `if (!isUserTapOrWrite(detail))`)
	require.NotEqual(t, -1, before, "pending feedback is gated to user-initiated requests")
	apply := strings.Index(script[guard:], `element.classList.add(tapPendingClass)`)
	require.NotEqual(t, -1, apply)
	assert.Less(t, before, apply, "background requests skip the pending state")

	afterSwap := strings.Index(script, `document.addEventListener("htmx:afterSwap", (event) => {`)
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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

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
		"const clientTimingRequests = new WeakMap()",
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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)
	section := clientTimingSection(t)

	for _, want := range []string{
		"const userRequestTriggers = new Set([",
		"function isUserGetRequest(detail)",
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

func TestAppJSHandlesFailedTapsAndToastsInSheets(t *testing.T) {
	t.Parallel()

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		"function isUserTapOrWrite(detail)",
		`verb !== "get" && verb !== "head"`,
		"let pageClosing = false;",
		`window.addEventListener("pagehide", () => {`,
		`window.addEventListener("pageshow", () => {`,
		`source.closest("[data-own-error]")`,
		`document.body.addEventListener("htmx:responseError"`,
		`document.body.addEventListener("htmx:sendError"`,
		`document.body.addEventListener("htmx:timeout"`,
		"function failedTapMessage(kind)",
		`"That didn't go through. Try again."`,
		`"No connection. Check your signal and try again."`,
		`"That took too long. Check your picks before trying again."`,
		`document.querySelectorAll("dialog[open]")`,
		`toast.setAttribute("role", success ? "status" : "alert")`,
		"border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink",
	} {
		assert.Contains(t, script, want)
	}

	assert.NotContains(t, script, "border-rose-700 bg-rose-950",
		"toast uses theme danger colors")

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		"function loadOnceTarget(event)",
		`hasAttribute("data-load-once")`,
		`target.dataset.loaded === "1"`,
		"event.preventDefault();",
		`target.dataset.loaded = "1";`,
		"function resetFailedDisclosure(event)",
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

	jsRaw, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	checkFile("web/static/app.js", string(jsRaw))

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

	source, err := fs.ReadFile(assets.Static, "static/app.js")
	require.NoError(t, err)
	script := string(source)

	for _, want := range []string{
		`liveFilterAliveStorageKey = "pc_live_filter_alive"`,
		"liveSlipOpenOverrides = new Map()",
		"sessionStorage.getItem(liveFilterAliveStorageKey)",
		"sessionStorage.setItem(liveFilterAliveStorageKey",
		"function snapshotLivePanelState(target)",
		"function applyLiveFilterAlive(panel)",
		"function restoreLivePanelState(target, swapRoot)",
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

	before := strings.Index(script, `document.addEventListener("htmx:beforeSwap"`)
	require.NotEqual(t, -1, before)
	after := strings.Index(script, `document.addEventListener("htmx:afterSwap"`)
	require.NotEqual(t, -1, after)
	assert.Contains(t, script[before:after], "snapshotLivePanelState(target)")

	oob := strings.Index(script[after:], `document.addEventListener("htmx:oobAfterSwap"`)
	require.NotEqual(t, -1, oob)
	assert.Contains(t, script[after:after+oob], "restoreLivePanelState(target, swapRoot)")
}
