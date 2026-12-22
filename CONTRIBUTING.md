# Contributing

- Use a skill creator to add or change skills. Follow the [skill rules](skills/references/agent-instructions.md#skills) when choosing one.
- Have a fresh agent that did not write the change review it. Use [docs-review](skills/docs-review/SKILL.md) for instructions and docs, with [Write rules for agents](skills/references/agent-instructions.md) as the standard. Use [code-review](skills/code-review/SKILL.md) for scripts.
- Run `gofmt -l .`, `go vet ./...`, `go test -count=1 -race ./...`, `golangci-lint run ./...`, and `scripts/check` before pushing. Keep changes generic so contributors can use them with their own setup.

## Test ladder

- Go checks (`gofmt`, `go vet ./...`, `go test -race ./...`, `golangci-lint run ./...`) verify `agentctl` across every package. They run in CI.
- Static checks in `scripts/check` cover skills (`agentctl check --skills`), links, formatting, lint, secrets, and Python script tests (`tests/`). They run in CI.
- The load check in `scripts/eval` builds or locates `agentctl`, runs `agentctl apply` in a scratch home, and tests whether Claude Code and Codex load the installed guide.
- [`evals/resumption/`](evals/resumption/README.md) checks one agent behaviour: keeping a review limit after compaction. It runs live model calls, so it is manual, not part of CI. [`evals/README.md`](evals/README.md) sets the result format every behaviour check must follow.

## Run the load check

`scripts/eval` checks that Claude Code and Codex load the guide from a fresh installation of your
checkout. It adds a random token to the scratch guide and asks the agent to repeat it without using
tools. A pass shows only that the guide loaded. It does not show that the agent follows any rule.

Have the selected harness CLIs on your PATH, then run `scripts/eval`. Use `--harness claude` or
`--harness codex` to check one. Use `--model HARNESS=MODEL` to override a harness's model. The runner
prints the harness, model, mode, result and token usage for each run, a summary line, and the
location of the raw output and error logs. Delete that folder when you no longer need it.

| Result        | Meaning                                                                                                                                                                             |
| ------------- | ----------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- |
| `PASS`        | The agent repeated the token.                                                                                                                                                       |
| `MODEL_FAIL`  | The run finished cleanly, but the agent answered without the token or used a tool.                                                                                                  |
| `INFRA_ERROR` | The run did not finish cleanly, so it says nothing about the model. For example: a missing CLI, a timeout, no sign-in, a quota or rate limit, a network failure, or a nonzero exit. |

Count `MODEL_FAIL` against the guide and `INFRA_ERROR` against your setup. The summary line reports
both counts separately, for example `pass=1 model_fail=0 infra_error=1`. Tokens are input and output
counts as the harness reports them (Claude's input includes cache reads and writes). When a harness
emits no usage, the runner shows `n/a` and leaves that run out of the total. It never estimates.

The command exits with a nonzero status unless every selected harness passes.

By default (`isolated` mode), the runner installs the checkout and a fictional user profile into a
temporary home. The harness cannot use a login saved in your normal config directory. Set
`ANTHROPIC_API_KEY` or `CLAUDE_CODE_OAUTH_TOKEN` for Claude Code, and `CODEX_API_KEY` for Codex.

With `--use-local-config`, each harness uses its normal config directory to sign in, and the scratch
guide is loaded as project instructions:

- Claude Code loads project settings only, so your user instructions and settings stay out. Policy
  that an organization manages still applies.
- Codex also loads a global `AGENTS.md` or `AGENTS.override.md` from its config directory. If one
  exists, the runner refuses to run Codex and reports `INFRA_ERROR`. Use `isolated` mode instead.

## Run repository checks

Run Go checks plus [`scripts/check`](scripts/check) from a clone:

```bash
gofmt -l .
go vet ./...
go test -race ./...
golangci-lint run ./...
./scripts/check
```

`scripts/check` builds `agentctl` when `AGENTCTL` is not set, runs `agentctl check --skills skills`,
checks Markdown/YAML/JSON formatting (`oxfmt`) and Markdown links in both the checkout and a scratch
stage, lints and formats Python (`ruff`) and `scripts/check` (`shellcheck`), scans for secrets
(`gitleaks`) and absolute home paths, and runs `pytest`. GitHub Actions runs the same checks.

Install Go, ShellCheck, and Gitleaks with your package manager, Oxfmt with
`npm install --global oxfmt`, and Ruff (`ruff`), `pytest`, `markdown-it-py`, and `pyyaml` in an
external Python environment or via `uv`.

## Re-check the new user path

When a change touches `agentctl`, the startup rules in `AGENTS.md`, or harness projections, run
these checks before you merge:

```bash
go test -race ./...
./scripts/check
tmp="$(mktemp -d)"
go build -o "$tmp/agentctl" ./cmd/agentctl
HOME="$tmp/home" "$tmp/agentctl" apply
```

When an agent changes how it finds rules or skills, also run `./scripts/eval` or walk through
the [README](README.md) steps in a clean profile with one provider signed in.
