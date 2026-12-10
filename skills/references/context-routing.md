# Context routing

## Sections

| Read when                                  | Section                                                                 |
| ------------------------------------------ | ----------------------------------------------------------------------- |
| Selecting the workspace for a directory    | [Context and artifact routing](#context-and-artifact-routing)           |
| Linking workspace rules and skills         | [Workspace instructions and skills](#workspace-instructions-and-skills) |
| Recording what a source may settle         | [Context sources](#context-sources)                                     |
| Setting up workspace context history       | [First-time context setup](#first-time-context-setup)                   |
| Loading or updating cross-workspace memory | [Global memory](#global-memory)                                         |
| Registering or reading project memory      | [Workspace memory registration](#workspace-memory-registration)         |
| Choosing where issues are filed            | [Workspace issue tracker setup](#workspace-issue-tracker-setup)         |
| Deciding where a decision is recorded      | [Accepted decisions](#accepted-decisions)                               |
| Deciding which records a task may touch    | [Place context and artifacts](#place-context-and-artifacts)             |
| Creating a work item or project record     | [Check for related work](#check-for-related-work)                       |
| Grouping outcomes under a project          | [Projects and bounded work](#projects-and-bounded-work)                 |
| Writing work and project records           | [Work metadata and overview](#work-metadata-and-overview)               |
| Saving evidence receipts                   | [Evidence](#evidence)                                                   |
| Migrating, relocating or promoting records | [Record authority and promotion](#record-authority-and-promotion)       |

## Context and artifact routing

When [AGENTS.md](../../AGENTS.md) calls for workspace startup, run `agentctl resolve` (or read
`$AGENT_HOME/workspaces.toml`) to resolve the workspace from registered paths, Git worktrees, or
repository identities. A registered workspace can contain several repositories, and the current
directory may be any descendant.

- If one workspace clearly owns the directory, use only that workspace's context.
- If no workspace owns it, ask whether to register a workspace (`agentctl workspace init` or
  `join`), link the folder (`agentctl workspace link`), or continue for this session without
  registration. Do not create one silently or persist a skip choice. For a new workspace, also ask
  where its issues live under [workspace issue tracker setup](#workspace-issue-tracker-setup).
- If mappings overlap, identities conflict, or a repo may be a fork/worktree, ask rather than
  merging or selecting silently (`agentctl resolve` exits `2` on ties).

If `shared: true`, follow [shared workspace sync](work-lifecycle.md#shared-workspace-sync). Read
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

## Workspace instructions and skills

A workspace may keep shared instructions in `$AGENT_HOME/workspaces/<id>/AGENTS.md` and shared skills
in `$AGENT_HOME/workspaces/<id>/skills/<id>-<name>/SKILL.md`. Prefix every workspace skill folder
with `<id>-` so it cannot shadow a global skill. Personal rules for that workspace live in
`$AGENT_HOME/local/<id>/AGENTS.local.md` and never enter shared repositories.

Run `agentctl workspace link <id> <code root>` and `agentctl apply` (see
[Link workspace instructions](work-lifecycle.md#link-workspace-instructions)) to project these files
into a code root:

- `AGENTS.md` and `CLAUDE.md` link to `workspaces/<id>/AGENTS.md` when not tracked by Git.
- When a Git code root tracks `AGENTS.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and links `GEMINI.md` when `antigravity` is enabled.
- When a Git code root tracks `CLAUDE.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and writes a digest-checked `.claude/rules/<id>.md` when `claude` is enabled.
- `AGENTS.local.md` and `CLAUDE.local.md` link to `$AGENT_HOME/local/<id>/AGENTS.local.md`
  whenever that file exists and the destination is not tracked (`AGENTS.md` ends with
  `@[local rules](AGENTS.local.md)`).
- `.agents/workspace` links to `workspaces/<id>/`.
- `.claude/skills/<id>-<name>` links to each workspace skill; `.agents/skills/<id>-<name>` holds a
  digest-tracked copy refreshed by `agentctl apply` and workspace Git hooks.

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

## First-time context setup

Once workspace creation is authorized, follow
[Initialize local context history](work-lifecycle.md#initialize-local-context-history) to initialize
`$AGENT_HOME/workspaces/<id>/`, record it in `$AGENT_HOME/workspaces.toml`, install Git hooks, and
handle missing history.

## Global memory

When a global memory repository is configured, use `agent-memory-repo` to read its `MEMORY.md`
during startup. Follow relevant topic links to regular files inside the repository. Helpers and
scheduled jobs use their explicit source scopes. A missing or unsafe path gives no permission to
create another store.

Use memory for reusable personal preferences and lessons across workspaces. Treat entries as
evidence and verify consequential claims against current sources. Keep project knowledge, active
work, and standing instructions in their own records.

Use the skill to save verified, non-sensitive findings when the user asks or the task already allows
memory writes under the [closeout rules](work-lifecycle.md#preserve-reusable-project-knowledge).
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

## Workspace issue tracker setup

During registration, ask where issues should live. The user may defer. For an unshared workspace,
record the approved destination, repository routing, creation policy and approver under
`Issue tracking` in the workspace `AGENTS.md`. For a shared workspace, record team tracker policy
there, the user's `issue_target` grant in `$AGENT_HOME/workspaces.toml`, and personal creation
policy in `$AGENT_HOME/local/<id>/AGENTS.local.md`.

Before creating an issue, resolve the workspace or repository scope. Use the requested destination
or approved default. If the default is missing or deferred, follow the setup above. In shared
workspaces, use the destination and creation policy in the private grant. Ask if the request
conflicts with the grant, scope is ambiguous or authorization is missing. Keep requested drafts
as drafts and honor required draft review. Use the `issue` skill to verify remote access. If access
is unavailable, report it and ask before switching destinations.

Drafting grants no approval to publish. Neither drafting nor creating an issue authorizes
assignment, status changes, implementation or sharing private context. A plan alone grants no
approval to create an issue.

## Accepted decisions

Record the user’s decision in the workspace’s `decisions.md` when the user makes it, without
asking, if all three conditions hold:

1. The decision will still apply after the task ends.
2. A future reader would otherwise question, revisit or undo it.
3. The user chose between real alternatives.

Use the workspace log for new entries. Read relevant legacy `decisions/` files when they exist.
Record decisions that future repository maintainers need in the repository’s design records.
Keep the private approval and a link in the workspace log. Record preferences that apply to every
workspace in [global memory](#global-memory). Promotion to a shared authority requires permission.

The parent records decisions. Subagents propose them. Use this entry format:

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

Set `Status` on every new shared decision and use People handles without `@`. Members set `Status:
proposed`. To accept a proposal, an owner appends an entry with `Status: accepted`, their handle
under `Approved by` and the proposal under `Accepts`. The proposal stays open until an owner accepts
or supersedes it. Flag a mismatch between the approver handle and commit author. Verify the author
against a known identity before relying on the decision.

Entries without `Status` count as accepted only if they predate sharing or belong to an unshared
workspace. In unshared workspaces, name the approver or use “delegated by the user” when applicable.

Append entries in order and preserve earlier text. Leave what changed to the commit message.
Use the latest applicable accepted decision. Follow `Replaces` or legacy `supersedes` to identify the
current decision. Treat replaced entries as history.
In an unshared workspace, once the log exceeds about 150 entries, move replaced entries to
`decisions-archive.md`.

## Place context and artifacts

Choose inline, durable, or tracked work under
[work-lifecycle](work-lifecycle.md#choose-the-smallest-mode). Workspace registration does not
require a work record.

1. Resume the existing authoritative artifact first, whether it is a repository document, workspace
   work record, plan, or tracker issue. Read only needed links and reconcile stored claims with
   current state. Do not copy or move it without authorization.
2. Honor an explicit artifact destination. Repository-required conventions and an existing
   authoritative artifact owner take precedence; surface conflicts before writing.
3. For local durable context, use `$AGENT_HOME/workspaces/<workspace-id>/`.
   Keep identity, routing and links in the workspace `AGENTS.md`. Put rules for working on a
   repository's code in its `AGENTS.md` with [agents-md](../agents-md/SKILL.md). In shared
   workspaces, keep personal memory and findings from authorized private sources in
   `$AGENT_HOME/local/<workspace-id>/`.
   Private sources include transcripts, global memory, `USER.md` and other workspaces. Save shared
   project knowledge in workspace `memory/` within the user's grant.
   The workspace `decisions.md` holds [accepted decisions](#accepted-decisions).
   Group related outcomes under the project layout below; within `work/<work-id>/`, use the work
   record layout. Route reusable knowledge beyond project references through workspace memory
   registration; use `knowledge/` when no memory repo is registered. `$AGENT_HOME/context/templates/`
   supplies optional `project.md` and `work.md` templates.

### Check for related work

Run this check before creating a work item, project or RPI task directory. Skip it for inline work
that creates no record.

1. In the owning workspace, search `work/*/index.md` and `projects/*/index.md` for the request's
   outcome, key terms and sources, covering open records and records closed or archived in the last
   30 days. Read the close matches and any legacy owners that still hold the work, and compare
   title, goal and sources. Check the workspace issue destination when the request may already be
   filed.
2. Classify each match and act:

| Match                                     | Action                                                                                                                                                                                                                                                              | Ask the user? |
| ----------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------- |
| Same outcome                              | **Continue:** resume that record under [resume and hand off](work-lifecycle.md#resume-and-hand-off); create nothing. Reopen a completed record only when the request extends its accepted outcome.                                                                  | No            |
| Related, different outcome                | **Link:** set `related: [<id>]` on the new record. Before planning, read the related record’s accepted decisions, sources and [resumption evidence](work-lifecycle.md#resumption-evidence). Add the reverse link only if you own the old record.                    | No            |
| New work replaces the old                 | **Supersede:** ask first. Set `supersedes` on the new record. Close the old record with a link to its replacement. Follow the legacy owner format where applicable. Carry open questions into the replacement record, or the owner thread for legacy unshared work. | Yes           |
| Same area, no shared outcome or decisions | **Independent:** proceed normally.                                                                                                                                                                                                                                  | No            |

3. State the result in one line before continuing, for example "Related work: continuing
   `auth-refresh`" or "Related work: none found". When it is unclear whether two requests share an
   outcome, ask. Follow [resumption and takeover rules](work-lifecycle.md#resume-and-hand-off).

This check reads one workspace and grants no cross-workspace access, takeover or archival authority.

### Projects and bounded work

A project is a long-lived goal delivered through multiple bounded work items, corresponding to a
Linear project or Jira epic. A work item owns one outcome, roughly one PR, decision or report.
Consolidation groups outcomes under a project; it does not merge separate outcomes into one work
item. Small independent work needs no project.

Each project follows the work record contract below with `type: project` in
`projects/<project-id>/index.md`. A project is distinct from a T3 project, which identifies a launch
checkout.

Set `project` on child work and `parent` on sub-issues. Resolve both in the same workspace. A parent
belongs to the same project, and ancestry cannot form a cycle. Use a grouped view to list children.
These links grant no dispatch or ownership authority.

### Work metadata and overview

```text
work/<yyyymmdd>-<slug>/
  index.md     # properties, intent, sources and closure
  ledger/      # optional workstream records, under workstream-ledger
  review/      # artifacts for the user
  evidence/    # receipts and ignored raw captures
```

Create folders as needed. An optional board can read the canonical index.

| Property                                     | Value                                                                                              |
| -------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| `type`                                       | `work` or `project`                                                                                |
| `workspace`, `id`, `title`                   | Workspace ID, record folder ID and short title                                                     |
| `status`                                     | `open`, `done` or `dropped`                                                                        |
| `owner`                                      | Handle of the person responsible for a shared work item or project.                                |
| `owner_thread`                               | Optional exact task thread link for unshared work. Ignore it in shared workspaces.                 |
| `job`                                        | Optional job ID for a scheduled record. Use it in place of `owner_thread` when there is no thread. |
| `project`, `parent`, `related`, `supersedes` | Optional record references                                                                         |
| `workflow`                                   | Optional selected flow: `oneshot`, `rpi`, `prd` or `freeform`                                      |

Write the goal, why it matters, observable done criteria and source links with their roles in the
body. Use `open` while work remains. Old records may use the legacy status `ready-for-agent`. Close
with `done` or `dropped` and add a Closure line with the date, evidence and approver.
For a work item with a ledger, link its owning contract and plan from the index. Keep criteria and
scope in their current authority.

Read progress, next actions, blockers, update times, commits, pull requests, CI results, thread
activity and work lists from their owning systems. When a work item has a ledger, start a status
answer from `ledger/progress.json` and follow
[workstream ledger](../workstream-ledger/SKILL.md#answer-status-questions). For open questions, use
[resumption evidence](work-lifecycle.md#resumption-evidence). Use [recall](../recall/SKILL.md)
when evidence is missing.

#### Evidence

Save a small Markdown or JSON receipt per claim in `evidence/<yyyymmdd>-<slug>/`. Include the check,
input revision or digest, result and time. When verification spans two or more repositories, record
the pinned revision bundle under [workspace verification](workspace-verification.md). Put logs and other raw captures in the Git-ignored `raw/`
below that folder. At closure, prune raw captures unless an open review or recovery still needs
them.

Commit when adding a decision, review artifact, receipt, source or closure. Legacy owners in
`agent/state.md` or indexes with progress fields remain valid and keep their old fields until
converted. Use the new contract for new records. Convert a legacy record the next time its owner
edits it: move intent, done-when and sources to `index.md`, add qualifying decisions to the
workspace `decisions.md`, and delete `agent/state.md`.

### Record authority and promotion

Read the current note immediately before writing. Each agent updates only its owned work in the
selected workspace.

If a workspace uses a board, reconcile manual status edits against evidence and permissions under
[resume and handoff](work-lifecycle.md#resume-and-hand-off). A card drag grants no authority.
Change the shared board configuration only when asked.

Create only needed files. No mandatory separate PRD, design, plan, summary, or report. Keep one
authority per scope, acceptance criterion, decision, and plan. Internal execution details may
reference a reviewed plan's scope, phase order, criteria, and gates, but must not become a second
independently maintained plan. A workspace review list may link review artifacts without becoming
another authority.

Existing unmigrated records keep their current authority. Migrate only with explicit permission, and
never migrate another workspace automatically. Before migrating, check ownership, incoming links,
anchors and configured runtime outputs. Update all authorized consumers together and check that the
links resolve.

Some files keep their own homes: repository-required documents, local issues, registered memory and
mandatory runtime destinations. Link them from the work item. A runtime output binding owns its
report path: do not move or copy a report that is active, uncertain or required at that path, and
leave its receipts unchanged. A completed report may move only under the migration rules above,
after you check its consumers and recovery needs and record each old and new path with its content
hash. Folder separation grants neither access control nor publication permission.

If the selected store or artifact destination is inaccessible, report the blocker and next action;
do not duplicate durable state elsewhere. An interim inline response is allowed.

Reuse existing skill formats, permissions, review pauses, and handoff semantics. Developer-facing
artifacts retain repository-required homes. Use the repository's existing glossary, including
`CONTEXT.md` when it owns domain vocabulary. For warranted repository ADRs, read
[ADR format](adr-format.md); repository-specific rules take precedence. An accepted local PRD or
design draft may remain local. Promote it to a shared repository or tracker only with authorization;
then link the authoritative destination from the local entry and do not maintain an independent
duplicate. When a tracker takes ownership, link it from the local record and read scope and status
from the tracker. Publishing, attachment, assignment and status changes require authorization.
Policy promotion also requires authorization. Local context commits follow the standing
authorization in [work-lifecycle](work-lifecycle.md#commit-local-context-changes). Completed,
verified documents follow the global local-commit policy and [commit](../commit/SKILL.md).

Private workspaces under `$AGENT_HOME/workspaces/` and `$AGENT_HOME/local/` are local working data and stays outside any public repository; this describes scope, not enforced filesystem isolation. Local storage does not imply local inference, and retrieved content may reach the configured model provider. Obsidian and other viewers are optional. This adds no sync or backup service.
