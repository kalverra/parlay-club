#!/usr/bin/env node
// Headless-Chrome phone audit for the shared phone-first layout contract.
// It boots an ephemeral offline sandbox server and walks the named review
// scenario catalog from /dev/sandbox/info grouped by stage, persona, and group.
// Each scenario opens at the compact, reference, and large phone viewports and
// checks overflow, pick board geometry, clipped primary names, the first market
// card offset, and the two showcase research fixtures' chart, strip, and row
// geometry.
//
// Usage: node scripts/phone-audit.ts [--all-themes] [--stage <id>] [--scenarios <glob>]...

import process from "node:process";
import {
  RULE_NAMES,
  applyAllowances,
  formatAllowance,
  formatFinding,
  judgeLayout,
  loadAllowances,
  type AllowanceResult,
  type Finding,
  type FindingContext,
  type RuleName,
  type UnmeasuredContrast,
} from "./phone-rules.ts";
import {
  DEFAULT_THEMES,
  STAGES,
  THEMES,
  VIEWPORTS,
  type ChromeHandle,
  type Route,
  type SandboxInfo,
  type SandboxScenario,
  act,
  errorMessage,
  findChrome,
  isMainModule,
  launchChrome,
  measure,
  navigate,
  openPage,
  readSandboxInfo,
  selectState,
  setTheme,
  signIn,
  startSandbox,
  validate,
} from "./phone-harness.ts";

const USAGE = `Usage: node scripts/phone-audit.ts [--all-themes] [--stage <id>] [--scenarios <glob>]...`;

export interface AuditOptions {
  allThemes: boolean;
  stage: string | null;
  scenarios: string[];
}

export function parseArgs(argv: string[]): AuditOptions {
  const options: AuditOptions = { allThemes: false, stage: null, scenarios: [] };
  for (let index = 0; index < argv.length; index++) {
    let arg = argv[index];
    if (arg === "--") {
      continue;
    }
    if (arg === "--help" || arg === "-h") {
      console.log(USAGE);
      process.exit(0);
    }
    if (arg === "--all-themes") {
      options.allThemes = true;
      continue;
    }
    let inlineValue: string | null = null;
    const equals = arg.indexOf("=");
    if (equals > 0 && arg.startsWith("--")) {
      inlineValue = arg.slice(equals + 1);
      arg = arg.slice(0, equals);
    }
    if (arg === "--stage" || arg === "--scenarios") {
      const value = inlineValue ?? argv[++index];
      if (!value) {
        throw new Error(`${arg} needs a value`);
      }
      if (arg === "--stage") {
        if (!STAGES.includes(value)) {
          throw new Error(`unknown stage "${value}"; choose ${STAGES.join(", ")}`);
        }
        options.stage = value;
      } else {
        const patterns = value
          .split(",")
          .map((part) => part.trim())
          .filter((part) => part.length > 0);
        if (patterns.length === 0) {
          throw new Error("--scenarios needs a non-empty pattern");
        }
        options.scenarios.push(...patterns);
      }
      continue;
    }
    throw new Error(`unknown argument: ${argv[index]}`);
  }
  return options;
}

export function scenarioMatchesGlob(pattern: string, id: string): boolean {
  let source = "^";
  for (const character of pattern) {
    if (character === "*") {
      source += ".*";
    } else if (character === "?") {
      source += ".";
    } else {
      source += character.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");
    }
  }
  source += "$";
  return new RegExp(source).test(id);
}

export function selectScenarios(
  scenarios: SandboxScenario[],
  options: Pick<AuditOptions, "stage" | "scenarios">,
): SandboxScenario[] {
  let selected = scenarios;
  if (options.stage) {
    selected = selected.filter((scenario) => scenario.stage === options.stage);
    if (selected.length === 0) {
      const stages = [...new Set(scenarios.map((scenario) => scenario.stage))].join(", ");
      throw new Error(`no scenarios declared for stage "${options.stage}"; available stages: ${stages || "none"}`);
    }
  }
  if (options.scenarios.length > 0) {
    const patterns = options.scenarios;
    const matching = selected.filter((scenario) =>
      patterns.some((pattern) => scenarioMatchesGlob(pattern, scenario.id)),
    );
    if (matching.length === 0) {
      const available =
        selected
          .map((scenario) => scenario.id)
          .sort()
          .join(", ") || "none";
      throw new Error(`no scenarios match --scenarios ${patterns.join(", ")}; available: ${available}`);
    }
    selected = matching;
  }
  if (selected.length === 0) {
    throw new Error("the sandbox scenario catalog is empty");
  }
  const seen = new Set<string>();
  for (const scenario of selected) {
    if (seen.has(scenario.id)) {
      throw new Error(`duplicate scenario "${scenario.id}" in the sandbox catalog`);
    }
    seen.add(scenario.id);
  }
  return selected;
}

export interface ScenarioState {
  stage: string;
  persona: string;
  group: string;
  scenarios: SandboxScenario[];
}

// groupScenarios orders states by stage in catalog order, then by persona and
// group in first-appearance order, so a run pays for each stage rebuild once.
export function groupScenarios(scenarios: SandboxScenario[]): ScenarioState[] {
  const stages = new Map<string, Map<string, ScenarioState>>();
  for (const scenario of scenarios) {
    let states = stages.get(scenario.stage);
    if (!states) {
      states = new Map();
      stages.set(scenario.stage, states);
    }
    const key = `${scenario.persona}\u0000${scenario.group}`;
    let state = states.get(key);
    if (!state) {
      state = {
        stage: scenario.stage,
        persona: scenario.persona,
        group: scenario.group,
        scenarios: [],
      };
      states.set(key, state);
    }
    state.scenarios.push(scenario);
  }
  return [...stages.values()].flatMap((states) => [...states.values()]);
}

export function scenarioLabel(scenario: Pick<SandboxScenario, "id" | "stage" | "persona" | "group">): string {
  const persona = scenario.persona || "signed-out";
  const group = scenario.group || "none";
  return `${scenario.id} [stage ${scenario.stage}, persona ${persona}, group ${group}]`;
}

export function resolveScenario(info: SandboxInfo, declaration: SandboxScenario): SandboxScenario {
  const scenario = info.scenarios.find((entry) => entry.id === declaration.id);
  if (!scenario) {
    throw new Error(`scenario "${declaration.id}" is missing from /dev/sandbox/info at stage ${info.stage}`);
  }
  const label = scenarioLabel(scenario);
  if (scenario.stage !== info.stage) {
    throw new Error(`${label}: sandbox info is at stage ${info.stage}, not ${scenario.stage}`);
  }
  if (scenario.path.length === 0 || !scenario.path.startsWith("/")) {
    throw new Error(`${label}: target "${scenario.target}" did not resolve to an absolute path`);
  }
  if (scenario.persona !== declaration.persona || scenario.group !== declaration.group) {
    throw new Error(
      `${label}: declaration state changed from persona "${declaration.persona}" ` + `group "${declaration.group}"`,
    );
  }
  if (scenario.persona !== "" && scenario.groupId <= 0) {
    throw new Error(`${label}: persona "${scenario.persona}" has no resolved group id`);
  }
  return scenario;
}

export function evaluationFailures(failures: string[], judged: AllowanceResult): string[] {
  return [
    ...failures,
    ...judged.invalid.map((allowance) => `allowance has no reason: ${formatAllowance(allowance)}`),
    ...judged.stale.map((allowance) => `stale allowance matched no finding this run: ${formatAllowance(allowance)}`),
    ...judged.remaining.map(formatFinding),
  ];
}

async function main(): Promise<void> {
  const options = parseArgs(process.argv.slice(2));
  const themes = options.allThemes ? THEMES : DEFAULT_THEMES;
  const allowances = await loadAllowances();
  const chromePath = await findChrome();

  const sandbox = await startSandbox();
  let chrome: ChromeHandle | undefined;
  try {
    const client = await signIn(sandbox.base);
    const initialInfo = await readSandboxInfo(client);
    const scenarios = selectScenarios(initialInfo.scenarios, options);
    const states = groupScenarios(scenarios);
    chrome = await launchChrome(chromePath);
    const { cdp } = chrome;

    const failures: string[] = [];
    const findings: Finding[] = [];
    const unmeasuredContrast: UnmeasuredContrast[] = [];
    const ruleCounts: Record<RuleName, number> = { squeezed: 0, clipped: 0, "low-contrast": 0, "extra-primary": 0 };
    let checks = 0;
    for (const state of states) {
      const selected = await selectState(client, {
        stage: state.stage,
        persona: state.persona,
        group: state.group,
      });
      const resolved = state.scenarios.map((declaration) => resolveScenario(selected.info, declaration));
      for (const viewport of VIEWPORTS) {
        await openPage(cdp, {
          base: sandbox.base,
          viewport,
          cookies: selected.cookies,
        });
        for (const scenario of resolved) {
          const route: Route = {
            name: scenarioLabel(scenario),
            path: scenario.path,
            blocks: scenario.blocks,
          };
          try {
            await navigate(cdp, `${sandbox.base}${scenario.path}`);
            for (const action of scenario.actions) {
              await act(cdp, action);
            }
            for (const theme of themes) {
              await setTheme(cdp, theme);
              const measurement = await measure(cdp, { blocks: scenario.blocks });
              validate({ route, viewport, theme, measurement, failures });
              if (measurement.layout) {
                const context: FindingContext = {
                  scenario: scenario.id,
                  stage: scenario.stage,
                  persona: scenario.persona,
                  group: scenario.group,
                  viewport: viewport.id,
                  theme,
                };
                const judged = judgeLayout(measurement.layout, context);
                findings.push(...judged.findings);
                unmeasuredContrast.push(...judged.unmeasuredContrast);
                for (const rule of RULE_NAMES) {
                  ruleCounts[rule] += judged.counts[rule];
                }
              }
              checks++;
            }
          } catch (error) {
            throw new Error(
              `${scenarioLabel(scenario)} at ${viewport.width}×${viewport.height}: ${errorMessage(error)}`,
              { cause: error },
            );
          }
        }
      }
    }

    const selectedScenarioIds = new Set(scenarios.map((scenario) => scenario.id));
    const judged = applyAllowances(findings, allowances, selectedScenarioIds);
    const countsLine = RULE_NAMES.map((rule) => `${rule}=${ruleCounts[rule]}`).join(" ");
    const unmeasuredNote = unmeasuredContrast.length > 0 ? `, unmeasured-contrast=${unmeasuredContrast.length}` : "";
    console.log(`phone-audit: rule counts ${countsLine}${unmeasuredNote}`);
    for (const allowance of judged.used) {
      console.log(`phone-audit: allowance used: ${formatAllowance(allowance)}`);
    }
    for (const allowance of judged.notChecked) {
      console.log(`phone-audit: allowance not checked (scenario not selected): ${formatAllowance(allowance)}`);
    }
    const allFailures = evaluationFailures(failures, judged);

    const stageCount = new Set(scenarios.map((scenario) => scenario.stage)).size;
    if (allFailures.length > 0) {
      console.error(`phone-audit: ${allFailures.length} failure(s) across ${checks} scenario/theme/viewport checks`);
      for (const failure of allFailures) {
        console.error(`  - ${failure}`);
      }
      process.exitCode = 1;
      return;
    }
    console.log(
      `phone-audit: ${checks} checks passed across ${scenarios.length} scenarios in ` +
        `${stageCount} stages, ${VIEWPORTS.length} viewports, and themes ${themes.join(", ")}`,
    );
  } finally {
    if (chrome) {
      await chrome.stop();
    }
    await sandbox.stop();
  }
}

if (isMainModule(import.meta.url)) {
  void main().catch((error: unknown) => {
    console.error(`phone-audit: ${errorMessage(error)}`);
    process.exitCode = 1;
  });
}
