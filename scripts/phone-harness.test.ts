// Unit tests for the phone harness: cookie jar, clip math, JSON guards, and
// DevTools message dispatch.

import assert from "node:assert/strict";
import { chmod, mkdir, mkdtemp, rm, writeFile } from "node:fs/promises";
import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import os from "node:os";
import path from "node:path";
import { test } from "node:test";
import {
  CDP,
  CookieClient,
  bundledChromeCandidates,
  chromeLaunchArgs,
  clipRect,
  openPage,
  parseAction,
  parsePageMeasurement,
  parseSandboxInfo,
  playwrightChromeCandidates,
  resolveLayoutWidth,
  screenshot,
  selectState,
  type CDPMessage,
} from "./phone-harness.ts";

type SocketListener = (event?: unknown) => void;

class FakeSocket {
  listeners = new Map<string, SocketListener[]>();
  sent: string[] = [];
  closed = false;

  addEventListener(type: string, listener: SocketListener): void {
    const list = this.listeners.get(type) ?? [];
    list.push(listener);
    this.listeners.set(type, list);
  }

  send(data: string): void {
    this.sent.push(data);
  }

  close(): void {
    this.closed = true;
    this.emit("close");
  }

  emit(type: string, event?: unknown): void {
    for (const listener of this.listeners.get(type) ?? []) {
      listener(event);
    }
  }

  receive(message: CDPMessage | string): void {
    const data = typeof message === "string" ? message : JSON.stringify(message);
    this.emit("message", { data });
  }
}

function connectFake(): { cdp: CDP; socket: FakeSocket } {
  const socket = new FakeSocket();
  const cdp = new CDP("ws://example.test/devtools", socket as unknown as WebSocket);
  socket.emit("open");
  return { cdp, socket };
}

function runtimeResult(value: unknown): CDP {
  return {
    send: (method: string, params: unknown) => {
      assert.equal(method, "Runtime.evaluate");
      assert.ok(typeof params === "object" && params !== null);
      return Promise.resolve({ result: { type: "object", value } });
    },
  } as unknown as CDP;
}

function validSandboxInfo(): Record<string, unknown> {
  return {
    mode: "sandbox",
    stage: "morning",
    clock: "2026-11-08T13:00:00Z",
    personas: [
      {
        id: "ada",
        email: "ada@sandbox.test",
        name: "Ada",
        groups: [
          { scope: "sunday-sandbox", groupId: 7, groupName: "Sunday Sandbox", default: true },
          { scope: "me", groupId: 9, groupName: "Me", default: false },
        ],
      },
    ],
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

function validMeasurement(): Record<string, unknown> {
  return {
    innerWidth: 412,
    scrollWidth: 412,
    bodyScrollWidth: 412,
    overflow: 0,
    scrollY: 12,
    pickBoard: {
      detailTop: 100,
      firstCard: { key: "moneyline", top: 120, relativeTop: 20 },
      rows: [{ id: "leg-1", height: 60 }],
      cells: [{ height: 48, text: "O 232.5" }],
      clippedNames: [{ text: "Ja'Marr Chase", clientWidth: 80, scrollWidth: 90 }],
      truncatedNames: ["Ja'Marr Chase"],
    },
    signals: {
      firstRowTop: 80,
      rows: [{ height: 55, text: "Good price" }],
    },
    research: {
      present: true,
      chart: {
        top: 200,
        dense: false,
        hideResults: false,
        scroll: { clientWidth: 300, scrollWidth: 320, overflowX: "auto" },
      },
      bars: [{ width: 20, height: 100 }],
      ownLineTicks: 2,
      weather: ["clear"],
      correlated: [{ key: "target_share", height: 32 }],
      marketStrip: {
        clientWidth: 300,
        scrollWidth: 500,
        scrollable: true,
        overflowX: "auto",
        chipCount: 23,
        chipHeights: [32, 32],
        hasActive: true,
      },
      beatOwnLine: "beats own line",
      oppDefense: { present: true, bars: 5 },
      clippedNames: [],
      minFontSize: 11,
      minFontText: "YDS",
    },
    layout: {
      pageHeight: 1800,
      texts: [
        {
          selector: "#slip-title",
          text: "Sunday six-leg parlay",
          fontSize: 20,
          fontWeight: 700,
          lineCount: 3,
          maxLineWidth: 24,
          wordCount: 3,
          clientWidth: 40,
          scrollWidth: 40,
          overflowX: "visible",
          inScrollContainer: false,
          textOverflow: "clip",
          whiteSpace: "normal",
          lineClamp: null,
          hasTitle: false,
          hasAriaLabel: false,
          ancestorHasTitle: false,
          ancestorHasAriaLabel: false,
          srOnly: false,
          color: "rgb(28, 25, 23)",
          background: "rgb(250, 246, 238)",
          backgroundUnmeasured: false,
        },
        {
          selector: "#hero-link",
          text: "Read the recap",
          fontSize: 14,
          fontWeight: 400,
          lineCount: 1,
          maxLineWidth: 80,
          wordCount: 3,
          clientWidth: 80,
          scrollWidth: 80,
          overflowX: "visible",
          inScrollContainer: false,
          textOverflow: "clip",
          whiteSpace: "normal",
          lineClamp: null,
          hasTitle: false,
          hasAriaLabel: false,
          ancestorHasTitle: false,
          ancestorHasAriaLabel: true,
          srOnly: false,
          color: "rgb(244, 244, 245)",
          background: null,
          backgroundUnmeasured: true,
        },
      ],
      boxes: [
        {
          selector: "#action-group",
          clientWidth: 160,
          scrollWidth: 240,
          overflowX: "hidden",
          inScrollContainer: false,
          childCount: 3,
        },
      ],
      contrast: [
        {
          color: "rgb(28, 25, 23)",
          background: "rgb(250, 246, 238)",
          fontSize: 20,
          fontWeight: 700,
          sample: "#slip-title",
          count: 2,
        },
        {
          color: "rgb(244, 244, 245)",
          background: null,
          fontSize: 14,
          fontWeight: 400,
          sample: "#hero-link",
          count: 1,
        },
      ],
      primaryActions: [
        {
          selector: "#save-slip",
          text: "Save slip",
        },
      ],
    },
  };
}

void test("CDP resolves and rejects DevTools responses by id", async () => {
  const { cdp, socket } = connectFake();

  const resolved = cdp.send("Page.enable", {});
  await Promise.resolve();
  assert.equal(socket.sent.length, 1);
  assert.deepEqual(JSON.parse(socket.sent[0]) as unknown, { id: 1, method: "Page.enable", params: {} });
  socket.receive({ id: 1, result: {} });
  assert.deepEqual(await resolved, {});

  const rejected = cdp.send("Page.navigate", { url: "http://example.test/" });
  await Promise.resolve();
  assert.deepEqual(JSON.parse(socket.sent[1]) as unknown, {
    id: 2,
    method: "Page.navigate",
    params: { url: "http://example.test/" },
  });
  socket.receive({ id: 2, error: { code: -1, message: "boom" } });
  await assert.rejects(rejected, /boom/);
});

void test("CDP dispatches events to handlers and once listeners", async () => {
  const { cdp, socket } = connectFake();
  const seen: unknown[] = [];
  cdp.on("Page.loadEventFired", (params) => {
    seen.push(params);
  });

  socket.receive({ method: "Page.loadEventFired", params: { timestamp: 7 } });
  assert.deepEqual(seen, [{ timestamp: 7 }]);

  const wait = cdp.once("Page.loadEventFired", 1000);
  socket.receive({ method: "Page.loadEventFired", params: { timestamp: 8 } });
  assert.deepEqual(await wait.promise, { timestamp: 8 });
  assert.equal(seen.length, 2);

  socket.receive({ method: "Page.loadEventFired", params: { timestamp: 9 } });
  assert.equal(seen.length, 3);
});

void test("CDP rejects pending calls when the socket closes", async () => {
  const { cdp, socket } = connectFake();
  const pending = cdp.send("Page.enable", {});
  await Promise.resolve();
  socket.emit("close");
  await assert.rejects(pending, /Chrome DevTools socket closed/);
  await assert.rejects(cdp.send("Page.enable", {}), /Chrome DevTools socket closed/);
});

void test("CookieClient absorbs, orders, and deletes cookies", () => {
  const client = new CookieClient("http://example.test");
  const headers = new Headers();
  headers.append("Set-Cookie", "pc_session=abc; Path=/; HttpOnly");
  headers.append("Set-Cookie", "pc_group=7; Path=/");
  headers.append("Set-Cookie", "malformed; Path=/");
  client.absorb(new Response(null, { headers }));
  assert.equal(client.cookieHeader(), "pc_session=abc; pc_group=7");

  const deleteHeaders = new Headers();
  deleteHeaders.append("Set-Cookie", "pc_session=; Path=/; Max-Age=0");
  deleteHeaders.append("Set-Cookie", "token=a=b=c; Path=/");
  client.absorb(new Response(null, { headers: deleteHeaders }));
  assert.equal(client.cookieHeader(), "pc_group=7; token=a=b=c");
});

void test("CookieClient request sends stored cookies and absorbs response cookies", async () => {
  const seen: string[] = [];
  const server = createServer((request: IncomingMessage, response: ServerResponse) => {
    seen.push(request.headers.cookie ?? "");
    if (request.url === "/set") {
      response.setHeader("Set-Cookie", ["a=1; Path=/", "b=2; Path=/"]);
    }
    response.end("ok");
  });
  await new Promise<void>((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      resolve();
    });
  });
  try {
    const address = server.address();
    assert.ok(address && typeof address !== "string");
    const client = new CookieClient(`http://127.0.0.1:${address.port}`);
    assert.equal(await client.text("/set"), "ok");
    assert.equal(client.cookieHeader(), "a=1; b=2");
    assert.equal(await client.text("/check"), "ok");
    assert.deepEqual(seen, ["", "a=1; b=2"]);
  } finally {
    await new Promise<void>((resolve, reject) => {
      server.close((error) => {
        if (error) {
          reject(error);
          return;
        }
        resolve();
      });
    });
  }
});

void test("clipRect floors coordinates, clamps negatives, and ceils size", async () => {
  assert.deepEqual(await clipRect(runtimeResult({ x: 10.7, y: -3.2, width: 100.1, height: 50.2 }), "#card"), {
    x: 10,
    y: 0,
    width: 101,
    height: 51,
  });
  assert.deepEqual(await clipRect(runtimeResult({ x: -0.5, y: 20.9, width: 10, height: 10 }), "#card"), {
    x: 0,
    y: 20,
    width: 10,
    height: 10,
  });
});

void test("clipRect rejects a missing selector or a zero-size element", async () => {
  await assert.rejects(clipRect(runtimeResult(null), "#missing"), /clip selector not found/);
  await assert.rejects(
    clipRect(runtimeResult({ x: 0, y: 0, width: 0, height: 10 }), "#empty"),
    /clip selector has zero size/,
  );
  await assert.rejects(
    clipRect(runtimeResult({ x: 0, y: 0, width: 10, height: 0 }), "#empty"),
    /clip selector has zero size/,
  );
});

function scriptedScreenshotCDP(evaluated: unknown[]): {
  cdp: CDP;
  calls: Array<{ method: string; params: unknown }>;
} {
  const calls: Array<{ method: string; params: unknown }> = [];
  const values = [...evaluated];
  const cdp = {
    send: (method: string, params: unknown) => {
      calls.push({ method, params });
      if (method === "Runtime.evaluate") {
        return Promise.resolve({ result: { type: "object", value: values.shift() } });
      }
      if (method === "Page.captureScreenshot") {
        return Promise.resolve({ data: Buffer.from("png").toString("base64") });
      }
      return Promise.reject(new Error(`unexpected DevTools method ${method}`));
    },
  } as unknown as CDP;
  return { cdp, calls };
}

void test("screenshot captures a full page with neutralized sticky chrome", async () => {
  const { cdp, calls } = scriptedScreenshotCDP([true, { x: 0, y: 0, width: 412.4, height: 1800.2 }, true]);
  const result = await screenshot(cdp, { fullPage: true });
  assert.equal(result.pageHeight, 1801);
  assert.equal(result.bytes, 3);
  assert.equal(calls.length, 4);
  const neutralize = calls[0].params as { expression: string };
  assert.match(neutralize.expression, /position === "fixed" \|\| position === "sticky"/);
  assert.match(neutralize.expression, /position: static !important/);
  assert.equal(calls[1].method, "Runtime.evaluate");
  const capture = calls[2].params as Record<string, unknown>;
  assert.deepEqual(capture, {
    format: "png",
    clip: { x: 0, y: 0, width: 413, height: 1801, scale: 1 },
    captureBeyondViewport: true,
  });
  const restore = calls[3].params as { expression: string };
  assert.match(restore.expression, /removeAttribute/);
});

void test("openPage clears browser cookies before setting a state or opening signed out", async () => {
  const calls: Array<{ method: string; params: unknown }> = [];
  const cdp = {
    send: (method: string, params: unknown) => {
      calls.push({ method, params });
      return Promise.resolve({});
    },
  } as unknown as CDP;
  await openPage(cdp, {
    base: "http://example.test",
    viewport: { id: "reference", label: "reference", width: 412, height: 915 },
    cookies: new Map([["pc_session", "abc"]]),
  });
  assert.deepEqual(calls, [
    { method: "Network.clearBrowserCookies", params: {} },
    {
      method: "Network.setCookie",
      params: { name: "pc_session", value: "abc", url: "http://example.test", path: "/" },
    },
    {
      method: "Emulation.setDeviceMetricsOverride",
      params: {
        width: 412,
        height: 915,
        deviceScaleFactor: 1,
        mobile: true,
        screenWidth: 412,
        screenHeight: 915,
      },
    },
  ]);

  calls.length = 0;
  await openPage(cdp, { base: "http://example.test", cookies: new Map() });
  assert.deepEqual(calls, [{ method: "Network.clearBrowserCookies", params: {} }]);
});

void test("screenshot keeps viewport and clip captures untouched", async () => {
  const viewport = scriptedScreenshotCDP([]);
  const plain = await screenshot(viewport.cdp);
  assert.equal(plain.pageHeight, null);
  assert.equal(viewport.calls.length, 1);
  assert.deepEqual(viewport.calls[0], {
    method: "Page.captureScreenshot",
    params: { format: "png" },
  });

  const clipped = scriptedScreenshotCDP([]);
  const result = await screenshot(clipped.cdp, { clip: { x: 1, y: 2, width: 30, height: 40 } });
  assert.equal(result.pageHeight, null);
  assert.equal(clipped.calls.length, 1);
  assert.deepEqual(clipped.calls[0], {
    method: "Page.captureScreenshot",
    params: {
      format: "png",
      clip: { x: 1, y: 2, width: 30, height: 40, scale: 1 },
      captureBeyondViewport: true,
    },
  });
});

void test("parseSandboxInfo accepts the info route shape and names missing fields", () => {
  const info = parseSandboxInfo(validSandboxInfo());
  assert.equal(info.mode, "sandbox");
  assert.equal(info.stage, "morning");
  assert.deepEqual(info.personas, [
    {
      id: "ada",
      email: "ada@sandbox.test",
      name: "Ada",
      groups: [
        { scope: "sunday-sandbox", groupId: 7, groupName: "Sunday Sandbox", default: true },
        { scope: "me", groupId: 9, groupName: "Me", default: false },
      ],
    },
  ]);
  assert.equal(info.build.revision, "abc123");
  assert.equal(info.fixtures["research-crowded"].path, "/build/players/4362628");
  assert.equal(info.scenarios[0].path, "/groups/7/week");
  assert.deepEqual(info.scenarios[0].blocks, []);
  assert.equal(info.active.persona, "ada");
  assert.equal(info.active.groupId, 7);
  assert.equal(info.active.groupName, "Sunday Sandbox");

  assert.throws(() => parseSandboxInfo(null), /sandbox info must be an object/);
  const missingStage = validSandboxInfo();
  delete missingStage.stage;
  assert.throws(() => parseSandboxInfo(missingStage), /sandbox info is missing stage/);
  assert.throws(
    () => parseSandboxInfo({ ...validSandboxInfo(), personas: [{ id: "ada", email: "ada@sandbox.test" }] }),
    /sandbox info\.personas\[0\] is missing name/,
  );
  const missingGroups = validSandboxInfo();
  (missingGroups.personas as Array<Record<string, unknown>>)[0] = {
    id: "ada",
    email: "ada@sandbox.test",
    name: "Ada",
  };
  assert.throws(() => parseSandboxInfo(missingGroups), /sandbox info\.personas\[0\] is missing groups/);
  assert.throws(
    () =>
      parseSandboxInfo({
        ...validSandboxInfo(),
        personas: [
          {
            id: "ada",
            email: "ada@sandbox.test",
            name: "Ada",
            groups: [{ scope: "me", groupId: 9, groupName: "Me" }],
          },
        ],
      }),
    /sandbox info\.personas\[0\]\.groups\[0\] is missing default/,
  );
  assert.throws(
    () => parseSandboxInfo({ ...validSandboxInfo(), build: { revision: "abc", modified: "no", goVersion: "go" } }),
    /sandbox info\.build\.modified must be a boolean/,
  );
  assert.throws(
    () =>
      parseSandboxInfo({
        ...validSandboxInfo(),
        fixtures: { broken: { path: "/x", provenance: "Derived", note: 1 } },
      }),
    /sandbox info\.fixtures\.broken\.note must be a string/,
  );
  const missingScenarios = validSandboxInfo();
  delete missingScenarios.scenarios;
  assert.throws(() => parseSandboxInfo(missingScenarios), /sandbox info is missing scenarios/);
  assert.throws(
    () =>
      parseSandboxInfo({
        ...validSandboxInfo(),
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
            blocks: ["bogus"],
            actions: [],
            provenance: "derived",
            note: "",
          },
        ],
      }),
    /sandbox info\.scenarios\[0\]\.blocks\[0\] must be one of pickBoard, signals, research, layout/,
  );
  assert.throws(
    () => parseSandboxInfo({ ...validSandboxInfo(), active: { persona: "ada", groupName: "Sunday Sandbox" } }),
    /sandbox info\.active is missing groupId/,
  );
});

void test("parsePageMeasurement accepts all blocks and names missing fields", () => {
  const measurement = parsePageMeasurement(validMeasurement());
  assert.equal(measurement.overflow, 0);
  assert.equal(measurement.pickBoard?.missingDetail, false);
  if (measurement.pickBoard && !measurement.pickBoard.missingDetail) {
    assert.equal(measurement.pickBoard.firstCard?.key, "moneyline");
    assert.deepEqual(measurement.pickBoard.clippedNames, [{ text: "Ja'Marr Chase", clientWidth: 80, scrollWidth: 90 }]);
  } else {
    assert.fail("expected a populated pickBoard measurement");
  }
  assert.equal(measurement.signals?.firstRowTop, 80);
  assert.equal(measurement.research?.marketStrip?.chipCount, 23);
  assert.equal(measurement.research?.chart?.scroll?.overflowX, "auto");
  assert.equal(measurement.research?.oppDefense?.bars, 5);
  assert.equal(measurement.layout?.pageHeight, 1800);
  assert.equal(measurement.layout?.texts.length, 2);
  assert.equal(measurement.layout?.texts[0].lineClamp, null);
  assert.equal(measurement.layout?.texts[1].background, null);
  assert.equal(measurement.layout?.texts[1].backgroundUnmeasured, true);
  assert.equal(measurement.layout?.texts[1].ancestorHasAriaLabel, true);
  assert.deepEqual(measurement.layout?.boxes, [
    {
      selector: "#action-group",
      clientWidth: 160,
      scrollWidth: 240,
      overflowX: "hidden",
      inScrollContainer: false,
      childCount: 3,
    },
  ]);
  assert.equal(measurement.layout?.contrast[0].count, 2);
  assert.equal(measurement.layout?.contrast[1].background, null);
  assert.deepEqual(measurement.layout?.primaryActions, [{ selector: "#save-slip", text: "Save slip" }]);

  const missingDetail = parsePageMeasurement({
    innerWidth: 412,
    scrollWidth: 412,
    bodyScrollWidth: 412,
    overflow: 0,
    scrollY: 0,
    pickBoard: { missingDetail: true },
    signals: null,
  });
  assert.deepEqual(missingDetail.pickBoard, { missingDetail: true });
  assert.equal(missingDetail.research, undefined);
  assert.equal(missingDetail.layout, undefined);

  assert.throws(() => parsePageMeasurement({}), /page measurement is missing pickBoard/);
  const missingInnerWidth = {
    innerWidth: undefined,
    scrollWidth: 412,
    bodyScrollWidth: 412,
    overflow: 0,
    scrollY: 0,
    pickBoard: null,
    signals: null,
  };
  assert.throws(() => parsePageMeasurement(missingInnerWidth), /page measurement\.innerWidth must be a finite number/);
  assert.throws(
    () => parsePageMeasurement({ ...validMeasurement(), overflow: "0" }),
    /page measurement\.overflow must be a finite number/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        innerWidth: 412,
        scrollWidth: 412,
        bodyScrollWidth: 412,
        overflow: 0,
        scrollY: 0,
        pickBoard: { missingDetail: false },
        signals: null,
      }),
    /page measurement\.pickBoard is missing firstCard/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        innerWidth: 412,
        scrollWidth: 412,
        bodyScrollWidth: 412,
        overflow: 0,
        scrollY: 0,
        pickBoard: null,
        signals: { firstRowTop: "top", rows: [] },
      }),
    /page measurement\.signals\.firstRowTop must be a finite number or null/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        research: { ...(validMeasurement().research as Record<string, unknown>), present: false },
      }),
    /page measurement\.research\.present must be true/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        research: {
          ...(validMeasurement().research as Record<string, unknown>),
          chart: { top: 1, dense: "no", hideResults: false, scroll: null },
        },
      }),
    /page measurement\.research\.chart\.dense must be a boolean/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        layout: { ...(validMeasurement().layout as Record<string, unknown>), pageHeight: "tall" },
      }),
    /page measurement\.layout\.pageHeight must be a finite number/,
  );
  const layout = validMeasurement().layout as {
    texts: Array<Record<string, unknown>>;
    contrast: Array<Record<string, unknown>>;
  };
  const text = { ...layout.texts[0] };
  delete text.selector;
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        layout: { ...(validMeasurement().layout as Record<string, unknown>), texts: [text] },
      }),
    /page measurement\.layout\.texts\[0\] is missing selector/,
  );
  const missingScroll = { ...layout.texts[0] };
  delete missingScroll.inScrollContainer;
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        layout: { ...(validMeasurement().layout as Record<string, unknown>), texts: [missingScroll] },
      }),
    /page measurement\.layout\.texts\[0\] is missing inScrollContainer/,
  );
  const missingWordCount = { ...layout.texts[0] };
  delete missingWordCount.wordCount;
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        layout: { ...(validMeasurement().layout as Record<string, unknown>), texts: [missingWordCount] },
      }),
    /page measurement\.layout\.texts\[0\] is missing wordCount/,
  );
  assert.throws(
    () =>
      parsePageMeasurement({
        ...validMeasurement(),
        layout: {
          ...(validMeasurement().layout as Record<string, unknown>),
          contrast: [{ ...layout.contrast[0], background: false }],
        },
      }),
    /page measurement\.layout\.contrast\[0\]\.background must be a string or null/,
  );
});

void test("resolveLayoutWidth falls back to the rendered rect for inline boxes", () => {
  assert.equal(resolveLayoutWidth(0, 82), 82);
  assert.equal(resolveLayoutWidth(40, 82), 40);
});

void test("parseAction returns a discriminated action or throws", () => {
  assert.deepEqual(parseAction("wait:250"), { kind: "wait", target: "250" });
  assert.deepEqual(parseAction("click:#filters"), { kind: "click", target: "#filters" });
  assert.deepEqual(parseAction("scroll:bottom"), { kind: "scroll", target: "bottom" });
  assert.throws(() => parseAction("scroll"), /expected kind:target/);
  assert.throws(() => parseAction("hover:#filters"), /unknown action kind: hover/);
});

interface FakeSandboxCall {
  method: string;
  path: string;
  hxRequest: string;
  form: Record<string, string>;
}

interface FakeSandbox {
  base: string;
  calls: FakeSandboxCall[];
  close(): Promise<void>;
}

const FAKE_PERSONAS = new Set(["ada", "ben", "dex"]);

function fakeDefaultScope(persona: string): string {
  return persona === "dex" ? "me" : "sunday-sandbox";
}

function fakeGroupID(persona: string, scope: string, generation: number): number {
  if (scope === "sunday-sandbox") {
    return 100 + generation;
  }
  if (persona === "dex") {
    return 300 + generation;
  }
  return 200 + generation;
}

function fakeSession(persona: string, generation: number): string {
  return `session-${persona}-${generation}`;
}

function fakePersonaGroups(persona: string, generation: number): Record<string, unknown>[] {
  const scopes = persona === "dex" ? ["me"] : ["sunday-sandbox", "me"];
  return scopes.map((scope) => ({
    scope,
    groupId: fakeGroupID(persona, scope, generation),
    groupName: scope === "me" ? "Me" : "Sunday Sandbox",
    default: scope === fakeDefaultScope(persona),
  }));
}

function fakePersonaFromSession(value: string | undefined): string | null {
  const match = value?.match(/^session-(.+)-(\d+)$/);
  if (!match) {
    return null;
  }
  const persona = match[1];
  return FAKE_PERSONAS.has(persona) ? persona : null;
}

function fakeCookies(request: IncomingMessage): Map<string, string> {
  const cookies = new Map<string, string>();
  const header = request.headers.cookie ?? "";
  for (const part of header.split(";")) {
    const pair = part.trim();
    const separator = pair.indexOf("=");
    if (separator > 0) {
      cookies.set(pair.slice(0, separator), pair.slice(separator + 1));
    }
  }
  return cookies;
}

function fakeScenario(
  id: string,
  stage: string,
  persona: string,
  group: string,
  groupId: number,
  groupName: string,
  path: string,
): Record<string, unknown> {
  return {
    id,
    stage,
    persona,
    group,
    groupId,
    groupName,
    target: id,
    path,
    blocks: [],
    actions: [],
    provenance: "derived",
    note: "",
  };
}

async function requestBody(request: IncomingMessage): Promise<string> {
  const chunks: Buffer[] = [];
  for await (const chunk of request) {
    chunks.push(Buffer.from(chunk as Uint8Array));
  }
  return Buffer.concat(chunks).toString("utf8");
}

async function startFakeSandbox(
  options: {
    stage?: string;
    ignorePersonaSwitch?: boolean;
    ignoreGroupSwitch?: boolean;
  } = {},
): Promise<FakeSandbox> {
  const state = {
    stage: options.stage ?? "morning",
    generation: 0,
    ignorePersonaSwitch: options.ignorePersonaSwitch ?? false,
    ignoreGroupSwitch: options.ignoreGroupSwitch ?? false,
  };
  const calls: FakeSandboxCall[] = [];

  async function handleRequest(request: IncomingMessage, response: ServerResponse): Promise<void> {
    const pathname = request.url ?? "/";
    const method = request.method ?? "GET";
    const hxRequest = String(request.headers["hx-request"] ?? "");
    const cookies = fakeCookies(request);
    const persona = fakePersonaFromSession(cookies.get("pc_session"));

    if (method === "GET" && pathname === "/dev/sandbox/info") {
      if (!persona) {
        response.statusCode = 401;
        response.end("unauthorized");
        return;
      }
      const groupId = Number.parseInt(cookies.get("pc_group") ?? "", 10);
      const groupName = fakeGroupName(persona, groupId, state.generation);
      const scenarios = [
        fakeScenario(
          "week-shared",
          "morning",
          "ada",
          "sunday-sandbox",
          fakeGroupID("ada", "sunday-sandbox", state.generation),
          "Sunday Sandbox",
          `/groups/${fakeGroupID("ada", "sunday-sandbox", state.generation)}/week`,
        ),
        fakeScenario(
          "week-solo",
          "morning",
          "ada",
          "me",
          fakeGroupID("ada", "me", state.generation),
          "Me",
          `/groups/${fakeGroupID("ada", "me", state.generation)}/week`,
        ),
        fakeScenario(
          "week-outsider",
          "morning",
          "dex",
          "me",
          fakeGroupID("dex", "me", state.generation),
          "Me",
          `/groups/${fakeGroupID("dex", "me", state.generation)}/week`,
        ),
        fakeScenario("share-signed-out", "morning", "", "", 0, "", "/s/token"),
      ];
      const body = {
        mode: "sandbox",
        stage: state.stage,
        clock: "2026-11-08T13:00:00Z",
        personas: [
          {
            id: "ada",
            email: "ada@sandbox.test",
            name: "Ada",
            groups: fakePersonaGroups("ada", state.generation),
          },
          {
            id: "ben",
            email: "ben@sandbox.test",
            name: "Ben",
            groups: fakePersonaGroups("ben", state.generation),
          },
          {
            id: "dex",
            email: "dex@sandbox.test",
            name: "Dex",
            groups: fakePersonaGroups("dex", state.generation),
          },
        ],
        build: { revision: "abc123", modified: false, goVersion: "go1.27.5" },
        fixtures: {},
        scenarios,
        active: { persona, groupId, groupName },
      };
      response.setHeader("Content-Type", "application/json");
      response.end(JSON.stringify(body));
      return;
    }

    if (method !== "POST") {
      response.statusCode = 404;
      response.end("not found");
      return;
    }
    const body = await requestBody(request);
    const form = Object.fromEntries(new URLSearchParams(body));
    calls.push({ method, path: pathname, hxRequest, form });
    if (hxRequest !== "true") {
      response.statusCode = 403;
      response.end("forbidden");
      return;
    }

    if (pathname === "/dev/sandbox/stage") {
      const stage = form.stage;
      if (!stage) {
        response.statusCode = 422;
        response.end("missing stage");
        return;
      }
      state.stage = stage;
      state.generation += 1;
      const activePersona = persona ?? "ada";
      response.setHeader("Set-Cookie", [
        `pc_session=${fakeSession(activePersona, state.generation)}; Path=/`,
        `pc_group=${fakeGroupID(activePersona, fakeDefaultScope(activePersona), state.generation)}; Path=/`,
      ]);
      response.end("ok");
      return;
    }
    if (pathname === "/dev/sandbox/persona") {
      const nextPersona = form.persona ?? "";
      if (!FAKE_PERSONAS.has(nextPersona)) {
        response.statusCode = 422;
        response.end("unknown persona");
        return;
      }
      if (!state.ignorePersonaSwitch) {
        response.setHeader("Set-Cookie", [
          `pc_session=${fakeSession(nextPersona, state.generation)}; Path=/`,
          `pc_group=${fakeGroupID(nextPersona, fakeDefaultScope(nextPersona), state.generation)}; Path=/`,
        ]);
      }
      response.end("ok");
      return;
    }
    if (pathname === "/groups/switch") {
      const nextGroupId = Number.parseInt(form.group_id ?? "", 10);
      const activePersona = persona ?? "";
      const validShared =
        activePersona !== "dex" && nextGroupId === fakeGroupID(activePersona, "sunday-sandbox", state.generation);
      const validMe = nextGroupId === fakeGroupID(activePersona, "me", state.generation);
      if (!validShared && !validMe) {
        response.statusCode = 404;
        response.end("not found");
        return;
      }
      if (!state.ignoreGroupSwitch) {
        response.setHeader("Set-Cookie", `pc_group=${nextGroupId}; Path=/`);
      }
      response.setHeader("Hx-Redirect", "/groups");
      response.end("ok");
      return;
    }
    response.statusCode = 404;
    response.end("not found");
  }

  const server = createServer((request, response) => {
    void handleRequest(request, response).catch(() => {
      response.statusCode = 500;
      response.end("error");
    });
  });
  await new Promise<void>((resolve, reject) => {
    server.once("error", reject);
    server.listen(0, "127.0.0.1", () => {
      resolve();
    });
  });
  const address = server.address();
  if (!address || typeof address === "string") {
    throw new Error("fake sandbox has no port");
  }
  return {
    base: `http://127.0.0.1:${address.port}`,
    calls,
    close: () =>
      new Promise<void>((resolve, reject) => {
        server.close((error) => {
          if (error) {
            reject(error);
            return;
          }
          resolve();
        });
      }),
  };
}

function fakeGroupName(persona: string, groupId: number, generation: number): string {
  if (persona !== "dex" && groupId === fakeGroupID(persona, "sunday-sandbox", generation)) {
    return "Sunday Sandbox";
  }
  if (groupId === fakeGroupID(persona, "me", generation)) {
    return "Me";
  }
  return "Unknown";
}

function fakeClient(sandbox: FakeSandbox, persona = "ada", generation = 0, scope = "sunday-sandbox"): CookieClient {
  const client = new CookieClient(sandbox.base);
  client.cookies.set("pc_session", fakeSession(persona, generation));
  client.cookies.set("pc_group", String(fakeGroupID(persona, scope, generation)));
  return client;
}

void test("selectState switches stage, persona, and group with reissued cookies", async () => {
  const sandbox = await startFakeSandbox();
  try {
    const client = fakeClient(sandbox);
    const stageOnly = await selectState(client, { stage: "early-loss", persona: "ada", group: "sunday-sandbox" });
    assert.equal(stageOnly.info.stage, "early-loss");
    assert.equal(stageOnly.stage, "early-loss");
    assert.equal(stageOnly.persona, "ada");
    assert.equal(stageOnly.group, "sunday-sandbox");
    assert.equal(stageOnly.groupId, 101);
    assert.equal(stageOnly.groupName, "Sunday Sandbox");
    assert.equal(stageOnly.client, client);
    assert.equal(stageOnly.cookies.get("pc_session"), "session-ada-1");
    assert.equal(stageOnly.cookies.get("pc_group"), "101");
    assert.equal(client.cookies.get("pc_session"), "session-ada-1");
    assert.deepEqual(
      sandbox.calls.map((call) => [call.path, call.hxRequest, call.form]),
      [["/dev/sandbox/stage", "true", { stage: "early-loss" }]],
    );

    // A persona switch reissues session and group; resolving Dex's own Me id
    // means no group switch is needed.
    const personaOnly = await selectState(client, { stage: "early-loss", persona: "dex", group: "me" });
    assert.equal(personaOnly.persona, "dex");
    assert.equal(personaOnly.groupId, 301);
    assert.equal(personaOnly.groupName, "Me");
    assert.equal(personaOnly.cookies.get("pc_session"), "session-dex-1");
    assert.equal(personaOnly.cookies.get("pc_group"), "301");
    assert.deepEqual(
      sandbox.calls.slice(1).map((call) => [call.path, call.hxRequest, call.form]),
      [["/dev/sandbox/persona", "true", { persona: "dex" }]],
    );

    await selectState(client, { stage: "early-loss", persona: "ada", group: "sunday-sandbox" });
    const groupSwitch = await selectState(client, { stage: "early-loss", persona: "ada", group: "me" });
    assert.equal(groupSwitch.groupId, 201);
    assert.equal(groupSwitch.groupName, "Me");
    assert.equal(groupSwitch.cookies.get("pc_group"), "201");
    assert.equal(client.cookies.get("pc_group"), "201");
    assert.deepEqual(
      sandbox.calls.slice(2).map((call) => [call.path, call.form]),
      [
        ["/dev/sandbox/persona", { persona: "ada" }],
        ["/groups/switch", { group_id: "201" }],
      ],
    );
  } finally {
    await sandbox.close();
  }
});

void test("selectState resolves any persona and group scope from the info payload", async () => {
  const sandbox = await startFakeSandbox();
  try {
    const client = fakeClient(sandbox);
    const ben = await selectState(client, { stage: "morning", persona: "ben", group: "me" });
    assert.equal(ben.persona, "ben");
    assert.equal(ben.group, "me");
    assert.equal(ben.groupId, 200);
    assert.equal(ben.groupName, "Me");
    assert.equal(ben.cookies.get("pc_group"), "200");
    assert.deepEqual(
      sandbox.calls.map((call) => [call.path, call.form]),
      [
        ["/dev/sandbox/persona", { persona: "ben" }],
        ["/groups/switch", { group_id: "200" }],
      ],
    );
  } finally {
    await sandbox.close();
  }
});

void test("selectState skips unchanged switches and corrects a drifted active group", async () => {
  const sandbox = await startFakeSandbox();
  try {
    const client = fakeClient(sandbox);
    const steady = await selectState(client, { stage: "morning", persona: "ada", group: "sunday-sandbox" });
    assert.equal(steady.groupId, 100);
    assert.equal(steady.cookies.get("pc_session"), "session-ada-0");
    assert.equal(steady.cookies.get("pc_group"), "100");
    assert.equal(sandbox.calls.length, 0);

    // Simulate the sign-in fallback that leaves the solo group active even
    // though the caller is Ada in the shared morning state.
    client.cookies.set("pc_group", "200");
    const corrected = await selectState(client, { stage: "morning", persona: "ada", group: "sunday-sandbox" });
    assert.equal(corrected.groupId, 100);
    assert.equal(corrected.cookies.get("pc_group"), "100");
    assert.deepEqual(
      sandbox.calls.map((call) => [call.path, call.form]),
      [["/groups/switch", { group_id: "100" }]],
    );
  } finally {
    await sandbox.close();
  }
});

void test("selectState fails when active state does not match the target", async () => {
  const badGroup = await startFakeSandbox({ ignoreGroupSwitch: true });
  try {
    const client = fakeClient(badGroup);
    await assert.rejects(
      selectState(client, { stage: "morning", persona: "ada", group: "me" }),
      /active state is persona "ada" group 100 \(Sunday Sandbox\), expected persona "ada" group 200 \(Me\)/,
    );
  } finally {
    await badGroup.close();
  }

  const badPersona = await startFakeSandbox({ ignorePersonaSwitch: true });
  try {
    const client = fakeClient(badPersona);
    await assert.rejects(
      selectState(client, { stage: "morning", persona: "dex", group: "me" }),
      /active persona is "ada" after switching to "dex"/,
    );
  } finally {
    await badPersona.close();
  }
});

void test("selectState returns no cookies for signed-out targets and keeps the jar", async () => {
  const sandbox = await startFakeSandbox();
  try {
    const client = fakeClient(sandbox);
    const signedOut = await selectState(client, { stage: "morning", persona: "", group: "" });
    assert.equal(signedOut.persona, "");
    assert.equal(signedOut.group, "");
    assert.equal(signedOut.groupId, 0);
    assert.equal(signedOut.groupName, "");
    assert.equal(signedOut.cookies.size, 0);
    assert.equal(signedOut.client, client);
    assert.equal(client.cookies.get("pc_session"), "session-ada-0");
    assert.equal(sandbox.calls.length, 0);

    const nextStage = await selectState(client, { stage: "early-loss", persona: "", group: "" });
    assert.equal(nextStage.info.stage, "early-loss");
    assert.equal(nextStage.cookies.size, 0);
    assert.equal(client.cookies.get("pc_session"), "session-ada-1");
    assert.deepEqual(
      sandbox.calls.map((call) => [call.path, call.form]),
      [["/dev/sandbox/stage", { stage: "early-loss" }]],
    );
  } finally {
    await sandbox.close();
  }
});

void test("selectState rejects incomplete targets and unknown group scopes", async () => {
  const sandbox = await startFakeSandbox();
  try {
    const client = fakeClient(sandbox);
    await assert.rejects(selectState(client, { stage: "", persona: "ada", group: "me" }), /requires a stage/);
    await assert.rejects(selectState(client, { stage: "morning", persona: "", group: "me" }), /requires a persona/);
    await assert.rejects(selectState(client, { stage: "morning", persona: "ada", group: "" }), /requires a group/);
    await assert.rejects(
      selectState(client, { stage: "morning", persona: "ada", group: "galaxy" }),
      /persona "ada" has no group scope "galaxy"/,
    );
    assert.equal(sandbox.calls.length, 0);
  } finally {
    await sandbox.close();
  }
});

void test("playwrightChromeCandidates finds cached Playwright Chromium revisions newest-first", async () => {
  const dir = await mkdtemp(path.join(os.tmpdir(), "parlay-pw-chrome-"));
  try {
    const older = path.join(dir, "chromium-1100", "chrome-linux", "chrome");
    const newer = path.join(dir, "chromium-1208", "chrome-linux64", "chrome");
    await mkdir(path.dirname(older), { recursive: true });
    await mkdir(path.dirname(newer), { recursive: true });
    await writeFile(older, "#!/bin/sh\n");
    await writeFile(newer, "#!/bin/sh\n");
    await chmod(older, 0o755);
    await chmod(newer, 0o755);

    const candidates = await playwrightChromeCandidates([dir]);
    const newerIdx = candidates.indexOf(newer);
    const olderIdx = candidates.indexOf(older);
    assert.notEqual(newerIdx, -1, "includes chrome-linux64 binary");
    assert.notEqual(olderIdx, -1, "includes chrome-linux binary");
    assert.ok(newerIdx < olderIdx, "prefers newer Chromium revision first");
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

void test("bundledChromeCandidates finds repo-local chrome-headless-shell newest-first", async () => {
  const dir = await mkdtemp(path.join(os.tmpdir(), "parlay-bundled-chrome-"));
  try {
    const older = path.join(
      dir,
      "chrome-headless-shell",
      "linux-158.0.0.1",
      "chrome-headless-shell-linux64",
      "chrome-headless-shell",
    );
    const newer = path.join(
      dir,
      "chrome-headless-shell",
      "linux-159.0.8154.112",
      "chrome-headless-shell-linux64",
      "chrome-headless-shell",
    );
    await mkdir(path.dirname(older), { recursive: true });
    await mkdir(path.dirname(newer), { recursive: true });
    await writeFile(older, "#!/bin/sh\n");
    await writeFile(newer, "#!/bin/sh\n");
    await chmod(older, 0o755);
    await chmod(newer, 0o755);

    const candidates = await bundledChromeCandidates(dir);
    assert.equal(candidates[0], newer);
    assert.equal(candidates[1], older);
  } finally {
    await rm(dir, { recursive: true, force: true });
  }
});

void test("chromeLaunchArgs omits --headless=new for chrome-headless-shell", () => {
  const shellArgs = chromeLaunchArgs("/tmp/chrome-headless-shell", "/tmp/profile");
  assert.ok(!shellArgs.includes("--headless=new"));
  assert.ok(shellArgs.includes("--remote-debugging-port=0"));

  const chromeArgs = chromeLaunchArgs("/usr/bin/google-chrome", "/tmp/profile");
  assert.ok(chromeArgs.includes("--headless=new"));
});
