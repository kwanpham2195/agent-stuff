# Testing with Effect

Every Effect test follows the test levels, the rule to assert observable outcomes, and the completion check in the [general testing guide](testing.md). This file adds what is specific to Effect: the runtime, time, synchronization, and test layers.

## Quick review

Does the [general testing guide](testing.md#completion-check) pass? Does the runner suit the subject? Is all timing driven by the test clock? Is coordination explicit? Are fakes reached through the real tag? Is visible cancellation or cleanup asserted?

## Running effects

- `it.effect` from `@effect/vitest` is the default. It supplies controllable test services, including the clock.
- `it.live` runs with real services, and fits only when actual time or live runtime behavior is what the test is about.
- Move sleeps, schedules, retries, leases, and timeouts along with `TestClock.setTime` or `TestClock.adjust`. Never wait out real time.
- Fork a sleeping effect first, then advance the clock.
- When interruption or finalization is something callers can observe, assert on it.
- For retry and schedule tests, also read the [retry and scheduling notes](effect-scheduling-and-retry.md).

```ts
it.effect("reports a timeout after the delay", () =>
  Effect.gen(function* () {
    const fiber = yield* Effect.fork(pollOnce)
    yield* TestClock.adjust("30 seconds")
    const outcome = yield* Fiber.join(fiber)
    expect(outcome).toEqual({ status: "timed-out" })
  }).pipe(Effect.provide(StubClient.layer)),
)
```

A plain lookup test needs nothing more than the test layer:

```ts
it.effect("finds an account", () =>
  Effect.gen(function* () {
    const accounts = yield* Accounts.Service
    const found = yield* accounts.find(AccountId.make("a1"))
    expect(Option.isSome(found)).toBe(true)
  }).pipe(Effect.provide(Accounts.layerTest)),
)
```

## Fiber coordination

Use explicit signals where you would otherwise reach for a sleep.

- `Deferred` for something that happens once, such as readiness or completion.
- `Queue` to pass test-controlled work or observed events between fibers.
- `Latch` for a gate that can open and close repeatedly.
- `Ref` to accumulate what the test observes.

Hook into the lifecycle, status, or result interfaces the code already exposes. Controls meant only for tests go on a separate test-control service. Public interfaces carry only the observations that production callers need.

```ts
it.effect("emits the first job exactly once", () =>
  Effect.gen(function* () {
    const started = yield* Deferred.make<void>()

    const fiber = yield* Effect.gen(function* () {
      yield* Deferred.succeed(started, undefined)
      return yield* dispatcher.dispatchNext()
    }).pipe(Effect.forkScoped)

    yield* Deferred.await(started)
    const job = yield* Fiber.join(fiber)

    expect(job).toEqual(expectedJob)
  }),
)
```

## Reusable fake services

Before designing a shared test layer, read the [services and layers notes](effect-services.md#test-layers). If reusable state, injected failures, or inspection belong to a real service seam, add a second service, a `TestService`, for control and inspection, and let one layer provide both tags so they share state. Production code keeps asking only for the real `Service` tag.

```ts
export interface Interface {
  readonly send: (sms: Sms) => Effect.Effect<void, SmsError>
}

export class Service extends Context.Service<Service, Interface>()(
  "@app/SmsSender",
) {}

export interface TestInterface extends Interface {
  readonly outbox: () => Effect.Effect<ReadonlyArray<Sms>>
  readonly breakNext: (error: SmsError) => Effect.Effect<void>
}

export class TestService extends Context.Service<TestService, TestInterface>()(
  "@app/SmsSender/Test",
) {}

export const layerTest = Layer.effectContext(
  Effect.gen(function* () {
    const outbox = yield* Ref.make<ReadonlyArray<Sms>>([])
    const pending = yield* Ref.make<Option.Option<SmsError>>(Option.none())

    const service = TestService.of({
      send: Effect.fn("SmsSender.Test.send")(function* (sms) {
        const failure = yield* Ref.getAndSet(pending, Option.none())
        if (Option.isSome(failure)) return yield* Effect.fail(failure.value)
        yield* Ref.update(outbox, (all) => [...all, sms])
      }),
      outbox: Effect.fn("SmsSender.Test.outbox")(function* () {
        return yield* Ref.get(outbox)
      }),
      breakNext: Effect.fn("SmsSender.Test.breakNext")(function* (error) {
        yield* Ref.set(pending, Option.some(error))
      }),
    })

    return Context.empty().pipe(
      Context.add(Service, service),
      Context.add(TestService, service),
    )
  }),
)
```

Keep every member of a service function-valued, zero-argument operations included, so `Effect.fn` applies the same way everywhere. For a tiny one-off, `Layer.mock` gives a partial local implementation whose omitted members fail loudly if called.

## Configuration

Tests that supply runtime settings, or that decide whether to run config decoding at all, should follow the [configuration notes](effect-configuration.md#providers).

## Completion check

- The [general completion check](testing.md#completion-check) passes.
- The test runtime fits what is being tested.
- Every time-dependent test drives the test clock, and starts sleeping effects before advancing it.
- Concurrent readiness and ordering rely on explicit synchronization.
- Reusable fakes are reached through the production service tag, with test controls on the control tag.
- Observable interruption and finalization behavior is asserted.
- The pointers above to services, retry and schedule tests, and configuration were followed where they apply.
