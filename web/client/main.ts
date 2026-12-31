// Browser entry point. Bundled into web/static/app.js by esbuild.

import type { ClientContext } from "./core/context.ts";
import { createLifecycleBus } from "./core/htmx.ts";
import { showToast } from "./core/toast.ts";
import { initBankroll, syncTrayBankroll } from "./features/bankroll.ts";
import { initBoost } from "./features/boost.ts";
import { initRecordCharts } from "./features/charts/record.ts";
import { initResearch } from "./features/charts/research.ts";
import { initSlipCharts } from "./features/charts/slip.ts";
import { copyText, initClipboard, sayCopied } from "./features/clipboard.ts";
import { initDock } from "./features/dock.ts";
import { initFeedback } from "./features/feedback.ts";
import { initForms } from "./features/forms.ts";
import { loadHtml2Canvas } from "./features/html2canvas.ts";
import { initImages } from "./features/images.ts";
import { initLiveFlash } from "./features/live-flash.ts";
import { initLivePanel } from "./features/live-panel.ts";
import { initLiveStream } from "./features/live-stream.ts";
import { initOptimisticPicks } from "./features/optimistic-picks.ts";
import { initPlayPopovers } from "./features/play-popovers.ts";
import { initPushFeature } from "./features/push.ts";
import { initRecord } from "./features/record.ts";
import { initSandboxPhone } from "./features/sandbox-phone.ts";
import { initScrollState } from "./features/scroll-state.ts";
import { closeUniversalSearch, initSearch, modalTriggerOutsideSearch } from "./features/search.ts";
import { initServiceWorker } from "./features/service-worker.ts";
import { initShare } from "./features/share.ts";
import { initSheets } from "./features/sheets.ts";
import { initSlipCreate } from "./features/slip-create.ts";
import { initStakePreview } from "./features/stake-preview.ts";
import { initStrips } from "./features/strips.ts";
import { initTerms } from "./features/terms.ts";
import { initTheme } from "./features/theme.ts";
import { initTime } from "./features/time.ts";
import { initTrail } from "./features/trail.ts";
import { initLegacy } from "./legacy.ts";
import type { LegacyHooks } from "./legacy.ts";

const ctx: ClientContext = { bus: createLifecycleBus() };
let legacyHooks: LegacyHooks | null = null;

initTime(ctx);
initSheets(ctx, {
  resolveSheetTrigger: modalTriggerOutsideSearch,
  closeUniversalSearch,
});
initServiceWorker();
initPushFeature(ctx, {
  flushEngagement() {
    legacyHooks?.flushEngagement();
  },
});
initImages(ctx);
initTheme(ctx);
initClipboard(ctx);
initShare(ctx, { copyText, sayCopied, loadHtml2Canvas });
initForms(ctx);
initSandboxPhone(ctx);
initSlipCreate(ctx);
initBankroll(ctx);
initBoost(ctx);
legacyHooks = initLegacy();
initScrollState(ctx);
initStakePreview(ctx, syncTrayBankroll);
initOptimisticPicks(ctx);
initRecord(ctx);
initFeedback(ctx);
initDock(ctx);
initLivePanel(ctx);
initLiveFlash(ctx);
initLiveStream(ctx);
initStrips(ctx);
initTerms(ctx);
initPlayPopovers(ctx);
initSearch(ctx, showToast);
initTrail(ctx);
initSlipCharts(ctx);
initRecordCharts(ctx);
initResearch(ctx);
