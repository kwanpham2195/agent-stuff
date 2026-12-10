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
`AGENTS.md`. Keep repository-specific build, launch, doctor, drive, and cleanup commands in each
owning repository. Follow the `workspace-verification` reference when running this flow.

## Participating repositories

| Repository identity       | Role | Owning command or verification skill | Isolation and port |
| ------------------------- | ---- | ------------------------------------ | ------------------ |
| `github.com/owner/repo-a` |      |                                      |                    |
| `github.com/owner/repo-b` |      |                                      |                    |

## Shared contract

- Contract, API schema, or package connecting the repositories:

## Combined user flow

- Starting state:
- User action across the boundary:
- Expected observable end state in each repository:

## Run order

Run the procedure in the `workspace-verification` reference (Procedure section) in the installed skills
references directory. List here only the launch order when it differs from the table above.
