import assert from "node:assert/strict";
import { test } from "node:test";

import type { HtmxEventDetail } from "./htmx.ts";
import { isUserGetRequest, isUserTapOrWrite, userRequestTriggers } from "./request-kind.ts";

function detail(verb: string, triggerType: string): HtmxEventDetail {
  return { requestConfig: { verb, triggeringEvent: { type: triggerType } } };
}

void test("userRequestTriggers lists the person-started events", () => {
  assert.deepEqual([...userRequestTriggers].sort(), [
    "change",
    "click",
    "input",
    "keydown",
    "keyup",
    "search",
    "submit",
  ]);
});

void test("isUserGetRequest accepts allowlisted triggers on get requests", () => {
  for (const trigger of userRequestTriggers) {
    assert.equal(isUserGetRequest(detail("get", trigger)), true, trigger);
    assert.equal(isUserGetRequest(detail("", trigger)), true, `default verb with ${trigger}`);
    assert.equal(isUserGetRequest(detail("GET", trigger.toUpperCase())), true, `uppercase ${trigger}`);
  }
});

void test("isUserGetRequest rejects background triggers and non-get verbs", () => {
  assert.equal(isUserGetRequest(undefined), false);
  assert.equal(isUserGetRequest(null), false);
  assert.equal(isUserGetRequest({}), false);
  assert.equal(isUserGetRequest(detail("get", "load")), false);
  assert.equal(isUserGetRequest(detail("get", "board-updated")), false);
  assert.equal(isUserGetRequest(detail("get", "pointerdown")), false);
  assert.equal(isUserGetRequest(detail("post", "click")), false);
  assert.equal(isUserGetRequest(detail("put", "submit")), false);
  assert.equal(
    isUserGetRequest({
      requestConfig: { verb: "get", triggeringEvent: null },
    }),
    false,
  );
});

void test("isUserTapOrWrite treats writes as taps regardless of trigger", () => {
  assert.equal(isUserTapOrWrite(detail("post", "load")), true);
  assert.equal(isUserTapOrWrite(detail("put", "board-updated")), true);
  assert.equal(isUserTapOrWrite(detail("delete", "")), true);
  assert.equal(isUserTapOrWrite(detail("patch", "load")), true);
});

void test("isUserTapOrWrite requires a user trigger for get and head requests", () => {
  assert.equal(isUserTapOrWrite(detail("get", "click")), true);
  assert.equal(isUserTapOrWrite(detail("", "submit")), true);
  assert.equal(isUserTapOrWrite(detail("get", "load")), false);
  assert.equal(isUserTapOrWrite(detail("head", "click")), false);
  assert.equal(isUserTapOrWrite(undefined), false);
});
