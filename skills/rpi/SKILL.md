---
name: rpi
description: Run the research, plan, and implement workflow with explicit stage order and artifacts. Use when the user requests RPI, a consequential design decision is open, or the work needs an agreed sequence of stages such as research, a spec or design, and implementation.
---

# rpi

Upstream: `humanlayer/skills` · `plugins/rpi/skills/rpi/`

Load the upstream as [wrapped skills](../references/wrapped-skills.md) says. Call
`plugins/rpi/skills/rpi/` inside it `RPI`, then follow `$RPI/SKILL.md`; its references resolve inside
`$RPI`. Give each delegated stage an outcome and acceptance evidence.

## Overrides

### Workflow and goal contract

- **Follow upstream flows.** [AGENTS.md](../../AGENTS.md) decides when RPI runs. Once it runs, follow
  upstream's four flows in `$RPI/references/workflow.md`. The user's requested step or flow wins,
  then the work item's recorded `workflow`; a recorded `workflow: oneshot` means implement directly
  with no RPI documents.
- **Confirm the goal contract before design or implementation.** Run
  [define-goal](../define-goal/SKILL.md) when [AGENTS.md](../../AGENTS.md) calls for it, before
  research questions by default. When unfamiliar facts block real baselines or checks, run research
  first and confirm the contract before design or implementation. When open product choices block
  them in a PRD, confirm the contract once the PRD settles them, before TDD or implementation.
- **Skip `define-goal` only for pure research.** Skip it for research-only questions that end in an
  answer. If research leads to changes, confirm the contract before implementation.
- **Link the contract instead of duplicating it.** Link the saved goal contract (or the issue or
  document that holds the approved criteria) from downstream RPI documents (PRD, TDD, design
  discussion, and outline) and cite its approved item numbers (such as `Done when 1`) instead of
  copying them into PRD `Success` or `Scope`.
- **Keep product constraints in PRD `Scope`.** In a PRD, keep product constraints in `Scope` rather
  than `Deferred to TDD` because they can rule out product options.
- **Verify against the contract.** Report every contract item as passed, failed, blocked, or
  awaiting the user, with its check result, following
  [define-goal](../define-goal/SKILL.md#check-and-confirm) and
  [work lifecycle](../references/work-lifecycle.md#plan-act-verify-accept).

### Task directory

- Instead of `.agents/artifacts/<name>`, use the work item's `review/` folder in its owning
  workspace: `workspaces/<workspace>/work/<id>/review/` under the context root. Resolve the
  workspace through [first-task routing](../references/first-task-routing.md), then run the
  [related-work check](../references/work-records.md#check-for-related-work) to decide whether to reuse an
  existing work entry or create one. A directory the user names still wins.
- If no workspace owns the directory, ask whether to register it, associate it with an existing
  workspace, or keep the documents session-only in chat.
- Never write RPI documents into a project repository or commit them there.
- Keep `NN-` numbering, the `repos` frontmatter and supporting mockups beside the documents, as RPI
  describes.
- Next-step commands name this directory.

### Work state

Use `index.md` for the workflow and `review/` for artifacts. Check
[resumption evidence](../references/saving-and-resuming.md#resumption-evidence) for pending questions.

| RPI flow                               | `workflow` |
| -------------------------------------- | ---------- |
| Design discussion                      | `rpi`      |
| PRD, then TDD                          | `prd`      |
| TDD only, or research only             | `freeform` |
| No documents, from an accepted request | `oneshot`  |

### Subagents and models

Choose execution under [delegated execution](../delegated-execution/SKILL.md). Reviews of
research, designs, outlines and implementations follow [artifact review](../references/artifact-review.md#artifact-review).

Keep RPI's stage order, artifacts and verification requirements for inline work.

When delegation is useful, RPI's subagents are prompt files, not installed agents, in every harness.
Use RPI's fallback for unavailable named subagents:

1. Read `$RPI/references/subagents/<name>.md`.
2. Launch a generic child through [delegated execution](../delegated-execution/SKILL.md), with the
   file's body as `<instructions>` and the task as `<message>`.
3. Take the child's model and effort from
   [model policy](../delegated-execution/references/model-policy.md) by role. Ignore the file's
   `model` line.
4. Treat the file's `tools` list as the child's scope.

| RPI subagent                                                                                | Policy role    | Scope                                          |
| ------------------------------------------------------------------------------------------- | -------------- | ---------------------------------------------- |
| `codebase-locator`, `codebase-analyzer`, `codebase-pattern-finder`, `web-search-researcher` | exploration    | read-only                                      |
| `outline-implementer-agent`                                                                 | implementation | writes source and tests for the assigned phase |

Launch on the route [tool routing](../delegated-execution/references/tools.md) names for the
harness: T3 routing in T3 Code, Claude Code routing in Claude Code, and native children in Codex.
RPI's "run independent investigations in parallel" stays within the policy's role and total caps.

### Handoff to visual-pr

When RPI's handoff suggests `/visual-pr`, use the [pr](../pr/SKILL.md) skill instead and mention
[visual-pr](../visual-pr/SKILL.md) as an option.
