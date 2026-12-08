# Changelog

## Unreleased

- Added `simplify`, adapted from Factory: three reviewers, in parallel where the runtime allows,
  check a finished change for reuse, compatibility provenance and efficiency, then the agent fixes
  the verified issues. It runs only when you name it, and `ayo` routes cleanup requests to it. In
  Claude Code it replaces the bundled `/simplify`.
- Made `onboard-project` offer optional setup in one question after the baseline: a repository
  `AGENTS.md`, worktree setup, a verification skill, a workspace model policy, workspace memory and
  sharing.
- Added an optional security pass to automatic pull request review. It defaults to off.
- Defaulted automatic review to P0 through P2 and excluded generated, build, coverage and lock
  files. Configs without `min_priority` now drop P3 findings and keep findings that have no priority.
  Configs without `ignore_paths` now use the default skip list. Both filters are configurable.
  An enabled security pass still checks changed lockfiles.
- Pinned pull request review rules to the pull request's base commit.
- Allowed read-only review helpers in unattended pull request reviews.
- Limited CVE remediation to three assigned fix agents and queued additional tasks.
- Set mission workers to Sol medium and validators to Terra high by default. Missions still
  require distinct worker and validator models.
- Added the `review-recall` role (Terra high). Defect review's first-pass reviewers now use it instead of `review`.
- Reserved repository fixes for implementation workers during mission validation.
- Restored the recorded enabled state after updating a triage schedule.
- Required a configured status check before CVE remediation can automatically merge a low-severity fix.
