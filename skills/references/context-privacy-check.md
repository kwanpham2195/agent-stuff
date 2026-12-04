# Workspace privacy check

## Run the check

In the workspace repository, run `python3 "<agent home>/scripts/check-context-privacy.py" --all`
to check tracked working-tree files. Pass paths for specific files or `--staged` for staged blobs.
`--push` reads pre-push ref updates from standard input and checks outgoing files and commit messages.

Exit codes are 0 for clean, 1 for findings and 2 for errors. Findings show the path, line, rule and
excerpt, with secrets redacted.

## Configure hooks

For shared workspaces, set `shared: true`, `schema: 1` and `min_check_version: 1` in the index.
Use unquoted lowercase booleans. Follow [hook setup](work-lifecycle.md#join-a-shared-workspace).
Pre-commit checks staged files if either the HEAD or staged index has `shared: true`.
Pre-push checks outgoing commits regardless of the `shared` value.

Hooks use Python 3. Each hook passes arguments and input to the executable hook of the same name
under `git rev-parse --git-common-dir` in `hooks/`. It skips forwarding to itself. Updates save
replaced hooks as `.bak` files and print their paths.

## Review findings

The checker flags machine and harness paths, private links, common secrets, tracked raw evidence,
NUL bytes and files over 1 MB. Add `privacy-check: allow` to exempt a reviewed line. To exempt
reviewed binary files, large files or raw evidence, add one path glob per line to the workspace
repository’s root `.privacy-allow`. Path checks still apply, and files containing NUL bytes skip
the line scan. Staged checks use the staged allowlist. `--all` and explicit paths use the working
tree’s allowlist. Push checks use each commit’s allowlist. Gitlinks are checked by path only.

Before committing the snapshot, run `--staged` and have a person review the staged file list and
contents for private details the checker can miss.
