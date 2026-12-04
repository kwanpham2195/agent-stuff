# Effect

Read this before touching Effect code, then open whichever of the files indexed below apply to your change. These notes assume Effect v4.

## Defaults

1. Sequence work with `Effect.gen`, and label service operations with `Effect.fn`, matching the surrounding code.
2. Deal with expected failures from the typed error channel at the closest place that can respond meaningfully. Defects and interruption pass through untouched.
3. Prefer native Effect workflows. Wrap Promise-based and platform calls once, in the module that owns that dependency, so business logic stays in Effect.

If you depart from one of these, say why and show the evidence.

## Trust the installed version

Effect renames and relocates APIs between releases, and some modules are flagged unstable. Snippets in these notes illustrate a pattern, not guaranteed spellings. Before choosing any API, check which `effect` version the project pins and read that package's source. Vendored or pinned examples beat anything you remember. Look at current upstream source only when the pinned package does not answer the question.

## Index

Open every file whose topic matches the behavior you are changing.

| File                                                             | Open it when you are...                                                                                           |
| ---------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------- |
| [effect-schema-and-data.md](effect-schema-and-data.md)           | defining models, schemas, brands, unions, optional keys, or decoders                                              |
| [effect-services.md](effect-services.md)                         | defining services or layers, shaping a module surface, using `Effect.fn`, wiring an app, or writing test services |
| [effect-alchemy.md](effect-alchemy.md)                           | composing Alchemy workers, durable objects, workflows, or bindings, or any constructor that runs in two phases    |
| [effect-configuration.md](effect-configuration.md)               | reading settings, environment variables, a `ConfigProvider`, or `layerConfig`                                     |
| [effect-scheduling-and-retry.md](effect-scheduling-and-retry.md) | retrying, repeating, polling, backing off, adding jitter, rate limiting, timing out, or writing worker loops      |
| [effect-caching.md](effect-caching.md)                           | memoizing, expiring, deduplicating concurrent lookups, or batching requests                                       |
| [effect-streams.md](effect-streams.md)                           | handling event feeds, async iterables, queues, pub/sub, pagination, backpressure, or stream consumers             |
| [effect-http-clients.md](effect-http-clients.md)                 | calling a remote HTTP API, handling status codes, or limiting HTTP rates                                          |
| [effect-testing.md](effect-testing.md)                           | testing anything involving time, sleeps, fibers, synchronization, fakes, or test layers                           |

## Completion check

Every matching file has been read. Each Effect API you chose has been verified in the pinned package source. Each default above has been checked against every Effect code path you changed. Any exception is reported with concrete evidence.
