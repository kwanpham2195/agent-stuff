---
name: workstream-ledger
description: "Use when the user asks to start or continue a workstream with a ledger."
disable-model-invocation: true
---

# Workstream ledger

The top-level thread owns the workstream. Use the ledger to record the outcome, plan, progress and
evidence. Work inline or delegate under [delegated execution](../delegated-execution/SKILL.md).
Read [work lifecycle](../references/work-lifecycle.md) before planning. Those files still own
planning, delegation, review and permissions; this skill adds records and gates.

The sections below describe responsibilities, not a fixed sequence. Agree the outcome and scope
with the user, then deliver that outcome with adequate evidence. You own the agreement and the
completion claim; agents can help plan, build, validate and review.

- **Reply at once.** Always reply to the user right away when they send a message, before any other
  work and in every phase, even if the reply is a short acknowledgment. Never leave a user message
  without a reply.
- **Explain plainly.** Be direct and explanatory. Build on concepts the user has shown they
  understand, and introduce anything else in simple terms.
- **Watch time and resources.** Notice how long commands, builds and agents take, and each
  machine's memory, CPU and disk. Change approach when the time spent is out of proportion to what
  it gains.

## When to use

Start or continue a ledger only when the user asks. When work looks large, such as several
delegated tasks or several pull requests, you may suggest one. Do not start it on your own.

To start partway, continue from existing records or establish the missing agreement. Reuse the
existing work record, decisions, reviews and completed evidence, and take completed work into
account. While a decision is pending, continue independent work only if it is already authorized, cannot prejudice the decision, and the user has not requested a full pause. State which independent work will continue. A milestone runner can use the same ledger in the owning work item. Before taking over from one:

1. Confirm the runner and its workers reached a safe checkpoint and stopped writing.
2. Reconcile pending approvals, actions in flight and verification receipts.
3. Transfer ownership through
   [resume and hand off](../references/work-lifecycle.md#resume-and-hand-off).
4. Resume only work already authorized. If the pause, ownership or a write result is uncertain,
   hold the affected steps.

## Records

Keep the ledger in the work item that owns the outcome, under
[context routing](../references/context-routing.md#work-metadata-and-overview):

```text
work/<yyyymmdd>-<slug>/
  index.md                     # metadata, closure, links to the ledger and the owning contract
  ledger/
    promise.md                 # the agreement, approvals, decisions, amendments, waivers
    plan.md                    # the current approach
    validation-strategy.md     # why the evidence shows the promise is met
    progress.json              # the progress briefing
  review/                      # review artifacts, including the delivery review
  evidence/                    # receipts
```

Start the plan and validation strategy with headings. Keep work metadata and closure in
`index.md`. If an existing contract, plan or decision record already owns the content, link its
exact section or stable ID from the ledger. Create ledger content only for the missing authority.
Keep existing authorities in place unless the user authorizes a migration. Link between a task
decision and its workspace decision entry when both are needed.

Keep lasting project files in their agreed locations. Keep workstream-only scripts, datasets and
exploratory output in the owning work item, using its evidence and raw capture rules where they
apply. Link large baselines, scratch copies, datasets or caches in approved external storage from
the workstream. Keep the delivered product independent of ledger-only files.

Before writing a timestamp, read the UTC clock in a separate, earlier tool call with
`date -u +%Y-%m-%dT%H:%M:%SZ` or the harness clock. Record the event time if it happened earlier.
Use a timestamp at or before the clock reading.

Apply [artifact review](../references/work-lifecycle.md#artifact-review) to the promise, the plan
and each artifact before it is committed, delivered, published or used for dependent work. Follow
the [commit skill](../commit/SKILL.md) for verified slices.

## 1. Agree the promise

Start `ledger/progress.json` when planning begins, once the user has stated the desired outcome.
Leave it absent while the outcome is unknown.

1. Develop a complete understanding of what the user wants. Investigate the task, existing
   behavior, dependencies, risks and relevant prior patterns. Ask clarifying questions until you
   grasp their goal and expectations. Discover facts and decide ordinary engineering details
   yourself. Make consequential defaults and assumptions visible so the user can object.
2. Make fidelity and trade-offs explicit. For migrations and replacements, recommend what to
   preserve or change based on the user's goal, delivery effort and long-term maintenance; do not
   assume exact preservation. Non-goals are agreed exclusions, not predictions about what is hard
   to build or validate. Verify factual assumptions used to exclude work, or leave them as open
   questions. A discovered inventory does not limit the promise unless the user approves it as a
   scope boundary.
3. Write `ledger/promise.md` with the [define-outcome](../define-outcome/SKILL.md) contract shape.
   Start with a heading that names the project. Include explicitly agreed technologies, methods and
   acceptance requirements. Add these sections:
   - **Sources of truth:** apply incorporated documents and designated sources within their agreed
     scope. For each source, record the property it governs, its version or observed state, and
     any exceptions or precedence.
   - **Decisions reserved for the user:** record what the user will see and when they will decide.
     Name the work that waits. Prepare the agreed inputs before asking. Record the user's response
     and update the authoritative agreement before resuming dependent work.
   - **Permissions:** record grants the user has already given. List actions that still require
     permission and who can grant it. Follow the repository's push, merge, branch, publication and
     commit rules.
   - **Amendments and waivers**, empty until they happen.
4. Keep the promise to what the user asked for, decided or would clearly expect of the outcome.
   Everything in it is an obligation you must justify and cannot change without the user. Put your
   own standards, defaults and extras in the plan. Mark new proposals as pending until the user
   confirms them.
5. Use existing specifications and references rather than creating competing ones.
6. Unless an existing plan owns it, write `ledger/plan.md`: a short approach with its consequential trade-offs, dependencies,
   uncertainties and order of work. It describes how you expect to deliver the promise, not extra
   obligations; change it when evidence changes. In an existing codebase, follow its architecture,
   conventions, patterns, tooling and contribution rules, and carry them into agents' assignments.
   Where the codebase is silent, follow general engineering practice.
7. Investigate consequential uncertainties in proportion and without destructive actions. Check the
   actual path a major commitment depends on; a tool or service existing does not show that it
   works. Use non-destructive checks that require no new credentials. Keep production-affecting
   probes out of planning. If authorized work requires a secret only the user can supply, use the
   harness's private secret dialog; keep secrets out of chat and the ledger. If you need the user to
   act, ask during planning, so execution can run to completion on its own.
8. If a consequential risk would surface only at scale, propose a pilot: a small, representative
   part of the actual work, done before the rest depends on it. An approach pilot shows the
   approach works on a small end-to-end slice. An acceptance pilot shows the user will accept the
   output; it matters most when similar changes repeat across many units and acceptance depends on
   judgment. Choose units that represent the hard and varied cases, not the easiest. Run a pilot
   during planning if its scope is already authorized, or during execution. If the user must review
   an execution pilot, record that review as a reserved decision.
9. Make consequential design choices concrete enough for the user to judge. Use the existing app,
   supplied designs or established conventions. Where needed, show a preview sized to the decision,
   such as a mockup, interactive prototype or sample report. Use a diagram when it helps the user
   judge the choice. Record the approved properties. Preserve the approved reference if it becomes
   the implementation. For new or changed experiences, apply a high standard of taste and
   usability within scope, using the existing design system where one exists.
10. Plan how the user will see and use what you deliver, including anything they review on the
    way. A file path or localhost URL on an agent's machine is often not something they can open.
    Choose a route the user can open from their session, such as a pull request, preview URL or
    download. Agree on any action they must take to use it. Obtain the required permission before
    exposing or deploying a preview or deliverable.
11. Discuss with the user how you will validate the outcome, including important limits and
    dependencies, and record it in the plan. It is provisional; a method binds only when the
    promise includes it.
12. Preserve user work. Inspect what the workstream may affect, such as shared services, ports,
    data, processes, network state, settings and devices. Get permission before anything likely to
    disrupt the user or their environment.
13. Settle the decisions and permissions you can foresee during planning, before asking for
    approval. Defer only a decision that needs evidence from later work. While a decision is pending, continue independent work only if it is already authorized, cannot prejudice the decision, and the user has not requested a full pause. State which independent work will continue.

## 2. Get one approval

Send one summary of the promise and the planned approach. Focus on what the user might want to
change: choices you made for them, what is excluded, how you will show the outcome is met and what
that will not cover, and anything you will need from them later. Link the versions of the promise
and plan the user will review.

Ask for one explicit approval of implementation and validation through completion of the scoped
work. Keep action-specific permissions and reserved decisions in force. Reuse a recorded approval
when it covers the reviewed version and next actions. If the ledger's execution approval is still
pending, ask through the harness question tool, or in chat if no question tool is available. Use
**Approve plan and start execution** for the approval option. End the turn and wait before starting
dependent work. If the user requests changes, revise the proposal and present the revised version
for approval.
Record the reviewed versions, approved scope, date and approval evidence in the contract's
**Approval** field. Confirm separate authority before any push, merge, branch change or publication
that still needs it.

Record task decisions, permission grants and amendments in the promise, with their scope and
evidence. Add a workspace decision only when it meets
[accepted decisions](../references/context-routing.md#accepted-decisions). Apply the context commit
rules when adding a decision, review artifact, receipt, source or closure.

## 3. Execute

- After approval, run the workstream to completion without routine check-ins. Commits, finished
  phases and progress updates are not stopping points. Continue with the next actionable step.
  Stop only when the user asks or no work can proceed without them.
- Reply to every user message as it arrives, before other work.
- At a reserved decision or a required human review, pause dependent work under
  [pause for human review](../references/work-lifecycle.md#pause-for-human-review). Bring affected
  workers to a safe checkpoint. Continue independent work only as that rule permits.
- Brief each delegated agent with what it needs, since it does not see the conversation.
- Keep `plan.md` current when the approach changes materially.
- A change to the promise or its scope, or a large increase in time, cost or risk, needs the user's
  agreement first. Present the evidence, the options and your recommendation. Record the answer as
  an amendment, including any waived obligation, and name the decision it replaces.
- Refresh `progress.json` after a consequential decision or blocker, and before a review request,
  handoff or turn end. Follow the [progress format](references/progress.md). Record pending gates
  and recovery details under
  [checkpoint before context is lost](../references/work-lifecycle.md#checkpoint-before-context-is-lost).

## 4. Build the evidence argument

Write `ledger/validation-strategy.md`. Ground it in the promise and its sources of truth. Spend
effort where failure is likely, costly or easy to miss. Save receipts in the work item's
`evidence/` folder.

- **Verification** runs defined inputs against a pass condition. A pass establishes the stated
  conditions for the scope you evaluated. Assess separately whether that scope and those assertions
  support the claim.
- **Review** applies judgment within a stated scope. A clean review means nothing was found in that
  scope.

Verification and review can evaluate either deliverables or instruments. These kinds are options,
not a checklist. Use evidence that fits the property, would change your confidence, and is in
proportion to the task. Simple evidence is often enough for low-risk aspects; complex or high-risk
aspects may need more.

State where coverage, reliability or applicability is limited, and what remains uncertain. Keep
the justification direct and understandable.

When generalizing from a sample, define the full set. Explain how you chose the sample, why it is
adequate, and which claims it supports beyond the cases checked. Account for selection bias and
which cases the builder could see or tune to. If the claim relies on hidden cases, explain how they
stayed hidden.

## 5. Deliver

1. Get an independent delivery review from a reviewer on a different model that did not build or
   validate the work. Give it the user's original request and decisions, the approved promise and
   its governing sources, the governing instructions, the exact deliverable and evidence revisions,
   and the instruments that produced the evidence. Ask whether the deliverables and evidence
   establish the promise. Ask for material unmet obligations or unsupported claims, each backed by
   an observation. A preference for another design, or for more testing, is not a finding by
   itself.
2. Save the review's scope, limits, findings and resolutions in `review/`. Resolve material
   findings, verify affected behavior or evidence, and follow the lifecycle's recheck and
   unavailable-review rules.
3. Claim completion only when the evidence establishes the outcome and no material finding or
   obligation is open, except those the user waived. Reuse earlier evidence only after identifying
   changes since the check and explaining why those changes leave the evidence applicable.
4. Present the deliverables and their justification. Name approved differences, waivers, and
   anything uncertain or unvalidated. Update `progress.json`. Close the work record after any required human acceptance.

A follow-up request does not always need full validation. For an authorized, small follow-up
within the promise, run checks that fit the change, apply artifact review and reply promptly.
Report what you checked on the new version. State that the earlier validation and delivery review
covered the earlier version. If you reuse any earlier evidence, explain why it still applies. If
the change alters an obligation, confirm the amendment and record it before changing the work. For
a larger or riskier follow-up, agree an amendment and carry out the required validation.

## Answer status questions

Start from `ledger/progress.json`. Verify consequential claims against their owning systems, such
as pull request state and thread activity. Use history entries with `kind: "decision"` to find
decisions, then confirm them against the promise and any accepted decision. If the progress file is
missing, invalid or stale, report the gap and recover from verified sources. A read-only status
request leaves the record intact.
