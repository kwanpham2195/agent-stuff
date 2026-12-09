# Validator helpers

For the scrutiny reviewers and flow testers a mission validator session starts.

## Start

Start each helper with `delegate_task`, in its default async mode, with the `target` your brief
gives. Keep the `taskId` and `childThreadId` it returns.

## Wait

Your session is done when you submit your handoff. Wait for the helpers by ending your turn:

1. Start the helpers, finish any work that does not need their reports, then end your turn. Submit
   nothing yet. The runner waits for your handoff.
2. A helper's completion wakes this thread. On each wake, call `task_status` with the `taskId` of
   every helper. This also marks a finished helper's result as delivered.
3. For each helper that settled, check that every report it owes exists and is complete.
4. While any helper still runs, end your turn again. Start the next batch first when a slot is free.
5. Call `t3_submit_output` only when every helper has settled.

A helper that waits for an answer or an approval will not finish. Stop it with `task_cancel`; it
ended without its report.

## A helper that ends without its report

That is a failed review or test of everything the helper still owed. Record it, and start no
replacement, on this model or another.

- Scrutiny: list each such feature in the synthesis under `reviewsSummary.failedFeatures` and
  `blockingIssues`, and in the handoff's `discoveredIssues`. Write no report for it yourself.
- User testing: list its assertions in the synthesis under `skippedAssertions` with that reason,
  leave them `"pending"` in `validation-state.json`, and name them in `whatWasLeftUndone`.

Submit `successState: "failure"`.

## Usage limit or unavailable model

If `delegate_task` refuses the target, or a helper ends because its model hit a usage limit or is
unavailable, use no other model or provider and start no more helpers. Wait for the running ones
as above.
Write the synthesis, then submit with `returnToOrchestrator: true`, `successState: "failure"` and a
`discoveredIssues` entry that names the provider instance, the model and the error, so the
orchestrator asks the user.
