// Unit tests for the phone harness: cookie jar, clip math, JSON guards, and
// DevTools message dispatch.

import assert from "node:assert/strict";
import { createServer, type IncomingMessage, type ServerResponse } from "node:http";
import { test } from "node:test";
import {
  CDP,
  CookieClient,
  clipRect,
  parseAction,
  parsePageMeasurement,
  parseSandboxInfo,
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

void test("parseSandboxInfo accepts the info route shape and names missing fields", () => {
  const info = parseSandboxInfo(validSandboxInfo());
  assert.equal(info.mode, "sandbox");
  assert.equal(info.stage, "morning");
  assert.deepEqual(info.personas, [{ id: "ada", email: "ada@sandbox.test", name: "Ada" }]);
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
            blocks: ["layout"],
            actions: [],
            provenance: "derived",
            note: "",
          },
        ],
      }),
    /sandbox info\.scenarios\[0\]\.blocks\[0\] must be one of pickBoard, signals, research/,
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
});

void test("parseAction returns a discriminated action or throws", () => {
  assert.deepEqual(parseAction("wait:250"), { kind: "wait", target: "250" });
  assert.deepEqual(parseAction("click:#filters"), { kind: "click", target: "#filters" });
  assert.deepEqual(parseAction("scroll:bottom"), { kind: "scroll", target: "bottom" });
  assert.throws(() => parseAction("scroll"), /expected kind:target/);
  assert.throws(() => parseAction("hover:#filters"), /unknown action kind: hover/);
});
