# Workspaces

A workspace is a private folder where your agent keeps decisions, work records, and notes for one or
more repositories. The agent offers to create one when you start work in a new folder.

## Context folder

Private workspaces and machine registrations live outside this repository, under `~/.agents` by
default:

- `~/.agents/workspaces/<id>/`: one Git repository per workspace (`AGENTS.md`, `decisions.md`,
  `issues/`, `work/`, optional `memory/`, `projects/`, `skills/`, `verification/`).
- `~/.agents/workspaces.toml` (`0600`): workspace paths, `repo_ids`, `code_roots`, `extra_dirs`,
  `local_rules`, and `grants`, managed via `agentctl workspace <init|join|link|unlink|rm|status>`.
- `~/.agents/local/<id>/AGENTS.local.md`: private per-workspace notes excluded from shared
  repositories.
- `~/.agents/USER.md`: optional. Your own rules and preferences, which agents read with the global
  `AGENTS.md`.

Repository docs, issue trackers and accepted decision records stay authoritative for what they
already hold. Small tasks stay inline.

These references define how context works:

- [Context routing](../skills/references/context-routing.md) explains workspace resolution
  (`agentctl resolve`), grants, memory and decisions.
- [Work records](../skills/references/work-records.md) covers artifact placement and work items.
- [Workspace setup](../skills/references/workspace-setup.md) covers initialization, sharing and
  code-root linking.
- [Work lifecycle](../skills/references/work-lifecycle.md) covers how to plan, act, verify and accept.
- [Artifact review](../skills/references/artifact-review.md) covers review and human approval.
- [Saving and resuming](../skills/references/saving-and-resuming.md) covers checkpoints, context
  commits, handoffs and resuming.
- [Lifecycle phases](../skills/references/lifecycle-phases.md) maps delivery phases, owners and handoffs
  after a merge.
- [Workspace verification](../skills/references/workspace-verification.md) covers checks across
  repositories and combined revision receipts.

### Set up the folder

Run `agentctl workspace init <id>` to create a new local workspace repository with starter `AGENTS.md`
and `decisions.md`, register it in `workspaces.toml`, and install Git hooks (`pre-commit`, `pre-push`,
and sync hooks via Git >= 2.54 `hook.agentctl-*` config entries or legacy `core.hooksPath` shims).
Attach each code root with `agentctl workspace link <id> <path>` (which reconciles links, excludes,
and `post-checkout` auto-projection on Git >= 2.54 via `agentctl apply`). Run `agentctl doctor` to
verify links, expanded rule sizes, workspace skill prefixes, and hook configuration.

### Share a workspace

[Share a reviewed snapshot](../skills/references/workspace-setup.md#share-a-workspace) through a private
remote. Team members then join with `agentctl workspace join <id> <remote>` and link checkouts with
`agentctl workspace link <id> <path>`.

### Optional pieces

- **Overview board.** You can build an Obsidian Base, a Kanban view over the work notes' properties,
  to see all workspaces at once. This repository does not ship one. Without it, agents read the work
  notes directly. The `obsidian-markdown` and `obsidian-bases` skills help you build one. Install
  them separately.
- **Formatting and writing checks.** Add them to the workspace repository when you need them.
