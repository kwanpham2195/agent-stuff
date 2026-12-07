# Adversarial review

Use within [code review](../SKILL.md) after the Defects, Standards and Spec runs finish, when the user
requests it or the change has material correctness, security, privacy, compatibility, or concurrency
risk. The task owner may reconcile existing evidence or arrange later independent read-only rounds
through an authorized supported harness, including T3. Serialize the rounds under the normal
one-reviewer cap and any lower task or runtime limits. Give each reviewer the same intent, exact
changed-head diff, relevant spec/impact evidence, prior findings/responses, unresolved objections
and bounded report contract. For an independent T3 round, start a fresh delegated task with full
context and its own stable request ID. Do not nest review rounds or invoke an external runner.
Exploration support requires permission in the brief under
[T3 exploration nesting](../../delegated-execution/SKILL.md#t3-exploration-nesting). Reviewers do
not edit, apply changes, or message other owners.

Keep adversarial findings separate from Defects, Standards and Spec until the parent reconciles them against
the current changed-head source and tests. Treat findings as hypotheses, resolve contradictions with
source or authorized checks, and invalidate results when the head changes. Where the review's
authorized probes allow, require each reviewer finding to carry the command it ran, its output, and
the output the intent requires. The parent reruns the command at the current changed head and keeps
the finding only when the output shows the failure and the failure breaks the intent. Within the
adversarial findings, merge those that share a root cause. For each reviewer, report how many of its
findings the parent dropped and why. A finding without a run stays a labeled hypothesis. Reviewer
agreement is evidence strength, not vote-based truth. If authorized independent review capability or
allowance is unavailable, report that missing evidence; inline synthesis may reconcile existing
findings but must not claim independent review.

## Claim checker

Use this brief for one consequential finding from [Aggregate](../SKILL.md#5-aggregate). Give the
checker four inputs:

- The exact reviewed revision and diff command. For uncommitted work, supply the captured diff and
  the relevant source.
- The claim, in one or two sentences.
- Pointers to source lines, checks, logs or the governing requirement.
- The permitted reads and commands, plus a time or run limit.

Use a fresh read-only checker. Omit the finder's reasoning, other findings and prior verdicts. Ask
the checker to try to disprove the claim.

Report `confirmed` when evidence establishes the claim and `refuted` when evidence disproves it.
Otherwise report `unverified` and name the missing evidence. Cite the evidence used.
