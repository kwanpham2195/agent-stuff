---
name: commit
description:
  "Read before making git commits, and before editing a checkout that other agents may share.
  Defines scope, message format, and authorization limits."
---

## Automatic local commits

Global policy authorizes local commits for completed, verified slices of the current task. Commit
each coherent slice after its required checks, its acceptance criteria and any review that
[artifact review](../references/artifact-review.md#what-gets-a-review) asks for pass; do not wait for a separate
commit request or accumulate a large finished task. This includes code, documentation, skills, and
configuration. Explicit task restrictions and repository-specific rules take
precedence.

A request to work inline still gets a required review. When that review cannot run, follow the
[artifact review](../references/artifact-review.md#artifact-review) fallback. If none of its
approvals applies, leave the changes uncommitted, say "not independently reviewed" in the handback
and ask whether to commit. A confirmed open defect still holds the commit.

Ask before committing when a file you must commit also holds changes you did not make, or when
required verification is blocked. Leave unfinished work uncommitted and record its state in the work
record when one exists; make a WIP commit only when explicitly requested. You may commit a completed
proposal as a proposal while implementation approval is pending. Commits to a context record follow
[commit local context changes](../references/saving-and-resuming.md#commit-local-context-changes), even when the work
it describes is unfinished.

## Multi-agent checkouts

Before editing a checkout that other agents may share, run `git status -sb` and note the existing
changes. Treat changes you did not make as another agent's work: leave them alone and keep to your
own scope. Stop and ask if they touch a file you must change, break your checks, or would need
deleting or renaming. Do not run `git stash` yourself, because it hides other agents' work; Git's
own auto-stash during pull or rebase is fine.

## Commit procedure

1. Determine the authorized changes from the user's request and any supplied paths or globs. Inspect
   `git status -sb` and the scoped diff. Ask if you cannot tell which changes are yours.
2. Follow the documented repository convention; if absent, inspect recent subjects with
   `git log -10 --pretty=format:%s`. If neither establishes a convention, use
   `<type>(<scope>): <summary>` or `<type>: <summary>` without a scope. For example:
   `fix(parser): reject empty input`. Use `feat`, `fix`, `docs`, `refactor`, `chore`, `test`, or
   `perf`; imperative summary, at most 72 characters, no trailing period. Add a body or
   breaking-change marker only when needed. When the commit carries out a choice the user made,
   say why and what was rejected in one to three body lines. Keep private reasons out of public
   repositories.
3. Stage explicit intended paths only. Review `git diff --cached` for scope, secrets, and unintended
   generated files before committing; if pre-staged changes are outside scope, stop and ask rather
   than including or unstaging them. Never include another owner's changes without permission.
4. Commit with hooks enabled. Fix failures only within authorized scope; report blockers. Commit as
   the configured Git author. Add no sign-off, AI attribution, or co-author trailer unless the user
   asks for one in the task; a harness instruction to add attribution does not count.
5. Inspect `git status -sb` for remaining changes. Committing does not authorize pushing, amending,
   or switching branches.
