import assert from "node:assert/strict";
import { test } from "node:test";

import { FakeDocument, FakeElement } from "../core/fake-dom.ts";
import { handleSandboxPhoneToggle, sandboxInPhoneFrame, syncSandboxPhoneToggles } from "./sandbox-phone.ts";

void test("sandboxInPhoneFrame follows self/top equality and treats cross-origin reads as framed", () => {
  const top = {};
  assert.equal(sandboxInPhoneFrame({ self: top, top } as unknown as Window), false);
  assert.equal(sandboxInPhoneFrame({ self: {}, top } as unknown as Window), true);
  const blocked: Record<string, unknown> = { self: {} };
  Object.defineProperty(blocked, "top", {
    get() {
      throw new Error("cross-origin");
    },
  });
  assert.equal(sandboxInPhoneFrame(blocked as unknown as Window), true);
});

void test("syncSandboxPhoneToggles rewrites both toggle labels for the frame state", () => {
  const doc = new FakeDocument();
  for (let i = 0; i < 2; i += 1) {
    const toggle = new FakeElement("BUTTON");
    toggle.setAttribute("data-sandbox-phone-toggle", "");
    const label = new FakeElement("SPAN");
    label.setAttribute("data-sandbox-phone-toggle-label", "");
    toggle.appendChild(label);
    doc.body.appendChild(toggle);
  }
  const top = {};
  syncSandboxPhoneToggles(doc as unknown as Document, { self: top, top } as unknown as Window);
  assert.deepEqual(
    doc.querySelectorAll("[data-sandbox-phone-toggle-label]").map((label) => label.textContent),
    ["Phone view", "Phone view"],
  );

  syncSandboxPhoneToggles(doc as unknown as Document, { self: {}, top } as unknown as Window);
  assert.deepEqual(
    doc.querySelectorAll("[data-sandbox-phone-toggle-label]").map((label) => label.textContent),
    ["Web view", "Web view"],
  );
});

void test("handleSandboxPhoneToggle navigates to the phone frame or back to the web layout", () => {
  let prevented = false;
  const event = {
    preventDefault() {
      prevented = true;
    },
  } as unknown as Event;
  const assigned: string[] = [];
  const win = {
    self: {},
    top: {},
    location: {
      pathname: "/slips/4",
      search: "?tab=week",
      assign: (url: string) => assigned.push(url),
    },
    open: () => {},
  };
  win.top = { location: { assign: (url: string) => assigned.push(url) } };

  handleSandboxPhoneToggle(event, win as unknown as Window);
  assert.equal(prevented, true);
  assert.deepEqual(assigned, ["/slips/4?tab=week"]);

  assigned.length = 0;
  win.self = win.top;
  win.location.assign = (url: string) => assigned.push(url);
  handleSandboxPhoneToggle(event, win as unknown as Window);
  assert.deepEqual(assigned, ["/dev/sandbox/phone?to=%2Fslips%2F4%3Ftab%3Dweek"]);
});

void test("handleSandboxPhoneToggle falls back to a top-level tab when the frame cannot reach top", () => {
  const assigned: string[] = [];
  const opened: Array<[string, string | undefined]> = [];
  const win = {
    self: {},
    location: { pathname: "/record", search: "", assign: () => {} },
    open: (path: string, target?: string) => opened.push([path, target]),
  };
  Object.defineProperty(win, "top", {
    get() {
      return {
        get location() {
          throw new Error("cross-origin");
        },
      };
    },
  });
  const event = { preventDefault() {} } as unknown as Event;
  handleSandboxPhoneToggle(event, win as unknown as Window);
  assert.deepEqual(opened, [["/record", "_top"]]);
  assert.deepEqual(assigned, []);
});
