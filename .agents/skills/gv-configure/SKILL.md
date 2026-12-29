---
name: gv-configure
description: Configure good-vibes for a repository. Use for good-vibes setup, editing the project config, choosing verify and final-gate checks, or adding repo lenses.
---

<!-- good-vibes v0.1.2-0.20261229144949-3ee5c40247d2 -->
# Configure good-vibes

Write only the project configuration this repository needs. Every check points at a command the repository already owns,
so the same command can serve a person, a hook, and CI. The full key reference is `docs/reference/config.md` in the
good-vibes repository.

```mermaid
flowchart TD
  READ[Read task runner, hooks, and CI] --> MAP[Map each suite to an entry point]
  MAP --> SAFE{Worktree-safe shared command?}
  SAFE -->|no| ASK[Ask the person or report the gap]
  SAFE -->|yes| SPLIT{Need independent gate control?}
  SPLIT -->|no| COARSE[Keep the coarse command]
  SPLIT -->|yes| FINE[Use a finer stable command]
  COARSE --> WRITE[Write minimal overrides to the chosen file]
  FINE --> WRITE
  ASK --> WRITE
  WRITE --> DOCS[Find hand-written reference docs and offer generators]
  DOCS --> LENS[Ask whether the repo wants lenses]
  LENS --> VALIDATE[Validate in a clean worktree]
  VALIDATE -->|failure| FIX[Fix config and rerun]
  VALIDATE -->|pass| REPORT[Report coverage, gaps, and checks]
```

## Steps

1. Choose where the config goes. Read `good-vibes.toml` and edit it when it exists. When it does not, write
   `good-vibes.local.toml` instead and do not create `good-vibes.toml`: checks in the private local file gate the repo
   without adopting it. Run `good-vibes config show --origin` to see which layer supplied each value. Preserve unrelated
   settings and comments in the file you edit. Do not copy user, environment, or profile values into it, and do not
   flatten those layers.

2. Inventory every verification entry point before choosing commands. Read the task-runner configuration (such as a
   Makefile, justfile, package scripts, tox, or task), the hook configuration (such as `.git/hooks`, lefthook, husky, or
   pre-commit), and the CI workflows. For each existing suite, record the command the project already runs and these
   facts:

   - whether it is a fast suite or a thorough one;
   - whether it is a deterministic fixer or a read-only check;
   - whether it verifies the whole worktree or selects files from the index or a changed-file list;
   - whether it is a shared command or a job list copied between hooks and CI;
   - whether it runs its own jobs in parallel, caches results, or stops at the first failure.

   Do not assume a language, and do not copy a starter or reference example until you have checked it against the
   repository. Every active `run` must be a command this project can execute, never a placeholder such as `./path/to`.

3. Map every discovered suite to a selected check, or report it as uncovered. The presence of one configured check is
   not proof of coverage. When a hook or CI job selects staged files, its invocation is not worktree-safe: do not reuse
   it in a gate and never transcribe its job list to make the map look complete. Instead reuse the stable command the
   jobs already call. When no worktree-safe command exists, ask the person to add one to the committed task runner, or
   name the uncovered suite in the report. A shared command lives in the repository's own task runner. A private
   `good-vibes.local.toml` may point at an existing command for a personal run, but it is not the home for the shared
   implementation.

4. Keep the command boundary clear. The repository owns the inside of a command; good-vibes owns orchestration between
   checks.

   | Concern | Repository | good-vibes |
   |---|---|---|
   | Command implementation, tools, and CI parity | Owns | Runs the result |
   | Parallelism, caching, and keep-going inside one command | Owns | Cannot inspect it |
   | Fast and full command forms | Provides | Places them in the task and final gates |
   | Worktree safety, with no staged-index assumption | Guarantees | Validates the configured invocation |
   | `paths`, `fix`, `quick`, and `fresh` metadata | Declares accurately | Applies the gate rules |
   | Parallelism between checks, pass reuse, and freshness | Configures | Executes and reports |

   Prefer a coarse command, because it keeps the configuration stable when the jobs inside it change. A command is
   opaque to the gate: it schedules and reports the whole command but cannot see or reorder its internal jobs. Expose a
   finer stable command only when the gate must skip it independently, run it beside another check, or reuse its pass
   separately. Do not prescribe command names or a specific task runner.

5. Find the hand-written reference docs. Run `good-vibes docs lint --all` and read every `hand-reference` finding: the
   doc has no generated region despite a generate-first type. For each one, find the fact's native source and offer to
   wire it. Add a `[docs.generated.<name>]` table whose `run` argv prints Markdown to stdout, and wrap the fact in the
   doc between `<!-- good-vibes:generated <name> -->` markers. When the doc has no source of truth, add a `handwritten`
   reason to its front matter instead. Check the repo's own stack first:

   | Fact | Native source |
   |---|---|
   | CLI commands and flags | The parser's help or doc output: cobra `doc`, click via `mkdocs-click` or `sphinx-click`, `clap-markdown`, commander or yargs help |
   | Config and data shapes | A JSON Schema from the type: pydantic `model_json_schema`, `schemars`, `zod-to-json-schema`; then `jsonschema2md` |
   | HTTP and RPC APIs | The OpenAPI, GraphQL, or protobuf spec: `redocly` or `widdershins`, `graphql-markdown`, `protoc-gen-doc` |
   | Database schema | The live or migrated schema: `tbls` |
   | Infrastructure | `terraform-docs` |
   | Library API | The language's doc tool: `go doc` or `gomarkdoc`, `pdoc`, TypeDoc with its Markdown plugin, rustdoc |

   Do not invent a generator, and do not copy a fact by hand when the repo already prints it. A doc that genuinely has
   no source of truth keeps its prose and records why.

6. Ask the person whether this repo has a concern every change must answer, such as a threat model, a compatibility
   story, or a migration and rollback plan. Lenses are opt-in and none ship built in. Ask once, and do not invent one on
   their behalf: a lens makes `check` fail every proposal or design in its stage until the section holds prose, and a
   review-stage lens rides in every reviewer prompt. When they name concerns, add a `[lenses.<name>]` table for each,
   with a unique `title`, a `guidance` path, and `stages` (omit it for all three). Use a lowercase slug for the name,
   and keep the title off every built-in heading such as `Context`, `Decision`, `Risks`, or `Reviews`. A lens applies
   only to changes that have not passed its stage yet, so say so when the repo has work in flight. Write each guidance
   file short and concrete, because it is the comment the author fills and the rule the reviewer applies. It must be
   non-empty, must not contain `-->`, and its front matter is dropped. Put it outside the docs tree, such as
   `lenses/<name>.md`; a file under `docs/` must also pass `docs lint`, so give it a configured doc type and front
   matter.

7. Place each command in the gate that fits it. Keep the per-turn `[implement.verify]` gate fast and deterministic:
   commands that finish quickly, need no network, and give stable results. Put broad suites, race detectors, expensive
   builds, and other slow or thorough commands in `[implement.final.verify]`. Do not turn on an empty gate.

8. Do not repeat a check for no reason. Redundant repetition wastes the turn and hides which run proved what. An
   intentional final rerun is different: final verify runs after the last phase handoff, while the per-turn gate ran
   before that handoff existed. A cheap command may therefore appear in both gates when the later run covers a different
   tree or scope, such as a final format check after the handoff. Name that reason in the report. Final verify does not
   cover close-out or the files `good-vibes done` writes later.

9. Give every check a unique `name` and a full `run`. Add `quick` only when a useful fast form exists for the worker. It
   is guidance, so it may contain a location the worker narrows, but it must otherwise be a real command. Add `paths`
   only when they state the real dependency boundary, including every input, output, config file, and fixture. Omitted
   or empty `paths` mean always run; that is safer than a guessed filter, and it is the right choice when a dependency
   cannot be expressed.

10. Set `fix = true` on every check that may write. Keep fixing checks before reading checks, because fixers run first
    in config order. A fixing check's `paths` must cover every file it reads and every file it may add, change, or
    delete. Do not mark a read-only check as a fixer. The gate already runs the built-in `gv-fix` step, which reflows
    Markdown and rewrites the docs index, so do not add a second docs-index or Markdown fixer.

11. Validate the result:
    - `good-vibes config show` must load the merged config. It also rejects a bad lens name, title, or stage.
    - Run each new generator with `good-vibes docs generate <name>` and keep the output. Run
      `good-vibes docs lint --all` to confirm its `hand-reference` finding clears.
    - Run the per-turn checks with `good-vibes verify` when a run worktree owns the tree.
    - Exercise a final-only command in that run environment with `good-vibes verify --exec -- <command>`.
    - With no active run, exercise the selected commands from a clean temporary linked worktree with no staged changes,
      rather than assuming the main checkout proves worktree safety.
    - Record how long each command took. Move or report a command that is too slow for per-turn use.
    - Run `good-vibes check` when you added a lens. It loads every guidance file and reports one that is missing, empty,
      or holds `-->`.
    - Never report a command as tested when you did not run it.

Report the file you wrote; the per-turn and final-gate commands; each fixer and its path boundary; and the validation
results with durations. Map every discovered hook and CI suite to a gate check or to an uncovered gap. Name any
intentional duplicate run and the scope it covers. Say whether parallelism happens inside a command or between checks,
and hand internal caching and fail-fast behavior to the repository. Leave a real project failure visible instead of
weakening or deleting a check to make it pass.

## Adopting an existing repo

This skill chooses checks. When the repo already has code or docs, finish by pointing the person at `gv-adopt`
(`good-vibes guide adopt`): it drafts the high-level docs while they are still starter docs, adds front matter to the
existing docs, and runs the first `check`.
