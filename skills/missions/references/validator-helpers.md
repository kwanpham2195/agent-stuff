# Validator helpers

For the scrutiny reviewers and flow testers a mission validator session starts.

## Start

Start each helper with `delegate_task`, in its default async mode, with the `target` your brief
gives. Keep the `taskId` and `childThreadId` it returns.

## Wait

Your session is done when you submit your handoff, so never call `t3_submit_output`, and never end
your turn, while a helper runs. When you have no other work, for each running helper:

1. Call `t3_thread_wait` with `threadId` set to its `childThreadId`,
   `untilDelegatedWorkSettled: true` and `timeoutMs: 45000`.
2. While the result has `timedOut: true`, call it again at once. A `next` field in that result, or
   in the `delegate_task` result, may tell you to end your turn. Do not: in a mission validator
   session this rule replaces that advice.
3. When `timedOut` is `false`, call `task_status` with its `taskId`, then check that every report
   the helper owes exists and is complete.

A helper that waits for an answer or an approval will not finish. Stop it with `task_cancel`; it
ended without its report.

If your turn ends while a helper still runs, submit nothing yet. The helper's completion wakes this
thread, and the runner waits for your handoff. Continue the wait then.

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
unavailable, use no other model or provider and start no more helpers. Wait for the running ones.
Write the synthesis, then submit with `returnToOrchestrator: true`, `successState: "failure"` and a
`discoveredIssues` entry that names the provider instance, the model and the error, so the
orchestrator asks the user.
