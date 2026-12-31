import assert from "node:assert/strict";
import { test } from "node:test";

import type { TermTipState } from "./terms.ts";
import {
  applyTermTipVisitedGuard,
  clampTermTipPosition,
  isTermRegistry,
  popTermTipState,
  pushTermTipState,
  termHrefWithFrom,
  termTipContextHtml,
  termTipStateFromEntry,
} from "./terms.ts";

function restoreDescriptor(name: string, descriptor: PropertyDescriptor | undefined): void {
  if (descriptor) {
    Object.defineProperty(globalThis, name, descriptor);
  } else {
    Reflect.deleteProperty(globalThis, name);
  }
}

function withGlobal<T>(name: string, value: unknown, run: () => T): T {
  const original = Object.getOwnPropertyDescriptor(globalThis, name);
  Object.defineProperty(globalThis, name, { value, configurable: true });
  try {
    return run();
  } finally {
    restoreDescriptor(name, original);
  }
}

void test("isTermRegistry accepts valid entries and rejects malformed payloads", () => {
  assert.equal(
    isTermRegistry({
      ev: {
        term: "Expected value",
        summaryHtml: "<p>Average result.</p>",
        exampleHtml: "<p>+120 vs +100.</p>",
        href: "/docs/glossary#term-ev",
        contexts: { pick: "What this pick expects." },
      },
    }),
    true,
  );
  assert.equal(isTermRegistry({}), true);
  assert.equal(isTermRegistry({ ev: { term: "EV" } }), true);

  for (const invalid of [
    null,
    undefined,
    "registry",
    42,
    [],
    { ev: null },
    { ev: "term" },
    { ev: { term: 7 } },
    { ev: { summaryHtml: false } },
    { ev: { exampleHtml: [] } },
    { ev: { href: 3 } },
    { ev: { contexts: null } },
    { ev: { contexts: { pick: 1 } } },
    { ev: { contexts: [] } },
  ]) {
    assert.equal(isTermRegistry(invalid), false, JSON.stringify(invalid));
  }
});

void test("termTipContextHtml returns only own string context entries", () => {
  const entry = {
    term: "EV",
    contexts: { pick: "Pick context", empty: "" },
  };
  assert.equal(termTipContextHtml(entry, "pick"), "Pick context");
  assert.equal(termTipContextHtml(entry, "empty"), null);
  assert.equal(termTipContextHtml(entry, "missing"), null);
  assert.equal(termTipContextHtml(entry, "toString"), null);
  assert.equal(termTipContextHtml(entry, ""), null);
  assert.equal(termTipContextHtml({ term: "No contexts" }, "pick"), null);
  assert.equal(termTipContextHtml(null, "pick"), null);
});

void test("termTipStateFromEntry uses the context, supplied fields, and glossary fallback", () => {
  const state = termTipStateFromEntry(
    "ev",
    {
      term: "Expected value",
      summaryHtml: "<p>Average result.</p>",
      exampleHtml: "<p>+120</p>",
      contexts: { pick: "Pick context" },
    },
    "pick",
  );
  assert.deepEqual(state, {
    slug: "ev",
    title: "Expected value",
    contextHtml: "Pick context",
    summaryHtml: "<p>Average result.</p>",
    exampleHtml: "<p>+120</p>",
    href: "/docs/glossary#term-ev",
    links: [],
  });
  assert.equal(termTipStateFromEntry("ev", {}).title, "ev");
});

void test("clampTermTipPosition keeps the card inside the viewport", () => {
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: 10, top: 40, bottom: 60 },
      popWidth: 200,
      popHeight: 80,
      viewportWidth: 412,
      viewportHeight: 915,
    }),
    { left: 10, top: 66 },
  );
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: -30, top: 40, bottom: 60 },
      popWidth: 200,
      popHeight: 80,
      viewportWidth: 412,
      viewportHeight: 915,
    }),
    { left: 8, top: 66 },
  );
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: 405, top: 40, bottom: 60 },
      popWidth: 200,
      popHeight: 80,
      viewportWidth: 412,
      viewportHeight: 915,
    }),
    { left: 204, top: 66 },
  );
  assert.equal(
    clampTermTipPosition({
      trigger: { left: 10, top: 40, bottom: 60 },
      popWidth: 0,
      popHeight: 80,
      viewportWidth: 412,
      viewportHeight: 915,
    }),
    null,
  );
});

void test("clampTermTipPosition flips above and clamps to the bottom edge", () => {
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: 10, top: 700, bottom: 720 },
      popWidth: 200,
      popHeight: 300,
      viewportWidth: 412,
      viewportHeight: 915,
    }),
    { left: 10, top: 394 },
  );
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: 10, top: 100, bottom: 120 },
      popWidth: 200,
      popHeight: 300,
      viewportWidth: 412,
      viewportHeight: 400,
    }),
    { left: 10, top: 92 },
  );
  assert.deepEqual(
    clampTermTipPosition({
      trigger: { left: 10, top: 2, bottom: 8 },
      popWidth: 200,
      popHeight: 80,
      viewportWidth: 412,
      viewportHeight: 200,
      margin: 4,
      gap: 2,
    }),
    { left: 10, top: 10 },
  );
});

void test("termHrefWithFrom adds the current screen only to same-origin docs links", () => {
  const location = { origin: "https://app.test", pathname: "/groups/1/week", search: "?x=1" };
  withGlobal("window", { location }, () => {
    assert.equal(
      termHrefWithFrom("/docs/glossary#term-ev"),
      "/docs/glossary?from=%2Fgroups%2F1%2Fweek%3Fx%3D1#term-ev",
    );
    assert.equal(termHrefWithFrom("/docs"), "/docs?from=%2Fgroups%2F1%2Fweek%3Fx%3D1");
    assert.equal(termHrefWithFrom("/docs?from=already#term-ev"), "/docs?from=already#term-ev");
    assert.equal(termHrefWithFrom("https://elsewhere.test/docs"), "https://elsewhere.test/docs");
    assert.equal(termHrefWithFrom("/slips/1"), "/slips/1");
    assert.equal(termHrefWithFrom(""), "");
  });
});

void test("term tip stacks reject cycles and pop back to the previous card", () => {
  const root: TermTipState = {
    slug: "ev",
    title: "Expected value",
    contextHtml: null,
    summaryHtml: "Average result.",
    exampleHtml: null,
    href: "/docs/glossary#term-ev",
    links: [],
  };
  const next: TermTipState = {
    ...root,
    slug: "juice",
    title: "Vig",
    href: "/docs/glossary#term-juice",
  };
  const stack = [root];

  assert.equal(popTermTipState(stack), null, "the root card stays put");
  assert.equal(pushTermTipState(stack, next), true);
  assert.equal(pushTermTipState(stack, root), false, "a visited slug cannot be pushed again");
  assert.deepEqual(
    stack.map((item) => item.slug),
    ["ev", "juice"],
  );
  assert.equal(popTermTipState(stack), root);
  assert.deepEqual(
    stack.map((item) => item.slug),
    ["ev"],
  );
  assert.equal(popTermTipState(stack), null);
});

void test("applyTermTipVisitedGuard replaces drill links for visited slugs", () => {
  const replaced: Array<{ from: string; to: string }> = [];
  const links = [
    {
      textContent: "Expected value",
      getAttribute(name: string) {
        return name === "data-term-drill" ? "ev" : null;
      },
      replaceWith(replacement: { textContent?: string | null }) {
        replaced.push({ from: "ev", to: replacement.textContent ?? "" });
      },
    },
    {
      textContent: "Vig",
      getAttribute(name: string) {
        return name === "data-term-drill" ? "juice" : null;
      },
      replaceWith(replacement: { textContent?: string | null }) {
        replaced.push({ from: "juice", to: replacement.textContent ?? "" });
      },
    },
  ];
  const body = {
    querySelectorAll(selector: string) {
      return selector === "[data-term-drill]" ? links : [];
    },
  };
  const details = {
    querySelector(selector: string) {
      return selector === "[data-term-tip-body]" ? body : null;
    },
  };
  const created: Array<{ textContent: string }> = [];
  withGlobal(
    "document",
    {
      createElement(tag: string) {
        assert.equal(tag, "span");
        const span = { textContent: "" };
        created.push(span);
        return span;
      },
    },
    () => {
      const root: TermTipState = {
        slug: "ev",
        title: "Expected value",
        contextHtml: null,
        summaryHtml: "Average result.",
        exampleHtml: null,
        href: "/docs/glossary#term-ev",
        links: [],
      };
      applyTermTipVisitedGuard(details as unknown as Element, [root]);
    },
  );
  assert.deepEqual(replaced, [{ from: "ev", to: "Expected value" }]);
  assert.equal(created.length, 1);
});
