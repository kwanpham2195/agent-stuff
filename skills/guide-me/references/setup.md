# Setup guide

Walk through the user profile (`$AGENT_HOME/USER.md`), local model overrides (`$AGENT_HOME/model-policy.local.yaml`), and optional project onboarding (`onboard-project` and `create-verification-skill`).

## 1. Inspect current setup

Stay read-only during inspection. Default `$AGENT_HOME` to `~/.agents` when the environment variable is unset.

1. Run `agentctl doctor` when `agentctl` is on `PATH`. If `agentctl` or `$AGENT_HOME/config.toml` is missing, tell the user to run `agentctl setup` first and stop before editing files inside `$AGENT_HOME`.
2. Read `$AGENT_HOME/USER.md` if present.
3. Read [model-policy.yaml](../../../model-policy.yaml) and `$AGENT_HOME/model-policy.local.yaml` if present.
4. Run `agentctl resolve` in the current working directory (`0` means registered, `1` means unregistered, and `2` means a tie, config, path, or usage error). Inspect stderr on exit code `2` rather than assuming a conflict. Also check `.agents/skills/` and `.claude/skills/` for a project `verify-*` skill.
5. Summarize what exists, what is missing, and any warnings or failures from `agentctl doctor`.
6. Use the harness question tool when available to ask once which items to configure (`USER.md`, `model-policy.local.yaml`, project onboarding when the folder is unregistered or lacks an onboarding baseline, and a project verification skill when no `verify-*` skill exists). Skip unchosen items and write nothing without confirmation.

## 2. Personal profile

Write `$AGENT_HOME/USER.md` only after the user confirms the proposed content.

- **Existing file.** Update `$AGENT_HOME/USER.md` in place and preserve existing sections and `## Private instructions` unless the user asks to change them.
- **New file.** Start from these six `##` sections: `Name`, `Handle`, `Languages and time zone`, `Writing and presentation`, `Context root` (leave empty to use `$AGENT_HOME/context/`), and `Private instructions` (optional standing overrides).
- **Content boundaries.** Keep entries short and factual. Never store passwords, tokens, API keys, or other secrets.

## 3. Local model policy

Configure `$AGENT_HOME/model-policy.local.yaml` following [model policy](../../delegated-execution/references/model-policy.md) and [delegation tools](../../delegated-execution/references/tools.md).

1. **Detect live models first.** Build the verified set of providers, model IDs, and effort options before suggesting changes:
   - In T3 Code, call `orchestrator_capabilities` to read enabled `providerInstanceId` entries, available model IDs, and valid effort schemas.
   - Outside T3 Code, inspect the active harness catalog or model list.
   - Use each provider's option key: `codex` uses `reasoningEffort`, `claudeAgent` uses `effort`, and `antigravity` uses `thought_level`. Omit `thought_level` for Antigravity Orchestrator models (`gemini-pro-orchestrator` and `gemini-pro-orchestrator-*`).
   - If no catalog is readable, ask the user to paste or confirm the exact providers, model slugs, and effort options they can run. Treat that user-confirmed list as the verified set for this run, and never guess or invent an unconfirmed slug. If the user cannot confirm the slugs, stop without writing `$AGENT_HOME/model-policy.local.yaml`.
2. **Compare baseline and local overrides.** Compare [model-policy.yaml](../../../model-policy.yaml) against existing `$AGENT_HOME/model-policy.local.yaml` when present. Flag any configured provider that is disabled or any model slug absent from the verified set.
3. **Pick thinking cap and roles.** Ask for `t3.max_thinking` (for example `high`, `medium`, or `low`), then show proposed entries for `t3.roles` (`exploration`, `implementation`, `review`, `review-recall`, `advisor`, `goldfish`, `docs-review`) and relevant `direct.<harness>.roles`. Keep at least two distinct models on each review role (`review`, `review-recall`, `docs-review`) so review pairing picks a model different from the author (for Antigravity Orchestrator models, the underlying Neon, Carbon, or Argon planner model matches the author). Ask whether to accept the mapping or change specific roles.
4. **Validate and write the overlay only.** Check every entry against the verified set before writing: every provider is enabled or confirmed, every model slug is in the verified set, every `:level` matches that model's schema (omitted for Antigravity Orchestrator models), and every review role keeps a distinct fallback. Write only `$AGENT_HOME/model-policy.local.yaml`. Never modify the synced public `$AGENT_HOME/model-policy.yaml`. Tell the user that updated choices apply to new delegated runs and new sessions.

## 4. Optional project onboarding and verification

Set up chosen repository items one at a time, and edit repository files only with explicit authorization.

- **Project onboarding.** When chosen, run [onboard-project](../../onboard-project/SKILL.md) for the current directory.
- **Verification skill.** When chosen and no `verify-*` skill exists, explain that [create-verification-skill](../../create-verification-skill/SKILL.md) runs only when the user invokes it explicitly. Give a ready prompt to invoke it in the project repository and report it as deferred until the user runs it.

## 5. Verify and finish

Run `agentctl doctor` when `agentctl` is on `PATH` to confirm config, hooks, links, and instruction sizes pass. End with paths written, items kept unchanged, items skipped or deferred, and one example prompt in a fenced code block for starting a task with `guide-me`.
