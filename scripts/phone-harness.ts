// Shared headless-Chrome harness for phone layout checks and reviews.
//
// It owns the offline sandbox lifecycle, the dev sign-in cookie client, raw
// Chrome DevTools Protocol over Node's global WebSocket, page navigation and
// theme selection, layout measurements, actions, and screenshots. It adds no
// dependency beyond Node's built-ins.

import { spawn, spawnSync, type ChildProcess } from "node:child_process";
import { constants as fsConstants } from "node:fs";
import { access, mkdir, mkdtemp, readdir, readFile, rm, symlink, writeFile } from "node:fs/promises";
import net from "node:net";
import os from "node:os";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const MIN_NODE_MAJOR = 24;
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
    missingFeatures.length > 0 ? `missing ${missingFeatures.join(", ")}` : `found Node v${process.versions.node}`;
  throw new Error(
    `phone-harness requires Node.js ${MIN_NODE_MAJOR} or newer with global WebSocket, ` +
      `Headers.getSetCookie, and AbortSignal.timeout (${detail})`,
  );
}

export const THEMES = ["paper-turf", "redzone", "almanac", "thanksgiving", "christmas"];
export const DEFAULT_THEMES = THEMES;
export const STAGES = ["morning", "early-loss", "all-clear", "sunday-complete"];
export const GROUPS = ["sunday-sandbox", "me"];
export interface Viewport {
  id: string;
  label: string;
  width: number;
  height: number;
}
export const VIEWPORTS: Viewport[] = [
  { id: "compact", label: "compact floor", width: 360, height: 800 },
  { id: "reference", label: "Pixel 8 reference", width: 412, height: 915 },
  { id: "large", label: "large phone", width: 448, height: 997 },
];

export type MeasurementBlock = "pickBoard" | "signals" | "research" | "layout";

export interface Route {
  name: string;
  path: string;
  blocks?: MeasurementBlock[];
}

export interface SandboxFixture {
  path: string;
  provenance: string;
  note: string;
}

export interface SandboxPersonaGroup {
  scope: string;
  groupId: number;
  groupName: string;
  default: boolean;
}

export interface SandboxPersonaInfo {
  id: string;
  email: string;
  name: string;
  groups: SandboxPersonaGroup[];
}

export interface SandboxBuildInfo {
  revision: string;
  modified: boolean;
  goVersion: string;
}

export interface SandboxActive {
  persona: string;
  groupId: number;
  groupName: string;
}

export interface SandboxScenario {
  id: string;
  stage: string;
  persona: string;
  group: string;
  groupId: number;
  groupName: string;
  target: string;
  path: string;
  blocks: MeasurementBlock[];
  actions: string[];
  provenance: string;
  note: string;
}

export interface SandboxInfo {
  mode: string;
  stage: string;
  clock: string;
  personas: SandboxPersonaInfo[];
  build: SandboxBuildInfo;
  fixtures: Record<string, SandboxFixture>;
  scenarios: SandboxScenario[];
  active: SandboxActive;
}

export interface ClippedName {
  text: string;
  clientWidth: number;
  scrollWidth: number;
}

export interface SignalsMeasurement {
  firstRowTop: number | null;
  rows: Array<{ height: number; text: string }>;
}

export interface PickBoardCard {
  key: string;
  top: number;
  relativeTop: number;
}

export type PickBoardMeasurement =
  | { missingDetail: true }
  | {
      missingDetail: false;
      detailTop: number;
      firstCard: PickBoardCard | null;
      rows: Array<{ id: string; height: number }>;
      cells: Array<{ height: number; text: string }>;
      clippedNames: ClippedName[];
      truncatedNames: string[];
    };

export interface ResearchMeasurement {
  present: true;
  chart: {
    top: number;
    dense: boolean;
    hideResults: boolean;
    scroll: {
      clientWidth: number;
      scrollWidth: number;
      overflowX: string;
    } | null;
  } | null;
  bars: Array<{ width: number; height: number }>;
  ownLineTicks: number;
  weather: string[];
  correlated: Array<{ key: string; height: number }>;
  marketStrip: {
    clientWidth: number;
    scrollWidth: number;
    scrollable: boolean;
    overflowX: string;
    chipCount: number;
    chipHeights: number[];
    hasActive: boolean;
  } | null;
  beatOwnLine: string | null;
  oppDefense: { present: true; bars: number } | null;
  clippedNames: ClippedName[];
  minFontSize: number | null;
  minFontText: string;
}

export interface LayoutText {
  selector: string;
  text: string;
  fontSize: number;
  fontWeight: number;
  lineCount: number;
  maxLineWidth: number;
  wordCount: number;
  clientWidth: number;
  scrollWidth: number;
  overflowX: string;
  inScrollContainer: boolean;
  textOverflow: string;
  whiteSpace: string;
  lineClamp: number | null;
  hasTitle: boolean;
  hasAriaLabel: boolean;
  ancestorHasTitle: boolean;
  ancestorHasAriaLabel: boolean;
  srOnly: boolean;
  color: string;
  background: string | null;
  backgroundUnmeasured: boolean;
}

export interface LayoutBox {
  selector: string;
  clientWidth: number;
  scrollWidth: number;
  overflowX: string;
  inScrollContainer: boolean;
  childCount: number;
}

export interface LayoutContrast {
  color: string;
  background: string | null;
  fontSize: number;
  fontWeight: number;
  sample: string;
  count: number;
}

export interface LayoutPrimaryAction {
  selector: string;
  text: string;
}

export interface LayoutMeasurement {
  pageHeight: number;
  texts: LayoutText[];
  boxes: LayoutBox[];
  contrast: LayoutContrast[];
  primaryActions: LayoutPrimaryAction[];
}

export interface PageMeasurement {
  innerWidth: number;
  scrollWidth: number;
  bodyScrollWidth: number;
  overflow: number;
  scrollY: number;
  pickBoard: PickBoardMeasurement | null;
  signals: SignalsMeasurement | null;
  research?: ResearchMeasurement | null;
  layout?: LayoutMeasurement | null;
}

export interface ClipRect {
  x: number;
  y: number;
  width: number;
  height: number;
}

export type Action =
  { kind: "wait"; target: string } | { kind: "click"; target: string } | { kind: "scroll"; target: string };

export function parseAction(action: string): Action {
  const separator = action.indexOf(":");
  if (separator < 0) {
    throw new Error(`invalid action "${action}"; expected kind:target`);
  }
  const kind = action.slice(0, separator);
  const target = action.slice(separator + 1);
  if (kind === "wait" || kind === "click" || kind === "scroll") {
    return { kind, target };
  }
  throw new Error(`unknown action kind: ${kind}`);
}

export interface DevToolsTarget {
  type?: string;
  webSocketDebuggerUrl?: string;
}

export interface CDPMethodMap {
  "Page.enable": { params: Record<string, never>; result: Record<string, never> };
  "Runtime.enable": { params: Record<string, never>; result: Record<string, never> };
  "Network.enable": { params: Record<string, never>; result: Record<string, never> };
  "Network.clearBrowserCookies": { params: Record<string, never>; result: Record<string, never> };
  "Network.setBlockedURLs": { params: { urls: string[] }; result: Record<string, never> };
  "Network.setCookie": {
    params: { name: string; value: string; url: string; path: string };
    result: { success?: boolean };
  };
  "Emulation.setDeviceMetricsOverride": {
    params: {
      width: number;
      height: number;
      deviceScaleFactor: number;
      mobile: boolean;
      screenWidth: number;
      screenHeight: number;
    };
    result: Record<string, never>;
  };
  "Page.bringToFront": { params: Record<string, never>; result: Record<string, never> };
  "Page.navigate": {
    params: { url: string };
    result: { frameId?: string; loaderId?: string; errorText?: string };
  };
  "Page.captureScreenshot": {
    params: {
      format: "png";
      clip?: { x: number; y: number; width: number; height: number; scale: number };
      captureBeyondViewport?: boolean;
    };
    result: { data: string };
  };
  "Browser.grantPermissions": {
    params: { origin: string; permissions: string[] };
    result: Record<string, never>;
  };
  "Network.getRequestPostData": {
    params: { requestId: string };
    result: { postData?: string };
  };
  "Runtime.evaluate": {
    params: { expression: string; awaitPromise: boolean; returnByValue: boolean };
    result: {
      result: { type: string; value?: unknown };
      exceptionDetails?: unknown;
    };
  };
}

export type CDPMethod = keyof CDPMethodMap;

export interface CDPEventMap {
  "Page.loadEventFired": { timestamp: number };
  "Network.requestWillBeSent": {
    requestId?: string;
    timestamp?: number;
    request?: {
      url?: string;
      method?: string;
      postData?: string | null;
    };
  };
}

export type CDPEvent = keyof CDPEventMap;

export interface StoppableResource {
  stop(): Promise<void>;
}

export interface SandboxHandle extends StoppableResource {
  base: string;
  workDir: string;
}

export interface ChromeHandle extends StoppableResource {
  cdp: CDP;
}

export interface CDPMessage {
  id?: number;
  method?: string;
  params?: unknown;
  result?: unknown;
  error?: unknown;
}

export interface PendingCall {
  resolve(value: unknown): void;
  reject(error: Error): void;
  timer: NodeJS.Timeout;
}

const MAX_ROW_HEIGHT = 64;
const MAX_WRAPPED_ROW_HEIGHT = 80;
const MAX_FIRST_CARD_OFFSET = 128;
const MAX_SIGNAL_FIRST_ROW_TOP = 128;
const MIN_PICK_CELL_HEIGHT = 44;
const MIN_TEXT_SIZE = 11;
const DEFAULT_CDP_TIMEOUT_MS = 30000;

// The first market card is measured from the top of #pick-detail, where the
// phone detail chrome (sticky game header + market tabs) owns this budget.
const PICK_DETAIL_BUDGET_NOTE = "first market card offset is measured from #pick-detail's top";

export function rowLimit(width: number): number {
  return width < 412 ? MAX_WRAPPED_ROW_HEIGHT : MAX_ROW_HEIGHT;
}

export function errorMessage(error: unknown): string {
  return error instanceof Error ? error.message : String(error);
}

export function isMainModule(moduleUrl: string): boolean {
  const entry = process.argv[1];
  if (!entry) {
    return false;
  }
  return path.resolve(entry) === fileURLToPath(moduleUrl);
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

const activeResources = new Set<StoppableResource>();
let signalHandlersInstalled = false;
let stopAllPromise: Promise<void> | null = null;
let shuttingDown = false;

async function handleSignal(exitCode: number): Promise<void> {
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

function registerResource(resource: StoppableResource): void {
  activeResources.add(resource);
  installSignalHandlers();
}

function unregisterResource(resource: StoppableResource): void {
  activeResources.delete(resource);
  if (activeResources.size === 0) {
    uninstallSignalHandlers();
  }
}

export async function stopAll(): Promise<void> {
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

export async function bundledChromeCandidates(
  cacheRoot: string = path.join(repoRoot, ".cache", "browsers"),
): Promise<string[]> {
  const shellRoot = path.join(cacheRoot, "chrome-headless-shell");
  let entries: string[];
  try {
    entries = await readdir(shellRoot);
  } catch {
    return [];
  }
  const sorted = [...entries].sort((a, b) => b.localeCompare(a, undefined, { numeric: true }));
  const candidates: string[] = [];
  for (const buildDir of sorted) {
    for (const archDir of [
      "chrome-headless-shell-linux64",
      "chrome-headless-shell-mac-arm64",
      "chrome-headless-shell-mac-x64",
    ]) {
      const bin = path.join(shellRoot, buildDir, archDir, "chrome-headless-shell");
      try {
        await access(bin, fsConstants.X_OK);
        candidates.push(bin);
      } catch {
        // Skip builds for other platforms.
      }
    }
  }
  return candidates;
}

export function chromeLaunchArgs(chromePath: string, userDataDir: string): string[] {
  const args: string[] = [];
  if (!path.basename(chromePath).startsWith("chrome-headless-shell")) {
    args.push("--headless=new");
  }
  args.push(
    "--disable-gpu",
    "--no-sandbox",
    "--hide-scrollbars",
    "--disable-extensions",
    "--no-first-run",
    "--no-default-browser-check",
    "--remote-debugging-port=0",
    `--user-data-dir=${userDataDir}`,
    "about:blank",
  );
  return args;
}

export async function playwrightChromeCandidates(dirs?: string[]): Promise<string[]> {
  const roots = dirs ?? [
    process.env.PLAYWRIGHT_BROWSERS_PATH ?? "",
    path.join(os.homedir(), ".cache", "ms-playwright"),
    path.join(os.homedir(), "Library", "Caches", "ms-playwright"),
  ];
  const seen = new Set<string>();
  const candidates: string[] = [];
  for (const root of roots) {
    if (!root || seen.has(root)) {
      continue;
    }
    seen.add(root);
    let entries: string[];
    try {
      entries = await readdir(root);
    } catch {
      continue;
    }
    const chromiumDirs = entries
      .filter((entry) => /^chromium-\d+$/.test(entry))
      .sort(
        (a, b) => Number.parseInt(b.slice("chromium-".length), 10) - Number.parseInt(a.slice("chromium-".length), 10),
      );
    for (const rev of chromiumDirs) {
      candidates.push(
        path.join(root, rev, "chrome-linux64", "chrome"),
        path.join(root, rev, "chrome-linux", "chrome"),
        path.join(
          root,
          rev,
          "chrome-mac-arm64",
          "Google Chrome for Testing.app",
          "Contents",
          "MacOS",
          "Google Chrome for Testing",
        ),
        path.join(root, rev, "chrome-mac", "Chromium.app", "Contents", "MacOS", "Chromium"),
      );
    }
  }
  return candidates;
}

export async function findChrome(): Promise<string> {
  const candidates: string[] = [];
  if (process.env.CHROME_BIN) {
    candidates.push(process.env.CHROME_BIN);
  }
  candidates.push(...(await bundledChromeCandidates()));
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
  candidates.push(...(await playwrightChromeCandidates()));
  for (const candidate of candidates) {
    try {
      await access(candidate, fsConstants.X_OK);
      return candidate;
    } catch {
      // Try the next browser path.
    }
  }
  throw new Error('Chrome not found; run "mise run browser-install" or set CHROME_BIN');
}

function freePort(): Promise<number> {
  return new Promise((resolve, reject) => {
    const server = net.createServer();
    server.on("error", reject);
    server.listen(0, "127.0.0.1", () => {
      const address = server.address();
      if (!address || typeof address === "string") {
        server.close();
        reject(new Error("could not determine a free port"));
        return;
      }
      server.close(() => resolve(address.port));
    });
  });
}

function processExited(proc: ChildProcess): boolean {
  return proc.exitCode !== null || proc.signalCode !== null;
}

function waitForExit(proc: ChildProcess, timeoutMs: number): Promise<boolean> {
  if (processExited(proc)) {
    return Promise.resolve(true);
  }
  return new Promise((resolve) => {
    let settled = false;
    const finish = (exited: boolean): void => {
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

async function terminateProcess(proc: ChildProcess, graceMs: number): Promise<void> {
  if (processExited(proc)) {
    return;
  }
  proc.kill("SIGTERM");
  if (!(await waitForExit(proc, graceMs))) {
    proc.kill("SIGKILL");
    await waitForExit(proc, 1000);
  }
}

async function waitForHealth(base: string, server: ChildProcess, readLog: () => string): Promise<void> {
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

export async function startSandbox(): Promise<SandboxHandle> {
  const tmpRoot = path.join(repoRoot, "tmp");
  await mkdir(tmpRoot, { recursive: true });
  const workDir = await mkdtemp(path.join(tmpRoot, "phone-audit-"));
  let server: ChildProcess | undefined;
  let stopPromise: Promise<void> | undefined;
  // Register before the build and health wait so an interrupt during the
  // slowest startup steps still stops the server and removes the temp dir.
  const handle: SandboxHandle = {
    base: "",
    workDir,
    stop(): Promise<void> {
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
    const child = spawn(binary, [], {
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
    if (!child.stdout || !child.stderr) {
      throw new Error("sandbox server did not expose stdout and stderr");
    }
    server = child;
    const appendLog = (chunk: Buffer): void => {
      log += chunk.toString();
      if (log.length > 12000) {
        log = log.slice(-12000);
      }
    };
    child.stdout.on("data", appendLog);
    child.stderr.on("data", appendLog);

    const base = `http://127.0.0.1:${port}`;
    await waitForHealth(base, child, () => log);
    handle.base = base;
    return handle;
  } catch (error) {
    await handle.stop();
    throw error;
  }
}

export class CookieClient {
  base: string;
  cookies: Map<string, string>;

  constructor(base: string) {
    this.base = base;
    this.cookies = new Map();
  }

  absorb(response: Response): void {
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

  cookieHeader(): string {
    return [...this.cookies].map(([name, value]) => `${name}=${value}`).join("; ");
  }

  async request(pathname: string, init: RequestInit = {}): Promise<Response> {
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

  async text(pathname: string): Promise<string> {
    const response = await this.request(pathname);
    const body = await response.text();
    if (!response.ok) {
      throw new Error(`GET ${pathname} returned ${response.status}`);
    }
    return body;
  }
}

export async function signIn(
  base: string,
  { email = "ada@sandbox.test", name = "Ada" }: { email?: string; name?: string } = {},
): Promise<CookieClient> {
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

// StateTarget names the sandbox state a review wants to inspect. An empty
// persona and group mean a signed-out page, which still reads the catalog while
// signed in.
export interface StateTarget {
  stage: string;
  persona: string;
  group: string;
}

export interface SelectedState {
  client: CookieClient;
  cookies: Map<string, string>;
  info: SandboxInfo;
  stage: string;
  persona: string;
  group: string;
  groupId: number;
  groupName: string;
}

export async function readSandboxInfo(
  client: CookieClient,
  { reuse = false }: { reuse?: boolean } = {},
): Promise<SandboxInfo> {
  const reject = (detail: string): Error => new Error(`not a sandbox server: ${client.base} (${detail})`);
  let response: Response;
  try {
    response = await client.request("/dev/sandbox/info");
  } catch (error) {
    throw reject(`GET /dev/sandbox/info failed: ${errorMessage(error)}`);
  }
  const body = await response.text();
  if (!response.ok) {
    if (reuse) {
      throw reject(`GET /dev/sandbox/info returned ${response.status}`);
    }
    throw new Error(`GET /dev/sandbox/info returned ${response.status}: ${body.slice(0, 200)}`);
  }
  let info: unknown;
  try {
    info = JSON.parse(body) as unknown;
  } catch {
    throw reject("GET /dev/sandbox/info was not JSON");
  }
  const mode =
    typeof info === "object" && info !== null && "mode" in info ? (info as { mode?: unknown }).mode : undefined;
  if (mode !== "sandbox") {
    throw reject(`mode is ${JSON.stringify(mode)}`);
  }
  return parseSandboxInfo(info);
}

async function postSandboxForm(client: CookieClient, pathname: string, fields: Record<string, string>): Promise<void> {
  const response = await client.request(pathname, {
    method: "POST",
    headers: {
      "Content-Type": "application/x-www-form-urlencoded",
      "Hx-Request": "true",
    },
    body: new URLSearchParams(fields).toString(),
  });
  const body = await response.text();
  if (!response.ok) {
    throw new Error(`POST ${pathname} returned ${response.status}: ${body.slice(0, 200)}`);
  }
}

interface ResolvedStateGroup {
  groupId: number;
  groupName: string;
}

function resolveStateGroup(info: SandboxInfo, persona: string, group: string): ResolvedStateGroup {
  const entry = info.personas.find((candidate) => candidate.id === persona);
  if (!entry) {
    const names = info.personas.map((candidate) => candidate.id).sort();
    const available = names.length > 0 ? names.join(", ") : "none";
    throw new Error(`selectState: unknown persona "${persona}"; available: ${available}`);
  }
  const resolved = entry.groups.find((candidate) => candidate.scope === group);
  if (!resolved) {
    throw new Error(`selectState: persona "${persona}" has no group scope "${group}"`);
  }
  if (resolved.groupId <= 0) {
    throw new Error(`selectState: persona "${persona}" group "${group}" has no resolved group id`);
  }
  return { groupId: resolved.groupId, groupName: resolved.groupName };
}

// selectState moves one CookieClient to the requested stage, persona, and
// group using the sandbox's own controls, re-reading the info route after each
// change so reissued cookies land in the jar. It validates the active persona
// and group id from the info route and returns the cookie snapshot a page open
// should push into Chrome; signed-out targets return no cookies while leaving
// the jar intact for the next catalog read.
export async function selectState(client: CookieClient, target: StateTarget): Promise<SelectedState> {
  const { stage, persona, group } = target;
  if (!stage) {
    throw new Error("selectState requires a stage");
  }
  if (!persona && group) {
    throw new Error(`selectState: group "${group}" requires a persona`);
  }
  if (persona && !group) {
    throw new Error(`selectState: persona "${persona}" requires a group`);
  }

  let info = await readSandboxInfo(client);
  if (info.stage !== stage) {
    await postSandboxForm(client, "/dev/sandbox/stage", { stage });
    info = await readSandboxInfo(client);
  }
  if (info.stage !== stage) {
    throw new Error(`selectState: sandbox stage is "${info.stage}" after switching to "${stage}"`);
  }

  if (!persona) {
    return {
      client,
      cookies: new Map(),
      info,
      stage,
      persona: "",
      group: "",
      groupId: 0,
      groupName: "",
    };
  }

  if (info.active.persona !== persona) {
    await postSandboxForm(client, "/dev/sandbox/persona", { persona });
    info = await readSandboxInfo(client);
  }
  if (info.active.persona !== persona) {
    throw new Error(
      `selectState: active persona is "${info.active.persona || "(none)"}" after switching to "${persona}"`,
    );
  }

  const resolved = resolveStateGroup(info, persona, group);
  if (info.active.groupId !== resolved.groupId) {
    await postSandboxForm(client, "/groups/switch", { group_id: String(resolved.groupId) });
    info = await readSandboxInfo(client);
  }
  if (info.active.persona !== persona || info.active.groupId !== resolved.groupId) {
    throw new Error(
      `selectState: active state is persona "${info.active.persona || "(none)"}" ` +
        `group ${info.active.groupId} (${info.active.groupName || "unnamed"}), ` +
        `expected persona "${persona}" group ${resolved.groupId} (${resolved.groupName})`,
    );
  }

  return {
    client,
    cookies: new Map(client.cookies),
    info,
    stage,
    persona,
    group,
    groupId: resolved.groupId,
    groupName: info.active.groupName || resolved.groupName,
  };
}

export class CDP {
  ws: WebSocket;
  nextID: number;
  pending: Map<number, PendingCall>;
  handlers: Map<string, Array<(params: unknown) => void>>;
  closed: boolean;
  ready: Promise<void>;

  constructor(url: string, socket: WebSocket = new WebSocket(url)) {
    this.ws = socket;
    this.nextID = 0;
    this.pending = new Map();
    this.handlers = new Map();
    this.closed = false;
    this.ready = new Promise((resolve, reject) => {
      let settled = false;
      const resolveReady = (): void => {
        if (settled) {
          return;
        }
        settled = true;
        resolve();
      };
      const rejectReady = (error: Error): void => {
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
      if (typeof event.data !== "string") {
        return;
      }
      const parsed: unknown = JSON.parse(event.data);
      if (typeof parsed !== "object" || parsed === null) {
        return;
      }
      const message = parsed as CDPMessage;
      if (typeof message.id === "number" && this.pending.has(message.id)) {
        const pending = this.pending.get(message.id);
        if (!pending) {
          return;
        }
        this.pending.delete(message.id);
        clearTimeout(pending.timer);
        if (message.error) {
          pending.reject(new Error(JSON.stringify(message.error)));
        } else {
          pending.resolve(message.result);
        }
        return;
      }
      if (typeof message.method !== "string") {
        return;
      }
      for (const handler of this.handlers.get(message.method) ?? []) {
        handler(message.params);
      }
    });
  }

  rejectPending(error: Error): void {
    this.closed = true;
    for (const [id, pending] of this.pending) {
      clearTimeout(pending.timer);
      this.pending.delete(id);
      pending.reject(error);
    }
  }

  async send<M extends CDPMethod>(
    method: M,
    params: CDPMethodMap[M]["params"],
    timeoutMs = DEFAULT_CDP_TIMEOUT_MS,
  ): Promise<CDPMethodMap[M]["result"]> {
    await this.ready;
    if (this.closed) {
      throw new Error("Chrome DevTools socket closed");
    }
    const id = ++this.nextID;
    return new Promise<CDPMethodMap[M]["result"]>((resolve, reject) => {
      const timer = setTimeout(() => {
        if (!this.pending.has(id)) {
          return;
        }
        this.pending.delete(id);
        reject(new Error(`CDP ${method} timed out after ${timeoutMs}ms`));
      }, timeoutMs);
      this.pending.set(id, {
        resolve: (value) => resolve(value as CDPMethodMap[M]["result"]),
        reject,
        timer,
      });
      try {
        this.ws.send(JSON.stringify({ id, method, params }));
      } catch (error) {
        clearTimeout(timer);
        this.pending.delete(id);
        reject(error instanceof Error ? error : new Error(String(error)));
      }
    });
  }

  on(method: CDPEvent, handler: (params: unknown) => void): void {
    const list = this.handlers.get(method) ?? [];
    list.push(handler);
    this.handlers.set(method, list);
  }

  off(method: CDPEvent, handler: (params: unknown) => void): void {
    const list = this.handlers.get(method);
    const index = list ? list.indexOf(handler) : -1;
    if (list && index >= 0) {
      list.splice(index, 1);
    }
  }

  once<E extends CDPEvent>(method: E, timeoutMs = 15000): { promise: Promise<CDPEventMap[E]>; cancel: () => void } {
    let handler: (params: unknown) => void;
    let timer: NodeJS.Timeout | undefined;
    const promise = new Promise<CDPEventMap[E]>((resolve, reject) => {
      const remove = (): void => {
        const list = this.handlers.get(method);
        const index = list ? list.indexOf(handler) : -1;
        if (list && index >= 0) {
          list.splice(index, 1);
        }
      };
      handler = (params) => {
        if (timer) {
          clearTimeout(timer);
        }
        remove();
        resolve(params as CDPEventMap[E]);
      };
      timer = setTimeout(() => {
        remove();
        reject(new Error(`timed out waiting for ${method}`));
      }, timeoutMs);
      this.on(method, handler);
    });
    const cancel = (): void => {
      if (timer) {
        clearTimeout(timer);
      }
      const list = this.handlers.get(method);
      const index = list ? list.indexOf(handler) : -1;
      if (list && index >= 0) {
        list.splice(index, 1);
      }
    };
    return { promise, cancel };
  }
}

async function readDevToolsPort(userDataDir: string): Promise<number | null> {
  const raw = await readFile(path.join(userDataDir, "DevToolsActivePort"), "utf8");
  const [portLine] = raw.split(/\r?\n/);
  const port = Number.parseInt(portLine, 10);
  if (!Number.isInteger(port) || port <= 0) {
    return null;
  }
  return port;
}

export async function launchChrome(chromePath: string): Promise<ChromeHandle> {
  const userDataDir = await mkdtemp(path.join(os.tmpdir(), "parlay-phone-audit-"));
  let proc: ChildProcess | undefined;
  let cdp: CDP | undefined;
  let stopPromise: Promise<void> | undefined;
  // Register before Chrome spawns so an interrupt during startup still kills
  // the browser and removes the temp user-data dir.
  const handle: StoppableResource = {
    stop(): Promise<void> {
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
    proc = spawn(chromePath, chromeLaunchArgs(chromePath, userDataDir), { stdio: "ignore" });

    let target: DevToolsTarget | undefined;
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
          const targets: unknown = await response.json();
          if (Array.isArray(targets)) {
            target = targets
              .filter(isDevToolsTarget)
              .find((entry) => entry.type === "page" && typeof entry.webSocketDebuggerUrl === "string");
            if (target) {
              break;
            }
          }
        }
      } catch {
        // DevTools endpoint is not ready yet.
      }
      await sleep(100);
    }
    if (!target?.webSocketDebuggerUrl) {
      throw new Error("Chrome DevTools endpoint did not become ready");
    }

    cdp = new CDP(target.webSocketDebuggerUrl);
    await cdp.send("Page.enable", {});
    await cdp.send("Runtime.enable", {});
    await cdp.send("Network.enable", {});
    await cdp.send("Network.setBlockedURLs", { urls: ["https://*", "*espncdn.com*"] });

    return { cdp, stop: () => handle.stop() };
  } catch (error) {
    await handle.stop();
    throw error;
  }
}

function isDevToolsTarget(value: unknown): value is DevToolsTarget {
  return typeof value === "object" && value !== null;
}

export async function evaluate<T>(cdp: CDP, expression: string, awaitPromise = false): Promise<T> {
  const result = await cdp.send("Runtime.evaluate", {
    expression,
    awaitPromise,
    returnByValue: true,
  });
  if (result.exceptionDetails) {
    throw new Error(`page evaluate failed: ${JSON.stringify(result.exceptionDetails)}`);
  }
  return result.result.value as T;
}

export interface OpenPageOptions {
  base?: string;
  viewport?: Viewport;
  cookies?: Map<string, string> | Record<string, string>;
}

export async function openPage(cdp: CDP, { base, viewport, cookies }: OpenPageOptions = {}): Promise<CDP> {
  if (cookies) {
    if (!base) {
      throw new Error("openPage requires a base URL when setting cookies");
    }
    const entries = cookies instanceof Map ? cookies : Object.entries(cookies);
    // A shared browser can carry cookies from an earlier state, so each open
    // starts from an empty jar; an empty map opens a signed-out page.
    await cdp.send("Network.clearBrowserCookies", {});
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

export async function navigate(cdp: CDP, url: string): Promise<void> {
  const loaded = cdp.once("Page.loadEventFired", 20000);
  let result: CDPMethodMap["Page.navigate"]["result"];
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

export async function setTheme(cdp: CDP, theme: string): Promise<void> {
  await evaluate(
    cdp,
    `(async () => {
      document.documentElement.dataset.theme = ${JSON.stringify(theme)};
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      for (const anim of document.getAnimations()) {
        anim.finish();
      }
      return true;
    })()`,
    true,
  );
}

const SIGNALS_BLOCK = `
      const signalRows = [...document.querySelectorAll("[data-signal-row]")].filter(visible);
      const firstGroup = [...document.querySelectorAll("[data-promising-story-group]")].filter(visible)[0];
      const firstSignalItem = firstGroup || signalRows[0] || null;
      result.signals = {
        firstRowTop: firstSignalItem
          ? firstSignalItem.getBoundingClientRect().top + window.scrollY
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

const LAYOUT_BLOCK = `
      const layoutSelector = (el) => {
        const escapeIdent = (value) =>
          typeof CSS !== "undefined" && CSS.escape ? CSS.escape(value) : value;
        if (el.id) {
          return "#" + escapeIdent(el.id);
        }
        const parts = [];
        let node = el;
        while (node && node.nodeType === 1 && node !== document.documentElement) {
          if (node !== el && node.id) {
            parts.unshift("#" + escapeIdent(node.id));
            break;
          }
          let part = (node.tagName || "node").toLowerCase();
          const parent = node.parentElement;
          if (parent) {
            let index = 1;
            for (let sibling = node.previousElementSibling; sibling; sibling = sibling.previousElementSibling) {
              if (sibling.tagName === node.tagName) {
                index += 1;
              }
            }
            let sameTag = 0;
            for (const child of parent.children) {
              if (child.tagName === node.tagName) {
                sameTag += 1;
              }
            }
            if (sameTag > 1) {
              part += ":nth-of-type(" + index + ")";
            }
          }
          parts.unshift(part);
          node = parent;
        }
        return parts.length > 0 ? parts.join(" > ") : (el.tagName || "node").toLowerCase();
      };
      const layoutParseColor = (value) => {
        const text = String(value || "").trim().toLowerCase();
        if (!text || text === "transparent") {
          return { r: 0, g: 0, b: 0, a: 0 };
        }
        const open = text.indexOf("(");
        const close = text.lastIndexOf(")");
        if (open <= 0 || close <= open) {
          return null;
        }
        const name = text.slice(0, open).trim();
        const body = text.slice(open + 1, close).split("/").join(" ");
        const parts = body.replace(/,/g, " ").split(" ").filter((part) => part.length > 0);
        const channel = (part, scale) => {
          const parsed = Number.parseFloat(part);
          if (!Number.isFinite(parsed)) {
            return Number.NaN;
          }
          return part.endsWith("%") ? (parsed / 100) * scale : parsed;
        };
        const alpha = (part) => {
          if (!part) {
            return 1;
          }
          const parsed = Number.parseFloat(part);
          if (!Number.isFinite(parsed)) {
            return Number.NaN;
          }
          return part.endsWith("%") ? parsed / 100 : parsed;
        };
        let r;
        let g;
        let b;
        let a;
        if (name === "rgb" || name === "rgba") {
          if (parts.length < 3) {
            return null;
          }
          r = channel(parts[0], 255);
          g = channel(parts[1], 255);
          b = channel(parts[2], 255);
          a = alpha(parts[3]);
        } else if (name === "color" && parts[0] === "srgb") {
          if (parts.length < 4) {
            return null;
          }
          r = channel(parts[1], 255);
          g = channel(parts[2], 255);
          b = channel(parts[3], 255);
          a = alpha(parts[4]);
        } else {
          return null;
        }
        if (!Number.isFinite(r) || !Number.isFinite(g) || !Number.isFinite(b) || !Number.isFinite(a)) {
          return null;
        }
        return { r, g, b, a: Math.max(0, Math.min(1, a)) };
      };
      const layoutColorCache = new Map();
      let layoutColorContext = null;
      const layoutResolveColor = (value) => {
        const raw = String(value || "").trim();
        if (layoutColorCache.has(raw)) {
          return layoutColorCache.get(raw);
        }
        let parsed = layoutParseColor(raw);
        if (!parsed && raw) {
          if (!layoutColorContext) {
            const canvas = document.createElement("canvas");
            canvas.width = 1;
            canvas.height = 1;
            layoutColorContext = canvas.getContext("2d", { willReadFrequently: true });
          }
          if (layoutColorContext) {
            layoutColorContext.clearRect(0, 0, 1, 1);
            layoutColorContext.fillStyle = "rgba(0, 0, 0, 0)";
            layoutColorContext.fillStyle = raw;
            layoutColorContext.fillRect(0, 0, 1, 1);
            const data = layoutColorContext.getImageData(0, 0, 1, 1).data;
            parsed = { r: data[0], g: data[1], b: data[2], a: data[3] / 255 };
            if (parsed.a === 0 && raw !== "transparent") {
              parsed = null;
            }
          }
        }
        layoutColorCache.set(raw, parsed);
        return parsed;
      };
      const layoutFormatColor = (color) => {
        const r = Math.round(color.r);
        const g = Math.round(color.g);
        const b = Math.round(color.b);
        if (color.a >= 0.999) {
          return "rgb(" + r + ", " + g + ", " + b + ")";
        }
        return "rgba(" + r + ", " + g + ", " + b + ", " + Number(color.a.toFixed(3)) + ")";
      };
      const layoutComposite = (top, bottom) => {
        const a = top.a + bottom.a * (1 - top.a);
        if (a <= 0) {
          return { r: 0, g: 0, b: 0, a: 0 };
        }
        return {
          r: (top.r * top.a + bottom.r * bottom.a * (1 - top.a)) / a,
          g: (top.g * top.a + bottom.g * bottom.a * (1 - top.a)) / a,
          b: (top.b * top.a + bottom.b * bottom.a * (1 - top.a)) / a,
          a,
        };
      };
      const layoutResolveBackground = (el) => {
        let acc = { r: 0, g: 0, b: 0, a: 0 };
        let node = el;
        let unmeasured = false;
        while (node && node.nodeType === 1) {
          const style = getComputedStyle(node);
          const image = style.backgroundImage || "none";
          if (image !== "none" && acc.a < 0.999) {
            unmeasured = true;
            break;
          }
          const backgroundColor = String(style.backgroundColor || "").trim();
          const layer = layoutResolveColor(backgroundColor);
          if (!layer && backgroundColor && backgroundColor !== "transparent" && backgroundColor !== "rgba(0, 0, 0, 0)") {
            unmeasured = true;
            break;
          }
          if (layer && layer.a > 0) {
            acc = layoutComposite(acc, layer);
            if (acc.a >= 0.999) {
              acc.a = 1;
              break;
            }
          }
          if (node === document.documentElement) {
            break;
          }
          node = node.parentElement;
        }
        if (unmeasured) {
          return { background: null, backgroundUnmeasured: true };
        }
        if (acc.a < 0.999) {
          acc = layoutComposite(acc, { r: 255, g: 255, b: 255, a: 1 });
        }
        return { background: layoutFormatColor(acc), backgroundUnmeasured: false };
      };
      const layoutOwnAttribute = (el, name) => {
        const value = el.getAttribute(name);
        return Boolean(value && value.trim().length > 0);
      };
      const layoutAncestorAttribute = (el, name) => {
        let node = el.parentElement;
        while (node && node.nodeType === 1) {
          const value = node.getAttribute(name);
          if (value && value.trim().length > 0) {
            return true;
          }
          if (node === document.documentElement) {
            break;
          }
          node = node.parentElement;
        }
        return false;
      };
      const layoutInScrollContainer = (el) => {
        let node = el.parentElement;
        while (node && node.nodeType === 1) {
          const overflowX = String(getComputedStyle(node).overflowX || "").trim().toLowerCase();
          if (overflowX === "auto" || overflowX === "scroll") {
            return true;
          }
          if (node === document.documentElement) {
            break;
          }
          node = node.parentElement;
        }
        return false;
      };
      const layoutLineGeometry = (el) => {
        const rects = [];
        for (const child of el.childNodes) {
          if (child.nodeType !== Node.TEXT_NODE) {
            continue;
          }
          if (!(child.textContent || "").trim()) {
            continue;
          }
          const range = document.createRange();
          range.selectNodeContents(child);
          for (const rect of range.getClientRects()) {
            if (rect.width > 0 && rect.height > 0) {
              rects.push(rect);
            }
          }
        }
        if (rects.length === 0) {
          const rect = el.getBoundingClientRect();
          return { lineCount: 1, maxLineWidth: rect.width };
        }
        rects.sort((a, b) => a.top - b.top || a.left - b.left);
        const lines = [];
        for (const rect of rects) {
          let line = null;
          for (const candidate of lines) {
            const overlap = Math.min(candidate.bottom, rect.bottom) - Math.max(candidate.top, rect.top);
            const minHeight = Math.min(candidate.bottom - candidate.top, rect.height);
            if (overlap > minHeight * 0.5) {
              line = candidate;
              break;
            }
          }
          if (!line) {
            line = { top: rect.top, bottom: rect.bottom, left: rect.left, right: rect.right };
            lines.push(line);
          } else {
            line.top = Math.min(line.top, rect.top);
            line.bottom = Math.max(line.bottom, rect.bottom);
            line.left = Math.min(line.left, rect.left);
            line.right = Math.max(line.right, rect.right);
          }
        }
        let maxLineWidth = 0;
        for (const line of lines) {
          maxLineWidth = Math.max(maxLineWidth, line.right - line.left);
        }
        return { lineCount: lines.length, maxLineWidth };
      };
      const layoutTextNodes = [];
      const layoutSeen = new Set();
      const layoutWalker = document.createTreeWalker(
        document.body || document.documentElement,
        NodeFilter.SHOW_TEXT
      );
      let layoutNode;
      while ((layoutNode = layoutWalker.nextNode())) {
        const parent = layoutNode.parentElement;
        if (!parent) {
          continue;
        }
        const tag = (parent.tagName || "").toLowerCase();
        if (tag === "script" || tag === "style" || tag === "noscript" || tag === "template" || tag === "title" || tag === "option") {
          continue;
        }
        if (!(layoutNode.textContent || "").trim()) {
          continue;
        }
        if (layoutSeen.has(parent)) {
          continue;
        }
        layoutSeen.add(parent);
        layoutTextNodes.push(parent);
      }
      const layoutTexts = [];
      const layoutContrast = new Map();
      for (const el of layoutTextNodes) {
        if (!visible(el)) {
          continue;
        }
        const style = getComputedStyle(el);
        const rect = el.getBoundingClientRect();
        let rawText = "";
        for (const child of el.childNodes) {
          if (child.nodeType === Node.TEXT_NODE) {
            rawText += child.textContent || "";
          }
        }
        const normalizedText = rawText.trim().replace(/\\s+/g, " ");
        const text = normalizedText.slice(0, 120);
        if (!text) {
          continue;
        }
        const wordCount = normalizedText.length === 0 ? 0 : normalizedText.split(" ").length;
        const fontSizeValue = Number.parseFloat(style.fontSize);
        const fontSize = Number.isFinite(fontSizeValue) ? fontSizeValue : 0;
        const weightText = style.fontWeight;
        const fontWeight =
          weightText === "bold"
            ? 700
            : weightText === "normal"
              ? 400
              : Number.parseInt(weightText, 10) || 400;
        const clampRaw = (
          style.getPropertyValue("-webkit-line-clamp") || style.getPropertyValue("line-clamp") || ""
        ).trim();
        const parsedClamp = Number.parseInt(clampRaw, 10);
        const lineClamp = Number.isFinite(parsedClamp) && parsedClamp > 0 ? parsedClamp : null;
        const clip = (style.clip || "").split(" ").join("");
        const srOnly =
          (rect.width <= 1 && rect.height <= 1) ||
          (style.overflow === "hidden" && clip === "rect(0px,0px,0px,0px)") ||
          style.clipPath === "inset(50%)" ||
          el.closest(".sr-only") !== null;
        const geometry = layoutLineGeometry(el);
        const clientWidth = resolveLayoutWidth(el.clientWidth, rect.width);
        const scrollWidth = resolveLayoutWidth(el.scrollWidth, rect.width);
        const resolved = layoutResolveBackground(el);
        const isSvgText = el.namespaceURI === "http://www.w3.org/2000/svg";
        const svgFill = isSvgText && style.fill && style.fill !== "none" ? layoutResolveColor(style.fill) : null;
        const resolvedColor = svgFill ?? layoutResolveColor(style.color);
        const color = resolvedColor ? layoutFormatColor(resolvedColor) : style.color;
        const entry = {
          selector: layoutSelector(el),
          text,
          fontSize,
          fontWeight,
          lineCount: geometry.lineCount,
          maxLineWidth: geometry.maxLineWidth,
          wordCount,
          clientWidth,
          scrollWidth,
          overflowX: style.overflowX,
          inScrollContainer: layoutInScrollContainer(el),
          textOverflow: style.textOverflow,
          whiteSpace: style.whiteSpace,
          lineClamp,
          hasTitle: layoutOwnAttribute(el, "title"),
          hasAriaLabel: layoutOwnAttribute(el, "aria-label"),
          ancestorHasTitle: layoutAncestorAttribute(el, "title"),
          ancestorHasAriaLabel: layoutAncestorAttribute(el, "aria-label"),
          srOnly,
          color,
          background: resolved.background,
          backgroundUnmeasured: resolved.backgroundUnmeasured,
        };
        layoutTexts.push(entry);
        if (!srOnly) {
          const key =
            entry.color +
            "|" +
            (entry.background === null ? "unmeasured" : entry.background) +
            "|" +
            entry.fontSize +
            "|" +
            entry.fontWeight;
          const existing = layoutContrast.get(key);
          if (existing) {
            existing.count += 1;
          } else {
            layoutContrast.set(key, {
              color: entry.color,
              background: entry.background,
              fontSize: entry.fontSize,
              fontWeight: entry.fontWeight,
              sample: entry.selector,
              count: 1,
            });
          }
        }
      }
      const layoutBoxes = [];
      const layoutAll = document.body
        ? [document.body, ...document.body.querySelectorAll("*")]
        : [...document.documentElement.querySelectorAll("*")];
      for (const el of layoutAll) {
        if (typeof el.clientWidth !== "number") {
          continue;
        }
        if (el.scrollWidth <= el.clientWidth + 1) {
          continue;
        }
        if (!visible(el)) {
          continue;
        }
        layoutBoxes.push({
          selector: layoutSelector(el),
          clientWidth: el.clientWidth,
          scrollWidth: el.scrollWidth,
          overflowX: getComputedStyle(el).overflowX,
          inScrollContainer: layoutInScrollContainer(el),
          childCount: el.children.length,
        });
      }
      const primaryActions = [...(document.body ?? document.documentElement).querySelectorAll(".ui-btn--primary")]
        .filter((el) => visible(el))
        .map((el) => ({
          selector: layoutSelector(el),
          text: (el.innerText || el.textContent || "").trim().replace(/\\s+/g, " "),
        }));
      result.layout = {
        pageHeight: document.documentElement.scrollHeight,
        texts: layoutTexts,
        boxes: layoutBoxes,
        contrast: [...layoutContrast.values()],
        primaryActions,
      };`;

// Keep this as a template string, not a serialized function: the inner
// regexes above rely on this file's double escaping.
const PAGE_EXPRESSION = `(async () => {
    __HELPERS__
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

const MEASUREMENT_BLOCKS = new Set(["pickBoard", "signals", "research", "layout"]);

function measureExpression(blocks: MeasurementBlock[] = []): string {
  const wanted = new Set(blocks);
  for (const block of wanted) {
    if (!MEASUREMENT_BLOCKS.has(block)) {
      throw new Error(`unknown measurement block: ${block}`);
    }
  }
  const code: string[] = [];
  if (wanted.has("signals")) {
    code.push(SIGNALS_BLOCK);
  }
  if (wanted.has("pickBoard")) {
    code.push(PICK_BOARD_BLOCK);
  }
  if (wanted.has("research")) {
    code.push(RESEARCH_BLOCK);
  }
  if (wanted.has("layout")) {
    code.push(LAYOUT_BLOCK);
  }
  return PAGE_EXPRESSION.replace(
    "__HELPERS__",
    () => `const resolveLayoutWidth = ${resolveLayoutWidth.toString()};`,
  ).replace("__BLOCKS__", () => code.join("\n"));
}

function isRecord(value: unknown): value is Record<string, unknown> {
  return typeof value === "object" && value !== null && !Array.isArray(value);
}

function requireRecord(value: unknown, label: string): Record<string, unknown> {
  if (!isRecord(value)) {
    throw new Error(`${label} must be an object`);
  }
  return value;
}

function readField(record: Record<string, unknown>, key: string, label: string): unknown {
  if (!(key in record)) {
    throw new Error(`${label} is missing ${key}`);
  }
  return record[key];
}

function readString(record: Record<string, unknown>, key: string, label: string): string {
  const value = readField(record, key, label);
  if (typeof value !== "string") {
    throw new Error(`${label}.${key} must be a string`);
  }
  return value;
}

function readNumber(record: Record<string, unknown>, key: string, label: string): number {
  const value = readField(record, key, label);
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new Error(`${label}.${key} must be a finite number`);
  }
  return value;
}

function readBoolean(record: Record<string, unknown>, key: string, label: string): boolean {
  const value = readField(record, key, label);
  if (typeof value !== "boolean") {
    throw new Error(`${label}.${key} must be a boolean`);
  }
  return value;
}

function readArray(record: Record<string, unknown>, key: string, label: string): unknown[] {
  const value = readField(record, key, label);
  if (!Array.isArray(value)) {
    throw new Error(`${label}.${key} must be an array`);
  }
  return value;
}

function readStringArray(record: Record<string, unknown>, key: string, label: string): string[] {
  return readArray(record, key, label).map((entry, index) => {
    if (typeof entry !== "string") {
      throw new Error(`${label}.${key}[${index}] must be a string`);
    }
    return entry;
  });
}

function readMeasurementBlocks(record: Record<string, unknown>, key: string, label: string): MeasurementBlock[] {
  return readStringArray(record, key, label).map((value, index) => {
    if (value === "pickBoard" || value === "signals" || value === "research" || value === "layout") {
      return value;
    }
    throw new Error(`${label}.${key}[${index}] must be one of pickBoard, signals, research, layout`);
  });
}

function parseClippedNames(value: unknown, label: string): ClippedName[] {
  if (!Array.isArray(value)) {
    throw new Error(`${label} must be an array`);
  }
  return value.map((entry, index) => {
    const item = requireRecord(entry, `${label}[${index}]`);
    const itemLabel = `${label}[${index}]`;
    return {
      text: readString(item, "text", itemLabel),
      clientWidth: readNumber(item, "clientWidth", itemLabel),
      scrollWidth: readNumber(item, "scrollWidth", itemLabel),
    };
  });
}

export function parseSandboxInfo(value: unknown): SandboxInfo {
  const record = requireRecord(value, "sandbox info");
  const label = "sandbox info";
  const personasValue = readArray(record, "personas", label);
  const personas = personasValue.map((entry, index) => {
    const item = requireRecord(entry, `${label}.personas[${index}]`);
    const itemLabel = `${label}.personas[${index}]`;
    const id = readString(item, "id", itemLabel);
    const email = readString(item, "email", itemLabel);
    const name = readString(item, "name", itemLabel);
    const groups = readArray(item, "groups", itemLabel).map((groupValue, groupIndex) => {
      const groupLabel = `${itemLabel}.groups[${groupIndex}]`;
      const group = requireRecord(groupValue, groupLabel);
      return {
        scope: readString(group, "scope", groupLabel),
        groupId: readNumber(group, "groupId", groupLabel),
        groupName: readString(group, "groupName", groupLabel),
        default: readBoolean(group, "default", groupLabel),
      };
    });
    return { id, email, name, groups };
  });
  const buildRecord = requireRecord(readField(record, "build", label), `${label}.build`);
  const build: SandboxBuildInfo = {
    revision: readString(buildRecord, "revision", `${label}.build`),
    modified: readBoolean(buildRecord, "modified", `${label}.build`),
    goVersion: readString(buildRecord, "goVersion", `${label}.build`),
  };
  const fixturesRecord = requireRecord(readField(record, "fixtures", label), `${label}.fixtures`);
  const fixtures: Record<string, SandboxFixture> = {};
  for (const [name, fixtureValue] of Object.entries(fixturesRecord)) {
    const fixtureLabel = `${label}.fixtures.${name}`;
    const fixtureRecord = requireRecord(fixtureValue, fixtureLabel);
    fixtures[name] = {
      path: readString(fixtureRecord, "path", fixtureLabel),
      provenance: readString(fixtureRecord, "provenance", fixtureLabel),
      note: readString(fixtureRecord, "note", fixtureLabel),
    };
  }
  const scenarios = readArray(record, "scenarios", label).map((entry, index) => {
    const itemLabel = `${label}.scenarios[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      id: readString(item, "id", itemLabel),
      stage: readString(item, "stage", itemLabel),
      persona: readString(item, "persona", itemLabel),
      group: readString(item, "group", itemLabel),
      groupId: readNumber(item, "groupId", itemLabel),
      groupName: readString(item, "groupName", itemLabel),
      target: readString(item, "target", itemLabel),
      path: readString(item, "path", itemLabel),
      blocks: readMeasurementBlocks(item, "blocks", itemLabel),
      actions: readStringArray(item, "actions", itemLabel),
      provenance: readString(item, "provenance", itemLabel),
      note: readString(item, "note", itemLabel),
    };
  });
  const activeRecord = requireRecord(readField(record, "active", label), `${label}.active`);
  const active: SandboxActive = {
    persona: readString(activeRecord, "persona", `${label}.active`),
    groupId: readNumber(activeRecord, "groupId", `${label}.active`),
    groupName: readString(activeRecord, "groupName", `${label}.active`),
  };
  return {
    mode: readString(record, "mode", label),
    stage: readString(record, "stage", label),
    clock: readString(record, "clock", label),
    personas,
    build,
    fixtures,
    scenarios,
    active,
  };
}

function parsePickBoard(value: unknown, label: string): PickBoardMeasurement {
  const record = requireRecord(value, label);
  if ("missingDetail" in record && typeof record.missingDetail !== "boolean") {
    throw new Error(`${label}.missingDetail must be a boolean`);
  }
  if (record.missingDetail === true) {
    return { missingDetail: true };
  }
  let firstCard: PickBoardCard | null = null;
  const firstCardValue = readField(record, "firstCard", label);
  if (firstCardValue !== null) {
    const cardRecord = requireRecord(firstCardValue, `${label}.firstCard`);
    firstCard = {
      key: readString(cardRecord, "key", `${label}.firstCard`),
      top: readNumber(cardRecord, "top", `${label}.firstCard`),
      relativeTop: readNumber(cardRecord, "relativeTop", `${label}.firstCard`),
    };
  }
  const rows = readArray(record, "rows", label).map((entry, index) => {
    const itemLabel = `${label}.rows[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      id: readString(item, "id", itemLabel),
      height: readNumber(item, "height", itemLabel),
    };
  });
  const cells = readArray(record, "cells", label).map((entry, index) => {
    const itemLabel = `${label}.cells[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      height: readNumber(item, "height", itemLabel),
      text: readString(item, "text", itemLabel),
    };
  });
  return {
    missingDetail: false,
    detailTop: readNumber(record, "detailTop", label),
    firstCard,
    rows,
    cells,
    clippedNames: parseClippedNames(readField(record, "clippedNames", label), `${label}.clippedNames`),
    truncatedNames: readStringArray(record, "truncatedNames", label),
  };
}

function parseSignals(value: unknown, label: string): SignalsMeasurement {
  const record = requireRecord(value, label);
  const firstRowTopValue = readField(record, "firstRowTop", label);
  let firstRowTop: number | null = null;
  if (firstRowTopValue !== null) {
    if (typeof firstRowTopValue !== "number" || !Number.isFinite(firstRowTopValue)) {
      throw new Error(`${label}.firstRowTop must be a finite number or null`);
    }
    firstRowTop = firstRowTopValue;
  }
  const rows = readArray(record, "rows", label).map((entry, index) => {
    const itemLabel = `${label}.rows[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      height: readNumber(item, "height", itemLabel),
      text: readString(item, "text", itemLabel),
    };
  });
  return { firstRowTop, rows };
}

function parseResearch(value: unknown, label: string): ResearchMeasurement {
  const record = requireRecord(value, label);
  if (record.present !== true) {
    throw new Error(`${label}.present must be true`);
  }
  let chart: ResearchMeasurement["chart"] = null;
  const chartValue = readField(record, "chart", label);
  if (chartValue !== null) {
    const chartRecord = requireRecord(chartValue, `${label}.chart`);
    const chartLabel = `${label}.chart`;
    let scroll: NonNullable<ResearchMeasurement["chart"]>["scroll"] = null;
    const scrollValue = readField(chartRecord, "scroll", chartLabel);
    if (scrollValue !== null) {
      const scrollRecord = requireRecord(scrollValue, `${chartLabel}.scroll`);
      const scrollLabel = `${chartLabel}.scroll`;
      scroll = {
        clientWidth: readNumber(scrollRecord, "clientWidth", scrollLabel),
        scrollWidth: readNumber(scrollRecord, "scrollWidth", scrollLabel),
        overflowX: readString(scrollRecord, "overflowX", scrollLabel),
      };
    }
    chart = {
      top: readNumber(chartRecord, "top", chartLabel),
      dense: readBoolean(chartRecord, "dense", chartLabel),
      hideResults: readBoolean(chartRecord, "hideResults", chartLabel),
      scroll,
    };
  }
  const bars = readArray(record, "bars", label).map((entry, index) => {
    const itemLabel = `${label}.bars[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      width: readNumber(item, "width", itemLabel),
      height: readNumber(item, "height", itemLabel),
    };
  });
  const correlated = readArray(record, "correlated", label).map((entry, index) => {
    const itemLabel = `${label}.correlated[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      key: readString(item, "key", itemLabel),
      height: readNumber(item, "height", itemLabel),
    };
  });
  let marketStrip: ResearchMeasurement["marketStrip"] = null;
  const stripValue = readField(record, "marketStrip", label);
  if (stripValue !== null) {
    const stripRecord = requireRecord(stripValue, `${label}.marketStrip`);
    const stripLabel = `${label}.marketStrip`;
    marketStrip = {
      clientWidth: readNumber(stripRecord, "clientWidth", stripLabel),
      scrollWidth: readNumber(stripRecord, "scrollWidth", stripLabel),
      scrollable: readBoolean(stripRecord, "scrollable", stripLabel),
      overflowX: readString(stripRecord, "overflowX", stripLabel),
      chipCount: readNumber(stripRecord, "chipCount", stripLabel),
      chipHeights: readArray(stripRecord, "chipHeights", stripLabel).map((height, index) => {
        if (typeof height !== "number" || !Number.isFinite(height)) {
          throw new Error(`${stripLabel}.chipHeights[${index}] must be a finite number`);
        }
        return height;
      }),
      hasActive: readBoolean(stripRecord, "hasActive", stripLabel),
    };
  }
  const beatOwnLineValue = readField(record, "beatOwnLine", label);
  if (beatOwnLineValue !== null && typeof beatOwnLineValue !== "string") {
    throw new Error(`${label}.beatOwnLine must be a string or null`);
  }
  let oppDefense: ResearchMeasurement["oppDefense"] = null;
  const oppDefenseValue = readField(record, "oppDefense", label);
  if (oppDefenseValue !== null) {
    const oppRecord = requireRecord(oppDefenseValue, `${label}.oppDefense`);
    const oppLabel = `${label}.oppDefense`;
    if (oppRecord.present !== true) {
      throw new Error(`${oppLabel}.present must be true`);
    }
    oppDefense = { present: true, bars: readNumber(oppRecord, "bars", oppLabel) };
  }
  const minFontSizeValue = readField(record, "minFontSize", label);
  if (minFontSizeValue !== null && (typeof minFontSizeValue !== "number" || !Number.isFinite(minFontSizeValue))) {
    throw new Error(`${label}.minFontSize must be a finite number or null`);
  }
  return {
    present: true,
    chart,
    bars,
    ownLineTicks: readNumber(record, "ownLineTicks", label),
    weather: readStringArray(record, "weather", label),
    correlated,
    marketStrip,
    beatOwnLine: beatOwnLineValue,
    oppDefense,
    clippedNames: parseClippedNames(readField(record, "clippedNames", label), `${label}.clippedNames`),
    minFontSize: minFontSizeValue,
    minFontText: readString(record, "minFontText", label),
  };
}

function parseNullableString(record: Record<string, unknown>, key: string, label: string): string | null {
  const value = readField(record, key, label);
  if (value === null) {
    return null;
  }
  if (typeof value !== "string") {
    throw new Error(`${label}.${key} must be a string or null`);
  }
  return value;
}

function parseNullableNumber(record: Record<string, unknown>, key: string, label: string): number | null {
  const value = readField(record, key, label);
  if (value === null) {
    return null;
  }
  if (typeof value !== "number" || !Number.isFinite(value)) {
    throw new Error(`${label}.${key} must be a finite number or null`);
  }
  return value;
}

export function resolveLayoutWidth(cssomWidth: number, rectWidth: number): number {
  return cssomWidth > 0 ? cssomWidth : rectWidth;
}

function parseLayout(value: unknown, label: string): LayoutMeasurement {
  const record = requireRecord(value, label);
  const texts = readArray(record, "texts", label).map((entry, index) => {
    const itemLabel = `${label}.texts[${index}]`;
    const item = requireRecord(entry, itemLabel);
    const entryText = readString(item, "text", itemLabel);
    const itemLayout = {
      selector: readString(item, "selector", itemLabel),
      text: entryText,
      fontSize: readNumber(item, "fontSize", itemLabel),
      fontWeight: readNumber(item, "fontWeight", itemLabel),
      lineCount: readNumber(item, "lineCount", itemLabel),
      maxLineWidth: readNumber(item, "maxLineWidth", itemLabel),
      wordCount: readNumber(item, "wordCount", itemLabel),
      clientWidth: readNumber(item, "clientWidth", itemLabel),
      scrollWidth: readNumber(item, "scrollWidth", itemLabel),
      overflowX: readString(item, "overflowX", itemLabel),
      inScrollContainer: readBoolean(item, "inScrollContainer", itemLabel),
      textOverflow: readString(item, "textOverflow", itemLabel),
      whiteSpace: readString(item, "whiteSpace", itemLabel),
      lineClamp: parseNullableNumber(item, "lineClamp", itemLabel),
      hasTitle: readBoolean(item, "hasTitle", itemLabel),
      hasAriaLabel: readBoolean(item, "hasAriaLabel", itemLabel),
      ancestorHasTitle: readBoolean(item, "ancestorHasTitle", itemLabel),
      ancestorHasAriaLabel: readBoolean(item, "ancestorHasAriaLabel", itemLabel),
      srOnly: readBoolean(item, "srOnly", itemLabel),
      color: readString(item, "color", itemLabel),
      background: parseNullableString(item, "background", itemLabel),
      backgroundUnmeasured: readBoolean(item, "backgroundUnmeasured", itemLabel),
    };
    return itemLayout;
  });
  const boxes = readArray(record, "boxes", label).map((entry, index) => {
    const itemLabel = `${label}.boxes[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      selector: readString(item, "selector", itemLabel),
      clientWidth: readNumber(item, "clientWidth", itemLabel),
      scrollWidth: readNumber(item, "scrollWidth", itemLabel),
      overflowX: readString(item, "overflowX", itemLabel),
      inScrollContainer: readBoolean(item, "inScrollContainer", itemLabel),
      childCount: readNumber(item, "childCount", itemLabel),
    };
  });
  const contrast = readArray(record, "contrast", label).map((entry, index) => {
    const itemLabel = `${label}.contrast[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      color: readString(item, "color", itemLabel),
      background: parseNullableString(item, "background", itemLabel),
      fontSize: readNumber(item, "fontSize", itemLabel),
      fontWeight: readNumber(item, "fontWeight", itemLabel),
      sample: readString(item, "sample", itemLabel),
      count: readNumber(item, "count", itemLabel),
    };
  });
  const primaryActions = readArray(record, "primaryActions", label).map((entry, index) => {
    const itemLabel = `${label}.primaryActions[${index}]`;
    const item = requireRecord(entry, itemLabel);
    return {
      selector: readString(item, "selector", itemLabel),
      text: readString(item, "text", itemLabel),
    };
  });
  return {
    pageHeight: readNumber(record, "pageHeight", label),
    texts,
    boxes,
    contrast,
    primaryActions,
  };
}

export function parsePageMeasurement(value: unknown): PageMeasurement {
  const record = requireRecord(value, "page measurement");
  const label = "page measurement";
  const pickBoardValue = readField(record, "pickBoard", label);
  const signalsValue = readField(record, "signals", label);
  let research: ResearchMeasurement | null | undefined;
  if ("research" in record) {
    research = record.research === null ? null : parseResearch(record.research, `${label}.research`);
  }
  let layout: LayoutMeasurement | null | undefined;
  if ("layout" in record) {
    layout = record.layout === null ? null : parseLayout(record.layout, `${label}.layout`);
  }
  const measurement: PageMeasurement = {
    innerWidth: readNumber(record, "innerWidth", label),
    scrollWidth: readNumber(record, "scrollWidth", label),
    bodyScrollWidth: readNumber(record, "bodyScrollWidth", label),
    overflow: readNumber(record, "overflow", label),
    scrollY: readNumber(record, "scrollY", label),
    pickBoard: pickBoardValue === null ? null : parsePickBoard(pickBoardValue, `${label}.pickBoard`),
    signals: signalsValue === null ? null : parseSignals(signalsValue, `${label}.signals`),
  };
  if (research !== undefined) {
    measurement.research = research;
  }
  if (layout !== undefined) {
    measurement.layout = layout;
  }
  return measurement;
}

export function blocksFor(route: Pick<Route, "blocks">): MeasurementBlock[] {
  return Array.isArray(route.blocks) ? route.blocks : [];
}

export interface MeasureOptions {
  route?: Route;
  blocks?: MeasurementBlock[];
  theme?: string;
}

export async function measure(cdp: CDP, { route, blocks, theme }: MeasureOptions = {}): Promise<PageMeasurement> {
  if (theme) {
    await setTheme(cdp, theme);
  }
  const resolvedBlocks = blocks ?? (route ? blocksFor(route) : []);
  const value = await evaluate<unknown>(cdp, measureExpression(resolvedBlocks), true);
  return parsePageMeasurement(value);
}

export interface ValidateOptions {
  route: Route;
  viewport: Viewport;
  theme: string;
  measurement: PageMeasurement;
  failures: string[];
}

export function validate({ route, viewport, theme, measurement, failures }: ValidateOptions): void {
  const where = `${route.name} at ${viewport.width}×${viewport.height} (${theme})`;
  const blocks = blocksFor(route);
  if (measurement.overflow > 1) {
    failures.push(
      `${where}: horizontal overflow ${measurement.overflow}px ` +
        `(scrollWidth ${Math.max(measurement.scrollWidth, measurement.bodyScrollWidth)} > ${measurement.innerWidth})`,
    );
  }

  for (const block of blocks) {
    const blockName: string = block;
    const value = measurement[block];
    if (value == null) {
      // signals, pickBoard, and research report their own missing-block
      // failures below; a generic message here would duplicate them and change
      // audit output.
      if (blockName !== "signals" && blockName !== "pickBoard" && blockName !== "research") {
        failures.push(`${where}: declared measurement block "${blockName}" is missing`);
      }
    } else if (typeof value === "object" && !Array.isArray(value) && Object.keys(value).length === 0) {
      failures.push(`${where}: declared measurement block "${blockName}" is empty`);
    }
  }

  if (blocks.includes("signals")) {
    const board = measurement.signals;
    const limit = rowLimit(viewport.width);
    if (!board || board.rows.length === 0) {
      failures.push(`${where}: no visible signal rows found on the Signals screen`);
    } else {
      if (board.firstRowTop != null && board.firstRowTop > MAX_SIGNAL_FIRST_ROW_TOP) {
        failures.push(
          `${where}: first signal row starts ${board.firstRowTop.toFixed(1)}px from the top ` +
            `(limit ${MAX_SIGNAL_FIRST_ROW_TOP}px)`,
        );
      }
      for (const row of board.rows) {
        if (row.height > limit + 0.01) {
          failures.push(
            `${where}: signal row "${row.text}" is ${row.height.toFixed(1)}px tall ` + `(limit ${limit}px)`,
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
  const scrollContainer = (
    label: string,
    box: { scrollWidth: number; clientWidth: number },
    overflowX: string,
  ): void => {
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
    scrollContainer("player chart", research.chart.scroll, research.chart.scroll.overflowX);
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
        failures.push(`${where}: market chip is ${height.toFixed(1)}px tall ` + `(limit ${researchRowLimit}px)`);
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

export async function act(cdp: CDP, action: string | Action): Promise<void> {
  const resolved = typeof action === "string" ? parseAction(action) : action;

  switch (resolved.kind) {
    case "wait": {
      const ms = Number(resolved.target);
      if (!Number.isFinite(ms) || ms < 0) {
        throw new Error(`invalid wait action: ${resolved.target}`);
      }
      await sleep(ms);
      return;
    }

    case "click": {
      const target = resolved.target;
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

    case "scroll": {
      const target = resolved.target;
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

    default: {
      const exhaustive: never = resolved;
      throw new Error(`unknown action kind: ${JSON.stringify(exhaustive)}`);
    }
  }
}

export async function clipRect(cdp: CDP, selector: string): Promise<ClipRect> {
  const rect = await evaluate<ClipRect | null>(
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

export interface ScreenshotOptions {
  clip?: ClipRect;
  path?: string;
  fullPage?: boolean;
}

export interface ScreenshotResult {
  path: string | null;
  bytes: number;
  buffer: Buffer;
  pageHeight: number | null;
}

const FULL_PAGE_STYLE_ID = "__phone_full_page_chrome__";
const FULL_PAGE_ATTRIBUTE = "data-phone-full-page-neutralized";

async function neutralizeStickyChrome(cdp: CDP): Promise<void> {
  await evaluate(
    cdp,
    `(async () => {
      const attribute = ${JSON.stringify(FULL_PAGE_ATTRIBUTE)};
      const id = ${JSON.stringify(FULL_PAGE_STYLE_ID)};
      for (const el of document.querySelectorAll("*")) {
        const position = getComputedStyle(el).position;
        if (position === "fixed" || position === "sticky") {
          el.setAttribute(attribute, "");
        }
      }
      let style = document.getElementById(id);
      if (!style) {
        style = document.createElement("style");
        style.id = id;
        style.textContent = "[" + attribute + "] { position: static !important; }";
        (document.head || document.documentElement).appendChild(style);
      }
      await new Promise((resolve) => requestAnimationFrame(() => requestAnimationFrame(resolve)));
      return true;
    })()`,
    true,
  );
}

async function restoreStickyChrome(cdp: CDP): Promise<void> {
  await evaluate(
    cdp,
    `(() => {
      const id = ${JSON.stringify(FULL_PAGE_STYLE_ID)};
      const style = document.getElementById(id);
      if (style) {
        style.remove();
      }
      for (const el of document.querySelectorAll("[" + ${JSON.stringify(FULL_PAGE_ATTRIBUTE)} + "]")) {
        el.removeAttribute(${JSON.stringify(FULL_PAGE_ATTRIBUTE)});
      }
      return true;
    })()`,
  );
}

async function fullPageClip(cdp: CDP): Promise<ClipRect> {
  const rect = await evaluate<ClipRect>(
    cdp,
    `(() => {
      const root = document.documentElement;
      return {
        x: 0,
        y: 0,
        width: Math.max(root.scrollWidth, root.clientWidth, window.innerWidth),
        height: root.scrollHeight,
      };
    })()`,
  );
  if (!rect || rect.width <= 0 || rect.height <= 0) {
    throw new Error("full-page capture has zero size");
  }
  return {
    x: 0,
    y: 0,
    width: Math.ceil(rect.width),
    height: Math.ceil(rect.height),
  };
}

export async function screenshot(
  cdp: CDP,
  { clip, path: outputPath, fullPage = false }: ScreenshotOptions = {},
): Promise<ScreenshotResult> {
  const params: CDPMethodMap["Page.captureScreenshot"]["params"] = { format: "png" };
  let pageHeight: number | null = null;
  if (fullPage) {
    await neutralizeStickyChrome(cdp);
  }
  try {
    if (fullPage) {
      const rect = await fullPageClip(cdp);
      pageHeight = rect.height;
      params.clip = { ...rect, scale: 1 };
      params.captureBeyondViewport = true;
    } else if (clip) {
      params.clip = { ...clip, scale: 1 };
      params.captureBeyondViewport = true;
    }
    const result = await cdp.send("Page.captureScreenshot", params, DEFAULT_CDP_TIMEOUT_MS);
    const buffer = Buffer.from(result.data, "base64");
    if (outputPath) {
      await mkdir(path.dirname(outputPath), { recursive: true });
      await writeFile(outputPath, buffer);
    }
    return { path: outputPath || null, bytes: buffer.length, buffer, pageHeight };
  } finally {
    if (fullPage) {
      await restoreStickyChrome(cdp);
    }
  }
}

export interface WaitOptions {
  timeoutMs?: number;
  intervalMs?: number;
  label?: string;
}

function defaultWaitLabel(kind: string, expression: string): string {
  return `${kind}: ${expression.slice(0, 120)}`;
}

export async function waitFor(cdp: CDP, expression: string, options: WaitOptions = {}): Promise<void> {
  const timeoutMs = options.timeoutMs ?? 10000;
  const intervalMs = options.intervalMs ?? 25;
  const deadline = Date.now() + timeoutMs;
  const label = options.label ?? defaultWaitLabel("waitFor", expression);
  while (Date.now() < deadline) {
    try {
      if (await evaluate<boolean>(cdp, `Boolean(${expression})`)) {
        return;
      }
    } catch {
      // The page may be navigating or swapping while the predicate runs.
    }
    await sleep(intervalMs);
  }
  throw new Error(`timed out after ${timeoutMs}ms waiting for ${label}`);
}

function isMissingExecutionContextError(error: unknown): boolean {
  const message = error instanceof Error ? error.message : String(error);
  return /execution context (?:was destroyed|does not exist)|cannot find (?:context|execution context)|no execution context/i.test(
    message,
  );
}

export async function waitForGone(cdp: CDP, expression: string, options: WaitOptions = {}): Promise<void> {
  const timeoutMs = options.timeoutMs ?? 10000;
  const intervalMs = options.intervalMs ?? 25;
  const deadline = Date.now() + timeoutMs;
  const label = options.label ?? defaultWaitLabel("waitForGone", expression);
  while (Date.now() < deadline) {
    try {
      if (!(await evaluate<boolean>(cdp, `Boolean(${expression})`))) {
        return;
      }
    } catch (error) {
      if (isMissingExecutionContextError(error)) {
        // A navigation or teardown destroyed the context, so the element is gone.
        return;
      }
      throw error;
    }
    await sleep(intervalMs);
  }
  throw new Error(`timed out after ${timeoutMs}ms waiting for ${label} to disappear`);
}

export async function fill(cdp: CDP, selector: string, value: string): Promise<void> {
  const changed = await evaluate<boolean>(
    cdp,
    `(() => {
      const el = document.querySelector(${JSON.stringify(selector)});
      if (!el) {
        return false;
      }
      if (typeof el.focus === "function") {
        el.focus();
      }
      if (el instanceof HTMLSelectElement) {
        el.value = ${JSON.stringify(value)};
        el.dispatchEvent(new Event("input", { bubbles: true }));
        el.dispatchEvent(new Event("change", { bubbles: true }));
        return true;
      }
      if (el instanceof HTMLInputElement && (el.type === "checkbox" || el.type === "radio")) {
        el.checked = ${JSON.stringify(value)} === "true";
        el.dispatchEvent(new Event("input", { bubbles: true }));
        el.dispatchEvent(new Event("change", { bubbles: true }));
        return true;
      }
      if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
        el.value = ${JSON.stringify(value)};
        el.dispatchEvent(new Event("input", { bubbles: true }));
        el.dispatchEvent(new Event("change", { bubbles: true }));
        return true;
      }
      if (el instanceof HTMLElement && el.isContentEditable) {
        el.textContent = ${JSON.stringify(value)};
        el.dispatchEvent(new InputEvent("input", { bubbles: true, inputType: "insertText", data: ${JSON.stringify(value)} }));
        return true;
      }
      return false;
    })()`,
  );
  if (!changed) {
    throw new Error(`fill target not found or not editable: ${selector}`);
  }
}

export interface PressOptions {
  metaKey?: boolean;
  ctrlKey?: boolean;
  altKey?: boolean;
  shiftKey?: boolean;
}

export async function press(cdp: CDP, key: string, options: PressOptions = {}): Promise<void> {
  await evaluate(
    cdp,
    `(() => {
      const target =
        document.activeElement instanceof HTMLElement
          ? document.activeElement
          : document.body || document.documentElement;
      if (!target) {
        throw new Error("no key event target");
      }
      const init = {
        key: ${JSON.stringify(key)},
        bubbles: true,
        cancelable: true,
        metaKey: ${JSON.stringify(Boolean(options.metaKey))},
        ctrlKey: ${JSON.stringify(Boolean(options.ctrlKey))},
        altKey: ${JSON.stringify(Boolean(options.altKey))},
        shiftKey: ${JSON.stringify(Boolean(options.shiftKey))},
      };
      const allowed = target.dispatchEvent(new KeyboardEvent("keydown", init));
      if (allowed) {
        target.dispatchEvent(new KeyboardEvent("keypress", init));
      }
      target.dispatchEvent(new KeyboardEvent("keyup", init));
      return true;
    })()`,
  );
}

export interface NetworkRequestRecord {
  url: string;
  method: string;
  postData: string | null;
  timestamp: number | null;
  requestId: string | null;
}

export interface NetworkCapture {
  requests: NetworkRequestRecord[];
  clear(): void;
  stop(): void;
  waitForRequest(
    match: string | ((request: NetworkRequestRecord) => boolean),
    options?: WaitOptions,
  ): Promise<NetworkRequestRecord>;
}

function parseNetworkRequest(params: unknown): NetworkRequestRecord | null {
  if (typeof params !== "object" || params === null) {
    return null;
  }
  const record = params as Record<string, unknown>;
  const request = record.request;
  if (typeof request !== "object" || request === null) {
    return null;
  }
  const fields = request as Record<string, unknown>;
  if (typeof fields.url !== "string") {
    return null;
  }
  return {
    url: fields.url,
    method: typeof fields.method === "string" ? fields.method : "GET",
    postData: typeof fields.postData === "string" ? fields.postData : null,
    timestamp: typeof record.timestamp === "number" ? record.timestamp : null,
    requestId: typeof record.requestId === "string" ? record.requestId : null,
  };
}

export function captureNetwork(cdp: CDP): NetworkCapture {
  const requests: NetworkRequestRecord[] = [];
  let active = true;
  const handler = (params: unknown): void => {
    if (!active) {
      return;
    }
    const parsed = parseNetworkRequest(params);
    if (parsed) {
      requests.push(parsed);
    }
  };
  cdp.on("Network.requestWillBeSent", handler);
  return {
    requests,
    clear(): void {
      requests.length = 0;
    },
    stop(): void {
      if (!active) {
        return;
      }
      active = false;
      cdp.off("Network.requestWillBeSent", handler);
    },
    async waitForRequest(
      match: string | ((request: NetworkRequestRecord) => boolean),
      options: WaitOptions = {},
    ): Promise<NetworkRequestRecord> {
      const timeoutMs = options.timeoutMs ?? 10000;
      const intervalMs = options.intervalMs ?? 25;
      const deadline = Date.now() + timeoutMs;
      const predicate =
        typeof match === "string" ? (request: NetworkRequestRecord) => request.url.includes(match) : match;
      const label = options.label ?? `network request ${typeof match === "string" ? match : ""}`.trim();
      while (Date.now() < deadline) {
        const found = requests.find(predicate);
        if (found) {
          if (found.postData === null && found.requestId) {
            try {
              const result = await cdp.send("Network.getRequestPostData", { requestId: found.requestId });
              if (typeof result.postData === "string") {
                found.postData = result.postData;
              }
            } catch {
              // The request body is already gone or was never recorded.
            }
          }
          return found;
        }
        await sleep(intervalMs);
      }
      throw new Error(`timed out after ${timeoutMs}ms waiting for ${label}`);
    },
  };
}

export async function grantClipboard(cdp: CDP, origin: string): Promise<void> {
  await cdp.send("Page.bringToFront", {});
  await cdp.send("Browser.grantPermissions", {
    origin,
    permissions: ["clipboardReadWrite", "clipboardSanitizedWrite"],
  });
}

export async function waitForSwap(
  cdp: CDP,
  action: () => unknown,
  predicate = "",
  options: WaitOptions = {},
): Promise<void> {
  await evaluate(
    cdp,
    `(() => {
      if (window.__clientBehaviorSwapState) {
        return true;
      }
      window.__clientBehaviorSwapState = { count: 0 };
      for (const name of ["htmx:afterSwap", "htmx:afterSettle", "htmx:oobAfterSwap"]) {
        document.addEventListener(name, () => {
          window.__clientBehaviorSwapState.count += 1;
        });
      }
      return true;
    })()`,
  );
  const before = await evaluate<number>(cdp, "window.__clientBehaviorSwapState.count");
  await action();
  await waitFor(
    cdp,
    `window.__clientBehaviorSwapState.count > ${before} && document.querySelectorAll(".htmx-request").length === 0`,
    { ...options, label: options.label ?? "HTMX swap to settle" },
  );
  if (predicate) {
    await waitFor(cdp, predicate, options);
  }
}
