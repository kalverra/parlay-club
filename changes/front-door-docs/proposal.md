---
slug: front-door-docs
status: designed
created: "2026-12-24"
area: infra-and-dev
amends:
    - architecture
    - glossary
    - readme
complexity: low
risk: low
---

# Finish the README and architecture doc

## Context

The repo has no README. Someone opening it cannot see what the app is or how to start it without finding the local
development guide.

The architecture doc is half real. Grading, push, refresh, and engagement have true diagrams. The overview, code map,
invariants, and cross-cutting concerns are still the template's examples, showing things like a command line, a TUI, and
a draft lifecycle this app does not have.

That misleads more than an empty page. Project rules tell people and agents to read these docs before every change, so
planners start from diagrams of a different system.

## Goals and non-goals

**Why now:** Every proposal and design begins with these files.

**Goals:**

- A README says what the app is, why it exists, and how to run it locally, then links into the docs.
- The four template diagrams show this app: a request end to end, the real packages, the rules that always hold, and the
  shared concerns.
- The invariants include the single instance, the credit floors, picks never blocked, and hidden Versus picks.
- Following the README on a fresh clone starts the sandbox.
- The template comments and example text are gone from the architecture doc and glossary.

**Non-goals:**

- Rewriting the sections that are already true.
- Copying the deploy or setup guides into the README.
- Changing glossary terms.

## Decision

Write the missing README and replace the four template diagrams with ones drawn from the code.

**Before:**

```mermaid
flowchart LR
  N["newcomer or agent"] --> X["no README"]
  N --> T["template diagrams"]
  N --> R["real sections"]
```

**After:**

```mermaid
flowchart LR
  N["newcomer or agent"] --> RM["NEW: README, short"]
  RM --> D["guides and concepts"]
  RM --> A["architecture, all of it true"]
```

Deleting the template sections was the quick alternative. It removes the wrong facts but still leaves nowhere to see the
whole system.

Complexity is low because it describes what exists. Risk is low because no code changes, though a person should check
the diagrams since the docs lint cannot tell whether they are true.

This amends `readme` to create the front door, `architecture` to replace the examples, and `glossary` to drop its
leftover template text.
