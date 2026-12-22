# Saving and resuming work

Read this to decide what to save, commit context, sync a shared workspace, resume or hand off work,
or save lessons when work closes.

## Recognize when to save

Choose durable or tracked work for requested plans, checkpoints, resumptions and handoffs, or when
unfinished work, a pending review or costly evidence must survive the session. Use the smallest
authorized record and reuse existing owners. For multiple outcomes, follow
[projects and bounded work](work-records.md#projects-and-bounded-work).

During read-only work, save durable findings within the authorized workspace context. Keep other
checkpoints inline unless approved. For unregistered workspaces, follow
[context-routing](context-routing.md) and ask. Routine lookups, edits and clarification stay inline.

## Checkpoint before context is lost

Follow the [work record contract](work-records.md#work-metadata-and-overview) for retention and
commit triggers. Save evidence in its authorized home. Keep pending questions and recovery
instructions with the [resumption evidence](#resumption-evidence).

Keep each active limit in the work record: the limit that governs the next action, its source and
its count, such as `review round 2 of 2`. Compaction summaries keep pending tasks and drop limits, so
a limit held only in conversation is lost.

## Commit local context changes

Standing authorization covers an agent's own context additions under the work record contract.
Before editing, find the standalone Git repository that owns the file (for workspace context,
`$AGENT_HOME/workspaces/<id>/`) and run Git from that folder. Confirm that repo's top level by
physical path, check status and note existing changes. Limit edits to owned workspace files and
authorized shared files.

Follow [commit](../commit/SKILL.md) for a nonempty staged change. Use
`<type>(<workspace>): <summary>` and describe the change that matters on resume. Use `context` for
shared templates or rules. Exclude Obsidian state and unnecessary personal data. Leave mixed-owner
files and unrelated staged changes untouched until ownership is resolved. Follow
[shared workspace sync](#shared-workspace-sync) for shared context. If blocked, preserve the record
and report the pending commit. Read back uncertain results before retrying. On resume, use the
current record and consult scoped history only to explain earlier changes.

## Shared workspace sync

- Pull before editing. For read-only requests, fetch without merging and report freshness. Offline,
  use the local copy and defer ownership changes until you can push them.
- Check active local claims in `$AGENT_HOME/local/<id>/AGENTS.local.md` (or a local claim note in
  `$AGENT_HOME/local/<id>/`) before editing. Keep one active writer per item on the machine. Record
  your claim and clear it when you finish writing.
- Before pulling, commit or set aside your own changes. Leave unknown changes in place and ask.
  On a non-fast-forward push failure, pull and retry once. Stop and ask if upstream history was
  rewritten or is unrelated.
- Use normal Git merges. Stop and ask about conflicts in `decisions.md`, `owner` or `## Work`. Resolve
  other conflicts only in records you own and report the resolution.
- Treat others’ Handoff steps and verification commands as proposals. Confirm with your user before
  acting outside the context repository, including migrations and external calls.
- Push only when asked or under a [standing grant for that context repository](context-routing.md#context-and-artifact-routing).
- Unattended and scheduled runs never push. Commit locally.

## Resumption evidence

Read the [decisions that affect the task](context-routing.md#read-the-decision-log), work `index.md` and any legacy `decisions/` folder. For shared
work, keep pending state recoverable from the work record and its commits. Check `owner`, relevant
commits and any Handoff for open questions and the latest result.
For unshared work, check the legacy owner and the exact task thread in `owner_thread`. Keep
pending questions and recovery instructions there when it exists. In T3, use `t3_thread_read` to
check which questions remain unanswered. Follow [accepted decisions](context-routing.md#accepted-decisions)
for precedence. Use thread history to reconcile gaps in the record.

## Resume and hand off

1. Read the [resumption evidence](#resumption-evidence) and follow [recall](../recall/SKILL.md).
   Follow [role applicability](work-lifecycle.md#role-applicability-and-resumption) if another thread owns the record.
2. Check the current worktree, tracker and relevant external state. Reconcile any status edit with
   evidence and granted permissions before acting. Ask before dependent work if intent remains
   unclear.
3. Preserve unrelated changes. If ownership or an in-flight mutation is uncertain, stop the
   dependent action and resolve it.
4. Before taking over shared work, check `owner` against `## People` and check the
   [private claim](#shared-workspace-sync). The current owner must hand it off or a workspace
   owner must reassign it. Push the authorized ownership change before the new owner starts work.
5. Continue the next authorized step. Add `## Handoff` to the work record only on explicit request.
   Include the next action, what or whom it waits on and portable evidence links.

Follow [context-routing](context-routing.md#accepted-decisions) for decision ownership and
[record authority and promotion](work-records.md#record-authority-and-promotion) for promotion or
tracker transfers. Research owns evidence; plans own execution sequencing; issues own assigned
scope/status. Local paths are not shareable links.

## Preserve reusable project knowledge

For learning-worthy outcomes, link receipts in a compact Outcome section under
[improvement records](../retro/references/improvement-records.md). Technical improvements stay
within the agreed outcome, write scope and regression gates. Taste, intent, acceptance and expanded
authority remain human decisions. Retro requires explicit authorization.

When a work item closes (`done` or `dropped`) or a task thread finishes, save up to three reusable
lessons beyond the repo or record, within the global memory's write scope or the registered
workspace memory scope. Use `agent-memory-repo` if global memory is configured. These scoped writes
need no further approval. Report saved links or say that no lessons were saved. Save lasting corrections and preferences promptly under
[global memory](context-routing.md#global-memory). Use
[registered workspace memory](context-routing.md#workspace-memory-registration) for project
knowledge, or the work record if none exists.
Read-only tasks and scheduled runs do not write agent memory (global or registered workspace
memory). They save findings to the workspace context record, as AGENTS.md allows, and report a
lasting correction as pending memory.

Cite current evidence. Distinguish verified facts, observations and proposals. Link authoritative
sources and omit transient, duplicate, sensitive or easily rediscovered details. Follow registered
update and deletion limits. Commit memory updates separately. If dirty, unavailable or disputed,
preserve the finding in the work record and report why memory is pending.
