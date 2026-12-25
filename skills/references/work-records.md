# Work records

Read this before creating, placing, updating or moving a work item, project, receipt or other record.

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
   Lasting decisions go where [accepted decisions](context-routing.md#accepted-decisions) says.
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
| Same outcome                              | **Continue:** resume that record under [resume and hand off](saving-and-resuming.md#resume-and-hand-off); create nothing. Reopen a completed record only when the request extends its accepted outcome.                                                             | No            |
| Related, different outcome                | **Link:** set `related: [<id>]` on the new record. Before planning, read the related record’s accepted decisions, sources and [resumption evidence](saving-and-resuming.md#resumption-evidence). Add the reverse link only if you own the old record.               | No            |
| New work replaces the old                 | **Supersede:** ask first. Set `supersedes` on the new record. Close the old record with a link to its replacement. Follow the legacy owner format where applicable. Carry open questions into the replacement record, or the owner thread for legacy unshared work. | Yes           |
| Same area, no shared outcome or decisions | **Independent:** proceed normally.                                                                                                                                                                                                                                  | No            |

3. State the result in one line before continuing, for example "Related work: continuing
   `auth-refresh`" or "Related work: none found". When it is unclear whether two requests share an
   outcome, ask. Follow [resumption and takeover rules](saving-and-resuming.md#resume-and-hand-off).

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
  evidence/    # only what cannot be looked up or run again
```

Create folders as needed. Save a file in `review/` only when the skill in use names one or the user
asks for one. Otherwise answer in chat. An optional board can read the canonical index.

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
with `done` or `dropped` and add a Closure line with the date, evidence and approver. Then save lessons under
[preserve reusable project knowledge](saving-and-resuming.md#preserve-reusable-project-knowledge).
For a work item with a ledger, link its owning contract and plan from the index. Keep criteria and
scope in their current authority.

Read progress, next actions, blockers, update times, commits, pull requests, CI results, thread
activity and work lists from their owning systems. When a work item has a ledger, start a status
answer from `ledger/progress.json` and follow
[workstream ledger](../workstream-ledger/SKILL.md#answer-status-questions). For open questions, use
[resumption evidence](saving-and-resuming.md#resumption-evidence). Use [recall](../recall/SKILL.md)
when evidence is missing.

#### Evidence

Put each check and its result in the commit message or work record. Save a file in
`evidence/<yyyymmdd>-<slug>/` only for what cannot be looked up or run again, such as outside system
behavior: what was checked, version, result and date. No patches, copies, routine logs or uncited
screenshots.

Missions, workstream-ledger, egm, [workspace verification](workspace-verification.md) and shared
receipts that others rely on keep their own files. Put raw captures in the ignored `raw/` folder and
prune them at closure unless a review or recovery needs them.

Commit when adding a decision, review artifact, evidence, source or closure. Legacy owners in
`agent/state.md` or indexes with progress fields remain valid and keep their old fields until
converted. Use the new contract for new records. Convert a legacy record the next time its owner
edits it: move intent, done-when and sources to `index.md`, save lasting decisions under
[accepted decisions](context-routing.md#accepted-decisions), and delete `agent/state.md`.

## Record authority and promotion

Read the current note immediately before writing. Each agent updates only its owned work in the
selected workspace.

If a workspace uses a board, reconcile manual status edits against evidence and permissions under
[resume and handoff](saving-and-resuming.md#resume-and-hand-off). A card drag grants no authority.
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
authorization in [commit local context changes](saving-and-resuming.md#commit-local-context-changes). Completed,
verified documents follow the global local-commit policy and [commit](../commit/SKILL.md).

Private workspaces under `$AGENT_HOME/workspaces/` and `$AGENT_HOME/local/` are local working data and stays outside any public repository; this describes scope, not enforced filesystem isolation. Local storage does not imply local inference, and retrieved content may reach the configured model provider. Obsidian and other viewers are optional. This adds no sync or backup service.
