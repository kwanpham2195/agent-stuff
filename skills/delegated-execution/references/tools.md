# Delegation tool routing

Use [model policy](model-policy.md) to choose a model. Follow the active harness's tool contract to launch, wait for and recover a child. A tool failure grants no authority to switch harnesses.

- **T3 Code.** [Confirm the current session](t3-routing.md#confirm-the-current-session), then [choose the launch tool](t3-routing.md#choose-the-operation). For `delegate_task`, pass the selected provider, model and options. Keep the task ID and follow the returned `next`. Use the native wait for native children.
- **Claude Code.** Use the native `Agent` tool with the approved brief and supported settings. Follow [Claude Code routing](claude-code-routing.md#launch-and-continue-children) and read the result or wait for the completion notification.
- **Codex.** Use native `spawn_agent` when the harness supports the role and settings. Pass the policy's `reasoningEffort` as `reasoning_effort` when the tool supports that argument. Wait through the native agent tool and inspect the result.

## Worktrees and schedules

Keep writes serial in a shared checkout. When a separate checkout is authorized, use the active
host's supported isolation. In T3 Code, follow its worktree rules for `isolation: "worktree"`.
Have the child return the branch and head SHA. The parent verifies and integrates the work.
Before removal, follow [worktree cleanup](worktree-cleanup.md).

Schedule only on request. In T3 Code, use `schedule_task` under the host's scheduling rules.
