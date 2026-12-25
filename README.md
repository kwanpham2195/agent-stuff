# agent-stuff

agent-stuff gives all your coding agents the same rules, the same skills, and a memory of your work.
Install it once, and Claude Code, Codex, Antigravity, Cursor, and Pi all read it from `~/.agents`. T3 Code
works through Claude Code, Codex, or Antigravity.

With it, your agent can:

- **Pick the right method for a task.** A skill is a set of instructions for one kind of work, such as
  a code review or a pull request. You describe the task, and the agent picks the skill.
- **Continue where you stopped.** Progress and lasting rules go into private notes on your machine, so a
  new session can read them.
- **Avoid common accidents.** In Claude Code, Codex, and Antigravity, a hook refuses Git commands that
  throw away uncommitted work.

These rules record how one developer works. For example, your agent commits finished work locally, but
pushes only when you ask. Read [`AGENTS.md`](AGENTS.md) before you install, because every session
follows it.

## Install

Paste this prompt into Claude Code, Codex, or another coding agent that can run commands:

```text
Set up agent-stuff on this machine. It gives my coding agents shared rules, skills, and memory.
It needs macOS or Linux, Git, and Go 1.25 or newer. If one is missing, stop and tell me.

1. Clone https://github.com/kwanpham2195/agent-stuff.git into a folder outside my projects that I can
   keep, such as ~/agent-stuff. Updates build from it.
2. In that folder, run: go build -o "$HOME/.local/bin/agentctl" ./cmd/agentctl
   If ~/.local/bin is not on my PATH, ask me before you change my shell settings.
3. Run: agentctl setup --dry-run
   It changes nothing, and it exits with 1 when there is something to set up. Tell me what would
   change. If it shows a Conflict, read docs/install.md in the clone and tell me which of my files you
   want to move. Then stop and wait for my OK.
4. After my OK, move those files as docs/install.md says, then run: agentctl setup
   If it stops with an error about another of my files, ask me before you move that file.
   Never delete my files, and never use --force.
5. Run: agentctl doctor
   Fix each line that starts with fail, but ask me before you change or move my files.
   A warning about Codex hook trust is normal.

When you're done, tell me to start a new session. If I use Codex, tell me to run /hooks there and trust
the agentctl hooks. Then give me the first message from "Try a first task" in README.md.
```

The agent stops at step 3 and waits for you. When it finishes:

1. If you use Codex, run `/hooks` in Codex and trust the `agentctl` hooks. Codex skips them until you do.
2. Start a new session, so your agent loads the new rules.

To do it yourself, follow the same [install guide](docs/install.md). It also explains
[what setup changes](docs/install.md#what-setup-changes) and
[how to remove agent-stuff](docs/install.md#remove-agent-stuff).

## Try a first task

A workspace is a private folder where your agent keeps rules and notes about a project. This task
creates one and shows that a new session remembers what you decided.

1. Open one of your repositories, start a new session, and send a real rule of yours, such as:

   > Register this folder as a workspace with local issues. Then save this rule and its reason
   > in the workspace notes: we support only PostgreSQL, because testing two databases doubled our CI
   > time.

   The agent may ask you to confirm the folder first.

2. Start another new session in the same folder and ask:

   > Which database do we support, and why?

   The agent answers from the saved rule.

Your files stay as they are. The agent adds a few links that Git ignores, and a Git hook that keeps
them in place.

If the agent does not know what a workspace is, check that `~/.agents/AGENTS.md` exists. If the file is
missing, run `agentctl setup` again and read its errors. If the file is there, start a new session.

## Ask for work

Say what you want, what must stay the same, and where to stop:

> Add status filtering to the issues page. Keep the selection in the URL, so reload and back
> navigation preserve it. Implement and verify it, then stop before you commit.

You do not need to know the skill names. These requests are a good start:

| You want to           | Say                                                                               |
| --------------------- | --------------------------------------------------------------------------------- |
| Fix a bug             | "Switching projects resets my filters. Reproduce it, find the cause, and fix it." |
| Review a branch       | "Review this branch against the original request. Do not edit files."             |
| Understand code       | "How does authentication expire and refresh? Show me a diagram."                  |
| Shape an unclear idea | "I want onboarding to feel shorter. Compare options, then stop."                  |
| Open a pull request   | "Open a PR for this branch."                                                      |
| Stop for today        | "Save a checkpoint with the decisions, the blockers, and the next step."          |
| Continue another day  | "Read the last checkpoint and continue the next step."                            |

By default, the agent:

- waits for your approval before it implements a proposal
- has a fresh agent review code and published text before it commits them
- commits finished work locally
- pushes only when you ask
- saves useful findings to your private notes, even when you ask it not to edit files

To change a default for one task, say so in your request.

## Make it yours

Everything here is optional. agent-stuff works without it.

- **Your own rules.** Write them in `~/.agents/USER.md`. Every agent reads this file when it exists, and
  an update never changes it.
- **Your preferences.** Run the `guide-me` skill and ask it to set you up: `/guide-me set up` in Claude
  Code, or `$guide-me set up` in Codex. It asks what you want to change, such as your language, your
  reply style, or which models to use. It shows you each file before it writes.
- **Other tools.** Some skills drive tools that you install yourself. See
  [skill requirements](docs/skills.md#skill-requirements) when a task needs one.
- **Fewer agents.** Remove an agent from the `enabled` list in `~/.agents/config.toml`, and `agentctl`
  stops managing it. The links and hooks that `agentctl` already added stay until you delete them.

## Update

Update `agentctl` first, then the shared files. In your copy of this repository, run:

```bash
git pull
go build -o "$HOME/.local/bin/agentctl" ./cmd/agentctl
agentctl update
agentctl doctor
```

If you use Codex, run `/hooks` in Codex when `doctor` warns about an untrusted hook. Codex skips a
changed hook until you trust it again.

The update replaces the shared rules and skills, including your edits to `~/.agents/AGENTS.md`. It keeps
your notes, your settings, your own skills, and `USER.md`. The [changelog](CHANGELOG.md) lists what
changed.

## Find out more

- [Install guide](docs/install.md) covers installing by hand, what setup changes, and removal.
- [Skills](docs/skills.md) lists every skill, what it needs, and which ones you must call by name.
- [agentctl](docs/agentctl.md) explains what changes in each agent, the hooks, and the settings.
- [Workspaces](docs/workspaces.md) explains where your notes live and how to share them with a team.
- [Contributing](CONTRIBUTING.md) covers changes to agent-stuff and its checks.

agent-stuff uses the MIT license. See [LICENSE](LICENSE) and
[third-party material](THIRD-PARTY.md).
