# Reading configuration

How to declare settings with `Config`, supply them through providers, and build layers from them. Decisions about who may read the environment, how startup reacts to bad input, and how resources are managed are in the [configuration and resources guide](configuration-and-resources.md).

Install the environment-backed provider at the composition root, and have everything else read typed settings through `Config`.

## Quick review

- Each setting is read through a `Config`.
- Secrets are redacted.
- No default can mask a malformed value.
- Every fallback is meant to catch all parse failures.
- When two providers exist, it is stated which wins.
- Every `layerConfig`-style constructor has a caller that composes `Config` values.

## Pattern

Describe the whole settings group as one `Config`, decode it when the service layer is built, and let a bad value stop startup with a typed error.

```ts
const settings = Config.all({
  apiKey: Config.redacted("PAYMENTS_KEY"),
  endpoint: Config.url("PAYMENTS_URL"),
  timeoutMs: Config.integer("PAYMENTS_TIMEOUT_MS").pipe(Config.withDefault(5000)),
  region: Config.option(Config.string("PAYMENTS_REGION")),
});

export const PaymentsLive = Layer.effect(
  Payments,
  Effect.map(settings, makePayments),
);
```

A refined value is decoded in the config itself:

```ts
export const spoolDirConfig = Config.schema(AbsolutePath, "SPOOL_DIR")
```

## What a `Config` does

- A `Config<T>` can be yielded in a generator. It reads whichever `ConfigProvider` is current.
- With no change, that provider reads environment variables, as `ConfigProvider.fromEnv()` does.
- Credentials go through `Config.redacted`, so they cannot be logged by accident.
- Refined values are decoded inside the config, with `Config.schema` or `Config.mapOrFail`, rather than checked later by the consumer.
- Mark a genuinely optional setting with `Config.option`, so absence is part of the value's meaning.
- `Config.withDefault` fills in a missing key only. A present but malformed value must still fail.
- `Config.orElse` catches every parse failure, not only a missing key. Use it only when every such failure should select the fallback.
- `Config.unwrap` together with the `Config.Wrap<T>` type serves helpers that accept a record of configs, covered below.

## Providers

Values come from the process environment unless you replace the provider, and that replacement belongs at the program's entry point.

- `ConfigProvider.layer(provider)` replaces the active provider for a whole app or test suite.
- `ConfigProvider.layerAdd(provider)` adds a fallback source. Pass `{ asPrimary: true }` when the added provider has to win over the current one. Either way, document which source takes priority.
- `ConfigProvider.fromEnv(...)` builds a provider over environment variables.
- `ConfigProvider.constantCase` lets camelCase schema keys read `SCREAMING_SNAKE_CASE` variables, so you do not spell each name twice.
- `ConfigProvider.nested(...)` scopes a provider under a shared key prefix.

Tests that supply settings: [Effect testing notes](effect-testing.md#configuration).

## Config-aware constructors

Next to the constructor that takes plain, decoded options, `layer(options)`, you may offer `layerConfig(options: Config.Wrap<Options>)`. It earns its place only when callers need to compose runtime `Config` values. Keep `layer(options)` as the concrete constructor for callers who already hold decoded options, and expose only the forms that real callers use.

```ts
export const layerConfig = (config: Config.Wrap<ClientOptions>) =>
  Layer.effect(
    Client.Service,
    Config.unwrap(config).pipe(
      Effect.flatMap(makeClient),
      Effect.map((client) => Client.Service.of(client)),
    ),
  )
```

## Completion check

- Every runtime value is decoded through a typed `Config`.
- Credentials use `Config.redacted`.
- Defaults separate a missing value from a malformed one.
- Each `Config.orElse` is meant to cover all parse failures.
- Replacing a provider, adding a fallback, and which source wins are all explicit.
- Each `layerConfig` has a caller that composes `Config` values.
- Configuration tests follow the linked testing guide.
