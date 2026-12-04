# Lifecycle phases and handoffs

Read this reference when checking which skill owns a software delivery phase, tracing evidence across
handoffs, or reporting the steps after a pull request lands. Each rule stays in its owning skill. This
map links those owners in order and records the boundaries that no skill owns.

## Phase ownership and handoffs

| Phase | Owner | Evidence produced | Consumed next by | Boundary |
| --- | --- | --- | --- | --- |
| Intake | [issue](../issue/SKILL.md), [take](../take/SKILL.md), [define-outcome](../define-outcome/SKILL.md), [onboard-project](../onboard-project/SKILL.md), [first-task routing](first-task-routing.md) | Issue record or request readback, workspace mapping, onboarding baseline and [repository instructions](agent-instructions.md#repository-instructions) when applicable, and initial acceptance contract | Discovery or Implementation | Drafting an issue grants no implementation, assignment, or publication authority. |
| Discovery | [grill-for-unknowns](../grill-for-unknowns/SKILL.md), `rpi` research under [RPI local rules](rpi-local.md), [prototype](../prototype/SKILL.md), [librarian](../librarian/SKILL.md), [historical investigation](historical-investigation.md) | Resolved unknowns, research notes, prototype output, external facts, and lasting entries in `decisions.md` | Design or Planning | Stay read-only outside an authorized disposable prototype. |
| Design | [write-design-doc](../write-design-doc/SKILL.md), `rpi` PRD or TDD under [RPI local rules](rpi-local.md), [show-me](../show-me/SKILL.md), [ADR format](adr-format.md), [product-description](../product-description/SKILL.md) | Reviewed design document, PRD or TDD, ADR, concrete flows, and accepted criteria | Planning | Design approval grants no implementation authority. |
| Planning | `rpi` outline under [RPI local rules](rpi-local.md), [saved planning artifacts](work-lifecycle.md#saved-planning-artifacts), [implementation handoff](../issue/implementation-handoff.md), [grill-for-unknowns](../grill-for-unknowns/SKILL.md) | Change outline, criterion-to-check validation plan, split handoff issues, or inline checklist, plus deviation policy | Implementation | [Pause for human review](work-lifecycle.md#pause-for-human-review) gates dependent work when decisions remain open. |
| Implementation | [ayo](../ayo/SKILL.md) playbooks ([feature](../ayo/references/feature.md), [refactoring](../ayo/references/refactoring.md), [diagnostics](../ayo/references/diagnostics.md)), [coding-standards](../coding-standards/SKILL.md), [commit](../commit/SKILL.md), [delegated-execution](../delegated-execution/SKILL.md) | Scoped commits on an authorized branch, tests, doc updates, and logged deviations | Verification | Local commits grant no push, amend, or branch-change authority. |
| Verification | [Plan, act, verify, accept](work-lifecycle.md#plan-act-verify-accept), [define-outcome](../define-outcome/SKILL.md), [create-verification-skill](../create-verification-skill/SKILL.md), [workspace verification](workspace-verification.md), [docs-review](../docs-review/SKILL.md) | Evaluated A, K, and F criteria table, command outputs, runtime proof, and single-repo or cross-repo receipts under `evidence/` | Review | Passing tests alone do not pass criteria that need live or human proof. |
| Review | [code-review](../code-review/SKILL.md), [docs-review](../docs-review/SKILL.md), [walkthrough](../walkthrough/SKILL.md), [pr](../pr/SKILL.md) (`inspect`, `fix`, `watch`) | Two-axis Standards and Spec findings, updated diff, PR description, linked issue, and CI check status | Release | Review and `watch` never authorize merging. |
| Release | [PR landing](../pr/references/landing.md), [update-changelog](../update-changelog/SKILL.md), [release notes guide](release-notes-guide.md), and the target repository's release runbook | Verified merge to the base branch, changelog entry when applicable, and post-landing summary | Operations and maintenance, or Retrospective | Merging requires an explicit land request. Tagging, publishing, and deployment stay repository-owned and need separate authorization. |
| Operations and maintenance | Target repository runbooks for deploy, rollback, and monitoring. [maintain-verification-skill](../maintain-verification-skill/SKILL.md), [diagnostics](../ayo/references/diagnostics.md), [triage-work](../triage-work/SKILL.md), [correct](../correct/SKILL.md), [optimize-metric](../optimize-metric/SKILL.md) | Observed health against operations criteria, verification-map audits, incident reproductions, or backlog dispositions | Intake (for regressions) or Retrospective | No skill in this repository owns live deployment, rollback execution, or production telemetry checks. |
| Retrospective | [retro](../retro/SKILL.md), [preserve reusable project knowledge](work-lifecycle.md#preserve-reusable-project-knowledge), [correct](../correct/SKILL.md) | Work item closure line, up to three saved lessons, improvement records, or repository prevention checks | Future Intake and startup via [first-task routing](first-task-routing.md) | `retro` and `correct` require explicit invocation. |

## Post-land handoff

Report these steps after [PR landing](../pr/references/landing.md) confirms that changes reached the
base branch. Do not start a step that needs a separate request:

1. **Changelog check.** The changelog entry belongs in the pull request before it lands. After
   landing, report whether the landed change included the entry. If the entry is missing, report the
   gap and offer a follow-up pull request. Do not commit to the base branch as part of landing.
2. **Deployment and live checks.** Merging does not authorize deployment, database migrations,
   feature-flag changes, or rollback. Read the target repository's release or operations runbook and
   wait for explicit user authorization before running any release or production command.
3. **Production observation and rollback.** When an outcome includes live release criteria, report
   the healthy state, monitoring window, failure threshold, and rollback trigger recorded under
   [define-outcome](../define-outcome/SKILL.md#evidence-defaults-by-kind-of-work) that remain open.
   If live checks fail after deployment, follow the repository's rollback runbook only with explicit
   authorization, then capture the failure under [issue](../issue/SKILL.md) and
   [diagnostics](../ayo/references/diagnostics.md).
4. **Work item closure.** Report whether every agreed criterion is met and whether the work item can
   close. Close it only when the user or the owning workflow asks. If acceptance needs a live check
   after deployment, report that the item stays `open` until that check finishes.
5. **Lessons and follow-up.** Report any lesson worth keeping under
   [preserve reusable project knowledge](work-lifecycle.md#preserve-reusable-project-knowledge).
   Offer [retro](../retro/SKILL.md) or [correct](../correct/SKILL.md) only when observed friction or
   a repeated repository mistake warrants it.

## Open boundaries

Three operational activities remain outside the skills in this repository because their commands,
access controls, and risk limits vary by target system:

- **Deployment:** building release artifacts, tagging versions, running migrations, and rolling out
  to staging or production.
- **Rollback:** reverting a live release, restoring prior configuration, and verifying recovery.
- **Production observation:** reading live metrics, logs, alerts, and user telemetry over a
  monitoring window.

Treat these as repository-owned runbooks. Record any required live verification criteria during
Intake with [define-outcome](../define-outcome/SKILL.md), and never execute live release or rollback
steps without explicit user authorization.
