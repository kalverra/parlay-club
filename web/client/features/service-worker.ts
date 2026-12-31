// The service worker carries install support and push notifications. It has no
// fetch handler, so page loads still come straight from the server. A browser
// without workers, or one that refuses registration, leaves the app working.

export function initServiceWorker(win: Window = window): void {
  if ("serviceWorker" in navigator) {
    win.addEventListener("load", () => {
      navigator.serviceWorker.register("/sw.js").catch(() => {});
    });
  }
}
