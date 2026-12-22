---
type: workspace
id: replace-with-workspace-id
status: active
shared: false
---

# Workspace name

Save as `$AGENT_HOME/workspaces/<workspace-id>/AGENTS.md`. When loaded from a code root, workspace links resolve under `.agents/workspace/`. Record stable repository identities here. Register machine-local checkout paths and grants in `$AGENT_HOME/workspaces.toml` (`agentctl workspace link`), and keep personal per-workspace notes in `$AGENT_HOME/local/<workspace-id>/AGENTS.local.md`. Rules for working on a repository's code belong
in its `AGENTS.md`, not here. The agents-md skill holds the test for which file a line belongs in. Follow Context and artifact routing for overlaps.

## Identity and routing hints

- Repository identities:

## People

For shared workspaces, use GitHub logins or the short handles agreed by the team.

- <handle>: owner
- <handle>: member

## Sync

For sharing and frontmatter changes, follow Share a workspace in the workspace-setup reference.
Record team sync policy here.

## Decisions

[Workspace decision log](.agents/workspace/decisions.md). Create `decisions.md` in the workspace folder from the `decisions.md` template.

## Project memory

Follow Workspace memory registration in the context-routing reference. If unset, write “Not registered”.

- Folder: `memory/`, entry point `memory/MEMORY.md`
- Read and write scope:
- Approval: who approved it, and when.

## Issue tracking

Follow Workspace issue tracker setup in the workspace-setup reference. If unset, write “Not set. Ask at the first issue.”

- Destination: local, a remote tracker, or decide per request.
- Scope:
- Creation policy: create directly, or draft for review first.
- Approval: who approved it, and when.

## Workspace verification

Link combined procedures in `verification/<flow-slug>.md` or an integration repository that owns cross-repository checks. Otherwise write "Not set".

## Onboarding baseline

Record for a new project: agreed first outcome and planned runnable check. Record for an existing project: user entry point, exact check command, environment, `HEAD` commit SHA, exit status, observed result with date, and blockers. For shared records, follow the baseline rules in onboard-project.

## Projects

Links to `projects/<project-id>/index.md`.

## Work

Links to needed work entries. Small work stays inline.

## Local rules

If `AGENTS.local.md` sits beside this file, read it; it holds this member's own instructions.

@[local rules](AGENTS.local.md)
