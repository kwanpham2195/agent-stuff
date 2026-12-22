# Work lifecycle

[AGENTS.md](../../AGENTS.md) says when to load this contract. Loading it alone requires no saved
artifact. It applies to the main agent and delegated workers. Repository instructions and the user's
authorization determine permitted actions.

## Read another guide when

| Read when                                                                        | Guide                                               |
| -------------------------------------------------------------------------------- | --------------------------------------------------- |
| Producing or reviewing an artifact, or asking a person to review                 | [Artifact review](artifact-review.md)               |
| Deciding what to save, committing context, resuming, handing off or closing work | [Saving and resuming](saving-and-resuming.md)       |
| Creating, placing or moving a record                                             | [Work records](work-records.md)                     |
| Resolving a workspace, memory or a decision's home                               | [Context routing](context-routing.md)               |
| Setting up, linking, sharing or joining a workspace                              | [Workspace setup](workspace-setup.md)               |
| Checking phase owners and post-land handoffs                                     | [Lifecycle phases](lifecycle-phases.md)             |
| Verifying a change across repositories                                           | [Workspace verification](workspace-verification.md) |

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
[review pause](artifact-review.md#pause-for-human-review) for the scope of approval. Honor explicit instructions and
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
  and plans using [work records](work-records.md). Discussion needs no full ExecPlan.
- **Tracked:** use [issue](../issue/SKILL.md) for requested queueing or assignment. Resolve the
  destination and scope from the request or an approved default. Drafting grants no implementation,
  publishing, assignment or status changes.

Recheck the mode at changes of scope or ownership and explain a switch briefly.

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
