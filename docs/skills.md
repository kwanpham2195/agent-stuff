# Skills

Look up a skill here by what you want done. Your agent loads most skills by itself when a task
matches. To install agent-stuff, start with the [README](../README.md).

## When a skill runs

Most skills load when a task matches. These run only when you name them, or when another skill or
guide sends the agent to them: `automation-memory`, `autoresearch`, `bro`, `compound`, `correct`,
`create-verification-skill`, `cve-remediation`, `egm`, `guide-me`, `in-your-own-words`,
`install-code-review`, `install-triage`, `ketchup`, `learn-review-guidelines`,
`maintain-verification-skill`, `missions`, `onboard-project`, `pr-risk-assessment`,
`prepare-system-design-interview`, `product-description`, `pstack`, `readiness-fix`,
`readiness-report`, `reload`, `retro`, `setup-environment`, `sharpen`, `simplify`, `statechart`,
`teach`, `visual-pr`, `wiki` and `workstream-ledger`.
Each `SKILL.md` has the full trigger and rules. In Claude Code, `simplify` replaces the bundled
`/simplify`.

### Plan and decide

| Skill                                                           | What it does                                                                                                              |
| --------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------- |
| [`decisions`](../skills/decisions/SKILL.md)                     | Walks you through open decisions, one per message, with its pick on top.                                                  |
| [`define-goal`](../skills/define-goal/SKILL.md)                 | Defines a goal before work: Goal, passing sketch, Done when / Still works / Must not happen, and inline checks.           |
| [`delegated-execution`](../skills/delegated-execution/SKILL.md) | Decides when to hand work to other agents and how to brief, review and recover them.                                      |
| [`egm`](../skills/egm/SKILL.md)                                 | Applies the Elephant-Goldfish Model, only when you name it.                                                               |
| [`first-principles`](../skills/first-principles/SKILL.md)       | Tests an apparent tool, API or library limit at the layer that enforces it before settling for a workaround.              |
| [`grill-for-unknowns`](../skills/grill-for-unknowns/SKILL.md)   | Checks a plan against docs and source before unfamiliar or long work.                                                     |
| [`guide-me`](../skills/guide-me/SKILL.md)                       | Answers setup and skill questions read-only, runs interactive setup, or routes an explicit task to its skill or playbook. |
| [`in-your-own-words`](../skills/in-your-own-words/SKILL.md)     | Restates your goal and problem so you can correct the agent early.                                                        |
| [`onboard-project`](../skills/onboard-project/SKILL.md)         | Sets up a codebase as a workspace: folder mapping, issue tracker and one check, then offers optional setup.               |
| [`prototype`](../skills/prototype/SKILL.md)                     | Builds a throwaway prototype to answer a design question.                                                                 |
| [`pstack`](../skills/pstack/SKILL.md)                           | Applies a pinned pstack playbook, only when you name it.                                                                  |
| [`rpi`](../skills/rpi/SKILL.md)                                 | Runs HumanLayer's research, plan and implement flow at a pinned revision.                                                 |
| [`sharpen`](../skills/sharpen/SKILL.md)                         | Rewrites a task prompt to be deeper, not bigger, before it runs.                                                          |
| [`workstream-ledger`](../skills/workstream-ledger/SKILL.md)     | Starts or continues a workstream tracked in a ledger.                                                                     |
| [`write-design-doc`](../skills/write-design-doc/SKILL.md)       | Writes a design doc that settles key decisions before implementation.                                                     |

### Explain and catch up

| Skill                                           | What it does                                                                         |
| ----------------------------------------------- | ------------------------------------------------------------------------------------ |
| [`bro`](../skills/bro/SKILL.md)                 | Explains the previous reply again in everyday words.                                 |
| [`catch-up`](../skills/catch-up/SKILL.md)       | Gives a short status summary grouped by theme, for "catch me up" or "where are we".  |
| [`compound`](../skills/compound/SKILL.md)       | Turns what a chat learned into lasting workspace docs.                               |
| [`how`](../skills/how/SKILL.md)                 | Explains how code works, using pstack's `how` at a pinned revision.                  |
| [`ketchup`](../skills/ketchup/SKILL.md)         | Catches you up since your last message, then takes waiting decisions one at a time.  |
| [`recall`](../skills/recall/SKILL.md)           | Rebuilds workspace state after compaction or a new thread, and finds past decisions. |
| [`reload`](../skills/reload/SKILL.md)           | Re-reads global, model-policy, workspace and named skill instructions from disk.     |
| [`retro`](../skills/retro/SKILL.md)             | Runs a retrospective on a coding session.                                            |
| [`show-me`](../skills/show-me/SKILL.md)         | Explains technical work with diagrams, structural diffs and short code.              |
| [`teach`](../skills/teach/SKILL.md)             | Teaches a change or subsystem with `how`, `why` and figures, using pstack's `teach`. |
| [`triage-work`](../skills/triage-work/SKILL.md) | Walks through a backlog with you, one decision at a time.                            |
| [`walkthrough`](../skills/walkthrough/SKILL.md) | Walks you through code or a change, one chapter per reply.                           |
| [`why`](../skills/why/SKILL.md)                 | Explains why code is built a certain way, from commits and PR discussions.           |

### Write code

| Skill                                                                           | What it does                                                                                       |
| ------------------------------------------------------------------------------- | -------------------------------------------------------------------------------------------------- |
| [`coding-standards`](../skills/coding-standards/SKILL.md)                       | Shared engineering rules for any language.                                                         |
| [`api-design`](../skills/api-design/SKILL.md)                                   | Designs or audits an API, module boundary or codebase structure using six lenses.                  |
| [`effect`](../skills/effect/SKILL.md)                                           | Opinionated guide for building production TypeScript applications with Effect v4.                  |
| [`go-coding-standards`](../skills/go-coding-standards/SKILL.md)                 | Go additions to the shared rules.                                                                  |
| [`typescript-coding-standards`](../skills/typescript-coding-standards/SKILL.md) | TypeScript additions to the shared rules, routing Effect v4 work to `effect` and covering Alchemy. |
| [`correct`](../skills/correct/SKILL.md)                                         | Finds mistakes agents repeat in a repository and makes each one impossible.                        |
| [`simplify`](../skills/simplify/SKILL.md)                                       | Reviews a finished change for reuse, needless compatibility code and efficiency, then fixes it.    |
| [`autoresearch`](../skills/autoresearch/SKILL.md)                               | Improves a measured number by testing changes against a baseline, one experiment per agent.        |
| [`create-verification-skill`](../skills/create-verification-skill/SKILL.md)     | Generates a project skill that launches the app, drives a real user path and saves evidence.       |
| [`maintain-verification-skill`](../skills/maintain-verification-skill/SKILL.md) | Keeps that verification skill and its feature map current.                                         |
| [`statechart`](../skills/statechart/SKILL.md)                                   | Checks a TLA+ model or a Lean 4 proof and draws it as Mermaid, using pstack's `statechart`.        |

### Review

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/review-security-gates-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="assets/review-security-gates-light.svg" />
  <img
    alt="Review and security gates showing base-pinned rules, two-pass review, security and risk checks, human delivery, and learned guidelines"
    src="assets/review-security-gates-light.svg"
  />
</picture>

| Skill                                                                           | What it does                                                                                                |
| ------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------- |
| [`code-review`](../skills/code-review/SKILL.md)                                 | Reviews changes for defects, then repository standards, then the original spec.                             |
| [`defect-review`](../skills/defect-review/SKILL.md)                             | Finds the bugs a change introduces in two passes: find broadly, then keep what the code confirms.           |
| [`security-review`](../skills/security-review/SKILL.md)                         | Reviews a change or repository with STRIDE, the OWASP Top 10, the OWASP LLM Top 10 and supply chain checks. |
| [`pr-risk-assessment`](../skills/pr-risk-assessment/SKILL.md)                   | Scores a pull request's risk and gives an Approve or Do not approve verdict.                                |
| [`pull-request-layer-manifest`](../skills/pull-request-layer-manifest/SKILL.md) | Splits a pull request into narrated layers for a reviewer, with checked diff coverage.                      |
| [`learn-review-guidelines`](../skills/learn-review-guidelines/SKILL.md)         | Learns a repository's review rules from past review comments that authors acted on.                         |
| [`docs-review`](../skills/docs-review/SKILL.md)                                 | Reviews documentation for facts, regressions, writing, structure and rendering.                             |

### Git, issues and delivery

| Skill                                                     | What it does                                                                           |
| --------------------------------------------------------- | -------------------------------------------------------------------------------------- |
| [`commit`](../skills/commit/SKILL.md)                     | Commit scope, message format and limits, including checkouts shared with other agents. |
| [`issue`](../skills/issue/SKILL.md)                       | Records a request or hands off work as a local or remote issue.                        |
| [`librarian`](../skills/librarian/SKILL.md)               | Caches remote Git repositories for reading their source.                               |
| [`pr`](../skills/pr/SKILL.md)                             | Opens, repairs, watches and lands pull requests.                                       |
| [`take`](../skills/take/SKILL.md)                         | Takes a GitHub issue from assignment to an open pull request.                          |
| [`update-changelog`](../skills/update-changelog/SKILL.md) | Rules for updating a changelog.                                                        |
| [`visual-pr`](../skills/visual-pr/SKILL.md)               | Writes a pull request body from HumanLayer's template, only when you name it.          |

### Missions

A mission is a large project that the agent plans with you into features and milestones. The T3
Code mission runner then runs it with worker agents and checks each milestone with validators.
Start one with `missions`. The mission loads the other five skills itself.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/missions-lifecycle-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="assets/missions-lifecycle-light.svg" />
  <img
    alt="Missions lifecycle showing upfront planning, runner sequencing, feature workers, dual milestone validators, and fix or milestone loops"
    src="assets/missions-lifecycle-light.svg"
  />
</picture>

| Skill / Guide                                                                          | What it does                                                                 |
| -------------------------------------------------------------------------------------- | ---------------------------------------------------------------------------- |
| [`missions`](../skills/missions/SKILL.md)                                              | Starts, resumes or runs a mission (explicit-only entrypoint).                |
| [`planning.md`](../skills/missions/references/planning.md)                             | Internal guide: plans the mission with you, from requirements to milestones. |
| [`define-worker-skills.md`](../skills/missions/references/define-worker-skills.md)     | Internal guide: designs the worker types and writes a skill for each.        |
| [`worker-base.md`](../skills/missions/references/worker-base.md)                       | Internal guide: startup, cleanup and handoff steps every worker follows.     |
| [`scrutiny-validator.md`](../skills/missions/references/scrutiny-validator.md)         | Internal guide: checks a milestone with tests and per-feature review.        |
| [`user-testing-validator.md`](../skills/missions/references/user-testing-validator.md) | Internal guide: checks a milestone the way a user would use it.              |

### Repository readiness and automation

| Skill                                                           | What it does                                                                                  |
| --------------------------------------------------------------- | --------------------------------------------------------------------------------------------- |
| [`readiness-report`](../skills/readiness-report/SKILL.md)       | Scores how ready a repository is for agents, against 84 criteria.                             |
| [`readiness-fix`](../skills/readiness-fix/SKILL.md)             | Fixes failing readiness criteria through pull requests.                                       |
| [`setup-environment`](../skills/setup-environment/SKILL.md)     | Writes and tests a setup script so a fresh T3 Code worktree starts ready to work.             |
| [`install-code-review`](../skills/install-code-review/SKILL.md) | Sets up automatic review of new pull requests as draft comments.                              |
| [`install-triage`](../skills/install-triage/SKILL.md)           | Sets up a scheduled Slack triage bot that files Linear or Jira tickets.                       |
| [`cve-remediation`](../skills/cve-remediation/SKILL.md)         | Turns vulnerability scanner findings into tasks that fix agents take to merged pull requests. |
| [`automation-memory`](../skills/automation-memory/SKILL.md)     | Shows or corrects what a scheduled automation remembers between runs.                         |

### Documents and writing

| Skill                                                           | What it does                                                                      |
| --------------------------------------------------------------- | --------------------------------------------------------------------------------- |
| [`agents-md`](../skills/agents-md/SKILL.md)                     | Creates, updates or audits a repository's `AGENTS.md`.                            |
| [`confluence`](../skills/confluence/SKILL.md)                   | Reads and writes Confluence Cloud pages and attachments.                          |
| [`mermaid-png`](../skills/mermaid-png/SKILL.md)                 | Renders Mermaid diagrams to PNG.                                                  |
| [`product-description`](../skills/product-description/SKILL.md) | Documents product behavior feature by feature from source, tests and live checks. |
| [`unslop`](../skills/unslop/SKILL.md)                           | Removes AI writing patterns from prose.                                           |
| [`visual-explainer`](../skills/visual-explainer/SKILL.md)       | Builds self-contained HTML explanations, slides and videos.                       |
| [`wiki`](../skills/wiki/SKILL.md)                               | Generates or incrementally updates a codebase wiki pinned to a Git revision.      |

To write or maintain agent instructions and skills, see
[Write rules for agents](../skills/references/agent-instructions.md).

### Personal tools

| Skill                                                                                   | What it does                                                                        |
| --------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------- |
| [`apple-notes`](../skills/apple-notes/SKILL.md)                                         | Manages Apple Notes.                                                                |
| [`apple-reminders`](../skills/apple-reminders/SKILL.md)                                 | Manages Apple Reminders.                                                            |
| [`orbstack`](../skills/orbstack/SKILL.md)                                               | Checks and controls OrbStack and Docker on macOS.                                   |
| [`prepare-system-design-interview`](../skills/prepare-system-design-interview/SKILL.md) | Prepares a system design interview with a candidate brief and an interviewer guide. |

## Software factory flows

These six flows organize repository setup, planning, delegated builds, review, unattended automations, and feedback.

<picture>
  <source media="(prefers-color-scheme: dark)" srcset="assets/software-factory-flows-dark.svg" />
  <source media="(prefers-color-scheme: light)" srcset="assets/software-factory-flows-light.svg" />
  <img
    alt="Software factory flows across agent-stuff skills from repository preparation to learn and recall"
    src="assets/software-factory-flows-light.svg"
  />
</picture>

| Flow                    | What it handles                                | Key skills and tools                                                                                                                                                                                                                                                                                                                         |
| ----------------------- | ---------------------------------------------- | -------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| **1. Prepare the Repo** | Readiness scoring, gap fixes, worktrees, hooks | [`onboard-project`](../skills/onboard-project/SKILL.md), [`readiness-report`](../skills/readiness-report/SKILL.md), [`readiness-fix`](../skills/readiness-fix/SKILL.md), [`setup-environment`](../skills/setup-environment/SKILL.md), [`agents-md`](../skills/agents-md/SKILL.md), [`agentctl`](../cmd/agentctl)                             |
| **2. Plan & Design**    | Contracts, design docs, decisions, ledgers     | [`define-goal`](../skills/define-goal/SKILL.md), [`grill-for-unknowns`](../skills/grill-for-unknowns/SKILL.md), [`prototype`](../skills/prototype/SKILL.md), [`write-design-doc`](../skills/write-design-doc/SKILL.md), [`decisions`](../skills/decisions/SKILL.md), [`workstream-ledger`](../skills/workstream-ledger/SKILL.md)             |
| **3. Build & Missions** | Workers, validators, live QA, tuning           | [`delegated-execution`](../skills/delegated-execution/SKILL.md), [`take`](../skills/take/SKILL.md), [`missions`](../skills/missions/SKILL.md), [`create-verification-skill`](../skills/create-verification-skill/SKILL.md), [`autoresearch`](../skills/autoresearch/SKILL.md), [`simplify`](../skills/simplify/SKILL.md)                     |
| **4. Review & Ship**    | Defects, security, PR risk, layered diffs      | [`code-review`](../skills/code-review/SKILL.md), [`defect-review`](../skills/defect-review/SKILL.md), [`security-review`](../skills/security-review/SKILL.md), [`pr-risk-assessment`](../skills/pr-risk-assessment/SKILL.md), [`pull-request-layer-manifest`](../skills/pull-request-layer-manifest/SKILL.md), [`pr`](../skills/pr/SKILL.md) |
| **5. Automations**      | Slack triage, PR review bot, CVE fixes         | [`install-triage`](../skills/install-triage/SKILL.md), [`install-code-review`](../skills/install-code-review/SKILL.md), [`cve-remediation`](../skills/cve-remediation/SKILL.md), [`automation-memory`](../skills/automation-memory/SKILL.md)                                                                                                 |
| **6. Learn & Recall**   | Review guidelines, corrections, recall, retros | [`learn-review-guidelines`](../skills/learn-review-guidelines/SKILL.md), [`correct`](../skills/correct/SKILL.md), [`recall`](../skills/recall/SKILL.md), [`ketchup`](../skills/ketchup/SKILL.md), [`retro`](../skills/retro/SKILL.md)                                                                                                        |

## Skill requirements

Check this list before you use these skills. It covers tools, accounts, limits and defaults.

- `triage-work` reads work records from the context folder. Create the folders from
  [`context/templates/`](../context/templates). See [Context folder](workspaces.md#context-folder).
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
  `rsvg-convert` from librsvg. See [installation help](../skills/mermaid-png/SKILL.md#when-it-fails).
- `cve-remediation` runs up to three fix agents at a time. Further tasks wait in a queue until a slot
  opens.
- `missions` needs T3 Code. It defaults to Sol medium for workers and Terra high for validators.
  Validators start one reviewer and one tester per milestone, on the review role's model (Sol high by
  default). Planning asks you to confirm these settings. You can choose other supported models, and
  the workers, validators and helpers may all use the same one.
- `readiness-report` checks 84 criteria across nine categories.
  - Both readiness skills use Git. Criteria that read the forge need the GitHub CLI or `glab`.
  - The report runs the bounded test check, devcontainer startup and interactive QA in a temporary
    copy of the checkout. Test checks use the repository's own toolchain.
  - Interactive QA runs only after you agree. If it cannot run, complete QA instructions count as
    evidence.
- Web development servers run through Portless, as the [tool defaults](../AGENTS.md#tools-and-delegation)
  say.
- `visual-explainer` needs Node.js to render HTML. Its browser check also needs `playwright-core` and
  Chrome or Playwright's Chromium.
- MP4 export in `visual-explainer` needs ffmpeg and Chrome or Playwright's Chromium. The
  [upstream renderer command](../skills/visual-explainer/references/video.md#check-then-render) includes
  Playwright (`playwright-core`).
- The command line route of `pr` needs the [GitHub CLI](https://cli.github.com/). For stacked pull
  requests, run `gh extension install github/gh-stack`.
- `statechart` needs Node.js 22.18 to 22.x or 23.6+, Bun 1.1.5+, or Deno 2.0+, plus `mise` and
  network access on first run to install TLC and Java. Chart rendering uses Pele.
  Lean 4 mode supports only Lean `v4.34.1`. It uses `LEAN_SYSROOT`, then `lean` and `lake` on `PATH`,
  or installs that version with `mise`, which needs network access. It runs code from the proof's
  package, so use it only on packages you trust.

## External skills

`egm`, `how`, `pstack`, `rpi`, `statechart`, `teach`, `visual-pr` and `why` are
wrapped skills. They ship here and load their upstream source at a pinned revision, as
[wrapped skills](../skills/references/wrapped-skills.md) describes. Do not install those upstream skills
separately. If you previously installed standalone copies of any of them (such as `statechart`),
back up or remove those unmanaged directories from your agent home before
running `agentctl update`, because `agentctl update` aborts when an unowned destination already
exists.

The rules name some skills from other repositories. Install the ones your work needs:

- `agent-memory-repo` when you set up a global memory repository.
- `writing-guidelines` for documents a person reviews, as the
  [writing reference](../skills/references/writing.md) asks. Without it, the agent applies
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
