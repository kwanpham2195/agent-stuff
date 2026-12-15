---
name: grill-for-unknowns
description:
  "Check a plan against docs and source before complex or unfamiliar work. Use for vague designs,
  unfamiliar dependencies, requests for more rigorous planning, failed assumptions, or before a
  long delegated run."
license: MIT
---

Before building, identify the questions whose answers could change the plan. Ask the user to
resolve only the decisions that require their judgment. When the plan stalls on an apparent tool,
API or library limit, use [first-principles](../first-principles/SKILL.md) before accepting it.

A subagent that runs this skill returns its questions and its unknowns list to its parent. Only the
parent asks the user.

Apply [Writing reviewable artifacts](../references/writing.md) to the plan and the report shown to
the user.

## Map and territory

- **The map** is what you hold now: the request, the plan, assumptions, skills, prior context, doc
  excerpts and your mental model.
- **The territory** is the real codebase, product constraints, APIs, docs, the user's taste, the
  deployment environment and the ways it fails.
- **Unknowns** are the gap between the two.

Ground each question in evidence and record decisions as they are made.

## When to use

Use it when:

- The user says not to rush, asks for a stronger plan or wants a rigorous pass before delegating.
- The work depends on unfamiliar docs, APIs, libraries, platform behavior or source conventions.
- The request is a vague design wish. The user can recognize a suitable result when shown an example
  but cannot specify it yet.
- You are about to start a long delegated run.
- An earlier attempt failed or stalled on assumptions, generic best practice or missed constraints.
- You review a plan, spec or PR and need to test its hidden assumptions before merge.

Do not use it when:

- The task is trivial, mechanical or already has unambiguous acceptance criteria.
- The user wants immediate execution and a wrong assumption would be cheap to correct.
- One tool call answers the question.

## Where it fits

This skill supplies the questions and the unknowns pass. It does not add a stage.

- Stay in read-only exploration and planning until every material unknown is resolved, defaulted or
  accepted as a labeled assumption.
- [define-goal](../define-goal/SKILL.md) owns the acceptance contract. The unknowns you find
  become its unresolved `Decision` (or reversible defaults), `Constraints` or `Out of scope`
  bounds, and `Appetite and stop when` triggers on bigger goals.
- Follow the stage order from [rpi](../rpi/SKILL.md) when it applies. Use this skill inside its
  research and design steps.
- Before building, ask the user to confirm only the open assumptions and proposed criteria, as
  define-goal's [Check and confirm](../define-goal/SKILL.md#check-and-confirm) says. Existing
  explicit requirements need no redundant approval, so build within the existing authorization when
  nothing is open. The user can also authorize proceeding with labeled assumptions.
- When the user says not to ask yet during a discussion, hold the questions in the queue and keep
  gathering evidence.

## Procedure

1. **Restate the map.** Summarize the request, the intended outcome and what is already known.
2. **Read the territory.** Inspect the relevant docs, source, tests and config before asking. See
   [gather evidence first](#gather-evidence-first).
3. **List the unknowns.** Classify them with the [taxonomy](#unknowns-taxonomy). Keep the list in
   the work record when a work item exists, and in chat otherwise.
4. **Challenge fuzzy terms.** Compare the user's words with code identifiers, docs and product copy.
   When a term is overloaded or conflicts, say so at once and propose one meaning. Record a settled
   term in the repository's existing glossary, such as `CONTEXT.md`, only if one exists and it owns
   domain vocabulary. Do not create a glossary file.
5. **Ask for one decision at a time.** Follow [ask only what matters](#ask-only-what-matters).
   Resolve decisions that other questions depend on first.
6. **Default the low-risk unknowns.** Pick a sensible default and label it an assumption instead of
   blocking.
7. **Record the outcome.** Save what the work needs in its work record. Record a lasting choice
   between real alternatives in the workspace `decisions.md`. See
   [Accepted decisions](../references/context-routing.md#accepted-decisions). Only the parent
   records it. Subagents propose.
8. **Write the plan** with the [plan requirements](#plan-requirements).
9. **Confirm** the open assumptions and proposed criteria, if any, before building.

End the questioning once each material unknown has been resolved, given a safe default or
accepted as an assumption. Report how many material unknowns still need a decision as that count
falls.

## Unknowns taxonomy

Show this table when the task is ambiguous enough to justify it.

| Type             | Meaning                                                                 | How to expose it                                                                        | Example                                                                 |
| ---------------- | ----------------------------------------------------------------------- | --------------------------------------------------------------------------------------- | ----------------------------------------------------------------------- |
| Known knowns     | Requirements already stated or proven by docs or source                 | Restate and cite                                                                        | "Use Stripe Connect. The webhook endpoint already exists."              |
| Known unknowns   | A decision someone knows is unresolved                                  | Ask a targeted question or choose a labeled default                                     | "Should refunds sync one way or two ways?"                              |
| Unknown knowns   | Criteria the user can recognize in an example but has yet to articulate | Prototype, sketch, example or reference                                                 | "This dashboard feels too enterprise. Make it more like an operator's." |
| Unknown unknowns | Constraints or options nobody has considered yet                        | Blindspot pass over docs, source, tests and the internet. Ask experts. Search prior art | "The API rate limit makes this sync design impossible."                 |

## Gather evidence first

Before asking the user to decide, inspect the ground truth you can reach:

- Official docs for the libraries, platforms and APIs involved.
- Local source: routes, models, schemas, migrations, tests and config.
- Existing project conventions and similar implementations.
- Error logs, CI failures, issue comments, PR diffs and earlier notes.
- Reference implementations the user points to, even in another language.

Fetch docs that are missing but retrievable. When a doc cannot be reached, say so and mark the claim
unverified. Facts belong to the territory. Decisions belong to the user.

## Ask only what matters

A good question has all three properties:

- **Material.** The answer could change the architecture, scope, UX, data model, security,
  permissions or acceptance criteria.
- **Grounded.** It points at doc or source behavior or at a concrete uncertainty. It is not
  preference fishing.
- **Answerable.** The user can choose an option, approve a default or supply a reference.

Bad questions:

- An obvious preference a competent agent can default.
- An exhaustive questionnaire before any research.
- A question the code or docs can answer.
- A request to describe a preference that the user can only recognize in an example. Use a
  prototype or a reference to discuss that preference.
- An open "anything else?" with no context.

Ask as [decisions](../decisions/SKILL.md) says. When an answer blocks progress, ask one question in
this shape:

```text
Blocking question: <question>
Why it matters: <what changes if the answer is A or B>
Evidence: <doc, source, test or reference>
Recommended answer: <default and why>
If you don't care: I'll proceed with <default>.
```

Keep useful but non-blocking questions in the queue. Ask the next unresolved material decision
first.

Budget and exit rules:

- Ask about five blocking questions per session. Ask the user before going past that.
- Once no blocking question remains, present the remaining low-risk unknowns as one list of
  assumptions for the user to veto.
- If the user wants fewer questions or their replies turn short or impatient, stop asking about low-risk choices. Present the proposed
  defaults together so the user can correct them. Surface any decision that still blocks work.

## Blindspot pass

Run it when the user enters an unfamiliar domain, an unfamiliar part of the codebase or a high-stakes
integration. Search the docs, source and tests for unknown unknowns that could change the plan.
Include the documented limits and known failure modes of load-bearing dependencies. Explain each in
plain language, rank by implementation risk and say how to resolve it cheaply.

```md
## Blindspot pass

### Highest-risk unknown unknowns

1. <unknown>
   - Why it matters:
   - Evidence:
   - Cheap resolution:
   - Who or what can settle it: user, agent, docs or prototype

### Likely safe assumptions

- <assumption>: why it is safe and how to verify it later

### Questions worth asking now

1. <one material question>
```

## Unknown knowns

When the user will recognize the right answer by sight or behavior but cannot specify it:

- Build cheap prototypes before wiring real systems, with the [prototype](../prototype/SKILL.md)
  skill. For example, a single file with fake data that shows three distinct directions.
- Offer directions that differ in a meaningful way, not small variations.
- Ask the user to react to examples, screenshots, demos or reference source. For example, two or three
  similar modules in the repository plus one external reference, then ask which behavior to match.
- Write the user's reactions down as explicit criteria. When a test cannot check quality, distill the
  reactions into a short rubric. The rubric becomes the verification gate.

## Plan requirements

Lead with the decisions most likely to change:

1. **Decision surface.** Data model, type interfaces, permissions, user flows, API semantics and
   migration strategy.
2. **Evidence.** The docs and source that justify the plan.
3. **Open questions.** Only material unknowns, ranked by risk.
4. **Resolved assumptions.** Low-risk defaults you will use unless the user corrects them.
5. **Prototype and reference artifacts**, when relevant.
6. **Steps.** Small and ordered, each with a verification gate.
7. **Deviation policy.** What the implementer does when the territory contradicts the map.

## Deviation policy

Follow the [delegated brief guidance](../delegated-execution/SKILL.md#unknowns-and-deviations).

## Calibrate the constraints

- **Too specific.** The agent follows instructions even when a pivot would be better. Define the
  goal, the constraints and the continue and stop rules. Leave room for judgment.
- **Too vague.** The agent falls back on generic best practice that may not fit the product or
  codebase. Give references, docs, taste examples and acceptance criteria.

## Verification checklist

Before planning ends and building starts:

- [ ] The relevant docs, source, tests and config were inspected, or the lack of access is stated.
- [ ] Known knowns, known unknowns, unknown knowns and suspected unknown unknowns are listed.
- [ ] Each blocking question is material and carries a recommended default.
- [ ] Low-risk unknowns are labeled assumptions and do not block progress.
- [ ] The plan leads with the decisions likely to change, not mechanical steps.
- [ ] The deviation policy is explicit for long runs and subagents.
- [ ] Verification gates exist before implementation begins.

Before the work is reported done:

- [ ] Deviations and newly found unknowns were logged.
- [ ] Checks and manual verification were run and reported.
- [ ] Remaining assumptions are visible.

## Report after the work

Report to the user with the [define-goal](../define-goal/SKILL.md) checks (`Done when`, `Still works`, `Must not happen`), and add:

- What changed and why.
- Which unknowns were resolved.
- Which assumptions remain.
- The docs and source evidence for important behavior.
- The verification that was actually run, with results.

When the user needs to understand the change before merge, use [walkthrough](../walkthrough/SKILL.md) or
[show-me](../show-me/SKILL.md). Offer a short quiz only if the user asks. Every quiz item must be
answerable from the report.
