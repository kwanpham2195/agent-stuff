---
name: define-goal
description:
  "Write an acceptance contract before choosing a solution: objective, why, scope, non-goals,
  constraints and checks. Use when the user wants to plan work or define a goal, or before
  changing files without a stated done check, except for exploration and trivial edits."
---

Deliver a compact acceptance contract that a fresh developer, agent, or reviewer can evaluate
without the conversation. Reuse sufficient existing criteria. Scale to the work: a small change
needs an objective, one A row, and K rows only for behavior it could break.

The contract states what must be true and the limits any solution must respect. It does not choose
the solution; the plan, PRD or design document does that. Spend words on what an agent cannot learn
from the repository: decisions made elsewhere, why the work matters, its limits, and what done means
this time.

## Establish the target

1. Read the request and relevant existing product decisions, issues, examples, and behavior. Extract
   what is already agreed; distinguish user requirements, observed facts, and your proposals. Record
   how the system behaves today and what depends on it, such as callers, stored data, settings, and
   uncommitted or user-customized files, as `Today`. Investigate factual questions yourself. When a
   criterion depends on a fact another party owns, such as a vendor limit or a tenant's field types,
   record its source and how it was checked. Probe or ask before fixing a number on an unchecked
   fact.
2. Identify the user, situation, problem, scope, non-goals and constraints. Non-goals are related
   outcomes this work will not deliver. Constraints are limits any solution must respect, such as
   "no schema changes" or "keep the API response shape", from the user, another owner or the
   system. A preferred design is not a constraint. For discretionary new work, capture
   why it matters now and what evidence would make it unnecessary when those affect the decision.
   Reuse stated intent; do not require a business case for a routine fix. Write the result as the
   `Objective` line: outcome, evidence, and scope bounds. Reject pure activity goals such as "make
   progress," "keep investigating," or "improve X" until they are sharpened into a verifiable
   outcome. Name the stop condition: what should make the agent stop and ask instead of grinding.
   Ask only questions requiring user intent or judgment. For complex or unfamiliar work, use
   [grill-for-unknowns](../grill-for-unknowns/SKILL.md) to find assumptions that could change
   the criteria and decide which questions to ask. Do not invent users, targets, constraints, or
   approval to fill the template. Use what the user requested or decided as the agreed
   acceptance criteria. Keep agent defaults and implementation choices in the plan. Mark new
   proposed requirements as pending until the user confirms them.
3. Describe observable scenarios with starting conditions, action, and expected result. Write each
   behavior the change must keep as a K row. Then run a short pre-mortem: assume the change shipped
   and failed, and ask why. For a guard, cache, validator, or limit, also ask how input could bypass
   or poison it. Turn each answer with a plausible path into an F row with its own evidence. Skip
   cases with no plausible path. Include performance, accessibility, compatibility, or safety
   constraints only when required or materially relevant, and confirm proposed thresholds.
4. For each criterion, specify evidence: automated test, live demonstration, measurement, or human
   review. State the environment or fixture when it affects the verdict. Make it quantitative when
   the domain supports it, with a threshold the decision owner would act on. If no metric exists,
   propose the most honest binary check. Identify the decision owner for subjective acceptance; if
   unknown, leave it unresolved rather than assigning someone. For each check, state what a pass
   does not prove, such as untested surfaces, profiles or data.
5. Agree early on a route the user can access. Use a pull request, a preview URL, a download or a
   file they can open. Check access from the user's session before relying on a local path or URL.
   Record the agreed route with the contract when it affects acceptance.
6. Propose a pilot when a material risk would surface only at scale. An approach pilot tests the
   method on a small slice from start to finish. An acceptance pilot checks whether the user accepts
   the output before repeating the work. Choose examples that cover difficult cases and common
   variations. Keep proposed pilot details in the plan until the user agrees.

### Evidence defaults by kind of work

- Bugs: reproduction steps, and a check that fails before the fix and passes after.
- Test or CI work: the exact command and the required pass condition.
- Performance: the metric, target threshold, measurement method, and number of runs.
- Quality work: an observable bar such as reviewed examples, passing checks, or an approved
  artifact.
- Research: the decision it must enable, the sources in scope, and the evidence standard.
- Operations: the healthy state, monitoring window, failure threshold, and rollback or escalation
  trigger.

## Record the contract

Keep small contracts inline. For durable work, follow
[context-routing](../references/context-routing.md) for the authoritative contract home and link it
from plans. Do not create a PRD or standalone outcome or acceptance file by default. Follow
[work-lifecycle](../references/work-lifecycle.md) for checkpointing and resumption.

For durable work, write the contract from
[the contract template](references/contract-template.md), whose sections follow RPI's documents.

- Required: `Objective`, `Today`, `Scope`, `Non-goals`, `Constraints`, `Success criteria` and
  `Stop and ask when`. Success criteria need at least one A row, K rows for existing behavior the
  change could break, and F rows for plausible failure paths; write `none` under a subsection with
  nothing at risk. Write `none` under `Non-goals` or `Constraints` when there is
  nothing to record.
- Conditional: `Why` when the request does not already say it, `User and problem` when the user is
  not obvious, `External facts` when a criterion depends on one, and `Open assumptions and
  decisions` and `Approval` while anything is unconfirmed.

Small inline contracts use the same headings as labels and keep only the ones that help, as in the
example under [Check and confirm](#check-and-confirm).

Use stable criterion IDs when plans, issues, or tests need to reference them. When a PRD, design
document, or issue already owns criteria, plans reference those IDs instead of duplicating them. For
visual or interaction requirements, use [show-me](../show-me/SKILL.md) to include mockups, diagrams,
sample outputs, or behavior sketches. Mark which details are required and which are illustrative.
Leave the solution out. Record a required approach only under `Constraints`.

## Check and confirm

Before presenting, check that the contract answers each applicable question:

- What concrete thing will be true when this is done?
- What evidence will prove it, and what quantitative or binary threshold defines success?
- What does each passing check leave unverified?
- What is out of scope, even though it is related?
- What limits must any solution respect, and who set each one?
- Does the contract leave the solution open?
- What existing behavior must keep working?
- For a guard, cache, validator, or limit: which input could pass one check and break a later step,
  and which F row covers it?
- What should cause the agent to stop and ask?

Good small contract:

```text
Objective: the nightly invoice export, which starts at 01:00, is ready before 06:00 for accounts
with up to 200k invoices.
Why: finance starts reconciliation at 06:00, and late files delay the month-end close.
Constraints: keep the CSV columns and their order; no new infrastructure (platform team).
Non-goals: a new export format; exporting credit notes.
A1: run the export from a 01:00 start on the 200k-invoice fixture and show the file ready before
06:00.
```

Non-goals name outcomes the work will not deliver. A limit on how to build it goes under
`Constraints`. Weak: "Make the export faster."

Present unresolved assumptions and proposed criteria for confirmation. Existing explicit
requirements need no redundant approval. If an applicable answer is missing, return the unresolved
decisions and who or what can settle them. Do not proceed past a consequential unresolved decision;
research or prototypes may continue within authorized scope. Defining acceptance does not authorize
implementation or publishing.

## Suggest the next step

After the user confirms the contract, name the next step. When RPI is already running, return to its
next stage instead.

- When [AGENTS.md](../../AGENTS.md) selects `rpi`, say that RPI comes next and why: the user asked
  for it, or name the open design decisions or stages that call for it.
- Otherwise suggest implementing directly against the contract, and mention `rpi` as an option if
  the user wants staged research and design documents.

## Verify without redefining success

- Keep required evidence distinct from evidence actually collected. Before checks run, criteria are
  pending.
- Report evaluated criteria as **passed**, **failed**, **blocked**, or **awaiting human review**,
  with supporting results or the missing evidence. Reserve **passed** for criteria whose required
  evidence is satisfied; passing automated checks does not substitute for required human acceptance.
- Evaluate both behavior correctness and whether it achieves the agreed user outcome. Report
  incomplete or untested criteria rather than declaring the whole task done.
- When feedback or growing scope changes the target, record the decision, rationale, and approval
  source, and confirm before continuing. Update affected plans, visuals, issues, and checks through
  links to the owning contract. Do not weaken criteria merely to match the implementation.
