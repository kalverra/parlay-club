// Ambient browser shims for globals the page receives from script tags and
// Safari-specific APIs. Runtime code still guards these values before use.

import type { HtmxStatic } from "./htmx.ts";

export interface Html2CanvasOptions {
  useCORS?: boolean;
  logging?: boolean;
  scale?: number;
  backgroundColor?: string | null;
  onclone?: (clonedDocument: Document) => void;
  [key: string]: unknown;
}

export type Html2Canvas = (element: Element, options?: Html2CanvasOptions) => Promise<HTMLCanvasElement>;

declare global {
  var htmx: HtmxStatic | undefined;

  interface Window {
    htmx?: HtmxStatic;
    html2canvas?: Html2Canvas;
  }

  interface Navigator {
    readonly standalone?: boolean;
  }
}
