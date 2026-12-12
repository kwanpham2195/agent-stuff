# Alchemy and Effect

Alchemy lets you declare cloud infrastructure and runtime handlers in Effect. Its API is young and changes, so this file records only general design rules. Take exact names from the installed package and its docs.

Use it when you change a worker, a durable object, a workflow, a service backed by a platform binding, or any other constructor that runs in two phases.

Related: [services and layers notes](../../effect/SERVICES_LAYERS.md) (layers), [configuration and resources guide](configuration-and-resources.md) (lifetimes), [module and adapter guide](modules-services-and-adapters.md) (where wiring lives).

## Quick review

- The two-phase model matches the pinned Alchemy version.
- Planning succeeds without real storage.
- Back-to-back invocations never reuse a stale handle.
- Deploying, adopting existing resources, or moving data between namespaces has its own explicit approval; passing local tests does not grant it.

## Check the model against the pinned version first

Before choosing how to compose anything, read the pinned Alchemy docs and its source: the constructor that returns an effect, the init and runtime phases, layers, bindings, and the runtime class you target. The installed source is the authority on the API. Vendored docs help only when their revision matches the installed one. Treat these as three separate facts to confirm: the class or resource name, its physical identity, and the contract for its serialized state.

## The two phases

A definition built from an effect runs in two phases:

- The outer effect runs while Alchemy plans a deployment, and runs again on each cold start of the deployed runtime.
- The inner effect or the handlers it returns run only inside the deployed runtime.

So the same outer code is evaluated in both places. Plan-time evaluation should only declare and resolve references: no connections, no migrations, no background work, because storage there may be a placeholder. Run those side-effecting steps in the runtime part, before handlers begin serving.

## Wiring dependencies

Provide the infrastructure-backed application layers to the outer effect. Inside it, yield each service by its tag and close over the resolved value in the handlers you return.

```ts
const worker = Effect.gen(function* () {
  const queue = yield* JobQueue;
  return { handle: makeHandler(queue) };
}).pipe(Effect.provide(JobQueueLive));
```

Satisfy a capability by providing its existing layer. Do not call the layer's internal construction effect (a `makeJobQueue`-style export) from the composition root. The layer is where the implementation choice lives, and it keeps the dependency wiring, acquisition behavior, sharing, and ability to substitute a replacement. Calling the constructor skips all of that.

When an inner runtime layer needs a service that the outer effect already resolved, hand it over as a plain value:

```ts
const queue = yield* JobQueue;
const handlers = handlersWithoutQueue.pipe(
  Layer.provide(Layer.succeed(JobQueue, queue)),
);
```

Passing a resolved value like this is a different thing from providing the infrastructure-backed layer to the inner layer. If you provide that layer only inside the returned runtime effect, deploy-time binding registration can be pushed too late, or the code can demand services that exist only during init.

## Durable object state

During planning, Alchemy evaluates a durable object's outer effect against mock state. That effect may resolve bindings, service layers, and the reference to the state. It must not acquire or use anything that depends on real storage, because it would be talking to the mock.

You may describe state-backed layers up front, but acquire them only inside the effect returned for runtime. Run database migrations and open SQL clients or other storage-backed services to completion before any handler becomes available.

## Clients owned by an invocation

Resolve stable bindings during init, and leave runtime I/O to the invocation that owns it. A namespace's canonical key picks which remote instance to talk to. It does not make it safe for a stub or generated HTTP client created by a caller to outlive the Cloudflare I/O context it was created in.

A client or stub tied to one request cannot be kept in an application-wide layer or cache, even if you can derive a stable key for its target. Create it inside the request. Use the execution-memo facility of the pinned Alchemy version to acquire suspended, stub-backed clients within the current invocation. Add a keyed cache only if one request really talks to several targets, and give it a deliberate capacity and a lifetime owned by the request. Suspending a client merely delays when it is acquired; a layer or cache scoped to the isolate still has the wrong lifetime.

Once the application layer is ready, leave the choice of implementation with whoever owns it. Do not export client resolvers that callers then wire up themselves.

For verification, plan without access to native storage, and invoke repeatedly to confirm no stale client survives. A local runtime test never authorizes a production deploy, adopting existing resources, or moving a namespace.

## Completion check

- Every changed constructor follows the pinned two-phase model.
- Infrastructure-backed layers are provided to the outer effect, and stable services are yielded by tag and closed over.
- No composition root reaches around an existing layer to call its construction effect.
- Inner runtime layers receive captured services as value layers when they need them.
- Deploy-time bindings can still be discovered during planning.
- Anything that needs real storage runs only in the runtime phase.
- Invocation-bound clients stay inside the I/O context that created them.
- Identity, storage compatibility, runtime evidence, and production approval are each verified on their own.
