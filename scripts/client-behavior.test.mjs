// Browser behavior tests for the bundled client script. One sandbox and one
// headless Chrome run per file; each test opens a sandbox scenario and asserts
// DOM state through the shared phone harness.

import assert from "node:assert/strict";
import { after, before, test } from "node:test";

import { clientTimingRouteLabels } from "../web/client/features/telemetry/client-timing.ts";
import { themeCatalog } from "../web/client/features/theme.ts";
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
const DESKTOP_VIEWPORT = { id: "desktop", label: "desktop lg", width: 1280, height: 900 };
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
const ALLOWED_ENGAGEMENT_FIELDS = new Set(["v", "path", "active_ms", "taps"]);

let sandbox;
let chrome;
let client;

async function selectScenario(id) {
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
  return { selected, scenario };
}

async function openScenario(cdp, id = "slip-open", viewport = REFERENCE_VIEWPORT) {
  const { selected, scenario } = await selectScenario(id);
  await openPage(cdp, {
    base: sandbox.base,
    viewport,
    cookies: selected.cookies,
  });
  await navigate(cdp, `${sandbox.base}${scenario.path}`);
  return { selected, scenario };
}

before(async () => {
  sandbox = await startSandbox();
  chrome = await launchChrome(await findChrome());
  await grantClipboard(chrome.cdp, sandbox.base);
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
      await evaluate(
        cdp,
        'document.querySelector("#universal-search-q").dispatchEvent(new Event("search", { bubbles: true })); true',
      );
    },
    'document.querySelector("#universal-search-results")?.getAttribute("data-search-results-url") !== null',
    { label: "search results request to settle" },
  );
  await press(cdp, "Escape");
  await waitForGone(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to close",
  });
});

test("search keyboard navigation moves the active option and focuses it", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-draft-solo");
  await waitFor(cdp, 'document.querySelector("#universal-search-trigger") !== null', {
    label: "search trigger",
  });
  await evaluate(cdp, "document.body.focus(); true");
  await press(cdp, "/");
  await waitFor(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to open",
  });
  await fill(cdp, "#universal-search-q", "Chiefs");
  await waitFor(
    cdp,
    `(() => {
      const results = document.querySelector("#universal-search-results [data-universal-search-results]");
      const options = document.querySelectorAll("#universal-search-dialog [data-search-option]");
      return results?.getAttribute("data-search-query") === "Chiefs"
        && options.length > 1
        && [...options].every((option) => !option.hasAttribute("data-search-active"));
    })()`,
    { label: "search results with inactive keyboard options" },
  );

  const optionIDs = await evaluate(
    cdp,
    `(() => [...document.querySelectorAll("#universal-search-dialog [data-search-option]")]
      .filter((option) => option instanceof HTMLElement && !option.closest(".hidden, [hidden]") && option.getAttribute("aria-disabled") !== "true")
      .map((option) => option.id))()`,
  );
  assert.ok(optionIDs.length > 1, "search exposes multiple selectable options");

  await press(cdp, "ArrowDown");
  await waitFor(
    cdp,
    `(() => {
      const active = document.querySelectorAll('#universal-search-dialog [data-search-option][data-search-active="true"]');
      const first = document.getElementById(${JSON.stringify(optionIDs[0])});
      return active.length === 1
        && active[0] === first
        && first?.classList.contains("bg-surface-2")
        && document.activeElement === first;
    })()`,
    { label: "ArrowDown to activate and focus the first option" },
  );

  await press(cdp, "ArrowDown");
  await waitFor(
    cdp,
    `(() => {
      const active = document.querySelectorAll('#universal-search-dialog [data-search-option][data-search-active="true"]');
      const first = document.getElementById(${JSON.stringify(optionIDs[0])});
      const second = document.getElementById(${JSON.stringify(optionIDs[1])});
      return active.length === 1
        && active[0] === second
        && !first?.hasAttribute("data-search-active")
        && !first?.classList.contains("bg-surface-2")
        && document.activeElement === second;
    })()`,
    { label: "ArrowDown to move the active option to the second row" },
  );

  await press(cdp, "ArrowUp");
  await waitFor(
    cdp,
    `(() => {
      const active = document.querySelectorAll('#universal-search-dialog [data-search-option][data-search-active="true"]');
      const first = document.getElementById(${JSON.stringify(optionIDs[0])});
      return active.length === 1
        && active[0] === first
        && first?.classList.contains("bg-surface-2")
        && document.activeElement === first;
    })()`,
    { label: "ArrowUp to move the active option back to the first row" },
  );

  await press(cdp, "Escape");
  await waitForGone(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to close",
  });
});

test("adding a leg from search closes the dialog and refreshes the dock", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-draft-solo");
  await waitFor(cdp, 'document.querySelector("#pick-dock")?.getAttribute("data-dock-picked") !== null', {
    label: "pick dock picked count",
  });
  const beforePicked = await evaluate(
    cdp,
    'Number.parseInt(document.querySelector("#pick-dock").getAttribute("data-dock-picked") || "0", 10)',
  );
  await evaluate(cdp, "document.body.focus(); true");
  await press(cdp, "/");
  await waitFor(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to open",
  });
  await fill(cdp, "#universal-search-q", "Chiefs");
  await waitFor(
    cdp,
    `(() => {
      const results = document.querySelector("#universal-search-results [data-universal-search-results]");
      const container = document.querySelector("#universal-search-results");
      return results?.getAttribute("data-search-query") === "Chiefs"
        && container instanceof HTMLElement
        && !container.classList.contains("htmx-settling")
        && container.querySelector("form[hx-post] button[data-search-option]") !== null;
    })()`,
    { label: "a search line with a direct add action" },
  );
  const clicked = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#universal-search-results form[hx-post] button[data-search-option]");
      if (!(button instanceof HTMLButtonElement)) {
        return false;
      }
      button.click();
      return true;
    })()`,
  );
  assert.equal(clicked, true, "the search result exposes a direct add button");
  await waitForGone(cdp, 'document.querySelector("#universal-search-dialog")?.open === true', {
    label: "search dialog to close after adding a leg",
  });
  await waitFor(
    cdp,
    `(() => {
      const toast = document.querySelector("#app-toast");
      return toast?.textContent === "Added to your slip."
        && toast.getAttribute("role") === "status"
        && toast.className.includes("border-positive");
    })()`,
    { label: "success toast after adding a leg from search" },
  );
  await waitFor(
    cdp,
    `Number.parseInt(document.querySelector("#pick-dock").getAttribute("data-dock-picked") || "0", 10) > ${beforePicked}`,
    { label: "pick dock picked count to increase after the search add" },
  );
});

test("a failed data-load-once disclosure retries, then stops requesting", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  await waitFor(
    cdp,
    `(() => {
      const summary = document.querySelector("details summary[data-load-once]");
      return summary instanceof HTMLElement
        && summary.closest("details") instanceof HTMLDetailsElement
        && (summary.getAttribute("hx-get") || "").includes("/build/bet/preview");
    })()`,
    { label: "load-once disclosure summary" },
  );
  const network = captureNetwork(cdp);
  try {
    await evaluate(
      cdp,
      `(() => {
        window.__loadOnceFailures = 0;
        window.addEventListener("htmx:sendError", () => {
          window.__loadOnceFailures += 1;
        });
        return true;
      })()`,
    );
    await cdp.send("Network.setBlockedURLs", { urls: ["*build/bet/preview*"] });
    await evaluate(
      cdp,
      `(() => {
        const summary = document.querySelector("details summary[data-load-once]");
        if (!(summary instanceof HTMLElement)) {
          return false;
        }
        summary.click();
        return true;
      })()`,
    );
    await waitFor(
      cdp,
      `(() => {
        const summary = document.querySelector("details summary[data-load-once]");
        const details = summary?.closest("details");
        return window.__loadOnceFailures > 0
          && details instanceof HTMLDetailsElement
          && details.open === false
          && summary.dataset.loaded !== "1";
      })()`,
      { label: "failed disclosure to close and stay unloaded" },
    );
    const failedBody = await evaluate(
      cdp,
      'document.querySelector("details summary[data-load-once]")?.closest("details")?.querySelector("[data-bet-preview-body]")?.querySelector("[data-bet-preview]") === null',
    );
    assert.equal(failedBody, true, "the failed disclosure did not render a preview");

    await cdp.send("Network.setBlockedURLs", { urls: ["https://*", "*espncdn.com*"] });
    network.clear();
    await evaluate(
      cdp,
      `(() => {
        const summary = document.querySelector("details summary[data-load-once]");
        if (!(summary instanceof HTMLElement)) {
          return false;
        }
        summary.click();
        return true;
      })()`,
    );
    await waitFor(
      cdp,
      `(() => {
        const summary = document.querySelector("details summary[data-load-once]");
        const details = summary?.closest("details");
        const body = details?.querySelector("[data-bet-preview-body]");
        return details instanceof HTMLDetailsElement
          && details.open === true
          && summary.dataset.loaded === "1"
          && body?.querySelector("[data-bet-preview]") !== null;
      })()`,
      { label: "disclosure retry to load its preview" },
    );
    await network.waitForRequest("/build/bet/preview", { label: "retried disclosure preview request" });
    const requestsAfterRetry = network.requests.filter((request) => request.url.includes("/build/bet/preview")).length;

    await evaluate(
      cdp,
      `(() => {
        const summary = document.querySelector("details summary[data-load-once]");
        if (!(summary instanceof HTMLElement)) {
          return false;
        }
        summary.click();
        return true;
      })()`,
    );
    await waitFor(
      cdp,
      'document.querySelector("details summary[data-load-once]")?.closest("details")?.open === false',
      { label: "loaded disclosure to close without refetching" },
    );
    await evaluate(cdp, "new Promise((resolve) => setTimeout(() => resolve(true), 250))", true);
    const requestsAfterClose = network.requests.filter((request) => request.url.includes("/build/bet/preview")).length;
    assert.equal(requestsAfterClose, requestsAfterRetry, "a loaded disclosure does not request the preview again");
  } finally {
    await cdp.send("Network.setBlockedURLs", { urls: ["https://*", "*espncdn.com*"] });
    network.stop();
  }
});

test("a loaded research toggle ignores repeat taps without a pending state", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openDraftPick(cdp, { game: "401873038" });
  await waitFor(
    cdp,
    `(() => {
      const toggle = document.querySelector("button[data-ticket-research-toggle][data-load-once]");
      return toggle instanceof HTMLButtonElement
        && (toggle.getAttribute("hx-get") || "").includes("/build/bet/preview");
    })()`,
    { label: "load-once research toggle" },
  );
  await evaluate(
    cdp,
    `(() => {
      window.__researchToggle = document.querySelector("button[data-ticket-research-toggle][data-load-once]");
      window.__researchToggle?.click();
      return window.__researchToggle instanceof HTMLButtonElement;
    })()`,
  );
  await waitFor(
    cdp,
    `(() => {
      const toggle = window.__researchToggle;
      const row = toggle?.closest(".pick-line-group, .ui-ticket-row");
      const drawer = row?.querySelector("[data-bet-preview-drawer]");
      return toggle instanceof HTMLButtonElement
        && toggle.dataset.loaded === "1"
        && toggle.getAttribute("aria-expanded") === "true"
        && drawer instanceof HTMLElement
        && !drawer.hidden;
    })()`,
    { label: "research toggle to load its preview and open" },
  );

  const network = captureNetwork(cdp);
  try {
    network.clear();
    await evaluate(
      cdp,
      `(() => {
        window.__researchToggle?.click();
        return window.__researchToggle instanceof HTMLButtonElement;
      })()`,
    );
    await waitFor(
      cdp,
      `(() => {
        const toggle = window.__researchToggle;
        const row = toggle?.closest(".pick-line-group, .ui-ticket-row");
        const drawer = row?.querySelector("[data-bet-preview-drawer]");
        return toggle instanceof HTMLButtonElement
          && toggle.getAttribute("aria-expanded") === "false"
          && drawer instanceof HTMLElement
          && drawer.hidden;
      })()`,
      { label: "loaded research toggle to close on the next tap" },
    );
    await evaluate(cdp, "new Promise((resolve) => setTimeout(() => resolve(true), 250))", true);
    const repeated = await evaluate(
      cdp,
      `(() => {
        const toggle = window.__researchToggle;
        return toggle instanceof HTMLButtonElement
          ? {
              pending: toggle.classList.contains("ui-tap-pending"),
              busy: toggle.getAttribute("aria-busy"),
            }
          : null;
      })()`,
    );
    assert.ok(repeated, "the research toggle stays in the document");
    assert.equal(repeated.pending, false, "a repeat tap on a loaded research toggle leaves no pending class");
    assert.equal(repeated.busy, null, "a repeat tap on a loaded research toggle leaves no aria-busy");
    const repeatedRequests = network.requests.filter((request) => request.url.includes("/build/bet/preview")).length;
    assert.equal(repeatedRequests, 0, "a loaded research toggle does not request the preview again");
  } finally {
    network.stop();
  }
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

test(
  "captureNetwork records the bundle's client-timing beacon for a real navigation tap",
  { timeout: 30000 },
  async () => {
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
      await waitFor(
        cdp,
        'window.location.pathname.startsWith("/groups/") && window.location.pathname.endsWith("/week")',
        {
          label: "back link to reach the week page",
        },
      );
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
  },
);

test(
  "engagement and client timing beacons carry only allowlisted fields and canonical routes",
  { timeout: 60000 },
  async () => {
    const { cdp } = chrome;
    await openScenario(cdp, "pick-slate");
    await waitFor(cdp, 'document.querySelector(".ui-dock-bar") !== null', {
      label: "pick dock trigger",
    });
    const pathname = await evaluate(cdp, "window.location.pathname");
    const network = captureNetwork(cdp);
    try {
      network.clear();
      const tappedDock = await evaluate(
        cdp,
        `(() => {
          const button = document.querySelector(".ui-dock-bar");
          if (!(button instanceof HTMLElement)) {
            return false;
          }
          button.dispatchEvent(new PointerEvent("pointerdown", {
            bubbles: true,
            cancelable: true,
            button: 0,
            pointerType: "touch",
          }));
          button.click();
          return true;
        })()`,
      );
      assert.equal(tappedDock, true, "the dock trigger accepts a real pointer tap");
      const timingRequest = await network.waitForRequest("/client-timing", { label: "htmx client timing beacon" });
      assert.equal(timingRequest.method, "POST");
      assert.ok(timingRequest.postData, "the htmx timing beacon kept its JSON body");
      const timingPayload = JSON.parse(timingRequest.postData);
      assert.equal(timingPayload.v, 1);
      assert.equal(timingPayload.kind, "htmx");
      assert.equal(timingPayload.basis, "swap-paint");
      assert.equal(timingPayload.route, "/slips/{id}/tray");
      assert.ok(clientTimingRouteLabels.includes(timingPayload.route), "the timing route is canonical");
      assert.doesNotMatch(timingPayload.route, /\/\d/, "the timing route carries no raw ID");
      assert.equal(typeof timingPayload.duration_ms, "number");
      assert.ok(timingPayload.duration_ms >= 0, "duration is a measured millisecond count");
      for (const key of Object.keys(timingPayload)) {
        assert.ok(ALLOWED_TIMING_FIELDS.has(key), `unexpected timing beacon field ${key}`);
      }

      await evaluate(
        cdp,
        `(() => {
          const probe = document.createElement("button");
          probe.type = "button";
          probe.setAttribute("data-track", "open-search");
          document.body.append(probe);
          probe.click();
          probe.remove();
          window.dispatchEvent(new Event("pagehide"));
          return true;
        })()`,
      );
      const engagementRequest = await network.waitForRequest("/engagement", { label: "engagement beacon" });
      assert.equal(engagementRequest.method, "POST");
      assert.ok(engagementRequest.postData, "the engagement beacon kept its JSON body");
      const engagementPayload = JSON.parse(engagementRequest.postData);
      assert.equal(engagementPayload.v, 1);
      assert.equal(engagementPayload.path, pathname);
      assert.equal(typeof engagementPayload.active_ms, "number");
      assert.ok(engagementPayload.active_ms >= 0 && engagementPayload.active_ms <= 10 * 60 * 1000);
      assert.equal(engagementPayload.taps["open-search"], 1);
      assert.equal(engagementPayload.taps["open-tray"], 1);
      assert.ok(Object.keys(engagementPayload.taps).length <= 40, "the beacon carries at most forty taps");
      for (const [name, count] of Object.entries(engagementPayload.taps)) {
        assert.match(name, /^[a-z]+(?:-[a-z]+)*$/, `tap name ${name} stays canonical`);
        assert.ok(count >= 1 && count <= 200, `tap count ${count} stays bounded`);
      }
      for (const key of Object.keys(engagementPayload)) {
        assert.ok(ALLOWED_ENGAGEMENT_FIELDS.has(key), `unexpected engagement beacon field ${key}`);
      }
    } finally {
      network.stop();
    }
  },
);

test("every browser client timing route label is accepted by the beacon handler", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp);
  const statuses = await evaluate(
    cdp,
    `(async () => {
        const labels = ${JSON.stringify(clientTimingRouteLabels)};
        const results = [];
        for (const route of labels) {
          const response = await fetch("/client-timing", {
            method: "POST",
            credentials: "same-origin",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify({ v: 1, kind: "navigation", route, basis: "fcp", duration_ms: 1 }),
          });
          results.push([route, response.status]);
        }
        return results;
      })()`,
    true,
  );
  assert.equal(statuses.length, clientTimingRouteLabels.length);
  for (const [route, status] of statuses) {
    assert.equal(status, 204, `the beacon handler accepts canonical route ${route}`);
  }
});

test("signing out flushes the engagement beacon before the plain form posts", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "profile");
  await waitFor(cdp, 'document.querySelector("form[data-logout-form] button[data-track=\\"logout\\"]") !== null', {
    label: "profile sign-out form",
  });
  const network = captureNetwork(cdp);
  try {
    network.clear();
    await evaluate(
      cdp,
      `(() => {
        window.__signOutOrder = [];
        const originalSendBeacon = navigator.sendBeacon.bind(navigator);
        navigator.sendBeacon = (url, data) => {
          window.__signOutOrder.push("beacon:" + String(url));
          return originalSendBeacon(url, data);
        };
        HTMLFormElement.prototype.submit = function () {
          window.__signOutOrder.push("submit");
        };
        return true;
      })()`,
    );
    const clicked = await evaluate(
      cdp,
      `(() => {
        const button = document.querySelector("form[data-logout-form] button[data-track='logout']");
        if (!(button instanceof HTMLElement)) {
          return false;
        }
        button.click();
        return true;
      })()`,
    );
    assert.equal(clicked, true, "the profile page exposes its sign-out button");
    const engagementRequest = await network.waitForRequest("/engagement", { label: "sign-out engagement beacon" });
    assert.equal(engagementRequest.method, "POST");
    assert.ok(engagementRequest.postData, "the sign-out beacon kept its JSON body");
    const payload = JSON.parse(engagementRequest.postData);
    assert.equal(payload.v, 1);
    assert.equal(payload.path, "/me");
    assert.equal(payload.taps["logout"], 1);
    for (const key of Object.keys(payload)) {
      assert.ok(ALLOWED_ENGAGEMENT_FIELDS.has(key), `unexpected engagement beacon field ${key}`);
    }
    await waitFor(cdp, "window.__signOutOrder?.length === 2", {
      label: "sign-out beacon then form submit",
    });
    assert.deepEqual(await evaluate(cdp, "window.__signOutOrder"), ["beacon:/engagement", "submit"]);
    assert.equal(await evaluate(cdp, "window.location.pathname"), "/me");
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

test("play-marker popovers open inside the viewport and close on Escape", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "live");
  await waitFor(cdp, 'document.querySelector("[data-play-marker]") !== null', {
    label: "live play marker",
  });
  const tapped = await evaluate(
    cdp,
    `(async () => {
      const marker = document.querySelector("[data-play-marker]");
      const wrap = marker?.closest("[data-play-marker-wrap]");
      if (!(marker instanceof HTMLElement) || !(wrap instanceof HTMLElement)) {
        return false;
      }
      const details = marker.closest("details");
      if (details instanceof HTMLDetailsElement && !details.open) {
        details.open = true;
      }
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      wrap.scrollIntoView({ block: "center", inline: "center" });
      marker.focus({ preventScroll: true });
      marker.click();
      return true;
    })()`,
    true,
  );
  assert.equal(tapped, true, "the live page exposes a play marker to tap");
  await waitFor(
    cdp,
    `(() => {
      const wrap = document.querySelector("[data-play-marker-wrap][data-play-open=true]");
      const popover = wrap?.querySelector("[data-play-popover]");
      return popover instanceof HTMLElement && !popover.classList.contains("hidden");
    })()`,
    { label: "play popover to open" },
  );
  const opened = await evaluate(
    cdp,
    `(() => {
      const wrap = document.querySelector("[data-play-marker-wrap][data-play-open=true]");
      const marker = wrap?.querySelector("[data-play-marker]");
      const popover = wrap?.querySelector("[data-play-popover]");
      if (!(wrap instanceof HTMLElement) || !(marker instanceof HTMLElement) || !(popover instanceof HTMLElement)) {
        return null;
      }
      const rect = popover.getBoundingClientRect();
      return {
        expanded: marker.getAttribute("aria-expanded"),
        hidden: popover.classList.contains("hidden"),
        left: rect.left,
        right: rect.right,
        top: rect.top,
        bottom: rect.bottom,
        width: rect.width,
        viewportWidth: window.innerWidth,
        viewportHeight: window.innerHeight,
      };
    })()`,
  );
  assert.ok(opened, "the open play popover stays in the document");
  assert.equal(opened.expanded, "true");
  assert.equal(opened.hidden, false);
  assert.ok(opened.width > 0, "the popover has a laid-out width");
  assert.ok(
    opened.left >= 0 && opened.right <= opened.viewportWidth + 0.5,
    "the popover stays inside the viewport horizontally",
  );
  assert.ok(
    opened.top >= 0 && opened.bottom <= opened.viewportHeight + 0.5,
    "the popover stays inside the viewport vertically",
  );

  await press(cdp, "Escape");
  await waitFor(cdp, 'document.querySelector("[data-play-marker-wrap][data-play-open=true]") === null', {
    label: "play popover to close on Escape",
  });
  const closed = await evaluate(
    cdp,
    `(() => {
      const marker = document.querySelector("[data-play-marker]");
      const wrap = marker?.closest("[data-play-marker-wrap]");
      const popover = wrap?.querySelector("[data-play-popover]");
      return {
        expanded: marker?.getAttribute("aria-expanded") || "",
        hidden: popover instanceof HTMLElement ? popover.classList.contains("hidden") : null,
        focusRestored: document.activeElement === marker,
      };
    })()`,
  );
  assert.equal(closed.expanded, "false");
  assert.equal(closed.hidden, true);
  assert.equal(closed.focusRestored, true, "Escape returns focus to the play marker");
});

test("term tips drill in, go back, dismiss, and close on an outside tap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "grading-guide");
  await navigate(cdp, `${sandbox.base}/docs`);
  await waitFor(cdp, "document.querySelector('details[data-term-tip=\"price-edge\"]') !== null", {
    label: "docs price-edge term tip",
  });

  const opened = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const summary = details?.querySelector("summary");
      if (!(details instanceof HTMLDetailsElement) || !(summary instanceof HTMLElement)) {
        return false;
      }
      summary.click();
      return true;
    })()`,
  );
  assert.equal(opened, true, "the docs page exposes an inline term tip");
  await waitFor(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const body = details?.querySelector("[data-term-tip-body]");
      const title = details?.querySelector("[data-term-tip-title]");
      return details instanceof HTMLDetailsElement
        && details.open
        && body instanceof HTMLElement
        && body.matches(":popover-open")
        && title?.textContent === "Price edge";
    })()`,
    { label: "price-edge term tip to open" },
  );

  const drilled = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const link = details?.querySelector('[data-term-drill="reference-odds"]');
      if (!(link instanceof HTMLElement)) {
        return false;
      }
      link.click();
      return true;
    })()`,
  );
  assert.equal(drilled, true, "the open tip exposes a drill link");
  await waitFor(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const title = details?.querySelector("[data-term-tip-title]");
      const back = details?.querySelector("[data-term-tip-back]");
      return details instanceof HTMLDetailsElement
        && details.open
        && title?.textContent === "Reference odds"
        && back instanceof HTMLElement
        && !back.hidden
        && (back.textContent || "").includes("Price edge");
    })()`,
    { label: "drilled reference-odds term tip" },
  );

  const wentBack = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const back = details?.querySelector("[data-term-tip-back]");
      if (!(back instanceof HTMLElement) || back.hidden) {
        return false;
      }
      back.focus();
      back.click();
      return true;
    })()`,
  );
  assert.equal(wentBack, true, "the drilled tip exposes a Back button");
  await waitFor(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const title = details?.querySelector("[data-term-tip-title]");
      const back = details?.querySelector("[data-term-tip-back]");
      const active = document.activeElement;
      return details instanceof HTMLDetailsElement
        && details.open
        && title?.textContent === "Price edge"
        && back instanceof HTMLElement
        && back.hidden
        && active === title;
    })()`,
    { label: "Back to restore the price-edge tip and move focus to its title" },
  );

  const dismissed = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const close = details?.querySelector("[data-term-tip-close]");
      if (!(close instanceof HTMLElement)) {
        return false;
      }
      close.focus();
      close.click();
      return true;
    })()`,
  );
  assert.equal(dismissed, true, "the open term tip exposes a close control");
  await waitFor(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const body = details?.querySelector("[data-term-tip-body]");
      const summary = details?.querySelector("summary");
      return details instanceof HTMLDetailsElement
        && !details.open
        && body instanceof HTMLElement
        && !body.matches(":popover-open")
        && body.style.left === ""
        && body.style.top === ""
        && document.activeElement === summary;
    })()`,
    { label: "term tip to close and clear its placement", timeoutMs: 5000 },
  );

  await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="price-edge"]');
      const summary = details?.querySelector("summary");
      if (!(details instanceof HTMLDetailsElement) || !(summary instanceof HTMLElement)) {
        return false;
      }
      summary.click();
      return true;
    })()`,
  );
  await waitFor(cdp, "document.querySelector('details[data-term-tip=\"price-edge\"]')?.open === true", {
    label: "price-edge term tip to reopen",
  });
  await evaluate(cdp, "document.body.click(); true");
  await waitForGone(cdp, "document.querySelector('details[data-term-tip=\"price-edge\"]')?.open === true", {
    label: "term tip to close on an outside tap",
  });
});

test("term tips clamp inside the viewport", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "grading-guide");
  await navigate(cdp, `${sandbox.base}/docs`);
  await waitFor(cdp, "document.querySelector('details[data-term-tip=\"vig\"]') !== null", {
    label: "docs vig term tip",
  });

  const open = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="vig"]');
      const summary = details?.querySelector("summary");
      if (!(details instanceof HTMLElement) || !(summary instanceof HTMLElement)) {
        return false;
      }
      details.style.position = "fixed";
      details.style.left = window.innerWidth - 12 + "px";
      details.style.top = window.innerHeight - 8 + "px";
      details.style.zIndex = "999";
      summary.click();
      return true;
    })()`,
  );
  assert.equal(open, true, "the term tip summary can be placed near the viewport corner");
  await waitFor(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="vig"]');
      const body = details?.querySelector("[data-term-tip-body]");
      return details instanceof HTMLDetailsElement && details.open && body instanceof HTMLElement && body.matches(":popover-open");
    })()`,
    { label: "corner term tip to open" },
  );
  const placement = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector('details[data-term-tip="vig"]');
      const body = details?.querySelector("[data-term-tip-body]");
      const summary = details?.querySelector("summary");
      if (!(body instanceof HTMLElement) || !(summary instanceof HTMLElement)) {
        return null;
      }
      const rect = body.getBoundingClientRect();
      const trigger = summary.getBoundingClientRect();
      return {
        left: rect.left,
        right: rect.right,
        top: rect.top,
        bottom: rect.bottom,
        width: rect.width,
        height: rect.height,
        triggerLeft: trigger.left,
        triggerTop: trigger.top,
        styleLeft: body.style.left,
        styleTop: body.style.top,
        viewportWidth: window.innerWidth,
        viewportHeight: window.innerHeight,
      };
    })()`,
  );
  assert.ok(placement, "the clamped term tip body stays in the document");
  assert.ok(placement.width > 0 && placement.height > 0, "the term tip body has a laid-out box");
  assert.ok(placement.left >= 7.5, `left edge ${placement.left} stays inside the 8px margin`);
  assert.ok(
    placement.right <= placement.viewportWidth - 7.5,
    `right edge ${placement.right} stays ${8}px inside the viewport`,
  );
  assert.ok(placement.top >= 7.5, `top edge ${placement.top} stays inside the 8px margin`);
  assert.ok(
    placement.bottom <= placement.viewportHeight - 7.5,
    `bottom edge ${placement.bottom} stays inside the viewport`,
  );
  assert.notEqual(placement.styleLeft, `${Math.round(placement.triggerLeft)}px`, "the body is shifted off the trigger");
  assert.notEqual(placement.styleTop, `${Math.round(placement.triggerTop)}px`, "the body is moved off the trigger");
});

test("strip overflow fades after a real research window swap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "research-wide-markets");
  await waitFor(cdp, "document.querySelector('#research-player [aria-label=\"Markets\"]') !== null", {
    label: "research markets strip",
  });
  await waitForSwap(
    cdp,
    async () => {
      const tapped = await evaluate(
        cdp,
        `(() => {
          const link = document.querySelector('#research-player a[hx-target="#research-player"][hx-get*="window=l10"]');
          if (!(link instanceof HTMLElement)) {
            return false;
          }
          link.click();
          return true;
        })()`,
      );
      assert.equal(tapped, true, "the research sheet exposes a window toggle to swap");
    },
    "document.querySelector('#research-player [aria-label=\"Markets\"][data-strip-scrollable]') !== null",
    { label: "swapped research sheet to mark its overflowing strip" },
  );
  const strips = await evaluate(
    cdp,
    `(() => [...document.querySelectorAll("#research-player .ui-strip")].map((strip) => {
      const style = getComputedStyle(strip);
      return {
        label: strip.getAttribute("aria-label") || "",
        overflow: strip.scrollWidth > strip.clientWidth + 1,
        clientWidth: strip.clientWidth,
        scrollWidth: strip.scrollWidth,
        marked: strip.hasAttribute("data-strip-scrollable"),
        mask: style.maskImage || style.webkitMaskImage || "",
      };
    }))()`,
  );
  const markets = strips.find((strip) => strip.label === "Markets");
  assert.ok(markets, "the swapped research sheet has a Markets strip");
  assert.equal(markets.overflow, true, "the Markets strip overflows the reference viewport");
  assert.equal(markets.marked, true, "a swapped overflowing strip gets the fade attribute");
  assert.ok(markets.mask !== "none" && markets.mask !== "", "the overflow fade mask applies after the swap");
});
test("standalone term tip uses its context and extra link and closes before a swap", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  await waitFor(cdp, "document.querySelector('[data-chance-explain][data-term-drill=\"combined-chance\"]') !== null", {
    label: "slip combined-chance trigger",
  });
  const registry = JSON.parse(await client.text("/docs/terms.json"));
  const expected = registry["combined-chance"];

  const tapped = await evaluate(
    cdp,
    `(() => {
      const trigger = document.querySelector('[data-chance-explain][data-term-drill="combined-chance"]');
      if (!(trigger instanceof HTMLElement)) {
        return null;
      }
      const info = {
        contextKey: trigger.getAttribute("data-term-drill-context") || "",
        extraLabel: trigger.getAttribute("data-term-drill-link") || "",
        extraHref: trigger.getAttribute("data-term-drill-href") || "",
        path: window.location.pathname,
      };
      trigger.focus();
      trigger.click();
      return info;
    })()`,
  );
  assert.ok(tapped, "the slip page exposes a standalone term drill link");
  await waitFor(cdp, 'document.querySelector("details[data-term-tip][data-term-tip-floating]")?.open === true', {
    label: "standalone floating term tip to open",
  });
  const rendered = await evaluate(
    cdp,
    `(() => {
      const details = document.querySelector("details[data-term-tip][data-term-tip-floating]");
      const body = details?.querySelector("[data-term-tip-body]");
      if (!(details instanceof HTMLElement) || !(body instanceof HTMLElement)) {
        return null;
      }
      const context = body.querySelector("[data-term-tip-context]");
      const extra = body.querySelector("[data-term-tip-link]");
      const glossary = [...body.querySelectorAll("a[href]")].find(
        (link) => !link.hasAttribute("data-term-drill") && !link.hasAttribute("data-term-tip-link"),
      );
      const rect = body.getBoundingClientRect();
      return {
        slug: details.getAttribute("data-term-tip") || "",
        title: body.querySelector("[data-term-tip-title]")?.textContent || "",
        context: context?.textContent || "",
        extraLabel: extra?.textContent || "",
        extraHref: extra?.getAttribute("href") || "",
        glossaryHref: glossary?.getAttribute("href") || "",
        left: rect.left,
        right: rect.right,
        top: rect.top,
        bottom: rect.bottom,
        viewportWidth: window.innerWidth,
        viewportHeight: window.innerHeight,
        popoverOpen: body.matches(":popover-open"),
      };
    })()`,
  );
  assert.ok(rendered, "the standalone term tip stays in the document");
  assert.equal(rendered.slug, "combined-chance");
  assert.equal(rendered.title, expected.term);
  assert.equal(rendered.context, expected.contexts[tapped.contextKey], "the card uses the requested registry context");
  assert.equal(rendered.extraLabel, tapped.extraLabel);
  assert.equal(
    rendered.extraHref,
    `${tapped.extraHref}?from=${encodeURIComponent(tapped.path)}`,
    "the extra link keeps its destination and gains the current screen as its return path",
  );
  assert.ok(
    rendered.glossaryHref.startsWith("/docs/glossary?from=") && rendered.glossaryHref.endsWith("#term-combined-chance"),
    `the glossary link keeps the current screen as its return path, got ${rendered.glossaryHref}`,
  );
  assert.equal(rendered.popoverOpen, true, "the standalone card opens in the top layer");
  assert.ok(
    rendered.left >= 7.5 && rendered.right <= rendered.viewportWidth - 7.5,
    "the standalone card stays inside the viewport horizontally",
  );
  assert.ok(
    rendered.top >= 7.5 && rendered.bottom <= rendered.viewportHeight - 7.5,
    "the standalone card stays inside the viewport vertically",
  );

  const closed = await evaluate(
    cdp,
    `(() => {
      const close = document.querySelector("details[data-term-tip][data-term-tip-floating] [data-term-tip-close]");
      if (!(close instanceof HTMLElement)) {
        return false;
      }
      close.focus();
      close.click();
      return true;
    })()`,
  );
  assert.equal(closed, true, "the standalone card exposes a close control");
  await waitForGone(cdp, 'document.querySelector("details[data-term-tip][data-term-tip-floating]") !== null', {
    label: "floating term tip to leave the DOM",
  });

  await evaluate(
    cdp,
    `(() => {
      const trigger = document.querySelector('[data-chance-explain][data-term-drill="combined-chance"]');
      if (!(trigger instanceof HTMLElement)) {
        return false;
      }
      trigger.click();
      return true;
    })()`,
  );
  await waitFor(cdp, 'document.querySelector("details[data-term-tip][data-term-tip-floating]")?.open === true', {
    label: "floating term tip to reopen before a swap",
  });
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
    'document.querySelector("details[data-term-tip][data-term-tip-floating]") === null',
    { label: "floating term tip to close before the shell swap" },
  );
});

test("a term drill link inside an acting control leaves the tap to the control", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  const result = await evaluate(
    cdp,
    `(async () => {
      const beforePath = window.location.pathname;
      const button = document.createElement("button");
      button.type = "button";
      button.id = "acting-control-probe";
      button.textContent = "Control ";
      const link = document.createElement("a");
      link.href = "/docs/glossary#term-reference-odds";
      link.setAttribute("data-term-drill", "reference-odds");
      link.textContent = "reference price";
      let buttonClicks = 0;
      button.addEventListener("click", () => {
        buttonClicks += 1;
      });
      button.append(link);
      document.body.append(button);
      const event = new MouseEvent("click", { bubbles: true, cancelable: true, view: window });
      link.dispatchEvent(event);
      const prevented = event.defaultPrevented;
      await new Promise((resolve) => setTimeout(resolve, 200));
      const floating = document.querySelector("details[data-term-tip][data-term-tip-floating]");
      const afterPath = window.location.pathname;
      button.remove();
      return {
        beforePath,
        afterPath,
        buttonClicks,
        prevented,
        floating: floating !== null,
      };
    })()`,
    true,
  );
  assert.equal(result.afterPath, result.beforePath, "the tap leaves the page on the same path");
  assert.equal(result.buttonClicks, 1, "the acting control still receives the click");
  assert.equal(result.prevented, true, "the term drill link does not navigate");
  assert.equal(result.floating, false, "no term tip opens for the link inside the control");
});

test(
  "live status renders, survives a panel swap, and pauses and resumes with the stream",
  { timeout: 45000 },
  async () => {
    const { cdp } = chrome;
    await openScenario(cdp, "live");
    await waitFor(
      cdp,
      `(() => {
      const status = document.querySelector("#live-panel [data-live-status]");
      const resume = document.querySelector("#live-panel [data-live-resume]");
      return status instanceof HTMLElement
        && status.getAttribute("data-live-state") === "live"
        && resume instanceof HTMLElement;
    })()`,
      { label: "live status to receive the stream handshake" },
    );
    const initial = await evaluate(
      cdp,
      `(() => {
      const status = document.querySelector("#live-panel [data-live-status]");
      const resume = document.querySelector("#live-panel [data-live-resume]");
      if (!(status instanceof HTMLElement) || !(resume instanceof HTMLElement)) {
        return null;
      }
      return {
        label: (status.textContent || "").trim(),
        state: status.getAttribute("data-live-state"),
        hidden: status.hidden || status.classList.contains("hidden"),
        resumeHidden: resume.hidden || resume.classList.contains("hidden"),
        url: document.querySelector("section[data-live-url]")?.getAttribute("data-live-url") || "",
      };
    })()`,
    );
    assert.ok(initial, "the live page exposes status and resume controls");
    assert.equal(initial.label, "LIVE");
    assert.equal(initial.state, "live");
    assert.equal(initial.hidden, false);
    assert.equal(initial.resumeHidden, true);
    assert.equal(initial.url, "/live/events");

    await evaluate(cdp, 'document.querySelector("#live-panel").setAttribute("data-swap-probe", "old"); true');
    await waitForSwap(
      cdp,
      async () => {
        await evaluate(cdp, 'htmx.ajax("GET", "/live/panel", { target: "#live-panel", swap: "outerHTML" }); true');
      },
      `(() => {
      const panel = document.querySelector("#live-panel");
      const status = panel?.querySelector("[data-live-status]");
      const resume = panel?.querySelector("[data-live-resume]");
      return panel instanceof HTMLElement
        && !panel.hasAttribute("data-swap-probe")
        && status instanceof HTMLElement
        && status.getAttribute("data-live-state") === "live"
        && !status.hidden
        && resume instanceof HTMLElement
        && resume.hidden;
    })()`,
      { label: "live status to render again after the panel swap" },
    );

    await evaluate(cdp, 'window.dispatchEvent(new Event("pagehide")); true');
    await waitFor(
      cdp,
      `(() => {
      const status = document.querySelector("#live-panel [data-live-status]");
      const resume = document.querySelector("#live-panel [data-live-resume]");
      return status instanceof HTMLElement
        && status.hidden
        && resume instanceof HTMLElement
        && !resume.hidden;
    })()`,
      { label: "pagehide to pause the live stream" },
    );

    const network = captureNetwork(cdp);
    try {
      network.clear();
      await evaluate(cdp, 'document.querySelector("#live-panel [data-live-resume]").click(); true');
      await network.waitForRequest("/live/events", { label: "live stream reconnect" });
      await waitFor(
        cdp,
        `(() => {
        const status = document.querySelector("#live-panel [data-live-status]");
        const resume = document.querySelector("#live-panel [data-live-resume]");
        return status instanceof HTMLElement
          && !status.hidden
          && status.getAttribute("data-live-state") === "live"
          && resume instanceof HTMLElement
          && resume.hidden;
      })()`,
        { label: "resume to restore the live status" },
      );
    } finally {
      network.stop();
    }
  },
);

test("alive filter applies, toggles off, and persists across a live panel swap", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "live");
  await waitFor(
    cdp,
    `(() => {
      const button = document.querySelector("#live-panel [data-live-filter-alive]");
      const card = document.querySelector("#live-panel details[data-live-slip-card]");
      return button instanceof HTMLElement && card instanceof HTMLElement;
    })()`,
    { label: "live filter and slip card" },
  );
  const initial = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#live-panel [data-live-filter-alive]");
      const card = document.querySelector("#live-panel details[data-live-slip-card]");
      if (!(button instanceof HTMLElement) || !(card instanceof HTMLElement)) {
        return null;
      }
      return {
        pressed: button.getAttribute("aria-pressed"),
        hidden: card.hidden,
        state: card.getAttribute("data-live-slip-state"),
      };
    })()`,
  );
  assert.ok(initial, "the live panel exposes its filter button and a card");
  assert.equal(initial.pressed, "false");
  assert.equal(initial.hidden, false);
  assert.notEqual(initial.state, "alive", "the sandbox live card is busted so the filter hides it");

  await evaluate(cdp, 'document.querySelector("#live-panel [data-live-filter-alive]").click(); true');
  await waitFor(
    cdp,
    `(() => {
      const button = document.querySelector("#live-panel [data-live-filter-alive]");
      const card = document.querySelector("#live-panel details[data-live-slip-card]");
      return button?.getAttribute("aria-pressed") === "true"
        && card instanceof HTMLElement
        && card.hidden
        && sessionStorage.getItem("pc_live_filter_alive") === "1";
    })()`,
    { label: "alive filter to hide the busted card" },
  );

  await evaluate(cdp, 'document.querySelector("#live-panel").setAttribute("data-swap-probe", "old"); true');
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(cdp, 'htmx.ajax("GET", "/live/panel", { target: "#live-panel", swap: "outerHTML" }); true');
    },
    `(() => {
      const panel = document.querySelector("#live-panel");
      const button = panel?.querySelector("[data-live-filter-alive]");
      const card = panel?.querySelector("details[data-live-slip-card]");
      return panel instanceof HTMLElement
        && !panel.hasAttribute("data-swap-probe")
        && button?.getAttribute("aria-pressed") === "true"
        && card instanceof HTMLElement
        && card.hidden;
    })()`,
    { label: "alive filter to persist across the live panel swap" },
  );

  await evaluate(cdp, 'document.querySelector("#live-panel [data-live-filter-alive]").click(); true');
  await waitFor(
    cdp,
    `(() => {
      const button = document.querySelector("#live-panel [data-live-filter-alive]");
      const card = document.querySelector("#live-panel details[data-live-slip-card]");
      return button?.getAttribute("aria-pressed") === "false"
        && card instanceof HTMLElement
        && !card.hidden
        && sessionStorage.getItem("pc_live_filter_alive") === "0";
    })()`,
    { label: "alive filter to toggle off and reveal the card" },
  );
});

test("publish asks an open live page to refetch its panel over the stream", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "live");
  await waitFor(
    cdp,
    'document.querySelector("#live-panel [data-live-status]")?.getAttribute("data-live-state") === "live"',
    {
      label: "live stream handshake before publish",
    },
  );
  const network = captureNetwork(cdp);
  try {
    await evaluate(cdp, 'document.querySelector("#live-panel").setAttribute("data-publish-probe", "old"); true');
    await waitForSwap(
      cdp,
      async () => {
        const response = await client.request("/dev/sandbox/publish", {
          method: "POST",
          headers: { "Hx-Request": "true" },
        });
        await response.text();
        assert.equal(response.status, 204, "publish answers without a body");
      },
      `(() => {
        const panel = document.querySelector("#live-panel");
        const status = panel?.querySelector("[data-live-status]");
        return panel instanceof HTMLElement
          && !panel.hasAttribute("data-publish-probe")
          && status instanceof HTMLElement
          && status.getAttribute("data-live-state") === "live"
          && !status.hidden;
      })()`,
      { label: "live panel refetch after publish", timeoutMs: 15000 },
    );
    const request = await network.waitForRequest("/live/panel", { label: "live panel refetch request" });
    assert.equal(request.method, "GET");
    assert.equal(await evaluate(cdp, "window.location.pathname"), "/live", "publish refetches without a page reload");
  } finally {
    network.stop();
  }
});

test("a graded slip's bye frame tears down its stream into the paused state", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  await waitFor(cdp, 'document.querySelector("section[data-live-url]")?.getAttribute("data-live-url") !== null', {
    label: "open slip page live stream url",
  });

  const { selected, scenario } = await selectScenario("slip-midgame");
  await openPage(cdp, { base: sandbox.base, cookies: selected.cookies });
  const slipPath = scenario.path;
  await evaluate(
    cdp,
    `(() => {
      document.querySelector("section[data-live-mode]")?.setAttribute("data-live-mode", "true");
      return true;
    })()`,
  );
  await evaluate(cdp, 'window.dispatchEvent(new Event("pagehide")); true');
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", ${JSON.stringify(slipPath)}, {
          target: "#slip-shell",
          select: "#slip-shell",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const status = document.querySelector("#slip-panel [data-live-status]");
      const resume = document.querySelector("#slip-panel [data-live-resume]");
      return status instanceof HTMLElement && status.hidden && resume instanceof HTMLElement && !resume.hidden;
    })()`,
    { label: "graded slip panel with the paused stream controls" },
  );

  const network = captureNetwork(cdp);
  try {
    network.clear();
    await evaluate(cdp, 'document.querySelector("#slip-panel [data-live-resume]").click(); true');
    await network.waitForRequest(`${slipPath}/events`, { label: "graded slip stream reconnect" });
    await waitFor(
      cdp,
      `(() => {
        const status = document.querySelector("#slip-panel [data-live-status]");
        const resume = document.querySelector("#slip-panel [data-live-resume]");
        return status instanceof HTMLElement
          && status.hidden
          && resume instanceof HTMLElement
          && !resume.hidden
          && !resume.classList.contains("hidden");
      })()`,
      { label: "bye frame to leave the graded slip stream paused", timeoutMs: 15000 },
    );
  } finally {
    network.stop();
  }
});

test("changed live values flash after a real slip panel swap", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-midgame");
  await waitFor(cdp, 'document.querySelector("#slip-panel [data-live-key]") !== null', {
    label: "live slip values",
  });
  const chosen = await evaluate(
    cdp,
    `(() => {
      const panel = document.querySelector("#slip-panel");
      if (!(panel instanceof HTMLElement)) {
        return null;
      }
      const firstByKey = new Map();
      for (const element of panel.querySelectorAll("[data-live-key]")) {
        const key = element.getAttribute("data-live-key");
        if (key && !firstByKey.has(key) && element instanceof HTMLElement) {
          firstByKey.set(key, element);
        }
      }
      const entry = [...firstByKey.entries()].find(([, element]) => element.textContent.trim() !== "");
      if (!entry) {
        return null;
      }
      const [key, element] = entry;
      element.textContent = "stale-before-swap";
      return { key };
    })()`,
  );
  assert.ok(chosen && chosen.key, "the slip panel exposes a live value to change");

  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", window.location.pathname + "/panel", {
          target: "#slip-panel",
          swap: "outerHTML",
        }); true`,
      );
    },
    `[...document.querySelectorAll("#slip-panel [data-live-key]")].some((element) =>
      element.getAttribute("data-live-key") === ${JSON.stringify(chosen.key)}
      && element.classList.contains("live-flash"))`,
    { label: "changed live value to flash after the swap" },
  );
});

test("a live mode flip swaps the slip shell in place without reloading", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-midgame");
  await waitFor(
    cdp,
    `(() => {
      const root = document.querySelector("section[data-live-mode]");
      const panel = document.querySelector("#slip-panel");
      const shell = document.querySelector("#slip-shell");
      return root?.getAttribute("data-live-mode") === "true"
        && panel?.getAttribute("data-live-mode") === "true"
        && shell instanceof HTMLElement;
    })()`,
    { label: "live slip shell and panel" },
  );
  const slipPath = await evaluate(cdp, "window.location.pathname");
  await evaluate(
    cdp,
    `(() => {
      window.__clientBehaviorNoReload = "kept";
      document.querySelector("section[data-live-mode]")?.setAttribute("data-live-mode", "false");
      document.querySelector("#slip-shell")?.setAttribute("data-shell-probe", "old");
      return true;
    })()`,
  );
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", window.location.pathname + "/panel", {
          target: "#slip-panel",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const root = document.querySelector("section[data-live-mode]");
      const shell = document.querySelector("#slip-shell");
      return root?.getAttribute("data-live-mode") === "true"
        && shell instanceof HTMLElement
        && !shell.hasAttribute("data-shell-probe")
        && window.__clientBehaviorNoReload === "kept";
    })()`,
    { label: "live mode flip to swap the slip shell in place", timeoutMs: 15000 },
  );
  assert.equal(await evaluate(cdp, "window.location.pathname"), slipPath);
});

async function openDraftPick(cdp, { game, viewport } = {}) {
  await openScenario(cdp, "slip-draft-solo", viewport);
  await waitFor(cdp, 'window.location.pathname.startsWith("/slips/") && window.location.pathname.endsWith("/pick")', {
    label: "draft pick board",
  });
  const draftPath = await evaluate(cdp, "window.location.pathname");
  if (game) {
    await navigate(cdp, `${sandbox.base}${draftPath}?game=${encodeURIComponent(game)}`);
  }
  return draftPath;
}

test("scroll and open-state survive pick swaps", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openDraftPick(cdp, { game: "401873038", viewport: DESKTOP_VIEWPORT });
  await waitFor(
    cdp,
    `(() => {
      const detail = document.querySelector("#pick-detail");
      const slate = document.querySelector("#pick-slate");
      return detail?.querySelector("details[data-keep-open]") instanceof HTMLDetailsElement
        && slate instanceof HTMLElement
        && slate.scrollHeight > slate.clientHeight + 50;
    })()`,
    { label: "scrollable pick slate and detail disclosure sections" },
  );
  const detailBefore = await evaluate(
    cdp,
    `(() => {
      const detail = document.querySelector("#pick-detail");
      if (!(detail instanceof HTMLElement)) {
        return null;
      }
      const disclosure = detail.querySelector("details[data-keep-open]");
      if (!(disclosure instanceof HTMLDetailsElement)) {
        return null;
      }
      disclosure.open = true;
      detail.setAttribute("data-swap-probe", "old");
      return {
        url: detail.getAttribute("hx-get"),
        key: disclosure.getAttribute("data-keep-open"),
      };
    })()`,
  );
  assert.ok(
    detailBefore && detailBefore.url && detailBefore.key,
    "the pick detail exposes a refresh url and disclosure",
  );
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", ${JSON.stringify(detailBefore.url)}, {
          target: "#pick-detail",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const detail = document.querySelector("#pick-detail");
      const disclosure = detail?.querySelector(${JSON.stringify(`details[data-keep-open="${detailBefore.key}"]`)});
      return detail instanceof HTMLElement
        && !detail.hasAttribute("data-swap-probe")
        && disclosure instanceof HTMLDetailsElement
        && disclosure.open;
    })()`,
    { label: "open disclosure to survive the pick detail swap" },
  );

  const slateBefore = await evaluate(
    cdp,
    `(() => {
      const slate = document.querySelector("#pick-slate");
      if (!(slate instanceof HTMLElement)) {
        return null;
      }
      const maxScroll = Math.max(0, slate.scrollHeight - slate.clientHeight);
      const targetScroll = Math.min(200, maxScroll);
      slate.scrollTop = targetScroll;
      slate.setAttribute("data-swap-probe", "old");
      return { url: slate.getAttribute("hx-get"), targetScroll, actualScroll: slate.scrollTop };
    })()`,
  );
  assert.ok(slateBefore && slateBefore.url, "the pick slate exposes a refresh url");
  assert.ok(
    slateBefore.targetScroll > 50,
    `the pick slate pane is tall enough to scroll, got ${slateBefore.targetScroll}`,
  );
  assert.equal(slateBefore.actualScroll, slateBefore.targetScroll);

  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", ${JSON.stringify(slateBefore.url)}, {
          target: "#pick-slate",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const slate = document.querySelector("#pick-slate");
      return slate instanceof HTMLElement
        && !slate.hasAttribute("data-swap-probe")
        && Math.abs(slate.scrollTop - ${slateBefore.targetScroll}) <= 1;
    })()`,
    { label: "pane scroll to survive the pick slate swap" },
  );
});

test("optimistic pick applies immediately and reverts on rejection", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openDraftPick(cdp, { game: "401873038" });
  const setup = await evaluate(
    cdp,
    `(() => {
      if (!window.__origXhrSend) {
        window.__origXhrSend = XMLHttpRequest.prototype.send;
        XMLHttpRequest.prototype.send = function (...args) {
          const delay = window.__delayXhrMs || 0;
          if (delay > 0) {
            setTimeout(() => window.__origXhrSend.apply(this, args), delay);
            return;
          }
          return window.__origXhrSend.apply(this, args);
        };
      }
      for (const form of document.querySelectorAll("form[hx-post]")) {
        const action = form.getAttribute("hx-post") || "";
        if (!/^\\/slips\\/\\d+\\/legs$/.test(action)) {
          continue;
        }
        const cell = form.querySelector("button.ui-ticket-cell, button.ui-market-btn");
        if (!(cell instanceof HTMLButtonElement)) {
          continue;
        }
        if (cell.classList.contains("ui-ticket-cell--picked") || cell.classList.contains("ui-market-btn--picked")) {
          continue;
        }
        const oddsInput = form.querySelector('input[name="odds"]');
        if (!(oddsInput instanceof HTMLInputElement)) {
          continue;
        }
        window.__optimisticForm = form;
        window.__optimisticCell = cell;
        window.__optimisticOdds = oddsInput;
        window.__delayXhrMs = 600;
        const oddsBefore = oddsInput.value;
        oddsInput.value = "not-a-number";
        return {
          oddsBefore,
          className: cell.className,
          pressed: cell.getAttribute("aria-pressed"),
          busy: cell.getAttribute("aria-busy"),
        };
      }
      return null;
    })()`,
  );
  assert.ok(setup, "the pick detail exposes an unpicked leg cell");
  assert.equal(await evaluate(cdp, "window.__optimisticCell.click(); true"), true);

  await waitFor(
    cdp,
    `(() => {
      const cell = window.__optimisticCell;
      return cell instanceof HTMLElement
        && (cell.classList.contains("ui-ticket-cell--picked") || cell.classList.contains("ui-market-btn--picked"))
        && cell.getAttribute("aria-busy") === "true"
        && cell.disabled;
    })()`,
    { label: "optimistic pick state before the response lands" },
  );

  await waitFor(
    cdp,
    `(() => {
      const cell = window.__optimisticCell;
      return cell instanceof HTMLElement
        && cell.className === ${JSON.stringify(setup.className)}
        && cell.getAttribute("aria-pressed") === ${JSON.stringify(setup.pressed)}
        && cell.getAttribute("aria-busy") === ${JSON.stringify(setup.busy)}
        && !cell.disabled
        && cell.querySelector("[data-optimistic-check]") === null;
    })()`,
    { label: "optimistic pick to revert after the rejected request" },
  );
  await evaluate(
    cdp,
    `(() => {
      window.__delayXhrMs = 0;
      window.__optimisticOdds.value = ${JSON.stringify(setup.oddsBefore)};
      return true;
    })()`,
  );
});

test("adding a pick pulses the dock", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openDraftPick(cdp, { game: "401873038" });
  await waitFor(cdp, 'document.querySelector("#pick-dock")?.getAttribute("data-dock-picked") !== null', {
    label: "pick dock picked count",
  });
  const beforePicked = await evaluate(
    cdp,
    'Number.parseInt(document.querySelector("#pick-dock").getAttribute("data-dock-picked") || "0", 10)',
  );
  const clicked = await evaluate(
    cdp,
    `(() => {
      for (const form of document.querySelectorAll("form[hx-post]")) {
        const action = form.getAttribute("hx-post") || "";
        if (!/^\\/slips\\/\\d+\\/legs$/.test(action)) {
          continue;
        }
        const cell = form.querySelector("button.ui-ticket-cell, button.ui-market-btn");
        if (!(cell instanceof HTMLButtonElement)) {
          continue;
        }
        if (cell.classList.contains("ui-ticket-cell--picked") || cell.classList.contains("ui-market-btn--picked")) {
          continue;
        }
        cell.click();
        return true;
      }
      return false;
    })()`,
  );
  assert.equal(clicked, true, "the pick detail exposes an unpicked leg cell to add");
  await waitFor(
    cdp,
    `(() => {
      const dock = document.querySelector("#pick-dock");
      if (!(dock instanceof HTMLElement)) {
        return false;
      }
      const picked = Number.parseInt(dock.getAttribute("data-dock-picked") || "0", 10);
      return picked > ${beforePicked} && dock.classList.contains("ui-confirm-pulse");
    })()`,
    { label: "dock pulse after adding a pick" },
  );
});

test("stake chips sync the dock and tray payout", { timeout: 45000 }, async () => {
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
  await waitFor(
    cdp,
    `document.querySelector("#pick-tray-sheet [data-payout-stake]") !== null
      && document.querySelector("#pick-dock [data-payout]") !== null`,
    { label: "dock and tray payout containers" },
  );

  await evaluate(cdp, 'document.querySelector("#pick-tray-sheet [data-payout-stake=\\"25\\"]").click(); true');
  await waitFor(
    cdp,
    `(() => {
      const tray = document.querySelector("#pick-tray-sheet [data-payout]");
      const dock = document.querySelector("#pick-dock [data-payout]");
      if (!(tray instanceof HTMLElement) || !(dock instanceof HTMLElement)) {
        return false;
      }
      const trayLabel = tray.querySelector("[data-payout-label]")?.textContent?.trim();
      const dockLabel = dock.querySelector("[data-payout-label]")?.textContent?.trim();
      const trayProfit = tray.querySelector("[data-payout-profit]")?.textContent?.trim();
      const dockProfit = dock.querySelector("[data-payout-profit]")?.textContent?.trim();
      return trayLabel === "$25"
        && dockLabel === "$25"
        && trayProfit !== ""
        && trayProfit === dockProfit
        && sessionStorage.getItem("pc_preview_stake") === "25";
    })()`,
    { label: "stake chip to update the tray and dock payout" },
  );

  const dockURL = await evaluate(
    cdp,
    'document.querySelector("#pick-dock").setAttribute("data-swap-probe", "old"), document.querySelector("#pick-dock").getAttribute("hx-get")',
  );
  assert.ok(dockURL, "the dock exposes its refresh url");
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", ${JSON.stringify(dockURL)}, {
          target: "#pick-dock",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const dock = document.querySelector("#pick-dock");
      const label = dock?.querySelector("[data-payout-label]");
      return dock instanceof HTMLElement
        && !dock.hasAttribute("data-swap-probe")
        && label?.textContent?.trim() === "$25";
    })()`,
    { label: "saved stake to restore after the dock swap" },
  );
});

test("slip chart scrub readout tracks the pointer and clears on release", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-midgame");
  await waitFor(
    cdp,
    `(() => {
      const chart = document.querySelector("[data-slip-chart]");
      const svg = chart?.querySelector("svg");
      return chart instanceof HTMLElement
        && chart.getAttribute("data-chart-points") !== null
        && svg instanceof SVGSVGElement
        && svg.getBoundingClientRect().width > 0;
    })()`,
    { label: "slip hit-chance chart with scrub points" },
  );

  const scrub = await evaluate(
    cdp,
    `(() => {
      const chart = document.querySelector("[data-slip-chart]");
      const svg = chart?.querySelector("svg");
      if (!(chart instanceof HTMLElement) || !(svg instanceof SVGSVGElement)) {
        return null;
      }
      const points = JSON.parse(chart.getAttribute("data-chart-points") || "[]");
      if (points.length < 2) {
        return null;
      }
      const rect = svg.getBoundingClientRect();
      const pointerX = (point) => rect.left + (point.x / 320) * rect.width;
      const expected = (point) => {
        const timeOrClock = point.clockLabel || point.timeLabel || "";
        const chance = point.deltaPct
          ? String(point.probPct) + "% (" + point.deltaPct + ")"
          : String(point.probPct) + "%";
        return [timeOrClock, chance, point.eventNote]
          .filter(Boolean)
          .join(" " + String.fromCharCode(183) + " ");
      };
      const readout = () => chart.querySelector("[data-chart-readout]")?.textContent || "";
      const first = points[0];
      const last = points[points.length - 1];
      const fire = (type, point, pointerId) => {
        svg.dispatchEvent(new PointerEvent(type, {
          bubbles: true,
          cancelable: true,
          pointerId,
          pointerType: "mouse",
          clientX: pointerX(point),
          clientY: rect.top + rect.height / 2,
        }));
      };
      fire("pointerdown", first, 7);
      const down = {
        readout: readout(),
        hidden: chart.querySelector("[data-chart-scrub]")?.hasAttribute("hidden") ?? true,
        x1: chart.querySelector("[data-chart-scrub-line]")?.getAttribute("x1") || "",
        cx: chart.querySelector("[data-chart-scrub-dot]")?.getAttribute("cx") || "",
        expected: expected(first),
      };
      fire("pointermove", last, 7);
      const moved = {
        readout: readout(),
        expected: expected(last),
      };
      fire("pointerup", last, 7);
      const up = {
        readout: readout(),
        hidden: chart.querySelector("[data-chart-scrub]")?.hasAttribute("hidden") ?? false,
      };
      return { down, moved, up };
    })()`,
  );
  assert.ok(scrub, "the slip chart exposes at least two scrub points");
  assert.equal(scrub.down.hidden, false, "pointerdown reveals the scrub overlay");
  assert.equal(scrub.down.readout, scrub.down.expected, "pointerdown renders the nearest point readout");
  assert.equal(scrub.down.x1, scrub.down.cx, "the scrub line and dot share the point x");
  assert.equal(scrub.moved.readout, scrub.moved.expected, "pointermove updates the readout to the last point");
  assert.notEqual(scrub.moved.readout, scrub.down.readout, "pointermove changes the readout");
  assert.equal(scrub.up.hidden, true, "pointerup hides the scrub overlay");
  assert.equal(scrub.up.readout, "", "pointerup clears the readout");
});

test("slip chart leg overlay survives a slip panel swap", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-midgame");
  await waitFor(
    cdp,
    `(() => {
      const chart = document.querySelector("[data-slip-chart]");
      const toggle = chart?.querySelector('[data-chart-toggle-leg]:not([data-chart-toggle-leg=""])');
      const legID = toggle?.getAttribute("data-chart-toggle-leg") || "";
      return chart instanceof HTMLElement
        && toggle instanceof HTMLElement
        && legID !== ""
        && chart.querySelector('[data-overlay-leg="' + CSS.escape(legID) + '"]') !== null;
    })()`,
    { label: "slip chart leg overlay toggle" },
  );
  const chosen = await evaluate(
    cdp,
    `(() => {
      const chart = document.querySelector("[data-slip-chart]");
      const toggle = chart?.querySelector('[data-chart-toggle-leg]:not([data-chart-toggle-leg=""])');
      if (!(toggle instanceof HTMLElement)) {
        return null;
      }
      const legID = toggle.getAttribute("data-chart-toggle-leg") || "";
      toggle.click();
      return { legID };
    })()`,
  );
  assert.ok(chosen && chosen.legID, "the slip chart exposes a selectable leg");

  const overlayActive = `(() => {
    const chart = document.querySelector("[data-slip-chart]");
    if (!(chart instanceof HTMLElement)) {
      return false;
    }
    const legID = ${JSON.stringify(chosen.legID)};
    const auto = chart.querySelector('[data-chart-mode="auto"]');
    const overlay = chart.querySelector('[data-chart-mode="overlay"]');
    const leg = chart.querySelector('[data-overlay-leg="' + CSS.escape(legID) + '"]');
    const legend = chart.querySelector("[data-chart-legend]");
    const label = chart.querySelector("[data-chart-legend-label]");
    const yMax = chart.querySelector("[data-chart-ymax]");
    const pressed = chart.querySelector('[data-chart-toggle-leg="' + CSS.escape(legID) + '"]');
    return auto?.hasAttribute("hidden") === true
      && overlay?.hasAttribute("hidden") === false
      && leg?.hasAttribute("hidden") === false
      && legend instanceof HTMLElement
      && !legend.classList.contains("hidden")
      && (label?.textContent || "").trim() !== ""
      && yMax?.textContent === "0" + String.fromCharCode(8211) + "100%"
      && pressed?.getAttribute("aria-pressed") === "true";
  })()`;
  await waitFor(cdp, overlayActive, { label: "selected leg overlay to show" });

  await evaluate(cdp, 'document.querySelector("#slip-panel").setAttribute("data-swap-probe", "old"); true');
  await waitForSwap(
    cdp,
    async () => {
      await evaluate(
        cdp,
        `htmx.ajax("GET", window.location.pathname + "/panel", {
          target: "#slip-panel",
          swap: "outerHTML",
        }); true`,
      );
    },
    `(() => {
      const panel = document.querySelector("#slip-panel");
      return panel instanceof HTMLElement
        && !panel.hasAttribute("data-swap-probe")
        && panel.querySelector("[data-slip-chart]") !== null;
    })()`,
    { label: "slip panel to swap with a fresh chart" },
  );
  await waitFor(cdp, overlayActive, { label: "selected leg overlay to restore after the swap" });
});

test("Record Book chart points inspect and close on focus change and Escape", { timeout: 60000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "record");
  await waitFor(
    cdp,
    `(() => {
      const point = document.querySelector('[data-record-chart] [data-chart-point][data-href^="/"]');
      const chart = point?.closest("[data-record-chart]");
      return point instanceof Element
        && chart instanceof HTMLElement
        && chart.querySelector("[data-chart-popover]") instanceof HTMLElement;
    })()`,
    { label: "Record Book chart point with a popover" },
  );

  const pointInfo = await evaluate(
    cdp,
    `(() => {
      const point = document.querySelector('[data-record-chart] [data-chart-point][data-href^="/"]');
      const chart = point?.closest("[data-record-chart]");
      if (!(point instanceof Element) || !(chart instanceof HTMLElement)) {
        return null;
      }
      window.__recordPoint = point;
      window.__recordChart = chart;
      point.scrollIntoView({ block: "center" });
      return {
        title: (point.getAttribute("data-title") || "").trim(),
        subtitle: (point.getAttribute("data-subtitle") || "").trim(),
        href: (point.getAttribute("data-href") || "").trim(),
        chartWidth: chart.getBoundingClientRect().width,
      };
    })()`,
  );
  assert.ok(pointInfo && pointInfo.title && pointInfo.href, "the Record Book point exposes title and link metadata");

  const clicked = await evaluate(
    cdp,
    `(() => {
      const point = window.__recordPoint;
      if (!(point instanceof Element)) {
        return false;
      }
      point.dispatchEvent(new MouseEvent("click", { bubbles: true, cancelable: true, view: window }));
      return true;
    })()`,
  );
  assert.equal(clicked, true, "the chart point accepts a tap");
  await waitFor(
    cdp,
    `(() => {
      const chart = window.__recordChart;
      const point = window.__recordPoint;
      const popover = chart?.querySelector("[data-chart-popover]");
      return chart instanceof HTMLElement
        && point instanceof Element
        && popover instanceof HTMLElement
        && !popover.hidden
        && point.classList.contains("is-active")
        && point.getAttribute("aria-expanded") === "true";
    })()`,
    { label: "tap to pin the Record Book point inspector" },
  );
  const opened = await evaluate(
    cdp,
    `(() => {
      const chart = window.__recordChart;
      const point = window.__recordPoint;
      const popover = chart?.querySelector("[data-chart-popover]");
      if (!(chart instanceof HTMLElement) || !(point instanceof Element) || !(popover instanceof HTMLElement)) {
        return null;
      }
      const link = popover.querySelector("a");
      return {
        paragraphs: [...popover.querySelectorAll("p")].map((el) => (el.textContent || "").trim()),
        linkText: (link?.textContent || "").trim(),
        linkHref: link?.getAttribute("href") || "",
        left: popover.style.left,
        top: popover.style.top,
      };
    })()`,
  );
  assert.ok(opened, "the pinned point renders its inspector");
  assert.equal(opened.paragraphs[0], pointInfo.title, "the inspector shows the point title");
  if (pointInfo.subtitle) {
    assert.ok(opened.paragraphs.includes(pointInfo.subtitle), "the inspector shows the point subtitle");
  }
  assert.equal(opened.linkHref, pointInfo.href, "the inspector links to the point's slip");
  assert.equal(opened.linkText, `View \u2192`, "the inspector link labels the drill-down");
  const left = Number.parseFloat(opened.left);
  const top = Number.parseFloat(opened.top);
  assert.ok(left >= 8 && left <= pointInfo.chartWidth - 8, `inspector left ${opened.left} stays across the chart`);
  assert.ok(top >= 8, `inspector top ${opened.top} stays below the chart edge`);

  await evaluate(
    cdp,
    `(() => {
      const outside = document.createElement("button");
      outside.id = "record-chart-pinned-outside";
      outside.textContent = "outside";
      document.body.append(outside);
      window.__recordPinnedOutside = outside;
      outside.focus();
      return true;
    })()`,
  );
  const stayedPinned = await evaluate(
    cdp,
    `(() => {
      const popover = window.__recordChart?.querySelector("[data-chart-popover]");
      const visible = popover instanceof HTMLElement && !popover.hidden;
      window.__recordPinnedOutside?.remove();
      window.__recordPoint?.focus();
      return visible;
    })()`,
  );
  assert.equal(stayedPinned, true, "a pinned inspector survives leaving the chart");

  await press(cdp, "Escape");
  await waitFor(
    cdp,
    `(() => {
      const chart = window.__recordChart;
      const point = window.__recordPoint;
      const popover = chart?.querySelector("[data-chart-popover]");
      return popover instanceof HTMLElement
        && popover.hidden
        && !point?.classList.contains("is-active")
        && point?.getAttribute("aria-expanded") === "false"
        && document.activeElement === point;
    })()`,
    { label: "Escape to close the inspector and restore focus to the point" },
  );

  const focusChange = await evaluate(
    cdp,
    `(() => {
      const point = window.__recordPoint;
      const chart = window.__recordChart;
      if (!(point instanceof Element) || !(chart instanceof HTMLElement)) {
        return null;
      }
      const outside = document.createElement("button");
      document.body.append(outside);
      point.dispatchEvent(new FocusEvent("focusin", { bubbles: true }));
      const popover = chart.querySelector("[data-chart-popover]");
      const opened = popover instanceof HTMLElement && !popover.hidden;
      point.dispatchEvent(new FocusEvent("focusout", { bubbles: true, relatedTarget: outside }));
      const closed = popover instanceof HTMLElement
        && popover.hidden
        && !point.classList.contains("is-active")
        && point.getAttribute("aria-expanded") === "false";
      outside.remove();
      return { opened, closed };
    })()`,
  );
  assert.ok(focusChange && focusChange.opened, "focus opens an unpinned Record Book inspector");
  assert.equal(focusChange.closed, true, "focus leaving the chart closes an unpinned inspector");
});

test(
  "research player chart initializes scroll, overlay state, and toggles on load and after a swap",
  { timeout: 45000 },
  async () => {
    const { cdp } = chrome;
    await openScenario(cdp, "research-crowded");
    await waitFor(
      cdp,
      `(() => {
      const card = document.querySelector("#research-player [data-player-chart-card]");
      const scroll = card?.querySelector("[data-player-chart-scroll]");
      const toggle = [...(card?.querySelectorAll("[data-overlay-toggle]") || [])].find(
        (el) => el instanceof HTMLButtonElement && !el.disabled && el.getAttribute("aria-pressed") === "false"
      );
      const key = toggle?.getAttribute("data-overlay-toggle") || "";
      return card instanceof HTMLElement
        && scroll instanceof HTMLElement
        && scroll.getAttribute("data-scroll-ready") === "true"
        && toggle instanceof HTMLElement
        && key !== ""
        && card.querySelector('[data-overlay-series="' + CSS.escape(key) + '"]') !== null;
    })()`,
      { label: "initialized research player chart with an overlay toggle" },
    );

    const overlayActive = (key) => `(() => {
    const card = document.querySelector("#research-player [data-player-chart-card]");
    if (!(card instanceof HTMLElement)) {
      return false;
    }
    const toggleKey = ${JSON.stringify(key)};
    const toggle = card.querySelector('[data-overlay-toggle="' + CSS.escape(toggleKey) + '"]');
    const series = [...card.querySelectorAll("[data-overlay-series]")];
    const active = series.filter((el) => el.getAttribute("data-overlay-series") === toggleKey);
    const inactive = series.filter((el) => el.getAttribute("data-overlay-series") !== toggleKey);
    return card.getAttribute("data-active-overlay") === toggleKey
      && active.length > 0
      && active.every((el) => !el.hasAttribute("hidden"))
      && inactive.every((el) => el.hasAttribute("hidden"))
      && toggle?.getAttribute("aria-pressed") === "true";
  })()`;

    const chosen = await evaluate(
      cdp,
      `(() => {
      const card = document.querySelector("#research-player [data-player-chart-card]");
      const toggle = [...(card?.querySelectorAll("[data-overlay-toggle]") || [])].find(
        (el) => el instanceof HTMLButtonElement && !el.disabled && el.getAttribute("aria-pressed") === "false"
      );
      if (!(card instanceof HTMLElement) || !(toggle instanceof HTMLElement)) {
        return null;
      }
      const key = toggle.getAttribute("data-overlay-toggle") || "";
      toggle.click();
      return { key };
    })()`,
    );
    assert.ok(chosen && chosen.key, "the player chart exposes an overlay toggle");
    await waitFor(cdp, overlayActive(chosen.key), { label: "overlay toggle to reveal the correlated series" });

    await waitForSwap(
      cdp,
      async () => {
        const tapped = await evaluate(
          cdp,
          `(() => {
          const link = document.querySelector('#research-player a[hx-target="#research-player"][hx-get*="window=l10"]');
          if (!(link instanceof HTMLElement)) {
            return false;
          }
          link.click();
          return true;
        })()`,
        );
        assert.equal(tapped, true, "the research sheet exposes a window toggle to swap");
      },
      `(() => {
      const card = document.querySelector("#research-player [data-player-chart-card]");
      const scroll = card?.querySelector("[data-player-chart-scroll]");
      return card instanceof HTMLElement
        && scroll instanceof HTMLElement
        && scroll.getAttribute("data-scroll-ready") === "true"
        && card.getAttribute("data-active-overlay") === ""
        && card.querySelectorAll("[data-overlay-series]").length > 0;
    })()`,
      { label: "swapped research chart to initialize" },
    );

    const swapped = await evaluate(
      cdp,
      `(() => {
      const card = document.querySelector("#research-player [data-player-chart-card]");
      const toggle = [...(card?.querySelectorAll("[data-overlay-toggle]") || [])].find(
        (el) => el instanceof HTMLButtonElement && !el.disabled && el.getAttribute("aria-pressed") === "false"
      );
      if (!(card instanceof HTMLElement) || !(toggle instanceof HTMLElement)) {
        return null;
      }
      const key = toggle.getAttribute("data-overlay-toggle") || "";
      toggle.click();
      return { key };
    })()`,
    );
    assert.ok(swapped && swapped.key, "the swapped player chart exposes an overlay toggle");
    await waitFor(cdp, overlayActive(swapped.key), { label: "overlay toggle to work on the swapped chart" });
  },
);

test("theme picker updates data-theme, theme color, and the cookie", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  const { scenario } = await openScenario(cdp, "profile");
  await waitFor(cdp, 'document.querySelectorAll("[data-theme-option]").length > 0', {
    label: "profile theme picker",
  });
  const options = await evaluate(
    cdp,
    `[...document.querySelectorAll("[data-theme-option]")]
      .filter((el) => !el.hasAttribute("data-holiday-option"))
      .map((el) => el.getAttribute("data-theme-option"))`,
  );
  assert.deepEqual(
    options,
    themeCatalog.map((theme) => theme.id),
  );

  const cycle = themeCatalog.length > 1 ? [themeCatalog[1], themeCatalog[0], ...themeCatalog.slice(2)] : themeCatalog;
  for (const theme of cycle) {
    const selected = await evaluate(
      cdp,
      `(() => {
        const input = document.querySelector('input[data-theme-option="${theme.id}"]');
        if (!(input instanceof HTMLInputElement)) {
          return false;
        }
        input.click();
        return true;
      })()`,
    );
    assert.equal(selected, true, `profile theme picker exposes ${theme.id}`);
    await waitFor(
      cdp,
      `(() => {
        const color = document.querySelector('meta[name="theme-color"]');
        const input = document.querySelector('input[data-theme-option="${theme.id}"]');
        return document.documentElement.dataset.theme === ${JSON.stringify(theme.id)}
          && color?.getAttribute("content") === ${JSON.stringify(theme.themeColor)}
          && input instanceof HTMLInputElement
          && input.checked;
      })()`,
      { label: `theme ${theme.id} to apply` },
    );
    const applied = await evaluate(
      cdp,
      `(() => {
        const scheme = document.querySelector('meta[name="color-scheme"]');
        const color = document.querySelector('meta[name="theme-color"]');
        return {
          cookie: document.cookie,
          theme: document.documentElement.dataset.theme,
          scheme: scheme?.getAttribute("content") ?? "",
          color: color?.getAttribute("content") ?? "",
        };
      })()`,
    );
    assert.equal(applied.theme, theme.id);
    assert.equal(applied.scheme, theme.colorScheme);
    assert.equal(applied.color, theme.themeColor);
    assert.match(applied.cookie, new RegExp(`(?:^|; )pc_theme=${theme.id}(?:;|$)`));
  }

  const last = cycle[cycle.length - 1];
  await navigate(cdp, `${sandbox.base}${scenario.path}`);
  const persisted = await evaluate(
    cdp,
    `(() => {
      const scheme = document.querySelector('meta[name="color-scheme"]');
      const color = document.querySelector('meta[name="theme-color"]');
      return {
        cookie: document.cookie,
        theme: document.documentElement.dataset.theme,
        scheme: scheme?.getAttribute("content") ?? "",
        color: color?.getAttribute("content") ?? "",
      };
    })()`,
  );
  assert.equal(persisted.theme, last.id);
  assert.equal(persisted.scheme, last.colorScheme);
  assert.equal(persisted.color, last.themeColor);
  assert.match(persisted.cookie, new RegExp(`(?:^|; )pc_theme=${last.id}(?:;|$)`));
});

test("share sheet copies the link and reports feedback", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  await waitFor(cdp, 'document.querySelector("[data-share-open]") !== null', {
    label: "slip share trigger",
  });
  const opened = await evaluate(
    cdp,
    `(() => {
      const trigger = document.querySelector("[data-share-open]");
      if (!(trigger instanceof HTMLElement)) {
        return false;
      }
      trigger.click();
      return true;
    })()`,
  );
  assert.equal(opened, true);
  await waitFor(cdp, 'document.querySelector("#slip-share-dialog")?.open === true', {
    label: "share sheet to open",
  });
  const expected = await evaluate(
    cdp,
    `(() => {
      Object.defineProperty(navigator, "share", { value: undefined, configurable: true });
      const button = document.querySelector("#slip-share-dialog [data-share-copy-link]");
      const raw = button?.getAttribute("data-share-url") || "";
      return raw ? new URL(raw, location.origin).href : "";
    })()`,
  );
  assert.ok(expected, "share sheet copy button carries the slip URL");
  await grantClipboard(cdp, sandbox.base);
  const copied = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#slip-share-dialog [data-share-copy-link]");
      if (!(button instanceof HTMLElement)) {
        return false;
      }
      button.focus();
      button.click();
      return true;
    })()`,
  );
  assert.equal(copied, true);
  await waitFor(
    cdp,
    `(() => {
      const feedback = document.querySelector("#slip-share-dialog [data-share-feedback]");
      return feedback instanceof HTMLElement
        && !feedback.classList.contains("hidden")
        && feedback.textContent === "Link copied to clipboard.";
    })()`,
    { label: "share copy feedback" },
  );
  const clipboard = await evaluate(cdp, "navigator.clipboard.readText()", true);
  assert.equal(clipboard, expected);
  const label = await evaluate(
    cdp,
    'document.querySelector("#slip-share-dialog [data-share-copy-link]")?.textContent?.trim()',
  );
  assert.equal(label, "Link copied");
});

test("bankroll settings previews sync as the form changes", { timeout: 45000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "bankroll");
  await waitFor(cdp, 'document.querySelector("[data-bankroll-settings-form]") !== null', {
    label: "bankroll settings form",
  });
  await fill(cdp, 'form[hx-post="/bankroll/entries"] input[name="amount"]', "100");
  await waitForSwap(
    cdp,
    async () => {
      const submitted = await evaluate(
        cdp,
        `(() => {
          const button = document.querySelector('form[hx-post="/bankroll/entries"] button[type="submit"]');
          if (!(button instanceof HTMLElement)) {
            return false;
          }
          button.click();
          return true;
        })()`,
      );
      assert.equal(submitted, true, "bankroll entry form exposes a submit button");
    },
    `document.querySelector("[data-bankroll-settings-form]")?.dataset.available === "100.00"`,
    { label: "bankroll deposit swap" },
  );

  const initial = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const preview = form?.querySelector("[data-horizon-preview]");
      return {
        available: form?.dataset.available ?? "",
        horizon: preview?.textContent?.trim() ?? "",
        baseUnit: form?.querySelector('input[name="base_unit_pct"]')?.value ?? "",
      };
    })()`,
  );
  assert.deepEqual(initial, {
    available: "100.00",
    horizon: "$50/bet · $100/wk to last 1 wk",
    baseUnit: "5",
  });

  const sizing = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const preset = form?.querySelector('[data-base-unit-preset="10"]');
      if (!(preset instanceof HTMLElement)) {
        return false;
      }
      preset.click();
      const horizon = form?.querySelector('input[name="sizing_mode"][value="horizon"]');
      if (!(horizon instanceof HTMLInputElement)) {
        return false;
      }
      horizon.click();
      return true;
    })()`,
  );
  assert.equal(sizing, true);
  await waitFor(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const kelly = form?.querySelector('[data-sizing-panel="kelly"]');
      const horizon = form?.querySelector('[data-sizing-panel="horizon"]');
      const input = form?.querySelector('input[name="base_unit_pct"]');
      const chosen = form?.querySelector('[data-base-unit-preset="10"]');
      const other = form?.querySelector('[data-base-unit-preset="5"]');
      return input instanceof HTMLInputElement
        && input.value === "10"
        && chosen instanceof HTMLElement
        && chosen.getAttribute("aria-pressed") === "true"
        && other instanceof HTMLElement
        && other.getAttribute("aria-pressed") === "false"
        && kelly instanceof HTMLElement
        && kelly.hidden === true
        && horizon instanceof HTMLElement
        && horizon.hidden === false;
    })()`,
    { label: "sizing preset and mode panels to sync" },
  );
  const samples = await evaluate(
    cdp,
    `[...document.querySelectorAll("[data-bankroll-settings-form] [data-kelly-sample]")].map((row) => ({
      odds: row.getAttribute("data-odds"),
      amount: row.querySelector("[data-kelly-sample-amount]")?.textContent?.trim() ?? "",
    }))`,
  );
  assert.deepEqual(samples, [
    { odds: "200", amount: "$7 · 0.7u" },
    { odds: "500", amount: "$4.50 · 0.45u" },
    { odds: "1200", amount: "$3 · 0.3u" },
  ]);

  const weeksLeft = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const month = form?.querySelector('input[name="horizon_period"][value="month"]');
      if (!(month instanceof HTMLInputElement)) {
        return 0;
      }
      month.click();
      return Number.parseInt(form?.dataset.weeksLeftMonth || "1", 10) || 1;
    })()`,
  );
  await waitFor(
    cdp,
    `document.querySelector("[data-bankroll-settings-form] [data-horizon-preview]")?.textContent?.includes("to last ${weeksLeft} ${weeksLeft === 1 ? "wk" : "wks"}") === true`,
    { label: "horizon period preview to sync" },
  );
  const monthPreview = await evaluate(
    cdp,
    'document.querySelector("[data-bankroll-settings-form] [data-horizon-preview]")?.textContent?.trim() ?? ""',
  );
  assert.notEqual(monthPreview, initial.horizon);
  await fill(cdp, '[data-bankroll-settings-form] input[name="bets_per_week"]', "4");
  const betsPreview = await evaluate(
    cdp,
    'document.querySelector("[data-bankroll-settings-form] [data-horizon-preview]")?.textContent?.trim() ?? ""',
  );
  assert.notEqual(betsPreview, monthPreview);
  assert.match(betsPreview, new RegExp(`to last ${weeksLeft} ${weeksLeft === 1 ? "wk" : "wks"}$`));

  const limitPrepared = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      if (!(form instanceof HTMLElement)) {
        return false;
      }
      form.dataset.limitUsedWeekSpend = "8";
      const period = form.querySelector('input[name="limit_period"][value="week"]');
      const kind = form.querySelector('input[name="limit_kind"][value="spend"]');
      if (!(period instanceof HTMLInputElement) || !(kind instanceof HTMLInputElement)) {
        return false;
      }
      period.click();
      kind.click();
      return true;
    })()`,
  );
  assert.equal(limitPrepared, true);
  await fill(cdp, '[data-bankroll-settings-form] input[name="limit_amount"]', "10");
  await waitFor(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const summary = form?.querySelector("[data-limit-summary]");
      const headline = form?.querySelector("[data-limit-headline]");
      const bar = form?.querySelector("[data-limit-bar]");
      const track = form?.querySelector("[data-limit-bar-track]");
      return summary?.textContent?.trim() === "$8 of $10 weekly spend limit"
        && headline instanceof HTMLElement
        && !headline.classList.contains("hidden")
        && headline.textContent?.trim() === "Heads up: that's 80% of your weekly spend limit ($8 of $10)."
        && bar instanceof HTMLElement
        && Math.abs(Number.parseFloat(bar.style.width) - 80) < 0.05
        && bar.className.includes("bg-warning")
        && track?.getAttribute("aria-valuenow") === "80";
    })()`,
    { label: "near-limit preview to sync" },
  );
  await fill(cdp, '[data-bankroll-settings-form] input[name="limit_amount"]', "5");
  await waitFor(
    cdp,
    `(() => {
      const form = document.querySelector("[data-bankroll-settings-form]");
      const summary = form?.querySelector("[data-limit-summary]");
      const headline = form?.querySelector("[data-limit-headline]");
      const bar = form?.querySelector("[data-limit-bar]");
      const track = form?.querySelector("[data-limit-bar-track]");
      return summary?.textContent?.trim() === "$8 of $5 weekly spend limit"
        && headline instanceof HTMLElement
        && !headline.classList.contains("hidden")
        && headline.textContent?.trim() === "Heads up: that's $3 past your weekly spend limit ($8 of $5)."
        && bar instanceof HTMLElement
        && Math.abs(Number.parseFloat(bar.style.width) - 100) < 0.05
        && bar.className.includes("bg-danger")
        && track?.getAttribute("aria-valuenow") === "100";
    })()`,
    { label: "over-limit preview to sync" },
  );
});

test("slip play mode tiles update the hidden input, pressed state, and Versus panel", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "slip-open");
  await navigate(cdp, `${sandbox.base}/slips/new`);
  await waitFor(cdp, `document.querySelector('[data-slip-create-form] [data-slip-play-mode-btn="versus"]') !== null`, {
    label: "slip create play mode tiles",
  });

  const initial = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-slip-create-form]");
      const input = form?.querySelector("[data-slip-play-mode-input]");
      const coop = form?.querySelector('[data-slip-play-mode-btn="coop"]');
      const versus = form?.querySelector('[data-slip-play-mode-btn="versus"]');
      const panel = form?.querySelector("[data-slip-versus-panel]");
      return {
        input: input?.value ?? "",
        coop: coop?.getAttribute("aria-pressed") ?? "",
        versus: versus?.getAttribute("aria-pressed") ?? "",
        panelHidden: panel?.hidden ?? null,
        coopClass: coop?.className ?? "",
        versusClass: versus?.className ?? "",
      };
    })()`,
  );
  assert.deepEqual(initial, {
    input: "coop",
    coop: "true",
    versus: "false",
    panelHidden: true,
    coopClass: "ui-mode-tile",
    versusClass: "ui-mode-tile",
  });

  const clicked = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector('[data-slip-play-mode-btn="versus"]');
      if (!(button instanceof HTMLElement)) {
        return false;
      }
      button.click();
      return true;
    })()`,
  );
  assert.equal(clicked, true);
  await waitFor(
    cdp,
    `(() => {
      const form = document.querySelector("[data-slip-create-form]");
      const input = form?.querySelector("[data-slip-play-mode-input]");
      const coop = form?.querySelector('[data-slip-play-mode-btn="coop"]');
      const versus = form?.querySelector('[data-slip-play-mode-btn="versus"]');
      const panel = form?.querySelector("[data-slip-versus-panel]");
      return input?.value === "versus"
        && versus?.getAttribute("aria-pressed") === "true"
        && coop?.getAttribute("aria-pressed") === "false"
        && panel?.hidden === false;
    })()`,
    { label: "Versus play mode to apply" },
  );

  const afterVersus = await evaluate(
    cdp,
    `(() => {
      const form = document.querySelector("[data-slip-create-form]");
      const coop = form?.querySelector('[data-slip-play-mode-btn="coop"]');
      const versus = form?.querySelector('[data-slip-play-mode-btn="versus"]');
      return {
        coopClass: coop?.className ?? "",
        versusClass: versus?.className ?? "",
      };
    })()`,
  );
  assert.deepEqual(afterVersus, {
    coopClass: "ui-mode-tile",
    versusClass: "ui-mode-tile",
  });

  await evaluate(
    cdp,
    `(() => {
      const coop = document.querySelector('[data-slip-play-mode-btn="coop"]');
      if (coop instanceof HTMLElement) {
        coop.click();
      }
      return true;
    })()`,
  );
  await waitFor(
    cdp,
    `(() => {
      const form = document.querySelector("[data-slip-create-form]");
      const input = form?.querySelector("[data-slip-play-mode-input]");
      const coop = form?.querySelector('[data-slip-play-mode-btn="coop"]');
      const versus = form?.querySelector('[data-slip-play-mode-btn="versus"]');
      const panel = form?.querySelector("[data-slip-versus-panel]");
      return input?.value === "coop"
        && coop?.getAttribute("aria-pressed") === "true"
        && versus?.getAttribute("aria-pressed") === "false"
        && panel?.hidden === true;
    })()`,
    { label: "Co-Op play mode to restore" },
  );
});

test("sandbox drawer opens with fetched controls and closes back to the trigger", { timeout: 30000 }, async () => {
  const { cdp } = chrome;
  await openScenario(cdp, "week-shared");
  await waitFor(cdp, 'document.querySelector("#sandbox-drawer-trigger") !== null', {
    label: "sandbox drawer trigger",
  });

  const opened = await evaluate(
    cdp,
    `(() => {
      const trigger = document.querySelector("#sandbox-drawer-trigger");
      if (!(trigger instanceof HTMLElement)) {
        return false;
      }
      trigger.focus();
      trigger.click();
      return true;
    })()`,
  );
  assert.equal(opened, true);
  await waitFor(
    cdp,
    `(() => {
      const dialog = document.querySelector("#sandbox-drawer-dialog");
      const body = document.querySelector("#sandbox-drawer-body");
      const toggle = body?.querySelector("[data-sandbox-phone-toggle]");
      return dialog instanceof HTMLDialogElement
        && dialog.open
        && toggle !== null
        && body?.textContent?.includes("Stage") === true;
    })()`,
    { label: "sandbox drawer to open with its controls" },
  );

  const closed = await evaluate(
    cdp,
    `(() => {
      const button = document.querySelector("#sandbox-drawer-dialog [data-close-sandbox-drawer]");
      if (!(button instanceof HTMLElement)) {
        return false;
      }
      button.click();
      return true;
    })()`,
  );
  assert.equal(closed, true);
  await waitForGone(cdp, 'document.querySelector("#sandbox-drawer-dialog")?.open === true', {
    label: "sandbox drawer to close",
  });
  await waitFor(cdp, `document.activeElement === document.querySelector("#sandbox-drawer-trigger")`, {
    label: "focus to return to the sandbox drawer trigger",
  });
});
