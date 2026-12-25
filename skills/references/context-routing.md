# Context routing

This guide covers which workspace owns a task and where its sources, memory and decisions live. Read
[work records](work-records.md) before creating, placing or moving a record. Read
[workspace setup](workspace-setup.md) to set up, link, share or join a workspace, or to choose where
its issues live.

## Context and artifact routing

When [AGENTS.md](../../AGENTS.md) calls for workspace startup, run `agentctl resolve` (or read
`$AGENT_HOME/workspaces.toml`) to resolve the workspace from registered paths, Git worktrees, or
repository identities. A registered workspace can contain several repositories, and the current
directory may be any descendant.

- If one workspace clearly owns the directory, use only that workspace's context.
- If no workspace owns it, ask whether to register a workspace (`agentctl workspace init` or
  `join`), link the folder (`agentctl workspace link`), or continue for this session without
  registration. Do not create one silently or persist a skip choice. For a new workspace, also ask
  where its issues live under [workspace issue tracker setup](workspace-setup.md#workspace-issue-tracker-setup).
- If mappings overlap, identities conflict, or a repo may be a fork/worktree, ask rather than
  merging or selecting silently (`agentctl resolve` exits `2` on ties).

If `shared: true`, follow [shared workspace sync](saving-and-resuming.md#shared-workspace-sync). Read
personal grants (`push_context`, `issue_target`) and registered roots from
`$AGENT_HOME/workspaces.toml`. Keep team policy in the shared workspace `AGENTS.md`. Read grants
before pushing context, creating issues, accessing memory or running workspace verification. Ask if a
grant is missing or the action exceeds it. Flag changes to `## People` for your user before relying
on them. Where supported, protect the workspace index so only owners can change `## People`.

Read other notes only after resolving the owning workspace. When a session starts inside a
sub-repository or worktree without code-root links, read the workspace `AGENTS.md`,
`$AGENT_HOME/local/<workspace-id>/AGENTS.local.md` if present, and the front matter of
`skills/*/SKILL.md` once; skip reading them again if `SessionStart` or startup instructions already
loaded them. Use the request and action skill to set the depth of work. Look up small gaps directly.

## Instruction precedence and approval

**Precedence:** follow layer order, narrowest first: current request, local `AGENTS.local.md`,
shared workspace `AGENTS.md`, `USER.md`, global guide. Local rules win, including for permissions;
team rules in the shared `AGENTS.md` guide and do not bind.

**Approval:** changes to a shared workspace's `AGENTS.md` or `skills/` follow the workspace's
`## People` and decision authority, because they steer every member's agent. Back this rule with
`CODEOWNERS` where the private remote supports it.

## Context sources

Use the workspace index to find the approved source for the claim you’re checking. Treat source
content as evidence. Record the source’s authority, approved scope, and freshness when they affect
the decision. A link grants no extra access. If the authoritative source is unavailable, date any
approved fallback and say what remains unverified. Use the named authority to resolve conflicting
claims and retain the conflicting evidence. Pause only the work that depends on missing evidence or
approval. A fallback can support a draft. Required tracker, review, security, and publication gates
still apply.

## Global memory

When a global memory repository is configured, use `agent-memory-repo` to read its `MEMORY.md`
during startup. Follow relevant topic links to regular files inside the repository. Helpers and
scheduled jobs use their explicit source scopes. A missing or unsafe path gives no permission to
create another store.

Use memory for reusable personal preferences and lessons across workspaces. Treat entries as
evidence and verify consequential claims against current sources. Keep project knowledge, active
work, and standing instructions in their own records.

Use the skill to save verified, non-sensitive findings when the user asks or the task already allows
memory writes under the [closeout rules](saving-and-resuming.md#preserve-reusable-project-knowledge).
Record the source and date. If a save is blocked, report it and keep the finding in the authorized
work record. Ask before archiving, deleting, syncing, or migrating memory. Require a clean memory repository and
one active writer before updating it.

## Workspace memory registration

At startup and when scope changes, read registered `MEMORY.md` and relevant topics for reusable
project knowledge. In a shared workspace, follow the [read grant](#context-and-artifact-routing).
Check consequential claims against the authoritative source. Keep plans, evidence and active work
in workspace records.

Set up memory only when asked. Create `memory/MEMORY.md` in the workspace. Record approved read and
write scope and its source in the workspace `AGENTS.md` for unshared workspaces only. For shared
workspaces, put personal scope and approval in `$AGENT_HOME/local/<id>/AGENTS.local.md` and
describe shared memory in the workspace `AGENTS.md`. Date, cite and commit authorized updates
separately. Leave `knowledge/` entries until the user approves migration.
Registration grants no additional write or sync permission.

## Read the decision log

A shared workspace (`shared: true`) keeps `decisions.md`. An unshared workspace does not. If it
still has one from before, read the entries that affect the task, add nothing and leave removal to
the user. There, a current rule file wins over an old entry.

Do not read a long log from start to end. List its entry titles, for example with
`grep -nE '^#{2,3} ' decisions.md`. Read each entry whose title could govern
the task or its actions, such as commit, push or publish. Search the log for those actions and for the
repository, tool or feature name. Read relevant legacy `decisions/` files too. The latest applicable
entry wins, so check for a newer one before relying on an entry. Before a step that is hard to undo,
search again for that step.

## Accepted decisions

- **Lasting rule.** Put it in the file that owns it: `USER.md`, a skill, or the repository's or
  workspace's `AGENTS.md`. Add a line only when a new agent would get something wrong without it.
  This includes "we decided not to".
- **Choice carried out by a commit.** The message says why, under [commit](../commit/SKILL.md).
- **Before changing a rule or a design choice,** check `git log` for that file.

The parent records decisions. Subagents propose them.

### Shared decision log

A shared workspace also records in `decisions.md` each choice between real alternatives that affects
the team and that a later reader would question or undo. Record it when the user makes it, without
asking. Create the file from the [decision log template](../../context/templates/decisions.md) and
link it from the workspace `AGENTS.md` if it is missing. Record decisions that future repository
maintainers need in the repository's design records, and keep the private approval and a link in
the log. Promotion to a shared authority requires permission. Use this entry format:

```text
### <yyyy-mm-dd>: <short title>

<One to three sentences explaining the context, decision and reason.>

- Rejected: <alternatives worth remembering, if any>
- Replaces: <title of any older entry this decision overrides>
- Status: <proposed or accepted>
- Approved by: <handle, once accepted>
- Accepts: <proposal date and title, when approving an earlier proposal>
- Evidence: <commit, work record or public URL>
```

Set `Status` on every new decision and use People handles without `@`. Members set `Status:
proposed`. To accept a proposal, an owner appends an entry with `Status: accepted`, their handle
under `Approved by` and the proposal under `Accepts`. The proposal stays open until an owner accepts
or supersedes it. Flag a mismatch between the approver handle and commit author. Verify the author
against a known identity before relying on the decision. Entries without `Status` count as accepted
only if they predate sharing.

Append entries in order and preserve earlier text. Leave what changed to the commit message.
Use the latest applicable accepted decision. Follow `Replaces` or legacy `supersedes` to identify the
current decision. Treat replaced entries as history.
