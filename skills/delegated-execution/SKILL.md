---
name: delegated-execution
description:
  "Use when deciding whether to delegate, coordinating subagents, or consulting an advisor on a
  consequential decision. Defines execution choices, delegation authority, ownership, review, and
  recovery requirements."
---

Choose how to get a task done and verified efficiently: inline, with subagents, or with advice first.

## Choose inline or delegated work

- **Inline on request.** Work inline when the user asks, as AGENTS.md (Tools and delegation) says.
- **Otherwise the task owner chooses.** Direct work, tool batching or code mode when the harness supports it, and subagents are all options. Consider elapsed time, context and token cost, coordination overhead, and the value of independent evidence.
- **Keep tightly coupled work in one place,** inline or with one worker.
- **Inherited context.** When the harness can start a child with the parent's context, decide whether it inherits that context or starts fresh from a brief.
- **Batching is not a shortcut.** Tool batching and code mode keep permission and verification gates. They do not count as an independent review.

When the harness can run a subagent without blocking the thread, prefer a background subagent if all three hold:

- the user wants to keep talking while the work runs;
- the work is settled enough to brief;
- it would hold the thread for more than a few minutes.

Do not wait on it while the user is talking. Keep work inline while the discussion can still change it. If the discussion changes running work, update or cancel the subagent.

## What you may delegate

- **No approval per launch.** Execution task owners may delegate exploration, independent review, or implementation assistance, within the authorized outcome and source scope.
- **The parent stays responsible** for scope, synthesis, integration, verification, and acceptance.
- **Limits come first.** Explicit task restrictions and human gates take precedence. Advisors keep their separate consent policy.
- **The harness owns its protocols** for launch, permission, resume, and failure.
- **Scheduled runs** delegate only when their contract allows it. A run and its children share the run's cap.
- **Existing runs and schedules** keep their contracts.

Before dispatch, read [model policy](references/model-policy.md) and [tool routing](references/tools.md). For unattended work, check [readiness and stop conditions](references/autonomous-runs.md).

## Outcome and delegation authority

Keep one accountable parent per outcome. Resume the existing owner when work already has one. Check
source access, write authority and acceptance separately. Each brief states the outcome and the
evidence that proves it. The parent accepts only against that evidence.

Explorers and reviewers read assigned sources and report to their parent. Give explorers an
independent question and ask for exact evidence. The parent verifies consequential findings and
resolves contradictions. Helpers return questions to their parent. Only the parent asks the user.

## Choose the role

| Role key         | Purpose                                                       | Writes         | `delegate_task` `role` |
| ---------------- | ------------------------------------------------------------- | -------------- | ---------------------- |
| `exploration`    | Codebase or documentation search and evidence                 | Read-only      | `research`             |
| `implementation` | Bounded code or doc changes in scope                          | Assigned edits | `implementation`       |
| `review`         | Independent code, design, or artifact review                  | Read-only      | `review`               |
| `review-recall`  | High-recall Pass 1 defect scan (falls back to `review`)       | Read-only      | `review`               |
| `docs-review`    | Fresh-context docs and writing check (falls back to `review`) | Read-only      | `review`               |
| `goldfish`       | EGM Goldfish review (falls back to `review`)                  | Read-only      | `review`               |
| `advisor`        | Direction advice on consequential calls                       | Read-only      | `design`               |

Specialist skill roles omitted above use the fallback their skill names when `model-policy.yaml` omits them; see [model policy](references/model-policy.md).

- **Worker:** assist the accountable execution owner with a bounded implementation task within its
  assigned scope. Exploration or review does not authorize implementation. An explicit no-assistance
  or no-descendant contract keeps implementation inline. When a script can apply the same edit to
  every unit in one pass, run it yourself instead of delegating hand edits, and check its result on
  one unit before the rest. When workers share one procedure, put its steps, verification contract
  and the paths they must not touch in one file outside their write scope.
- **Reviewer:** independently assess completed work against requirements and evidence. Default to no
  edits or owner messaging. Return findings to the parent and retain responsibility for the
  independent verdict. When the user asks an agent to review and also change the work, read
  [review and fix](references/review-and-fix.md).
- **Advisor:** help choose a direction before or during work. Read [advisor dialogue](advisor.md)
  for triggers, user preferences, decision briefs, supervisor exchange, and completion. Its decision
  format replaces implementation report fields. Shared permission and harness rules still apply.

## T3 exploration nesting

A child may start read-only explorers one level deep only when its brief allows it. The
[mission validator exception](references/model-policy.md#mission-validator-exception) also
allows feature reviews and isolated flow tests when the runner brief authorizes them.
Explorers and children of mission validators never delegate.

## Scope and ownership

Give each worker an exact checkout and write scope. Keep one active writer per checkout. Do not
create Git worktrees yourself. For parallel writers who would share a checkout, follow
[worktree routing](references/tools.md).

Use the [work lifecycle](../references/work-lifecycle.md) for acceptance and
[saving and resuming](../references/saving-and-resuming.md) for durable work and checkpoints. Pass the owning record, accepted decisions and relevant sources. Say which artifacts the
child owns. Keep exploration and review read-only unless the brief expressly authorizes changes.

## Select skills for the assigned work

For **Load first**, start from [what to load](../references/lifecycle-phases.md#what-to-load). Add
these when the assignment needs them, resolving paths relative to this skill directory:

- Code implementation in any language: [coding-standards](../coding-standards/SKILL.md).
- Naming or changing code: [discoverable code](../coding-standards/references/discoverable-code.md).
  Use repository standards for other language-specific concerns.
- Bug investigation: [work-lifecycle](../references/work-lifecycle.md#plan-act-verify-accept) for
  evidence and verification. For live reproduction, include the browser or terminal workflow
  selected by the [tool defaults](../../AGENTS.md#tools-and-delegation) or the user. Pass the
  original scenario, surface, and profile. Include implementation skills if fixing.
- Explicit research or deeper investigation of a consequential uncertainty: the research steps of
  [rpi](../rpi/SKILL.md), with subagents launched under its
  [subagent rules](../rpi/SKILL.md#subagents-and-models).
- Human-facing artifacts, including any file saved under a workspace `review/` folder:
  [Writing reviewable artifacts](../references/writing.md) and the writing skills it names. The
  brief carries those links.
- Authorized commits: [commit](../commit/SKILL.md). Authorized PR work: [pr](../pr/SKILL.md), which
  routes to PR writing standards.

Ordinary exploration needs no research artifact. If an uncertainty prevents a safe change, report
the bounded question and investigate within scope or request the missing authority.

## Dispatch and report formats

Give the child the following information.

- Outcome and evidence required for acceptance
- Exact source revision, scope, checkout and allowed writes. Commit and push only if the brief
  allows.
- **Load first:** the skills and instruction files the child reads before starting, chosen from
  [what to load](../references/lifecycle-phases.md#what-to-load). Give absolute paths, since the
  child does not see the parent's skill catalog. A reviewer gets the author's list plus its review
  skill. The child does not pick further task skills. It still follows the references that its
  loaded files require.
- Accepted decisions, and the user's instructions and limits that apply
- Verification commands, expected observations and stop conditions
- Reporting route and artifact ownership
- For workers and long runs, the [deviation policy](#unknowns-and-deviations). For complex or
  unfamiliar work, add its unknowns.
- For a long check, name a permitted route that preserves partial results. Have the child record
  each completed item there before starting the next. Use bounded batches when no incremental route
  is available.
- For a check that looks for secrets: "Report suspected secrets by path and line number. Read only
  key names from configuration files for that check. Use redacted scanner output."

Ask for a result with status, changed paths or cited findings, checks actually run and their
results, artifact links and any missing evidence. Include the commit SHA when authorized to commit.
Bind durable output through the harness when supported.

## Unknowns and deviations

For complex or unfamiliar work, add to the brief the unknowns from
[grill-for-unknowns](../grill-for-unknowns/SKILL.md):

- Known knowns with their evidence, and the decisions the user already made.
- Open unknowns and the default chosen for each. Name any blindspot the child must check before
  editing.
- Taste criteria taken from prototypes or references.

Name where the child logs deviations. For low-risk local choices, choose the conservative option,
log it and continue. When a deviation changes architecture, data migration, security, cost or
user-facing behavior, stop and return the question to the parent.
When docs or source contradict the plan, trust the evidence and update the plan.

## Review and recovery

Inspect the diff or cited sources and the actual verification output. Check each acceptance
criterion, including failure handling and effects outside the edited paths. For regression tests,
show the test catches the original bug when feasible.

Return unmet criteria for correction. Get the review that
[artifact review](../references/artifact-review.md#what-gets-a-review) asks for, whoever wrote the work. Follow the
[human review pause](../references/artifact-review.md#pause-for-human-review) when the user owns
acceptance.

When fixing review findings before re-review, treat each finding as a rule rather than a single
line. Find every place that reads or writes the same data, and confirm the rule holds in all of
them. Then write a small reproduction that tries to break the rule, and confirm it fails on the old
code.

Before retrying, confirm the child's state and preserve partial work. If a launch or write has an
uncertain result, reconcile it before repeating the action. Narrow a task after repeated
corrections. Report blocked or unverified criteria plainly.
