---
name: issue
description: "Capture a user request or hand off scoped implementation work to a local workspace issue or an authorized configured remote tracker."
---

# Issue

## Choose mode and destination

- **Request intake:** preserve a new bug, idea, or request and clarify user intent using the body below.
- **Implementation handoff:** queue, split, or transfer agreed work. Follow [implementation-handoff](implementation-handoff.md); its technical body replaces the intake body.
- **Destination:** use local workspace storage, GitHub, or another configured tracker. User phrases such as `/issue local`, `/issue github`, `split plan into local issues`, and `promote local issues` select skill behavior. They are not commands to parse or execute.

First check whether the request is one issue or a project, under [projects and bounded work](../references/work-records.md#projects-and-bounded-work).

- **A long-lived goal with several outcomes that can be verified separately is a project.** It belongs in `projects/<project-id>/`, with bounded issues and work linked beneath it.
- **Reuse an existing project** and its tracker authority.
- **Keep outcomes separate.** Do not turn the umbrella goal into one oversized local issue or merge its child outcomes.
- **Creating a project needs permission** for its destination and scope. A project record grants no permission to implement or dispatch.

Before creating an issue, follow [workspace issue tracker setup](../references/workspace-setup.md#workspace-issue-tracker-setup)
for destination, scope and draft review. Once authorized, intake may create before follow-up
questions.

Use [issue writing standards](references/writing.md) for the title and content. Its GitHub API, types, and labels apply only to GitHub mode. Use the configured integration for another remote tracker. Local mode never runs tracker commands and requires no network, repository, plan, or work directory.

## Local issue record

Store a local issue at `workspaces/<workspace-id>/issues/<slug>.md` under the context root.

- **Slug:** a short lowercase hyphenated form of the title (`skeleton-get-status-api.md`).
- **ID:** generate a stable `id` for the frontmatter that will not collide. A UUID-derived value is sufficient.
- **No overwrites:** check that the destination does not exist, and never overwrite. On a collision, add a short suffix to the slug.
- **Workspace first:** a path-owned session must first have an authorized workspace association.

Use only metadata the issue needs:

```yaml
---
id: <stable-id>
title: <title>
type: bug | feature | example | task
status: open | started | done | dropped | promoted
priority: now | next | later
work: <link to the work item's index.md once started; keep an existing agent/state.md link until that record is converted>
workspace: <workspace-id>
affected_repositories: [<stable repository identities when known>]
dependencies: [<issue-id or URL>]
source_plan: <optional link>
source_design: <optional link>
external_url: <set after successful promotion>
---
```

- **Always required:** `title`, `type`, `status`, and workspace ownership.
- **Required when relevant:** affected repository identities and dependencies.
- **Do not invent** links, assignments, estimates, or fields. Omit an optional link you do not have.
- **`priority`:** set it only from the user's triage decision. Leave it out until the user sets one.

## Issue lifecycle

A local issue is backlog: work that has not started.

- **Work starts:** create the work item under [work records](../references/work-records.md), set the issue to `started` and link its `index.md` in `work`. From then on the work record owns progress, blockers and acceptance. The issue holds no `active` or `blocked` status of its own.
- **Work completes:** set the issue to `done`.
- **The user decides not to do it:** set it to `dropped`, with a one-line reason in the body.
- **It moves to a remote tracker** under [implementation handoff](implementation-handoff.md): set it to `promoted`.

Create a local issue only where no tracker owns the work. When a remote tracker owns it, the work item links the tracker key instead of a local copy.

## Request intake body

Start with the user's original description verbatim and keep the resulting readback and answers as the intent record:

```md
User: {user_description}

---

{two to five sentences reading back the problem, expected behavior, and scope}

## Open questions, when unresolved intent remains

1. **{question}**
   _Awaiting answer._

Readiness: {enough intent to proceed, or the specific missing decision}.
```

- **Keep the readback about the product.** Do not include paths, code snippets, diagnoses, or fix recipes unless requested.
- **Ask only about intent.** Ask when unresolved user intent affects the work, and omit the question section when the request is sufficient. Find facts available from repositories or tools yourself.
- **Mark a question `Critical:`** only when work cannot begin without it. Never call an issue ready with a critical question open.
- **Update answers in place.** Replace answered placeholders and revise corrected framing. Mark a deferred question that is not critical `_Deferred by user; not blocking implementation._`.
- **Describe readiness plainly.** Do not invent a confidence percentage.

## Intake workflow

1. Confirm destination and scope authorization. Gather the description and perform only cheap destination-appropriate duplicate/triage checks.
2. Create the issue with the verbatim description, readback, any unresolved questions, and readiness. In remote mode, use only that tracker's supported metadata. In local mode, write the collision-safe record without network or tracker commands.
3. Read the saved issue back. Return its local path or remote URL, the readback, and open questions.
4. After each answer, update the owning issue, preserve prior answers, correct title/type/framing when needed, and read it back. Do not duplicate stable criterion IDs.
5. Stop when it contains enough intent to work or report the critical blocker.

For visual bugs, attach or embed supplied media only when the destination supports it and publication is authorized. Otherwise describe the visible evidence accurately; never claim an attachment exists when it does not.
