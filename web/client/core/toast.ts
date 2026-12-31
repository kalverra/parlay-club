// The shared bottom toast. Refusals that do not happen inside a form with an
// error slot show this message, preferring the topmost open sheet as the
// container so the toast is never hidden behind a modal dialog.

let toastTimer: ReturnType<typeof setTimeout> | null = null;

export function toastToneClasses(tone: string): string {
  const success = tone === "success";
  return success
    ? "border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink"
    : "border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink";
}

export function showToast(message: string, tone = "error"): void {
  const existing = document.getElementById("app-toast");
  if (existing) {
    existing.remove();
  }

  const openDialogs = document.querySelectorAll("dialog[open]");
  const container = openDialogs.length > 0 ? openDialogs[openDialogs.length - 1] : document.body;
  const success = tone === "success";

  const toast = document.createElement("p");
  toast.id = "app-toast";
  toast.setAttribute("role", success ? "status" : "alert");
  const toneClasses = success
    ? "border-positive bg-positive-soft px-3 py-2 text-sm text-positive-ink"
    : "border-danger bg-danger-soft px-3 py-2 text-sm text-danger-ink";
  toast.className = `fixed inset-x-3 bottom-20 z-40 mx-auto max-w-sm rounded-lg border ${toneClasses} shadow-xl`;
  toast.textContent = message;
  container.append(toast);

  if (toastTimer !== null) clearTimeout(toastTimer);
  toastTimer = setTimeout(() => toast.remove(), 4000);
}
