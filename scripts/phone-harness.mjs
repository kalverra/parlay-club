// Shared headless-Chrome harness for phone layout checks and reviews.
//
// It owns the offline sandbox lifecycle, the dev sign-in cookie client, raw
// Chrome DevTools Protocol over Node's global WebSocket, page navigation and
// theme selection, layout measurements, actions, and screenshots. It adds no
// dependency beyond Node 22's built-ins.

import { spawn, spawnSync } from "node:child_process";
import { constants as fsConstants } from "node:fs";
import { access, mkdir, mkdtemp, readFile, rm, symlink, writeFile } from "node:fs/promises";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const MIN_NODE_MAJOR = 22;
const nodeMajor = Number.parseInt(process.versions.node.split(".")[0], 10);
const missingFeatures = [];
if (typeof WebSocket === "undefined") {
  missingFeatures.push("global WebSocket");
}
if (typeof Headers === "undefined" || typeof Headers.prototype.getSetCookie !== "function") {
  missingFeatures.push("Headers.getSetCookie");
}
if (typeof AbortSignal === "undefined" || typeof AbortSignal.timeout !== "function") {
  missingFeatures.push("AbortSignal.timeout");
}
if (nodeMajor < MIN_NODE_MAJOR || missingFeatures.length > 0) {
  const detail =
    missingFeatures.length > 0
      ? `missing ${missingFeatures.join(", ")}`
      : `found Node v${process.versions.node}`;
  throw new Error(
    `phone-harness requires Node.js ${MIN_NODE_MAJOR} or newer with global WebSocket, ` +
      `Headers.getSetCookie, and AbortSignal.timeout (${detail})`,
  );
}

export const DEFAULT_THEMES = ["paper-turf", "almanac"];
export const THEMES = ["paper-turf", "redzone", "almanac", "thanksgiving", "christmas"];
export const VIEWPORTS = [
  { id: "compact", label: "compact floor", width: 360, height: 800 },
  { id: "reference", label: "Pixel 8 reference", width: 412, height: 915 },
  { id: "large", label: "large phone", width: 448, height: 997 },
];
const MAX_ROW_HEIGHT = 64;
const MAX_WRAPPED_ROW_HEIGHT = 80;
const MAX_FIRST_CARD_OFFSET = 128;
const MAX_SIGNAL_FIRST_ROW_TOP = 128;
const MIN_PICK_CELL_HEIGHT = 44;
const MIN_TEXT_SIZE = 11;
const DEFAULT_CDP_TIMEOUT_MS = 30000;

// The first market card is measured from the top of #pick-detail, where the
// phone detail chrome (sticky game header + market tabs) owns this budget.
const PICK_DETAIL_BUDGET_NOTE =
  "first market card offset is measured from #pick-detail's top";

export function rowLimit(width) {
  return width < 412 ? MAX_WRAPPED_ROW_HEIGHT : MAX_ROW_HEIGHT;
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

const activeResources = new Set();
let signalHandlersInstalled = false;
let stopAllPromise = null;
let shuttingDown = false;

async function handleSignal(exitCode) {
  if (shuttingDown) {
    return;
  }
  shuttingDown = true;
  try {
    await stopAll();
  } finally {
    process.exit(exitCode);
  }
}

const onSigint = () => {
  void handleSignal(130);
};
const onSigterm = () => {
  void handleSignal(143);
};

function installSignalHandlers() {
  if (signalHandlersInstalled) {
    return;
  }
  signalHandlersInstalled = true;
  process.on("SIGINT", onSigint);
  process.on("SIGTERM", onSigterm);
}

function uninstallSignalHandlers() {
  if (!signalHandlersInstalled) {
    return;
  }
  signalHandlersInstalled = false;
  process.removeListener("SIGINT", onSigint);
  process.removeListener("SIGTERM", onSigterm);
}

function registerResource(resource) {
  activeResources.add(resource);
  installSignalHandlers();
}

function unregisterResource(resource) {
  activeResources.delete(resource);
  if (activeResources.size === 0) {
    uninstallSignalHandlers();
  }
}

export async function stopAll() {
  if (stopAllPromise) {
    return stopAllPromise;
  }
  stopAllPromise = (async () => {
    const resources = [...activeResources];
    activeResources.clear();
    uninstallSignalHandlers();
    await Promise.allSettled(resources.map((resource) => resource.stop()));
  })();
  try {
    await stopAllPromise;
  } finally {
    stopAllPromise = null;
  }
}

export async function findChrome() {
  const candidates = [];
  if (process.env.CHROME_BIN) {
    candidates.push(process.env.CHROME_BIN);
  }
  candidates.push(
    "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome",
    "/Applications/Chromium.app/Contents/MacOS/Chromium",
    "/Applications/Microsoft Edge.app/Contents/MacOS/Microsoft Edge",
  );
  for (const name of ["google-chrome", "google-chrome-stable", "chromium", "chromium-browser"]) {
    const found = spawnSync("which", [name], { encoding: "utf8" });
    if (found.status === 0 && found.stdout.trim()) {
      candidates.push(found.stdout.trim());
    }
  }
  for (const candidate of candidates) {
    try {
      await access(candidate, fsConstants.X_OK);
      return candidate;
    } catch {
      // Try the next browser path.
    }
  }
  throw new Error("Chrome not found; set CHROME_BIN to a Chrome or Chromium binary");
}

function freePort() {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      server.close(() => resolve(address.port));
    });
  });
}

function processExited(proc) {
  return proc.exitCode !== null || proc.signalCode !== null;
}

function waitForExit(proc, timeoutMs) {
  if (processExited(proc)) {
    return Promise.resolve(true);
  }
  return new Promise((resolve) => {
    let settled = false;
    const finish = (exited) => {
      if (settled) {
        return;
      }
      settled = true;
      clearTimeout(timer);
      proc.removeListener("exit", onExit);
      resolve(exited);
    };
    const onExit = () => finish(true);
    const timer = setTimeout(() => finish(false), timeoutMs);
    proc.once("exit", onExit);
  });
}

async function terminateProcess(proc, graceMs) {
  if (processExited(proc)) {
    return;
  }
  proc.kill("SIGTERM");
  if (!(await waitForExit(proc, graceMs))) {
    proc.kill("SIGKILL");
    await waitForExit(proc, 1000);
  }
}

async function waitForHealth(base, server, readLog) {
  const deadline = Date.now() + 30000;
  while (Date.now() < deadline) {
    if (processExited(server)) {
      throw new Error(`sandbox server exited with code ${server.exitCode}\n${readLog()}`);
    }
    try {
      const response = await fetch(`${base}/healthz`, { signal: AbortSignal.timeout(1000) });
      if (response.ok) {
        return;
      }
    } catch {
      // Server has not started listening yet.
    }
    await sleep(150);
  }
  throw new Error(`sandbox server did not become healthy in 30s\n${readLog()}`);
}

export async function startSandbox() {
  const tmpRoot = path.join(repoRoot, "tmp");
  await mkdir(tmpRoot, { recursive: true });
  const workDir = await mkdtemp(path.join(tmpRoot, "phone-audit-"));
  let server;
  let stopPromise;
  // Register before the build and health wait so an interrupt during the
  // slowest startup steps still stops the server and removes the temp dir.
  const handle = {
    base: "",
    workDir,
    stop() {
      if (!stopPromise) {
        stopPromise = (async () => {
          try {
            if (server) {
              await terminateProcess(server, 5000);
            }
          } finally {
            try {
              await rm(workDir, { recursive: true, force: true });
            } finally {
              unregisterResource(handle);
            }
          }
        })();
      }
      return stopPromise;
    },
  };
  registerResource(handle);
  try {
    await mkdir(path.join(workDir, "data"), { recursive: true });
    await symlink(path.join(repoRoot, "web"), path.join(workDir, "web"));

    const binary = path.join(workDir, "server");
    const build = spawnSync("go", ["build", "-o", binary, "./cmd/server"], {
      cwd: repoRoot,
      encoding: "utf8",
    });
    if (build.status !== 0) {
      throw new Error(`go build failed\n${build.stdout}${build.stderr}`);
    }

    const port = await freePort();
    let log = "";
    server = spawn(binary, [], {
      cwd: workDir,
      env: {
        ...process.env,
        SUNDAY_SANDBOX: "1",
        APP_ENV: "dev",
        PORT: String(port),
        LOG_LEVEL: "warn",
        HOLIDAY_PREVIEW: "",
      },
      stdio: ["ignore", "pipe", "pipe"],
    });
    const appendLog = (chunk) => {
      log += chunk.toString();
      if (log.length > 12000) {
        log = log.slice(-12000);
      }
    };
    server.stdout.on("data", appendLog);
    server.stderr.on("data", appendLog);

    const base = `http://127.0.0.1:${port}`;
    await waitForHealth(base, server, () => log);
    handle.base = base;
    return handle;
  } catch (error) {
    await handle.stop();
    throw error;
  }
}

export class CookieClient {
  constructor(base) {
    this.base = base;
    this.cookies = new Map();
  }

  absorb(response) {
    const values = response.headers.getSetCookie ? response.headers.getSetCookie() : [];
    for (const header of values) {
      const [pair] = header.split(";");
      const separator = pair.indexOf("=");
      if (separator < 0) {
        continue;
      }
      const name = pair.slice(0, separator).trim();
      const value = pair.slice(separator + 1).trim();
      if (value === "") {
        this.cookies.delete(name);
      } else {
        this.cookies.set(name, value);
      }
    }
  }

  cookieHeader() {
    return [...this.cookies].map(([name, value]) => `${name}=${value}`).join("; ");
  }

  async request(pathname, init = {}) {
    const headers = new Headers(init.headers || {});
    if (this.cookies.size > 0) {
      headers.set("Cookie", this.cookieHeader());
    }
    const response = await fetch(`${this.base}${pathname}`, {
      ...init,
      headers,
      redirect: "manual",
    });
    this.absorb(response);
    return response;
  }

  async text(pathname) {
    const response = await this.request(pathname);
    const body = await response.text();
    if (!response.ok) {
      throw new Error(`GET ${pathname} returned ${response.status}`);
    }
    return body;
  }
}

export async function signIn(base, { email = "ada@sandbox.test", name = "Ada" } = {}) {
  const client = new CookieClient(base);
  const body = new URLSearchParams({ email, name }).toString();
  const login = await client.request("/dev/login", {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body,
  });
  await login.text();
  if (login.status >= 400) {
    throw new Error(`dev sign-in returned ${login.status}`);
  }
  return client;
}

class CDP {
  constructor(url) {
    this.ws = new WebSocket(url);
    this.nextID = 0;
    this.pending = new Map();
    this.handlers = new Map();
    this.closed = false;
    this.ready = new Promise((resolve, reject) => {
      let settled = false;
      const resolveReady = () => {
        if (settled) {
          return;
        }
        settled = true;
        resolve();
      };
      const rejectReady = (error) => {
        if (settled) {
          return;
        }
        settled = true;
        reject(error);
      };
      this.ws.addEventListener("open", resolveReady);
      this.ws.addEventListener("error", () => {
        const error = new Error("Chrome DevTools socket failed");
        rejectReady(error);
        this.rejectPending(error);
      });
      this.ws.addEventListener("close", () => {
        const error = new Error("Chrome DevTools socket closed");
        rejectReady(error);
        this.rejectPending(error);
      });
    });
    this.ws.addEventListener("message", (event) => {
      const message = JSON.parse(event.data);
      if (message.id && this.pending.has(message.id)) {
        const pending = this.pending.get(message.id);
        this.pending.delete(message.id);
        clearTimeout(pending.timer);
        if (message.error) {
          pending.reject(new Error(JSON.stringify(message.error)));
        } else {
          pending.resolve(message.result);
        }
        return;
      }
      if (!message.method) {
        return;
      }
      for (const handler of this.handlers.get(message.method) || []) {
        handler(message.params);
      }
    });
  }

  rejectPending(error) {
    this.closed = true;
    for (const [id, pending] of this.pending) {
      clearTimeout(pending.timer);
      this.pending.delete(id);
      pending.reject(error);
    }
  }

  async send(method, params = {}, timeoutMs = DEFAULT_CDP_TIMEOUT_MS) {
    await this.ready;
    if (this.closed) {
      throw new Error("Chrome DevTools socket closed");
    }
    const id = ++this.nextID;
    return new Promise((resolve, reject) => {
      const timer = setTimeout(() => {
        if (!this.pending.has(id)) {
          return;
        }
        this.pending.delete(id);
        reject(new Error(`CDP ${method} timed out after ${timeoutMs}ms`));
      }, timeoutMs);
      this.pending.set(id, { resolve, reject, timer });
      try {
        this.ws.send(JSON.stringify({ id, method, params }));
      } catch (error) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(error);
      }
    });
  }

  on(method, handler) {
    const list = this.handlers.get(method) || [];
    list.push(handler);
    this.handlers.set(method, list);
  }

  once(method, timeoutMs = 15000) {
    let handler;
    let timer;
    const promise = new Promise((resolve, reject) => {
      const remove = () => {
        const list = this.handlers.get(method);
        const index = list ? list.indexOf(handler) : -1;
        if (index >= 0) {
          list.splice(index, 1);
        }
      };
      handler = (params) => {
        clearTimeout(timer);
        remove();
        resolve(params);
      };
      timer = setTimeout(() => {
        remove();
        reject(new Error(`timed out waiting for ${method}`));
      }, timeoutMs);
      this.on(method, handler);
    });
    const cancel = () => {
      clearTimeout(timer);
      const list = this.handlers.get(method);
      const index = list ? list.indexOf(handler) : -1;
      if (index >= 0) {
        list.splice(index, 1);
      }
    };
    return { promise, cancel };
  }
}

async function readDevToolsPort(userDataDir) {
  const raw = await readFile(path.join(userDataDir, "DevToolsActivePort"), "utf8");
  const [portLine] = raw.split(/\r?\n/);
  const port = Number.parseInt(portLine, 10);
  if (!Number.isInteger(port) || port <= 0) {
    return null;
  }
  return port;
}

export async function launchChrome(chromePath) {
  const userDataDir = await mkdtemp(path.join(os.tmpdir(), "parlay-phone-audit-"));
  let proc;
  let cdp;
  let stopPromise;
  // Register before Chrome spawns so an interrupt during startup still kills
  // the browser and removes the temp user-data dir.
  const handle = {
    cdp: null,
    stop() {
      if (!stopPromise) {
        stopPromise = (async () => {
          try {
            if (cdp) {
              try {
                cdp.ws.close();
              } catch {
                // The socket may already be closed.
              }
            }
            if (proc) {
              await terminateProcess(proc, 3000);
            }
          } finally {
            try {
              await rm(userDataDir, { recursive: true, force: true });
            } finally {
              unregisterResource(handle);
            }
          }
        })();
      }
      return stopPromise;
    },
  };
  registerResource(handle);
  try {
    proc = spawn(
      chromePath,
      [
        "--headless=new",
        "--disable-gpu",
        "--no-sandbox",
        "--hide-scrollbars",
        "--disable-extensions",
        "--no-first-run",
        "--no-default-browser-check",
        "--remote-debugging-port=0",
        `--user-data-dir=${userDataDir}`,
        "about:blank",
      ],
      { stdio: "ignore" },
    );

    let target;
    const deadline = Date.now() + 15000;
    while (Date.now() < deadline) {
      if (processExited(proc)) {
        throw new Error(`Chrome exited with code ${proc.exitCode}`);
      }
      try {
        const port = await readDevToolsPort(userDataDir);
        if (port) {
          const response = await fetch(`http://127.0.0.1:${port}/json/list`, {
            signal: AbortSignal.timeout(1000),
          });
          const targets = await response.json();
          target = targets.find((entry) => entry.type === "page");
          if (target) {
            break;
          }
        }
      } catch {
        // DevTools endpoint is not ready yet.
      }
      await sleep(100);
    }
    if (!target) {
      throw new Error("Chrome DevTools endpoint did not become ready");
    }

    cdp = new CDP(target.webSocketDebuggerUrl);
    handle.cdp = cdp;
    await cdp.send("Page.enable");
    await cdp.send("Runtime.enable");
    await cdp.send("Network.enable");
    await cdp.send("Network.setBlockedURLs", { urls: ["https://*", "*espncdn.com*"] });

    return handle;
  } catch (error) {
    await handle.stop();
    throw error;
  }
}

async function evaluate(cdp, expression, awaitPromise = false) {
  const result = await cdp.send("Runtime.evaluate", {
    expression,
    awaitPromise,
    returnByValue: true,
  });
  if (result.exceptionDetails) {
    throw new Error(`page evaluate failed: ${JSON.stringify(result.exceptionDetails)}`);
  }
  return result.result.value;
}

export async function openPage(cdp, { base, viewport, cookies } = {}) {
  if (cookies) {
    const entries = cookies instanceof Map ? cookies : Object.entries(cookies);
    for (const [name, value] of entries) {
      await cdp.send("Network.setCookie", {
        name,
        value,
        url: base,
        path: "/",
      });
    }
  }
  if (viewport) {
    await cdp.send("Emulation.setDeviceMetricsOverride", {
      width: viewport.width,
      height: viewport.height,
      deviceScaleFactor: 1,
      mobile: true,
      screenWidth: viewport.width,
      screenHeight: viewport.height,
    });
  }
  return cdp;
}

export async function navigate(cdp, url) {
  const loaded = cdp.once("Page.loadEventFired", 20000);
  let result;
  try {
    result = await cdp.send("Page.navigate", { url });
  } catch (err) {
    loaded.cancel();
    // Avoid an unhandled rejection from the cancelled wait.
    loaded.promise.catch(() => {});
    throw err;
  }
  if (result.errorText) {
    loaded.cancel();
    loaded.promise.catch(() => {});
    throw new Error(`navigation to ${url} failed: ${result.errorText}`);
  }
  await loaded.promise;
  await evaluate(
    cdp,
    `(async () => {
      if (document.fonts && document.fonts.ready) {
        await document.fonts.ready;
      }
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      return true;
    })()`,
    true,
  );
  await sleep(40);
}

export async function setTheme(cdp, theme) {
  await evaluate(
    cdp,
    `(async () => {
      document.documentElement.dataset.theme = ${JSON.stringify(theme)};
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      return true;
    })()`,
    true,
  );
}

const SIGNALS_BLOCK = `
      const signalRows = [...document.querySelectorAll("[data-signal-row]")].filter(visible);
      result.signals = {
        firstRowTop: signalRows.length > 0
          ? signalRows[0].getBoundingClientRect().top + window.scrollY
          : null,
        rows: signalRows.map((row) => ({
          height: row.getBoundingClientRect().height,
          text: (row.innerText || "").trim().replace(/\\s+/g, " ").slice(0, 48),
        })),
      };`;

const PICK_BOARD_BLOCK = `
      const detail = document.querySelector("#pick-detail");
      if (!detail) {
        result.pickBoard = { missingDetail: true };
      } else {
        const detailRect = detail.getBoundingClientRect();
        const cards = [...detail.querySelectorAll("[data-section]")].filter(visible);
        const firstCard = cards[0] ? cards[0].getBoundingClientRect() : null;
        const rows = [...detail.querySelectorAll(".pick-line-group")].filter(visible);
        const cells = [...detail.querySelectorAll(".ui-ticket-cell,.ui-market-btn")].filter(visible);
        const names = [...detail.querySelectorAll(".ui-identity-wrap")].filter(visible);
        result.pickBoard = {
          detailTop: detailRect.top,
          firstCard: firstCard
            ? {
                key: cards[0].getAttribute("data-section") || "",
                top: firstCard.top,
                relativeTop: firstCard.top - detailRect.top,
              }
            : null,
          rows: rows.map((row) => ({
            id: row.id || "",
            height: row.getBoundingClientRect().height,
          })),
          cells: cells.map((cell) => ({
            height: cell.getBoundingClientRect().height,
            text: (cell.innerText || "").trim().replace(/\\s+/g, " ").slice(0, 48),
          })),
          clippedNames: names
            .filter((name) => name.clientWidth > 0 && name.scrollWidth > name.clientWidth + 1)
            .map((name) => ({
              text: (name.textContent || "").trim().replace(/\\s+/g, " ").slice(0, 64),
              clientWidth: name.clientWidth,
              scrollWidth: name.scrollWidth,
            })),
          truncatedNames: [
            ...detail.querySelectorAll(".pick-line-group .truncate, #pick-detail h4.truncate"),
          ]
            .filter(visible)
            .map((name) => (name.textContent || "").trim().replace(/\\s+/g, " ").slice(0, 64)),
        };
      }`;

const RESEARCH_BLOCK = `
      const sheet = document.querySelector("#research-player");
      if (!sheet) {
        result.research = null;
      } else {
        const chartCard = sheet.querySelector("[data-player-chart-card]");
        const chartScroll = sheet.querySelector("[data-player-chart-scroll]");
        const bars = [...sheet.querySelectorAll("[data-bar-inspect]")];
        const correlated = [...sheet.querySelectorAll("[data-correlated-stat]")];
        const strip = sheet.querySelector('nav.ui-strip[aria-label="Markets"]');
        const chips = strip ? [...strip.querySelectorAll(".ui-chip")] : [];
        const opp = sheet.querySelector("[data-opp-defense-chart]");
        const names = [...sheet.querySelectorAll(".ui-identity-wrap")].filter(visible);
        let minFontSize = null;
        let minFontText = "";
        const walker = document.createTreeWalker(sheet, NodeFilter.SHOW_TEXT);
        let node;
        while ((node = walker.nextNode())) {
          const text = (node.textContent || "").trim();
          if (!text) {
            continue;
          }
          const parent = node.parentElement;
          if (!parent || !visible(parent)) {
            continue;
          }
          const size = Number.parseFloat(getComputedStyle(parent).fontSize);
          if (!Number.isFinite(size)) {
            continue;
          }
          if (minFontSize === null || size < minFontSize) {
            minFontSize = size;
            minFontText = text.replace(/\\s+/g, " ").slice(0, 48);
          }
        }
        const beatOwnLine = sheet.querySelector("[data-beat-own-line]");
        result.research = {
          present: true,
          chart: chartCard ? {
            top: chartCard.getBoundingClientRect().top + window.scrollY,
            dense: chartCard.hasAttribute("data-chart-dense"),
            hideResults: chartCard.hasAttribute("data-chart-hide-results"),
            scroll: chartScroll ? {
              clientWidth: chartScroll.clientWidth,
              scrollWidth: chartScroll.scrollWidth,
              overflowX: getComputedStyle(chartScroll).overflowX,
            } : null,
          } : null,
          bars: bars.map((bar) => {
            const rect = bar.getBoundingClientRect();
            return { width: rect.width, height: rect.height };
          }),
          ownLineTicks: sheet.querySelectorAll("[data-own-line-tick]").length,
          weather: [...sheet.querySelectorAll("[data-bar-weather]")].map((el) =>
            (el.getAttribute("data-bar-weather") || "").trim()
          ),
          correlated: correlated.map((row) => ({
            key: row.getAttribute("data-correlated-stat") || "",
            height: row.getBoundingClientRect().height,
          })),
          marketStrip: strip ? {
            clientWidth: strip.clientWidth,
            scrollWidth: strip.scrollWidth,
            scrollable: strip.hasAttribute("data-strip-scrollable"),
            overflowX: getComputedStyle(strip).overflowX,
            chipCount: chips.length,
            chipHeights: chips.map((chip) => chip.getBoundingClientRect().height),
            hasActive: strip.querySelector('[aria-current="true"]') !== null,
          } : null,
          beatOwnLine: beatOwnLine
            ? (beatOwnLine.innerText || "").trim().replace(/\\s+/g, " ")
            : null,
          oppDefense: opp ? {
            present: true,
            bars: opp.querySelectorAll(".rounded-t-md").length,
          } : null,
          clippedNames: names
            .filter((name) => name.clientWidth > 0 && name.scrollWidth > name.clientWidth + 1)
            .map((name) => ({
              text: (name.textContent || "").trim().replace(/\\s+/g, " ").slice(0, 64),
              clientWidth: name.clientWidth,
              scrollWidth: name.scrollWidth,
            })),
          minFontSize,
          minFontText,
        };
      }`;

// Keep this as a template string, not a serialized function: the inner
// regexes above rely on this file's double escaping.
const PAGE_EXPRESSION = `(async () => {
    const visible = (el) => {
      const rect = el.getBoundingClientRect();
      const style = getComputedStyle(el);
      return rect.width > 0 && rect.height > 0 && style.display !== "none" && style.visibility !== "hidden";
    };
    const root = document.documentElement;
    const result = {
      innerWidth: window.innerWidth,
      scrollWidth: root.scrollWidth,
      bodyScrollWidth: document.body ? document.body.scrollWidth : root.scrollWidth,
      overflow: Math.max(root.scrollWidth, document.body ? document.body.scrollWidth : 0) - window.innerWidth,
      scrollY: window.scrollY,
      pickBoard: null,
      signals: null,
    };
    __BLOCKS__
    return result;
  })()`;

const MEASUREMENT_BLOCKS = new Set(["pickBoard", "signals", "research"]);

function measureExpression(blocks = []) {
  const wanted = new Set(blocks);
  for (const block of wanted) {
    if (!MEASUREMENT_BLOCKS.has(block)) {
      throw new Error(`unknown measurement block: ${block}`);
    }
  }
  const code = [];
  if (wanted.has("signals")) {
    code.push(SIGNALS_BLOCK);
  }
  if (wanted.has("pickBoard")) {
    code.push(PICK_BOARD_BLOCK);
  }
  if (wanted.has("research")) {
    code.push(RESEARCH_BLOCK);
  }
  return PAGE_EXPRESSION.replace("__BLOCKS__", () => code.join("\n"));
}

export function blocksFor(route) {
  return Array.isArray(route.blocks) ? route.blocks : [];
}

export async function measure(cdp, { route, blocks, theme } = {}) {
  if (theme) {
    await setTheme(cdp, theme);
  }
  const resolvedBlocks = blocks ?? (route ? blocksFor(route) : []);
  return evaluate(cdp, measureExpression(resolvedBlocks), true);
}

export function validate({ route, viewport, theme, measurement, failures }) {
  const where = `${route.name} at ${viewport.width}×${viewport.height} (${theme})`;
  const blocks = blocksFor(route);
  if (measurement.overflow > 1) {
    failures.push(
      `${where}: horizontal overflow ${measurement.overflow}px ` +
        `(scrollWidth ${Math.max(measurement.scrollWidth, measurement.bodyScrollWidth)} > ${measurement.innerWidth})`,
    );
  }

  for (const block of blocks) {
    const value = measurement[block];
    if (value == null) {
      // signals, pickBoard, and research report their own missing-block
      // failures below; a generic message here would duplicate them and change
      // audit output.
      if (block !== "signals" && block !== "pickBoard" && block !== "research") {
        failures.push(`${where}: declared measurement block "${block}" is missing`);
      }
    } else if (typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === 0) {
      failures.push(`${where}: declared measurement block "${block}" is empty`);
    }
  }

  if (blocks.includes("signals")) {
    const board = measurement.signals;
    const limit = rowLimit(viewport.width);
    if (!board || board.rows.length === 0) {
      failures.push(`${where}: no visible signal rows found on the Good Price tab`);
    } else {
      if (board.firstRowTop > MAX_SIGNAL_FIRST_ROW_TOP) {
        failures.push(
          `${where}: first signal row starts ${board.firstRowTop.toFixed(1)}px from the top ` +
            `(limit ${MAX_SIGNAL_FIRST_ROW_TOP}px)`,
        );
      }
      for (const row of board.rows) {
        if (row.height > limit + 0.01) {
          failures.push(
            `${where}: signal row "${row.text}" is ${row.height.toFixed(1)}px tall ` +
              `(limit ${limit}px)`,
          );
        }
      }
    }
  }

  if (blocks.includes("pickBoard")) {
    const board = measurement.pickBoard;
    if (!board || board.missingDetail) {
      failures.push(`${where}: #pick-detail is missing on the pick detail route`);
    } else {
      if (!board.firstCard) {
        failures.push(`${where}: no visible market card found in #pick-detail`);
      } else if (board.firstCard.relativeTop > MAX_FIRST_CARD_OFFSET) {
        failures.push(
          `${where}: ${PICK_DETAIL_BUDGET_NOTE}: ` +
            `${board.firstCard.relativeTop.toFixed(1)}px > ${MAX_FIRST_CARD_OFFSET}px ` +
            `(${board.firstCard.key || "first section"})`,
        );
      }

      const rowLimitValue = rowLimit(viewport.width);
      if (board.rows.length === 0) {
        failures.push(`${where}: no visible pick-board rows found`);
      }
      for (const row of board.rows) {
        if (row.height > rowLimitValue + 0.01) {
          failures.push(
            `${where}: pick row ${row.id || "(unnamed)"} is ${row.height.toFixed(1)}px tall ` +
              `(limit ${rowLimitValue}px)`,
          );
        }
      }
      if (board.cells.length === 0) {
        failures.push(`${where}: no visible pick cells found`);
      }
      for (const cell of board.cells) {
        if (cell.height + 0.01 < MIN_PICK_CELL_HEIGHT) {
          failures.push(
            `${where}: pick cell "${cell.text}" is ${cell.height.toFixed(1)}px tall ` +
              `(minimum ${MIN_PICK_CELL_HEIGHT}px)`,
          );
        }
      }
      for (const name of board.clippedNames) {
        failures.push(
          `${where}: clipped primary name "${name.text}" ` +
            `(scrollWidth ${name.scrollWidth} > clientWidth ${name.clientWidth})`,
        );
      }
      for (const name of board.truncatedNames) {
        failures.push(`${where}: primary pick-board identity uses truncate: "${name}"`);
      }
    }
  }

  if (!blocks.includes("research")) {
    return;
  }
  const research = measurement.research;
  if (!research || !research.present) {
    failures.push(`${where}: #research-player is missing on the research route`);
    return;
  }

  const researchRowLimit = rowLimit(viewport.width);
  const scrollContainer = (label, box, overflowX) => {
    if (box.scrollWidth <= box.clientWidth + 1) {
      return;
    }
    if (overflowX !== "auto" && overflowX !== "scroll") {
      failures.push(
        `${where}: ${label} overflows by ${Math.round(box.scrollWidth - box.clientWidth)}px ` +
          `without its own scroll container (overflow-x: ${overflowX})`,
      );
    }
  };

  if (!research.chart) {
    failures.push(`${where}: [data-player-chart-card] is missing on the research route`);
  } else if (!research.chart.scroll) {
    failures.push(`${where}: [data-player-chart-scroll] is missing on the research route`);
  } else {
    scrollContainer(
      "player chart",
      research.chart.scroll,
      research.chart.scroll.overflowX,
    );
  }

  const strip = research.marketStrip;
  if (!strip) {
    failures.push(`${where}: market strip is missing on the research route`);
  } else {
    scrollContainer("market strip", strip, strip.overflowX);
    if (strip.chipCount === 0) {
      failures.push(`${where}: no visible market chips found in the research market strip`);
    }
    for (const height of strip.chipHeights) {
      if (height > researchRowLimit + 0.01) {
        failures.push(
          `${where}: market chip is ${height.toFixed(1)}px tall ` +
            `(limit ${researchRowLimit}px)`,
        );
      }
    }
  }

  if (research.correlated.length === 0) {
    failures.push(`${where}: no visible correlated rows found on the research route`);
  }
  for (const row of research.correlated) {
    if (row.height > researchRowLimit + 0.01) {
      failures.push(
        `${where}: correlated row "${row.key || "(unnamed)"}" is ${row.height.toFixed(1)}px tall ` +
          `(limit ${researchRowLimit}px)`,
      );
    }
  }
  for (const name of research.clippedNames) {
    failures.push(
      `${where}: clipped research identity "${name.text}" ` +
        `(scrollWidth ${name.scrollWidth} > clientWidth ${name.clientWidth})`,
    );
  }
  if (research.minFontSize != null && research.minFontSize + 0.01 < MIN_TEXT_SIZE) {
    failures.push(
      `${where}: research text "${research.minFontText}" is ${research.minFontSize.toFixed(1)}px ` +
        `(minimum ${MIN_TEXT_SIZE}px)`,
    );
  }
}

export async function act(cdp, action) {
  let kind;
  let target;
  if (typeof action === "string") {
    const separator = action.indexOf(":");
    if (separator < 0) {
      throw new Error(`invalid action "${action}"; expected kind:target`);
    }
    kind = action.slice(0, separator);
    target = action.slice(separator + 1);
  } else if (action && typeof action === "object") {
    kind = action.kind;
    target = action.target;
  } else {
    throw new Error("invalid action");
  }

  if (kind === "wait") {
    const ms = Number(target);
    if (!Number.isFinite(ms) || ms < 0) {
      throw new Error(`invalid wait action: ${target}`);
    }
    await sleep(ms);
    return;
  }

  if (kind === "click") {
    if (!target) {
      throw new Error("click action requires a selector");
    }
    const clicked = await evaluate(
      cdp,
      `(() => {
        const el = document.querySelector(${JSON.stringify(target)});
        if (!el) {
          return false;
        }
        el.click();
        return true;
      })()`,
    );
    if (!clicked) {
      throw new Error(`click target not found: ${target}`);
    }
    await evaluate(
      cdp,
      `(async () => {
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        return true;
      })()`,
      true,
    );
    return;
  }

  if (kind === "scroll") {
    if (!target) {
      throw new Error("scroll action requires a selector, y, top, or bottom");
    }
    if (target === "top" || target === "bottom") {
      const expression = target === "top" ? "0" : "document.documentElement.scrollHeight";
      await evaluate(cdp, `(() => { window.scrollTo(0, ${expression}); return true; })()`);
    } else {
      const numeric = Number(target);
      if (Number.isFinite(numeric)) {
        await evaluate(cdp, `(() => { window.scrollTo(0, ${numeric}); return true; })()`);
      } else {
        const scrolled = await evaluate(
          cdp,
          `(() => {
            const el = document.querySelector(${JSON.stringify(target)});
            if (!el) {
              return false;
            }
            const top = el.getBoundingClientRect().top + window.scrollY;
            window.scrollTo(0, Math.max(0, top));
            return true;
          })()`,
        );
        if (!scrolled) {
          throw new Error(`scroll target not found: ${target}`);
        }
      }
    }
    await evaluate(
      cdp,
      `(async () => {
        await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
        return true;
      })()`,
      true,
    );
    return;
  }

  throw new Error(`unknown action kind: ${kind}`);
}

export async function clipRect(cdp, selector) {
  const rect = await evaluate(
    cdp,
    `(() => {
      const el = document.querySelector(${JSON.stringify(selector)});
      if (!el) {
        return null;
      }
      const box = el.getBoundingClientRect();
      return {
        x: box.left + window.scrollX,
        y: box.top + window.scrollY,
        width: box.width,
        height: box.height,
      };
    })()`,
  );
  if (!rect) {
    throw new Error(`clip selector not found: ${selector}`);
  }
  if (rect.width <= 0 || rect.height <= 0) {
    throw new Error(`clip selector has zero size: ${selector}`);
  }
  return {
    x: Math.max(0, Math.floor(rect.x)),
    y: Math.max(0, Math.floor(rect.y)),
    width: Math.ceil(rect.width),
    height: Math.ceil(rect.height),
  };
}

export async function screenshot(cdp, { clip, path: outputPath } = {}) {
  const params = { format: "png" };
  if (clip) {
    params.clip = { ...clip, scale: 1 };
    params.captureBeyondViewport = true;
  }
  const result = await cdp.send("Page.captureScreenshot", params, DEFAULT_CDP_TIMEOUT_MS);
  const buffer = Buffer.from(result.data, "base64");
  if (outputPath) {
    await mkdir(path.dirname(outputPath), { recursive: true });
    await writeFile(outputPath, buffer);
  }
  return { path: outputPath || null, bytes: buffer.length, buffer };
}
