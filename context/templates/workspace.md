---
type: workspace
id: replace-with-workspace-id
status: active
updated: YYYY-MM-DD
---

# Workspace name

Save as `workspaces/<workspace-id>/index.md`. Record directory hints and stable repository identities separately. A workspace may span repositories; paths alone do not prove identity. Resolve overlaps, forks, and worktrees explicitly.

## Identity and routing hints

- Registered directories:
- Repository identities:
- Host project (for example a T3 project):

## Decisions

[Workspace decision log](decisions.md). Create it from the `decisions.md` template.

## Project memory

Fill in only when the owner approves memory setup; otherwise write "Not registered".

- Folder: `memory/`, entry point `memory/MEMORY.md`
- Read and write scope:
- Approval: who approved it, and when.

## Issue tracking

Fill in when the owner chooses a destination; otherwise write "Not set; ask at the first issue".

- Destination: local, a remote tracker, or decide per request.
- Scope:
- Creation policy: create directly, or draft for review first.
- Approval: who approved it, and when.

## Workspace verification

Link combined procedures in `verification/<flow-slug>.md` or an integration repository that owns cross-repository checks. Otherwise write "Not set".

## Onboarding baseline

Record for a new project: agreed first outcome and planned runnable check. Record for an existing project: user entry point, exact check command, environment, `HEAD` commit SHA, exit status, observed result with date, and blockers.

## Projects

Links to `projects/<project-id>/index.md`, with each owner thread.

## Work

Links to needed work entries. Small work stays inline.
