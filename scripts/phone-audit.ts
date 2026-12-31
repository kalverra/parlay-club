#!/usr/bin/env node
// Headless-Chrome phone audit for the shared phone-first layout contract.
// It boots an ephemeral offline sandbox server, visits the core routes at the
// compact, reference, and large phone viewports, and checks overflow, pick
// board geometry, clipped primary names, the first market card offset, and
// the two showcase research fixtures' chart, strip, and row geometry.
//
// Usage: node scripts/phone-audit.ts [--all-themes]

import process from "node:process";
import {
  DEFAULT_THEMES,
  THEMES,
  VIEWPORTS,
  type ChromeHandle,
  type Route,
  errorMessage,
  findChrome,
  isMainModule,
  launchChrome,
  measure,
  navigate,
  openPage,
  parseSandboxInfo,
  setTheme,
  signIn,
  startSandbox,
  validate,
} from "./phone-harness.ts";

export function parseArgs(argv: string[]): { allThemes: boolean } {
  let allThemes = false;
  for (const arg of argv) {
    if (arg === "--all-themes") {
      allThemes = true;
    } else if (arg === "--help" || arg === "-h") {
      console.log("Usage: node scripts/phone-audit.ts [--all-themes]");
      process.exit(0);
    } else {
      throw new Error(`unknown argument: ${arg}`);
    }
  }
  return { allThemes };
}

export async function discoverRoutes(base: string): Promise<{ routes: Route[]; cookies: Map<string, string> }> {
  const client = await signIn(base);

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

  const routes: Route[] = [
    { name: "Week", path: weekPath },
    { name: "Pick slate", path: pickPath },
    { name: "Pick detail", path: `${pickPath}?game=${encodeURIComponent(gameID)}`, blocks: ["pickBoard"] },
    { name: "Signals", path: `${slipPath}/pick/signals?sig=good_price`, blocks: ["signals"] },
    { name: "Slip", path: slipPath },
    { name: "Pick tray", path: `${slipPath}/tray` },
    { name: "Live", path: "/live" },
    { name: "Pick-Em", path: "/pickem" },
    { name: "Research", path: "/build" },
    { name: "Record Book", path: "/record" },
    { name: "Bankroll", path: "/bankroll" },
    { name: "Recap", path: "/recap" },
    { name: "Groups", path: "/groups" },
    { name: "Profile", path: "/me" },
    { name: "Share", path: sharePath },
    { name: "Grading guide", path: "/docs/grading" },
  ];

  const infoBody = await client.text("/dev/sandbox/info");
  const info = parseSandboxInfo(JSON.parse(infoBody) as unknown);
  const fixtures = info.fixtures;
  if (Object.keys(fixtures).length === 0) {
    throw new Error("/dev/sandbox/info returned no showcase fixtures");
  }
  for (const name of ["research-crowded", "research-wide-markets"]) {
    if (!fixtures[name]) {
      throw new Error(`/dev/sandbox/info is missing the ${name} showcase fixture`);
    }
  }
  for (const name of Object.keys(fixtures).sort()) {
    routes.push({
      name: `Research (${name})`,
      path: fixtures[name].path,
      blocks: ["research"],
    });
  }
  return { routes, cookies: client.cookies };
}

async function main(): Promise<void> {
  const { allThemes } = parseArgs(process.argv.slice(2));
  const themes = allThemes ? THEMES : DEFAULT_THEMES;
  const chromePath = await findChrome();

  const sandbox = await startSandbox();
  let chrome: ChromeHandle | undefined;
  try {
    const discovery = await discoverRoutes(sandbox.base);
    chrome = await launchChrome(chromePath);
    const { cdp } = chrome;

    const failures: string[] = [];
    let checks = 0;
    for (const viewport of VIEWPORTS) {
      await openPage(cdp, {
        base: sandbox.base,
        viewport,
        cookies: discovery.cookies,
      });
      for (const route of discovery.routes) {
        await navigate(cdp, `${sandbox.base}${route.path}`);
        for (const theme of themes) {
          await setTheme(cdp, theme);
          const measurement = await measure(cdp, { route });
          validate({ route, viewport, theme, measurement, failures });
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

if (isMainModule(import.meta.url)) {
  void main().catch((error: unknown) => {
    console.error(`phone-audit: ${errorMessage(error)}`);
    process.exitCode = 1;
  });
}
