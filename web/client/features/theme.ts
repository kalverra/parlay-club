// Theme selection and pc_theme cookie persistence.

import type { ClientContext } from "../core/context.ts";
import { clearCookie, setCookie } from "../core/storage.ts";

export interface ThemeEntry {
  id: string;
  label: string;
  shortLabel: string;
  colorScheme: string;
  themeColor: string;
}

export const themeCatalog = [
  { id: "paper-turf", label: "Paper & Turf", shortLabel: "Paper", colorScheme: "dark", themeColor: "#0f1e16" },
  { id: "redzone", label: "RedZone", shortLabel: "RedZone", colorScheme: "dark", themeColor: "#090a0c" },
  { id: "almanac", label: "90s Almanac", shortLabel: "Almanac", colorScheme: "light", themeColor: "#fff8e7" },
];

// Holiday themes are shown only while their window is open. The profile page
// puts the active holiday's key and theme ID on the theme picker.
export const holidayThemeCatalog = [
  {
    id: "thanksgiving",
    label: "Thanksgiving",
    shortLabel: "Thanksgiving",
    colorScheme: "dark",
    themeColor: "#2a150c",
  },
  { id: "christmas", label: "Christmas", shortLabel: "Christmas", colorScheme: "dark", themeColor: "#7f1d1d" },
];

export const themeCookie = "pc_theme";
export const themeCookieMaxAgeSeconds = 31536000;
export const holidayOffCookie = "pc_holiday_off";
export const holidayOffMaxAgeSeconds = 30 * 24 * 60 * 60;

export function applyTheme(theme: ThemeEntry, doc: Document = document): void {
  doc.documentElement.dataset.theme = theme.id;

  const schemeMeta = doc.querySelector('meta[name="color-scheme"]');
  if (schemeMeta) {
    schemeMeta.setAttribute("content", theme.colorScheme);
  }
  const colorMeta = doc.querySelector('meta[name="theme-color"]');
  if (colorMeta) {
    colorMeta.setAttribute("content", theme.themeColor);
  }
}

export function selectTheme(input: Element, doc: Document = document): void {
  const picker = input.closest("[data-theme-picker]");
  const themeID = input.getAttribute("data-theme-option") || "";
  const holidayKey = input.getAttribute("data-holiday-option") || "";
  const activeHolidayKey = picker ? picker.getAttribute("data-holiday-key") || "" : "";

  if (holidayKey) {
    const holiday = holidayThemeCatalog.find((theme) => theme.id === themeID);
    if (!holiday) {
      return;
    }
    applyTheme(holiday, doc);
    clearCookie(holidayOffCookie, { document: doc });
    return;
  }

  const permanent = themeCatalog.find((theme) => theme.id === themeID);
  if (!permanent) {
    return;
  }
  applyTheme(permanent, doc);
  setCookie(themeCookie, permanent.id, themeCookieMaxAgeSeconds, { document: doc });
  if (activeHolidayKey) {
    setCookie(holidayOffCookie, activeHolidayKey, holidayOffMaxAgeSeconds, { document: doc });
  }
}

export function initTheme(_ctx: ClientContext, doc: Document = document): void {
  doc.addEventListener("change", (event) => {
    const target = event.target instanceof Element ? event.target : null;
    const themeOption = target ? target.closest("[data-theme-option]") : null;
    if (themeOption) {
      selectTheme(themeOption, doc);
    }
  });
}
