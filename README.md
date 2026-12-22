# agent-stuff

agent-stuff gives all your coding agents the same rules, the same skills, and a memory of your work.
Install it once, and Claude Code, Codex, Antigravity, Cursor, and Pi all read it from `~/.agents`. T3 Code
works through Claude Code, Codex, or Antigravity.

With it, your agent can:

- **Pick the right method for a task.** A skill is a set of instructions for one kind of work, such as
  a code review or a pull request. You describe the task, and the agent picks the skill.
- **Continue where you stopped.** Decisions and progress go into private notes on your machine, so a
  new session can read them.
- **Avoid common accidents.** In Claude Code, Codex, and Antigravity, a hook refuses Git commands that
  throw away uncommitted work.

These rules record how one developer works. For example, your agent commits finished work locally, but
pushes only when you ask. Read [`AGENTS.md`](AGENTS.md) before you install, because every session
follows it.

## Install

You need macOS or Linux, Git, Go 1.25 or newer, and one of the agents above.

1. Build `agentctl`, the command that installs and updates agent-stuff:

   ```bash
   git clone https://github.com/kwanpham2195/agent-stuff.git
   cd agent-stuff
   go build -o "$HOME/.local/bin/agentctl" ./cmd/agentctl
   ```

   Make sure that `~/.local/bin` is on your `PATH`.

2. Connect your agents:

   ```bash
   agentctl setup
   ```

   `setup` connects Claude Code and Codex to `~/.agents`. It also connects Antigravity, Cursor, and Pi
   when their settings folders exist. It adds
   [different things to each agent](docs/agentctl.md#how-each-agent-is-connected), and it backs up a
   settings file before it changes the file.

   `setup` never replaces your own files. If one is in the way, do this:

   - **`Conflict` on your rules or skills folder.** Copy your rules into `~/.agents/USER.md`, under
     a `## Private instructions` heading. Copy your skill folders into `~/.agents/skills`, and rename any
     folder whose name is already there. Move the originals away, then run `agentctl setup`
     again.
   - **`destination collision` on a skill.** You already have a skill with the same name. Move that
     folder out of `~/.agents/skills`, then run `agentctl setup` again.

3. Check the result:

   ```bash
   agentctl doctor
   ```

   Each line starts with `ok`, `warn`, or `fail`, and a problem comes with its reason.

4. If you use Codex, run `/hooks` in Codex and trust the `agentctl` hooks. Codex skips them until you
   do, and `doctor` shows a warning.

## Try a first task

Open one of your repositories, start a new session, and send this message:

> Register this folder as a workspace with local issues, then inspect README.md and report any broken
> links. Do not edit the files that Git tracks.

The agent asks before it registers the folder. Registering adds a few links that Git ignores, such as
one to the workspace notes, and a Git hook that keeps them in place. Then the agent reports the broken
links. The files in your repository stay as they are.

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
- has a different model review code and published text before it commits them
- commits finished work locally
- pushes only when you ask
- saves useful findings to your private notes, even when you ask it not to edit files

To change a default for one task, say so in your request.

## Make it yours

Everything here is optional. agent-stuff works without it.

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

The update replaces the shared rules and skills. It keeps your `USER.md`, settings, private skills, and
notes. Put your own rules in `~/.agents/USER.md`, because an update overwrites changes to
`~/.agents/AGENTS.md`. The [changelog](CHANGELOG.md) lists what changed.

## Find out more

- [Skills](docs/skills.md) lists every skill, what it needs, and which ones you must call by name.
- [agentctl](docs/agentctl.md) explains what changes in each agent, the hooks, and the settings.
- [Workspaces](docs/workspaces.md) explains where your notes live and how to share them with a team.
- [Contributing](CONTRIBUTING.md) covers changes to agent-stuff and its checks.

agent-stuff uses the MIT license. See [LICENSE](LICENSE) and
[third-party material](THIRD-PARTY.md).
