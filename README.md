# agent-stuff

agent-stuff is a shared setup for coding agents. It gives Claude Code, Codex, Antigravity, Cursor, Pi and T3 Code
the same global rules, the same library of skills and a private folder for notes that last across
sessions. You install it once into `~/.agents`, and each agent reads it from there.

A skill is a folder of instructions, with a `SKILL.md` file, that an agent loads for a matching task. For example,
`code-review` tells the agent how to review a branch, and `commit` tells it how to write a commit.
You describe the task in plain words. The agent picks most skills for you.

The rules and skills record one person's workflow and permission choices: when to ask, when to
commit, and which model reviews which work. Read [`AGENTS.md`](AGENTS.md) and the [skills](skills) before you install, and
change what does not fit you.

## What you get

- [`AGENTS.md`](AGENTS.md) holds the global rules every session follows.
- [`skills/`](skills) holds the skills, listed in [Skills](#skills).
- [`model-policy.yaml`](model-policy.yaml) lists default models and options by role (with optional
  personal overrides in `~/.agents/model-policy.local.yaml`).
- [`context/templates/`](context/templates) holds starter templates for private workspace folders. See
  [Context folder](#context-folder).
- [`templates/USER.md`](templates/USER.md) is a starter profile for your name, languages and writing
  preferences.
- [`cmd/agentctl/`](cmd/agentctl) builds the static Go CLI `agentctl` that syncs public files,
  reconciles harnesses, manages workspaces, checks privacy/skills, resolves directories, and handles
  Git and harness hooks. See [privacy and safety checks](skills/references/context-privacy-check.md).
- [`scripts/find-sessions.py`](scripts/find-sessions.py) reads `$AGENT_HOME/workspaces.toml` to list
  session metadata for `recall`.
- The [changelog](CHANGELOG.md) lists changes you can notice.

This repository holds no notes, session transcripts, credentials or login data.

## Software factory flows

These six flows organize repository setup, planning, delegated builds, review, unattended automations, and feedback.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/software-factory-flows-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/software-factory-flows-light.svg" />
  <img
    alt="Software factory flows across agent-stuff skills from repository preparation to learn and recall"
    src="docs/assets/software-factory-flows-light.svg"
  />
</picture>

| Flow                    | What it handles                                | Key skills and tools                                                                                                                                                                                                                                                                                                       |
| ----------------------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **1. Prepare the Repo** | Readiness scoring, gap fixes, worktrees, hooks | [`onboard-project`](skills/onboard-project/SKILL.md), [`readiness-report`](skills/readiness-report/SKILL.md), [`readiness-fix`](skills/readiness-fix/SKILL.md), [`setup-environment`](skills/setup-environment/SKILL.md), [`agents-md`](skills/agents-md/SKILL.md), [`agentctl`](cmd/agentctl)                             |
| **2. Plan & Design**    | Contracts, design docs, decisions, ledgers     | [`define-goal`](skills/define-goal/SKILL.md), [`grill-for-unknowns`](skills/grill-for-unknowns/SKILL.md), [`prototype`](skills/prototype/SKILL.md), [`write-design-doc`](skills/write-design-doc/SKILL.md), [`decisions`](skills/decisions/SKILL.md), [`workstream-ledger`](skills/workstream-ledger/SKILL.md)             |
| **3. Build & Missions** | Workers, validators, live QA, tuning           | [`delegated-execution`](skills/delegated-execution/SKILL.md), [`take`](skills/take/SKILL.md), [`missions`](skills/missions/SKILL.md), [`create-verification-skill`](skills/create-verification-skill/SKILL.md), [`autoresearch`](skills/autoresearch/SKILL.md), [`simplify`](skills/simplify/SKILL.md)                     |
| **4. Review & Ship**    | Defects, security, PR risk, layered diffs      | [`code-review`](skills/code-review/SKILL.md), [`defect-review`](skills/defect-review/SKILL.md), [`security-review`](skills/security-review/SKILL.md), [`pr-risk-assessment`](skills/pr-risk-assessment/SKILL.md), [`pull-request-layer-manifest`](skills/pull-request-layer-manifest/SKILL.md), [`pr`](skills/pr/SKILL.md) |
| **5. Automations**      | Slack triage, PR review bot, CVE fixes         | [`install-triage`](skills/install-triage/SKILL.md), [`install-code-review`](skills/install-code-review/SKILL.md), [`cve-remediation`](skills/cve-remediation/SKILL.md), [`automation-memory`](skills/automation-memory/SKILL.md)                                                                                           |
| **6. Learn & Recall**   | Review guidelines, corrections, recall, retros | [`learn-review-guidelines`](skills/learn-review-guidelines/SKILL.md), [`correct`](skills/correct/SKILL.md), [`recall`](skills/recall/SKILL.md), [`ketchup`](skills/ketchup/SKILL.md), [`retro`](skills/retro/SKILL.md)                                                                                                     |

## Quick start

You need a macOS or Linux shell, Git, Go (1.25 or newer), and at least one supported agent (Claude
Code, Codex, Antigravity, Cursor or Pi). T3 Code works through Claude Code, Codex, or Antigravity.

1. Build or install `agentctl` from source:

   ```bash
   git clone https://github.com/kwanpham2195/agent-stuff.git
   cd agent-stuff
   go build -o "$HOME/.local/bin/agentctl" ./cmd/agentctl
   ```

   Or install directly with `go install github.com/kwanpham2195/agent-stuff/cmd/agentctl@latest`. Make
   sure the binary directory is on `PATH`.

2. Bootstrap `~/.agents` and connect your harnesses:

   ```bash
   agentctl setup
   agentctl doctor
   ```

   `agentctl setup` creates `~/.agents/config.toml` when missing, clones the pinned source revision
   into a user cache outside `~/.agents`, syncs owned public files (`0444` and `0555`), links the
   configured harnesses, and merges `SessionStart` and `PreToolUse` hooks for Claude Code,
   Codex, and Antigravity (creating `.agentctl.bak` backups before updating existing JSON).

   If a destination has an unmanaged file or foreign symlink conflict, `setup` leaves it untouched
   and exits non-zero. Back up or remove the conflicting path (or pass `--force` where appropriate)
   and run `agentctl apply`.

3. Open a repository and start a new session there, so the agent loads the installed skills. In T3
   Code, start a new thread.

4. Ask `Is the define-goal skill available?` To list skills in T3 Code, see
   [Find skills in T3 Code](#find-skills-in-t3-code).

5. Send a small first task that needs no external tools:

   > Register this folder as a workspace with local issues, then inspect README.md and report any
   > broken links. Do not edit files.

   The agent finds that no workspace owns the folder yet (`agentctl resolve` exits `1`). It asks
   whether to register a new workspace (`agentctl workspace init`), attach the folder to an
   existing one (`agentctl workspace link`), or continue without registering. After you approve, it
   creates `workspaces/<id>/AGENTS.md` and `decisions.md`, updates `workspaces.toml`, and reconciles
   links and hooks with `agentctl apply`.

6. Copy [`templates/USER.md`](templates/USER.md) to `~/.agents/USER.md` and fill in your name,
   languages, time zone and writing preferences. Then review `~/.agents/config.toml` and adjust
   harness paths, checks or hook settings for your machine.

Some skills drive tools you install separately. See [Skill requirements](#skill-requirements) and
[External skills](#external-skills) when a task needs them.

## Use it

Describe the task in ordinary language. You do not need to name skills or put them in order. A good
request says three things:

```text
Your request
  ├─ outcome: what should change or be explained?
  ├─ constraints: what must remain true?
  └─ stopping point: findings, proposal, implementation, or PR?
        ↓
Agent reads the project and selects relevant skills
        ↓
Work → verification → result, evidence, and remaining questions
```

Skills give instructions only. They do not install the tools or credentials a task needs.

### Example requests

For a small task, one sentence is enough:

> Fix the typo in the settings label and run the relevant check.

For a feature, describe what the user sees:

> Add status filtering to the issues page. Keep the selection in the URL so reload and back
> navigation preserve it. Implement and verify it; stop before committing.

For a bug, give the symptom and the expected result:

> Switching projects resets my filters. Reproduce it, find the cause, fix it, and verify the original
> scenario. Show me the failure path briefly.

For a refactor, say what must stay the same:

> Simplify notification state management without changing public behavior. Show the current and
> proposed structure before implementing, then wait for my approval.

For an investigation, say what the agent may write:

> Trace how authentication expires and refreshes. Explain the failure cases with a sequence diagram.
> Keep application files unchanged; save useful findings in this workspace's local context.

For a review, name the comparison and whether edits are allowed:

> Review this branch against the original request and repository standards. Report actionable
> findings with file references. Do not edit files.

If you are not sure of the outcome yet, start there:

> I want onboarding to feel shorter. Help me define the outcome and compare options first. Stop
> before implementation.

### Continue through feedback

You can steer the same task without choosing another skill:

```text
You:   Show the proposed structure before implementing.
Agent: Presents the structure, tradeoffs, and open questions.
You:   Use option A, preserve the public API, then implement and verify.
Agent: Makes the agreed change and reports the checks and limitations.
```

### What the agent does by default

- It decides whether to do the work itself or hand parts to other agents.
- An agent on a different model reviews each result. After that review passes, the agent commits
  finished, verified changes locally.
- It pushes only when you ask.
- It waits for your approval before it implements a proposal. A follow-up question is not approval.

State any other limits in your request.

### Resume work in a later session

To save work for a later session:

> Save a checkpoint with the decisions, verification results, blockers, and next step in this
> workspace's context. I will resume later.

To resume:

> Read the checkpoint for the notification refactor, reconcile it with the current branch, and
> continue the next authorized step.

The agent may ask you to register or select a workspace before it saves. Small tasks stay in chat. A
read-only request needs your permission before the agent saves notes. See
[Context folder](#context-folder).

### When to name a skill

Name a skill when you want its method or its result, for example "Use show-me to explain this flow"
or "Use code-review to review this branch". Some skills run only when you ask for them by name or agree to them. How
you call a skill depends on the agent. Naming one skill does not mean you must list the skills it
uses.

The [working vocabulary](skills/references/glossary.md) has words for scope, approval and when to
stop.

## Skills

Most skills load when a task matches. These run only when you name them: `bro`, `correct`,
`create-verification-skill`, `egm`, `guide-me`, `in-your-own-words`, `ketchup`,
`maintain-verification-skill`, `missions`, `pstack`, `reload`, `retro`, `sharpen`, `simplify`, `teach`,
`visual-pr` and `workstream-ledger`.
Each `SKILL.md` has the full trigger and rules. In Claude Code, `simplify` replaces the bundled
`/simplify`.

### Plan and decide

| Skill                                                        | What it does                                                                                                              |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------------------- |
| [`decisions`](skills/decisions/SKILL.md)                     | Walks you through open decisions, one per message, with its pick on top.                                                  |
| [`define-goal`](skills/define-goal/SKILL.md)                 | Defines a goal before work: Goal, passing sketch, Done when / Still works / Must not happen, and inline checks.           |
| [`delegated-execution`](skills/delegated-execution/SKILL.md) | Decides when to hand work to other agents and how to brief, review and recover them.                                      |
| [`egm`](skills/egm/SKILL.md)                                 | Applies the Elephant-Goldfish Model, only when you name it.                                                               |
| [`first-principles`](skills/first-principles/SKILL.md)       | Tests an apparent tool, API or library limit at the layer that enforces it before settling for a workaround.              |
| [`grill-for-unknowns`](skills/grill-for-unknowns/SKILL.md)   | Checks a plan against docs and source before unfamiliar or long work.                                                     |
| [`guide-me`](skills/guide-me/SKILL.md)                       | Answers setup and skill questions read-only, runs interactive setup, or routes an explicit task to its skill or playbook. |
| [`in-your-own-words`](skills/in-your-own-words/SKILL.md)     | Restates your goal and problem so you can correct the agent early.                                                        |
| [`onboard-project`](skills/onboard-project/SKILL.md)         | Sets up a codebase as a workspace: folder mapping, issue tracker and one check, then offers optional setup.               |
| [`prototype`](skills/prototype/SKILL.md)                     | Builds a throwaway prototype to answer a design question.                                                                 |
| [`pstack`](skills/pstack/SKILL.md)                           | Applies a pinned pstack playbook, only when you name it.                                                                  |
| [`rpi`](skills/rpi/SKILL.md)                                 | Runs HumanLayer's research, plan and implement flow at a pinned revision.                                                 |
| [`sharpen`](skills/sharpen/SKILL.md)                         | Rewrites a task prompt to be deeper, not bigger, before it runs.                                                          |
| [`workstream-ledger`](skills/workstream-ledger/SKILL.md)     | Starts or continues a workstream tracked in a ledger.                                                                     |
| [`write-design-doc`](skills/write-design-doc/SKILL.md)       | Writes a design doc that settles key decisions before implementation.                                                     |

### Explain and catch up

| Skill                                        | What it does                                                                         |
| -------------------------------------------- | ------------------------------------------------------------------------------------ |
| [`bro`](skills/bro/SKILL.md)                 | Explains the previous reply again in everyday words.                                 |
| [`catch-up`](skills/catch-up/SKILL.md)       | Gives a short status summary grouped by theme, for "catch me up" or "where are we".  |
| [`how`](skills/how/SKILL.md)                 | Explains how code works, using pstack's `how` at a pinned revision.                  |
| [`ketchup`](skills/ketchup/SKILL.md)         | Catches you up since your last message, then takes waiting decisions one at a time.  |
| [`recall`](skills/recall/SKILL.md)           | Rebuilds the state of a workspace after compaction, a model change or a new thread.  |
| [`reload`](skills/reload/SKILL.md)           | Re-reads global, model-policy, workspace and named skill instructions from disk.     |
| [`retro`](skills/retro/SKILL.md)             | Runs a retrospective on a coding session.                                            |
| [`show-me`](skills/show-me/SKILL.md)         | Explains technical work with diagrams, structural diffs and short code.              |
| [`teach`](skills/teach/SKILL.md)             | Teaches a change or subsystem with `how`, `why` and figures, using pstack's `teach`. |
| [`triage-work`](skills/triage-work/SKILL.md) | Walks through a backlog with you, one decision at a time.                            |
| [`walkthrough`](skills/walkthrough/SKILL.md) | Walks you through code or a change, one chapter per reply.                           |
| [`why`](skills/why/SKILL.md)                 | Explains why code is built a certain way, from commits and PR discussions.           |

### Write code

| Skill                                                                        | What it does                                                                                       |
| ---------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| [`coding-standards`](skills/coding-standards/SKILL.md)                       | Shared engineering rules for any language.                                                         |
| [`api-design`](skills/api-design/SKILL.md)                                   | Designs or audits an API, module boundary or codebase structure using six lenses.                  |
| [`effect`](skills/effect/SKILL.md)                                           | Opinionated guide for building production TypeScript applications with Effect v4.                  |
| [`go-coding-standards`](skills/go-coding-standards/SKILL.md)                 | Go additions to the shared rules.                                                                  |
| [`typescript-coding-standards`](skills/typescript-coding-standards/SKILL.md) | TypeScript additions to the shared rules, routing Effect v4 work to `effect` and covering Alchemy. |
| [`correct`](skills/correct/SKILL.md)                                         | Finds mistakes agents repeat in a repository and makes each one impossible.                        |
| [`simplify`](skills/simplify/SKILL.md)                                       | Reviews a finished change for reuse, needless compatibility code and efficiency, then fixes it.    |
| [`autoresearch`](skills/autoresearch/SKILL.md)                               | Improves a measured number by testing changes against a baseline, one experiment per agent.        |
| [`create-verification-skill`](skills/create-verification-skill/SKILL.md)     | Generates a project skill that launches the app, drives a real user path and saves evidence.       |
| [`maintain-verification-skill`](skills/maintain-verification-skill/SKILL.md) | Keeps that verification skill and its feature map current.                                         |
| [`statechart`](skills/statechart/SKILL.md)                                   | Checks a TLA+ model of a system and draws a Mermaid statechart, using pstack's `statechart`.       |

### Review

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/review-security-gates-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/review-security-gates-light.svg" />
  <img
    alt="Review and security gates showing base-pinned rules, two-pass review, security and risk checks, human delivery, and learned guidelines"
    src="docs/assets/review-security-gates-light.svg"
  />
</picture>

| Skill                                                                        | What it does                                                                                                |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| [`code-review`](skills/code-review/SKILL.md)                                 | Reviews changes for defects, then repository standards, then the original spec.                             |
| [`defect-review`](skills/defect-review/SKILL.md)                             | Finds the bugs a change introduces in two passes: find broadly, then keep what the code confirms.           |
| [`security-review`](skills/security-review/SKILL.md)                         | Reviews a change or repository with STRIDE, the OWASP Top 10, the OWASP LLM Top 10 and supply chain checks. |
| [`pr-risk-assessment`](skills/pr-risk-assessment/SKILL.md)                   | Scores a pull request's risk and gives an Approve or Do not approve verdict.                                |
| [`pull-request-layer-manifest`](skills/pull-request-layer-manifest/SKILL.md) | Splits a pull request into narrated layers for a reviewer, with checked diff coverage.                      |
| [`learn-review-guidelines`](skills/learn-review-guidelines/SKILL.md)         | Learns a repository's review rules from past review comments that authors acted on.                         |
| [`docs-review`](skills/docs-review/SKILL.md)                                 | Reviews documentation for facts, regressions, writing, structure and rendering.                             |

### Git, issues and delivery

| Skill                                                  | What it does                                                                           |
| ------------------------------------------------------ | -------------------------------------------------------------------------------------- |
| [`commit`](skills/commit/SKILL.md)                     | Commit scope, message format and limits, including checkouts shared with other agents. |
| [`issue`](skills/issue/SKILL.md)                       | Records a request or hands off work as a local or remote issue.                        |
| [`librarian`](skills/librarian/SKILL.md)               | Caches remote Git repositories for reading their source.                               |
| [`pr`](skills/pr/SKILL.md)                             | Opens, repairs, watches and lands pull requests.                                       |
| [`take`](skills/take/SKILL.md)                         | Takes a GitHub issue from assignment to an open pull request.                          |
| [`update-changelog`](skills/update-changelog/SKILL.md) | Rules for updating a changelog.                                                        |
| [`visual-pr`](skills/visual-pr/SKILL.md)               | Writes a pull request body from HumanLayer's template, only when you name it.          |

### Missions

A mission is a large project that the agent plans with you into features and milestones. The T3
Code mission runner then runs it with worker agents and checks each milestone with validators.
Start one with `missions`. The mission loads the other five skills itself.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="docs/assets/missions-lifecycle-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="docs/assets/missions-lifecycle-light.svg" />
  <img
    alt="Missions lifecycle showing upfront planning, runner sequencing, feature workers, dual milestone validators, and fix or milestone loops"
    src="docs/assets/missions-lifecycle-light.svg"
  />
</picture>

| Skill / Guide                                                                       | What it does                                                                 |
| ----------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| [`missions`](skills/missions/SKILL.md)                                              | Starts, resumes or runs a mission (explicit-only entrypoint).                |
| [`planning.md`](skills/missions/references/planning.md)                             | Internal guide: plans the mission with you, from requirements to milestones. |
| [`define-worker-skills.md`](skills/missions/references/define-worker-skills.md)     | Internal guide: designs the worker types and writes a skill for each.        |
| [`worker-base.md`](skills/missions/references/worker-base.md)                       | Internal guide: startup, cleanup and handoff steps every worker follows.     |
| [`scrutiny-validator.md`](skills/missions/references/scrutiny-validator.md)         | Internal guide: checks a milestone with tests and per-feature review.        |
| [`user-testing-validator.md`](skills/missions/references/user-testing-validator.md) | Internal guide: checks a milestone the way a user would use it.              |

### Repository readiness and automation

| Skill                                                        | What it does                                                                                  |
| ------------------------------------------------------------ | --------------------------------------------------------------------------------------------- |
| [`readiness-report`](skills/readiness-report/SKILL.md)       | Scores how ready a repository is for agents, against 84 criteria.                             |
| [`readiness-fix`](skills/readiness-fix/SKILL.md)             | Fixes failing readiness criteria through pull requests.                                       |
| [`setup-environment`](skills/setup-environment/SKILL.md)     | Writes and tests a setup script so a fresh T3 Code worktree starts ready to work.             |
| [`install-code-review`](skills/install-code-review/SKILL.md) | Sets up automatic review of new pull requests as draft comments.                              |
| [`install-triage`](skills/install-triage/SKILL.md)           | Sets up a scheduled Slack triage bot that files Linear or Jira tickets.                       |
| [`cve-remediation`](skills/cve-remediation/SKILL.md)         | Turns vulnerability scanner findings into tasks that fix agents take to merged pull requests. |
| [`automation-memory`](skills/automation-memory/SKILL.md)     | Shows or corrects what a scheduled automation remembers between runs.                         |

### Documents and writing

| Skill                                                        | What it does                                                                      |
| ------------------------------------------------------------ | --------------------------------------------------------------------------------- |
| [`agents-md`](skills/agents-md/SKILL.md)                     | Creates, updates or audits a repository's `AGENTS.md`.                            |
| [`confluence`](skills/confluence/SKILL.md)                   | Reads and writes Confluence Cloud pages and attachments.                          |
| [`mermaid-png`](skills/mermaid-png/SKILL.md)                 | Renders Mermaid diagrams to PNG.                                                  |
| [`product-description`](skills/product-description/SKILL.md) | Documents product behavior feature by feature from source, tests and live checks. |
| [`unslop`](skills/unslop/SKILL.md)                           | Removes AI writing patterns from prose.                                           |
| [`visual-explainer`](skills/visual-explainer/SKILL.md)       | Builds self-contained HTML explanations, slides and videos.                       |
| [`wiki`](skills/wiki/SKILL.md)                               | Generates or incrementally updates a codebase wiki pinned to a Git revision.      |

To write or maintain agent instructions and skills, see
[Write rules for agents](skills/references/agent-instructions.md).

### Personal tools

| Skill                                                                                | What it does                                                                        |
| ------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------- |
| [`apple-notes`](skills/apple-notes/SKILL.md)                                         | Manages Apple Notes.                                                                |
| [`apple-reminders`](skills/apple-reminders/SKILL.md)                                 | Manages Apple Reminders.                                                            |
| [`orbstack`](skills/orbstack/SKILL.md)                                               | Checks and controls OrbStack and Docker on macOS.                                   |
| [`prepare-system-design-interview`](skills/prepare-system-design-interview/SKILL.md) | Prepares a system design interview with a candidate brief and an interviewer guide. |

## Skill requirements

Check this list before you use these skills. It covers tools, accounts, limits and defaults.

- `triage-work` reads work records from the context folder. Create the folders from
  [`context/templates/`](context/templates). See [Context folder](#context-folder).
- `apple-notes` and `apple-reminders` need macOS, with the [`memo`](https://github.com/antoniorodr/memo)
  and [`remindctl`](https://github.com/steipete/remindctl) command line tools.
- `install-triage` needs Python 3, a Slack bot token, and a Linear API key or a Jira API token.
  Scheduled runs need a host scheduler, such as T3 Code's `schedule_task`.
- `orbstack` needs macOS with [OrbStack](https://orbstack.dev).
- `pull-request-layer-manifest` needs Python 3 for its validator and page renderer. It needs Node.js
  only to show the page inline through the `visual-explainer` renderer.
- `security-review` reads npm and PyPI metadata with `npm`, `curl` and `jq` when the network is
  allowed. Its deep option uses the external `security-audit` skill.
- `install-code-review` needs the GitHub CLI, T3 Code with T3 Connect for the webhook URL, and the
  `post-draft-review` skill. It reviews with `defect-review` or `code-review`. An optional
  `security-review` pass is off by default.
  - By default, automatic review skips generated, build, coverage and lock files. It drafts findings
    of priority P0 to P2 and keeps findings that have no priority. You can change the path filter
    and the priority threshold for each installation.
  - The security pass still reads changed lock files. It runs offline, so it skips the package age
    and popularity checks.
- `mermaid-png` needs Node.js, npm and network access on first use. PNG output also needs
  `rsvg-convert` from librsvg. See [installation help](skills/mermaid-png/SKILL.md#when-it-fails).
- `cve-remediation` runs up to three fix agents at a time. Further tasks wait in a queue until a slot
  opens.
- `missions` needs T3 Code. It defaults to Sol medium for workers and Terra high for validators.
  Validators start one reviewer and one tester per milestone, on the review role's model (Sonnet 5.5
  high by default, because Sol already builds). Planning asks you to confirm these settings. You can
  choose other supported models, but validators and their helpers cannot use the workers' model.
- `readiness-report` checks 84 criteria across nine categories.
  - Both readiness skills use Git. Criteria that read the forge need the GitHub CLI or `glab`.
  - The report runs the bounded test check, devcontainer startup and interactive QA in a temporary
    copy of the checkout. Test checks use the repository's own toolchain.
  - Interactive QA runs only after you agree. If it cannot run, complete QA instructions count as
    evidence.
- Web development servers run through Portless, as the [tool defaults](AGENTS.md#tools-and-delegation)
  say.
- `visual-explainer` needs Node.js to render HTML. Its browser check also needs `playwright-core` and
  Chrome or Playwright's Chromium.
- MP4 export in `visual-explainer` needs ffmpeg and Chrome or Playwright's Chromium. The
  [upstream renderer command](skills/visual-explainer/references/video.md#check-then-render) includes
  Playwright (`playwright-core`).
- The command line route of `pr` needs the [GitHub CLI](https://cli.github.com/). For stacked pull
  requests, run `gh extension install github/gh-stack`.
- `statechart` needs Node.js 22.18 to 22.x or 23.6+, Bun 1.1.5+, or Deno 2.0+, plus `mise` and
  network access on first run to install TLC and Java. Chart rendering uses Pele.

## How each agent is connected

`agentctl apply` projects shared files under `~/.agents` (or `$AGENT_HOME`) into each enabled
harness listed under `[harnesses].enabled` in `~/.agents/config.toml`:

| Agent       | Key           | What `agentctl apply` manages                                                                                                                                                                                                                                                                             |
| ----------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `claude`      | Writes managed `~/.claude/CLAUDE.md` (`@~/.agents/AGENTS.md` and `@~/.agents/USER.md`), links `~/.claude/skills` to `~/.agents/skills`, and merges `SessionStart` + `PreToolUse` into `settings.json`. `PreToolUse` covers shell calls and the review limit on `Agent` and `mcp__t3-code__delegate_task`. |
| Codex       | `codex`       | Links `~/.codex/AGENTS.md` to `~/.agents/AGENTS.md` and merges `SessionStart` + shell `PreToolUse` into `~/.codex/hooks.json`.                                                                                                                                                                            |
| Antigravity | `antigravity` | Symlinks each skill folder with `SKILL.md` under `~/.agents/skills/` into `~/.gemini/config/skills/<name>` (and prunes stale managed links) and merges `SessionStart` + shell `PreToolUse` into `~/.gemini/config/hooks.json` (under named key `agentctl`) when `~/.gemini/config` exists.                |
| Cursor      | `cursor`      | Writes managed `~/.cursor/rules/agents.mdc` instructing Cursor to read `~/.agents/AGENTS.md`.                                                                                                                                                                                                             |
| Pi          | `pi`          | Links `~/.pi/agent/AGENTS.md` to `~/.agents/AGENTS.md` when `~/.pi/agent/` exists.                                                                                                                                                                                                                        |

### Linked code roots

`agentctl workspace link <id> <code root>` and `agentctl apply` also link a workspace's instructions
and skills into its repositories. [Workspace instructions and skills](skills/references/workspace-setup.md#workspace-instructions-and-skills)
lists the links. `apply` protects existing files:

- It never replaces a file that Git tracks, a real file or a symlink it did not create.
- Copies under `.agents/skills/<id>-*` and `.claude/rules/<id>.md` are checked against
  `.agentctl-managed.json`. Local edits stay unless you pass `--force`.
- Its paths go into a `# BEGIN agentctl (<id>)` block in `.git/info/exclude`.
- Workspace Git hooks run `apply` after a merge, checkout or rewrite. On Git 2.54 or newer, a
  `post-checkout` hook in the code root also covers new linked worktrees.

### Review round limit

The `PreToolUse` hook counts review launches and stops them past a ceiling. A launch is a review
when its role is `review`, or when its brief has the line
`review-of: <work-id> target=<artifact> rev=<revision>`. `rev` is a commit hash. For an uncommitted
file, use `agentctl review rev <file>`.

- **Rounds.** One revision is one round. More launches on that revision, or a retry with the same
  `clientRequestId`, join the round. A missing or non-hash `rev` opens a new round each time.
- **Ceiling.** Three rounds per work item and artifact. The fourth is denied with the count.
- **Grant.** When the user approves one more round, run
  `agentctl review grant <work-id> <target> --quote "<their words>"`. An empty quote is refused.
  `agentctl review status <work-id>` lists rounds and grants.
- **Without `review-of:`.** A review counts against the current session, with the same ceiling and
  no grants.
- **Store.** `$AGENT_HOME/local/<workspace-id>/reviews/`, one JSON file per work item or session.
- **Failures.** A config, store, lock or workspace resolution error lets the call through with a
  warning and counts nothing, even with `hooks.pre_tool_on_failure = "block"`. A crash or a hook
  timeout lets it through silently. `block` applies only to shell calls: other calls never fail
  closed, and only shell calls and input that does not parse are held to the 1 MiB input cap. Input
  that does not end within 3 seconds also gets the configured failure behavior.

These delegation calls are checked:

| Harness     | Checked calls                                                        |
| ----------- | -------------------------------------------------------------------- |
| Claude Code | `Agent`, T3 Code's `delegate_task`                                   |
| Codex       | T3 Code's `delegate_task`                                            |
| Antigravity | `invoke_subagent`, T3 Code's `delegate_task` through `call_mcp_tool` |

Limits:

- **Codex `spawn_agent`** is not checked. Its hook payload carries the brief encrypted, so the hook
  cannot tell a review from other work.
- **Antigravity warnings** go to the hook log only. Its `PreToolUse` output has no field that
  reaches the agent on an allowed call. Denials do reach the agent.

Agents read [model-policy.yaml](model-policy.yaml), layered with optional
`~/.agents/model-policy.local.yaml`, and confirm each model and option in the active harness catalog.
Review defaults before letting agents delegate.

### Discard guard

The shell `PreToolUse` hook for Claude Code, Codex and Antigravity refuses Git commands that discard
uncommitted changes, in every directory:

- `checkout` of paths, `checkout --force` or `--patch`, and `switch --force` or `--discard-changes`.
- `restore`, except `--staged` without `--worktree`.
- `reset --hard` and `reset --merge`.
- `clean` with force or interactive and without `--dry-run`.
- `stash drop` and `stash clear`.

Conflict forms such as `checkout --ours` and `--merge` are allowed. For `checkout` with one argument,
the hook asks Git: a commit is allowed and a tracked path is refused.

Save the changes with `git stash push` or a commit, or run the command yourself. The guard does not
see Git aliases, scripts and other programs that call Git, or commands sent to `ssh`. It reads a
heredoc body as commands only when a shell reads it as its script.

### Record checks

`agentctl check` validates the work and project records that changed. `related` and `supersedes` take
a record ID or a list of IDs that exist. `supersedes` must not loop, and only one record may
supersede another. A `done` or `dropped` record needs text under `## Closure`. A `done` or `dropped`
project must have no `open` work item.

### Find skills in T3 Code

Type `$` in the message box to list skills, or `/` when **Settings -> Chat -> Show skills in slash
menu** is on. These steps come from T3 Code's public docs and have not been checked in a fresh T3 Code
profile. The same docs say that Claude Code in T3 Code expects explicit-only skills, such as `bro` or
`ketchup`, one per message. Explicit-only skills set `disable-model-invocation: true`.

### Use other locations

Configure custom directories in `~/.agents/config.toml` (`[harnesses.paths]`), or pass
`--agent-home <dir>` / set `AGENT_HOME` when using another root instead of `~/.agents`. Keep
`AGENT_HOME` set in agent sessions so hooks and helpers find it. [`scripts/find-sessions.py`](scripts/find-sessions.py)
also honors `CLAUDE_HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_HOME`, `ANTIGRAVITY_HOME`, and `--agent-home`.

`agentctl apply` reports `Conflict` instead of clobbering existing unmanaged files or foreign symlinks.
Inspect pending changes with `agentctl diff` and machine health with `agentctl doctor`.

Codex runs a hook only after you trust its exact definition, so an `agentctl` update that changes a
hook entry turns it off in Codex. `agentctl doctor` asks the installed Codex and warns when it skips
an `agentctl` hook. Doctor itself writes nothing, but Codex may update its own state files when asked. Run `/hooks` in Codex to review and trust it.

## Update or add an agent

Enable another harness under `[harnesses].enabled` in `~/.agents/config.toml` and run
`agentctl apply`.

To pull newer skills and templates from the configured revision, run:

```bash
agentctl update
```

- It updates the cached source repository outside `~/.agents` and atomically syncs tracked public
  files recorded in `.agentctl-state.json` (`0444` files and `0555` scripts).
- It leaves private files untouched (`USER.md`, `config.toml`, `workspaces.toml`, `model-policy.local.yaml`,
  private skills, `workspaces/`, and `local/`).
- After syncing, it runs `agentctl apply` to refresh harness projections, JSON hooks, Git hooks
  (`hook.agentctl-*` config hooks on Git >= 2.54, or `$AGENT_HOME/hooks` shims on older Git), and
  registered code roots.

Check [the changelog](CHANGELOG.md) when updating pinned revisions for renamed skills or behavioral
changes.

## Context folder

Private workspaces and machine registrations live outside this repository, under `~/.agents` by
default:

- `~/.agents/workspaces/<id>/`: one Git repository per workspace (`AGENTS.md`, `decisions.md`,
  `issues/`, `work/`, optional `memory/`, `projects/`, `skills/`, `verification/`).
- `~/.agents/workspaces.toml` (`0600`): workspace paths, `repo_ids`, `code_roots`, `extra_dirs`,
  `local_rules`, and `grants`, managed via `agentctl workspace <init|join|link|unlink|rm|status>`.
- `~/.agents/local/<id>/AGENTS.local.md`: private per-workspace notes excluded from shared
  repositories.
- `~/.agents/USER.md`: personal profile and preferences loaded alongside global `AGENTS.md`.

Repository docs, issue trackers and accepted decision records stay authoritative for what they
already hold. Small tasks stay inline.

These references define how context works:

- [Context routing](skills/references/context-routing.md) explains workspace resolution
  (`agentctl resolve`), grants, memory and decisions.
- [Work records](skills/references/work-records.md) covers artifact placement and work items.
- [Workspace setup](skills/references/workspace-setup.md) covers initialization, sharing and
  code-root linking.
- [Work lifecycle](skills/references/work-lifecycle.md) covers how to plan, act, verify and accept.
- [Artifact review](skills/references/artifact-review.md) covers review and human approval.
- [Saving and resuming](skills/references/saving-and-resuming.md) covers checkpoints, context
  commits, handoffs and resuming.
- [Lifecycle phases](skills/references/lifecycle-phases.md) maps delivery phases, owners and handoffs
  after a merge.
- [Workspace verification](skills/references/workspace-verification.md) covers checks across
  repositories and combined revision receipts.

### Set up the folder

Run `agentctl workspace init <id>` to create a new local workspace repository with starter `AGENTS.md`
and `decisions.md`, register it in `workspaces.toml`, and install Git hooks (`pre-commit`, `pre-push`,
and sync hooks via Git >= 2.54 `hook.agentctl-*` config entries or legacy `core.hooksPath` shims).
Attach each code root with `agentctl workspace link <id> <path>` (which reconciles links, excludes,
and `post-checkout` auto-projection on Git >= 2.54 via `agentctl apply`). Run `agentctl doctor` to
verify links, expanded rule sizes, workspace skill prefixes, and hook configuration.

### Share a workspace

[Share a reviewed snapshot](skills/references/workspace-setup.md#share-a-workspace) through a private
remote. Team members then join with `agentctl workspace join <id> <remote>` and link checkouts with
`agentctl workspace link <id> <path>`.

### Optional pieces

- **Overview board.** You can build an Obsidian Base, a Kanban view over the work notes' properties,
  to see all workspaces at once. This repository does not ship one. Without it, agents read the work
  notes directly. The `obsidian-markdown` and `obsidian-bases` skills help you build one. Install
  them separately.
- **Formatting and writing checks.** Add them to the workspace repository when you need them.

## External skills

`egm`, `how`, `pstack`, `rpi`, `statechart`, `teach`, `visual-pr` and `why` are
wrapped skills. They ship here and load their upstream source at a pinned revision, as
[wrapped skills](skills/references/wrapped-skills.md) describes. Do not install those upstream skills
separately. If you previously installed standalone copies of any of them (such as `statechart`),
back up or remove those unmanaged directories from your agent home before
running `agentctl update`, because `agentctl update` aborts when an unowned destination already
exists.

The rules name some skills from other repositories. Install the ones your work needs:

- `agent-memory-repo` when you set up a global memory repository.
- `writing-guidelines` for documents a person reviews, as the
  [writing reference](skills/references/writing.md) asks. Without it, the agent applies
  the prose rules and `unslop`.
- `agent-browser` when explicitly requested or when no built-in harness browser is available, and `agent-desktop` for native desktop apps, as the global tool
  defaults say. `terminal-control` drives terminal apps when you or a workflow choose it.

The other skills in the block below support optional workflows. Review each skill before you install
it.

```bash
# Global memory
npx skills add AgentMemoryRepo/agentmemoryrepo -g --skill agent-memory-repo

# Writing checks for documents a person reviews
npx skills add vercel-labs/agent-skills -g --skill writing-guidelines

# Browser automation and visual PR evidence
npx skills add vercel-labs/agent-browser -g --skill agent-browser
npx skills add vercel-labs/agent-desktop -g --skill agent-desktop
npx skills add vercel-labs/before-and-after -g --skill before-and-after

# Draft review comments for install-code-review, and the deep option of security-review
npx skills add agent-substrate/substrate -g --skill post-draft-review
npx skills add cloudflare/security-audit-skill -g --skill security-audit

# Document conversion
npx skills add firecrawl/anydoc -g --skill convert-documents-to-markdown

# Terminal automation: drives and verifies TUIs and interactive CLIs in a real PTY
npx skills add anomalyco/terminal-control -g --skill terminal-control
cargo install terminal-control

# Optional: review workspace changes, PRs or commits with the host agent's model
npx skills add alibaba/open-code-review -g --skill open-code-review-delegate
```

The rules also name `rex` for servers, watchers, logs and background terminals. The Rex app installs
that skill itself with `rex skill setup`. It is not available through `npx skills`.

Codex supplies `skill-creator` as a built-in skill, so this repository does not install a copy.

Install the apps a skill drives only when you use that workflow.

## Run repository checks

Run Go checks plus [`scripts/check`](scripts/check) from a clone:

```bash
gofmt -l .
go vet ./...
go test -race ./...
golangci-lint run ./...
./scripts/check
```

`scripts/check` builds `agentctl` when `AGENTCTL` is not set, runs `agentctl check --skills skills`,
checks Markdown/YAML/JSON formatting (`oxfmt`) and Markdown links in both the checkout and a scratch
stage, lints and formats Python (`ruff`) and `scripts/check` (`shellcheck`), scans for secrets
(`gitleaks`) and absolute home paths, and runs `pytest`. GitHub Actions runs the same checks.

Install Go, ShellCheck, and Gitleaks with your package manager, Oxfmt with
`npm install --global oxfmt`, and Ruff (`ruff`), `pytest`, `markdown-it-py`, and `pyyaml` in an
external Python environment or via `uv`.

## Maintain this repository

See [Contributing](CONTRIBUTING.md) for the review process and the
[load check](CONTRIBUTING.md#run-the-load-check), which confirms that an agent loads the rules.

### Re-check the new user path

When a change touches `agentctl`, the startup rules in `AGENTS.md`, or harness projections, run
these checks before you merge:

```bash
go test -race ./...
./scripts/check
tmp="$(mktemp -d)"
go build -o "$tmp/agentctl" ./cmd/agentctl
HOME="$tmp/home" "$tmp/agentctl" apply
```

When an agent changes how it finds rules or skills, also run `./scripts/eval` or walk through
[Quick start](#quick-start) in a clean profile with one provider signed in.

## License

MIT. See [LICENSE](LICENSE) and [third-party material](THIRD-PARTY.md).
