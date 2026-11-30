# Delegation model policy

Follow the user's explicit model choices first. Read [model-policy.yaml](../../../model-policy.yaml) for defaults. Choose a complete entry in this order: explicit task choice, registered workspace override, approved project default, global default. Apply project requirements to every choice. Resolve unclear requirements or conflicting choices before dispatch.

- For helpers and specialist reviews or advice, use the assigned role in `t3.roles` or `direct.<harness>.roles`. Use `exploration` or `implementation` for execution helpers and `review` or `advisor` for general specialist work. Use a named review role when its skill calls for one.
- For general top-level T3 tasks, use `t3.difficulties`. A registered workspace or approved project choice for `task-research` or `task-implementation` takes precedence over the difficulty entry. Use the difficulty entry as the global default.
- A registered workspace can keep a sibling `model-policy.yaml` beside its index. Read it only for the workspace that owns the task. Each supplied role replaces a complete entry. Use the next applicable default for omitted roles.

## General top-level tasks

Use `task-research` for bounded research, synthesis and coordination. Use `task-implementation` for implementation and broader technical work. Classify each new general T3 item by the reasoning it needs, its uncertainty and its consequences.

- `low` covers routine work with clear steps.
- `medium` covers bounded work with some investigation.
- `high` covers complex work with significant uncertainty.
- `hardest` covers work that requires deep reasoning or has costly consequences.

Record the item's difficulty and why it fits. Choose models for helpers and specialist roles independently. For work done inline, distinguish the model running the current conversation from any model selected for a future launch.

## Resolve models and roles

Confirm the selected provider, model and option values in `orchestrator_capabilities` or the active harness's catalog. In T3, the table's `provider` is the provider instance ID. If the instance is missing, report it before considering another account. If the short catalog omits the model, look it up by its exact ID. Use the active harness's native discovery and launch path for direct roles.

For an explicit Opus request in T3 without a harness choice, confirm the Claude Code provider instance and the supported Opus model in the catalog. Use the requested effort or the effort in `t3.difficulties.hardest`. For other partial choices, keep the user's explicit values and use the selected model's advertised defaults for unspecified options. Ask if the provider instance, model alias or required default is ambiguous. Enable fast mode only when asked.

Give Terra one step with exact scope and a stop condition. Use Sol for multi-file implementation under the configured defaults. If the user chooses Terra for a larger task, split the work into ordered one-step briefs. Reuse findings and give independent reviewers fresh context.

## Fallback order

If the selected provider or model is unavailable or out of quota, report it. In T3, switch only when the user has authorized fallback for the task. In a direct harness, ask before replacing a model or provider the user explicitly selected.

When fallback is authorized, try the configured entries in order. Skip the failed entry and entries the active harness cannot run. Preserve the configured effort under the fallback entry's `effort_option`. Report which fallback ran and why.

A registered workspace can define its own `fallbacks` order. Use it in that workspace in place of the global order.

## Review pairing

Use a different model for an independent reviewer. If the review role resolves to the author's
model, select the first supported different model in the configured fallback order in T3 Code.
In a direct harness, use its supported model catalog. Preserve the review role's effort and
honor the active host's launch rules. If the user specifies the author's model for an independent
review, ask them to resolve the conflict.

## Concurrent subagents

Across all workflows owned by one parent session, keep simultaneously running children within these separate role caps:

- Exploration: 2, initially at most 10 minutes each.
- Review: 1, initially at most 15 minutes; only the [code-review exception](#code-review-exception) permits two axis reviewers.
- Implementation: 3.
- Advisor: 1.

Keep at most 3 children running in total per parent session, in addition to the role caps. Count all roles and child harnesses toward this total, by assigned task rather than agent name. Lower task, role, and harness limits and the one-writer-per-checkout rule win. These caps are ceilings, not a delegation budget. Apply the [shared outcome accounting and role exceptions](../SKILL.md#outcome-and-delegation-authority) across parent work, children, retries, corrections, and replacement sessions.

For [T3 exploration nesting](../SKILL.md#t3-exploration-nesting), apply these same caps across the root owner's entire reserved descendant tree, not afresh per child: at most two exploration agents and three total descendants that are active, waiting, or uncertain. A depth-1 helper and its exploration leaf both consume exploration slots. Reserve subtree capacity before dispatch; unknown state holds its reservation. Keep any stricter native per-parent limits as well. All levels share the original effort and launch allowance; depth does not reset it.

For bounded read-only exploration or independent review, resolve the corresponding role for the worker's context. Explicit assignment choices retain precedence. The initial time bounds above consume cumulative outcome effort.

A child the user asks to both review and change work counts as review and implementation. Reserve a slot in each role, count it once toward the total, and allow one writer per checkout, so the parent makes no overlapping edits while it runs. The brief names the paths the child may edit and forbids commits, pushes and installs unless the user allowed them. An explicit model choice from the user replaces both role defaults.

Before launch or resume, reconcile active children against both total and role capacity. Queue excess work until the required capacity is available. Retain a child's slot until it finishes or is confirmed stopped; unknown runtime state, a steering receipt, or a stop request does not release capacity. For a task spanning roles, reserve a slot in each applicable role and count the child once toward the total. Changing fixed concurrency and runtime launch caps needs separate authorization, which an owner budget notification does not supply. Do not evade them by changing models, agent names, or workflows.

Use native role limits where supported. Otherwise, the parent must schedule within these caps and track active children across its workflows. Do not describe these instructions as native enforcement.

## Code-review exception

An authorized [code-review](../../code-review/SKILL.md) task may run TWO read-only reviewers concurrently, exactly one Standards reviewer and one Spec reviewer. Missing Spec means no Spec child, and the unused slot does not go to another reviewer. All other review work retains the one-reviewer cap. This exception remains within the existing total-child cap of 3, the cumulative task budget, the initial review time limit, lower task and runtime caps, and source permissions. It grants no extra launches, models, configuration changes, edits, independent reviewer messages, or descendant slots. Exploration descendants require the separate T3 nesting contract and its already-reserved tree capacity.

The review task owns dispatch, axis evidence, and reconciliation. The requester retains acceptance. Separate task threads still require an authorized request or standing launch scope. Lower capacity serializes the axes. Missing nonbudget delegation authority or tools prevents dispatch and may leave sequential inline review to the authorized task owner.

Optional adversarial synthesis uses existing evidence, or later independent rounds run one at a time under the normal one-reviewer cap after the axis reviewers finish or are confirmed stopped. It does not add a third concurrent reviewer. For T3 independent rounds, follow [T3 routing](t3-routing.md) with fresh tasks, full prior context, and distinct stable round request IDs.

## Token use

- Keep small lookups inline and small edits with the authorized execution owner. Delegate exploration only for independent substantial questions, within the [concurrent caps](#concurrent-subagents) and remaining budget. Give each child a narrow brief and a concise output contract.
- Another review or correction consumes the same outcome allowance. Advisors retain their separate consent policy.
- Reuse exploration findings during implementation. Avoid duplicate investigations or repeating a review after unchanged code has passed.
- Prefer fresh context for independent exploration and review, with only relevant source pointers and evidence. Preserve context needed for implementation and ongoing advisor dialogue.
- Ask before raising or overriding a harness's concurrency and spawn limits. Concurrency alone does not cap total token use.

## Apply before dispatch

1. Check the authorized outcome, source scope, remaining effort and launch reservations. If no bound exists, the assigning parent records a finite bound and informs the user. For children, check the role and total capacity above. For top-level tasks, check the authorized conversation scope and applicable runtime limits.
2. Read the applicable role or difficulty entry just before launch. Confirm the model and its options in the current catalog. Pass the selected settings through [tool routing](tools.md), using the tool's argument names. Use explicit empty options in T3 when the selection calls for clearing inherited options. If the tool would inherit settings for omitted options, pass the catalog defaults for those options.
3. If the permitted launch path cannot select the model or options, stop that dispatch. Apply the authorized fallback rule or ask before substituting.
4. Record the role or difficulty, the policy source and entry, and the requested model and options. Compare them with the returned runtime settings. Report any mismatch and reconcile the original run before considering a replacement. If the tool omits runtime settings, report that the request could not be verified.
5. On resume, check the stored run contract. Ask before starting a replacement if its selection differs from the requested one and the existing run cannot be changed.

Policy edits apply to future launches. Existing conversations, children and recurring jobs keep their stored contracts.
