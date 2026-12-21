# Work lifecycle

[AGENTS.md](../../AGENTS.md) says when to load this contract. Loading it alone requires no saved
artifact. It applies to the main agent and delegated workers. Repository instructions and the user's
authorization determine permitted actions.

## Sections

| Read when                                    | Section                                                                       |
| -------------------------------------------- | ----------------------------------------------------------------------------- |
| Choosing when to act or ask                  | [Collaboration defaults](#collaboration-defaults)                             |
| Resuming or acting under a role              | [Role applicability and resumption](#role-applicability-and-resumption)       |
| Asking the user a question or decision       | [Human contact and direct steering](#human-contact-and-direct-steering)       |
| Picking inline, durable or tracked work      | [Choose the smallest mode](#choose-the-smallest-mode)                         |
| Deciding whether to save a work record       | [Recognize when to save](#recognize-when-to-save)                             |
| Saving memory at closeout or correction      | [Preserve reusable project knowledge](#preserve-reusable-project-knowledge)   |
| Limiting what context to load                | [Keep working context bounded](#keep-working-context-bounded)                 |
| Explaining an outcome or change              | [Explain with visuals](#explain-with-visuals)                                 |
| Revising an experiment, direction or result  | [Iterate according to the question](#iterate-according-to-the-question)       |
| Running plan, act, verify, accept steps      | [Plan, act, verify, accept](#plan-act-verify-accept)                          |
| Reporting results and choices                | [Help the user judge the result](#help-the-user-judge-the-result)             |
| Saving an implementation outline or plan     | [Saved planning artifacts](#saved-planning-artifacts)                         |
| Handling several items in one conversation   | [Switch items in a mixed conversation](#switch-items-in-a-mixed-conversation) |
| Producing and reviewing an artifact          | [Artifact review](#artifact-review)                                           |
| Requesting review and waiting for a decision | [Pause for human review](#pause-for-human-review)                             |
| Acting on feedback                           | [Route feedback](#route-feedback)                                             |
| Keeping decisions and evidence               | [Checkpoint before context is lost](#checkpoint-before-context-is-lost)       |
| Setting up local context Git history         | [Initialize local context history](#initialize-local-context-history)         |
| Linking workspace rules into a code root     | [Link workspace instructions](#link-workspace-instructions)                   |
| Committing local context changes             | [Commit local context changes](#commit-local-context-changes)                 |
| Resuming or handing off existing work        | [Resume and hand off](#resume-and-hand-off)                                   |
| Checking phase owners and post-land handoffs | [Lifecycle phases and handoffs](lifecycle-phases.md)                          |
| Verifying a change across repositories       | [Workspace verification](workspace-verification.md)                           |

## Collaboration defaults

Resolve factual gaps yourself. For ambiguous intent, give plausible interpretations and recommend
one before acting on the uncertain part. Make routine choices within scope and ask about
consequential changes to behavior, architecture or scope.

When a direction choice is open, show a small sketch inside one coherent proposal and ask for
approval once; authorized work with a clear outcome and check proceeds without that round. Say what
feedback you need. Group related choices with consequences and a recommendation. Ask sequentially if
answers depend on each other.

For subjective work, revise once per feedback round. Continue objective fixes until the criteria
pass or a decision or blocker intervenes. Clarify which mode applies if unclear. Follow the
[review pause](#pause-for-human-review) for the scope of approval. Honor explicit instructions and
reuse settled decisions.

## Role applicability and resumption

Work directly with the user unless explicitly assigned a role or resuming one under its saved
agreement. Skills, tools, directories, links and history do not assign roles. Helpers report to
their parent. Task owners report directly to the user. When durability is needed, retain the role,
outcome, owner, authority and assignment evidence in the owning record or thread.

On authorized resumption, reconcile ownership, restrictions, pending gates and uncertain operations
or receipts. Keep the last established authority while resolving uncertainty. Missing transport
grants no takeover or duplicate dispatch. Tell the user and pause dependent work. Continue
independently authorized work.

Revocation ends future role actions in scope. Reconcile existing workers, pending delivery and
ownership before replacement or another consequential action. Confirm T3 identity through
[tool routing](../delegated-execution/references/tools.md) when T3 operations matter.

## Human contact and direct steering

Ask the user directly in the owner thread, without relays. For an approval or a set of settings, use
the harness's question tool when it has one, so T3 marks the thread as waiting. Ask judgment calls
as [decisions](../decisions/SKILL.md) says. Lead with the decision or result needed. Include the
exact question, a link and review version, and any supported recommendation and consequence. Keep
the gate in that thread and pause dependent work.

Use platform permission and private-secret dialogs where applicable. Never ask for secrets in chat.
Asking or completing a dialog grants no additional authority, restart or retry. Follow the user's
direct scoped steering within permissions and gates. Pause affected work for material conflicts in
authority, safety or ownership.

## Choose the smallest mode

- **Inline:** state the outcome and check, act, and report evidence. Small work needs no plan or
  research document.
- **Durable:** use one current authority when work must survive context loss. Link existing evidence
  and plans using [context-routing](context-routing.md). Discussion needs no full ExecPlan.
- **Tracked:** use [issue](../issue/SKILL.md) for requested queueing or assignment. Resolve the
  destination and scope from the request or an approved default. Drafting grants no implementation,
  publishing, assignment or status changes.

Recheck the mode at changes of scope or ownership and explain a switch briefly.

## Recognize when to save

Choose durable or tracked work for requested plans, checkpoints, resumptions and handoffs, or when
unfinished work, a pending review or costly evidence must survive the session. Use the smallest
authorized record and reuse existing owners. For multiple outcomes, follow
[projects and bounded work](context-routing.md#projects-and-bounded-work).

During read-only work, save durable findings within the authorized workspace context. Keep other
checkpoints inline unless approved. For unregistered workspaces, follow
[context-routing](context-routing.md) and ask. Routine lookups, edits and clarification stay inline.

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

## Keep working context bounded

Resolve the workspace and owner through [context-routing](context-routing.md). Load current
criteria, dependencies, prototype findings, instructions and relevant code. Follow links to answer
named gaps. Use adequate excerpts as evidence. Reopen changed, insufficient or consequential sources
as needed. Stop once the change location, affected contracts and checks are known.

Keep large evidence in its authorized home and link it. Use isolation only when authorized and worth
the cost. Give children only the context needed for their task. Follow
[delegated-execution](../delegated-execution/SKILL.md) for briefs, scoped sources, ownership and
evidence. The parent synthesizes results and evaluates acceptance.

## Explain with visuals

Use [show-me](../show-me/SKILL.md) proactively when explaining behavior, relationships, failure
paths, or structural changes. Lead with the smallest useful flow, structural diff, pseudocode, or
concrete example, followed by short rationale. Do not wait for a visual request or a choice
requiring approval.

- Feature: show the proposed user flow or input/output before implementing a substantial behavior
  change.
- Refactor: show current and proposed structure, including contracts that remain unchanged.
- Investigation: show the evidenced failure path; mark inferred or unverified connections and link
  the supporting evidence.
- Decision: compare options through concrete consequences.
- Completion: show meaningful before/after when a file list would not explain the change.
- Resume: reuse the owning visual and update it when current evidence or accepted decisions change.

Keep simple answers inline. Prefer small inline representations; use HTML, rendering tools, or
separate files only when they improve understanding and their use is authorized. A visual creates no
additional approval gate and does not replace verification. For durable work, maintain useful
visuals in the owning artifact rather than a duplicate document.

## Iterate according to the question

Name what each iteration should learn or improve, what will decide it, and what remains provisional.
Do not interpret “iterate” as unlimited authority.

- Explore an idea with the smallest authorized experiment. Verify the learning goal and label
  omitted production checks.
- Refine an agreed direction using evidence or feedback. Check changed behavior and affected
  contracts.
- Finish against accepted criteria and required checks.

Track how long commands, builds and agent runs take. If the expected result no longer justifies the
time, choose another way to get the required evidence. Say why you changed approach.

Distinguish proposed from accepted changes. Pause for missing decisions, changed scope, agreed
limits or repeated attempts without new evidence. After two failed corrections, check assumptions,
missing context and inadequate evidence using [diagnostics](../guide-me/references/diagnostics.md). Honor
stricter limits. Report what was learned and propose a different probe or ask for help. Start a
fresh session only when needed, authorized and handed off. Treat experiment results as evidence for
the question tested.

## Plan, act, verify, accept

When selected under [AGENTS.md](../../AGENTS.md), [rpi](../rpi/SKILL.md) owns stage order and artifacts. Apply the verification and acceptance
steps below to RPI too. Read [Writing reviewable artifacts](writing.md) before drafting or
materially revising human-facing artifacts.

1. Agree the outcome, scope, constraints, observable criteria and evidence. Use
   [define-goal](../define-goal/SKILL.md) when [AGENTS.md](../../AGENTS.md) calls for it. Keep criteria inline or in their
   authoritative artifact, with proposals clearly marked.
2. Inspect relevant code, callers, tests and conventions. Stop when the change, contracts and checks
   are understood. Use RPI research for consequential gaps.
3. Plan to the scale of the change. Use a short sequence or code sketch for small work. Resolve
   material unknowns through RPI research or an authorized [prototype](../prototype/SKILL.md) before
   planning dependent work. Use [show-me](../show-me/SKILL.md) for behavior, contracts, tradeoffs
   and decisions. Follow the saved planning rules below.
4. Execute an authorized slice. Revise the plan when evidence refutes it. Confirm scope changes with
   the decision owner.
5. Run required repository and behavior checks. For live bugs, reproduce and verify on the relevant
   surface and profile. When a change spans two or more repositories in the same workspace, also run
   [workspace verification](workspace-verification.md) and record which revisions passed together.
   Record commands, results and limits. Distinguish source evidence from
   runtime proof. If a consequential decision trail is doubtful, check entries against the
   authorized transcript and record missing pivots or corrections.
6. Compare results with the original need and agreed criteria. Passing tests alone do not establish
   that the intended problem was solved. Report each evaluated criterion as passed, failed, blocked
   or awaiting human review, with evidence. Finish only when all required evidence and acceptance
   are present. Otherwise correct the work or report partial completion. Keep the agreed contract
   when implementation falls short. After a pull request lands, report the open steps under
   [post-land handoff](lifecycle-phases.md#post-land-handoff).

Use the [research template](../../context/templates/research.md) when saving findings in a separate
research record. Close research when its scope and acceptance are met. Missing evidence can answer
a bounded research question. Otherwise report the blocker. Close planning or discussion when requested decisions are
settled and recorded. Keep explicit disagreements in review (`needs-review` for legacy records).
Completion grants no implementation authority.

### Help the user judge the result

Apply the response preferences in the user's `USER.md`. Surface failed checks and the evidence
the user needs to decide.

For real choices, show the strongest supported objection and what evidence could change the
recommendation. If the user asks to understand first, explain the evidence and hold the
recommendation. Invite one prediction only when the user wants to test their reasoning. Compare it with
evidence. Answer routine requests directly and omit teaching questions from unattended runs. If
asked whether the help worked, assess whether it exposed an assumption or changed a decision.

### Saved planning artifacts

Use [show-me](../show-me/SKILL.md) when saving or materially revising an implementation outline
or plan. Use the installed RPI outline template `structure_outline_template.md` when available.
Follow any format the user or repository requires. Reuse the owning
artifact. Rough discussion and inline sketches need no template. Using a format grants no workflow,
metadata, stage credit, child role or execution authority.

Show exact code shapes in each phase's Change Outline when decisions support them. Before
delivering, check required metadata, sections and phase headings. Ground proposed paths and code in
evidence. Name the check environment, runnable checks and expected results. Mark unavailable checks,
unresolved choices and their dependent actions. Preserve conditional sections that apply and retain
technical detail needed for review. Label the draft, blocked or ready state according to evidence
and review.

### Switch items in a mixed conversation

Name the current item and authoritative artifact. Scope answers to the question and version they
resolve. Before switching, incorporate accepted decisions where authorized. Keep unresolved
questions, waiting actions and authority with the owner. If the owner update lacks authorization,
preserve the scoped decision where permitted and flag the pending update. Rough discussion needs no
new thread or record.

On return, reconcile the item's version, decisions and permissions. A brief yes settles only the
unambiguous question asked. Ask before dependent action when its scope is unclear.

## Artifact review

An artifact is a deliverable someone will rely on: an acceptance contract, research note, design,
plan, issue, code change, commit, PR text, doc, report or figure. A requested plan or report is an
artifact even when it appears only in chat. These are not artifacts: read-only chat answers (status,
lookups, catch-ups and sharpened prompts), work records, checkpoints, decision and memory entries,
and a reviewer's findings. Their existing rules still apply.

1. **Load.** Before producing an artifact, the task owner picks its instructions from
   [what to load](lifecycle-phases.md#what-to-load). The author reads them first, whether the author
   is the task owner or a subagent.
2. **Produce.** The task owner writes it inline or delegates it. A subagent author returns its work
   uncommitted. Its task owner arranges the review, then commits or resumes the author to commit.
3. **Review.** A fresh agent on a different model, under
   [review pairing](../delegated-execution/references/model-policy.md#review-pairing), reads the
   same instructions plus the review skill in [what to load](lifecycle-phases.md#what-to-load). Give
   it the request, accepted decisions, sources, the exact version and any open objections. Leave out
   the author's conversation. It edits nothing. Start the brief with
   `review-of: <work-id> target=<artifact> rev=<revision>`, where `rev` is the commit that holds the
   reviewed version. Before each review or recheck launch, write `review round N of M` in the work
   record. M is the limit the user set, otherwise 2: one review and one recheck. At the limit,
   launch no more reviews. Report open defects and ask the user whether to allow one more round.
4. **Fix.** Fix accepted findings. If the work changed, run at most one targeted recheck. After the
   recheck, the task owner decides disputed findings and reports each rejection with its evidence. A
   confirmed open defect holds the commit, publishing and dependent work; report it with the result.
   After two failed corrections, use [iterate according to the question](#iterate-according-to-the-question).
5. **Release.** Review comes before committing, delivering, publishing or starting dependent work.
   One review covers the commits of one slice. Then continue within the user's authorization and
   stop only at [human review](#pause-for-human-review) and the other approval rules.

A request to work inline limits who produces the work. Treat "do it yourself" and "do not delegate"
as requests to work inline. They do not stop the reviewer. Of the user's requests, only a ban on
helpers or subagents stops it. An independent reviewer may also be unavailable, for example with one
model or a contract that forbids helpers.

When no independent reviewer can run, label local or chat output "not independently reviewed". Hold
commits, publishing and dependent work until a review runs or the user decides. The user decides by
explicitly approving that version without review. A request that bans helpers and asks for a commit
is that approval for its own commit. A contract the user approved, such as a scheduled job's, may
give that approval in advance for its own commits. It must say so explicitly. If you commit without
independent review, say so in the handback. Keep the label in chat and local records, never in
commit messages, PRs, comments or other published artifacts.

## Pause for human review

Pause before dependent work when the user asks to review an artifact or response before proceeding,
when choosing between proposals requires their judgment, or when the acceptance contract requires
human approval. A request to draft a plan, prototype, or proposal for discussion ends with that
deliverable for review unless the user also authorizes the next step. Do not impose a new approval
gate on ordinary completed work whose scope and acceptance are already clear.

Before requesting review, finish the artifact to the agreed review depth: check its facts, links,
relevant rendering or interactions, and label unverified claims and open questions. Do not ask the
user to review unfinished scaffolding unless rough work was requested. If readiness is blocked,
explain the limitation and the narrower question they can answer.

Present the artifact or response with enough context to decide:

```text
Review: path/link or the response below; version/iteration when relevant
Decision needed: the specific question or approval requested
Evidence: focused visual, example, or verification result
Options / recommendation: only when a choice is needed
Would change this: evidence that would change the recommendation and the smallest check, when applicable
Waiting on your answer: dependent actions that will not proceed yet
Independent work: only if already authorized and unaffected by this decision
```

Then end the turn and wait for the actual scoped decision through the human-contact route above. Do
not announce a pause and continue implementing, publishing, dispatching dependent workers, or
silently revising the review target. For delegated work, stop new dependent dispatches and use the
harness protocol to bring affected running workers to a safe checkpoint; preserve partial work.
Independent work may continue only when already authorized, it cannot prejudice the decision, and
the user did not ask for a full pause. State it explicitly.

Open a review surface only when the user requests it or has an established preference. Follow its
skill. Read the actual decision and notes. Silence, timeout, and closing the surface leave review
pending.

On feedback, identify whether the user approved, requested revisions, rejected the direction, or
asked a question. Answering a question is not approval. A brief "yes" or "go" is sufficient when its
scope is unambiguous; ask when multiple proposals make it unclear. Approval applies to the reviewed
version and stated next actions, not unrelated changes. Material changes to reviewed behavior,
scope, or acceptance need another review unless the user explicitly delegates that decision; routine
corrections within accepted feedback do not need repeated approval.

Once the user answers, record the decision if it meets the
[accepted decision criteria](context-routing.md#accepted-decisions). Resume only the authorized
dependent steps.

## Route feedback

Fix defects and rerun relevant checks. Update refuted assumptions in the owning plan or research
with evidence and consequences. Ask the decision owner about changed requirements or disputes before
exceeding scope. Report access, environment and authority blockers with the next action. Fold
accepted feedback into the artifact and plan. Keep unresolved comments and known decision owners
visible. Silence does not establish consensus.

Update stale visuals and criteria. For recurring failures, propose a focused repository check or
skill correction backed by evidence. Follow
[guide-me's suggestion rules](../guide-me/SKILL.md#suggesting-a-skill) for optional
[correct](../correct/SKILL.md) or [retro](../retro/SKILL.md). Keep lessons under their existing
authority and seek approval for user policy changes. Avoid automatic rule additions or unrelated
deletions.

## Checkpoint before context is lost

Follow the [work record contract](context-routing.md#work-metadata-and-overview) for retention and
commit triggers. Save evidence in its authorized home. Keep pending questions and recovery
instructions with the [resumption evidence](#resumption-evidence).

Keep each active limit in the work record: the limit that governs the next action, its source and
its count, such as `review round 2 of 2`. Compaction summaries keep pending tasks and drop limits, so
a limit held only in conversation is lost.

### Initialize local context history

Keep `$AGENT_HOME/workspaces/<id>/` in its own private Git repository, never tracked inside another
repo until the owner approves [sharing](#share-a-workspace). After the user approves registration, run
`agentctl workspace init <id> [--remote <url>]`, which:

1. Creates starter `$AGENT_HOME/workspaces/<id>/AGENTS.md` and `decisions.md` following the
   [workspace](../../context/templates/workspace.md) and
   [decision log](../../context/templates/decisions.md) template structure, and initializes Git
   history.
2. Registers the workspace path and grants in `$AGENT_HOME/workspaces.toml`.
3. Installs workspace Git hooks via `agentctl apply`.

Attach each code root with `agentctl workspace link <id> <path>`. If history is missing later, stop
and ask before recreating it.

### Share a workspace

1. Get the owner's approval to use a private remote. Confirm access and
   [decision authority](context-routing.md#accepted-decisions). Apply the
   [People protection rule](context-routing.md#context-and-artifact-routing).
2. Move the old private repository aside and run `git init` at the registered path for one snapshot
   commit so old private Git history (including deleted content) stays private.
3. Keep local registrations, grants, and `$AGENT_HOME/local/<id>/AGENTS.local.md` out of the
   snapshot. If the code root has local rules, move team rules into the shared workspace
   `AGENTS.md` with owner approval and personal rules into `$AGENT_HOME/local/<id>/AGENTS.local.md`.
   Strip `owner_thread`, private session links, and machine paths (including in onboarding
   baselines); on request, preserve portable details in a [Handoff](#resume-and-hand-off).
4. Fill in `## People`, `## Sync`, and repository identities in `AGENTS.md`, and set `shared: true`
   in its YAML frontmatter.
5. Configure hooks with `agentctl apply`, stage the snapshot, and run `agentctl check --staged`
   plus manual review under [first publication checks](context-privacy-check.md#review-findings).
6. Commit, add the private remote, and push with authorization. Members join with
   `agentctl workspace join <id> <remote>`. If a push exposes a secret, rotate it first; the
   workspace owner then rewrites the exposed history, and each member re-clones.

### Join a shared workspace

1. Confirm the private remote URL with an owner, register locally with
   `agentctl workspace join <id> <remote>`, and attach code roots with
   `agentctl workspace link <id> <path>`.
2. Fill in grants (`push_context`, `issue_target`) in `$AGENT_HOME/workspaces.toml` if approved and
   set your handle in `USER.md`. Check `## People` and `decisions.md`.
3. Run `agentctl apply` to configure global harnesses, workspace Git hooks (`hook.agentctl-*`
   config entries on Git >= 2.54 so existing repo hook managers coexist, or `$AGENT_HOME/hooks/` via
   repo-local `core.hooksPath` on older Git), and code-root links. On Git < 2.54, `apply` refuses
   to overwrite a foreign `core.hooksPath` unless `--force-hooks` is passed.
4. Run `agentctl check --all` in the clone to confirm the checkout is clean.
5. Inspect pending drift or tracking status with `agentctl diff` and `agentctl doctor`.

### Link workspace instructions

Manage code-root links through `agentctl workspace link <id> <code root>` and `agentctl apply`
(use `unlink` to detach a code root cleanly):

- Use `agentctl diff` to preview changes without writes and `agentctl doctor` to verify links, hooks,
  and instruction sizes.
- When a Git code root tracks `AGENTS.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and links `GEMINI.md` when `antigravity` is enabled.
- When a Git code root tracks `CLAUDE.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and writes digest-checked `.claude/rules/<id>.md` when `claude` is enabled.
- `AGENTS.local.md` and `CLAUDE.local.md` link whenever `$AGENT_HOME/local/<id>/AGENTS.local.md`
  exists and the destination is not tracked by Git.
- `.agents/skills/<id>-*` and `.claude/rules/<id>.md` verify SHA-256 digests in `.agentctl-managed.json`
  and preserve local edits unless `--force` is passed.
- Managed paths are added to a fenced `# BEGIN agentctl (<id>)` block in `.git/info/exclude`,
  leaving real files and foreign symlinks untouched.
- Workspace `post-merge`, `post-checkout`, and `post-rewrite` hooks run `agentctl apply` on code roots
  so managed copies stay current automatically, and on Git >= 2.54 a code-root `post-checkout`
  hook projects newly created linked worktrees (`git worktree add`).

### Shared workspace sync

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

### Commit local context changes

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

### Resumption evidence

Read the workspace `decisions.md`, work `index.md` and any legacy `decisions/` folder. For shared
work, keep pending state recoverable from the work record and its commits. Check `owner`, relevant
commits and any Handoff for open questions and the latest result.
For unshared work, check the legacy owner and the exact task thread in `owner_thread`. Keep
pending questions and recovery instructions there when it exists. In T3, use `t3_thread_read` to
check which questions remain unanswered. Follow [accepted decisions](context-routing.md#accepted-decisions)
for precedence. Use thread history to reconcile gaps in the record.

## Resume and hand off

1. Read the [resumption evidence](#resumption-evidence) and follow [recall](../recall/SKILL.md).
   Follow [role applicability](#role-applicability-and-resumption) if another thread owns the record.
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
[record authority and promotion](context-routing.md#record-authority-and-promotion) for promotion or
tracker transfers. Research owns evidence; plans own execution sequencing; issues own assigned
scope/status. Local paths are not shareable links.
