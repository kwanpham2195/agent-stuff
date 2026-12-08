# agent-stuff

Personal agent instructions, reusable skills, and a local context management framework.

## Contents

- [Changelog](CHANGELOG.md) lists user-visible changes.
- `AGENTS.md` contains the global operating rules.
- `skills/` contains the stable workflows and reference material loaded when a task needs them.
- `context/templates/` contains empty templates for private and shared workspace records.
- `templates/USER.md` is a blank profile the installer copies to `~/.agents/USER.md` when that file is missing.
- `scripts/check-context-privacy.py` and `context/hooks/` check shared workspace records for private data.
- `scripts/validate-skills.py` checks metadata and selected file references in `SKILL.md` files. Use separate checks for link anchors and external skills.
- `model-policy.yaml` lists the default models and options agents read when selecting a model.

## Day-to-day usage

Describe the task in ordinary language. You do not need to invoke every skill or prescribe their order. With the instructions and skills loaded, the agent uses the task to select relevant guidance. The skill catalog below is a reference for discovering capabilities and requesting a particular method.

Start with [installation](#install) and ensure your agent loads the global instructions and discovers the installed skills. Skills provide instructions; they do not install the tools or credentials a task may require.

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

### Prompts you can reuse

For a small task, one sentence is enough:

> Fix the typo in the settings label and run the relevant check.

For a feature, describe observable behavior:

> Add status filtering to the issues page. Keep the selection in the URL so reload and back navigation preserve it. Implement and verify it; stop before committing.

For a bug, give the symptom and expected result:

> Switching projects resets my filters. Reproduce it, find the cause, fix it, and verify the original scenario. Show me the failure path briefly.

For a refactor, state what must stay the same:

> Simplify notification state management without changing public behavior. Show the current and proposed structure before implementing, then wait for my approval.

For an investigation, state the write boundary:

> Trace how authentication expires and refreshes. Explain the failure cases with a sequence diagram. Keep application files unchanged; save useful findings in this workspace's local context.

For a review, identify the comparison and whether edits are allowed:

> Review this branch against the original request and repository standards. Report actionable findings with file references. Do not edit files.

If the outcome is uncertain, start there:

> I want onboarding to feel shorter. Help me define the outcome and compare options first. Stop before implementation.

### Continue through feedback

You can refine the same task without choosing another skill:

```text
You:   Show the proposed structure before implementing.
Agent: Presents the structure, tradeoffs, and open questions.
You:   Use option A, preserve the public API, then implement and verify.
Agent: Makes the agreed change and reports the checks and limitations.
```

Agents choose whether to work inline or delegate. A different model reviews each deliverable before
the agent commits completed, verified changes locally by default. State any limits in your request. Pushes need separate authorization. Agents wait for explicit approval to implement a proposal, even when you ask a follow-up question.

For work that must survive another session:

> Save a checkpoint with the decisions, verification results, blockers, and next step in this workspace's context. I will resume later.

Then resume with:

> Read the checkpoint for the notification refactor, reconcile it with the current branch, and continue the next authorized step.

The agent may ask you to register or select a workspace before saving. Small tasks can stay in chat. "Read-only" requests need separate permission to save notes; see the [context model](#context-model).

To change how an agent replies mid-session, ask in plain language using the same wording across Claude Code, Codex, Cursor, and T3 Code: `"brief: what broke?"`, `"teach for this thread"`, `"for this thread, end every reply with the decision I need to make"`, or `"reset style"`. Requests apply to one reply unless you say `"for this thread"`. See [`skills/references/response-styles.md`](skills/references/response-styles.md).

### When to name a skill

Name a skill when you want its specific method or deliverable, for example: "Use show-me to explain this flow" or "Use code-review to review this branch". Some skills require an explicit request or agreement. Use your agent's skill invocation mechanism when needed; command syntax and available tools depend on the agent. Naming one skill does not require listing every supporting skill it uses.

Use the [working vocabulary](skills/references/glossary.md) to specify scope, approval, or when to stop.

## Skills

The package contains the stable skills below. Each skill is loaded when its task matches; you do not need to name every skill in a request.

### Planning, collaboration, and review

- [`define-outcome`](skills/define-outcome/SKILL.md)
- [`delegated-execution`](skills/delegated-execution/SKILL.md)
- [`docs-review`](skills/docs-review/SKILL.md)
- [`egm`](skills/egm/SKILL.md)
- [`grill-for-unknowns`](skills/grill-for-unknowns/SKILL.md)
- [`in-your-own-words`](skills/in-your-own-words/SKILL.md)
- [`ketchup`](skills/ketchup/SKILL.md)
- [`ayo`](skills/ayo/SKILL.md)
- [`onboard-project`](skills/onboard-project/SKILL.md)
- [`pr-risk-assessment`](skills/pr-risk-assessment/SKILL.md)
- [`prototype`](skills/prototype/SKILL.md)
- [`pull-request-layer-manifest`](skills/pull-request-layer-manifest/SKILL.md)
- [`recall`](skills/recall/SKILL.md)
- [`retro`](skills/retro/SKILL.md)
- [`sharpen`](skills/sharpen/SKILL.md)
- [`show-me`](skills/show-me/SKILL.md)
- [`triage-work`](skills/triage-work/SKILL.md)
- [`walkthrough`](skills/walkthrough/SKILL.md)
- [`workstream-ledger`](skills/workstream-ledger/SKILL.md)

### Implementation and verification

- [`code-review`](skills/code-review/SKILL.md)
- [`coding-standards`](skills/coding-standards/SKILL.md)
- [`correct`](skills/correct/SKILL.md)
- [`create-verification-skill`](skills/create-verification-skill/SKILL.md)
- [`cve-remediation`](skills/cve-remediation/SKILL.md)
- [`defect-review`](skills/defect-review/SKILL.md)
- [`go-coding-standards`](skills/go-coding-standards/SKILL.md)
- [`learn-review-guidelines`](skills/learn-review-guidelines/SKILL.md)
- [`maintain-verification-skill`](skills/maintain-verification-skill/SKILL.md)
- [`pstack`](skills/pstack/SKILL.md)
- [`readiness-fix`](skills/readiness-fix/SKILL.md)
- [`readiness-report`](skills/readiness-report/SKILL.md)
- [`security-review`](skills/security-review/SKILL.md)
- [`typescript-coding-standards`](skills/typescript-coding-standards/SKILL.md)

### Git, issues, and delivery

- [`commit`](skills/commit/SKILL.md)
- [`issue`](skills/issue/SKILL.md)
- [`librarian`](skills/librarian/SKILL.md)
- [`pr`](skills/pr/SKILL.md)
- [`take`](skills/take/SKILL.md)
- [`update-changelog`](skills/update-changelog/SKILL.md)

### Documentation and writing

- [`agents-md`](skills/agents-md/SKILL.md)
- [`confluence`](skills/confluence/SKILL.md)
- [`mermaid-png`](skills/mermaid-png/SKILL.md)
- [`product-description`](skills/product-description/SKILL.md)
- [`unslop`](skills/unslop/SKILL.md)
- [`visual-explainer`](skills/visual-explainer/SKILL.md)
- [`write-design-doc`](skills/write-design-doc/SKILL.md)

For agent instructions and skill maintenance, see [Write rules for agents](skills/references/agent-instructions.md).

### Local tools and setup

- [`apple-notes`](skills/apple-notes/SKILL.md)
- [`apple-reminders`](skills/apple-reminders/SKILL.md)
- [`autoresearch`](skills/autoresearch/SKILL.md)
- [`automation-memory`](skills/automation-memory/SKILL.md)
- [`install-code-review`](skills/install-code-review/SKILL.md)
- [`install-triage`](skills/install-triage/SKILL.md)
- [`orbstack`](skills/orbstack/SKILL.md)
- [`prepare-system-design-interview`](skills/prepare-system-design-interview/SKILL.md)
- [`bro`](skills/bro/SKILL.md)

This repository does not contain workspace records, session transcripts, credentials or authentication data.

## Install

Review `AGENTS.md` and the skills before installing them. These files encode personal workflow and permission choices that you may want to change.

Follow these four steps to run a first task using the bundled skills. Install [external skills](#install-external-skills) and tools when a workflow needs them.

### 1. Install and connect your harness

Run the installer from a clone and pass the flag for each harness you use. T3 Code drives your Claude Code or Codex provider, so pass `--claude`, `--codex`, or both. Other T3 Code providers are not wired by this installer.

```bash
# Example for T3 Code with both Claude Code and Codex
./scripts/install --claude --codex
```

Run `./scripts/install --help` for flags.

The installer copies instructions, model policy, skills, scripts, context templates and the
[privacy checker and Git hooks](skills/references/context-privacy-check.md) into the agent home.
It creates a missing `USER.md`, `context/index.md` and `context/workspaces/`. A fresh install stops
and lists destination collisions.

If you already installed into `~/.agents` and want to connect another harness later, run `./scripts/install --link-only` with `--claude`, `--codex`, or `--cursor`. `--link-only` also creates `~/.agents/context/index.md` and `~/.agents/context/workspaces/` when they are missing. It does not update the installed skills.

Run `./scripts/install --update` to refresh skills, context templates, hooks and shipped scripts.
The installer lists type conflicts before updating, creates a missing context index and workspaces
directory, and preserves your profile, model policy and workspace data.
`--update` keeps your existing `AGENTS.md`. Compare it with the [repository guide](AGENTS.md) and
merge the push and consent rules, agent-home resolution, private instructions, and startup changes.
Keep your customizations.

`--update` leaves files it no longer ships. From an earlier installation of this bundle, remove
`mcp/`, `pptx/`, `video/`, and `extension.ts` from the installed `visual-explainer` skill directory. Also remove the installed `optimize-metric` skill directory; `autoresearch` replaces it.

### 2. Verify skill discovery

1. Start a new thread in T3 Code, or a new session in standalone Claude Code, Codex, or Cursor, so the provider loads your installed skills.
2. Open any sample repository folder.
3. Confirm that a named skill such as `define-outcome` or `bro` is available. Per the public T3 Code docs (not yet verified in a fresh T3 Code profile), typing `$` in the composer lists skills, or `/` when **Settings -> Chat -> Show skills in slash menu** is enabled. Those docs also state that Claude Code in T3 Code expects explicit-only skills (`disable-model-invocation: true`, such as `bro` or `ketchup`) one per message.

### 3. Register a sample workspace

Send your first task inside the sample repository folder. On startup, the agent reads `~/.agents/context/index.md`, finds no workspace owning the folder, and asks whether to register a new workspace, associate the folder with an existing workspace, or continue for this session without registration. For a new workspace, it also asks where issues should live. Once you approve, the agent creates `workspaces/<id>/index.md` and `decisions.md` and adds the mapping to `index.md`.

### 4. Finish one useful task

Try one small, self-contained prompt that needs no external tools:

> Register this folder as a workspace with local issues, then inspect README.md and report any broken links. Do not edit files.

Once that works, fill in `~/.agents/USER.md` with your name, languages, time zone, and writing preferences, and review `~/.agents/AGENTS.md` to adjust tool defaults for your machine.

### Connect your harness

The installer writes shared files to `~/.agents`. Each harness needs to find the instructions and skills there.

| Harness     | Flag       | What it links                                                                                                                                                                                                                                                                                                                                                    |
| ----------- | ---------- | ---------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `--claude` | `~/.claude/CLAUDE.md` to `~/.agents/AGENTS.md`, and `~/.claude/skills` to `~/.agents/skills`. Claude Code (v2.1.277 or later) reads a project's `AGENTS.md` itself when the project has no `CLAUDE.md`, but its only user-level instruction file is `~/.claude/CLAUDE.md`, and it reads user skills only from `~/.claude/skills`, so both links are still needed |
| Codex       | `--codex`  | `~/.codex/AGENTS.md` to `~/.agents/AGENTS.md`. Codex reads user skills from `~/.agents/skills` itself                                                                                                                                                                                                                                                            |
| Cursor      | `--cursor` | Writes `~/.cursor/rules/agents.mdc` as an always-apply rule that tells the agent to read `~/.agents/AGENTS.md`. Cursor reads user skills from `~/.agents/skills` itself. Cursor has no global `AGENTS.md` file, and the rule points to the file instead of copying it, so edits to `AGENTS.md` apply without re-running the installer                            |

Set `CLAUDE_HOME`, `CODEX_HOME`, or `CURSOR_HOME` to use other locations. The installer uses
`CLAUDE_CONFIG_DIR` when `CLAUDE_HOME` is unset or empty. The session finder follows the same
Claude and Codex settings.

Set `AGENT_HOME` to install outside `~/.agents`. Keep it set in agent sessions so the guide can
resolve its files. The installer stops if `CLAUDE.md`, `AGENTS.md`, `agents.mdc`, or `skills` already
exists at a link destination. To connect another harness later, run `./scripts/install --link-only`
with its flag.

Agents read [model-policy.yaml](model-policy.yaml) directly and confirm the selected model and options in the active harness's catalog. Review the defaults for your providers before using delegation.

## Skill requirements

Skills provide instructions; the tools they drive must be installed separately.

- `triage-work` reads work records from the context folders. Create the folders from [`context/templates/`](context/templates) (see the [context model](#context-model)).
- `apple-notes` and `apple-reminders` need macOS, with the [`memo`](https://github.com/antoniorodr/memo) and [`remindctl`](https://github.com/steipete/remindctl) command-line tools.
- `install-triage` needs Python 3, a Slack bot token, and a Linear API key or a Jira API token. Scheduled runs need a host scheduler, such as T3 Code's `schedule_task`.
- `orbstack` needs macOS with [OrbStack](https://orbstack.dev).
- `pull-request-layer-manifest` needs Python 3 for its validator and page renderer, Node.js is needed only to show the page inline through the `visual-explainer` renderer.
- `security-review` reads npm and PyPI metadata with `npm`, `curl` and `jq` when the network is allowed. Its deep option uses the external `security-audit` skill.
- `install-code-review` needs the GitHub CLI, T3 Code with T3 Connect for the webhook URL, and the `post-draft-review` skill. It reviews with `defect-review` or `code-review`, plus an optional `security-review` pass that defaults to off. Automatic review skips generated, build, coverage and lock files and uses P2 as the default threshold for findings with a priority. Configure the path filter and priority threshold per installation. The security pass still reads changed lockfiles. It runs offline and skips package age and popularity checks.
- `mermaid-png` needs Node.js, npm, and network access on first use. PNG output also needs
  `rsvg-convert` from librsvg. See [installation help](skills/mermaid-png/SKILL.md#when-it-fails).
- `cve-remediation` assigns up to three fix agents at a time. Further tasks queue until a slot opens.
- `missions` defaults to Sol medium for implementation and Terra high for validation in T3 Code.
  You can select different supported models. The runner requires workers and validators to use
  different models.
- `readiness-report` evaluates 84 criteria across Factory's nine categories. Both readiness skills
  use Git and need the GitHub CLI or `glab` for criteria that read the forge. The report uses a
  temporary copy of the checkout for the bounded test check, devcontainer startup, and interactive
  QA. Test checks use the repository's toolchain. Interactive QA needs consent before it runs, and
  can use complete QA instructions as evidence if live execution is unavailable.
- Web development servers use Portless under the [tool defaults](AGENTS.md#tools-and-delegation).
- `visual-explainer` needs Node.js to render HTML. Its browser check also needs `playwright-core`
  and Chrome or Playwright's Chromium.
- The CLI route for `pr` needs [GitHub CLI](https://cli.github.com/). For stacked PRs, run
  `gh extension install github/gh-stack`.
- MP4 export needs ffmpeg and Chrome or Playwright's Chromium. The
  [upstream renderer command](skills/visual-explainer/references/video.md#check-then-render)
  includes Playwright (`playwright-core`).

## Context model

The framework treats a workspace as the boundary for related repositories, work records, and reusable local knowledge. [`skills/references/context-routing.md`](skills/references/context-routing.md) defines how an agent selects that workspace. [`skills/references/work-lifecycle.md`](skills/references/work-lifecycle.md) defines checkpoints, review pauses, acceptance, and resumption. [`skills/references/lifecycle-phases.md`](skills/references/lifecycle-phases.md) maps software delivery phases, owners, and post-land handoffs. [`skills/references/workspace-verification.md`](skills/references/workspace-verification.md) defines cross-repository verification procedures and combined revision receipts.

The context folder is a plain directory of Markdown files, `~/.agents/context/` by default, kept out of this repository. You can point to another path in `~/.agents/USER.md`, and you may track the context folder in its own private Git repository. Small tasks remain in the conversation. Repository documentation, issue trackers, and accepted decision records remain authoritative when they already own the information.

### Set up your context folder

The installer copies the empty templates to `~/.agents/context/templates/` and creates `~/.agents/context/workspaces/` and `~/.agents/context/index.md` when they are missing. If you choose a custom context root in `~/.agents/USER.md`, initialize it manually:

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
   [workspace routing](skills/references/context-routing.md#context-and-artifact-routing).
   For a new workspace, follow [context setup](skills/references/work-lifecycle.md#initialize-local-context-history).
   To set up a project after registration, use [onboard-project](skills/onboard-project/SKILL.md).
2. Durable work then lives under `workspaces/<id>/work/<work-id>/`, using the `work.md` template. `project.md` and `research.md` are used for larger efforts and saved findings.

The agent reads the workspace index and decision log at startup. It records lasting decisions in
`decisions.md` using the [accepted decision criteria](skills/references/context-routing.md#accepted-decisions).

The agent asks before registering or merging workspaces, and it keeps secrets out of context files.

### Share a workspace

[Share a reviewed snapshot](skills/references/work-lifecycle.md#share-a-workspace) through a private
remote. Each member [registers their checkout](skills/references/work-lifecycle.md#join-a-shared-workspace).

### Optional pieces

- **Overview board.** You can build an Obsidian Base (a Kanban view over the work notes' properties) for a cross-workspace overview. This repository does not ship one. Without it, agents read the work notes directly. The `obsidian-markdown` and `obsidian-bases` skills help build one; install them separately.
- **Formatting and writing checks.** Add them to the workspace repository as needed.

## Install external skills

Install the skills your workflow requires.

- `rpi` for staged work under [the global guide](AGENTS.md) and `visual-pr` when requested by name.
- `agent-memory-repo` when you configure a global memory repository.
- `technical-writing` and `writing-guidelines` for reviewable artifacts, as the
  [writing reference](skills/references/writing.md) requires. It applies the remaining skills when one
  is unavailable.
- `statechart` for event-order diagnostics.
- `agent-browser` and `agent-desktop` for browser and native desktop work, respectively, under the
  global tool defaults. Use `terminal-control` when the user or workflow selects it.

The remaining skills in the block below support optional workflows. Review each skill before installing it.

```bash
# Staged work, visual PRs, and global memory
npx skills add humanlayer/skills -g --skill rpi
npx skills add humanlayer/skills -g --skill visual-pr
npx skills add AgentMemoryRepo/agentmemoryrepo -g --skill agent-memory-repo

# Writing checks for reviewable artifacts
npx skills add cursor/plugins -g --skill technical-writing
npx skills add vercel-labs/agent-skills -g --skill writing-guidelines

# State-machine checks for event ordering questions
npx skills add cursor/plugins -g --skill statechart

# Browser automation and visual PR evidence
npx skills add vercel-labs/agent-browser -g --skill agent-browser
npx skills add vercel-labs/agent-desktop -g --skill agent-desktop
npx skills add vercel-labs/before-and-after -g --skill before-and-after

# Document conversion
npx skills add firecrawl/anydoc -g --skill convert-documents-to-markdown

# Terminal automation: drives and verifies TUIs and interactive CLIs in a real PTY
npx skills add anomalyco/terminal-control -g --skill terminal-control
cargo install terminal-control

# Optional: review workspace changes, PRs or commits with the host agent's model
npx skills add alibaba/open-code-review -g --skill open-code-review-delegate
```

The instructions also name `rex` for servers, watchers, logs and background terminal work. The Rex app installs that skill itself (`rex skill setup`); it is not available through `npx skills`.

The `skill-creator` skill is supplied by Codex as a system skill in this setup, so this repository does not install a separate copy.

Install and configure the applications a skill drives only when you use that workflow.

## Run repository checks

Run [`scripts/check`](scripts/check) from a clone. It validates skill metadata, checks Markdown links
in the checkout and a fresh install, and checks formatting and lint. It also scans for secrets and
absolute home paths and runs the script tests. GitHub Actions runs the same command.

Install ShellCheck and Gitleaks with your package manager. Install Oxfmt with
`npm install --global oxfmt`. Activate a Python virtual environment outside the clone and run
`python3 -m pip install pytest markdown-it-py pyyaml ruff`. The check can also run Ruff through `uvx`.

## Maintaining this repository

See [Contributing](CONTRIBUTING.md) for the review process and the
[load check](CONTRIBUTING.md#run-the-load-check), which confirms that a harness loads the guide.

### Re-checking the new-user path

Whenever a change touches `scripts/install`, startup instructions in `AGENTS.md`, or provider connection steps in this guide, run these checks before merging:

```bash
python3 scripts/validate-skills.py
HOME="$(mktemp -d)" ./scripts/install --claude --codex --cursor
```

When a provider changes how it discovers instructions or skills, also re-walk the four setup steps under [Install](#install) in a clean profile with one provider signed in and record any steps that required outside help.

## License

MIT. See [LICENSE](LICENSE) and [third-party material](THIRD-PARTY.md).
