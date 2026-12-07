---
name: readiness-report
description:
  "Score how ready a repository is for agents to work in with Factory's 82 readiness criteria: a
  level from 1 to 5, a score and reason for every criterion, and the top fixes. Use when the user
  asks for a readiness report, an agent readiness score, or how ready a repository is for agents,
  or to re-run or compare one."
---

# Readiness report

Adapted from Factory's [Agent Readiness](https://docs.factory.com/agent-readiness/overview) report,
as its `/readiness-report` command ran in December 2026. The report inspects one repository without
changing it, scores the [criteria](references/criteria.md), and gives a level from 1 to 5 with two
or three actions to reach the next one. [readiness-fix](../readiness-fix/SKILL.md) works through
the failures.

Be deterministic: the same repository gives the same report. Prefer existence checks over deep
analysis, and fail a criterion when the evidence is ambiguous.

## Process

### 1. Start

Find the Git repository root and explore the whole repository from there, even when asked from a subfolder, but nothing outside it. Reading this skill's report folder and custom criteria in private context is allowed.

The report needs an `origin` remote. Normalize its URL, SSH or HTTPS, to `<host>/<owner>/<name>`, keeping every group in a GitLab path; this names the repository across reports. Without a usable `origin`, stop and say so. Pass this repository to every forge command, so a fork's `upstream` is never queried by mistake: `gh --repo <owner>/<name>` or `gh api repos/<owner>/<name>/...`, with `GH_HOST` set for a host other than github.com, and on GitLab, `glab -R <path>` for repository commands and `glab api --hostname <host>` with the URL-encoded project path for API calls.

The default branch is the normal target. The report scores the checkout as it is, so when it is on another branch or has uncommitted changes, say so and ask whether to continue. Record the branch, the commit (`HEAD`), whether there are uncommitted changes and whether there are commits not pushed.

Load the previous report for this repository, if any (see "Report files"), and use it as a
baseline:

- Expect the same applications. Change the list only when the repository structure clearly changed,
  and say why.
- Re-check every criterion. Use the previous rationale as a hint for where to look, not what to
  conclude.
- For unchanged evidence, reach the same score. When a score changes, say what changed in its
  rationale, such as "Previously failing, now passes: `.pre-commit-config.yaml` added."

### 2. Scan the repository

Detect the main languages from their manifests and files, such as `package.json`, `pyproject.toml`,
`Cargo.toml`, `go.mod`, `pom.xml` or `Gemfile`. Walk the tree, skipping `.git`, dependency and
build folders, and find the source, configuration, documentation and test folders.

### 3. Discover the applications

An application is a directory that can be deployed on its own: it has its own deployment lifecycle,
builds and runs independently, and serves users or other systems. The test: could this directory
move to its own repository and still work?

- A single-purpose repository, a library or a tutorial collection is usually one application, the
  root.
- In a monorepo, each independently deployable service is one application.
- Shared libraries, utility packages and examples that share infrastructure are not applications.
- With no application found, count the root (`.`) as one.

Record each application's path from the root and a short description from its README or manifest.
The count, N, is fixed for the rest of the report.

### 4. Evaluate the criteria

Evaluate all 82 criteria. For each, record:

- `numerator`: for a `repo` criterion, 1 for a pass and 0 for a failure. For an `app` criterion,
  the number of applications that pass, from 0 to N. `null` only for a criterion marked skippable, when its rule allows a skip. A skip covers the whole criterion: Factory's report has no skip for one application. For example, with two applications where only one has a database, `database_schema` is evaluated and scores 1/2 when that one has a schema.
- `denominator`: 1 for a `repo` criterion, N for an `app` criterion.
- `rationale`: at most 500 characters, citing the evidence, such as a path, a setting or a count.

Run only read-only forge and Git commands, such as `git`, `gh`, `glab` or another forge CLI's status command, in the checkout. Two criteria need more, and run in a copy of the checkout in a temporary folder, dependencies included (for example `rsync -a`), never in the checkout itself:

- `unit_tests_runnable`: the test listing, because collection hooks can write files. Recreate any install bound to the original path inside the copy first, such as a Python editable install, so collection imports from the copy.
- `devcontainer_runnable`: `devcontainer up`. First read `devcontainer.json` and any Compose file. An `initializeCommand` runs on the host, and a bind mount can reach outside the copy; when either is present, ask before running, and without consent score 0 with that reason. Give each check a unique `COMPOSE_PROJECT_NAME`, so it never reuses existing services. Afterwards, even when startup fails, remove what the check created: its containers, and for Compose, `docker compose down --volumes` for that project name only.

Delete the copy at the end. Do not install dependencies or change any file in the checkout; record `HEAD` and `git status --porcelain` before and after, and report any difference.

Run independent groups of criteria in parallel read-only helpers within the
[concurrency caps](../delegated-execution/references/model-policy.md#concurrent-subagents), on
the model policy's `exploration` role. The task owner merges their results.

### 5. Validate

Before scoring, check that the report has exactly the 82 criterion IDs in the criteria list, with
none added or missing; that every `repo` criterion has denominator 1 and every `app` criterion
denominator N; and that only skippable criteria have a `null` numerator. Also check that each numerator is an integer from 0 to its denominator, or `null`. Fix any failure before going on.

### 6. Score

Leave out criteria with a `null` numerator. Each remaining criterion scores
`numerator / denominator`, and every criterion weighs the same, whatever its level. The pass rate is
the average of those scores. For example, criteria scoring 3/5, 1/1 and 0/2 give
(0.6 + 1.0 + 0.0) / 3 = 53.3 percent.

| Pass rate              | Level |
| ---------------------- | ----- |
| below 20 percent       | 1     |
| 20 to below 40 percent | 2     |
| 40 to below 60 percent | 3     |
| 60 to below 80 percent | 4     |
| 80 percent or more     | 5     |

Factory's public documentation describes an older rule, where each level needs 80 percent of the
level below it. Its current command uses the pass rate, and so does this skill.

### 7. Recommend

Pick two or three specific, achievable actions with the most effect on reaching the next level.
Prefer failing criteria at low levels and cheap fixes.

### 8. Save and show

Write the report files below, then show this summary in chat, with links to the saved files:

```markdown
# Level

Level 3

# Applications

1. apps/web - Main Next.js application for the user interface
2. apps/api - Backend API service

# Criteria

**Style & Validation**

- Linter configured: 2/2 - ESLint configured in both applications
- Pre-commit hooks: 0/2 - No Husky or pre-commit configuration found

# Action Items

- Add pre-commit hooks to enforce linting and formatting
- Document the build command in AGENTS.md

# Changes Since Last Report

- pre_commit_hooks: 0/2 → 2/2 (added .husky/pre-commit)
```

Group the criteria by the areas in the criteria list, and give the reason most fully for failing
criteria. List only the criteria and applications that changed since the previous report, and omit
that section when there is no previous report. When the host can show HTML inline, render the
Markdown report as a page with [show-me](../show-me/SKILL.md) instead.

## Report files

Reports are personal context, never written to the repository. Save them under
`readiness/<host>/<owner>/<name>/` in the workspace's private context folder: the workspace folder,
or the root's `notes/<workspace-id>/` in a shared workspace (see
[artifact placement](../references/context-routing.md#place-context-and-artifacts)). Each report
has two files, `<YYYYMMDD>-report.json` and `<YYYYMMDD>-report.md`; a second report on the same day
adds `-2`, `-3`. The previous report is the newest JSON by `created_at`, unless the caller names the report to compare with. readiness-fix uses only a report of the default branch without uncommitted changes.

The JSON keeps Factory's report shape, with the run details beside it. This excerpt shows two of
the 82 criteria:

```json
{
  "repository": "github.com/owner/name",
  "branch": "main",
  "commit": "<full SHA>",
  "uncommitted_changes": false,
  "unpushed_commits": false,
  "created_at": "2026-12-07T10:00:00Z",
  "apps": {
    "apps/web": { "description": "Main Next.js application for the user interface" },
    "apps/api": { "description": "Backend API service" }
  },
  "pass_rate": 53.3,
  "level": 3,
  "report": {
    "lint_config": {
      "numerator": 2,
      "denominator": 2,
      "rationale": "ESLint configured in both applications"
    },
    "branch_protection": {
      "numerator": null,
      "denominator": 1,
      "rationale": "Skipped: no admin access to read branch protection"
    }
  },
  "custom": {},
  "action_items": ["Add pre-commit hooks to enforce linting and formatting"]
}
```

Check that the JSON parses and passes step 5 before saving.

A report older than 30 days is out of date: say so whenever you read one, and offer a new report.
Re-run after infrastructure changes or after readiness-fix.

## Custom criteria

The user may add criteria for the workspace in `readiness/custom-criteria.md` in the same private
context folder. Each has an ID, a name, a level, a scope (`repo` or `app`), whether it may be
skipped, and its pass rule. Custom rules follow the same command limits as the built-in ones. Ask
before adding or changing one. Report custom results under `custom` in the JSON and in their own
section of the summary, and leave them out of the pass rate so levels stay comparable.

## Workspace score

When the workspace has reports for several repositories, the workspace level is the average of each
repository's latest level, rounded down. For example, levels 3, 2 and 3 give Level 2. Report it
only when asked, and name any report that is out of date.
