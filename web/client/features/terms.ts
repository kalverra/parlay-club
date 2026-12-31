// Inline term explainers render as manual popovers in the top layer so
// scrolling strips, transforms, and overflow-hidden cards never clip them.
// Anchor to the summary trigger and clamp inside the viewport.

import type { ClientContext } from "../core/context.ts";
import { isRecord } from "../core/storage.ts";

export interface TermTipLink {
  label: string;
  href: string;
}

export interface TermTipState {
  slug: string;
  title: string | null;
  contextHtml: string | null;
  summaryHtml: string;
  exampleHtml: string | null;
  href: string;
  links: TermTipLink[];
}

export interface TermRegistryEntry {
  term?: string;
  summaryHtml?: string;
  exampleHtml?: string;
  href?: string;
  contexts?: Record<string, string>;
}

export type TermRegistry = Record<string, TermRegistryEntry>;

export interface TermTipClampInput {
  trigger: { left: number; top: number; bottom: number };
  popWidth: number;
  popHeight: number;
  viewportWidth: number;
  viewportHeight: number;
  margin?: number;
  gap?: number;
}

export interface TermTipPosition {
  left: number;
  top: number;
}

const termTipViewportMargin = 8;
const termTipGap = 6;
const termRegistryURL = "/docs/terms.json";

let termRegistryPromise: Promise<TermRegistry> | null = null;
const termTipStacks = new WeakMap<Element, TermTipState[]>();
const termTipAnchors = new WeakMap<Element, Element>();

function isStringRecord(value: unknown): value is Record<string, string> {
  return isRecord(value) && Object.values(value).every((entry) => typeof entry === "string");
}

function isTermRegistryEntry(value: unknown): value is TermRegistryEntry {
  if (!isRecord(value)) {
    return false;
  }
  if (value.term !== undefined && typeof value.term !== "string") {
    return false;
  }
  if (value.summaryHtml !== undefined && typeof value.summaryHtml !== "string") {
    return false;
  }
  if (value.exampleHtml !== undefined && typeof value.exampleHtml !== "string") {
    return false;
  }
  if (value.href !== undefined && typeof value.href !== "string") {
    return false;
  }
  if (value.contexts !== undefined && !isStringRecord(value.contexts)) {
    return false;
  }
  return true;
}

export function isTermRegistry(value: unknown): value is TermRegistry {
  return isRecord(value) && Object.values(value).every((entry) => isTermRegistryEntry(entry));
}

function loadTermRegistry(): Promise<TermRegistry> {
  if (!termRegistryPromise) {
    termRegistryPromise = fetch(termRegistryURL, { credentials: "same-origin" })
      .then((response) => {
        if (!response.ok) {
          throw new Error(`Could not load term explainers (${response.status}).`);
        }
        return response.json().then((data: unknown) => {
          if (!isTermRegistry(data)) {
            throw new Error("Could not load term explainers (invalid registry).");
          }
          return data;
        });
      })
      .catch((error) => {
        termRegistryPromise = null;
        throw error;
      });
  }
  return termRegistryPromise;
}

function termTipBodyFor(details: Element | null): HTMLElement | null {
  return details ? details.querySelector("[data-term-tip-body]") : null;
}

function showTermTipBody(details: Element | null): void {
  const body = termTipBodyFor(details);
  if (!body || typeof body.showPopover !== "function") {
    return;
  }
  try {
    if (!body.matches(":popover-open")) {
      body.showPopover();
    }
  } catch {
    // Older browsers fall back to the fixed-position body.
  }
}

function hideTermTipBody(details: Element | null): void {
  const body = termTipBodyFor(details);
  if (!body || typeof body.hidePopover !== "function") {
    return;
  }
  try {
    if (body.matches(":popover-open")) {
      body.hidePopover();
    }
  } catch {
    // Older browsers keep the fixed-position body until details closes it.
  }
}

function termTipGlossaryLink(body: Element | null): HTMLAnchorElement | null {
  if (!body) {
    return null;
  }
  for (const child of body.children) {
    if (
      child instanceof HTMLAnchorElement &&
      !child.hasAttribute("data-term-drill") &&
      !child.hasAttribute("data-term-tip-link")
    ) {
      return child;
    }
  }
  return null;
}

function termCurrentPath() {
  return window.location.pathname + window.location.search;
}

export function termHrefWithFrom(href: string): string {
  if (!href) {
    return href;
  }
  let url;
  try {
    url = new URL(href, window.location.origin);
  } catch {
    return href;
  }
  if (url.origin !== window.location.origin || (url.pathname !== "/docs" && !url.pathname.startsWith("/docs/"))) {
    return href;
  }
  if (!url.searchParams.has("from")) {
    const from = termCurrentPath();
    if (from) {
      url.searchParams.set("from", from);
    }
  }
  return `${url.pathname}${url.search}${url.hash}`;
}

function rewriteTermHrefs(root: Element | null): void {
  if (!root) {
    return;
  }
  for (const link of root.querySelectorAll<HTMLElement>("a[href]")) {
    const href = link.getAttribute("href") || "";
    const next = termHrefWithFrom(href);
    if (next && next !== href) {
      link.setAttribute("href", next);
    }
  }
}

function snapshotTermTip(details: Element): TermTipState | null {
  const body = termTipBodyFor(details);
  if (!body) {
    return null;
  }
  const title = body.querySelector("[data-term-tip-title]");
  const context = body.querySelector("[data-term-tip-context]");
  const summary = body.querySelector("[data-term-tip-summary]");
  const example = body.querySelector("[data-term-tip-example]");
  const glossary = termTipGlossaryLink(body);
  const links = Array.from(body.querySelectorAll("[data-term-tip-link]"))
    .map((link) => ({
      label: link.textContent || "",
      href: link.getAttribute("href") || "",
    }))
    .filter((link) => link.label && link.href);
  return {
    slug: details.getAttribute("data-term-tip") || "",
    title: title ? title.textContent : "",
    contextHtml: context ? context.innerHTML : null,
    summaryHtml: summary ? summary.innerHTML : "",
    exampleHtml: example ? example.innerHTML : null,
    href: glossary ? glossary.getAttribute("href") || "" : "",
    links,
  };
}

export function termTipContextHtml(entry: TermRegistryEntry | null, contextKey: string): string | null {
  if (!entry || !contextKey || !entry.contexts || !Object.prototype.hasOwnProperty.call(entry.contexts, contextKey)) {
    return null;
  }
  const value = entry.contexts[contextKey];
  return value || null;
}

export function termTipStateFromEntry(slug: string, entry: TermRegistryEntry, contextKey = ""): TermTipState {
  return {
    slug,
    title: entry.term || slug,
    contextHtml: termTipContextHtml(entry, contextKey),
    summaryHtml: entry.summaryHtml || "",
    exampleHtml: entry.exampleHtml || "",
    href: entry.href || `/docs/glossary#term-${slug}`,
    links: [],
  };
}

function ensureTermTipCard(details: Element): TermTipState[] | null {
  let stack = termTipStacks.get(details);
  if (!stack) {
    const root = snapshotTermTip(details);
    if (!root) {
      return null;
    }
    stack = [root];
    termTipStacks.set(details, stack);
  }
  return stack;
}

function renderTermTipState(details: Element, state: TermTipState | null, stack: TermTipState[]): void {
  const body = termTipBodyFor(details);
  if (!body || !state) {
    return;
  }
  const title = body.querySelector("[data-term-tip-title]");
  if (title) {
    title.textContent = state.title;
  }
  const back = body.querySelector<HTMLElement>("[data-term-tip-back]");
  if (back) {
    const parent = stack.length > 1 ? stack[stack.length - 2] : null;
    back.hidden = !parent;
    back.textContent = parent ? `\u2190 ${parent.title}` : "\u2190";
    back.setAttribute("aria-label", parent ? `Back to ${parent.title}` : "Back");
  }

  let summary = body.querySelector<HTMLElement>("[data-term-tip-summary]");
  if (!summary) {
    summary = document.createElement("span");
    summary.setAttribute("data-term-tip-summary", "");
    body.insertBefore(summary, termTipGlossaryLink(body));
  }

  let context = body.querySelector<HTMLElement>("[data-term-tip-context]");
  if (state.contextHtml) {
    if (!context) {
      context = document.createElement("span");
      context.setAttribute("data-term-tip-context", "");
      body.insertBefore(context, summary);
    }
    context.innerHTML = state.contextHtml;
    rewriteTermHrefs(context);
  } else if (context) {
    context.remove();
  }

  summary.innerHTML = state.summaryHtml;
  rewriteTermHrefs(summary);

  let example = body.querySelector<HTMLElement>("[data-term-tip-example]");
  if (state.exampleHtml) {
    if (!example) {
      example = document.createElement("span");
      example.setAttribute("data-term-tip-example", "");
      body.insertBefore(example, termTipGlossaryLink(body));
    }
    example.innerHTML = state.exampleHtml;
    rewriteTermHrefs(example);
  } else if (example) {
    example.remove();
  }

  for (const oldLink of body.querySelectorAll<HTMLElement>("[data-term-tip-link]")) {
    oldLink.remove();
  }
  const glossary = termTipGlossaryLink(body);
  if (state.links) {
    for (const item of state.links) {
      if (!item || !item.label || !item.href) {
        continue;
      }
      const link = document.createElement("a");
      link.setAttribute("data-term-tip-link", "");
      link.textContent = item.label;
      link.setAttribute("href", item.href);
      body.insertBefore(link, glossary);
    }
  }
  if (glossary && state.href) {
    glossary.setAttribute("href", termHrefWithFrom(state.href));
  }
  rewriteTermHrefs(body);
}

export function applyTermTipVisitedGuard(details: Element, stack: TermTipState[]): void {
  const body = termTipBodyFor(details);
  if (!body) {
    return;
  }
  const visited = new Set(stack.map((item) => item.slug));
  for (const link of body.querySelectorAll<HTMLElement>("[data-term-drill]")) {
    const slug = link.getAttribute("data-term-drill") || "";
    if (!visited.has(slug)) {
      continue;
    }
    const span = document.createElement("span");
    span.textContent = link.textContent;
    link.replaceWith(span);
  }
}

function resetTermTipCard(details: Element | null): void {
  if (!details) {
    return;
  }
  const stack = termTipStacks.get(details);
  if (stack && stack.length > 0) {
    const root = stack[0];
    renderTermTipState(details, root, [root]);
    applyTermTipVisitedGuard(details, [root]);
  }
  termTipStacks.delete(details);
}

function closeTermTip(details: Element | null): void {
  if (!details) {
    return;
  }
  const hadFocus = details.contains(document.activeElement);
  const floating = details.hasAttribute("data-term-tip-floating");
  const anchor = floating ? termTipAnchors.get(details) : null;
  const detailsEl = details as HTMLDetailsElement;
  if (detailsEl.open) {
    detailsEl.open = false;
  }
  resetTermTipCard(details);
  resetTermTipBody(details);
  if (floating) {
    termTipAnchors.delete(details);
    details.remove();
  }
  if (hadFocus) {
    if (floating && anchor instanceof HTMLElement) {
      anchor.focus({ preventScroll: true });
      return;
    }
    const summary = details.querySelector<HTMLElement>("summary");
    if (summary) {
      summary.focus({ preventScroll: true });
    }
  }
}

export function pushTermTipState(stack: TermTipState[], state: TermTipState): boolean {
  if (stack.some((item) => item.slug === state.slug)) {
    return false;
  }
  stack.push(state);
  return true;
}

export function popTermTipState(stack: TermTipState[]): TermTipState | null {
  if (stack.length <= 1) {
    return null;
  }
  stack.pop();
  return stack[stack.length - 1] ?? null;
}

function backTermTip(details: Element): void {
  const stack = termTipStacks.get(details);
  if (!stack) {
    return;
  }
  const state = popTermTipState(stack);
  if (!state) {
    return;
  }
  const active = document.activeElement;
  const focusWasInCard = active instanceof Element && details.contains(active);
  renderTermTipState(details, state, stack);
  applyTermTipVisitedGuard(details, stack);
  positionTermTipBody(details);
  if (focusWasInCard) {
    const current = document.activeElement;
    const focusLost =
      !(current instanceof Element) || !details.contains(current) || (current instanceof HTMLElement && current.hidden);
    if (focusLost) {
      const title = details.querySelector("[data-term-tip-title]");
      if (title instanceof HTMLElement) {
        title.setAttribute("tabindex", "-1");
        title.focus();
      }
    }
  }
}

async function drillTermTip(details: Element, link: Element): Promise<void> {
  const slug = link.getAttribute("data-term-drill") || "";
  if (!slug || slug === details.getAttribute("data-term-tip")) {
    return;
  }
  const stack = ensureTermTipCard(details);
  if (!stack || stack.some((item) => item.slug === slug)) {
    return;
  }
  const href = termHrefWithFrom(link.getAttribute("href") || "");
  let registry;
  try {
    registry = await loadTermRegistry();
  } catch {
    if (href) {
      window.location.assign(href);
    }
    return;
  }
  const entry = registry ? registry[slug] : null;
  if (!entry) {
    if (href) {
      window.location.assign(href);
    }
    return;
  }
  const currentStack = termTipStacks.get(details);
  if (!details.isConnected || !(details as HTMLDetailsElement).open || currentStack !== stack) {
    return;
  }
  if (currentStack.some((item) => item.slug === slug)) {
    return;
  }
  const state = termTipStateFromEntry(slug, entry);
  if (!pushTermTipState(currentStack, state)) {
    return;
  }
  const active = document.activeElement;
  const focusWasInCard = active instanceof Element && details.contains(active);
  renderTermTipState(details, state, currentStack);
  applyTermTipVisitedGuard(details, currentStack);
  positionTermTipBody(details);
  if (focusWasInCard && !details.contains(document.activeElement)) {
    const backButton = details.querySelector("[data-term-tip-back]");
    if (backButton instanceof HTMLElement && !backButton.hidden) {
      backButton.focus();
    } else {
      const title = details.querySelector("[data-term-tip-title]");
      if (title instanceof HTMLElement) {
        title.setAttribute("tabindex", "-1");
        title.focus();
      }
    }
  }
}

function createStandaloneTermTip(slug: string, entry: TermRegistryEntry, anchor: Element): HTMLDetailsElement {
  const details = document.createElement("details");
  details.setAttribute("data-term-tip", slug);
  details.setAttribute("data-term-tip-floating", "");
  details.innerHTML = `<summary hidden></summary><span data-term-tip-body popover="manual"><span data-term-tip-header><button type="button" data-term-tip-back data-track="term-back" aria-label="Back" hidden>&larr;</button><span data-term-tip-title></span><button type="button" data-term-tip-close data-track="term-close" aria-label="Close">&times;</button></span><span data-term-tip-summary></span><span data-term-tip-example></span><a href="">Full glossary &rarr;</a></span>`;
  const body = termTipBodyFor(details);
  const title = details.querySelector("[data-term-tip-title]");
  if (title) {
    title.textContent = entry.term || slug;
  }
  const summary = details.querySelector("[data-term-tip-summary]");
  if (summary) {
    summary.innerHTML = entry.summaryHtml || "";
  }
  const example = details.querySelector("[data-term-tip-example]");
  if (example) {
    if (entry.exampleHtml) {
      example.innerHTML = entry.exampleHtml;
    } else {
      example.remove();
    }
  }
  const glossary = termTipGlossaryLink(body);
  if (glossary) {
    glossary.setAttribute("href", entry.href || `/docs/glossary#term-${slug}`);
  }
  termTipAnchors.set(details, anchor);
  return details;
}

async function openStandaloneTermTip(link: Element): Promise<void> {
  const slug = link.getAttribute("data-term-drill") || "";
  const href = termHrefWithFrom(link.getAttribute("href") || "");
  const contextKey = link.getAttribute("data-term-drill-context") || "";
  const extraLabel = link.getAttribute("data-term-drill-link") || "";
  const extraHref = link.getAttribute("data-term-drill-href") || "";
  if (!slug) {
    if (href) {
      window.location.assign(href);
    }
    return;
  }
  let registry;
  try {
    registry = await loadTermRegistry();
  } catch {
    if (href) {
      window.location.assign(href);
    }
    return;
  }
  const entry = registry ? registry[slug] : null;
  if (!entry) {
    if (href) {
      window.location.assign(href);
    }
    return;
  }
  if (!link.isConnected) {
    return;
  }
  for (const other of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
    closeTermTip(other);
  }
  const details = createStandaloneTermTip(slug, entry, link);
  const root = termTipStateFromEntry(slug, entry, contextKey);
  if (extraLabel && extraHref) {
    root.links = [{ label: extraLabel, href: extraHref }];
  }
  const stack = [root];
  termTipStacks.set(details, stack);
  document.body.appendChild(details);
  details.open = true;
  renderTermTipState(details, root, stack);
  applyTermTipVisitedGuard(details, stack);
  showTermTipBody(details);
  positionTermTipBody(details);
}

export function clampTermTipPosition(input: TermTipClampInput): TermTipPosition | null {
  const margin = input.margin ?? termTipViewportMargin;
  const gap = input.gap ?? termTipGap;
  if (!input.popWidth) {
    return null;
  }
  const minLeft = margin;
  const maxLeft = Math.max(minLeft, input.viewportWidth - input.popWidth - margin);
  const left = Math.min(Math.max(input.trigger.left, minLeft), maxLeft);

  const spaceBelow = input.viewportHeight - input.trigger.bottom - gap - margin;
  const spaceAbove = input.trigger.top - gap - margin;
  let top = input.trigger.bottom + gap;
  if (input.popHeight > spaceBelow && spaceAbove > spaceBelow) {
    top = Math.max(margin, input.trigger.top - input.popHeight - gap);
  } else {
    top = Math.min(top, Math.max(margin, input.viewportHeight - input.popHeight - margin));
  }
  return { left, top };
}

function positionTermTipBody(details: Element | null): void {
  const summary = details ? details.querySelector<Element>("summary") : null;
  const body = details ? details.querySelector<HTMLElement>("[data-term-tip-body]") : null;
  const anchor = details ? termTipAnchors.get(details) || summary : null;
  if (!anchor || !body) {
    return;
  }
  const triggerRect = anchor.getBoundingClientRect();
  const position = clampTermTipPosition({
    trigger: { left: triggerRect.left, top: triggerRect.top, bottom: triggerRect.bottom },
    popWidth: body.offsetWidth,
    popHeight: body.offsetHeight,
    viewportWidth: window.innerWidth,
    viewportHeight: window.innerHeight,
  });
  if (!position) {
    return;
  }
  const left = position.left;
  const top = position.top;
  body.style.left = `${Math.round(left)}px`;
  body.style.top = `${Math.round(top)}px`;
}

function resetTermTipBody(details: Element | null): void {
  hideTermTipBody(details);
  const body = details ? details.querySelector<HTMLElement>("[data-term-tip-body]") : null;
  if (body) {
    body.style.left = "";
    body.style.top = "";
  }
}

function clampOpenTermTips() {
  for (const details of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
    positionTermTipBody(details);
  }
}

function closeOffscreenTermTips() {
  for (const details of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
    const anchor = termTipAnchors.get(details) || details.querySelector("summary");
    if (!anchor) {
      continue;
    }
    const rect = anchor.getBoundingClientRect();
    if (rect.bottom < 0 || rect.top > window.innerHeight) {
      closeTermTip(details);
    }
  }
}

export function initTerms(ctx: ClientContext): void {
  // <details> toggle events do not bubble, so listen in capture phase.
  document.addEventListener(
    "toggle",
    (event) => {
      if (event.target instanceof HTMLDetailsElement) {
        if (event.target.matches("details[data-term-tip]")) {
          if (event.target.open) {
            for (const other of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
              if (other !== event.target) {
                closeTermTip(other);
              }
            }
            const stack = ensureTermTipCard(event.target);
            if (stack) {
              renderTermTipState(event.target, stack[0], stack);
              applyTermTipVisitedGuard(event.target, stack);
            }
            showTermTipBody(event.target);
            positionTermTipBody(event.target);
          } else {
            resetTermTipCard(event.target);
            resetTermTipBody(event.target);
            if (event.target.matches("[data-term-tip-floating]")) {
              termTipAnchors.delete(event.target);
              event.target.remove();
            }
          }
        }
      }
    },
    true,
  );

  document.addEventListener("click", (event) => {
    const target = event.target;
    if (!(target instanceof Element)) {
      return;
    }
    for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
      if (!tip.contains(target)) {
        closeTermTip(tip);
      }
    }
    const details = target.closest("details[data-term-tip]");
    const drill = target.closest("[data-term-drill]");
    if (!details) {
      if (!drill) {
        return;
      }
      if (
        drill.parentElement &&
        drill.parentElement.closest("button, a[href], summary, label, input, select, textarea, details[data-term-tip]")
      ) {
        event.preventDefault();
        return;
      }
      if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
        return;
      }
      event.preventDefault();
      void openStandaloneTermTip(drill);
      return;
    }
    if (target.closest("[data-term-tip-close]")) {
      event.preventDefault();
      closeTermTip(details);
      return;
    }
    const back = target.closest("[data-term-tip-back]");
    if (back) {
      event.preventDefault();
      backTermTip(details);
      return;
    }
    if (!drill || !details.contains(drill)) {
      return;
    }
    if (event.metaKey || event.ctrlKey || event.shiftKey || event.altKey || event.button !== 0) {
      return;
    }
    event.preventDefault();
    void drillTermTip(details, drill);
  });

  // A swap can remove the trigger a floating card is anchored to, so close the
  // card before the DOM changes instead of leaving it pointing at a stale link.
  ctx.bus.on("htmx:beforeSwap", () => {
    for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][data-term-tip-floating]")) {
      closeTermTip(tip);
    }
  });

  window.addEventListener(
    "scroll",
    () => {
      clampOpenTermTips();
      closeOffscreenTermTips();
    },
    { passive: true, capture: true },
  );

  window.addEventListener("resize", () => {
    clampOpenTermTips();
  });

  document.addEventListener("keydown", (event) => {
    if (event.key === "Escape") {
      for (const popover of document.querySelectorAll<HTMLDetailsElement>("details[data-help-popover][open]")) {
        popover.open = false;
      }
      for (const tip of document.querySelectorAll<HTMLElement>("details[data-term-tip][open]")) {
        closeTermTip(tip);
      }
    }
  });
}
