import assert from "node:assert/strict";
import { test } from "node:test";

import type { ClientContext } from "../core/context.ts";
import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { withGlobals } from "../core/test-globals.ts";
import { applyTheme, holidayThemeCatalog, initTheme, selectTheme, themeCatalog, themeCookie } from "./theme.ts";

function cookieDocument() {
  const doc = new FakeDocument();
  let cookie = "";
  const writes: string[] = [];
  Object.defineProperty(doc, "cookie", {
    get: () => cookie,
    set: (value: string) => {
      cookie = value;
      writes.push(value);
    },
    configurable: true,
  });
  return { doc, writes };
}

void test("theme catalogs hold the permanent and holiday themes in order", () => {
  assert.deepEqual(
    themeCatalog.map((theme) => [theme.id, theme.label, theme.shortLabel, theme.colorScheme, theme.themeColor]),
    [
      ["paper-turf", "Paper & Turf", "Paper", "dark", "#0f1e16"],
      ["redzone", "RedZone", "RedZone", "dark", "#090a0c"],
      ["almanac", "90s Almanac", "Almanac", "light", "#fff8e7"],
    ],
  );
  assert.deepEqual(
    holidayThemeCatalog.map((theme) => [theme.id, theme.label, theme.shortLabel, theme.colorScheme, theme.themeColor]),
    [
      ["thanksgiving", "Thanksgiving", "Thanksgiving", "dark", "#2a150c"],
      ["christmas", "Christmas", "Christmas", "dark", "#7f1d1d"],
    ],
  );
});

void test("applyTheme updates the root dataset and both meta tags", () => {
  const doc = new FakeDocument();
  const schemeMeta = new FakeElement("META");
  schemeMeta.setAttribute("name", "color-scheme");
  const colorMeta = new FakeElement("META");
  colorMeta.setAttribute("name", "theme-color");
  doc.elements.push(schemeMeta, colorMeta);

  applyTheme(themeCatalog[1], doc as unknown as Document);
  assert.equal(doc.documentElement.dataset.theme, "redzone");
  assert.equal(schemeMeta.getAttribute("content"), "dark");
  assert.equal(colorMeta.getAttribute("content"), "#090a0c");
});

void test("selectTheme persists permanent themes and records the holiday opt-out", () => {
  const { doc, writes } = cookieDocument();
  const picker = new FakeElement("DIV");
  picker.setAttribute("data-theme-picker", "");
  picker.setAttribute("data-holiday-key", "christmas");
  const input = new FakeElement("INPUT");
  input.setAttribute("data-theme-option", "redzone");
  picker.appendChild(input);

  selectTheme(input as unknown as Element, doc as unknown as Document);
  assert.equal(doc.documentElement.dataset.theme, "redzone");
  assert.equal(writes.length, 2);
  assert.match(writes[0], new RegExp(`^${themeCookie}=redzone;`));
  assert.match(writes[1], /^pc_holiday_off=christmas;/);
});

void test("selectTheme applies holidays and clears the opt-out without changing pc_theme", () => {
  const { doc, writes } = cookieDocument();
  const picker = new FakeElement("DIV");
  picker.setAttribute("data-theme-picker", "");
  const input = new FakeElement("INPUT");
  input.setAttribute("data-theme-option", "christmas");
  input.setAttribute("data-holiday-option", "christmas");
  picker.appendChild(input);

  selectTheme(input as unknown as Element, doc as unknown as Document);
  assert.equal(doc.documentElement.dataset.theme, "christmas");
  assert.equal(writes.length, 1);
  assert.match(writes[0], /^pc_holiday_off=;.*Max-Age=0/);
  assert.doesNotMatch(writes[0], new RegExp(`^${themeCookie}=`));

  const unknown = new FakeElement("INPUT");
  unknown.setAttribute("data-theme-option", "missing");
  selectTheme(unknown as unknown as Element, doc as unknown as Document);
  assert.equal(writes.length, 1);
});

void test("initTheme selects a theme when a theme option changes", () => {
  const { doc } = cookieDocument();
  const input = new FakeElement("INPUT");
  input.setAttribute("data-theme-option", "almanac");
  doc.elements.push(input);
  const ctx: ClientContext = { bus: { on: () => () => {} } };
  withGlobals({ Element: FakeElement }, () => {
    initTheme(ctx, doc as unknown as Document);
    doc.dispatch("change", { target: input } as unknown as Event);
  });
  assert.equal(doc.documentElement.dataset.theme, "almanac");
});
