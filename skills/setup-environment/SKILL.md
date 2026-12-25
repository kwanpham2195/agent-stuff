---
name: setup-environment
description: "Write, rehearse and save a setup script and one check per repository so a fresh T3 Code worktree reaches a working baseline before its agent starts. Use when the user asks to set up an environment or worktree setup, or when onboarding offers it."
disable-model-invocation: true
---

# Set up an environment

A fresh worktree has the code but none of the installed dependencies, generated files or warm
build caches of the main checkout. An agent that starts there spends its time on setup, or reports
a setup failure as a failure of its change. This skill writes one setup script and one check per
repository, rehearses them from empty build caches in the environment a delegate receives, and
saves the setup as a T3 Code project action that runs on every new worktree.

Read [onboard-project](../onboard-project/SKILL.md) first when the workspace has no onboarding
baseline yet. Tools missing from the machine belong to the machine's own configuration, not to the
setup script.

## How T3 Code runs the setup

T3 Code runs a project action marked `runOnWorktreeCreate` in a new worktree, with the worktree as
its working directory and `T3CODE_PROJECT_ROOT` and `T3CODE_WORKTREE_PATH` set. With
`async: false`, the agent waits until the action exits, and a nonzero exit stops the thread before
the agent starts. These limits apply:

- Only project actions run: actions imported from `t3.json` or defined in **Settings → Projects →
  Actions**. The `scripts` in a committed `t3.json` do not run until they are imported into that T3
  Code project on that machine; its other settings, such as worktree defaults, apply without an
  import. The import list hides a file action when an existing action has the same command or the
  same name, ignoring case.
- T3 Code runs only the **first** action marked `runOnWorktreeCreate`. A second one is listed but
  never runs.
- Whether the action runs for a worktree an agent creates depends on the requesting thread's access,
  interaction mode and any administrator or link limits; it is skipped below **Full access**. Do not
  predict it from the delegate's access alone. Use the setup result the launch reports.
- In a project that tracks several repositories, T3 Code reads only the project folder's `t3.json`.
  Nested repository `t3.json` files are ignored.
- T3 Code can run the action again on a worktree it recreates, so the script must be idempotent.

## Prepare the selected repositories

Write one portable Bash setup script for **all** assigned repositories, plus one check per
repository. Put the setup steps in that single script. A definition file or wrapper that relies on
other scripts outside the saved location cannot reproduce the setup on a fresh worktree. Start the
script with `set -euo pipefail`, so the saved action fails on the same errors the rehearsal catches.

Before inspecting project files or installing dependencies, confirm the assigned repositories:

- List each repository's identity (its `origin` URL without credentials), its root and its `HEAD`
  revision. Check all selected roots and origins before continuing.
- If an assignment is missing or ambiguous, or a target is a different checkout, a symlink, a folder
  shared with the main checkout, or holds other user files, stop and report it. Do not remove it or
  guess a new location. A setup that covers only some repositories is not a successful setup.
- Put the same guard at the top of the saved script. A later launch can select fewer repositories
  than the rehearsal did, and the action still runs, so the script checks each expected repository
  is present at its path and is not shared with the main checkout, and exits nonzero before
  installing anything when one is missing or unexpected.

Never request, embed or print tokens, credential-bearing URLs or Git configuration dumps. A setup
that needs credentials, a `.env` file or seed data the repository does not provide is a limit to
report, not something to put in the script.

## Choose where the setup lives

Ask the user when it is not already decided. Recommend the repository route when the repository
accepts it.

- **Repository.** The project folder is a Git repository that accepts a `t3.json`. Commit `t3.json`
  at its root with one action that runs the setup script, and commit the script and any check
  script beside it. For example:

  ```json
  {
    "scripts": [
      {
        "name": "Setup",
        "command": "bash scripts/setup-environment.sh",
        "icon": "configure",
        "runOnWorktreeCreate": true,
        "async": false
      }
    ]
  }
  ```

  Follow the repository's own convention when it already has a setup command, such as `make setup`.
  A repository that tracks sibling repositories can still take this route, because its own
  `t3.json` is the project folder's.

- **Local.** The repository will not take a `t3.json`, or the project folder is a plain folder with
  no repository to commit into. Keep the setup script and any check script in the workspace records
  and register a local project action whose command runs the script from there. The action runs in
  the worktree, so the script works from that directory or `T3CODE_WORKTREE_PATH`. Keep the
  machine-specific path in the local action only. This setup reaches only this machine. The
  rehearsal child cannot reach the final path before it is saved, so it runs the identical script
  from a copy in its own worktree, with the same invocation and working directory. Record that
  substitution, and after saving, confirm the action's command points at the approved file.

## Install project dependencies

- Install each repository's toolchain and locked dependencies, and its own package for development,
  as its package manager does by default.
- Do not install runtimes or package managers globally from the setup script. When one is missing,
  stop and report it. Hand it to the machine's configuration process, such as a `config-manager`
  skill where one is installed, after the user approves; when none is available, report the missing
  prerequisite as a limit. Keep any
  file already at a global path, and report a name conflict instead.

## Verify a baseline for each repository

Each check must finish in under 5 minutes; aim well under that, so a delegate can run it at the
start and end of its work. Stop a check at 5 minutes and record the timeout as a failure. Keep setup
well under 10 minutes, so new threads do not wait long before their agent starts.

Build the targets and warm the compilation caches your checks need in the setup script. For Go,
compile the packages and tests the check will exercise; `go mod download` only fetches dependencies.

1. Inspect the checkout: read its README, entry points, manifests, build scripts and workflows.
   Identify one property a working setup must support and what observable result would disprove it.
   An existing test can check that property, but a missing test suite is not a reason to stop
   investigating.
2. Draft a small, fail-fast check for each repository, in the assignment order. Prefer one documented
   command. When it needs more than one step, draft a short Bash script, also starting with
   `set -euo pipefail`. The human will review its contents and delegates will run it from a fresh
   worktree. Use relative paths, no secrets and no scratch-only helpers. Compile a documented target,
   exercise an entry point and assert its output, or validate configuration against its consumer. An
   install or version print alone is not a baseline. Do not commit or save anything yet.
3. Rehearse in the environment a delegate receives, not in your own shell. Delegate the rehearsal
   with `isolation: "worktree"` under [delegated execution](../delegated-execution/SKILL.md). Give the
   child the exact script and check contents to write in its worktree, and tell it not to commit,
   push or change any other file. The child uses ordinary foreground commands and normal
   permissions, and reports:
   - whether a setup action ran at launch, and evidence that the worktree started clean, such as the
     absence of installed dependencies and build output. A setup action that ran can warm caches
     without visible output, so the child stops and reports a blocker when one ran or its status is
     unknown;
   - each repository's root, identity and `HEAD` revision;
   - the exit status, time and last output lines of each step below.

   Start with empty build caches (for Go, point `GOCACHE` at the same fresh directory for setup and
   checks). Time the exact command the action will save, from the worktree root, then time the first
   run of each check from its repository, in order. If the worktree did not start clean, or the
   revisions do not match, report the blocker instead of trusting the timings.

4. If setup or a check fails, inspect the output and fix the cause. If a check runs close to its
   budget, move preparation into setup only if setup has room. After either change, repeat setup and
   all checks from empty build caches. If you cannot leave headroom in both phases, report the
   blocker. Never mask a failure or change the project to make a check pass.

## Review, then ask for approval

Passing checks are not approval. After a successful rehearsal, get
[artifact review](../references/artifact-review.md#artifact-review) of the exact script, checks,
action settings and any `AGENTS.md` edit, with the rehearsal output as evidence. This applies to both
routes. Fix the findings, and rehearse again when a fix changes what runs.

Then show the user, and ask with the harness's question tool:

- the setup script, each check and any `AGENTS.md` edit, in full;
- the action exactly as it will be saved: name, command, `runOnWorktreeCreate` and `async: false`;
- the setup time and each check time from empty build caches, with the revisions rehearsed;
- the writes the approval covers: for the repository route, the branch, commit, push and pull
  request; for the local route, the project whose actions change and the files saved in the
  workspace records;
- any existing setup action and how it will be replaced;
- what passed and its limits, including anything the setup does not provide, such as credentials,
  running services or seed data.

Approval covers exactly that draft. If the question tool fails or no decision comes back, say the
setup was **not saved** and why. If you change a script, a check, the action or a destination after
approval, rehearse again when it changes what runs, then ask again.

## Save and record

Save the exact reviewed and approved files at their destinations.

- **Repository.** Commit `t3.json`, the setup script and any check script under
  [commit](../commit/SKILL.md), and open the pull request under [pr](../pr/SKILL.md). Tell the user to
  import the action in **Settings → Projects → Actions** on each machine once the change lands. An
  existing action with the same name or command hides it, and an earlier `runOnWorktreeCreate`
  action runs instead of it, so remove or replace those. After import, confirm the approved command
  is the first `runOnWorktreeCreate` action and that it waits for setup (`async: false`).
- **Local.** Read the project's actions first. `t3_project_update` replaces the whole `scripts` list,
  so keep every unrelated action, and replace any existing `runOnWorktreeCreate` action instead of
  adding a second. Read the project back and confirm the first `runOnWorktreeCreate` action is the
  approved one, with the approved command and `async: false`.

Confirm each recorded check command resolves from its repository. Record the setup command, each
check command, the rehearsed revisions, the timings and the date in the workspace `AGENTS.md` under
`Onboarding baseline`. Apply the approved `AGENTS.md` edit with [agents-md](../agents-md/SKILL.md).

## Report

Summarize what passed and its limits, where the setup was saved and what the user still has to do,
such as importing the action or merging the pull request. Tell delegates to check the setup result
their launch reports, and to run the setup command first when it did not run.
