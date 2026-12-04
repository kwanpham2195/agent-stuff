# Caches and batching

Before writing a `Map` with expiry timestamps, a table of in-flight promises, or an LRU of your own, check whether `effect/Cache` already covers the need: keyed memoization, expiry, a size bound, a lifecycle, and eviction. If it fits, use it and do not hand-roll a `Map`-plus-TTL-plus-prune cache, an in-flight deduplication map, or LRU logic.

## Choosing

| Need                                                            | Tool                                      |
| --------------------------------------------------------------- | ----------------------------------------- |
| One value, computed once                                        | `Effect.cached`                           |
| One value that should go stale                                  | `Effect.cachedWithTTL`                    |
| Many keys loaded lazily                                         | `Cache`                                   |
| Entries that must be closed when evicted (connections, clients) | `ScopedCache`                             |
| Backend answers several keys per call                           | `Effect.request` with a resolver          |
| One backend call per key                                        | `Effect.forEach` with a concurrency limit |

Selection by how keys arrive:

- The same key asked for again and again over time: `Cache`.
- The same key asked for by many callers at once: `Cache`, since they share one pending load.
- Many different keys and a batch endpoint exists: `Effect.request` with a resolver.
- Many different keys and only a per-item endpoint: `Effect.forEach` with a concurrency limit, optionally reading through a `Cache` to deduplicate and remember results.

## Quick review

- Does the tool fit how keys arrive and what the backend can do?
- Does each cache state a size limit, an entry lifetime, and how entries are invalidated?
- Was each cache created once, by the layer or scope that owns it?
- Does same-key concurrency rely on the built-in shared load?
- Does every resolver turn several keys into one backend call?

## The keyed cache

- `Cache.make({ capacity, lookup, timeToLive })` caches one lookup per key, and every entry gets the same lifetime.
- Making a cache is itself an effect. Do it in the owner's layer or scope and hand out the handle, so each cache is built once.
- Concurrent `Cache.get` calls for an absent key share one pending load. That is the deduplication, so a separate in-flight table is redundant.
- The size limit is required and acts as the eviction bound, which makes it the memory budget. Choose it deliberately.
- Mark an entry stale with `Cache.invalidate(cache, key)`, reload it with `Cache.refresh(cache, key)`, and test for presence without causing a load with `Cache.has`.

```ts
const program = Effect.gen(function* () {
  const profiles = yield* Cache.make({
    capacity: 200,
    timeToLive: "10 minutes",
    lookup: (id: UserId) => loadProfile(id),
  });
  return yield* profiles.get(userId);
});
```

Signatures vary by release, including the variant that takes a lifetime function, so check the installed one.

## Lifetimes that depend on the outcome

`Cache.makeWith(lookup, { capacity, timeToLive(exit, key) })` picks each entry's lifetime from the `Exit` of its load. Give a transient failure or a degraded fallback a lifetime of zero (`0`, `"0 millis"`, or `Duration.zero`). The caller still receives the result, and the very next lookup gets to try again. A short lifetime for stable failures such as "not found" shields the backend from repeated misses.

```ts
const makeLookup = Effect.gen(function* () {
  const cache = yield* Cache.makeWith(
    (sku: string) => fetchStock(sku), // yields { count, trustworthy }
    {
      capacity: 500,
      timeToLive: (exit) =>
        Exit.isSuccess(exit) && exit.value.trustworthy ? "5 minutes" : Duration.zero,
    },
  )
  return (sku: string) => Cache.get(cache, sku).pipe(Effect.map((stock) => stock.count))
})
```

## Build costly clients once

Acquire a stable client one time, in the layer or scope that owns it, and reuse it only while that runtime context stays valid. A handle tied to a single request belongs to that invocation, not to a layer or cache covering the whole isolate, and a stable cache key does not lengthen its I/O lifetime. For Alchemy bindings or durable object clients, read [invocation-owned clients](effect-alchemy.md#clients-owned-by-an-invocation). When you change how something is constructed, also apply [the services notes](effect-services.md).

## Never share request-bound values

A handle that is only valid during one request must not sit in a process-wide cache, however stable its key looks. See [clients owned by an invocation](effect-alchemy.md#clients-owned-by-an-invocation).

## Batching

A request resolver collects requests made at about the same time and sends them as one backend call. That pays off when one call can answer several keys: a SQL `IN (...)` query, a DataLoader-style endpoint, a batch GET. Bound the batch size with `RequestResolver.batchN(resolver, n)`, and use `RequestResolver.makeGrouped` when requests resolve through different targets. A backend with no multi-key endpoint gains nothing from a resolver; bound the parallelism of single calls instead.

## Completion check

- The chosen tool matches the key pattern and the backend.
- Each keyed cache has a deliberate capacity, lifetime and invalidation policy, and a named owner of its lifetime.
- Stable dependencies are acquired once.
- Same-key concurrency uses the built-in shared load.
- Each resolver maps many keys onto one backend call.
