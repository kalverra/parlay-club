import assert from "node:assert/strict";
import { test } from "node:test";

import type { StorageLike } from "./storage.ts";
import {
  clearCookie,
  cookieFlags,
  formatCookie,
  isRecord,
  parseJSON,
  parseJSONWithGuard,
  readCookie,
  readLocalString,
  readSessionFlag,
  readSessionJSON,
  readSessionNumber,
  readSessionString,
  removeLocalString,
  removeSessionString,
  setCookie,
  writeLocalString,
  writeSessionFlag,
  writeSessionJSON,
  writeSessionNumber,
  writeSessionString,
} from "./storage.ts";

function memoryStorage(): StorageLike & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return {
    data,
    getItem(key) {
      return data.has(key) ? (data.get(key) ?? null) : null;
    },
    setItem(key, value) {
      data.set(key, value);
    },
    removeItem(key) {
      data.delete(key);
    },
  };
}

const throwingStorage: StorageLike = {
  getItem() {
    throw new Error("blocked");
  },
  setItem() {
    throw new Error("blocked");
  },
  removeItem() {
    throw new Error("blocked");
  },
};

void test("isRecord accepts plain objects and rejects arrays and primitives", () => {
  assert.equal(isRecord({}), true);
  assert.equal(isRecord([]), false);
  assert.equal(isRecord(null), false);
  assert.equal(isRecord("text"), false);
});

void test("parseJSON distinguishes missing or broken JSON from valid null", () => {
  assert.deepEqual(parseJSON('{"a":1}'), { a: 1 });
  assert.equal(parseJSON("null"), null);
  assert.equal(parseJSON(""), undefined);
  assert.equal(parseJSON("not json"), undefined);
});

void test("parseJSONWithGuard returns the guarded value or fallback", () => {
  const guard = (value: unknown) => (isRecord(value) && typeof value.name === "string" ? { name: value.name } : null);
  assert.deepEqual(parseJSONWithGuard('{"name":"Ada"}', guard), { name: "Ada" });
  assert.deepEqual(parseJSONWithGuard('{"name":2}', guard, { name: "fallback" }), { name: "fallback" });
  assert.equal(parseJSONWithGuard("not json", guard, null), null);
  assert.equal(
    parseJSONWithGuard(
      "{}",
      () => {
        throw new Error("guard failed");
      },
      null,
    ),
    null,
  );
});

void test("session string reads and writes fall back safely", () => {
  const storage = memoryStorage();
  assert.equal(readSessionString("missing", "fallback", storage), "fallback");
  writeSessionString("key", "value", storage);
  assert.equal(readSessionString("key", null, storage), "value");
  removeSessionString("key", storage);
  assert.equal(readSessionString("key", null, storage), null);

  assert.equal(readSessionString("key", "safe", throwingStorage), "safe");
  assert.equal(readSessionString("key", "safe", null), "safe");
  assert.doesNotThrow(() => writeSessionString("key", "value", throwingStorage));
  assert.doesNotThrow(() => writeSessionString("key", "value", null));
  assert.doesNotThrow(() => removeSessionString("key", throwingStorage));
  assert.doesNotThrow(() => removeSessionString("key", null));
});

void test("session flags use the one-or-zero convention", () => {
  const storage = memoryStorage();
  assert.equal(readSessionFlag("missing", false, storage), false);
  assert.equal(readSessionFlag("missing", true, storage), true);

  writeSessionFlag("on", true, storage);
  assert.equal(storage.data.get("on"), "1");
  assert.equal(readSessionFlag("on", false, storage), true);

  writeSessionFlag("off", false, storage);
  assert.equal(storage.data.get("off"), "0");
  assert.equal(readSessionFlag("off", true, storage), false);

  storage.setItem("legacy", "true");
  assert.equal(readSessionFlag("legacy", true, storage), false);
});

void test("session numbers parse finite values and keep the fallback otherwise", () => {
  const storage = memoryStorage();
  assert.equal(readSessionNumber("missing", 7, storage), 7);
  writeSessionNumber("stake", 12.5, storage);
  assert.equal(storage.data.get("stake"), "12.5");
  assert.equal(readSessionNumber("stake", null, storage), 12.5);

  storage.setItem("broken", "not a number");
  assert.equal(readSessionNumber("broken", 3, storage), 3);
  storage.setItem("empty", "");
  assert.equal(readSessionNumber("empty", 3, storage), 3);

  writeSessionNumber("nan", Number.NaN, storage);
  assert.equal(storage.data.has("nan"), false);
});

void test("session JSON blobs use a guard and safe writes", () => {
  const storage = memoryStorage();
  const guard = (value: unknown) =>
    isRecord(value) && typeof value.book === "string"
      ? { book: value.book, boostPct: typeof value.boostPct === "string" ? value.boostPct : "" }
      : null;

  writeSessionJSON("prefill", { book: "dk", boostPct: "25" }, storage);
  assert.deepEqual(readSessionJSON("prefill", guard, null, storage), { book: "dk", boostPct: "25" });

  storage.setItem("broken", "{");
  assert.deepEqual(readSessionJSON("broken", guard, { book: "fallback", boostPct: "" }, storage), {
    book: "fallback",
    boostPct: "",
  });
  storage.setItem("wrong", '{"book": 2}');
  assert.equal(readSessionJSON("wrong", guard, null, storage), null);

  const circular: Record<string, unknown> = {};
  circular.self = circular;
  assert.doesNotThrow(() => writeSessionJSON("circular", circular, storage));
  assert.equal(storage.data.has("circular"), false);
  writeSessionJSON("undefined", undefined, storage);
  assert.equal(storage.data.has("undefined"), false);
});

void test("local storage helpers share the same safe behavior", () => {
  const storage = memoryStorage();
  writeLocalString("dismissed", "123", storage);
  assert.equal(readLocalString("dismissed", null, storage), "123");
  removeLocalString("dismissed", storage);
  assert.equal(readLocalString("dismissed", "none", storage), "none");
  assert.equal(readLocalString("dismissed", "none", throwingStorage), "none");
});

void test("cookie formatting and writes match the browser contract", () => {
  assert.equal(cookieFlags(31536000, false), "; Path=/; Max-Age=31536000; SameSite=Lax");
  assert.equal(cookieFlags(0, true), "; Path=/; Max-Age=0; SameSite=Lax; Secure");
  assert.equal(
    formatCookie("pc_theme", "paper turf&", 31536000, false),
    "pc_theme=paper%20turf%26; Path=/; Max-Age=31536000; SameSite=Lax",
  );

  const doc = { cookie: "" } as Pick<Document, "cookie">;
  setCookie("pc_theme", "almanac", 31536000, { document: doc, secure: false });
  assert.equal(doc.cookie, "pc_theme=almanac; Path=/; Max-Age=31536000; SameSite=Lax");

  setCookie("pc_theme", "almanac", 31536000, { document: doc, secure: true });
  assert.equal(doc.cookie, "pc_theme=almanac; Path=/; Max-Age=31536000; SameSite=Lax; Secure");

  clearCookie("pc_theme", { document: doc, secure: false });
  assert.equal(doc.cookie, "pc_theme=; Path=/; Max-Age=0; SameSite=Lax");

  assert.doesNotThrow(() => setCookie("pc_theme", "almanac", 1, { document: null }));
});

void test("readCookie parses, decodes, and ignores malformed cookies", () => {
  const header = "other=1; pc_theme=paper%20turf; flag=on";
  assert.equal(readCookie("pc_theme", header), "paper turf");
  assert.equal(readCookie("flag", header), "on");
  assert.equal(readCookie("missing", header), null);
  assert.equal(readCookie("pc_theme", ""), null);
  assert.equal(readCookie("pc_theme", "pc_theme=%E0%A4%A"), null);
});
