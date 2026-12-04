# Contributing

- Use a skill creator to add or change skills. Follow the [skill rules](skills/references/agent-instructions.md#skills) when choosing one.
- Have a model different from the author review the change. Use [docs-review](skills/docs-review/SKILL.md) for instructions and docs, with [Write rules for agents](skills/references/agent-instructions.md) as the standard. Use [code-review](skills/code-review/SKILL.md) for scripts.
- Run `scripts/check` before pushing. Keep changes generic so contributors can use them with their own setup.

## Test ladder

- Static checks run through `scripts/check` in CI.
- Script tests in `tests/` run in CI.
- Install and update tests run through `scripts/check` in CI.
- Behaviour probes run locally through `scripts/eval` for PRs that change agent behaviour.

## Run behaviour probes

Use the same Python environment as `scripts/check` and have the selected harness CLIs on your PATH.
Run `scripts/eval` to check both Claude Code and Codex twice per probe. For a single check, run
`scripts/eval --harness claude --probe user-profile --runs 1`. Use `--model HARNESS=MODEL` to override
a selected harness's model. The runner prints each model in the results table and gives the location
of the raw answers and error logs. Any failed run gives the command a nonzero exit status.

The runner installs the checkout and a fictional user profile into a temporary home.
Authentication uses the harness, such as an API key already in the environment. If a saved login
requires your normal harness config directory, use `--use-local-config`. This loads the scratch
guide as project instructions and points it at the fixture profile. The harness can also see
user-level instructions from its normal config directory, which can influence the results.
Report this mode with your results.

Add probes in `evals/*.yaml`. Each probe has an ID, a question, case-insensitive `required` and
`forbidden` regular expressions, and a `rule` with a repository-relative `path` and exact `quote`.
Every required expression must match. A match on any forbidden expression fails the probe.
