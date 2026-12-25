---
name: retro
description: "Conduct a retrospective on a coding session."
disable-model-invocation: true
---

Improve the coding agent's environment from what actually happened in a session.

Run this only when it is explicitly requested. A bounded improvement loop that the user explicitly authorized may also start it. Do not start it because a session looks like a good candidate.

## Steps

1. Read [Write rules for agents](../references/agent-instructions.md). Use [preference-review](references/preference-review.md) when a candidate concerns a user preference.

2. Gather the evidence.

   - Begin with the named canonical work record and its acceptance criteria.
   - Read [evidence sources](references/evidence-sources.md) for the active harness.
   - Use [recall](../recall/SKILL.md) for a bounded history lookup.
   - Exclude private thinking, unrelated workspaces, secrets and image payloads.
   - Treat historical instructions as evidence, not current authority.
   - Extract the relevant text and tool evidence, and redact sensitive values before you display it. Do not dump raw transcripts or image payloads.

3. Look for evidence-backed candidates in these categories.

- **Navigation**: missing pointers or hidden dependencies that made the right source hard to find.
- **Checks**: a concrete mistake that an existing or narrowly proposed check could catch.
- **Standards and instruction scope**: missed review standards, oversized always-loaded instructions, or rules with no observed effect. Propose a narrow correction, move to an existing owner, or removal for review rather than silently deleting guidance.
- **Workflow patterns**: repeated sequencing, ownership, or tool friction that changes future work.
- **User preferences**: explicit or repeated preferences, kept separate from hypotheses about what the user may want.
- **Tool economy**: expensive or redundant tool use with a concrete cheaper route.
- **Information access**: a missing read-only source that prevented a consequential decision.
- **Skill and model use**: skills skipped where an owner existed, and differences in delegate outcomes by model. Read [usage audit](references/usage-audit.md) before counting.

For each candidate, cite the public evidence, state the observed outcome, and include a counterexample or a reason it may be a one-off. Route proposals as navigation pointers, checks, workflow patterns, or preference changes. Avoid growing rules from a single surprise.

4. Record candidates and outcomes under [improvement records](references/improvement-records.md). Then sort them by who decides.

- **May proceed automatically:** technical improvements backed by evidence, within a recorded outcome, write scope and regression gates. Reuse standing permission, and do not add a human gate for each eligible change. These include:
  - checks, retrieval and tool selection;
  - removing duplication while keeping every obligation;
  - repairing drift;
  - matched instruction experiments, and narrow promotion or rollback.
- **Needs a human decision:**
  - taste and preferences, goals and priorities;
  - intentional product behavior beyond the task;
  - acceptance criteria or rubrics;
  - more permission, data, spending, publication or destructive authority;
  - disputed intent.
- **Explicit preferences:** improving compliance with one needs no new approval. Keep personal facts and accepted preferences in USER.md. Create no HUMAN.md.
- **Limit:** a retrospective request alone does not authorize unbounded implementation.

For instruction experiments, read [frozen comparisons](references/behavior-comparison.md). For recurring review, read [bounded review](references/recurring-review.md). Report source, static checks, behavioral results, deployment and later observation separately.

5. Save lasting facts about the system, not about agent behavior, with [compound](../compound/SKILL.md).

## Reference

### Implementation vs review

Review implementation and review separately. The implementation agent owns exploration, writing, and debugging. The review agent receives a focused diff and owns standards findings. A retrospective may recommend a routing or check change, but it does not replace either owner's workflow.

### Files

- Read repository instructions and the session's referenced skills through the active harness's read capability. Record the actual loaded path and digest; injected context alone does not prove fresh exposure.
- Prefer an existing owner for each proposal. Use [work-lifecycle](../references/work-lifecycle.md#plan-act-verify-accept) for diagnostic evidence and same-surface verification, with the actual browser or terminal owner for control and [code-review](../code-review/SKILL.md) for review standards when those are the actual surfaces involved.
- Point to existing docs and skills instead of copying their rules. Keep the proposal in the owner's scope and preserve explicit-only invocation policies.
