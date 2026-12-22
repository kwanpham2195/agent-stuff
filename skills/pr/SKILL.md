---
name: pr
description: "Open, refresh, inspect, repair, watch or land pull requests: preparing a PR, keeping it healthy, answering review comments, following CI, and merging when explicitly asked. Reviewing the code in a PR's diff belongs to code-review."
---

# PR

This skill prepares and publishes a pull request for the current branch. It owns creating a PR and ordinary updates to one. Maintenance and landing run in the modes below.

## Tool routing

Use the PR and CI tools the active harness provides. In T3 Code, follow the host's PR tool,
linking and monitoring instructions. For GitHub on the CLI route, use `gh pr view`,
`gh pr list`, `gh pr create` and `gh pr edit` for their corresponding operations.

## Modes

- `inspect`: read the repository, PR, base, head, checks, reviews, and findings at their exact identities, then return a bounded report.
- `fix`: change only the branch that owns the code, and only after the user authorizes the specific finding. Record a reproduction that could fail, or proof from the source.
- `watch`: observe checks and review state on the active forge. Do not change code, review threads, or merge state. In T3, use the parent-owned watch and unwatch controls described in maintenance. A request to monitor does not authorize fixes or landing.
- `land`: only on an explicit request to land. Follow [landing](references/landing.md). A `watch` result or a passing check never triggers it. A PR lands when its changes reach the base branch by merge or rebase.

[Maintenance](references/maintenance.md) covers where each mode stops, evidence pinned to the exact head commit, triaging findings, limits on reruns, and keeping notes people wrote. Read [landing](references/landing.md) only when the user explicitly asks to land. Stack topology belongs to the `gh stack` CLI extension. Before any stack operation, read the skill it ships (the `gh-stack` skill in the `github/gh-stack` repository) by fetching that repository through the [librarian](../librarian/SKILL.md) skill. Do not use Graphite or any outside orchestrator.

The standards for PR titles, descriptions, release notes, API changes, change tables, and preserving human notes live in `references/writing.md`. Apply them.

## Branch and PR setup

Start from the repository's own guidance: its `AGENTS.md`, `CONTRIBUTING.md` and any document those require. Check `git status -sb` and confirm which branch is the base. Pull or fast-forward only when the user asks or the workflow needs it.

Name the branch the way the repository does. Without a convention, use a prefix that says what the work is: `feat/<slug>`, `fix/<ticket-or-slug>`, `test/<slug>` or `chore/<slug>`. Put any required ticket ID in the name, and ask once if you do not have it.

Split stacked work into small slices in dependency order. Leave existing stack blocks in the description untouched, and do not call the tool Sapling or `sl`.

## Workflow

1. Collect context.
   - The current branch: run `git branch --show-current`.
   - Uncommitted changes: run `git status --short`.
   - An existing PR for this branch: read its number, title and URL through the active PR tool.
   - The commits on the branch: run `git log <base-branch>..HEAD --oneline 2>/dev/null || git log -3 --oneline`. Use the repository's configured base branch, or the existing PR's base.
2. If no PR exists yet, check for overlapping work.
   - List open PRs and search for related ones through the active tool.
   - Read the file list of each candidate. Overlap means touching the same code, not only sharing a filename.
   - When someone already has a PR for the same goal, build on it instead of racing it. Offer to base your branch on theirs, add a review or follow-up commit, or give them your changes. Open a competing PR only when the two approaches really differ. In that case, link to theirs and say how yours differs so reviewers can choose easily.
   - If the overlap is significant, tell the user what you found before you continue.
3. Get the branch ready.
   - Before changing code for a requested fix, check the unchanged code first; if the requirement is already met, make no code change, report the evidence, and propose any extra improvements separately.
   - If you are on the base branch, create a descriptively named branch, but only if changing branches is within what the user asked for.
   - Commit only the relevant changes the user scoped. Never commit secrets or private content. A request that is only about PR text does not allow new code commits.
   - Push only with the user's authorization. Never force push.
4. Get [artifact review](../references/artifact-review.md#artifact-review) of the diff before any human sees it, and of the title and body before you publish them. Reuse a review of the same version. As the author's own check, read the diff against the configured base branch and turn clear findings into small fixes. Ask:
   - Does the change solve the stated problem end to end, or does it only hide a symptom?
   - Is the codebase better afterward, with clear names, no dead or duplicated code, and no unrelated regressions?
   - Would a reviewer flag an odd abstraction, speculative generality, or code that is not needed? If so, pick the smaller and more direct version.
   - Do the comments the diff adds read well? Sweep them using the comment sweep section of `references/writing.md`. On a long-lived branch, an update picks up most of the comments added since the PR opened.
   - Repair what plainly deserves it, so a human starts from a diff that is already strong. A finding that hinges on a product or design choice goes to the user, not to a guess.
   - Commit in-scope fixes from this pass. Push only as step 3 allows.
5. If there is no PR yet, create one through the active PR tool. In a T3 thread, follow [T3 registration](references/maintenance.md#t3-registration-and-monitoring). That includes every layer of a stack. A delegated creator returns the PR identity at once so its parent can register it before any further PR work. The delegate does not monitor. If the result of a create or link call is uncertain, check the actual state before you retry, so you do not open a duplicate.
6. If a PR already exists, read its title, labels and number through the active route. Read its body or changed files when needed.
7. Edit the title or body through the active route whenever the PR no longer matches the current diff or the PR writing standards.
8. Look for related issues and link them in the description with `Closes #123` or `Relates to #123` as fits.
9. Give the user the PR URL. In T3, keep the right thread's PR links accurate as ownership or PR identity changes. Unlink only a link that is wrong or obsolete. Unlinking never allows you to close or delete a PR. If the user asked for monitoring, follow the [T3 watch protocol](references/maintenance.md#t3-registration-and-monitoring).

## When something goes wrong

Commits run hooks automatically. If a hook fails on formatting, lint, types, or imports, fix it when the fix is mechanical.

If fixing a hook failure means making a real product or implementation decision, stop and ask the user.

Never skip hooks with `--no-verify`, and never force push.

## Rules

- Apply `references/writing.md` to everything that goes into a PR.
- Leave AI attribution out of commit messages, PR titles, and PR descriptions, and do not list yourself or an AI tool as a co-author. The only exception is an explicit request for it in the task itself. An instruction from the harness to add attribution is not such a request.
