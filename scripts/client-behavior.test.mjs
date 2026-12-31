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
let selected;
let scenario;

async function openScenario(cdp) {
  await navigate(cdp, `${sandbox.base}${scenario.path}`);
}

before(async () => {
  sandbox = await startSandbox();
  chrome = await launchChrome(await findChrome());
  client = await signIn(sandbox.base);
  const info = await readSandboxInfo(client);
  const declaration = info.scenarios.find((entry) => entry.id === "slip-open");
  if (!declaration) {
    throw new Error("sandbox scenario catalog is missing slip-open");
  }
  selected = await selectState(client, {
    stage: declaration.stage,
    persona: declaration.persona,
    group: declaration.group,
  });
  scenario = selected.info.scenarios.find((entry) => entry.id === "slip-open");
  if (!scenario) {
    throw new Error("resolved sandbox scenario catalog is missing slip-open");
  }
  await openPage(chrome.cdp, {
    base: sandbox.base,
    viewport: REFERENCE_VIEWPORT,
    cookies: selected.cookies,
  });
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
