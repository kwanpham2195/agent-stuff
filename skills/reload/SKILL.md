---
name: reload
description: "Re-read global, model-policy, workspace, and named skill instructions from disk after they changed. Use for /reload."
disable-model-invocation: true
---

# Reload

Re-read current instruction files from disk so an open thread follows rules changed after startup or
compaction.

## Limits

- **Read-only.** Edit no files, run no repository checks, and do not inspect Git state or rebuild
  task history. Use [recall](../recall/SKILL.md) to rebuild workspace task state or session history.
- **No new permissions.** Re-reading instructions never grants write, push, or execution permissions
  beyond the current request and standing grants.
- **Ask on contradictions.** Between instruction files, apply layer precedence without asking. If a
  newly read rule conflicts with an active task decision or an in-flight action, stop and ask the
  user which wins before continuing.

## What to re-read

Resolve `$AGENT_HOME` as `~/.agents` when unset. Skip optional files that do not exist.

1. **Global guide and profile.** Read `$AGENT_HOME/AGENTS.md` and `$AGENT_HOME/USER.md`.
2. **Model policy.** Read `$AGENT_HOME/model-policy.yaml` and `$AGENT_HOME/model-policy.local.yaml`.
3. **Workspace and repository rules.** When inside a workspace, resolve it through
   [context routing](../references/context-routing.md#context-and-artifact-routing), then read its
   `AGENTS.md`, any [logged decisions that affect the task](../references/context-routing.md#read-the-decision-log),
   and `$AGENT_HOME/local/<id>/AGENTS.local.md`. Also read the active
   repository's `AGENTS.md` or `CLAUDE.md` (including nested ones for the files in play) when they
   are separate files.
4. **Named or active skills.** Re-read any skill or file the user named with `/reload`, plus any
   skill this thread is actively running under. For a workspace skill (`<id>-<name>`), read the
   source in `$AGENT_HOME/workspaces/<id>/skills/`, not the project-local `.agents/skills/` copy,
   which may be stale until `agentctl apply` or a Git hook refreshes it. For other skills, check
   project-local `.agents/skills/`, then `$AGENT_HOME/skills/`.

Follow the layer precedence in
[instruction precedence](../references/context-routing.md#instruction-precedence-and-approval).

## Reply

- **Deltas only.** Confirm what you re-read in one line, then list only rule changes that affect
  this thread's current work or open behavior. If nothing conflicts, say so in one line.
- **Report missing targets.** Name any file or skill the user asked to reload that could not be
  found or read.

Good:

```markdown
Reloaded global guide, `USER.md`, model policy, and workspace rules.

- **Affects this thread:** `USER.md` now allows one collapsed `<details>` fold for execution
  receipts in T3 Code.
```

Bad: a full summary repeating every unchanged rule in `AGENTS.md` and `USER.md`.
