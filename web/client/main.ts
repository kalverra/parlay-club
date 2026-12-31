// Browser entry point. Bundled into web/static/app.js by esbuild.

import type { ClientContext } from "./core/context.ts";
import { createLifecycleBus } from "./core/htmx.ts";
import { initPlayPopovers } from "./features/play-popovers.ts";
import { initSheets } from "./features/sheets.ts";
import { initStrips } from "./features/strips.ts";
import { initTerms } from "./features/terms.ts";
import { initLegacy } from "./legacy.ts";

const ctx: ClientContext = { bus: createLifecycleBus() };

initSheets(ctx);
initLegacy();
initStrips(ctx);
initTerms(ctx);
initPlayPopovers(ctx);
