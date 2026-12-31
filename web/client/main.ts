// Browser entry point. Bundled into web/static/app.js by esbuild.

import type { ClientContext } from "./core/context.ts";
import { createLifecycleBus } from "./core/htmx.ts";
import { initRecordCharts } from "./features/charts/record.ts";
import { initResearch } from "./features/charts/research.ts";
import { initSlipCharts } from "./features/charts/slip.ts";
import { initDock } from "./features/dock.ts";
import { initFeedback } from "./features/feedback.ts";
import { initLiveFlash } from "./features/live-flash.ts";
import { initLivePanel } from "./features/live-panel.ts";
import { initLiveStream } from "./features/live-stream.ts";
import { initOptimisticPicks } from "./features/optimistic-picks.ts";
import { initPlayPopovers } from "./features/play-popovers.ts";
import { initRecord } from "./features/record.ts";
import { initScrollState } from "./features/scroll-state.ts";
import { initSearch } from "./features/search.ts";
import { initSheets } from "./features/sheets.ts";
import { initStakePreview } from "./features/stake-preview.ts";
import { initStrips } from "./features/strips.ts";
import { initTerms } from "./features/terms.ts";
import { initTrail } from "./features/trail.ts";
import { initLegacy } from "./legacy.ts";

const ctx: ClientContext = { bus: createLifecycleBus() };

initSheets(ctx);
const legacy = initLegacy();
initScrollState(ctx);
initStakePreview(ctx, (container, stake) => legacy.syncTrayBankroll(container, stake));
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
initSearch(ctx, (message, tone) => legacy.showToast(message, tone));
initTrail(ctx);
initSlipCharts(ctx);
initRecordCharts(ctx);
initResearch(ctx);
