// Browser behavior tests for the bundled client script. One sandbox and one
// headless Chrome run per file; each test opens a sandbox scenario and asserts
// DOM state through the shared phone harness.

import assert from "node:assert/strict";
import { after, before, test } from "node:test";

import {
  captureNetwork,
  evaluate,
  fill,
  findChrome,
  launchChrome,
  navigate,
  openPage,
  press,
  readSandboxInfo,
  selectState,
  signIn,
  startSandbox,
  stopAll,
  waitFor,
  waitForGone,
  waitForSwap,
} from "./phone-harness.ts";

const REFERENCE_VIEWPORT = { id: "reference", label: "Pixel 8 reference", width: 412, height: 915 };
const ALLOWED_TIMING_FIELDS = new Set([
  "v",
  "kind",
  "route",
  "basis",
  "duration_ms",
  "request_ms",
  "response_start_ms",
  "response_download_ms",
  "dom_content_loaded_ms",
  "load_ms",
  "fcp_ms",
]);

let sandbox;
let chrome;
let client;

async function openScenario(cdp, id = "slip-open") {
  const info = await readSandboxInfo(client);
  const declaration = info.scenarios.find((entry) => entry.id === id);
  if (!declaration) {
    throw new Error(`sandbox scenario catalog is missing ${id}`);
  }
  const selected = await selectState(client, {
    stage: declaration.stage,
    persona: declaration.persona,
    group: declaration.group,
  });
  const scenario = selected.info.scenarios.find((entry) => entry.id === id);
  if (!scenario) {
    throw new Error(`resolved sandbox scenario catalog is missing ${id}`);
  }
  await openPage(cdp, {
    base: sandbox.base,
    viewport: REFERENCE_VIEWPORT,
    cookies: selected.cookies,
  });
  await navigate(cdp, `${sandbox.base}${scenario.path}`);
}

before(async () => {
  sandbox = await startSandbox();
  chrome = await launchChrome(await findChrome());
  client = await signIn(sandbox.base);
});

after(async () => {
  await stopAll();
});

test("bundle formats times and opens the shell in the selected scenario", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp);
  await waitFor(cdp, 'document.querySelectorAll("time[datetime]").length > 0', {
    label: "rendered time elements",
  });
  const formatted = await evaluate(
    cdp,
    `(() => {
      const element = document.querySelector("time[datetime]");
      if (!element) {
        return false;
      }
      const iso = element.getAttribute("datetime");
      const expected = new Intl.DateTimeFormat(undefined, {
        weekday: "short",
        hour: "numeric",
        minute: "2-digit",
      }).format(new Date(iso));
      return element.textContent === expected;
    })()`,
  );
  assert.equal(formatted, true, "the bundled client localizes time elements on load");
});

test("press and fill drive the search dialog through a real swap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp);
  await evaluate(cdp, "document.body.focus(); true");
  await press(cdp, "/");
  await waitFor(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to open",
  });
  await fill(cdp, "#universal-search-q", "Chiefs");
  assert.equal(await evaluate(cdp, 'document.querySelector("#universal-search-q").value'), "Chiefs");
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(cdp, 'document.querySelector("#universal-search-q").dispatchEvent(new Event("search", { bubbles: true })); true');
    },
    'document.querySelector("#universal-search-results")?.getAttribute("data-search-results-url") !== null',
    { label: "search results request to settle" },
  );
  await press(cdp, "Escape");
  await waitForGone(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to close",
  });
});

test("waitForSwap preserves formatted times across a shell swap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp);
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", window.location.pathname + window.location.search, {
          target: "#slip-shell",
          select: "#slip-shell",
          swap: "outerHTML",
        }); true`,
      );
    },
    'document.querySelector("time[datetime]") !== null',
    { label: "slip shell swap to settle" },
  );
  const formatted = await evaluate(
    cdp,
    `(() => {
      const elements = [...document.querySelectorAll("time[datetime]")];
      return elements.length > 0 && elements.every((element) => {
        const iso = element.getAttribute("datetime");
        const expected = new Intl.DateTimeFormat(undefined, {
          weekday: "short",
          hour: "numeric",
          minute: "2-digit",
        }).format(new Date(iso));
        return element.textContent === expected;
      });
    })()`,
  );
  assert.equal(formatted, true, "time elements stay localized after an HTMX swap");
});

test("captureNetwork records the bundle's client-timing beacon for a real navigation tap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp);
  const network = captureNetwork(cdp);
  try {
    network.clear();
    const clicked = await evaluate(
      cdp,
      `(() => {
        const anchor = document.querySelector("a[data-back]");
        if (!(anchor instanceof HTMLAnchorElement)) {
          return false;
        }
        anchor.click();
        return true;
      })()`,
    );
    assert.equal(clicked, true, "the slip header exposes a back link to tap");
    const request = await network.waitForRequest("/client-timing", { label: "client timing beacon" });
    await waitFor(cdp, 'window.location.pathname.startsWith("/groups/") && window.location.pathname.endsWith("/week")', {
      label: "back link to reach the week page",
    });
    assert.equal(request.method, "POST");
    assert.ok(request.postData, "the captured beacon kept its JSON body");
    const payload = JSON.parse(request.postData);
    assert.equal(payload.v, 1);
    assert.equal(payload.kind, "navigation");
    assert.equal(payload.route, "/groups/{id}/week");
    assert.ok(payload.basis === "fcp" || payload.basis === "dcl", "basis names a navigation milestone");
    assert.equal(typeof payload.duration_ms, "number");
    assert.ok(payload.duration_ms >= 0, "duration is a measured millisecond count");
    for (const key of Object.keys(payload)) {
      assert.ok(ALLOWED_TIMING_FIELDS.has(key), `unexpected beacon field ${key}`);
    }
  } finally {
    network.stop();
  }
});

test("tray sheet opens from the dock request trigger and restores focus on close", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "pick-slate");
  await waitFor(cdp, 'document.querySelector(".ui-dock-bar") !== null', {
    label: "pick dock trigger",
  });
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(cdp, 'document.querySelector(".ui-dock-bar").click(); true');
    },
    'document.querySelector("#pick-tray-sheet")?.open === true',
    { label: "tray sheet to open after the tray swap" },
  );
  const opened = await evaluate(
    cdp,
    `(() => {
      const dialog = document.querySelector("#pick-tray-sheet");
      if (!(dialog instanceof HTMLDialogElement)) {
        return null;
      }
      const focus = dialog.querySelector("[data-modal-focus]");
      const body = dialog.querySelector("#pick-tray-body");
      return {
        open: dialog.open,
        hasBody: (body?.childElementCount ?? 0) > 0,
        focusInside: focus !== null && document.activeElement === focus,
        fallback: dialog.dataset.modalFallbackSelector || "",
      };
    })()`,
  );
  assert.ok(opened, "the tray sheet remains in the document");
  assert.equal(opened.open, true, "the tray sheet opens in the dialog");
  assert.equal(opened.hasBody, true, "the tray body arrives before the sheet opens");
  assert.equal(opened.focusInside, true, "focus moves to the sheet's modal focus target");
  assert.ok(
    opened.fallback.startsWith("button[hx-get="),
    `the request trigger becomes the fallback opener selector, got ${opened.fallback}`,
  );

  const closed = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#pick-tray-sheet [data-close-dock]");
      if (!(button instanceof HTMLElement)) {
        return false;
      }
      button.click();
      return true;
    })()`,
  );
  assert.equal(closed, true, "the tray sheet exposes its close control");
  await waitForGone(cdp, 'document.querySelector("#pick-tray-sheet")?.open === true', {
    label: "tray sheet to close",
  });
  await waitFor(cdp, 'document.activeElement === document.querySelector(".ui-dock-bar")', {
    label: "focus to return to the dock trigger",
  });
  await waitFor(cdp, '(document.querySelector("#pick-tray-body")?.childElementCount ?? 0) === 0', {
    label: "closed tray body to clear",
  });
});

test("a failed tap inside an open sheet puts the error toast inside that sheet", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "pick-slate");
  await waitFor(cdp, 'document.querySelector(".ui-dock-bar") !== null', {
    label: "pick dock trigger",
  });
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(cdp, 'document.querySelector(".ui-dock-bar").click(); true');
    },
    'document.querySelector("#pick-tray-sheet")?.open === true',
    { label: "tray sheet to open after the tray swap" },
  );
  const tapped = await evaluate(
    cdp,
    `(() => {
      const dialog = document.querySelector("#pick-tray-sheet");
      if (!(dialog instanceof HTMLDialogElement) || !dialog.open || !window.htmx) {
        return false;
      }
      const button = document.createElement("button");
      button.id = "failed-tap-probe";
      button.type = "button";
      button.setAttribute("hx-post", "/no-such-sheet-endpoint");
      button.setAttribute("hx-swap", "none");
      dialog.append(button);
      window.htmx.process(button);
      button.click();
      return true;
    })()`,
  );
  assert.equal(tapped, true, "the open sheet can send a failing write request");
  await waitFor(cdp, 'document.querySelector("#pick-tray-sheet #app-toast") !== null', {
    label: "failed-tap toast inside the open sheet",
  });
  const toast = await evaluate(
    cdp,
    `(() => {
      const dialog = document.querySelector("#pick-tray-sheet");
      const element = dialog?.querySelector("#app-toast");
      if (!dialog || !element) {
        return null;
      }
      return {
        role: element.getAttribute("role"),
        text: element.textContent,
        danger: element.className.includes("border-danger") && element.className.includes("bg-danger-soft"),
        outsideDialog: document.querySelector("body > #app-toast") !== null,
      };
    })()`,
  );
  assert.deepEqual(toast, {
    role: "alert",
    text: "That didn't go through. Try again.",
    danger: true,
    outsideDialog: false,
  });
});

test("tag explain sheet opens with the chip details and restores focus on close", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "record");
  await waitFor(
    cdp,
    `(() => {
      const graded = document.querySelector("#record-graded");
      return graded !== null
        && !graded.hasAttribute("hx-get")
        && document.querySelector("[data-tag-explain]") !== null;
    })()`,
    { label: "record tag chips after the lazy standings swap", timeoutMs: 15000 },
  );
  const clicked = await evaluate(
    cdp,
    `(() => {
      const chip = document.querySelector("[data-tag-explain]");
      if (!(chip instanceof HTMLElement)) {
        return null;
      }
      const details = {
        label: chip.getAttribute("data-tag-label") || "",
        tone: chip.getAttribute("data-tag-tone") || "praise",
        explanation: chip.getAttribute("data-tag-explanation") || "",
        rule: chip.getAttribute("data-tag-rule") || "",
      };
      chip.click();
      return details;
    })()`,
  );
  assert.ok(clicked && clicked.label, "the record page renders a tag chip");
  await waitFor(cdp, 'document.querySelector("#tag-explain-dialog")?.open === true', {
    label: "tag explain sheet to open",
  });
  const rendered = await evaluate(
    cdp,
    `(() => ({
      title: document.querySelector("#tag-explain-title")?.textContent || "",
      tone: document.querySelector("#tag-explain-tone")?.textContent || "",
      body: document.querySelector("#tag-explain-body")?.textContent || "",
      rule: document.querySelector("#tag-explain-rule")?.textContent || "",
      focusInside: document.querySelector("#tag-explain-dialog")?.contains(document.activeElement) === true,
    }))()`,
  );
  assert.equal(rendered.title, clicked.label);
  assert.equal(rendered.tone, clicked.tone === "insult" ? "Insult" : "Praise");
  assert.equal(rendered.body, clicked.explanation);
  assert.equal(rendered.rule, clicked.rule);
  assert.equal(rendered.focusInside, true, "focus moves inside the tag explain sheet");

  const closed = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#tag-explain-dialog [data-close-tag-explain]");
      if (!(button instanceof HTMLElement)) {
        return false;
      }
      button.click();
      return true;
    })()`,
  );
  assert.equal(closed, true, "the tag explain sheet exposes its close control");
  await waitForGone(cdp, 'document.querySelector("#tag-explain-dialog")?.open === true', {
    label: "tag explain sheet to close",
  });
  await waitFor(
    cdp,
    `(() => {
      const active = document.activeElement;
      return active instanceof HTMLElement
        && active.matches("[data-tag-explain]")
        && active.getAttribute("data-tag-label") === ${JSON.stringify(clicked.label)};
    })()`,
    { label: "focus to return to the tag chip" },
  );
});
