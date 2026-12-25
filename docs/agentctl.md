# agentctl reference

`agentctl` installs agent-stuff, connects it to your agents, and runs the hooks that protect your
work. Run `agentctl --help` for the command list.

## How each agent is connected

`agentctl apply` projects shared files under `~/.agents` (or `$AGENT_HOME`) into each enabled
harness listed under `[harnesses].enabled` in `~/.agents/config.toml`:

| Agent       | Key           | What `agentctl apply` manages                                                                                                                                                                                                                                                                             |
| ----------- | ------------- | --------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Claude Code | `claude`      | Writes managed `~/.claude/CLAUDE.md` (`@~/.agents/AGENTS.md` and `@~/.agents/USER.md`), links `~/.claude/skills` to `~/.agents/skills`, and merges `SessionStart` + `PreToolUse` into `settings.json`. `PreToolUse` covers shell calls and the review limit on `Agent` and `mcp__t3-code__delegate_task`. |
| Codex       | `codex`       | Links `~/.codex/AGENTS.md` to `~/.agents/AGENTS.md` and merges `SessionStart` + shell `PreToolUse` into `~/.codex/hooks.json`.                                                                                                                                                                            |
| Antigravity | `antigravity` | Symlinks each skill folder with `SKILL.md` under `~/.agents/skills/` into `~/.gemini/config/skills/<name>` (and prunes stale managed links) and merges `SessionStart` + shell `PreToolUse` into `~/.gemini/config/hooks.json` (under named key `agentctl`) when `~/.gemini/config` exists.                |
| Cursor      | `cursor`      | Writes managed `~/.cursor/rules/agents.mdc` instructing Cursor to read `~/.agents/AGENTS.md`, when the Cursor folder exists.                                                                                                                                                                              |
| Pi          | `pi`          | Links `~/.pi/agent/AGENTS.md` to `~/.agents/AGENTS.md` when `~/.pi/agent/` exists.                                                                                                                                                                                                                        |

## Linked code roots

`agentctl workspace link <id> <code root>` and `agentctl apply` also link a workspace's instructions
and skills into its repositories. [Workspace instructions and skills](../skills/references/workspace-setup.md#workspace-instructions-and-skills)
lists the links. `apply` protects existing files:

- It never replaces a file that Git tracks, a real file or a symlink it did not create.
- Copies under `.agents/skills/<id>-*` and `.claude/rules/<id>.md` are checked against
  `.agentctl-managed.json`. Local edits stay unless you pass `--force`.
- Its paths go into a `# BEGIN agentctl (<id>)` block in `.git/info/exclude`.
- Workspace Git hooks run `apply` after a merge, checkout or rewrite. On Git 2.54 or newer, a
  `post-checkout` hook in the code root also covers new linked worktrees.

## Review round limit

The `PreToolUse` hook counts review launches and stops them past a ceiling. A launch is a review
when its role is `review`, or when its brief has the line
`review-of: <work-id> target=<artifact> rev=<revision>`. `rev` is a commit hash. For an uncommitted
file, use `agentctl review rev <file>`.

The `review-of:` line may be indented, a list item or a quote, and in bold or backticks. Text may
follow a `rev` that is a commit hash.

- **Rounds.** One revision is one round. More launches on that revision, or a retry with the same
  `clientRequestId`, join the round. A missing or non-hash `rev` opens a new round each time.
- **Several reviews in one call.** Antigravity's `invoke_subagent` can launch several. Each one
  counts as a launch. If any would be refused, the whole call is denied and none is counted.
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

Agents read [model-policy.yaml](../model-policy.yaml), layered with optional
`~/.agents/model-policy.local.yaml`, and confirm each model and option in the active harness catalog.
Review defaults before letting agents delegate.

## Discard guard

The shell `PreToolUse` hook for Claude Code, Codex and Antigravity refuses Git commands that discard
uncommitted changes, in every directory:

- `checkout` of paths, `checkout --force` or `--patch`, and `switch --force` or `--discard-changes`.
- `restore`, except `--staged` without `--worktree`.
- `reset --hard` and `reset --merge`.
- `clean` with force or interactive and without `--dry-run`.
- `stash drop` and `stash clear`.
- `worktree remove --force`.
- `rm --force` without `--cached` or `--dry-run`.
- `checkout-index --force` without `--prefix` or `--temp`.
- `read-tree --reset -u` without `--dry-run`.

The same commands are refused when `find` runs them through `-exec`, `-execdir`, `-ok` or `-okdir`.

Conflict forms such as `checkout --ours` and `--merge` are allowed. For `checkout` with one argument,
the hook asks Git: a commit is allowed and a tracked path is refused.

Save the changes with `git stash push` or a commit, or run the command yourself. The guard does not
see Git aliases, scripts and other programs that call Git, or commands sent to `ssh`. It reads a
heredoc body as commands only when a shell reads it as its script.

## Record checks

`agentctl check` validates the work and project records that changed. `related` and `supersedes` take
a record ID or a list of IDs that exist. `supersedes` must not loop, and only one record may
supersede another. A `done` or `dropped` record needs text under `## Closure`. A `done` or `dropped`
project must have no `open` work item.

## Find skills in T3 Code

Type `$` in the message box to list skills, or `/` when **Settings -> Chat -> Show skills in slash
menu** is on. These steps come from T3 Code's public docs and have not been checked in a fresh T3 Code
profile. The same docs say that Claude Code in T3 Code expects explicit-only skills, such as `bro` or
`ketchup`, one per message. Explicit-only skills set `disable-model-invocation: true`.

## Use other locations

Configure custom directories in `~/.agents/config.toml` (`[harnesses.paths]`), or pass
`--agent-home <dir>` / set `AGENT_HOME` when using another root instead of `~/.agents`. Keep
`AGENT_HOME` set in agent sessions so hooks and helpers find it. [`scripts/find-sessions.py`](../scripts/find-sessions.py)
also honors `CLAUDE_HOME`, `CLAUDE_CONFIG_DIR`, `CODEX_HOME`, `GEMINI_HOME`, `ANTIGRAVITY_HOME`, and `--agent-home`.

`agentctl apply` reports `Conflict` instead of clobbering existing unmanaged files or foreign symlinks.
Inspect pending changes with `agentctl diff` and machine health with `agentctl doctor`.

Codex runs a hook only after you trust its exact definition, so an `agentctl` update that changes a
hook entry turns it off in Codex. `agentctl doctor` asks the installed Codex and warns when it skips
an `agentctl` hook. Doctor itself writes nothing, but Codex may update its own state files when asked. Run `/hooks` in Codex to review and trust it.

## Health checks

`agentctl doctor` changes nothing. It compares the installed files with the record in
`.agentctl-state.json` and names the repair for each problem:

| Problem                               | Repair                                                               |
| ------------------------------------- | -------------------------------------------------------------------- |
| A file is missing                     | Run `agentctl update`                                                |
| You changed a file                    | Save your edits first. `agentctl update` replaces the file           |
| A file cannot be read                 | Restore read access                                                  |
| The record is missing, the files stay | Restore the record from a backup, or move the files and set up again |
| `agentctl` has older Go code          | Build `agentctl` again                                               |

A session start also warns the agent when `AGENTS.md`, `skills/references`, `model-policy.yaml` or
`agentctl` itself is missing. Without `agentctl`, the Git and review guards are off.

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

Check [the changelog](../CHANGELOG.md) when updating pinned revisions for renamed skills or behavioral
changes.
