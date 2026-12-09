---
name: readiness-fix
description:
  "Fix the failing criteria from the latest readiness report through pull requests, then re-run the
  report to confirm. Use when the user asks to fix readiness failures, raise a repository's
  readiness level, or act on a readiness report's action items."
---

# Readiness fix

Adapted from the [`/readiness-fix`](https://docs.factory.com/agent-readiness/readiness-report)
command in Factory Desktop 1.28.0. Work through the failures in the latest
[readiness-report](../readiness-report/SKILL.md) for one repository.

It differs from Factory's command on purpose. Factory can fix without a report, asks for one
category and then one criterion when no focus is given, and fixes matched failures in sequence in
the session. This skill always starts from a clean default-branch report, so the re-run shows what
changed, proposes a list to choose from, and delivers each fix as its own pull request.

## Process

1. **Read the latest report** for the repository from the folder readiness-report names, using only a report of the default branch without uncommitted changes. Check that its commit is on the current default branch. This report is the baseline for the whole run. If there is no such report, run readiness-report on a clean checkout of the default branch first. If it is older than 30 days, say so and offer a new report
   before fixing anything.
2. **Choose what to fix.** A criterion is failing when its numerator is below its denominator; a
   `null` numerator marks a skipped criterion, not a failing one. Leave out custom criteria. Use the user's focus,
   such as a category, a level, or criteria identified by ID, name, or meaning. Tell the user when
   a requested criterion already passes or when no known criterion matches their request. Omit both
   from the fix list. If a requested criterion is missing from an older report, offer to refresh
   the report before choosing a fix for it.
   Without a focus, propose the report's action items, then the other failures, lowest level first.
   With or without a focus, re-check candidates against the current default branch before proposing them. Drop criteria that
   already pass. Show what each remaining fix changes and ask as [decisions](../decisions/SKILL.md) says
   which to fix.
3. **Fix each criterion,** one, or a few closely related ones, per pull request:
   - Start each fix on its own new branch from the current default branch, with the user's consent
     to create branches. Then follow the [pr](../pr/SKILL.md) skill for the commits and pull
     request, and the repository's own conventions for the change.
   - A forge setting, such as branch protection or secret scanning, changes the forge, not the code.
     Show the exact forge command, `gh` or `glab`, and run it only after the user approves it, then read the setting back to confirm it changed.
   - When a criterion accepts several kinds of evidence, offer the paths that fit the repository and
     use the one the user approves.
   - Do not invent facts the repository cannot confirm, such as owners for `CODEOWNERS` or the
     values in `.env.example`. Ask for them, or leave the criterion for the user.
   - Criteria that need product or infrastructure decisions, such as `feature_flag_infrastructure`,
     `product_analytics_instrumentation` or `progressive_rollout`, get a proposal in chat instead of
     a change unless the user asks for one.
   - Inspect the code and configuration that the criterion depends on. Make a working improvement
     that addresses the criterion and keep unrelated refactoring out of the change.
   - Reject placeholder files, stub configurations, changes that technically pass a criterion without useful
     behavior, and metric-only edits. Keep checks enabled, and do not add skip markers to get a pass.
     An empty `test.js`, an `.eslintrc` that turns off every rule, and `// @ts-nocheck` all fail
     this standard. Write unit tests with meaningful assertions for existing code, configure ESLint
     rules for the project's language and framework, or add TypeScript types that improve type
     safety when those changes address the criterion.
4. **Check each fix** against its [criterion](../readiness-report/references/criteria.md) before
   opening the pull request. Run the linter for `lint_config` fixes, the tests you add, or the check
   appropriate to the fix. Some results appear later. A new CI check runs on the pull request, a
   review bot posts on a later pull request, and dependency automation opens its first update
   after merge. Verify configuration first. Confirm each result when it appears and report what is
   still pending.
5. **Re-run the report** after the pull requests merge and any approved setting changes are
   confirmed, or on a fix branch when the user asks. Name the baseline from step 1 as the report to compare with, so its "Changes Since Last Report" section shows what this run moved.

Briefly explain what each fix changed and how it improves the repository. Report the pull requests
opened, the setting changes made, the criteria each one fixes, the criteria left for the user and
why, and the level before and after.
