# First-task routing

Use this checklist for workspace startup under [AGENTS.md](../../AGENTS.md). Reuse completed reads
within the task. Read linked sections when their trigger applies.

1. Resolve the owner through [workspace routing](context-routing.md#context-and-artifact-routing),
   then read its index and the [decisions that affect the task](context-routing.md#read-the-decision-log). For legacy workspaces without `decisions.md`, use
   [context sources](context-routing.md#context-sources) to resolve authority and report missing
   evidence. Load
   [registered workspace memory](context-routing.md#workspace-memory-registration) within its
   approved scope.
2. When resuming after compaction, a harness or model change, or a handoff, run
   [recall](../recall/SKILL.md) first to reconcile the owner, current evidence, pending gates and
   uncertain operations.
3. Read the accepted outcome from the work record or request, and the action skill. Use
   [define-goal](../define-goal/SKILL.md) when [AGENTS.md](../../AGENTS.md) calls for it. Pick the work
   mode under [choose the smallest mode](work-lifecycle.md#choose-the-smallest-mode). Delegate under
   [delegated execution](../delegated-execution/SKILL.md).

## When work needs more guidance

- Load the [work lifecycle](work-lifecycle.md) when its triggers apply.
- When editing agent instructions, read [Write rules for agents](agent-instructions.md).
- Before creating a record, [check for related work](work-records.md#check-for-related-work). Use
  [artifact placement](work-records.md#place-context-and-artifacts),
  [accepted decisions](context-routing.md#accepted-decisions) and
  [work metadata](work-records.md#work-metadata-and-overview) when saving. Re-read the owning
  record immediately before updating the fields assigned to you.
- If issue routing is missing, follow
  [workspace issue tracker setup](workspace-setup.md#workspace-issue-tracker-setup).
- When the user asks to set up or onboard a project, use
  [onboard-project](../onboard-project/SKILL.md). A missing onboarding baseline alone does not start
  onboarding.
