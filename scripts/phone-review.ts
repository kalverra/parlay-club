#!/usr/bin/env node
// Single-screen headless-Chrome review for the phone layout.
// It boots a fresh offline sandbox (or reuses a running one), opens one named
// fixture or route at one viewport and theme, applies optional actions, writes
// a PNG, and prints one JSON object of measurements on stdout.
//
// Usage: node scripts/phone-review.ts
//          (--scenario <id> | --fixture <name> | --route <path>)
//          [--stage <id>] [--persona <id>] [--group sunday-sandbox|me]
//          [--viewport compact|reference|large] [--theme <id>]
//          [--act <kind>:<target>]... [--clip <selector>] [--full-page]
//          [--out <path>] [--reuse <url>] [--allow-stale]

import { spawnSync } from "node:child_process";
import path from "node:path";
import process from "node:process";
import { fileURLToPath } from "node:url";
import {
  THEMES,
  VIEWPORTS,
  type ClipRect,
  type CookieClient,
  type SandboxFixture,
  type SandboxInfo,
  type SandboxScenario,
  type StateTarget,
  act,
  clipRect,
  errorMessage,
  findChrome,
  isMainModule,
  launchChrome,
  measure,
  navigate,
  openPage,
  parseSandboxInfo,
  screenshot,
  selectState,
  setTheme,
  signIn,
  startSandbox,
  stopAll,
} from "./phone-harness.ts";

const repoRoot = path.resolve(path.dirname(fileURLToPath(import.meta.url)), "..");

const USAGE = `Usage: node scripts/phone-review.ts
  (--scenario <id> | --fixture <name> | --route <path>)
  [--stage <id>] [--persona <id>] [--group sunday-sandbox|me]
  [--viewport compact|reference|large] [--theme <id>]
  [--act <kind>:<target>]... [--clip <selector>] [--full-page]
  [--out <path>] [--reuse <url>] [--allow-stale]`;

export const STAGES = ["morning", "early-loss", "all-clear", "sunday-complete"];
export const GROUPS = ["sunday-sandbox", "me"];

export interface ReviewOptions {
  scenario: string | null;
  fixture: string | null;
  route: string | null;
  stage: string | null;
  persona: string | null;
  group: string | null;
  viewport: string;
  theme: string;
  actions: string[];
  clip: string | null;
  fullPage: boolean;
  out: string | null;
  reuse: string | null;
  allowStale: boolean;
}

type ValueKey =
  "scenario" | "fixture" | "route" | "stage" | "persona" | "group" | "viewport" | "theme" | "clip" | "out" | "reuse";

export interface BuildStamp {
  revision: string;
  modified: boolean;
}

export type Freshness = "unverified" | "current" | "stale";

export function parseArgs(argv: string[]): ReviewOptions {
  const options: ReviewOptions = {
    scenario: null,
    fixture: null,
    route: null,
    stage: null,
    persona: null,
    group: null,
    viewport: "reference",
    theme: "paper-turf",
    actions: [],
    clip: null,
    fullPage: false,
    out: null,
    reuse: null,
    allowStale: false,
  };
  const valueFlags = new Map<string, ValueKey>([
    ["--scenario", "scenario"],
    ["--fixture", "fixture"],
    ["--route", "route"],
    ["--stage", "stage"],
    ["--persona", "persona"],
    ["--group", "group"],
    ["--viewport", "viewport"],
    ["--theme", "theme"],
    ["--clip", "clip"],
    ["--out", "out"],
    ["--reuse", "reuse"],
  ]);

  for (let index = 0; index < argv.length; index++) {
    let arg = argv[index];
    if (arg === "--") {
      continue;
    }
    if (arg === "--help" || arg === "-h") {
      console.log(USAGE);
      process.exit(0);
    }
    if (arg === "--allow-stale") {
      options.allowStale = true;
      continue;
    }
    if (arg === "--full-page") {
      options.fullPage = true;
      continue;
    }
    let inlineValue: string | null = null;
    const equals = arg.indexOf("=");
    if (equals > 0 && arg.startsWith("--")) {
      inlineValue = arg.slice(equals + 1);
      arg = arg.slice(0, equals);
    }
    if (arg === "--act") {
      const value = inlineValue ?? argv[++index];
      if (!value) {
        throw new Error("--act needs a value like scroll:bottom or click:<selector>");
      }
      options.actions.push(value);
      continue;
    }
    const key = valueFlags.get(arg);
    if (!key) {
      throw new Error(`unknown argument: ${argv[index]}`);
    }
    const value = inlineValue ?? argv[++index];
    if (!value) {
      throw new Error(`${arg} needs a value`);
    }
    options[key] = value;
  }

  const selectors = [options.scenario, options.fixture, options.route].filter((value) => value !== null);
  if (selectors.length > 1) {
    throw new Error("choose one of --scenario, --fixture, or --route, not more than one");
  }
  if (selectors.length === 0) {
    throw new Error("one of --scenario, --fixture, or --route is required");
  }
  const overrides = [options.stage, options.persona, options.group].some((value) => value !== null);
  if (options.scenario && overrides) {
    const flags = [
      options.stage !== null ? "--stage" : null,
      options.persona !== null ? "--persona" : null,
      options.group !== null ? "--group" : null,
    ].filter((flag): flag is string => flag !== null);
    throw new Error(`--scenario cannot be combined with ${flags.join(", ")}; use one or the other`);
  }
  if (options.route && !options.route.startsWith("/")) {
    throw new Error("--route must be an absolute path starting with /");
  }
  if (options.fullPage && options.clip) {
    throw new Error("--full-page cannot be combined with --clip");
  }
  if (options.stage && !STAGES.includes(options.stage)) {
    throw new Error(`unknown stage "${options.stage}"; choose ${STAGES.join(", ")}`);
  }
  if (options.group && !GROUPS.includes(options.group)) {
    throw new Error(`unknown group "${options.group}"; choose ${GROUPS.join(", ")}`);
  }
  if (!VIEWPORTS.some((viewport) => viewport.id === options.viewport)) {
    throw new Error(
      `unknown viewport "${options.viewport}"; choose ${VIEWPORTS.map((viewport) => viewport.id).join(", ")}`,
    );
  }
  if (!THEMES.includes(options.theme)) {
    throw new Error(`unknown theme "${options.theme}"; choose ${THEMES.join(", ")}`);
  }
  return options;
}

export function findScenario(info: SandboxInfo, id: string): SandboxScenario {
  const found = info.scenarios.find((scenario) => scenario.id === id);
  if (!found) {
    const names = info.scenarios.map((scenario) => scenario.id).sort();
    const available = names.length > 0 ? names.join(", ") : "none";
    throw new Error(`unknown scenario "${id}"; available: ${available}`);
  }
  return found;
}

function groupScopeFor(info: SandboxInfo, groupId: number): string | null {
  const match = info.scenarios.find((scenario) => scenario.group && scenario.groupId === groupId);
  return match ? match.group : null;
}

function declaredGroupScopeFor(info: SandboxInfo, persona: string): string | null {
  const scopes = new Set(
    info.scenarios
      .filter((scenario) => scenario.persona === persona && scenario.group)
      .map((scenario) => scenario.group),
  );
  return scopes.size === 1 ? [...scopes][0] : null;
}

export function routeStateTarget(info: SandboxInfo, options: ReviewOptions): StateTarget {
  const stage = options.stage ?? info.stage;
  const persona = options.persona ?? info.active.persona;
  let group: string | null;
  if (options.group) {
    group = options.group;
  } else if (options.persona) {
    group = declaredGroupScopeFor(info, options.persona);
    if (!group) {
      throw new Error(
        `could not determine a group scope for persona "${options.persona}"; pass --group sunday-sandbox or --group me`,
      );
    }
  } else {
    group = groupScopeFor(info, info.active.groupId);
  }
  if (!persona) {
    throw new Error("could not determine the signed-in persona; pass --persona and --group");
  }
  if (!group) {
    throw new Error(
      `could not map active group "${info.active.groupName || info.active.groupId}" to a group scope; pass --group sunday-sandbox or --group me`,
    );
  }
  return { stage, persona, group };
}

export function normalizeBase(raw: string): string {
  const trimmed = raw.replace(/\/+$/, "");
  let parsed: URL;
  try {
    parsed = new URL(trimmed);
  } catch {
    throw new Error(`invalid --reuse URL: ${raw}`);
  }
  if (parsed.protocol !== "http:" && parsed.protocol !== "https:") {
    throw new Error(`--reuse must be an http(s) URL: ${raw}`);
  }
  return trimmed;
}

export function routeScreen(pathname: string): string {
  const clean = pathname.split(/[?#]/)[0];
  const slug = clean
    .replace(/^\/+|\/+$/g, "")
    .replace(/[^A-Za-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "");
  return slug || "home";
}

export async function fetchInfo(
  client: CookieClient,
  base: string,
  { reuse }: { reuse: boolean },
): Promise<SandboxInfo> {
  const reject = (detail: string): Error => new Error(`not a sandbox server: ${base} (${detail})`);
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

export function headRevision(): string | null {
  const result = spawnSync("git", ["rev-parse", "HEAD"], { cwd: repoRoot, encoding: "utf8" });
  if (result.status !== 0) {
    return null;
  }
  const revision = result.stdout.trim();
  return revision || null;
}

export function resolveFreshness(
  build: BuildStamp,
  { reuse, allowStale, base }: { reuse: boolean; allowStale: boolean; base: string },
): Freshness {
  const head = headRevision();
  if (build.modified) {
    return "unverified";
  }
  if (head && build.revision === head) {
    return "current";
  }
  if (!reuse) {
    return "unverified";
  }
  if (!allowStale) {
    throw new Error(
      `stale sandbox server at ${base}: build revision ${build.revision || "unknown"} ` +
        `does not match HEAD ${head || "unknown"}; rebuild it or pass --allow-stale`,
    );
  }
  return "stale";
}

export async function review(options: ReviewOptions): Promise<void> {
  const viewport = VIEWPORTS.find((entry) => entry.id === options.viewport);
  if (!viewport) {
    throw new Error(`unknown viewport "${options.viewport}"`);
  }
  const chromePath = await findChrome();

  let base: string;
  let client: CookieClient;
  let info: SandboxInfo;
  if (options.reuse) {
    base = normalizeBase(options.reuse);
    try {
      client = await signIn(base);
    } catch (error) {
      throw new Error(`not a sandbox server: ${base} (dev sign-in failed: ${errorMessage(error)})`, {
        cause: error,
      });
    }
    info = await fetchInfo(client, base, { reuse: true });
  } else {
    const sandbox = await startSandbox();
    base = sandbox.base;
    client = await signIn(base);
    info = await fetchInfo(client, base, { reuse: false });
  }

  const build: BuildStamp = {
    revision: info.build.revision || "",
    modified: Boolean(info.build.modified),
  };
  const freshness = resolveFreshness(build, {
    reuse: Boolean(options.reuse),
    allowStale: options.allowStale,
    base,
  });

  let fixture: SandboxFixture | null = null;
  let scenario: SandboxScenario | null = null;
  let routePath: string;
  let target: StateTarget;
  if (options.scenario) {
    const declared = findScenario(info, options.scenario);
    target = { stage: declared.stage, persona: declared.persona, group: declared.group };
    routePath = declared.path;
  } else if (options.fixture) {
    const fixtures = info.fixtures;
    const found = fixtures[options.fixture];
    if (!found) {
      const names = Object.keys(fixtures).sort();
      const available = names.length > 0 ? names.join(", ") : "none (use --route)";
      throw new Error(`unknown fixture "${options.fixture}"; available: ${available}`);
    }
    fixture = found;
    routePath = fixture.path;
    target = routeStateTarget(info, options);
  } else {
    if (!options.route) {
      throw new Error("one of --scenario, --fixture, or --route is required");
    }
    routePath = options.route;
    target = routeStateTarget(info, options);
  }

  const selected = await selectState(client, target);
  if (options.scenario) {
    scenario = findScenario(selected.info, options.scenario);
    routePath = scenario.path;
  }

  const actions = [...(scenario?.actions ?? []), ...options.actions];
  const blocks = scenario?.blocks ?? [];
  const screen = scenario ? scenario.id : options.fixture || routeScreen(routePath);
  const data = scenario
    ? { provenance: scenario.provenance, note: scenario.note }
    : fixture
      ? { provenance: fixture.provenance, note: fixture.note }
      : null;
  const filename = `${screen}-${viewport.id}-${options.theme}.png`;
  const outputAbs = options.out
    ? path.resolve(process.cwd(), options.out)
    : path.join(repoRoot, "tmp", "phone-review", filename);
  const displayPath = (options.out || path.relative(repoRoot, outputAbs)).split(path.sep).join("/");

  const chrome = await launchChrome(chromePath);
  const { cdp } = chrome;
  await openPage(cdp, { base, viewport, cookies: selected.cookies });
  await navigate(cdp, `${base}${routePath}`);
  await setTheme(cdp, options.theme);
  for (const action of actions) {
    await act(cdp, action);
  }
  const measurement = await measure(cdp, { blocks });

  let clip: { selector: string; rect: ClipRect } | null = null;
  if (options.clip) {
    clip = { selector: options.clip, rect: await clipRect(cdp, options.clip) };
  }
  const shot = await screenshot(cdp, {
    clip: clip ? clip.rect : undefined,
    fullPage: options.fullPage,
    path: outputAbs,
  });

  const payload = {
    screen,
    scenario: scenario ? scenario.id : null,
    url: routePath,
    viewport: viewport.id,
    theme: options.theme,
    actions,
    stage: selected.stage,
    persona: selected.persona,
    group: selected.group,
    groupId: selected.groupId,
    build,
    freshness,
    data,
    measurements: measurement,
    clip,
    fullPage: options.fullPage,
    pageHeight: shot.pageHeight,
    png: displayPath,
  };
  console.log(JSON.stringify(payload, null, 2));
  console.error(
    `phone-review: ${screen} ${viewport.id} ${options.theme} -> ${displayPath} ` +
      `(scenario ${scenario ? scenario.id : "none"}, stage ${selected.stage}, ` +
      `persona ${selected.persona || "signed-out"}, group ${selected.group || "none"}, ` +
      `groupId ${selected.groupId}, build ${build.revision || "unknown"}, ` +
      `build.modified=${build.modified}, freshness=${freshness}, ` +
      `overflow ${measurement.overflow}px, fullPage=${options.fullPage}, ` +
      `pageHeight ${shot.pageHeight ?? "none"})`,
  );
}

async function main(): Promise<void> {
  const options = parseArgs(process.argv.slice(2));
  try {
    await review(options);
  } finally {
    await stopAll();
  }
}

if (isMainModule(import.meta.url)) {
  void main().catch((error: unknown) => {
    console.error(`phone-review: ${errorMessage(error)}`);
    process.exitCode = 1;
  });
}
