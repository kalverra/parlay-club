// Lazily loads the vendored html2canvas-pro script named on <body>, so share
// cards render without paying for the script on every page.

import type { Html2Canvas } from "../core/globals.ts";

export interface Html2CanvasLoaderState {
  promise: Promise<Html2Canvas | null> | null;
}

export function createHtml2CanvasLoaderState(): Html2CanvasLoaderState {
  return { promise: null };
}

const html2canvasState = createHtml2CanvasLoaderState();

export function loadHtml2Canvas(state: Html2CanvasLoaderState = html2canvasState): Promise<Html2Canvas | null> {
  if (typeof window.html2canvas === "function") {
    return Promise.resolve(window.html2canvas);
  }
  if (state.promise) {
    return state.promise;
  }

  const src = document.body?.getAttribute("data-html2canvas-src");
  if (!src) {
    return Promise.resolve(null);
  }

  state.promise = new Promise((resolve) => {
    const script = document.createElement("script");
    script.src = src;
    script.async = true;
    script.onload = () => resolve(typeof window.html2canvas === "function" ? window.html2canvas : null);
    script.onerror = () => {
      state.promise = null;
      resolve(null);
    };
    document.head.append(script);
  });
  return state.promise;
}

export function hideClosedDetailsInClone(clonedDoc: Document): void {
  for (const child of clonedDoc.querySelectorAll<HTMLElement>("details:not([open]) > :not(summary)")) {
    child.style.display = "none";
  }
}
