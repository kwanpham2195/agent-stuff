# Delegation model policy

Use the user's explicit model choices first. Read the global
[model table](../../../model-policy.yaml) for defaults; an optional
`$AGENT_HOME/model-policy.local.yaml` overlay overrides personal role choices locally without modifying the public table.

- Select by role from `t3.roles` or `direct.<harness>.roles`.
- In `t3.roles`, each role holds an ordered list of `"provider/model[:level]"` entries. Entry 1 is primary, and remaining entries are authorized fallbacks in order.
- An omitted `:level` uses the provider catalog's default; in T3 `delegate_task`, pass `options: {}` when no option is set so inherited parent options clear. A set `:level` maps to the provider's effort option (`codex` uses `reasoningEffort`, `claudeAgent` uses `effort`, and `antigravity` uses `thought_level`). Cap policy and catalog-default effort at `t3.max_thinking` when set, unless the user explicitly requested a higher level.
- Antigravity's Orchestrator models (`gemini-pro-orchestrator` and `gemini-pro-orchestrator-*`) take no `thought_level` option. Pass `options: {}` in T3 and omit thinking options in the Antigravity CLI. Standalone Antigravity Gemini models can default to `high` in T3 catalogs instead of `medium` as in Antigravity docs. When `t3.max_thinking` is set, it still caps `xhigh` unless the user explicitly asks for higher effort.
- A registered workspace can keep a sibling `model-policy.yaml` beside its index. Each listed role replaces its full global entry, including its fallback order. Use global defaults for omitted roles.
- A skill that starts subagents can name its own role for each kind of subagent and a general role to fall back to, such as `review-recall` falling back to `review`. Use the skill's role when the table lists it, otherwise the fallback. Add a skill role to the table only to give that skill a different model.

Confirm the selected model in `orchestrator_capabilities` or the active harness's catalog. In T3, the entry's `provider` is the provider instance ID. Pass the selected provider, model, and options using the [dispatch tool](tools.md). Enable fast mode only when asked.

Reuse findings and give independent reviewers fresh context.

## Fallback order

If the selected provider or model is unavailable or out of quota, report it. In T3, switch only when the user has authorized a fallback for this task. In direct harnesses, ask before replacing a model or provider the user explicitly selected.

When fallback is authorized, walk that role's remaining entries in order. Skip the failed entry and any entry the active harness cannot run. Use each entry's configured `:level` (or `options: {}` when omitted so the provider default applies). Report which fallback ran and why.

## Review pairing

A reviewer always uses a different model from the work it reviews. When the review role's primary model matches the author's, walk that role's remaining entries in order and take the first model that differs, using that entry's `:level` (or `options: {}` when omitted). This substitution is not an outage fallback and needs no separate authorization. When an author runs on an Antigravity Orchestrator model (`gemini-pro-orchestrator-neon`, `gemini-pro-orchestrator`, or `gemini-pro-orchestrator-argon`), treat its underlying planner model (Neon, Carbon, or Argon) as matching the author. Skip matching entries so review pairing picks a different model. In a direct harness, such as plain Codex or direct Antigravity where one model or tier both implements and reviews, pick a different supported reviewer model or tier from the active harness's own catalog.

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
other model: the validator hands back so the user can choose. Scrutiny reviewers read repository
files and write only their assigned review reports. Flow validators exercise their assigned
assertions inside the approved isolation boundary and write their own flow reports. Neither changes
tracked repository files or delegates.
