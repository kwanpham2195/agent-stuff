# Contributing

- Use a skill creator to add or change skills. Follow the [skill rules](skills/references/agent-instructions.md#skills) when choosing one.
- Have a model different from the author review the change. Use [docs-review](skills/docs-review/SKILL.md) for instructions and docs, with [Write rules for agents](skills/references/agent-instructions.md) as the standard. Use [code-review](skills/code-review/SKILL.md) for scripts.
- Run `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`, `golangci-lint run ./...`, and `scripts/check` before pushing. Keep changes generic so contributors can use them with their own setup.

## Test ladder

- Go checks (`gofmt`, `go vet ./...`, `go test -race ./...`, `golangci-lint run ./...`) verify `agentctl` across every package. They run in CI.
- Static checks in `scripts/check` cover skills (`agentctl check --skills`), links, formatting, lint, secrets, and Python script tests (`tests/`). They run in CI.
- The load check in `scripts/eval` builds or locates `agentctl`, runs `agentctl apply` in a scratch home, and tests whether Claude Code and Codex load the installed guide.
- No automated check covers agent behaviour yet. Behaviour scenarios will come in a later change.

## Run the load check

`scripts/eval` checks that Claude Code and Codex load the guide from a fresh installation of your
checkout. It adds a random token to the scratch guide and asks the agent to repeat it without using
tools. A pass shows only that the guide loaded. It does not show that the agent follows any rule.

Have the selected harness CLIs on your PATH, then run `scripts/eval`. Use `--harness claude` or
`--harness codex` to check one. Use `--model HARNESS=MODEL` to override a harness's model. The runner
prints the harness, model, mode and token check result, and the location of the raw output and error
logs. Delete that folder when you no longer need it.

| Result    | Meaning                                                                    |
| --------- | -------------------------------------------------------------------------- |
| `PASS`    | The agent repeated the token.                                              |
| `FAIL`    | The agent answered without the token, or used a tool.                      |
| `BLOCKED` | The check could not run, for example because the harness is not signed in. |

The command exits with a nonzero status unless every selected harness passes.

By default (`isolated` mode), the runner installs the checkout and a fictional user profile into a
temporary home. The harness cannot use a login saved in your normal config directory. Set
`ANTHROPIC_API_KEY` or `CLAUDE_CODE_OAUTH_TOKEN` for Claude Code, and `CODEX_API_KEY` for Codex.

With `--use-local-config`, each harness uses its normal config directory to sign in, and the scratch
guide is loaded as project instructions:

- Claude Code loads project settings only, so your user instructions and settings stay out. Policy
  that an organization manages still applies.
- Codex also loads a global `AGENTS.md` or `AGENTS.override.md` from its config directory. If one
  exists, the runner refuses to run Codex and reports `BLOCKED`. Use `isolated` mode instead.
