# Services and layers

In Effect a service is a capability that appears in the type of every program using it, with the implementation supplied when the app is assembled. Think of it as a seam of authority: one cohesive capability whose requirements flow upward through the Effect context. Ownership and adapter placement are covered in the [module and adapter guide](modules-services-and-adapters.md).

The application module for a capability owns its interface, its tag, and its expected errors. Whoever owns a concrete implementation keeps that implementation's construction and its production layer, plus any reusable test layer, next to it.

## Service or plain value?

A real service owns at least one of these:

- control of storage, credentials, outside I/O, runtime resources, settings, the clock, random numbers, or a lifecycle;
- a cohesive sequence of effects or a policy that several entrypoints reuse;
- state or behavior that truly differs between production and test or runtime.

Before defining your own, check whether Effect already supplies it: `Clock`, `Crypto`, `Random`, `Config`, `HttpClient`, `FileSystem`, `Path`.

The following belong in plain values or pure modules instead:

- parsed domain input and the data of a single request;
- calculations that always give the same answer, plus parsers and constructors;
- options that pick a policy for a single call;
- objects from a framework that never leave their adapter;
- thin layers that merely rename or forward to another service.

A service is justified by real ownership or real variation in production. If injection is the only reason, keep the injected thing as a value or a local fixture; "I want to substitute it in a test" alone does not earn one. Record which you chose, the production evidence for it, and the alternative you rejected.

## Who owns what, and where requirements flow

The application module named by the [module and adapter guide](modules-services-and-adapters.md) owns the interface and tag. An adapter for a particular technology takes over the concrete `make` and layer only after translation work, protocol mechanics, reuse, or genuinely different implementations have justified a separate seam. The composition root picks the concrete top-level layers. A service module assembles only the dependency implementations it truthfully owns, and reusable policy stays in the application service that owns it.

- Yield the stable capabilities and implementation dependencies a single time as the layer is built, then close over them inside the methods.
- Yield context scoped to a request, a fiber, or an operation inside the method that uses it.
- Let requirements stay in the type until the module that actually chooses an implementation provides them.
- Authorization evidence, scoped handles, and other values specific to one operation remain explicit parameters when they belong to the request or domain contract.
- Once the owning adapter has yielded the runtime capability it needs, passing an external library's constructor options is fine.
- Things like component props, request values, domain inputs, and framework constructors stay ordinary values and never become Effect dependencies.

## A typical module

Follow the project's own equivalent of this shape.

```ts
export interface Interface {
  readonly deliver: (
    user: UserId,
    text: string,
  ) => Effect.Effect<void, DeliveryFailed>
}

export class Service extends Context.Service<Service, Interface>()("@app/Notifier") {}

export const make: Effect.Effect<
  Service["Service"],
  never,
  Transport.Service
> = Effect.gen(function* () {
  const transport = yield* Transport.Service

  const deliver = Effect.fn("Notifier.deliver")(function* (user: UserId, text: string) {
    yield* transport.send({ user, body: text })
  })

  return Service.of({ deliver })
})

export const layerWithoutDependencies = Layer.effect(Service, make)

export const layer = layerWithoutDependencies.pipe(
  Layer.provide([Transport.layer]),
)
```

`Interface`, `Service`, `make`, `layerWithoutDependencies`, and `layer` are the usual role names inside a capability module; the module's namespace and the tag identify the capability. `layerWithoutDependencies` keeps its requirements open so it can be composed. `layer` is the ready production assembly, with the concrete dependency layers this module has chosen already provided. Some projects use `Effect.Service` to bundle tag and default layer; follow what exists.

Keep the interface cohesive and shaped by the domain. Inject dependencies as the service objects you yielded, not as loose callbacks. A function is the right capability only when higher-order behavior is itself the point.

### Choosing layer constructors

| Acquisition                                                                                      | Constructor           |
| ------------------------------------------------------------------------------------------------ | --------------------- |
| Value already in hand                                                                            | `Layer.succeed`       |
| Cheap synchronous build                                                                          | `Layer.sync`          |
| Effectful build                                                                                  | `Layer.effect`        |
| One acquisition supplies several tags, such as a production service and its test-control service | `Layer.effectContext` |
| Configuration or runtime discovery builds the layer                                              | `Layer.unwrap`        |

Reach for `Layer.fresh`, or `Effect.provide(layer, { local: true })`, in the rare case where a particular operation or test must get a separate instance. Keep `Context.Reference` for ambient runtime values that have a safe and truthful default. Constructor names move between releases, so check the installed one.

## Module surface

Give each ES module one canonical namespace while keeping the role names local to the file.

```ts
export interface Interface {
  readonly findById: (id: UserId) => Effect.Effect<User, NotFound | PersistenceError>
}

export class Service extends Context.Service<Service, Interface>()(
  "@app/Accounts",
) {}

export * as Accounts from "./accounts.js"
```

Callers import the file that owns the capability and yield `Accounts.Service`. An index file for a folder or package can pass the same name along with `export { Accounts } from "./accounts.js"`. The self-export trick depends on runtime and tooling support; without it, fall back to plain named exports or a dedicated public entrypoint. Schemas, row codecs, helpers, and implementation details stay private.

## Runtime wiring

- `Layer.provide` hides an implementation dependency that this module truthfully owns and chooses.
- `Layer.provideMerge` also passes the dependency on, for when consumers further out still need it.
- `Layer.mergeAll` joins independent layers you expose.
- Layers are shared by identity, so keep runtime layer values flat, named as constants, and in topological order.
- Provide dependencies at the boundary that owns them, so application authority and lifecycle requirements stay visible.

When a layer owns a stream, listener, worker, subscription, or other long-running fiber, fork that work into the layer's scope so acquisition can finish. See the [stream notes](effect-streams.md) for the pattern.

## Naming operations

Wrap public and significant methods in `Effect.fn("Module.operation")` for spans and readable stack traces. Use `Effect.fnUntraced` for small internal helpers that do not need frame or span metadata. Let the generator body deal with the operation alone. Concerns that need both the arguments and the finished effect go into a trailing function or two: error classification, log annotations, spans, bounded retry, a timeout, cleanup, or result mapping. Each transform is called with `(effect, ...originalArgs)`:

```ts
const readReceipt = Effect.fn("Receipts.read")(
  function* (ref: ReceiptRef) {
    return yield* store.read(ref)
  },
  (effect, ref) =>
    effect.pipe(
      receiptError("Receipts.read", { receiptId: ref.id }),
    ),
)
```

A shared, curried mapper for errors labeled with an operation earns its place when callers share the whole meaning of the error and the mapper keeps the exact error and requirement types. Read [boundary translation](errors.md#boundary-translation) before adopting one, and spell out tagged cases when failures call for different policies.

```ts
const storageError = operationError(StorageError.make)

const row = yield* query.pipe(
  storageError("Accounts.findById"),
)
```

Name a helper for the error it produces. Structured error fields combined with `Effect.fn` boundaries and spans give observability tooling what it needs. A pipeable transform that is already direct stays direct; wrap it as `(effect) => effect.pipe(...)` only to combine policies or to reach the original arguments.

## Test layers

Tests cross the same service interface production callers use. The conventional name for an in-memory implementation that faithfully follows the observable contract is `layerMemory`. When persistence, transactions, serialization, or protocol behavior matters, prefer a real local substitute. Leave a narrow one-off fake inside its test if sharing it would put code in production that only that test uses. Name reusable fakes by what they do: `InMemoryCache`, `RecordingEmailSender`, `TestClock`.

If you are changing tests or shared test implementations, the [Effect testing notes](effect-testing.md) explain static implementations, test-control services, shared backing objects, and focused local mocks.

## Quick review

- The service-or-value choice points to production ownership or variation and names the alternative you turned down.
- Each interface, tag, construction effect, expected error, method, production layer, and shared test implementation has a single owner.
- Stable capabilities and dependencies are captured at layer build time, values specific to one operation stay as inputs, scoped context is yielded at the point of use, and requirements stay visible until the module that picks an implementation supplies them.
- Every layer constructor matches how its value is acquired, every dependency a module provides is one it truthfully owns, and long-running work has a scope.
- Public and non-trivial operations carry named boundaries, which also host any concerns that wrap the whole operation.
- The module surface exposes only what callers should use, follows local naming, and extracted helpers preserve complete error and requirement channels.
- Tests exercise the production interface at the fidelity the observable contract needs.
