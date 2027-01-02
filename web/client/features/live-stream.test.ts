import assert from "node:assert/strict";
import { test } from "node:test";

import {
  kickoffWakeDelay,
  liveStatusText,
  parseLiveFrame,
  shouldArmLiveIdleTimer,
  shouldRefreshOnResume,
} from "./live-stream.ts";

void test("parseLiveFrame accepts typed SSE frames and falls back for malformed live-state", () => {
  assert.deepEqual(parseLiveFrame("live-state", '{"live":true,"deadlineSec":120}'), {
    type: "live-state",
    live: true,
    deadlineSec: 120,
  });
  assert.deepEqual(parseLiveFrame("live-state", '{"live":false}'), {
    type: "live-state",
    live: false,
    deadlineSec: null,
  });
  assert.deepEqual(parseLiveFrame("live-state", "{not json"), {
    type: "live-state",
    live: false,
    deadlineSec: null,
  });
  assert.deepEqual(parseLiveFrame("live-state", '{"live":"true","deadlineSec":"soon"}'), {
    type: "live-state",
    live: false,
    deadlineSec: null,
  });
  assert.deepEqual(parseLiveFrame("live-state", ""), {
    type: "live-state",
    live: false,
    deadlineSec: null,
  });
  assert.deepEqual(parseLiveFrame("slip-updated", "{}"), { type: "slip-updated" });
  assert.deepEqual(parseLiveFrame("board-updated", "{}"), { type: "board-updated" });
  assert.deepEqual(parseLiveFrame("bye", "{}"), { type: "bye" });
  assert.deepEqual(parseLiveFrame("ping", ": ping"), { type: "ping" });
  assert.equal(parseLiveFrame("unknown", "{}"), null);
});

void test("liveStatusText keeps the reconnect and default labels", () => {
  assert.equal(liveStatusText("live", "LIVE"), "LIVE");
  assert.equal(liveStatusText("live", "UPCOMING"), "UPCOMING");
  assert.equal(liveStatusText("live", null), "LIVE");
  assert.equal(liveStatusText("connecting", "LIVE"), "LIVE");
  assert.equal(liveStatusText("reconnecting", "LIVE"), "Reconnecting…");
  assert.equal(liveStatusText("paused", "LIVE"), "LIVE");
});

void test("shouldArmLiveIdleTimer skips hidden, paused, non-live, and streamless pages", () => {
  assert.equal(shouldArmLiveIdleTimer("/slips/1/events", false, false, false), true);
  assert.equal(shouldArmLiveIdleTimer("", false, false, false), false);
  assert.equal(shouldArmLiveIdleTimer("/slips/1/events", true, false, false), false);
  assert.equal(shouldArmLiveIdleTimer("/slips/1/events", false, true, false), false);
  assert.equal(shouldArmLiveIdleTimer("/slips/1/events", false, false, true), false);
});

void test("kickoffWakeDelay arms only inside the wake window", () => {
  const kickoff = Date.parse("2026-01-01T00:00:00Z");
  assert.equal(kickoffWakeDelay("2026-01-01T00:00:00Z", kickoff - 60_000), 62_000);
  assert.equal(kickoffWakeDelay("2026-01-01T00:00:00Z", kickoff - 6 * 60 * 60 * 1000 + 2000), 21_600_000);
  assert.equal(kickoffWakeDelay("2026-01-01T00:00:00Z", kickoff - 6 * 60 * 60 * 1000), null);
  assert.equal(kickoffWakeDelay("2026-01-01T00:00:00Z", kickoff + 3000), null);
  assert.equal(kickoffWakeDelay("not a date", kickoff), null);
  assert.equal(kickoffWakeDelay("", kickoff), null);
  assert.equal(kickoffWakeDelay(null, kickoff), null);
});

void test("shouldRefreshOnResume avoids refetch storm when stream is already open and active", () => {
  assert.equal(shouldRefreshOnResume(true, false), false);
  assert.equal(shouldRefreshOnResume(false, false), true);
  assert.equal(shouldRefreshOnResume(true, true), true);
  assert.equal(shouldRefreshOnResume(false, true), true);
});
