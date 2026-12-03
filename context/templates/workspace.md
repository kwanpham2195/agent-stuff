---
type: workspace
id: replace-with-workspace-id
status: active
shared: false
updated: YYYY-MM-DD
---

# Workspace name

Save as `workspaces/<workspace-id>/index.md`. Put checkout paths and the host project in the private root index. Record stable repository identities here. A workspace may span repositories; paths alone do not prove identity. Resolve overlaps, forks, and worktrees explicitly.

## Identity and routing hints

- Repository identities:

## People

For shared workspaces, use GitHub logins or the short handles agreed by the team.

- <handle>: owner
- <handle>: member

## Sync

Leave `shared: false` for local workspaces. When the owner approves sharing, set `shared: true`,
`schema: 1` and `min_check_version: 1` in the frontmatter. Record the team's sync policy here.
Keep personal grants in the private root index.

## Decisions

[Workspace decision log](decisions.md). Create it from the `decisions.md` template.

## Project memory

Fill in when the owner approves memory setup. For shared workspaces, state team policy here and record personal scope in the private root index. Otherwise write "Not registered".

- Folder: `memory/`, entry point `memory/MEMORY.md`
- Read and write scope:
- Approval: who approved it, and when.

## Issue tracking

Fill in when the owner chooses a destination. For shared workspaces, state team policy here and record personal creation grants in the private root index. Otherwise write "Not set; ask at the first issue".

- Destination: local, a remote tracker, or decide per request.
- Scope:
- Creation policy: create directly, or draft for review first.
- Approval: who approved it, and when.

## Workspace verification

Link combined procedures in `verification/<flow-slug>.md` or an integration repository that owns cross-repository checks. Otherwise write "Not set".

## Onboarding baseline

Record for a new project: agreed first outcome and planned runnable check. Record for an existing project: user entry point, exact check command, environment, `HEAD` commit SHA, exit status, observed result with date, and blockers. Use portable commands and paths in shared workspaces.

## Projects

Links to `projects/<project-id>/index.md`.

## Work

Links to needed work entries. Small work stays inline.
