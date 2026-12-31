// Unit tests for the phone audit CLI and catalog walk: flag parsing, glob
// filtering, stage grouping, state labels, and resolved scenario guards.

import assert from "node:assert/strict";
import { test } from "node:test";
import {
  evaluationFailures,
  groupScenarios,
  parseArgs,
  resolveScenario,
  scenarioLabel,
  scenarioMatchesGlob,
  selectScenarios,
  type ScenarioState,
} from "./phone-audit.ts";
import type { SandboxInfo, SandboxScenario } from "./phone-harness.ts";
import { applyAllowances, type Allowance, type Finding } from "./phone-rules.ts";

function scenario(
  id: string,
  stage: string,
  persona: string,
  group: string,
  overrides: Partial<SandboxScenario> = {},
): SandboxScenario {
  return {
    id,
    stage,
    persona,
    group,
    groupId: persona ? 7 : 0,
    groupName: persona ? (group === "me" ? "Me" : "Sunday Sandbox") : "",
    target: id,
    path: `/scenarios/${id}`,
    blocks: [],
    actions: [],
    provenance: "derived",
    note: "",
    ...overrides,
  };
}

function infoWith(scenarios: SandboxScenario[], overrides: Partial<SandboxInfo> = {}): SandboxInfo {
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
    fixtures: {},
    scenarios,
    active: { persona: "ada", groupId: 7, groupName: "Sunday Sandbox" },
    ...overrides,
  };
}

void test("parseArgs reads --all-themes, --stage, and --scenarios and rejects unknown flags", () => {
  assert.deepEqual(parseArgs([]), { allThemes: false, stage: null, scenarios: [] });
  assert.deepEqual(parseArgs(["--all-themes"]), {
    allThemes: true,
    stage: null,
    scenarios: [],
  });
  assert.deepEqual(parseArgs(["--stage=all-clear", "--scenarios", "slip-*", "--scenarios=week-?,login-*"]), {
    allThemes: false,
    stage: "all-clear",
    scenarios: ["slip-*", "week-?", "login-*"],
  });
  assert.throws(() => parseArgs(["--stage", "tonight"]), /unknown stage "tonight"/);
  assert.throws(() => parseArgs(["--stage"]), /--stage needs a value/);
  assert.throws(() => parseArgs(["--scenarios"]), /--scenarios needs a value/);
  assert.throws(() => parseArgs(["--scenarios", " , "]), /--scenarios needs a non-empty pattern/);
  assert.throws(() => parseArgs(["--bogus"]), /unknown argument: --bogus/);
});

void test("scenarioMatchesGlob matches exact ids and wildcard patterns", () => {
  assert.equal(scenarioMatchesGlob("week-shared", "week-shared"), true);
  assert.equal(scenarioMatchesGlob("week-*", "week-solo"), true);
  assert.equal(scenarioMatchesGlob("week-*", "slip-open"), false);
  assert.equal(scenarioMatchesGlob("?-day", "x-day"), true);
  assert.equal(scenarioMatchesGlob("research.one", "researchXone"), false);
  assert.equal(scenarioMatchesGlob("research.one", "research.one"), true);
});

void test("selectScenarios filters by stage and glob and fails loudly on no match", () => {
  const catalog = [
    scenario("week-shared", "morning", "ada", "sunday-sandbox"),
    scenario("week-solo", "morning", "ada", "me"),
    scenario("live", "early-loss", "ada", "sunday-sandbox"),
  ];
  assert.deepEqual(
    selectScenarios(catalog, { stage: null, scenarios: [] }).map((entry) => entry.id),
    ["week-shared", "week-solo", "live"],
  );
  assert.deepEqual(
    selectScenarios(catalog, { stage: "morning", scenarios: ["week-*"] }).map((entry) => entry.id),
    ["week-shared", "week-solo"],
  );
  assert.deepEqual(
    selectScenarios(catalog, { stage: "morning", scenarios: ["*-solo"] }).map((entry) => entry.id),
    ["week-solo"],
  );

  assert.throws(
    () => selectScenarios(catalog, { stage: "all-clear", scenarios: [] }),
    /no scenarios declared for stage "all-clear"; available stages: morning, early-loss/,
  );
  assert.throws(
    () => selectScenarios(catalog, { stage: null, scenarios: ["slip-*"] }),
    /no scenarios match --scenarios slip-\*; available: live, week-shared, week-solo/,
  );
  assert.throws(() => selectScenarios([], { stage: null, scenarios: [] }), /catalog is empty/);
  assert.throws(
    () =>
      selectScenarios(
        [scenario("week-shared", "morning", "ada", "sunday-sandbox"), scenario("week-shared", "morning", "ada", "me")],
        { stage: null, scenarios: [] },
      ),
    /duplicate scenario "week-shared"/,
  );
});

void test("groupScenarios walks stages in catalog order and groups persona and group", () => {
  const grouped = groupScenarios([
    scenario("week-shared", "morning", "ada", "sunday-sandbox"),
    scenario("week-solo", "morning", "ada", "me"),
    scenario("live", "early-loss", "ada", "sunday-sandbox"),
    scenario("pick-slate", "morning", "ada", "sunday-sandbox"),
    scenario("week-outsider", "morning", "dex", "me"),
    scenario("share", "morning", "", ""),
  ]);
  const summary: Array<Pick<ScenarioState, "stage" | "persona" | "group">> = grouped.map(
    ({ stage, persona, group }) => ({ stage, persona, group }),
  );
  assert.deepEqual(summary, [
    { stage: "morning", persona: "ada", group: "sunday-sandbox" },
    { stage: "morning", persona: "ada", group: "me" },
    { stage: "morning", persona: "dex", group: "me" },
    { stage: "morning", persona: "", group: "" },
    { stage: "early-loss", persona: "ada", group: "sunday-sandbox" },
  ]);
  assert.deepEqual(
    grouped.map((state) => state.scenarios.map((entry) => entry.id)),
    [["week-shared", "pick-slate"], ["week-solo"], ["week-outsider"], ["share"], ["live"]],
  );
});

void test("scenarioLabel names the scenario, stage, persona, and group", () => {
  assert.equal(
    scenarioLabel(scenario("week-shared", "morning", "ada", "sunday-sandbox")),
    "week-shared [stage morning, persona ada, group sunday-sandbox]",
  );
  assert.equal(
    scenarioLabel(scenario("share-signed-out", "morning", "", "")),
    "share-signed-out [stage morning, persona signed-out, group none]",
  );
});

void test("evaluationFailures reports rule findings, stale allowances, and reasonless allowances", () => {
  const allowance: Allowance = {
    scenario: "week-shared",
    rule: "low-contrast",
    selector: "#content > a",
    reason: "Known open contrast debt.",
  };
  const finding: Finding = {
    rule: "low-contrast",
    selector: "#content > a",
    text: "Open slip",
    scenario: "week-shared",
    stage: "morning",
    persona: "ada",
    group: "sunday-sandbox",
    viewport: "compact",
    theme: "paper-turf",
    numbers: {
      fontSize: 12,
      fontWeight: 600,
      contrastRatio: 3.19,
      requiredRatio: 4.5,
      count: 1,
    },
    color: "rgb(255, 255, 255)",
    background: "rgb(217, 119, 6)",
  };

  const allowed = applyAllowances([finding], [allowance]);
  assert.deepEqual(evaluationFailures([], allowed), []);

  const stale = applyAllowances([], [allowance]);
  assert.deepEqual(evaluationFailures([], stale), [
    "stale allowance matched no finding this run: week-shared low-contrast #content > a: Known open contrast debt.",
  ]);

  const reasonless = applyAllowances([finding], [{ ...allowance, reason: "  " }]);
  assert.deepEqual(evaluationFailures([], reasonless), [
    "allowance has no reason: week-shared low-contrast #content > a:   ",
    "week-shared [stage morning, persona ada, group sunday-sandbox, viewport compact, theme paper-turf]: " +
      'low-contrast #content > a "Open slip" (contrast 3.19:1 < 4.5:1, fontSize 12px, fontWeight 600, count 1, ' +
      "rgb(255, 255, 255) on rgb(217, 119, 6))",
  ]);

  const unallowed = applyAllowances([finding], []);
  assert.equal(evaluationFailures([], unallowed).length, 1);
  assert.match(evaluationFailures(["existing failure"], allowed)[0], /^existing failure$/);
});

void test("resolveScenario rejects a missing or unresolved catalog entry", () => {
  const declaration = scenario("week-shared", "morning", "ada", "sunday-sandbox", {
    path: "/stale",
  });
  const resolved = scenario("week-shared", "morning", "ada", "sunday-sandbox", {
    path: "/groups/7/week",
    groupId: 7,
  });
  assert.equal(resolveScenario(infoWith([resolved]), declaration).path, "/groups/7/week");

  assert.throws(
    () => resolveScenario(infoWith([]), declaration),
    /scenario "week-shared" is missing from \/dev\/sandbox\/info at stage morning/,
  );
  assert.throws(
    () => resolveScenario(infoWith([resolved], { stage: "early-loss" }), declaration),
    /week-shared \[stage morning, persona ada, group sunday-sandbox\]: sandbox info is at stage early-loss/,
  );
  assert.throws(
    () => resolveScenario(infoWith([{ ...resolved, path: "" }]), declaration),
    /target "week-shared" did not resolve to an absolute path/,
  );
  assert.throws(
    () => resolveScenario(infoWith([{ ...resolved, path: "groups/7/week" }]), declaration),
    /did not resolve to an absolute path/,
  );
  assert.throws(
    () => resolveScenario(infoWith([{ ...resolved, group: "me" }]), declaration),
    /declaration state changed from persona "ada" group "sunday-sandbox"/,
  );
  assert.throws(
    () => resolveScenario(infoWith([{ ...resolved, groupId: 0 }]), declaration),
    /persona "ada" has no resolved group id/,
  );
});
