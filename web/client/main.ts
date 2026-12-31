// Browser entry point. Bundled into web/static/app.js by esbuild.

import type { ClientContext } from "./core/context.ts";
import { createLifecycleBus } from "./core/htmx.ts";
import { initSheets } from "./features/sheets.ts";
import { initLegacy } from "./legacy.ts";

const ctx: ClientContext = { bus: createLifecycleBus() };

initSheets(ctx);
initLegacy();
