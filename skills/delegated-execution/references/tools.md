# Delegation tools

Use [model policy](model-policy.md) to choose a model, then use the current harness’s tool contract.

| T3 Code  | Procedure                                                                                                                                                                                                                                                                                                                                               |
| -------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| Identity | Treat the session as T3 only when the host context or a T3 tool response ties this caller to a current T3 thread. Installed skills, paths, tool names and pasted thread links do not prove it. If it stays unclear, pause T3 operations and tell the user.                                                                                              |
| Start    | Follow T3’s tool instructions to choose native delegation or `delegate_task`. For `delegate_task`, pass the selected provider, model, and options and keep the task ID.                                                                                                                                                                                 |
| Result   | Wait through the native agent tool for native children. For `delegate_task`, follow its returned `next` and let completion wake the parent when directed.                                                                                                                                                                                               |
| Schedule | Use `schedule_task` when the user asks for a schedule.                                                                                                                                                                                                                                                                                                  |
| Worktree | Use `isolation: "worktree"` when the user requests a separate checkout or when authorized parallel writers would share one checkout. The child returns its branch and head SHA. The parent reviews and integrates the change. Before deleting a worktree, audit its path, branch, uncommitted work and running processes, then get the user’s approval. |

| Claude Code | Procedure                                                                  |
| ----------- | -------------------------------------------------------------------------- |
| Start       | Use the native `Agent` tool with the brief and supported model settings.   |
| Result      | Read the tool result or wait for the background completion notification.   |
| Schedule    | Use a supported scheduler only when the user asks.                         |
| Worktree    | Keep shared checkout writes serial. Use T3 isolation for parallel writers. |

| Codex    | Procedure                                                                           |
| -------- | ----------------------------------------------------------------------------------- |
| Start    | Use native `spawn_agent` when the harness supports the requested role and settings. |
| Result   | Wait through the native agent tool and inspect the child's result.                  |
| Schedule | Use a supported scheduler only when the user asks.                                  |
| Worktree | Keep shared checkout writes serial. Use T3 isolation for parallel writers.          |

| Antigravity | Procedure                                                                                                                                                                                                                      |
| ----------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| Start       | Use `invoke_subagent` (or `define_subagent` first for a custom type) with `Model` (`inherit`, `flash_lite`, `flash`, or `pro`) and `Workspace` (`inherit`, `share`, or `branch`). Resume an existing child via `send_message`. |
| Result      | Rely on reactive wakeup when the subagent finishes or blocks. Do not poll.                                                                                                                                                     |
| Schedule    | Use `schedule` only when the user asks for a timer or recurring schedule.                                                                                                                                                      |
| Worktree    | Use `Workspace: "share"` or `"branch"` for isolated parallel writers instead of creating Git worktrees manually. Integrate edits before calling `manage_subagents` (`kill`), which deletes the child workspace.                |
