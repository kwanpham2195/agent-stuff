# Delegation model policy

Use the user’s explicit model choices first. Read the global
[model table](../../../model-policy.yaml) for defaults.

- For helpers and specialist reviews or advice, use the role in `t3.roles` or
  `direct.<harness>.roles`.
- For general top-level T3 tasks, select from `t3.difficulties`. A workspace `task-research` or
  `task-implementation` entry takes precedence.
- A registered workspace can keep a sibling `model-policy.yaml` beside its index. Each listed role
  replaces its full global entry. Use global defaults for omitted roles.
- A skill that starts subagents can name its own role for each kind of subagent and a general role
  to fall back to, such as `review-recall` falling back to `review`. Use the skill's role when the
  table lists it, otherwise the fallback. Add a skill role to the table only to give that skill a
  different model.

## General top-level tasks

- `low` — routine work with clear steps.
- `medium` — bounded work with some investigation.
- `high` — complex work with significant uncertainty.
- `hardest` — work that requires deep reasoning or has costly consequences.

Confirm the selected model in `orchestrator_capabilities` or the active harness’s catalog. In T3,
the table’s `provider` is the provider instance ID. Pass the selected provider, model, and options
using the [dispatch tool](tools.md). Enable fast mode only when asked.

Give Terra a one-step brief with exact scope. Use Sol for multi-file implementation; Terra keeps
exploration and research. Reuse findings and give independent reviewers fresh context.

## Fallback order

If the selected provider or model is unavailable or out of quota, report it. In T3, switch only when
the user has authorized a fallback for this task. In direct harnesses, ask before replacing a model
or provider he explicitly selected.

When fallback is authorized, try the configured entries in order. Skip the failed entry and any
entry the active harness cannot run. Preserve the configured effort using the fallback provider’s
option name. Report which fallback ran and why.

A workspace `model-policy.yaml` may set its own `fallbacks`; that order replaces this one inside the
workspace.

## Review pairing

A reviewer always uses a different model from the work it reviews. When the review role's model
matches the author's, take the first model in the fallback order that differs, with the review
role's effort. This substitution is not an outage fallback and needs no separate authorization.
The fallback order exists only under `t3`. In a direct harness, such as plain Codex where one model
both implements and reviews, pick a different supported reviewer model from the active harness's
own catalog.

## Concurrent subagents

Limit active children to two exploration, one review, three implementation, and one advisor, with
three total. A child that reviews and edits uses both role slots and counts once toward the total.

### Code-review exception

An authorized [code-review](../../code-review/SKILL.md) can run one read-only Standards reviewer and
one read-only Spec reviewer concurrently within the total cap and any lower runtime limits. When its full Defects pipeline runs, its read-only group reviewers and additions auditor also count as review children, with at most three review children active within the total cap. A small-change review uses one combined reviewer. A standalone [defect-review](../../defect-review/SKILL.md) running its full pipeline has the same allowance for its group reviewers, repository-conventions reviewer and additions auditor: at most three review children active within the total cap. A [security-review](../../security-review/SKILL.md) Pass 1 has the same allowance for its group reviewers.

### PR-risk-assessment exception

An authorized [pr-risk-assessment](../../pr-risk-assessment/SKILL.md) can run its three read-only
scorers concurrently within the total cap and any lower runtime limits.

### Simplify exception

An authorized [simplify](../../simplify/SKILL.md) can run its three read-only reviewers
concurrently within the total cap and any lower runtime limits.

### Mission validator exception

A mission runner brief may authorize scrutiny reviewers or user-testing flow validators one level
deep, on the one helper model it names. Keep at most the brief's count per milestone active, never
more than three, and apply any lower runtime or test isolation limit. A usage limit allows no
other model: the validator hands back so the user can choose. Scrutiny reviewers read repository files and write only their assigned review reports.
Flow validators exercise their assigned assertions inside the approved isolation boundary and write
their own flow reports. Neither changes tracked repository files or delegates.
