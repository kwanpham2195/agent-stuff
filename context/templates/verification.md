---
type: verification
workspace: replace-with-workspace-id
id: <flow-slug>
title: <short title>
status: active
updated: YYYY-MM-DD
---

# <title>

Save as `workspaces/<workspace-id>/verification/<flow-slug>.md` and link it from the workspace
`index.md`. Keep repository-specific build, launch, doctor, drive, and cleanup commands in each
owning repository. Follow the `workspace-verification` reference when running this flow.

## Participating repositories

| Repository identity | Role | Owning command or verification skill | Isolation and port |
| --- | --- | --- | --- |
| `github.com/owner/repo-a` | | | |
| `github.com/owner/repo-b` | | | |

## Shared contract

- Contract, API schema, or package connecting the repositories:

## Combined user flow

- Starting state:
- User action across the boundary:
- Expected observable end state in each repository:

## Run order

1. Pin branch, full `HEAD` SHA, and clean or dirty status for every repository above.
2. Run each repository's own required checks.
3. Launch and doctor each service in dependency order on its isolated port and data directory.
4. Drive the combined user flow above and capture action, response, and downstream side effects.
5. Save `cross-repo-receipt.md` in the owning work item's `evidence/<yyyymmdd>-<slug>/` folder.
6. Stop only processes and sessions started by this run, and verify the receipt remains intact.
