#!/usr/bin/env node
// Headless-Chrome phone audit for the shared phone-first layout contract.
// It boots an ephemeral offline sandbox server, visits the core routes at the
// compact, reference, and large phone viewports, and checks overflow, pick
// board geometry, clipped primary names, and the first market card offset.
//
// Usage: node scripts/phone-audit.mjs [--all-themes]

import { spawn, spawnSync } from "node:child_process";
import { constants as fsConstants } from "node:fs";
import { access, mkdir, mkdtemp, rm, symlink } from "node:fs/promises";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const DEFAULT_THEMES = ["paper-turf", "almanac"];
const ALL_THEMES = ["paper-turf", "redzone", "almanac", "thanksgiving", "christmas"];
const VIEWPORTS = [
  { label: "compact floor", width: 360, height: 800 },
  { label: "Pixel 8 reference", width: 412, height: 915 },
  { label: "large phone", width: 448, height: 997 },
];
const MAX_ROW_HEIGHT = 64;
const MAX_WRAPPED_ROW_HEIGHT = 80;
const MAX_FIRST_CARD_OFFSET = 128;
const MAX_SIGNAL_FIRST_ROW_TOP = 128;
const MIN_PICK_CELL_HEIGHT = 44;

// The first market card is measured from the top of #pick-detail, where the
// phone detail chrome (sticky game header + market tabs) owns this budget.
const PICK_DETAIL_BUDGET_NOTE =
  "first market card offset is measured from #pick-detail's top";

function parseArgs(argv) {
  let allThemes = false;
  for (const arg of argv) {
    if (arg === "--all-themes") {
      allThemes = true;
    } else if (arg === "--help" || arg === "-h") {
      console.log("Usage: node scripts/phone-audit.mjs [--all-themes]");
      process.exit(0);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  return { allThemes };
}

function sleep(ms) {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function findChrome() {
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

async function waitForHealth(base, server, readLog) {
  const deadline = Date.now() + 30000;
  while (Date.now() < deadline) {
    if (server.exitCode !== null) {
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

async function startSandbox() {
  const tmpRoot = path.join(repoRoot, "tmp");
  await mkdir(tmpRoot, { recursive: true });
  const workDir = await mkdtemp(path.join(tmpRoot, "phone-audit-"));
  await mkdir(path.join(workDir, "data"), { recursive: true });
  await symlink(path.join(repoRoot, "web"), path.join(workDir, "web"));

  const binary = path.join(workDir, "server");
  const build = spawnSync("go", ["build", "-o", binary, "./cmd/server"], {
    cwd: repoRoot,
    encoding: "utf8",
  });
  if (build.status !== 0) {
    await rm(workDir, { recursive: true, force: true });
    throw new Error(`go build failed\n${build.stdout}${build.stderr}`);
  }

  const port = await freePort();
  let log = "";
  const server = spawn(binary, [], {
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
  try {
    await waitForHealth(base, server, () => log);
  } catch (error) {
    server.kill("SIGTERM");
    await rm(workDir, { recursive: true, force: true });
    throw error;
  }

  return {
    base,
    workDir,
    async stop() {
      if (server.exitCode === null) {
        server.kill("SIGTERM");
        await Promise.race([
          new Promise((resolve) => server.once("exit", resolve)),
          sleep(5000).then(() => server.kill("SIGKILL")),
        ]);
      }
      await rm(workDir, { recursive: true, force: true });
    },
  };
}

class CookieClient {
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

async function discoverRoutes(base) {
  const client = new CookieClient(base);
  const login = await client.request("/dev/login", {
    method: "POST",
    headers: { "Content-Type": "application/x-www-form-urlencoded" },
    body: "email=ada%40sandbox.test&name=Ada",
  });
  await login.text();
  if (login.status >= 400) {
    throw new Error(`dev sign-in returned ${login.status}`);
  }

  const home = await client.text("/");
  const groupMatch = home.match(/\/groups\/(\d+)\/week/);
  if (!groupMatch) {
    throw new Error("could not discover the seeded sandbox group");
  }
  const weekPath = `/groups/${groupMatch[1]}/week`;
  const week = await client.text(weekPath);

  const slipMatch = week.match(/\/slips\/(\d+)\/pick/) || week.match(/\/slips\/(\d+)/);
  if (!slipMatch) {
    throw new Error("could not discover the seeded sandbox slip");
  }
  const slipID = slipMatch[1];
  const slipPath = `/slips/${slipID}`;
  const pickPath = `${slipPath}/pick`;
  const pickHTML = await client.text(pickPath);

  const gameMatch = pickHTML.match(/\/pick\?game=([A-Za-z0-9_-]+)/);
  if (!gameMatch) {
    throw new Error("could not discover a sandbox game for pick detail");
  }
  const gameID = gameMatch[1];

  const slipHTML = await client.text(slipPath);
  const shareMatch = slipHTML.match(/data-share-url="(\/s\/[^"]+)"/);
  if (!shareMatch) {
    throw new Error("could not discover the sandbox slip share URL");
  }
  const sharePath = shareMatch[1].replaceAll("&amp;", "&");

  const routes = [
    { name: "Week", path: weekPath },
    { name: "Pick slate", path: pickPath },
    { name: "Pick detail", path: `${pickPath}?game=${encodeURIComponent(gameID)}`, pickBoard: true },
    { name: "Signals", path: `${slipPath}/pick/signals?sig=good_price`, signals: true },
    { name: "Slip", path: slipPath },
    { name: "Live", path: "/live" },
    { name: "Pick-Em", path: "/pickem" },
    { name: "Research", path: "/build" },
    { name: "Record Book", path: "/record" },
    { name: "Bankroll", path: "/bankroll" },
    { name: "Recap", path: "/recap" },
    { name: "Groups", path: "/groups" },
    { name: "Profile", path: "/me" },
    { name: "Share", path: sharePath },
  ];
  return { routes, cookies: client.cookies };
}

class CDP {
  constructor(url) {
    this.ws = new WebSocket(url);
    this.nextID = 0;
    this.pending = new Map();
    this.handlers = new Map();
    this.ready = new Promise((resolve, reject) => {
      this.ws.addEventListener("open", () => resolve());
      this.ws.addEventListener("error", () => reject(new Error("Chrome DevTools socket failed")));
    });
    this.ws.addEventListener("message", (event) => {
      const message = JSON.parse(event.data);
      if (message.id && this.pending.has(message.id)) {
        const pending = this.pending.get(message.id);
        this.pending.delete(message.id);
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

  async send(method, params = {}) {
    await this.ready;
    const id = ++this.nextID;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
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

async function launchChrome(chromePath) {
  const userDataDir = await mkdtemp(path.join(os.tmpdir(), "parlay-phone-audit-"));
  const port = await freePort();
  const proc = spawn(
    chromePath,
    [
      "--headless=new",
      "--disable-gpu",
      "--no-sandbox",
      "--hide-scrollbars",
      "--disable-extensions",
      "--no-first-run",
      "--no-default-browser-check",
      `--remote-debugging-port=${port}`,
      `--user-data-dir=${userDataDir}`,
      "about:blank",
    ],
    { stdio: "ignore" },
  );

  let target;
  const deadline = Date.now() + 15000;
  while (Date.now() < deadline) {
    if (proc.exitCode !== null) {
      await rm(userDataDir, { recursive: true, force: true });
      throw new Error(`Chrome exited with code ${proc.exitCode}`);
    }
    try {
      const response = await fetch(`http://127.0.0.1:${port}/json/list`, {
        signal: AbortSignal.timeout(1000),
      });
      const targets = await response.json();
      target = targets.find((entry) => entry.type === "page");
      if (target) {
        break;
      }
    } catch {
      // DevTools endpoint is not ready yet.
    }
    await sleep(100);
  }
  if (!target) {
    proc.kill("SIGKILL");
    await rm(userDataDir, { recursive: true, force: true });
    throw new Error("Chrome DevTools endpoint did not become ready");
  }

  const cdp = new CDP(target.webSocketDebuggerUrl);
  await cdp.send("Page.enable");
  await cdp.send("Runtime.enable");
  await cdp.send("Network.enable");
  await cdp.send("Network.setBlockedURLs", { urls: ["https://*", "*espncdn.com*"] });

  return {
    cdp,
    async stop() {
      try {
        cdp.ws.close();
      } catch {
        // The socket may already be closed.
      }
      if (proc.exitCode === null) {
        proc.kill("SIGTERM");
        await Promise.race([
          new Promise((resolve) => proc.once("exit", resolve)),
          sleep(3000).then(() => proc.kill("SIGKILL")),
        ]);
      }
      await rm(userDataDir, { recursive: true, force: true });
    },
  };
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

async function navigate(cdp, url) {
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

function measureExpression({ theme, pickBoard, signals }) {
  const signalsCode = signals
    ? `
      const signalRows = [...document.querySelectorAll("[data-signal-row]")].filter(visible);
      result.signals = {
        firstRowTop: signalRows.length > 0
          ? signalRows[0].getBoundingClientRect().top + window.scrollY
          : null,
        rows: signalRows.map((row) => ({
          height: row.getBoundingClientRect().height,
          text: (row.innerText || "").trim().replace(/\\s+/g, " ").slice(0, 48),
        })),
      };`
    : "";

  const pickBoardCode = pickBoard
    ? `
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
      }`
    : "";

  return `(async () => {
    document.documentElement.dataset.theme = ${JSON.stringify(theme)};
    await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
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
      pickBoard: null,
      signals: null,
    };
    ${signalsCode}
    ${pickBoardCode}
    return result;
  })()`;
}

function validateMeasurement({ route, viewport, theme, measurement, failures }) {
  const where = `${route.name} at ${viewport.width}×${viewport.height} (${theme})`;
  if (measurement.overflow > 1) {
    failures.push(
      `${where}: horizontal overflow ${measurement.overflow}px ` +
        `(scrollWidth ${Math.max(measurement.scrollWidth, measurement.bodyScrollWidth)} > ${measurement.innerWidth})`,
    );
  }

  if (route.signals) {
    const board = measurement.signals;
    const rowLimit = viewport.width < 412 ? MAX_WRAPPED_ROW_HEIGHT : MAX_ROW_HEIGHT;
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
        if (row.height > rowLimit + 0.01) {
          failures.push(
            `${where}: signal row "${row.text}" is ${row.height.toFixed(1)}px tall ` +
              `(limit ${rowLimit}px)`,
          );
        }
      }
    }
  }

  if (!route.pickBoard) {
    return;
  }
  const board = measurement.pickBoard;
  if (!board || board.missingDetail) {
    failures.push(`${where}: #pick-detail is missing on the pick detail route`);
    return;
  }
  if (!board.firstCard) {
    failures.push(`${where}: no visible market card found in #pick-detail`);
  } else if (board.firstCard.relativeTop > MAX_FIRST_CARD_OFFSET) {
    failures.push(
      `${where}: ${PICK_DETAIL_BUDGET_NOTE}: ` +
        `${board.firstCard.relativeTop.toFixed(1)}px > ${MAX_FIRST_CARD_OFFSET}px ` +
        `(${board.firstCard.key || "first section"})`,
    );
  }

  const rowLimit = viewport.width < 412 ? MAX_WRAPPED_ROW_HEIGHT : MAX_ROW_HEIGHT;
  if (board.rows.length === 0) {
    failures.push(`${where}: no visible pick-board rows found`);
  }
  for (const row of board.rows) {
    if (row.height > rowLimit + 0.01) {
      failures.push(
        `${where}: pick row ${row.id || "(unnamed)"} is ${row.height.toFixed(1)}px tall ` +
          `(limit ${rowLimit}px)`,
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

async function main() {
  const { allThemes } = parseArgs(process.argv.slice(2));
  const themes = allThemes ? ALL_THEMES : DEFAULT_THEMES;
  const chromePath = await findChrome();

  const sandbox = await startSandbox();
  let chrome;
  try {
    const discovery = await discoverRoutes(sandbox.base);
    chrome = await launchChrome(chromePath);
    const { cdp } = chrome;

    for (const [name, value] of discovery.cookies) {
      await cdp.send("Network.setCookie", {
        name,
        value,
        url: sandbox.base,
        path: "/",
      });
    }

    const failures = [];
    let checks = 0;
    for (const viewport of VIEWPORTS) {
      await cdp.send("Emulation.setDeviceMetricsOverride", {
        width: viewport.width,
        height: viewport.height,
        deviceScaleFactor: 1,
        mobile: true,
        screenWidth: viewport.width,
        screenHeight: viewport.height,
      });
      for (const route of discovery.routes) {
        await navigate(cdp, `${sandbox.base}${route.path}`);
        for (const theme of themes) {
          const measurement = await evaluate(
            cdp,
            measureExpression({
              theme,
              pickBoard: Boolean(route.pickBoard),
              signals: Boolean(route.signals),
            }),
            true,
          );
          validateMeasurement({ route, viewport, theme, measurement, failures });
          checks++;
        }
      }
    }

    if (failures.length > 0) {
      console.error(`phone-audit: ${failures.length} failure(s) across ${checks} route/theme/viewport checks`);
      for (const failure of failures) {
        console.error(`  - ${failure}`);
      }
      process.exitCode = 1;
      return;
    }
    console.log(
      `phone-audit: ${checks} checks passed across ${discovery.routes.length} routes, ` +
        `${VIEWPORTS.length} viewports, and themes ${themes.join(", ")}`,
    );
  } finally {
    if (chrome) {
      await chrome.stop();
    }
    await sandbox.stop();
  }
}

main().catch((error) => {
  console.error(`phone-audit: ${error.message}`);
  process.exitCode = 1;
});
