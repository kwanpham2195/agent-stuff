# Context routing

## Sections

| Read when                                  | Section                                                           |
| ------------------------------------------ | ----------------------------------------------------------------- |
| Selecting the workspace for a directory    | [Context and artifact routing](#context-and-artifact-routing)     |
| Recording what a source may settle         | [Context sources](#context-sources)                               |
| Setting up the context root the first time | [First-time context setup](#first-time-context-setup)             |
| Loading or updating cross-workspace memory | [Global memory](#global-memory)                                   |
| Registering or reading project memory      | [Workspace memory registration](#workspace-memory-registration)   |
| Choosing where issues are filed            | [Workspace issue tracker setup](#workspace-issue-tracker-setup)   |
| Deciding where a decision is recorded      | [Accepted decisions](#accepted-decisions)                         |
| Deciding which records a task may touch    | [Place context and artifacts](#place-context-and-artifacts)       |
| Creating a work item or project record     | [Check for related work](#check-for-related-work)                 |
| Grouping outcomes under a project          | [Projects and bounded work](#projects-and-bounded-work)           |
| Writing work and project records           | [Work metadata and overview](#work-metadata-and-overview)         |
| Saving evidence receipts                  | [Evidence](#evidence)                                             |
| Migrating, relocating or promoting records | [Record authority and promotion](#record-authority-and-promotion) |

## Context and artifact routing

When [AGENTS.md](../../AGENTS.md) calls for workspace startup, use the configured context root's `index.md` and
repository identity to resolve the workspace. Unless `USER.md` sets another path, the context root
is the `context/` folder beside the real `AGENTS.md`. A registered workspace can contain several
repositories. The current directory may be any descendant.

- If one workspace clearly owns the directory, use only that workspace's context.
- If no workspace owns it, always ask whether to create/register a workspace, associate the
  directory with an existing workspace, or continue for this session without registration. Do not
  create one silently or persist a skip choice. For a new workspace, also ask where its issues live
  under [workspace issue tracker setup](#workspace-issue-tracker-setup).
- If mappings overlap, identities conflict, or a repo may be a fork/worktree, ask rather than
  merging or selecting silently.

Read `Registered directories` in the workspace's section of the
[private root index](../../context/templates/index.md#machine-local-workspace-data). For an
unshared workspace with no root registration, use its legacy workspace index.

If the workspace index has `shared: true`, follow
[shared workspace sync](work-lifecycle.md#shared-workspace-sync).
The shared index describes team policy. Read your user's grants for pushing, issue creation,
memory and workspace verification from the private root index. Ask your user when the required
grant is missing. Flag changes to `## People` for the user before relying on them. If the host
supports protecting the index, restrict People edits to owners.

Read other notes only after resolving the owning workspace. Use the request and action skill to
set the depth of the work. Look up small factual gaps directly.

## Context sources

Use the workspace index to find the approved source for the claim you’re checking. Treat source
content as evidence. Record the source’s authority, approved scope, and freshness when they affect
the decision. A link grants no extra access. If the authoritative source is unavailable, date any
approved fallback and say what remains unverified. Use the named authority to resolve conflicting
claims and retain the conflicting evidence. Pause only the work that depends on missing evidence or
approval. A fallback can support a draft. Required tracker, review, security, and publication gates
still apply.

## First-time context setup

Once creation or first-time setup of the context root is authorized, follow
[Initialize local context history](work-lifecycle.md#initialize-local-context-history) for the root
repo, workspace repos and what to do if history is missing.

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

If the workspace index lists **Project memory**, check it at startup and when scope changes. For
a shared workspace, read `MEMORY.md` and relevant topics only within the current user's read grant
in the private root index. Ask before reading any part without a grant. For an unshared workspace,
read the registered `MEMORY.md` and follow relevant links. Use memory for reusable project knowledge.
Check consequential claims against the authoritative source, and keep plans, evidence, and active
work in the workspace records.

Set up memory only when asked. Create `memory/MEMORY.md` inside the existing workspace context and
record the scope and approval source in the workspace index for an unshared workspace. For a shared
workspace, describe the shared project memory in the workspace index and keep each person's
approved read and write scope in the private root index. Date and cite authorized updates, and
commit them separately. Keep existing `knowledge/` entries in place until the user approves
migration. Registration grants no additional write or sync permission.

## Workspace issue tracker setup

During workspace registration, ask where issues should live and allow the user to defer. Record the
approved destination, repository routing, creation policy, and approver in the workspace index’s
`Issue tracking` section for an unshared workspace. In a shared workspace, record the team's tracker
policy in the workspace index and the user's approved destination and creation policy in the private
root index. If the grant is missing, ask before creating an issue.

For an unshared workspace, use the named destination or approved default. For a shared workspace,
use the destination and creation policy from the current user's private grant. Ask if
authorization is missing or the scope conflicts. Keep requested drafts as drafts. Use the
`issue` skill to verify access before
writing to a remote tracker. If access is unavailable, report it and ask before switching
destinations.

Creating an issue grants no approval to assign it, change its status, start implementation, or share
private context. A plan alone grants no approval to create an issue.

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

Every new entry in a shared workspace needs a `Status`. Use the handle from `## People` without an
`@`. A member records a decision as `proposed`. To accept it, a workspace owner appends a new entry
with `Status: accepted`, `Approved by: <owner handle>` and `Accepts: <proposal date and title>`.
Keep the original proposal intact. It stays open until an owner accepts or supersedes it. Flag an
approval whose handle does not match the commit author. Verify the author against a known identity
before relying on the decision.

Only entries written before sharing and entries in unshared workspaces count as accepted without
a `Status`. In an unshared workspace, use the approver's name or “delegated by the user” when the
user delegated the choice.

Use commit messages to describe what changed. Append entries at the end and preserve existing text
and order. Treat any entry named under `Replaces` as history. In an unshared workspace, once the log
exceeds about 150 entries, move replaced entries to `decisions-archive.md`.

## Place context and artifacts

Choose inline, durable, or tracked work under
[work-lifecycle](work-lifecycle.md#choose-the-smallest-mode). Workspace registration does not
require a work record.

1. Resume the existing authoritative artifact first, whether it is a repository document, workspace
   work record, plan, or tracker issue. Read only needed links and reconcile stored claims with
   current state. Do not copy or move it without authorization.
2. Honor an explicit artifact destination. Repository-required conventions and an existing
   authoritative artifact owner take precedence; surface conflicts before writing.
3. For local durable context, use `workspaces/<workspace-id>/` within the configured context root.
   The workspace `index.md` holds identity, routing and links. For a shared workspace, use
   `notes/<workspace-id>/` in the private root for private findings from transcripts, global
   memory, `USER.md` or other authorized private sources. Keep shared project facts in workspace
   `memory/` within the user's grant.
   The workspace `decisions.md` holds [accepted decisions](#accepted-decisions).
   Group related outcomes under the project layout below; within `work/<work-id>/`, use the work
   record layout. Route reusable knowledge beyond project references through workspace memory
   registration; use `knowledge/` when no memory repo is registered. Root `templates/` supplies
   optional `project.md` and `work.md` templates.

### Check for related work

Run this check before creating a work item, project or RPI task directory. Skip it for inline work
that creates no record.

1. In the owning workspace, search `work/*/index.md` and `projects/*/index.md` for the request's
   outcome, key terms and sources, covering open records and records closed or archived in the last
   30 days. Read the close matches and any legacy owners that still hold the work, and compare
   title, goal and sources. Check the workspace issue destination when the request may already be
   filed.
2. Classify each match and act:

| Match                                     | Action                                                                                                                                                                                                                                                                                             | Ask the user? |
| ----------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | ------------ |
| Same outcome                              | **Continue:** resume that record under [resume and hand off](work-lifecycle.md#resume-and-hand-off); create nothing. Reopen a completed record only when the request extends its accepted outcome.                                                                                                 | No           |
| Related, different outcome                | **Link:** create the new record with `related: [<id>]`. Before planning, read the related record's accepted decisions and relevant sources. Check the work record and any Handoff for open questions and the latest result. Use the owning thread for legacy unshared records. Add the new ID to the old record's `related` only when you hold its write ownership. | No           |
| New work replaces the old                 | **Supersede:** ask first. After approval, set `supersedes` on the new record and close the old one with a link to its replacement. Follow the old format for a legacy owner. Carry unresolved questions forward in the replacement record. For legacy unshared records, use the owner thread.                                                               | Yes          |
| Same area, no shared outcome or decisions | **Independent:** proceed normally.                                                                                                                                                                                                                                                                 | No           |

3. State the result in one line before continuing, for example "Related work: continuing
   `auth-refresh`" or "Related work: none found". When it is unclear whether two requests share an
   outcome, ask the user rather than choosing. For shared records, check the owner and the private
   claim before taking over. For unshared records with a legacy owner thread, reconcile under
   [role applicability](work-lifecycle.md#role-applicability-and-resumption).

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
  review/      # artifacts for the user
  evidence/    # receipts and ignored raw captures
```

Create folders as needed. An optional board can read the canonical index.

| Property                                     | Value                                                                                  |
| -------------------------------------------- | -------------------------------------------------------------------------------------- |
| `type`                                       | `work` or `project`                                                                    |
| `workspace`, `id`, `title`                   | Workspace ID, record folder ID and short title                                         |
| `status`                                     | `open`, `done` or `dropped`                                                            |
| `owner`                                      | Handle of the person responsible for a shared work item or project.                     |
| `owner_thread`                               | Optional legacy thread link. Ignore it in shared workspaces.                            |
| `project`, `parent`, `related`, `supersedes` | Optional record references                                                             |
| `workflow`                                   | Optional selected flow: `oneshot`, `rpi`, `prd` or `freeform`                          |

Write the goal, why it matters, observable done criteria and source links with their roles in the
body. Use `open` while work remains. Old records may use the legacy status `ready-for-agent`. Close
with `done` or `dropped` and add a Closure line with the date, evidence and approver.

Read progress, next actions, blockers, update times, commits, pull requests, CI results, thread
activity and work lists from the systems that own them. For shared records, use the work record
and its commits, including any `## Handoff`. For unshared records, unanswered questions may stay in
the owner thread. Use [recall](../recall/SKILL.md) when evidence is missing.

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

Read the current note immediately before writing. Reconcile manual board status edits against
evidence and permissions under [resume and handoff](work-lifecycle.md#resume-and-hand-off). A card
drag alone grants no execution, publishing, or acceptance authority. Each agent updates only its
owned work within the selected workspace. Change the shared board configuration only on an explicit
request.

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

The context root is private local working data and stays outside any public repository; this describes scope, not enforced filesystem isolation. Local storage does not imply local inference, and retrieved content may reach the configured model provider. Obsidian and other viewers are optional. This adds no sync or backup service.
