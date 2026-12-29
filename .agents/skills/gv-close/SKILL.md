---
name: gv-close
description: Write a good-vibes close-out in changes/<slug>/closeout.md before the change closes. Use when every phase of a change is done and the user wants to close it.
---

<!-- good-vibes v0.1.2-0.20261229144949-3ee5c40247d2 -->
# Close a change

`good-vibes done` turns the proposal and the close-out into the ADR, then deletes the change folder. The ADR is the only
record the change leaves, so the close-out keeps what a future reader needs and drops the rest.

When the change ran, `done` also carries the run summary's `## Docs checked` section into the ADR, so the close-out
mentions a doc only when a judgment needs explaining. When the proposal sets `summary`, `done` writes that sentence as
the ADR summary ahead of the Decision section's first sentence.

## Steps

1. Read `changes/<slug>/proposal.md`, `design.md`, `summary.md` when the change ran, every handoff in
   `changes/<slug>/handoffs/`, and every note in `changes/<slug>/consults/`.
2. Write `changes/<slug>/closeout.md` with a `# Close-out` title and these sections, in order:
   - **Overview** — a high-level `mermaid` diagram (such as a Before/After or component/flow chart) showing what
     actually shipped, informed by `proposal.md`'s `## Decision` diagram when one exists.
   - **Consequences** — concise bullets with clear category leads (`Easier:`, `Harder:`, `Revisit:`) for what got
     easier, what got harder, and what we would revisit.
   - **Alternatives considered** — rejected options and trade-offs distilled from `proposal.md`, `design.md`,
     `handoffs/`, and `consults/`, explaining why each was not chosen.
   - **Implementation notes** — where the plan was wrong, and limits a user or maintainer will hit.
   - **Follow-ups** — work left open, each item specific enough to propose.
3. Write "None." in a section with nothing to say (except **Overview**, which requires a `mermaid` diagram). `done`
   refuses an empty or missing section.

## Rules

- When you need handoff content, read `changes/<slug>/handoffs/phase-<n>.md`. Do not read `.log` files under
  `.good-vibes/runs/<id>/` as handoffs; those are transcripts for diagnosing a turn. Reading one is fine when you are
  debugging a turn.
- Distill; do not copy. Phase-by-phase logs, file lists, and task names stay out.
- Keep a fact only if it is still true and not already in `docs/`. If it describes how the system works now, update the
  doc instead.
- Draw a **Before** and **After** pair in that order. Label each diagram with a Markdown heading (`### Before`,
  `### After`) or a Mermaid title (`subgraph Before["Before"]`, `subgraph After["After"]`, or the chart's `title:`),
  whichever fits, and never use a bare prose label like `Before:`.

## Docs

A manual change has no run summary, so its doc verdicts live in the close-out. Before you write it, run
`good-vibes docs impact --base <change base>`. It lists every doc whose `covers` entries the change touched and still
has not edited. Open each one, update the ones the change made wrong, and add a `## Docs checked` section to the
close-out with one line per doc, as `updated` or `still true: <why>`. `done` carries the section into the ADR. When a
run summary exists, skip this: it already holds `## Docs checked`, and `done` carries that instead.

## Closing

1. A run may have written `changes/<slug>/closeout.md` already. Read every section against the proposal, design,
   handoffs, and consults, and fix what is wrong.
2. When the repo declares `docs.areas`, check the proposal has an `area` from that list and set one if it is missing.
   `done` fails an `area` check, and `--force` skips it only when the missing area is deliberate.
3. Check every `replaces` slug names a closed change whose ADR is in the decisions folder, and never the change itself.
   The ADR stores them as ids such as `adr-<slug>`.
4. Run `good-vibes done <slug>`.
