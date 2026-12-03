# Retry, polling, and timing

`Schedule` values say when to go again. Use them for retries, polling, pacing, and recurring background jobs rather than loops with manual sleeps.

## Quick review

Who owns each retry or loop, and what stops it? Is every retried effect safe to repeat? What happens to a failed pass or item? Do tests avoid real time?

## Semantics worth remembering

- `Effect.retry` reacts to typed failure only. A defect or an interruption is never retried.
- `Effect.repeat` reacts to success. A failure ends the repetition unless the repeated effect handles it first.
- The first run happens before the schedule is consulted. `Schedule.recurs(3)` therefore means three more runs after the initial one, four at most.
- `Schedule.spaced` waits after each run finishes. `Schedule.fixed` holds executions to a steady cadence.
- Backoff comes from `Schedule.exponential` or `Schedule.fibonacci`. Add `Schedule.jittered` so many clients do not retry in lockstep.
- Bound every retry. `Schedule.recurs` is a counter schedule on its own, and `Schedule.upTo({ times })` limits a schedule that produces delays.
- To observe retries, `Schedule.tapInput` sees each failure that triggers one, and `Schedule.tap` gives you the whole schedule metadata when you need more.
- When running out of attempts should trigger a fallback or a report, use `Effect.retryOrElse`.
- Retry the narrowest step that has a proven idempotency guarantee, and let the last failure stay visible unless the boundary has a truthful fallback.
- When a retry could duplicate a side effect, choose the retry owner and safety guarantee with the [workflow and idempotency guide](workflows-transactions-and-idempotency.md).

Exact combinator names differ by release, so check the installed version.

## A reusable retry policy

```ts
const syncSchedule: Schedule.Schedule<unknown, SyncError> =
  Schedule.exponential("150 millis").pipe(
    Schedule.jittered,
    Schedule.upTo({ times: 6 }),
  )

const syncWithRetry = (id: RecordId) =>
  pushRecord(id).pipe(
    Effect.retry(
      syncSchedule.pipe(
        Schedule.tapInput((error) =>
          Effect.logWarning("Sync.retrying").pipe(
            Effect.annotateLogs({ step: error.step }),
          ),
        ),
      ),
    ),
    Effect.tapError((error) => Effect.logError("Sync.gave_up", error)),
  )
```

This form suits cases where the retry state is useful in logs or metrics. The closing `tapError` reports exhaustion and keeps the typed failure intact.

## Server-suggested delays

When a typed error carries a requested wait, compute the delay inside the schedule, not inside the retried effect: take the larger of your backoff and the requested value.

```ts
type Throttled = {
  readonly waitMs?: number | undefined
}

const throttledSchedule: Schedule.Schedule<Throttled, Throttled> =
  Schedule.exponential("250 millis").pipe(
    Schedule.jittered,
    Schedule.upTo({ times: 4 }),
    Schedule.passthrough,
    Schedule.modifyDelay(({ input, duration }) =>
      Effect.succeed(
        input.waitMs === undefined
          ? duration
          : Duration.max(duration, Duration.millis(input.waitMs)),
      ),
    ),
  )
```

Reach for this when an operation retries on typed provider errors. Handling of `429` at the HTTP client and proactive pacing are in [effect-http-clients.md](effect-http-clients.md).

## Background loops

For a worker that runs pass after pass, handle the expected failures of a pass through the typed error channel:

```ts
const pass = syncOnce().pipe(
  Effect.tapError((error) => Effect.logError("Poller.cycle_failed", error)),
  Effect.ignore,
)

const worker = pass.pipe(Effect.repeat(Schedule.spaced("5 seconds")))
```

This says that expected operational failures are logged and the worker carries on. Defects still surface as defects and can reach supervision, which is what you want.

Recover from cause-level failures only at a top-level supervisor whose policy really is "report anything that is not an interrupt and continue":

```ts
const reportUnlessInterrupted = (label: string) =>
  Effect.catchCauseIf(
    (cause) => !Cause.hasInterrupts(cause),
    (cause) => Effect.logError(label, cause),
  )
```

For expected typed failures elsewhere, use `Effect.catchIf`, `Effect.catchFilter`, `Effect.catchTag`, or `Effect.retry`.

### Isolating items within a pass

In a batch worker, catch the expected typed failure of each item inside the loop so one bad item cannot stall the rest:

```ts
yield* Effect.forEach(
  items,
  (item) =>
    processItem(item).pipe(
      Effect.tapError((error) =>
        Effect.logError("Poller.item_failed", error).pipe(
          Effect.annotateLogs({ itemId: item.id }),
        ),
      ),
      Effect.ignore,
    ),
  { discard: true, concurrency: 5 },
)
```

This is honest only when the product intends to retry the item on a later pass or to skip it on purpose.

## Timeouts and delays

- `Effect.timeout` when the operation has a real deadline.
- `Effect.delay` when one operation should start later.
- `Effect.sleep` when waiting is itself the behavior being modeled.
- `Effect.repeat` with a `Schedule` for recurring work.
- In tests, advance time with `TestClock`; see the [Effect testing notes](effect-testing.md).

## Completion check

- Each retry and repetition has a named owner and a way to stop, workers meant to run forever included.
- Every side effect that gets retried comes with a proven safety guarantee.
- For each polling or batch worker, it is stated whether an expected failure continues, retries, skips, or stops.
- Exhausted failures stay typed and visible unless the owning boundary has a truthful fallback.
- Tests that depend on time control the clock.
