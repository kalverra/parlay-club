import assert from "node:assert/strict";
import { readFile } from "node:fs/promises";
import path from "node:path";
import { test } from "node:test";
import { DEFAULT_THEMES, THEMES } from "./phone-harness.ts";
import { loadAllowances } from "./phone-rules.ts";

void test("phone-allow.json holds no low-contrast entries", async () => {
  const allowances = await loadAllowances();
  const contrastEntries = allowances.filter((entry) => entry.rule === "low-contrast");
  assert.deepEqual(contrastEntries, []);
});

void test("audit default themes match every [data-theme] block in themes.css", async () => {
  const themesPath = path.resolve(import.meta.dirname, "../web/tailwind/themes.css");
  const css = await readFile(themesPath, "utf8");
  const cssThemes = [...css.matchAll(/\[data-theme="([^"]+)"\]/g)].map((match) => match[1]);
  assert.ok(cssThemes.length > 0, "expected at least one [data-theme] block in themes.css");
  assert.deepEqual([...DEFAULT_THEMES].sort(), [...cssThemes].sort());
  assert.deepEqual([...THEMES].sort(), [...cssThemes].sort());
});
