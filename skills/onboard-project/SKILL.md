---
name: onboard-project
description: "Onboard a new or existing codebase when the user asks to set up or onboard a project. Records the workspace mapping, the issue tracker choice and one documented check, then offers optional setup. Not for ordinary tasks in a repository that has no onboarding baseline yet."
disable-model-invocation: true
---

# Onboard project

Establish a working starting point for a new codebase or for an existing codebase when the user asks
to set up or onboard a project. Both paths end with three outputs: a workspace mapping, an issue
tracker choice, and one documented check of a user outcome. Then [offer optional setup](#offer-optional-setup).

## Shared setup

Complete these steps first on both paths:

1. **Workspace mapping.** Resolve or register the workspace under
   [context routing](../references/context-routing.md#context-and-artifact-routing). Ask before
   creating or attaching a workspace. If the user approves a new workspace with Git history, follow
   [initialize local context history](../references/workspace-setup.md#initialize-local-context-history).
   If the user continues session-only, skip every step that writes workspace records. Give the
   baseline in the [report](#report) in chat instead.
2. **Issue tracking.** Follow [workspace issue tracker setup](../references/workspace-setup.md#workspace-issue-tracker-setup).
3. **Choose the path.**
   - Use [New project](#new-project) when the folder has no working product code yet, or holds only
     an empty repository or starter scaffold.
   - Use [Existing project](#existing-project) when the codebase already exists and this workspace
     has no recorded onboarding baseline yet.
   - When the workspace spans two or more repositories, apply the matching path to each repository
     and note the shared boundary for
     [workspace verification](../references/workspace-verification.md).

Use portable baseline commands and paths in shared workspaces. Follow
[workspace verification](../references/workspace-verification.md#procedure) before running its checks.

## New project

Reach one agreed first user outcome and one runnable check before writing product code.

1. **Agree the first outcome.** Use [define-goal](../define-goal/SKILL.md) to settle the
   smallest observable first user outcome (Goal, `Done when 1`, and its inline check). Run
   [grill-for-unknowns](../grill-for-unknowns/SKILL.md) when the stack, target environment, or
   constraints carry material unknowns.
2. **Pick the first runnable check.** Choose one concrete check that fails before the first slice
   exists and passes once it works, such as a build and test command, a CLI smoke run, or a local
   endpoint check. If the first outcome crosses repositories, name the combined check under
   [workspace verification](../references/workspace-verification.md).
3. **Record the starting point.** Save the workspace mapping, tracker choice, and planned first
   outcome check in the workspace `AGENTS.md` under `Onboarding baseline`. Record lasting stack or
   architecture choices in the workspace `decisions.md` under
   [accepted decisions](../references/context-routing.md#accepted-decisions).
4. **Pause or hand off.** [Offer optional setup](#offer-optional-setup) first. Onboarding alone
   does not authorize implementing the application. If the user did not authorize building yet,
   pause for confirmation. Otherwise hand off to
   [rpi](../rpi/SKILL.md) when design choices stay open, or to the
   [feature playbook](../guide-me/references/feature.md) when the first slice is ready to build.

## Existing project

Establish an observed baseline of what already builds, runs, and passes before changing behavior.

1. **Map the entry points read-only.** Read `README.md`, `AGENTS.md` (or `CLAUDE.md`),
   `CONTRIBUTING.md`, build or package manifests, CI configuration, and any `verify-*` skill in
   `.agents/skills/`. Identify three facts:
   - How a user reaches the app (UI, CLI, API, or library).
   - Which documented command builds or checks the repository locally.
   - What external services, environment variables, credentials, or seed data the app needs.

   Keep exploration bounded under
   [keep working context bounded](../references/work-lifecycle.md#keep-working-context-bounded).

2. **Run one existing check.** Run the repository's documented build, test, or smoke check when it
   is local and safe. Ask before installing dependencies, starting shared services, or running
   commands with external side effects. Record the exact command, environment, `HEAD` commit SHA
   (`git rev-parse HEAD`), exit status, and observed result. When the check fails or cannot run,
   record the exact blocker instead of guessing or weakening the check.
3. **Record the baseline.** Save the user entry point, exact check command, environment, `HEAD`
   commit SHA, exit status, observed result with date, and blockers in the workspace `AGENTS.md`
   under `Onboarding baseline`, or in an initial work record `work/<yyyymmdd>-onboard/index.md` when
   the findings need more room. When the workspace spans multiple repositories, note the
   cross-repository boundary and whether a combined flow exists under
   [workspace verification](../references/workspace-verification.md).
4. **Report gaps, then offer setup.** If the repository has no documented verification check or no `AGENTS.md`, report the gap. With or without a gap, [offer optional setup](#offer-optional-setup).

## Offer optional setup

After you record the baseline, or have it ready for a session-only report, offer the setup below that is missing. Skip an item that is already in place. In a session-only run, also skip the model policy, memory, and sharing items. Ask in one question-tool call, allowing several answers, with one line per item saying when it helps. If the tool limits the options per question, split the items across questions in that call. Then set up
the chosen items one at a time in this order. Write nothing for an item the user did not choose,
and do not edit a repository without authorization.

- **Repository `AGENTS.md`**, when the repository has none: agents get its verified commands and
  real constraints without exploring. Draft it with [agents-md](../agents-md/SKILL.md), using only
  verified commands and real constraints.
- **Worktree setup**, when agents will work in fresh T3 Code worktrees: each new worktree reaches a
  working baseline before its agent starts. Use [setup-environment](../setup-environment/SKILL.md).
  Onboarding records the result of one local check. `setup-environment` rehearses setup and a check
  in a fresh worktree. On a new project whose first check does not run yet, leave it out of the question and report it as deferred until that check runs.
- **Verification skill**, when scripted live verification would help:
  [create-verification-skill](../create-verification-skill/SKILL.md). It runs only when the user invokes it. If they choose it, ask them to invoke it, and report it as deferred until they do.
- **Workspace model policy**, when this workspace needs models other than the global defaults, such
  as a client that requires one provider: a `model-policy.yaml` beside the workspace index that
  lists only the roles that change. See
  [model policy](../delegated-execution/references/model-policy.md).
- **Workspace memory**, when reusable project knowledge should carry across sessions: agree the read and write scope with the user, then create `memory/MEMORY.md` and record that scope under
  [workspace memory registration](../references/context-routing.md#workspace-memory-registration).
- **Sharing**, when other people will use the workspace: follow
  [share a workspace](../references/workspace-setup.md#share-a-workspace), which sets `shared: true`
  and `## People`.
- **Workspace instructions link**, when the workspace has `AGENTS.md` or `skills/`: link them and
  optional local rules into the code root under
  [link workspace instructions](../references/workspace-setup.md#link-workspace-instructions).

## Report

End with a compact summary covering the three outputs and the optional setup:

- **Workspace mapping:** workspace ID, directory hints, and repository identities, or session-only
  if the user declined registration.
- **Tracker choice:** approved issue destination or explicitly deferred.
- **Documented check:**
  - New project: agreed first outcome, planned runnable check, and next authorized step.
  - Existing project: user entry point, exact check command, environment, `HEAD` commit SHA, exit
    status, observed result with date, and any blockers.
- **Optional setup:** each offered or deferred item with its result: done, declined, deferred, or blocked. Give the reason for a deferred or blocked item.
