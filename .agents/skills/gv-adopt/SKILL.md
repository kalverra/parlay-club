---
name: gv-adopt
description: Adopt good-vibes in an existing repository. Use when a repo already has code or docs and needs project checks, filled high-level docs, and front matter on the docs it already has.
---

<!-- good-vibes v0.0.0-20261206014802-94ab2580c2f7 -->
# Adopt an existing repository

Bring good-vibes into a repo that already has code and docs. Work in this order so the first `check` has something to
pass.

```mermaid
flowchart TD
  START[Existing repo] --> CONFIG["gv-configure: choose project checks"]
  CONFIG --> DRAFT[Draft the high-level docs from the code]
  DRAFT --> COMMIT_FILL[Commit the full fill in one commit]
  COMMIT_FILL --> DRY["docs adopt --dry-run"]
  DRY --> ADOPT["docs adopt"]
  ADOPT --> REVIEW[Review every guessed type and summary in git diff]
  REVIEW --> INDEX["docs index"]
  INDEX --> COMMIT_HEADERS[Commit the headers and maps]
  COMMIT_HEADERS --> LINT["docs lint"]
  LINT --> CHECK["check"]
  CHECK -->|findings| FIX[Fix the docs or adopt again]
  FIX --> LINT
```

## 1. Set up the checks

Run `good-vibes guide configure`, or ask an agent to use `gv-configure`. It reads the manifests, scripts, and CI
workflows before writing verify and final-gate commands. Do not copy a starter command or leave a placeholder that
cannot run.

## 2. Fill the high-level docs while they are starters

`init` writes each configured high-level doc, usually `ARCHITECTURE.md` and `GLOSSARY.md`, from its template. Until a
filled copy is committed, the guard treats the file as a starter doc: edit it freely, with no `amends` entry.

Read the code and fill both:

- `ARCHITECTURE.md` shows the parts, how they fit, and the invariants a reader cannot infer from one file.
- `GLOSSARY.md` fixes the domain terms the code and docs use. Replace the example term with the real ones.

Commit the complete fill in one commit. The guard applies from the next commit: after that, edit `ARCHITECTURE.md` only
inside a change that lists `architecture` in `amends`, and change or remove a `GLOSSARY.md` term only inside one that
lists `glossary`. Adding a glossary term stays free.

## 3. Plan the front matter

```sh
good-vibes docs adopt --dry-run
```

The command lists every doc under the docs root that has no front matter, the type it guessed, and why: `folder`,
`keyword`, or `default`. Read the list before writing. A file that already has front matter, a high-level doc, and a
file outside the docs root are never touched.

## 4. Adopt the docs

```sh
good-vibes docs adopt
```

It prepends a header to each doc it listed. Review every guessed `type` and `summary` in `git diff`, and fix the ones
that are wrong. An adopted doc outside its type's folder still gets the type warning; moving it is a later, separate
change.

## 5. Commit the adopted headers

```sh
good-vibes docs index
git add docs
git commit -m "docs: adopt front matter"
```

`docs index` lists the adopted docs in the maps. Commit the headers and maps before the checks: until the headers are
committed, every adopted doc counts as a changed doc, so lint reports its type and section findings as errors.

## 6. Verify

```sh
good-vibes docs lint
good-vibes check
```

`docs lint` reports the remaining name, type, and summary findings. `good-vibes check` runs the high-level guard and the
doc pass together, so it catches anything the separate commands missed. Fix what they report before opening the first
real change.

## Rules

- Finish the config before the docs. A first `check` that also fails on a placeholder command hides the doc findings.
- Commit the full high-level fill at once. A partial `ARCHITECTURE.md` fill becomes a guarded file on the next commit,
  and the fix is a proposed `amends` entry. A partial `GLOSSARY.md` fill still takes new terms; only changing or
  removing an existing one needs `amends`.
- Never move a doc or edit its body while adopting it. `docs adopt` only adds a header, and the diff stays reviewable.
- Do not edit the managed `AGENTS.md` block or a repo skill by hand. `good-vibes update` owns both.
