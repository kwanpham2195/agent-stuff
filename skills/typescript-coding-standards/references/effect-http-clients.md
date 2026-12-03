# Calling HTTP APIs

For outbound HTTP in application and provider code, prefer Effect's HTTP client. Depending on the release it ships in a platform package or an unstable entrypoint, so find where the installed version exposes it. In recent versions the pieces are:

- `effect/unstable/http/HttpClient`
- `effect/unstable/http/HttpClientRequest`
- `effect/unstable/http/HttpClientResponse`
- `effect/unstable/http/HttpClientError`

A boundary that cannot depend on unstable Effect modules, for example a runtime or a library with a strict dependency policy, may use plain `fetch`; see that section below.

## Quick review

`HttpClient` used, or a recorded concrete reason for `fetch`; status checked before a success body is decoded; typed failures; no transaction around a request; each retry has an owner and a safety argument.

## One place for the protocol

Give each remote call a named effect that covers the whole exchange:

- build the request,
- add credentials and headers,
- send it in a way that supports interruption,
- classify the status before decoding a success body,
- decode the response into application or domain types,
- turn transport, status, and decode failures into typed errors,
- apply that operation's retry and rate-limit policy.

Put this in an outbound adapter or a private concrete client. Application services call the boundary and own application policy; code above it sees domain inputs, outputs, and typed errors only. A database transaction covers database work only, never a network wait. To decide whether a separate adapter is worth having, see the [module and adapter guide](modules-services-and-adapters.md). For calls that may repeat or that touch a transaction, see the [workflow and idempotency guide](workflows-transactions-and-idempotency.md).

## Requests and responses

Helpers worth knowing on the Effect client:

- Accessors on the client service: `HttpClient.get`, `post`, `put`, `patch`, `del`, and `execute`.
- `HttpClient.mapRequest` and `mapRequestEffect` transform a configured client, which is how you set base URL, default headers, and auth once.
- On requests: `prependUrl` for a base URL, `bearerToken` for bearer auth, `acceptJson` for the accept header, `bodyJson` to encode a JSON body effectfully, and `schemaBodyJson` to encode it with a schema so outgoing data is validated.
- `filterStatusOk`, on either the client or the response, turns non-2xx responses into failures. Apply it before decoding.
- On responses: `schemaBodyJson` decodes the body only, `schemaJson` decodes status, headers, and body, and `schemaNoBody` decodes status and headers when there is no body.

## Retrying and pacing

Retry only when the operation's idempotency guarantee makes repeating it safe. Pick the owner of the retry by how the failure behaves:

- `HttpClient.retryTransient` covers transport errors, timeouts, and the statuses `408`, `429`, `500`, `502`, `503`, and `504`.
- Retry at the operation level with `Effect.retry` when the decision depends on a domain-specific typed error, a provider payload, or what the operation does.

`HttpClient.withRateLimiter` paces calls ahead of time, learning from rate-limit headers and `Retry-After`. It requires a `RateLimiter` service plus the initial window, limit, and key options. It adds `RateLimiterError` to the error channel and, by default, retries `429` responses.

For a custom schedule, or a typed provider error that carries a wait in milliseconds, see the [retry and scheduling notes](effect-scheduling-and-retry.md).

## Plain `fetch`

Use it for a platform transport, or at an edge that cannot depend on unstable Effect HTTP modules. Keep such a boundary to the same duties: build the request, send it, honor interruption, classify status, decode the body, and translate failures. Once a boundary can take the dependency and needs shared client transforms, the retry helpers, or rate limiting, move it to the Effect client.

```ts
const getQuote = Effect.fn("Quotes.get")(function* (symbol: string) {
  const res = yield* Effect.tryPromise({
    try: (signal) => fetch(`${baseUrl}/quotes/${symbol}`, { signal }),
    catch: (cause) => new QuoteUnreachable({ cause }),
  })

  if (!res.ok) {
    return yield* Effect.fail(new QuoteRejected({ status: res.status }))
  }

  const json = yield* Effect.tryPromise({
    try: () => res.json(),
    catch: (cause) => new QuoteMalformed({ cause }),
  })

  return yield* Schema.decodeUnknownEffect(Quote)(json).pipe(
    Effect.mapError((cause) => new QuoteMalformed({ cause })),
  )
})
```

For these boundaries:

- Hand the `AbortSignal` that `Effect.tryPromise` supplies to `fetch`.
- Check the status before decoding a successful payload.
- Decode the unknown body with a schema right at the boundary. For how to define the response shape and map it to domain types, see the [parsing guide](parsing-and-schemas.md).
- Keep whatever evidence you need to diagnose a failure, as safe structured fields. When requests, responses, or diagnostics may carry secrets or personal data, see the [sensitive-data guide](sensitive-data-and-observability.md).

## Completion check

- Every outgoing call uses the Effect client or records a concrete reason for `fetch`.
- Request building, authentication, interruption, status classification, schema decoding, error translation, and safe diagnostics each have a clear owner.
- Status is classified before a success body is decoded.
- Transactions contain only database work.
- Every retry or rate-limit policy has an owner and a proven idempotency guarantee.
