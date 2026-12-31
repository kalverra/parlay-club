// Confirmation pulse: a short class toggled on a mutated element so the page
// acknowledges a tap well inside the Doherty threshold. Shared by interaction
// feedback and the pick dock pulse.

const confirmPulseClass = "ui-confirm-pulse";
const confirmPulseClearMs = 600;
const confirmPulseTimers = new WeakMap<Element, ReturnType<typeof setTimeout>>();

export function triggerConfirmPulse(element: Element): void {
  if (!(element instanceof HTMLElement) || !element.isConnected) {
    return;
  }
  const previousTimer = confirmPulseTimers.get(element);
  if (previousTimer) {
    clearTimeout(previousTimer);
  }
  element.classList.remove(confirmPulseClass);
  // Reflow between removal and re-adding restarts the animation for repeat
  // confirmations on the same element.
  void element.offsetWidth;
  element.classList.add(confirmPulseClass);

  let timer: ReturnType<typeof setTimeout> | null = null;
  const clear = () => {
    element.classList.remove(confirmPulseClass);
    if (timer !== null) clearTimeout(timer);
    confirmPulseTimers.delete(element);
  };
  timer = setTimeout(clear, confirmPulseClearMs);
  confirmPulseTimers.set(element, timer);
  element.addEventListener("animationend", clear, { once: true });
  element.addEventListener("animationcancel", clear, { once: true });
}

export function confirmPulseElements(root: Element | Document): HTMLElement[] {
  const elements: HTMLElement[] = [];
  if (!(root instanceof Element) || root === document.body || root === document.documentElement) {
    return elements;
  }
  if (root.matches("[data-confirm-pulse]")) {
    elements.push(root as HTMLElement);
  }
  if (root.querySelectorAll) {
    for (const element of root.querySelectorAll<HTMLElement>("[data-confirm-pulse]")) {
      if (!elements.includes(element)) {
        elements.push(element);
      }
    }
  }
  return elements;
}
