# Workspace verification

Read this reference when a change spans two or more repositories in the same workspace, or when a
change in one repository alters a contract that another repository in the workspace consumes.

Per-repository checks prove each repository in isolation. They do not prove that a real user action
succeeds across repository boundaries, such as a frontend calling a backend through a shared schema
or contract package.

## Ownership split

Keep each piece in one home:

- **Per-repository commands stay in the owning repository.** Each repository owns its build, launch,
  doctor, drive, and cleanup commands in its own verification skill (`.agents/skills/verify-<app>/`)
  or documented scripts. Never copy one repository's internal commands into another repository.
- **The combined procedure lives in workspace records.** Save each cross-repository procedure at
  `workspaces/<workspace-id>/verification/<flow-slug>.md` using the
  [verification template](../../context/templates/verification.md), and link it from
  `workspaces/<workspace-id>/index.md`. If an existing integration repository already owns
  cross-repository end-to-end verification, link that repository from the workspace index instead of
  duplicating the procedure.
- **The revision receipt lives with the work item.** Save each run's pinned revisions and results
  under `work/<id>/evidence/<yyyymmdd>-<slug>/` following [evidence](context-routing.md#evidence).

Never write local workspace paths, sibling checkout paths, or private verification procedures into a
public repository. See the local-path rule in [AGENTS.md](../../AGENTS.md#code-quality).

## Procedure

In a shared workspace, check the current user's grant in the private root index before running
workspace verification. Ask if the grant is missing or the procedure exceeds its scope.

When a workspace has no combined flow yet, start with one flow for one real change that spans two
repositories. Add more flows only after the first flow has a saved receipt.

If a step fails or is blocked, stop driving the flow. Go to step 5 and record `failed` or `blocked`
with the step that stopped, then run step 6.

1. **Pin exact revisions before running.** For every participating repository, record its repository
   identity, branch, full `HEAD` commit SHA (`git rev-parse HEAD`), and clean or dirty status
   (`git status --short`). Record any shared schema, API, or package version that connects them.
   Passing with uncommitted edits proves the working tree only, not a committed revision tuple.
2. **Run per-repository checks first.** Run each changed repository's required checks so local
   failures surface before starting the combined stack.
3. **Launch and health-check the combined stack.** Start each participating service with its owning
   repository's launch command on isolated ports and disposable data directories. Run each
   repository's doctor or readiness check and verify two facts: each running instance matches its
   pinned revision, and each caller points at the sibling service under test rather than a stale
   process or remote environment.
4. **Drive one user action across the boundary.** Exercise the real user path from the entry surface
   (UI, CLI, or caller) across the boundary (API, event, or shared contract) to the downstream side
   effect and back. Cover every agreed A, K, and F criterion that crosses repositories. List any
   stand-in, mock, or stub explicitly. A boundary replaced by a mock stays unverified.
5. **Save the combined revision receipt.** Write `cross-repo-receipt.md` (or `.json`) under
   `evidence/<yyyymmdd>-<slug>/` using the shape below, and place raw logs, snapshots, or traces in
   the Git-ignored `raw/` folder beside it.
6. **Clean up on every exit, without deleting evidence.** Run this step even when an earlier step
   failed. Stop only the processes, browser sessions, and terminal sessions that this run started.
   Confirm the receipt and raw captures remain on disk afterward.

## Combined revision receipt

```markdown
# Cross-repository verification receipt

- Flow: <workspace verification procedure link or flow name>
- Timestamp: <YYYY-MM-DDTHH:MM:SSZ>
- Result: passed | failed | blocked
- Stopped at: <none, or the step that failed or blocked>

## Revisions

| Repository | Branch | HEAD SHA | Working tree | Per-repo check |
| --- | --- | --- | --- | --- |
| <repo identity> | <branch> | <full sha> | clean or dirty | passed, failed, or skipped |

## Shared contract

- Contract or package version: <version, commit, or schema hash>

## Combined check

- Commands run: <exact commands or owning verification skills>
- Criteria evaluated: <A, K, and F IDs with observed result>
- Stand-ins or mocks: <none, or list what stayed unverified>
- Raw captures: <link to raw/ folder>
```

## Invalidation

Any new commit, uncommitted edit, or contract change in a participating repository invalidates the
previous combined receipt. Report the last verified revision tuple alongside what changed, and
re-run the combined procedure before claiming the updated revisions pass together.
