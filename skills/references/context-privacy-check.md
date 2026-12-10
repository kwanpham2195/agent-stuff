# Workspace privacy and safety checks

## Run the check

In the workspace repository, run `agentctl check --all` to check tracked working-tree files. Pass
explicit paths, `--staged` for staged blobs, or `--skills [dir]` for skill bundles.
`agentctl check --push` reads pre-push ref updates from standard input and checks outgoing commits
and commit messages.

Exit codes are `0` for clean, `1` for findings and `2` for errors. Findings show the path, line,
rule and excerpt, with secrets redacted.

## Configure hooks

For shared workspaces, set `shared: true` in the workspace `AGENTS.md` frontmatter and run
`agentctl apply`. Follow [hook setup](work-lifecycle.md#join-a-shared-workspace). Pre-commit checks
staged files (including privacy checks when `HEAD` or staged `AGENTS.md` sets `shared: true` or an
invalid `shared` value). Pre-push checks outgoing commits regardless of `shared`.

`agentctl apply` installs Git hook shims under `$AGENT_HOME/hooks/` and configures repo-local
`core.hooksPath` on registered `$AGENT_HOME/workspaces/<id>/` repositories. Each shim invokes
`agentctl hook git <event>`, forwards stdin and exit codes to any repository-local hook under
`$(git rev-parse --git-common-dir)/hooks/<event>`, and skips forwarding to itself.

## Review findings

`agentctl check` flags machine and home paths, harness dotdirs outside `.agents/skills/<name>/` and
`.agents/workspace/`, common secrets, unmerged or symlinked files, broken relative Markdown links,
tracked `evidence/*/raw/` or legacy `agent/` additions, missing `<id>-` skill prefixes, and files
over 1 MB on shared repos (5 MB hygiene cap overall).

- Add `privacy-check: allow` on a reviewed line to exempt that line from `privacy` and `secrets`
  line scans (or `context-lint: allow secret-like` for secret-like matches).
- List path globs (one per line) in `.privacy-allow` at the workspace repository root to exempt
  reviewed binary files (NUL bytes), files over 1 MB, and `privacy`'s raw-evidence rule. Path checks
  and non-binary text line scans still run. `.privacy-allow` does not exempt `hygiene` (such as the
  5 MB cap or `evidence/*/raw/`) or `secrets` (which uses inline allow markers or
  `CONTEXT_ALLOW_SECRET_PATHS`). Staged, `--all`, and `--push` checks read the staged, working-tree,
  and per-commit `.privacy-allow` respectively.

Before committing a shared snapshot, run `agentctl check --staged` and review the staged diff for
private details automated checks cannot detect.
