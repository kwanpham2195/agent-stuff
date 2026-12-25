# Next action

Read this reference when the user has lost track of ongoing work and asks where things stand or what
to do next, such as "I'm lost", "what next?", "where were we?" or "catch me up". A question about how to do a
specific task is an ordinary request. Wait for the user's cue before running this route. Do not
interrupt ordinary turns with unsolicited catch-up summaries.

## Stay read-only

Keep the turn read-only. Do not edit code, launch jobs, write checkpoints, update work records, or
message other threads. This rule applies to this route only. Skills that link the reply format keep
their own write rules.

## Scope

1. Default to the current thread. Inspect recent progress, open gates, and current repository or
   pull request state.
2. Widen to the owning workspace only when the user asks about the workspace, or when this thread
   has no active work and the user asks what to do next across the workspace. Stay within one
   workspace under [context routing](context-routing.md#context-and-artifact-routing).
3. When widening, inspect the workspace `AGENTS.md`, any decision log, and open `work/*/index.md`
   records read-only. For shared work, use [resumption evidence](saving-and-resuming.md#resumption-evidence)
   and [check freshness](saving-and-resuming.md#shared-workspace-sync). Do not invoke
   [recall](../recall/SKILL.md) or
   [triage-work](../triage-work/SKILL.md) automatically inside this route because both skills can
   write back. If full session reconciliation or backlog updates are needed, suggest `recall` or
   `triage-work` as the recommended next action instead.

## Reply format

Reply as [catch-up](../catch-up/SKILL.md) says. When something waits on the user, present it as
[decisions](../decisions/SKILL.md) says.
