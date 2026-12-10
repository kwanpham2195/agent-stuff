# agent-stuff

agent-stuff is a shared setup for coding agents. It gives Claude Code, Codex, Cursor and T3 Code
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
- [`model-policy.yaml`](model-policy.yaml) lists the default model and options for each kind of
  work, such as implementation or review.
- [`context/templates/`](context/templates) holds empty templates for the private notes folder. See
  [Context folder](#context-folder).
- [`templates/USER.md`](templates/USER.md) is a blank profile for your name, languages and writing
  preferences.
- [`scripts/check-context-privacy.py`](scripts/check-context-privacy.py) and
  [`context/hooks/`](context/hooks) check shared notes for private data before you share them.
- [`scripts/validate-skills.py`](scripts/validate-skills.py) checks skill metadata and the files each
  `SKILL.md` refers to. Link anchors and external skills have separate checks.
- The [changelog](CHANGELOG.md) lists changes you can notice.

This repository holds no notes, session transcripts, credentials or login data.

## Quick start

You need a macOS or Linux shell, Git, and Claude Code, Codex or Cursor. T3 Code works through
Claude Code or Codex. The installer is a plain shell script with no other dependencies.

1. Clone the repository.

   ```bash
   git clone https://github.com/kwanpham2195/agent-stuff.git
   cd agent-stuff
   ```

2. Run the installer with the flag for each agent you use: `--claude`, `--codex` or `--cursor`. T3
   Code runs Claude Code or Codex for you, so for T3 Code pass `--claude`, `--codex` or both. The
   installer does not connect other T3 Code providers. For example, if you use Claude Code and Codex:

   ```bash
   ./scripts/install --claude --codex
   ```

   It copies the rules, skills, model policy, scripts, context templates and the
   [privacy checker and Git hooks](skills/references/context-privacy-check.md) into `~/.agents`, and
   it links each agent to them. It also creates `~/.agents/USER.md`, `~/.agents/context/index.md`
   and `~/.agents/context/workspaces/` when they are missing. Run `./scripts/install --help` for all
   flags.

   If a destination already exists, such as `~/.claude/skills` or `~/.codex/AGENTS.md`, the
   installer lists the path and changes nothing. Rename each listed path and run the installer
   again. Then copy your own rules into `~/.agents/AGENTS.md` and your own skills into
   `~/.agents/skills`.

3. Open a repository and start a new session there, so the agent loads the installed skills. In T3
   Code, start a new thread.

4. Ask `Is the define-goal skill available?` To list skills in T3 Code, see
   [Find skills in T3 Code](#find-skills-in-t3-code).

5. Send a small first task that needs no external tools:

   > Register this folder as a workspace with local issues, then inspect README.md and report any
   > broken links. Do not edit files.

   The agent finds that no workspace owns the folder yet. It asks whether to register a new
   workspace, attach the folder to an existing one, or continue without registering. After you
   approve, it creates `workspaces/<id>/AGENTS.md` and `decisions.md` and records the folder in
   `index.md`.

6. Fill in `~/.agents/USER.md` with your name, languages, time zone and writing preferences. Then
   review `~/.agents/AGENTS.md` and adjust the tool defaults for your machine.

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

### Change how the agent replies

Ask in plain words. The same wording works in Claude Code, Codex, Cursor and T3 Code:
`"brief: what broke?"`, `"teach for this thread"`,
`"for this thread, end every reply with the decision I need to make"` or `"reset style"`. A request
applies to one reply unless you say `"for this thread"`. See
[response styles](skills/references/response-styles.md).

### When to name a skill

Name a skill when you want its method or its result, for example "Use show-me to explain this flow"
or "Use code-review to review this branch". Some skills run only when you ask for them by name or agree to them. How
you call a skill depends on the agent. Naming one skill does not mean you must list the skills it
uses.

The [working vocabulary](skills/references/glossary.md) has words for scope, approval and when to
stop.

## Skills

Most skills load when a task matches. These run only when you name them: `ayo`, `bro`, `correct`,
`create-verification-skill`, `egm`, `how`, `in-your-own-words`, `ketchup`, `maintain-verification-skill`,
`missions`, `pstack`, `retro`, `sharpen`, `simplify`, `teach`, `why`, `workstream-ledger` and `write-design-doc`. Each `SKILL.md`
has the full trigger and rules. In Claude Code, `simplify` replaces the bundled `/simplify`.

### Plan and decide

| Skill                                                        | What it does                                                                                                 |
| ------------------------------------------------------------ | ------------------------------------------------------------------------------------------------------------ |
| [`ayo`](skills/ayo/SKILL.md)                                 | Maps your situation, such as a lost agent, a stubborn bug or old work, to the skill or playbook for it.      |
| [`decisions`](skills/decisions/SKILL.md)                     | Walks you through open decisions, one per message, with its pick on top.                                     |
| [`define-goal`](skills/define-goal/SKILL.md)                 | Defines a goal before work: why, scope, non-goals, constraints and checks.                                   |
| [`delegated-execution`](skills/delegated-execution/SKILL.md) | Decides when to hand work to other agents and how to brief, review and recover them.                         |
| [`egm`](skills/egm/SKILL.md)                                 | Applies the Elephant-Goldfish Model, only when you name it.                                                  |
| [`first-principles`](skills/first-principles/SKILL.md)       | Tests an apparent tool, API or library limit at the layer that enforces it before settling for a workaround. |
| [`grill-for-unknowns`](skills/grill-for-unknowns/SKILL.md)   | Checks a plan against docs and source before unfamiliar or long work.                                        |
| [`in-your-own-words`](skills/in-your-own-words/SKILL.md)     | Restates your goal and problem so you can correct the agent early.                                           |
| [`onboard-project`](skills/onboard-project/SKILL.md)         | Sets up a codebase as a workspace: folder mapping, issue tracker and one check, then offers optional setup.  |
| [`prototype`](skills/prototype/SKILL.md)                     | Builds a throwaway prototype to answer a design question.                                                    |
| [`pstack`](skills/pstack/SKILL.md)                           | Applies a pinned pstack playbook, only when you name it.                                                     |
| [`sharpen`](skills/sharpen/SKILL.md)                         | Rewrites a task prompt to be deeper, not bigger, before it runs.                                             |
| [`workstream-ledger`](skills/workstream-ledger/SKILL.md)     | Starts or continues a workstream tracked in a ledger.                                                        |
| [`write-design-doc`](skills/write-design-doc/SKILL.md)       | Writes a design doc that settles key decisions before implementation.                                        |

### Explain and catch up

| Skill                                        | What it does                                                                         |
| -------------------------------------------- | ------------------------------------------------------------------------------------ |
| [`bro`](skills/bro/SKILL.md)                 | Explains the previous reply again in everyday words.                                 |
| [`catch-up`](skills/catch-up/SKILL.md)       | Gives a short status summary grouped by theme, for "catch me up" or "where are we".  |
| [`how`](skills/how/SKILL.md)                 | Explains how code works, using pstack's `how` at a pinned revision.                  |
| [`ketchup`](skills/ketchup/SKILL.md)         | Catches you up since your last message, then takes waiting decisions one at a time.  |
| [`recall`](skills/recall/SKILL.md)           | Rebuilds the state of a workspace after compaction, a model change or a new thread.  |
| [`retro`](skills/retro/SKILL.md)             | Runs a retrospective on a coding session.                                            |
| [`show-me`](skills/show-me/SKILL.md)         | Explains technical work with diagrams, structural diffs and short code.              |
| [`teach`](skills/teach/SKILL.md)             | Teaches a change or subsystem with `how`, `why` and figures, using pstack's `teach`. |
| [`triage-work`](skills/triage-work/SKILL.md) | Walks through a backlog with you, one decision at a time.                            |
| [`walkthrough`](skills/walkthrough/SKILL.md) | Walks you through code or a change, one chapter per reply.                           |
| [`why`](skills/why/SKILL.md)                 | Explains why code is built a certain way, from commits and PR discussions.           |

### Write code

| Skill                                                                        | What it does                                                                                    |
| ---------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| [`coding-standards`](skills/coding-standards/SKILL.md)                       | Shared engineering rules for any language.                                                      |
| [`go-coding-standards`](skills/go-coding-standards/SKILL.md)                 | Go additions to the shared rules.                                                               |
| [`typescript-coding-standards`](skills/typescript-coding-standards/SKILL.md) | TypeScript and Effect additions to the shared rules.                                            |
| [`correct`](skills/correct/SKILL.md)                                         | Finds mistakes agents repeat in a repository and makes each one impossible.                     |
| [`simplify`](skills/simplify/SKILL.md)                                       | Reviews a finished change for reuse, needless compatibility code and efficiency, then fixes it. |
| [`autoresearch`](skills/autoresearch/SKILL.md)                               | Improves a measured number by testing changes against a baseline, one experiment per agent.     |
| [`create-verification-skill`](skills/create-verification-skill/SKILL.md)     | Generates a project skill that launches the app, drives a real user path and saves evidence.    |
| [`maintain-verification-skill`](skills/maintain-verification-skill/SKILL.md) | Keeps that verification skill and its feature map current.                                      |

### Review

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

### Missions

A mission is a large project that the agent plans with you into features and milestones. The T3
Code mission runner then runs it with worker agents and checks each milestone with validators.
Start one with `missions`. The mission loads the other five skills itself.

| Skill                                                              | What it does                                                 |
| ------------------------------------------------------------------ | ------------------------------------------------------------ |
| [`missions`](skills/missions/SKILL.md)                             | Starts, resumes or runs a mission.                           |
| [`mission-planning`](skills/mission-planning/SKILL.md)             | Plans the mission with you, from requirements to milestones. |
| [`define-mission-skills`](skills/define-mission-skills/SKILL.md)   | Designs the worker types and writes a skill for each.        |
| [`mission-worker-base`](skills/mission-worker-base/SKILL.md)       | Startup, cleanup and handoff steps every worker follows.     |
| [`scrutiny-validator`](skills/scrutiny-validator/SKILL.md)         | Checks a milestone with tests and per-feature review.        |
| [`user-testing-validator`](skills/user-testing-validator/SKILL.md) | Checks a milestone the way a user would use it.              |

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
- `readiness-report` checks 84 criteria in Factory's nine categories.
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

## How each agent is connected

The installer writes shared files to `~/.agents`. Each agent then needs to find the rules and skills
there.

| Agent       | Flag       | What the installer does                                                                                                                                                                                                                                                                                                                       |
| ----------- | ---------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `--claude` | Links `~/.claude/CLAUDE.md` to `~/.agents/AGENTS.md` and `~/.claude/skills` to `~/.agents/skills`. Claude Code reads user skills only from `~/.claude/skills`, and its only user instruction file is `~/.claude/CLAUDE.md`, so it needs both links. Since v2.1.277 it reads a project's `AGENTS.md` when the project has no `CLAUDE.md`.      |
| Codex       | `--codex`  | Links `~/.codex/AGENTS.md` to `~/.agents/AGENTS.md`. Codex reads user skills from `~/.agents/skills` itself.                                                                                                                                                                                                                                  |
| Cursor      | `--cursor` | Writes `~/.cursor/rules/agents.mdc`, a rule that always applies and tells the agent to read `~/.agents/AGENTS.md`. Cursor reads user skills from `~/.agents/skills` itself. Cursor has no global `AGENTS.md` file. The rule points to the file instead of copying it, so your edits to `AGENTS.md` apply without running the installer again. |

Agents read [model-policy.yaml](model-policy.yaml) and confirm each model and option in the current
agent's list of models. Review the defaults for your providers before you let agents delegate.

### Find skills in T3 Code

Type `$` in the message box to list skills, or `/` when **Settings -> Chat -> Show skills in slash
menu** is on. These steps come from T3 Code's public docs and have not been checked in a fresh T3 Code
profile. The same docs say that Claude Code in T3 Code expects explicit-only skills, such as `bro` or
`ketchup`, one per message. Explicit-only skills set `disable-model-invocation: true`.

### Use other locations

Set these variables to install or link somewhere else:

- Set `CLAUDE_HOME`, `CODEX_HOME` or `CURSOR_HOME`. When `CLAUDE_HOME` is unset or empty, the
  installer uses `CLAUDE_CONFIG_DIR`. The session finder follows the same Claude and Codex settings.
- Set `AGENT_HOME` to install somewhere other than `~/.agents`. Keep it set in agent sessions, so the
  rules can find their files.

The installer stops if `CLAUDE.md`, `AGENTS.md`, `agents.mdc` or `skills` already exists where it
would create a link.

## Update or add an agent

To connect another agent to an existing install, run `./scripts/install --link-only` with its flag.
`--link-only` also creates `~/.agents/context/index.md` and `~/.agents/context/workspaces/` when they
are missing. It does not update the installed skills.

To get new skills and fixes, pull this repository and run `./scripts/install --update`.

- It refreshes skills, context templates, hooks and scripts.
- It lists type conflicts before it updates, and it creates a missing context index and
  `workspaces/` folder.
- It keeps your profile, model policy, notes and `AGENTS.md`.

Because it keeps your `AGENTS.md`, compare it with the [repository version](AGENTS.md) after an
update. Merge the push and consent rules, the agent home setting, private instructions and startup
changes, and keep your own changes. When the [changelog](CHANGELOG.md) renames a skill, follow its
migration note.

`--update` does not delete files the repository no longer ships. If you installed an earlier version,
remove these yourself:

- `mcp/`, `pptx/`, `video/` and `extension.ts` in the installed `visual-explainer` skill folder.
- The installed `optimize-metric` skill folder. `autoresearch` replaces it.

## Context folder

The agent keeps notes that outlast a session in a context folder, `~/.agents/context/` by default.
The folder holds plain Markdown files and stays out of this repository. You can choose another path in
`~/.agents/USER.md`, and you can track the folder in its own private Git repository.

A workspace groups related repositories, their work records and what the agent learned about them.
Small tasks stay in the conversation. Repository docs, issue trackers and accepted decision records
stay the source of truth for what they already hold.

These references define how it works:

- [Context routing](skills/references/context-routing.md) says how the agent picks a workspace.
- [Work lifecycle](skills/references/work-lifecycle.md) covers checkpoints, review pauses, acceptance
  and resuming.
- [Lifecycle phases](skills/references/lifecycle-phases.md) maps delivery phases, owners and handoffs
  after a merge.
- [Workspace verification](skills/references/workspace-verification.md) covers checks across
  repositories and combined revision receipts.

### Set up the folder

The installer copies the templates to `~/.agents/context/templates/` and creates
`~/.agents/context/workspaces/` and `~/.agents/context/index.md` when they are missing. If you choose
another context folder in `~/.agents/USER.md`, set it up yourself:

```bash
mkdir -p "<context-root>/workspaces"
if [ -e "<context-root>/index.md" ] || [ -L "<context-root>/index.md" ]; then
  printf 'Kept the existing index.md\n'
else
  cp "$HOME/.agents/context/templates/index.md" "<context-root>/index.md"
fi
```

Then:

1. Start an agent session in a repository. The agent follows
   [workspace routing](skills/references/context-routing.md#context-and-artifact-routing). For a new
   workspace, it follows [context setup](skills/references/work-lifecycle.md#initialize-local-context-history).
   To set up a project after it is registered, use [onboard-project](skills/onboard-project/SKILL.md).
2. Longer work then lives in `workspaces/<id>/work/<work-id>/`, from the `work.md` template. Larger
   efforts and saved findings use `project.md` and `research.md`.

The agent reads the workspace index and decision log when a session starts. It records lasting
decisions in `decisions.md`, using the
[accepted decision criteria](skills/references/context-routing.md#accepted-decisions). It asks before
it registers or merges workspaces, and it keeps secrets out of context files.

### Share a workspace

[Share a reviewed snapshot](skills/references/work-lifecycle.md#share-a-workspace) through a private
remote. Each member then [registers their checkout](skills/references/work-lifecycle.md#join-a-shared-workspace).

### Optional pieces

- **Overview board.** You can build an Obsidian Base, a Kanban view over the work notes' properties,
  to see all workspaces at once. This repository does not ship one. Without it, agents read the work
  notes directly. The `obsidian-markdown` and `obsidian-bases` skills help you build one. Install
  them separately.
- **Formatting and writing checks.** Add them to the workspace repository when you need them.

## External skills

`egm`, `how`, `pstack`, `rpi`, `teach`, `visual-pr` and `why` are wrapped skills. They ship here and
load their upstream source at a pinned revision, as [wrapped skills](skills/references/wrapped-skills.md)
describes. Do not install those upstream skills separately.

The rules name some skills from other repositories. Install the ones your work needs:

- `agent-memory-repo` when you set up a global memory repository.
- `technical-writing` and `writing-guidelines` for documents a person reviews, as the
  [writing reference](skills/references/writing.md) asks. Without one of them, the agent applies the
  others and says which check it skipped.
- `statechart` for questions about event order.
- `agent-browser` for browser work and `agent-desktop` for native desktop apps, as the global tool
  defaults say. `terminal-control` drives terminal apps when you or a workflow choose it.

The other skills in the block below support optional workflows. Review each skill before you install
it.

```bash
# Global memory
npx skills add AgentMemoryRepo/agentmemoryrepo -g --skill agent-memory-repo

# Writing checks for documents a person reviews
npx skills add cursor/plugins -g --skill technical-writing
npx skills add vercel-labs/agent-skills -g --skill writing-guidelines

# State machine checks for event order questions
npx skills add cursor/plugins -g --skill statechart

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

Run [`scripts/check`](scripts/check) from a clone. It validates skill metadata, checks Markdown links
in the checkout and in a fresh install, and checks formatting and lint. It also scans for secrets and
absolute home paths, and it runs the script tests. GitHub Actions runs the same command.

Install ShellCheck and Gitleaks with your package manager. Install Oxfmt with
`npm install --global oxfmt`. Activate a Python virtual environment outside the clone, then run
`python3 -m pip install pytest markdown-it-py pyyaml ruff`. The check can also run Ruff through `uvx`.

## Maintain this repository

See [Contributing](CONTRIBUTING.md) for the review process and the
[load check](CONTRIBUTING.md#run-the-load-check), which confirms that an agent loads the rules.

### Re-check the new user path

When a change touches `scripts/install`, the startup rules in `AGENTS.md` or the connection steps in
this guide, run these checks before you merge:

```bash
python3 scripts/validate-skills.py
HOME="$(mktemp -d)" ./scripts/install --claude --codex --cursor
```

When an agent changes how it finds rules or skills, also walk through [Quick start](#quick-start) in
a clean profile with one provider signed in. Record any step that needed outside help.

## License

MIT. See [LICENSE](LICENSE) and [third-party material](THIRD-PARTY.md).
