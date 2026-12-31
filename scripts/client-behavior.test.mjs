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
  grantClipboard,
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

let sandbox;
let chrome;
let client;
let selected;
let scenario;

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
  await navigate(cdp, `${sandbox.base}${scenario.path}`);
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

test("captureNetwork records a client beacon payload", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await grantClipboard(cdp, sandbox.base);
  const network = captureNetwork(cdp);
  try {
    const sent = await evaluate(
      cdp,
      `(() => {
        const body = JSON.stringify({
          v: 1,
          kind: "htmx",
          route: "/slips/{id}",
          basis: "swap-paint",
          duration_ms: 25,
        });
        return navigator.sendBeacon("/client-timing", new Blob([body], { type: "application/json" }));
      })()`,
    );
    assert.equal(sent, true, "sendBeacon accepted the payload");
    const request = await network.waitForRequest("/client-timing", { label: "client timing beacon" });
    assert.equal(request.method, "POST");
    assert.ok(request.postData, "the captured beacon kept its JSON body");
    const payload = JSON.parse(request.postData);
    assert.equal(payload.kind, "htmx");
    assert.equal(payload.route, "/slips/{id}");
  } finally {
    network.stop();
  }
});
