# Delegation tool routing

Read the [model policy](model-policy.md) before choosing a model. Use the active harness's tool
instructions to start, wait for and recover a child. A tool failure grants no authority to switch
runners.

- **T3 Code:** Confirm the current session under [T3 routing](t3-routing.md). Follow the host's
  rules for native delegation and `delegate_task`. Pass the selected provider, model and options,
  retain the task ID and follow the returned `next` action. Use the native wait for native children.
- **Claude Code:** Follow [Claude Code routing](claude-code-routing.md) for the native `Agent` tool
  and its supported settings. Read the result or wait for its completion notification.
- **Codex:** Use native `spawn_agent` when the harness supports the role and settings. Wait through
  the native agent tool and inspect the result.

## Worktrees and schedules

Keep writes serial in a shared checkout. When a separate checkout is authorized, use the active
host's supported isolation. In T3 Code, follow its worktree rules for `isolation: "worktree"`.
Have the child return the branch and head SHA. The parent verifies and integrates the work.
Before removal, follow [worktree cleanup](worktree-cleanup.md).

Schedule only on request. In T3 Code, use `schedule_task` under the host's scheduling rules.
