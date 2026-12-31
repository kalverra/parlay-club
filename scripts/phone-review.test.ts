// Unit tests for the phone review CLI: flag parsing, route naming, freshness,
// and the sandbox info guard.

import assert from "node:assert/strict";
import { test } from "node:test";
import { parseArgs as parseAuditArgs } from "./phone-audit.ts";
import { fetchInfo, headRevision, normalizeBase, parseArgs, resolveFreshness, routeScreen } from "./phone-review.ts";
import { type CookieClient, type SandboxInfo } from "./phone-harness.ts";

function validInfo(): Record<string, unknown> {
  return {
    mode: "sandbox",
    stage: "morning",
    clock: "2026-11-08T13:00:00Z",
    personas: [{ id: "ada", email: "ada@sandbox.test", name: "Ada" }],
    build: { revision: "abc123", modified: false, goVersion: "go1.27.5" },
    fixtures: {
      "research-crowded": { path: "/build/players/4362628", provenance: "Derived", note: "chart" },
    },
    scenarios: [
      {
        id: "week-shared",
        stage: "morning",
        persona: "ada",
        group: "sunday-sandbox",
        groupId: 7,
        groupName: "Sunday Sandbox",
        target: "week",
        path: "/groups/7/week",
        blocks: [],
        actions: [],
        provenance: "derived",
        note: "",
      },
    ],
    active: { persona: "ada", groupId: 7, groupName: "Sunday Sandbox" },
  };
}

function stubClient(response: Response | Error): CookieClient {
  return {
    request: () => (response instanceof Error ? Promise.reject(response) : Promise.resolve(response)),
  } as unknown as CookieClient;
}

void test("parseArgs reads fixture, route, and override flags", () => {
  assert.deepEqual(parseArgs(["--fixture", "research-crowded"]), {
    fixture: "research-crowded",
    route: null,
    viewport: "reference",
    theme: "paper-turf",
    actions: [],
    clip: null,
    out: null,
    reuse: null,
    allowStale: false,
  });

  assert.deepEqual(
    parseArgs([
      "--route=/build",
      "--viewport=compact",
      "--theme=almanac",
      "--act=scroll:bottom",
      "--act",
      "click:#filters",
      "--clip=#content",
      "--out=tmp/shot.png",
      "--reuse=http://127.0.0.1:8080/",
      "--allow-stale",
    ]),
    {
      fixture: null,
      route: "/build",
      viewport: "compact",
      theme: "almanac",
      actions: ["scroll:bottom", "click:#filters"],
      clip: "#content",
      out: "tmp/shot.png",
      reuse: "http://127.0.0.1:8080/",
      allowStale: true,
    },
  );
});

void test("parseArgs refuses conflicting or invalid flags", () => {
  assert.throws(() => parseArgs(["--fixture", "x", "--route", "/build"]), /choose one of --fixture or --route/);
  assert.throws(() => parseArgs([]), /one of --fixture or --route is required/);
  assert.throws(() => parseArgs(["--route", "build"]), /--route must be an absolute path/);
  assert.throws(() => parseArgs(["--fixture", "x", "--viewport", "desktop"]), /unknown viewport "desktop"/);
  assert.throws(() => parseArgs(["--fixture", "x", "--theme", "neon"]), /unknown theme "neon"/);
  assert.throws(() => parseArgs(["--fixture", "x", "--bogus"]), /unknown argument: --bogus/);
  assert.throws(() => parseArgs(["--fixture"]), /--fixture needs a value/);
  assert.throws(() => parseArgs(["--fixture", "x", "--act"]), /--act needs a value/);
});

void test("parseAuditArgs reads --all-themes and rejects unknown flags", () => {
  assert.deepEqual(parseAuditArgs([]), { allThemes: false });
  assert.deepEqual(parseAuditArgs(["--all-themes"]), { allThemes: true });
  assert.throws(() => parseAuditArgs(["--bogus"]), /unknown argument: --bogus/);
});

void test("normalizeBase trims trailing slashes and requires http(s)", () => {
  assert.equal(normalizeBase("http://127.0.0.1:8080/"), "http://127.0.0.1:8080");
  assert.equal(normalizeBase("https://example.test///"), "https://example.test");
  assert.throws(() => normalizeBase("not a url"), /invalid --reuse URL/);
  assert.throws(() => normalizeBase("ftp://example.test"), /--reuse must be an http\(s\) URL/);
});

void test("routeScreen turns paths into stable screen names", () => {
  assert.equal(routeScreen("/"), "home");
  assert.equal(routeScreen("/build"), "build");
  assert.equal(routeScreen("/groups/42/week"), "groups-42-week");
  assert.equal(routeScreen("/slips/7/pick/signals?sig=good_price"), "slips-7-pick-signals");
  assert.equal(routeScreen("/build/players/4362628?market=REC_YDS&line=74.5"), "build-players-4362628");
  assert.equal(routeScreen("/s/token#fragment"), "s-token");
});

void test("resolveFreshness matches HEAD, unverified builds, and stale reuse", () => {
  const head = headRevision();
  assert.ok(head, "tests need a git checkout with a HEAD commit");

  assert.equal(
    resolveFreshness({ revision: head, modified: false }, { reuse: false, allowStale: false, base: "http://x" }),
    "current",
  );
  assert.equal(
    resolveFreshness({ revision: head, modified: true }, { reuse: true, allowStale: false, base: "http://x" }),
    "unverified",
  );
  assert.equal(
    resolveFreshness(
      { revision: "0000000000000000000000000000000000000000", modified: false },
      { reuse: false, allowStale: false, base: "http://x" },
    ),
    "unverified",
  );
  assert.throws(
    () =>
      resolveFreshness(
        { revision: "0000000000000000000000000000000000000000", modified: false },
        { reuse: true, allowStale: false, base: "http://x" },
      ),
    /stale sandbox server at http:\/\/x/,
  );
  assert.equal(
    resolveFreshness(
      { revision: "0000000000000000000000000000000000000000", modified: false },
      { reuse: true, allowStale: true, base: "http://x" },
    ),
    "stale",
  );
});

void test("fetchInfo parses a sandbox response and refuses non-sandbox servers", async () => {
  const info: SandboxInfo = await fetchInfo(
    stubClient(new Response(JSON.stringify(validInfo()), { status: 200 })),
    "http://example.test",
    { reuse: true },
  );
  assert.equal(info.mode, "sandbox");
  assert.equal(info.fixtures["research-crowded"].path, "/build/players/4362628");

  await assert.rejects(
    fetchInfo(stubClient(new Response(JSON.stringify({ ...validInfo(), mode: "dev" }), { status: 200 })), "http://x", {
      reuse: true,
    }),
    /not a sandbox server: http:\/\/x \(mode is "dev"\)/,
  );
  await assert.rejects(
    fetchInfo(stubClient(new Response("<html>not json</html>", { status: 200 })), "http://x", { reuse: false }),
    /not a sandbox server: http:\/\/x \(GET \/dev\/sandbox\/info was not JSON\)/,
  );
  await assert.rejects(
    fetchInfo(stubClient(new Response("missing", { status: 404 })), "http://x", { reuse: true }),
    /not a sandbox server: http:\/\/x \(GET \/dev\/sandbox\/info returned 404\)/,
  );
  await assert.rejects(
    fetchInfo(stubClient(new Response("broken", { status: 500 })), "http://x", { reuse: false }),
    /GET \/dev\/sandbox\/info returned 500/,
  );
  await assert.rejects(
    fetchInfo(stubClient(new Error("connect ECONNREFUSED")), "http://x", { reuse: true }),
    /not a sandbox server: http:\/\/x \(GET \/dev\/sandbox\/info failed: connect ECONNREFUSED\)/,
  );
});

void test("fetchInfo runs the sandbox info guard on the payload", async () => {
  const incomplete = validInfo();
  delete incomplete.build;
  await assert.rejects(
    fetchInfo(stubClient(new Response(JSON.stringify(incomplete), { status: 200 })), "http://x", { reuse: true }),
    /sandbox info is missing build/,
  );
});
