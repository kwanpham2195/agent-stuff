# Mission runner contract

The mission runner is a T3 Code file workflow named `mission`. It runs features in order, adds the milestone validators, and hands control
back to the orchestrator thread. Workers and validators never set a feature's status. The runner
owns transitions during a run. While it is stopped or waiting for an answer, the orchestrator may
cancel a pending feature or record independently verified completion.

## Start and resume

The orchestrator starts a run from its own thread:

```sh
t3 workflow start mission --key '<mission-id>/run-<n>' --input '<json>'
```

| Input field             | Meaning                                                                                               |
| ----------------------- | ----------------------------------------------------------------------------------------------------- |
| `missionDir`            | Absolute path of the mission folder, `work/<id>/evidence/<YYYYMMDD>-mission/`.                        |
| `repository`            | Absolute path of the main checkout the mission changes.                                               |
| `baseRef`               | Ref the mission worktree starts from, such as `origin/main`.                                          |
| `orchestratorThread`    | Thread id of the orchestrator, which receives every handback.                                         |
| `workerModel`           | `{ instanceId, model, options? }` for workers.                                                        |
| `validatorModel`        | `{ instanceId, model, options? }` for validators. Must differ from `workerModel`.                     |
| `helperModel`           | `{ instanceId, model, options? }` for every reviewer and flow tester. Must differ from `workerModel`. |
| `reviewersPerMilestone` | Scrutiny reviewers per milestone, 1 or more. Default 1.                                               |
| `testersPerMilestone`   | Flow testers per milestone, 1 or more. Default 1.                                                     |
| `maxAttempts`           | Attempts per feature before the run hands back. Default 3.                                            |
| `skipScrutiny`          | Skip `scrutiny-validator`. Only when the user asked. Default false.                                   |
| `skipUserTesting`       | Skip `user-testing-validator`. Only when the user asked. Default false.                               |
| `agentTimeout`          | Time limit for one worker or validator session. Default `"4 hours"`.                                  |

Resolve the three model inputs before the first run. Honor the user's selections, then use the
[model table](../../../model-policy.yaml) defaults: `implementation` for workers (Sol medium),
`review-recall` for validators (Terra high) and `review` for helpers (Sol high). If `review-recall`
is absent, use `review`. When a default validator or helper choice matches the worker model, apply
the [review pairing rule](../../delegated-execution/references/model-policy.md#review-pairing)
to choose a distinct one. With the default table this applies to the helper: `review` and
`implementation` name the same model. When the user selected the validator or helper and the
default worker matches, choose a distinct worker from the `implementation` role's fallback list,
using that entry's configured level. Resolve an explicitly requested collision with the user. The runner rejects a validator or
helper model that matches the worker model across provider instances. The validator and the helper
may share a model.

Confirm the selections in the harness catalog and the five values with the user during
[planning](planning.md#phase-8-create-mission-proposal), which records them in
`plan.md` under "Validation settings". Pass those values on every run start and resume.

When a selected model is unavailable or hits a usage limit, in a worker, validator or helper
session, stop and ask the user. Do not fall back unasked: an earlier authorization or the fallback
order alone is not enough. When the user authorizes a fallback at that time, follow the
[fallback order](../../delegated-execution/references/model-policy.md#fallback-order) for that role,
using each entry's configured level and skipping any model that matches the worker where it must differ. Record the new
value under "Validation settings", answer the waiting run with `stop`, and start a new run with it.

`<mission-id>` is unique per mission folder: `<work-id>-<YYYYMMDD>` for
`work/<id>/evidence/<YYYYMMDD>-mission/`, and `<work-id>` for the earlier `work/<id>/mission/`.

A run ends when every feature is done, when the orchestrator answers `stop`, or when it is
cancelled. To continue after that, start a new run with a new key and the same `missionDir`. All
mission state lives in files, so the new run picks up where the old one stopped. A feature that was
`in_progress` when a run ended goes back to `pending` and starts from scratch with a new worker.

Only one run per `missionDir` is active at a time. The first step takes a lock in the T3 Code
workflow store, keyed by the mission folder's real path, inside the store's update transaction. A
new run stops at once while the lock names a run that is running, waiting, paused, or cancelled
but not yet cleaned up. The run releases the lock in its `onEnd`.

T3 Code can mark an agent step failed while the worker's turn still runs: after a timeout, a
cancel, or a stop attempt that timed out. A step's status therefore does not show that its worker
stopped; only the worker's thread does. `runner-state.json` records the run and agent step of the
open session, and the thread of the latest session. Before the runner applies a session's result,
restores `features.json`, starts a session or releases the lock, it reads each of those threads,
and the thread the session that just returned ran in, with
`t3 thread show <thread-id> --messages 0 --json`, and for a cancelled run also every agent step of
that run that did not complete, found with `t3 workflow show <run-id> --json`. A thread counts as
stopped when its status is `idle`, `completed`, `interrupted`, `failed`, `cancelled` or
`rolled_back`. A status T3 Code cannot give counts as still running.

One case stays out of reach. When a worker's turn dies, T3 Code asks its thread to stop and, once
the request is accepted, starts the step once more on a new thread, while the first turn may still
be running. The step then records only the new thread: T3 Code overwrites the step's thread id, and
keeps the earlier one nowhere a workflow or the `t3` CLI can read. `t3 workflow show` lists one
`threadId` per step, and a workflow's agent threads are left out of thread lists. The runner
cannot check that first thread. If a session's handoff or the step's `attempts` count in
`t3 workflow show <run-id> --json` suggests a second try, check the first turn in T3 Code before
answering a handback. The T3 Code source, at commit
[`56ac8dc`](https://github.com/pingdotgg/t3code/tree/56ac8dcc4add1559a49cb73f9fec65d4e37f7361):

- `apps/server/src/workflows/workflowAgent.ts:452` starts the step again after a died turn whose
  stop was accepted.
- `apps/server/src/workflows/WorkflowAgentThreads.ts:368` counts `interrupt_requested` as stopped.
- `apps/server/src/workflows/workflowAgent.ts:263` and `WorkflowStore.ts:1471` replace the step's
  `thread_id` with the new thread's.
- `packages/contracts/src/workflow.ts:82` gives a step a single `threadId`.

While a worker may still run, `onEnd` keeps the lock and fails, and T3 Code tries the cleanup again
later, five tries over about six and a half hours. If the lock outlives that, or names a run that no
longer exists, the stop message gives the `t3 workflow store delete` command that clears it. Check
first that none of that run's agent threads is still working.

At the start of every round, so also when a new run starts, the runner settles a session that an
earlier run left open. When a worker may still run, it hands back first (see
[Worker still running](#worker-still-running)). A cancelled or stopped run never applied that
session's result, so the worker may have edited `features.json`. The runner restores the copy from
before that session. When the file had changed, it records a warning in `runner-state.json` and
hands back. Every handback repeats the warning until the orchestrator answers one that carried it
with `continue`.

## Mission worktree

The runner lives in this skill's [runner](../runner/mission.ts) folder; install `mission.ts` and
its `lib/` folder into the T3 Code workflows folder (`~/.t3/workflows/`). If you copied them
instead of symlinking them, replace both `mission.ts` and `lib/` after updating this repository
(before starting or resuming a mission) so the runner points workers and validators to
`skills/missions/references/` rather than the removed standalone mission skills. `repository` must
be a registered T3 Code project.

On the first run, the runner starts one agent in a new T3 Code worktree from `baseRef`, fetching
it first when it is a remote branch such as `origin/main`. That agent runs the repository's setup
(the T3 Code setup action when present, otherwise `init.sh` from the mission folder) and returns.
The runner saves the worktree's branch and `HEAD` in
`runner-state.json` only when `git worktree list` for `repository` lists it as a worktree other
than the main checkout. It does not save the path: before each session it asks
`git worktree list` for the worktree on that branch, and hands back when there is none. Keep the
mission worktree on its branch. Every later worker and validator runs in that worktree, one at a
time, launched with T3 Code's `existing_worktree` workspace. T3 Code may run the
project's setup action again at each of those launches, so keep it idempotent and fast. Workers
commit there. Nothing pushes.

## Files

The orchestrator writes these before the first run. The runner reads them every round.

- `features.json`: `{ "features": [Feature, ...] }`, run in array order.
- `validation-contract.md`: assertions with stable IDs such as `VAL-AUTH-001`.
- `validation-state.json`: `{ "assertions": { "<ID>": { "status": "pending" } } }`.
- `skills/<worker-type>/SKILL.md`: one skill per worker type named in `skillName`.

A feature has `id`, `description`, `skillName`, `milestone`, `preconditions`, `expectedBehavior`,
`fulfills` and `status` (`pending`, `in_progress`, `completed` or `cancelled`). The runner adds
`attempts`. The feature that does the mission's README operation also has `"readme": true`; see
[Completion](#completion).

The runner owns `runner-state.json` and writes each handoff to
`handoffs/<feature-id>-<attempt>.json`, adding `workerThread` (the session's T3 Code thread id) so
validators can read what the worker did. `runner-state.json` keeps, for each completed feature, the
handoff of the session that completed it. The scrutiny brief lists those handoff paths.

The ledger, the work item's `ledger/`, holds `promise.md` and `plan.md`. Every brief names it as
`{ledgerDir}`. A mission folder from before this layout, `work/<id>/mission/`, still works.

The mission folder is committed, so the runner replaces local folders with placeholders such as
`<mission worktree>`, `<mission folder>`, `<scratch>` and `<home>` in the handoffs and the state it
writes. It does not rewrite `features.json` or files that sessions write themselves; each brief
tells them to write relative paths and placeholders.

## Gates the runner enforces

Before the first round, and again after every handback:

- `features.json` parses, feature IDs are unique, and each `skillName` is a mission skill or one of
  the two validators.
- Every assertion ID in `validation-contract.md` appears in exactly one feature's `fulfills`, and
  every `fulfills` ID exists in the contract.
- No feature with `skillName` `scrutiny-validator` or `user-testing-validator` was added by hand.
- No feature joined a milestone after it was validated, whatever the feature's status. When a
  milestone's validators all pass, `runner-state.json` records the milestone's features; any other
  feature in that milestone is refused. Such a milestone is closed to additions; put later work in a
  follow-up milestone, which gets its own validators. A milestone validated by an earlier version
  of the runner has no recorded features. For it, the runner refuses a `pending` or `in_progress` feature (the
  runner resets `in_progress` to `pending` first); a `completed` or `cancelled` addition is not caught.

A failed gate hands back to the orchestrator with the problems listed. Nothing runs until they are
fixed.

## One round

1. When every implementation feature of a milestone is `completed` or `cancelled`, and its
   validators were never added, put `scrutiny-validator` then `user-testing-validator` features for
   that milestone at the top of the list. Each milestone gets them once; `runner-state.json` records
   their IDs.
2. When implementation work is added to a milestone whose validators were added but did not all
   pass yet, a validator that already completed no longer covers the milestone. It goes back to
   `pending`, and the milestone's validators move to the top again.
3. Take the first `pending` feature, skipping a validator while implementation work in its milestone
   is still open, so user testing waits for that work and for scrutiny's new run. If none is
   pending, go to [Completion](#completion). If the feature already used `maxAttempts` attempts,
   hand back instead (see [Attempt limit](#attempt-limit)). Otherwise mark it `in_progress`.
4. Run one agent session for it in the mission worktree with `full-access`: the worker model for
   mission skills, the validator model for validators. The brief points workers to
   [worker-base.md](worker-base.md) and then their mission skill, and points validators to
   [scrutiny-validator.md](scrutiny-validator.md) or
   [user-testing-validator.md](user-testing-validator.md) (plus their helper guide), and names the
   mission folder, the ledger and the feature. A scrutiny brief also lists each feature to review
   with its handoff path and report path. A validator brief names the helper target and counts. Its
   typed result is the
   handoff below. A validator ends its turn to wait for its [helpers](validator-helpers.md); each
   completion wakes it, and it submits the handoff once all have settled. The runner asks for the
   handoff only after the thread had no turn for `agentTimeout`. The step's own `agentTimeout`
   counts from its start, so it usually ends a stuck session first, as a failed attempt. A run cancelled while a validator
   waits can release its lock while a helper still runs, so check the validator's helpers before you
   start another run.
5. Before anything else, confirm that the session's thread reports an ended turn; until then the
   session stays open and the runner hands back (see [Worker still running](#worker-still-running)).
   Then save the handoff. If the agent changed `features.json`, restore the earlier copy and add a
   blocking issue. A `commitId` must exist in the worktree. `successState: "success"` needs
   `validatorsPassed: true`. A scrutiny pass needs a report in
   `validation/<milestone>/scrutiny/reviews/<feature-id>.json` for every completed implementation
   feature of the milestone. Each report must be a file holding a JSON object in the format of
   [feature-reviewer.md](feature-reviewer.md): `featureId` is the feature,
   `handoffPath` names the handoff that completed it, `status` is `pass` or `fail`, `reviewedAt`
   and `summary` are filled in, `transcriptSkeletonReviewed` is `true`, `diffReviewed` is `true`
   (or `false` only when that handoff names no `commitId`), `codeReview` has a `summary` and an
   `issues` list, and `sharedStateObservations` is a list.
   The scrutiny brief marks each feature whose report fails this check as "review needed", so a
   re-run reviews it again.
6. On success with nothing actionable, mark the feature `completed` and move it to the bottom. On
   failure or partial success, put it back to `pending` and count the attempt.
7. Hand back to the orchestrator when the handoff has `discoveredIssues` or `whatWasLeftUndone`,
   sets `returnToOrchestrator`, did not succeed, or the feature reached `maxAttempts`, or the agent
   could not run. Otherwise start the next round.

## Attempt limit

The runner does not start a feature whose `attempts` reached `maxAttempts`. It hands back with the
feature's latest handoff instead. To run the feature once more, record the decision in that handoff
file, then answer `continue`:

```json
{ "retry": { "reason": "<why another attempt will succeed>" } }
```

The decision covers one session. The runner records it as used by the round that starts that
session; if the step runs again after a crash, the same round keeps it. If that session fails, its
new handoff has no `retry`, and the runner hands back again. If the session ends without a handoff,
because its run was cancelled or stopped, the decision is still used: write a new reason to try
again. Otherwise cancel the feature or move its work to another feature.

## Handoff

```ts
{
  successState: "success" | "partial" | "failure";
  returnToOrchestrator: boolean;
  validatorsPassed: boolean; // true only when the required checks ran and passed
  commitId?: string; // when repository code changed
  repoPath?: string; // saved as "<mission worktree>"
  handoff: {
    salientSummary: string; // 1 to 4 sentences
    whatWasImplemented: string;
    whatWasLeftUndone: string; // empty when truly complete
    verification: {
      commandsRun: Array<{ command: string; exitCode: number; observation: string }>;
      interactiveChecks: Array<{ action: string; observed: string }>;
    };
    tests: { added: Array<{ file: string; cases: Array<{ name: string; description: string }> }>; coverage: string };
    discoveredIssues: Array<{ severity: string; description: string; suggestedFix?: string }>;
    skillFeedback: { followedProcedure: boolean; deviations: Array<{ step: string; whatIDidInstead: string; why: string }>; suggestedChanges: string[] };
  };
}
```

## Handback

The runner sends the orchestrator thread a message with the reason, the feature, the handoff path,
the items still open and the exact command to continue, then waits. Answer that wait with
`t3 workflow signal`. Start a new run only after the current run has ended.

The message goes through `t3 thread send`, which the T3 Code server itself answers, so the runner
runs it without blocking the server. Each message has an id, recorded in `runner-state.json` as soon
as it is delivered; a step that runs again skips an id already recorded. If the server stops between
the delivery and that record, the step runs again and the orchestrator gets the message twice. Act
on a wait name once. T3 Code's `t3_thread_send` takes a `clientRequestId` that would close this
window, but a workflow step has no way to pass it: `t3 thread send` has no flag for it, and T3 Code
scopes the key to the calling client session, which is new for every call.

```sh
t3 workflow signal '{"action":"continue"}' --run <run-id> --wait 'orchestrator/<n>'
t3 workflow signal '{"action":"stop","note":"<why>"}' --run <run-id> --wait 'orchestrator/<n>'
```

On `continue`, the runner reruns the gates. It also checks that the handback was dealt with: either
`features.json` changed after the handoff, or the handoff file has a `dismissed` list with a reason
for each actionable item. Otherwise it hands back again with that problem, the same handoff path
and the items still open.

```json
{ "dismissed": [{ "item": "discoveredIssues[0]", "reason": "<why no action is needed>" }] }
```

## Worker still running

When a worker's thread may still be running, the runner hands back with `worker` as the reason,
lists each thread, and waits. Meanwhile no session starts, nothing is restored, and the result of
a session that returned is not applied; that session stays open. Don't edit
mission files while it waits. Check each thread with `t3 thread show <thread-id>`. If its turn
still runs, stop it in T3 Code, or with the `t3_thread_interrupt` tool. Then answer `continue`;
the runner reads the threads again. When T3 Code cannot give a thread's status but you confirmed
the worker stopped, name its key from the handback's open items in `workerStopped`:

```sh
t3 workflow signal '{"action":"continue","workerStopped":["<key>"]}' --run <run-id> --wait 'orchestrator/<n>'
```

## Completion

When no feature is pending, every assertion in `validation-state.json` must be `passed`, and the
README gate must be met: a feature with `"readme": true` is `completed` and the commit in the
handoff that completed it adds or modifies a README file (`README` or `README.*` in any folder,
checked with Git in the mission worktree; deleting or renaming one away does not count), or `promise.md` in the ledger has a line `README waived: <reason>`
recording that the user asked to skip it. If so, the
runner tells the orchestrator the run is complete and ends. If not, it hands back with what is
missing.

Plan the README operation as the last feature of the last milestone, with `"readme": true`, so the
milestone's validators cover it. Its worker creates or updates `README.md` as the
[End-of-Mission Gate](execution.md#end-of-mission-gate) describes.
