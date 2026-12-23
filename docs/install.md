# Install or remove agent-stuff

You can follow these steps yourself, or paste the [install prompt](../README.md#install) into a coding
agent.

If you are an agent, run steps 1 to 3, then show the user the preview and every file you want to move.
Wait for their approval before step 4. Never delete a user's file, and never use `--force`.

## Install

1. Check that you have macOS or Linux, Git, and Go 1.25 or newer:

   ```bash
   git --version
   go version
   ```

2. Clone the repository into a folder outside your projects that you keep, because updates build from
   it. Then build
   `agentctl`, the command that installs and updates agent-stuff:

   ```bash
   git clone https://github.com/kwanpham2195/agent-stuff.git
   cd agent-stuff
   go build -o "$HOME/.local/bin/agentctl" ./cmd/agentctl
   ```

   If your shell cannot find `agentctl`, add this line to your shell settings, such as `~/.zshrc` or
   `~/.bashrc`, and open a new terminal:

   ```bash
   export PATH="$HOME/.local/bin:$PATH"
   ```

3. Preview the changes. This command changes nothing:

   ```bash
   agentctl setup --dry-run
   ```

   It exits with 1 when there is something to set up, which is normal the first time. It lists the
   changes to your agents' settings folders. `Conflict` marks a file or folder of yours
   that is in the way. Setup never replaces it, but that agent misses the shared rules or skills until
   you move it.

   The preview leaves out the shared files that go into `~/.agents`, and the skill links for
   Antigravity.

4. If the preview shows a `Conflict`, keep your own files this way:

   - **Rules**, such as `~/.claude/CLAUDE.md` or `~/.codex/AGENTS.md`. Copy the rules you want to keep
     into `~/.agents/USER.md`, under a `## Private instructions` heading. Then move the original to a
     backup folder.
   - **Skills**, such as `~/.claude/skills`. Copy each skill folder into `~/.agents/skills`. Rename a
     folder if its name is already there. Then move the original to a backup folder.
   - **Settings that are a link**, such as a `~/.claude/settings.json` that your dotfiles manage. Setup
     does not change a linked file. Replace the link with a copy of the file, or leave it and use that
     agent without the hooks.

5. Connect your agents:

   ```bash
   agentctl setup
   ```

   If it stops with `destination collision`, `~/.agents` already has files or folders of yours with
   the same names as shared ones. The error lists them. Move them to your backup folder and run the
   command again. If `~/.agents/AGENTS.md` is one of them, copy your rules into `USER.md` first.

6. Check the result:

   ```bash
   agentctl doctor
   ```

   Each line starts with `ok`, `warn`, or `fail`, and a problem comes with its reason.

7. If you use Codex, run `/hooks` in Codex and trust the `agentctl` hooks. Codex skips them until you
   do, and `doctor` shows a warning. An agent cannot do this step for you.

8. Start a new session in your agent, because a running session does not load the new rules.

## What setup changes

Setup downloads one copy of the rules and skills into `~/.agents`, then points each agent at it:

| Agent       | What it gets                                                               |
| ----------- | -------------------------------------------------------------------------- |
| Claude Code | A `CLAUDE.md` that loads the shared rules, a link to the skills, and hooks |
| Codex       | A link to the shared rules, and hooks                                      |
| Antigravity | A link to each skill, and hooks                                            |
| Cursor      | A rule file that tells Cursor to read the shared rules                     |
| Pi          | A link to the shared rules                                                 |

Setup connects Antigravity, Cursor, and Pi only when their settings folders exist. It adds its hooks to
your existing settings and first saves a copy of that file, with a name that ends in `.agentctl.bak`.
See [how each agent is connected](agentctl.md#how-each-agent-is-connected) for the exact files.

## Remove agent-stuff

`agentctl` has no uninstall command, so remove its parts in this order. These steps move your notes and
settings to a backup and delete only what setup created.

1. List your workspaces. For each one, the output shows its `path` and the repositories it is linked to,
   under `code_roots`:

   ```bash
   agentctl workspace status --json
   ```

2. Detach each repository. This removes the links and the Git hooks from it:

   ```bash
   agentctl workspace unlink <workspace> <repository folder>
   ```

3. Remove the Git hooks from each workspace folder too. Otherwise you cannot commit there after
   `agentctl` is gone. Run this with each `path` from step 1:

   ```bash
   for event in pre-commit pre-push post-merge post-checkout post-rewrite; do
     git -C <path> config --local --remove-section "hook.agentctl-$event"
   done
   ```

   On Git older than 2.54, run `git -C <path> config --local --unset core.hooksPath` instead,
   but only if that setting points into `~/.agents/hooks`.

4. Delete the agent hooks that run `agentctl`. Keep your other hooks:

   - In `~/.claude/settings.json` and `~/.codex/hooks.json`, delete the entries under `SessionStart` and
     `PreToolUse` whose command contains `agentctl`.
   - In `~/.gemini/config/hooks.json`, delete the `agentctl` key.

5. Disconnect your agents. Some of these files may be your own, so check each one first:

   - Delete `~/.claude/CLAUDE.md` and `~/.cursor/rules/agents.mdc` only if they contain
     `<!-- managed by agentctl -->`. If you added rules of your own to the file, copy them out first.
   - Delete `~/.claude/skills`, `~/.codex/AGENTS.md`, `~/.pi/agent/AGENTS.md`, and the entries in
     `~/.gemini/config/skills` only if they are links into `~/.agents`. `ls -l` shows where a link
     points.

6. Move `~/.agents` to a backup folder. It holds your notes, your `USER.md`, your own skills, and your
   settings. Keep the backup until you have copied out what you need.

7. Delete `~/.local/bin/agentctl`, your clone of this repository, and the download cache. The cache is
   `~/Library/Caches/agentctl` on macOS and `~/.cache/agentctl` on Linux.

8. Move back the files that you moved away when you installed, then start a new session.

An agent may not be allowed to change its own settings folder. If a step is refused, ask the agent for
the command and run it yourself before you go on.
