// Shared services passed to every feature module's init.

import type { HtmxLifecycleBus } from "./htmx.ts";

export interface ClientContext {
  bus: HtmxLifecycleBus;
}
