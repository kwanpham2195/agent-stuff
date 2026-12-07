---
name: readiness-fix
description:
  "Fix the failing criteria from the latest readiness report through pull requests, then re-run the
  report to confirm. Use when the user asks to fix readiness failures, raise a repository's
  readiness level, or act on a readiness report's action items."
---

# Readiness fix

Adapted from Factory's [`/readiness-fix`](https://docs.factory.com/agent-readiness/readiness-report)
command. It works through the failing criteria in the latest
[readiness-report](../readiness-report/SKILL.md) for one repository, one at a time, like a normal
coding session.

## Process

1. **Read the latest report** for the repository from the folder readiness-report names, using only a report of the default branch without uncommitted changes. Check that its commit is on the current default branch. This report is the baseline for the whole run. If there is no such report, run readiness-report on a clean checkout of the default branch first. If it is older than 30 days, say so and offer a new report
   before fixing anything.
2. **Choose what to fix.** A criterion is failing when its numerator is below its denominator; a
   `null` numerator is skipped, not failing. Leave out custom criteria. Use the focus the user gave,
   such as an area, a level or a list of criterion IDs. Otherwise propose the report's action items,
   then the other failures, lowest level first. Before proposing them, re-check the candidate criteria against the current default branch and drop any that already pass. Show the list with what each fix changes, and ask with the harness's question tool which to fix.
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
4. **Check each fix** against the criterion's rule in the [criteria](../readiness-report/references/criteria.md) before opening its pull request. Some evidence exists only after the change is live: a new CI check runs on the pull request, a review bot posts its first review on a later pull request, and dependency automation opens its first update after merge. Check the configuration first, then confirm the observable result when it appears, and say which results are still pending.
5. **Re-run the report** after the pull requests merge and any approved setting changes are
   confirmed, or on a fix branch when the user asks. Name the baseline from step 1 as the report to compare with, so its "Changes Since Last Report" section shows what this run moved.

Report the pull requests opened, the setting changes made, the criteria each one fixes, the criteria
left for the user and why, and the level before and after.
