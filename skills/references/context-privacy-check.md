# Workspace privacy check

## Run the check

From the workspace repository, run `python3 "<agent home>/scripts/check-context-privacy.py" --all`
to check tracked files in the working tree. Pass paths to check specific files or `--staged` to
check staged Git blobs. The `--push` mode reads Git's pre-push ref updates from standard input and
checks file changes and commit messages in outgoing commits.

The checker exits with 0 for a clean check, 1 for findings and 2 if the command cannot run. Each
finding includes the path, line, rule and excerpt. The checker redacts excerpts with secrets.

## Configure hooks

Shared workspaces set `shared: true`, `schema: 1` and `min_check_version: 1` in the workspace index.
Use lowercase `true` or `false` without quotes. Set `core.hooksPath` to the context root's `hooks/`
directory. The pre-commit and pre-push hooks run the privacy check for shared workspaces. You can
run the checker directly in unshared workspaces.

The installed hooks forward arguments and input to executable hooks of the same name in the
`hooks/` directory under `git rev-parse --git-common-dir`. They skip forwarding when both paths refer
to the same file. Hooks other than pre-commit and pre-push only forward. Installer updates save a
`.bak` copy of each replaced context hook and print the backup path.

## Review findings

The checker flags machine paths, private links, harness paths, common secret patterns, tracked
raw evidence, NUL bytes and files over 1 MB. To exempt a reviewed line, add the marker
`privacy-check: allow` on that line. To exempt reviewed binary files, large files or raw evidence,
list path globs in the workspace's root `.privacy-allow` file, one per line. Other checks still
apply. The staged check uses the staged allowlist. The push check uses each commit's allowlist.

Before publishing the first snapshot, have a person review its full file list and contents.
