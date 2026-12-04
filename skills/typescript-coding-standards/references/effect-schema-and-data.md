# Models and decoding with Schema

Use `Schema` to describe data, derive types from it, and decode untrusted input. This applies to data models, DTOs, row schemas, wire contracts, brands, variants, optional fields, and decoders. Function names here are the common ones, written for the v4 API. Verify constructor and decoder names in the pinned release before adapting an example, because they are renamed from time to time.

## Define once, derive the type

Default to a `Schema.Struct` plus an interface of the same name that extends its decoded type.

```ts
export const Invoice = Schema.Struct({
  id: InvoiceId,
  customer: Schema.NonEmptyString,
  note: Schema.optionalKey(Schema.String),
})

export interface Invoice extends Schema.Schema.Type<typeof Invoice> {}
```

- Add an `identifier` annotation (`.annotate({ identifier: "Invoice" })`) only if a tool reads it: an HTTP API, RPC, OpenAPI or JSON Schema output, docs, diagnostics, or code generation.
- Establish new constraints through the owning schema's constructor. Choose `makeEffect` when the failure belongs in the Effect error channel, and plain `make` only where throwing is acceptable.
- Whether a value needs checking at all depends on where it came from; see [provenance in the parsing guide](parsing-and-schemas.md#provenance) first, then pick an API from the sections below. A value that is already an established domain value needs neither another decoder nor a ceremonial constructor.

## Pick the decoder by the input you hold

Choose the decoder whose encoded input and failure channel match the boundary.

| You hold                                            | Use                                                              |
| --------------------------------------------------- | ---------------------------------------------------------------- |
| Data from outside (HTTP body, parsed JSON, storage) | `Schema.decodeUnknownEffect(codec)`                              |
| A value already typed as the schema's encoded side  | `Schema.decodeEffect(codec)`, which still validates the contents |
| JSON text                                           | `Schema.fromJsonString(codec)`                                   |

- A `string` that is only known to be a string does not satisfy an encoded literal union. Use the typed-input decoder only when the representation you already hold really matches, and do not cast to reach it.
- `Schema.toCodecJson(schema)` is for when JSON is genuinely the encoded form. Do not use it to invent a round trip for a value that was already parsed.
- Synchronous decoders suit scripts, tests, and startup code, where throwing is fine. Option-returning decoders drop the reason for a mismatch on purpose. Result-returning decoders keep an explicit pure success or failure. Pick between the typed and unknown flavor by the same provenance rule.

### Keep unknown-input decoders private

Hold an unknown-input decoder inside the adapter that receives the data. Do not export the generated function as a general parsing template.

```ts
const decodePlaceOrder = Schema.decodeUnknownEffect(PlaceOrderInput)

// inside the HTTP adapter that owns the request body
const input = yield* decodePlaceOrder(requestBody)
return yield* orders.place(input)
```

When the input is already in its encoded form, expose a narrow, documented parser instead of the raw decoder:

```ts
import { Effect, Schema } from "effect"

const CountryCode = Schema.String.check(
  Schema.isPattern(/^[A-Z]{2}$/),
).pipe(Schema.brand("CountryCode"))

type CountryCode = typeof CountryCode.Type
const decodeCountryCode = Schema.decodeEffect(CountryCode)

/** Validates a two-letter country code without exposing library parse options. */
export const parseCountryCode = (
  input: string,
): Effect.Effect<CountryCode, Schema.SchemaError> => decodeCountryCode(input)
```

Exporting the result of either decoder factory directly also exposes the library's parse-options parameter. Keep that surface only when a low-level codec contract is a deliberate part of your public API, and leave an already published export alone if narrowing it would break callers.

A row translated from storage can have valid individual fields and still break a cross-field rule the application owns, such as a start that falls after an end. Keep that refinement and run it after translation with a compatible typed decoder or constructor. `satisfies` cannot stand in for the runtime check, and a computed value can introduce an invariant that its input types never established.

## Reusing parts

Build related contracts from shared fields when their meaning really is related.

```ts
export const CreateInvoiceInput = Schema.Struct({
  customer: Invoice.fields.customer,
  note: Invoice.fields.note,
})

export const StoredInvoice = Invoice.pipe(
  Schema.fieldsAssign({
    issuedAt: Schema.DateTimeUtcFromString,
  }),
)
```

- `.fields`, `Schema.fieldsAssign`, and `.mapFields` assemble small contracts that have a genuine semantic link.
- `Schema.encodeKeys` handles the case where the decoded TypeScript names differ from the wire or storage keys and naming is the only difference.
- When the translation involves behavior, joins, validation, or domain logic, write a plain mapping function.
- Use `Schema.extendTo` sparingly, for fields that exist only on the decoded side and are derived.

## Missing, undefined, null

Decide the domain meaning first, using the [domain types guide](domain-types-and-state.md). Then state the encoded contract precisely.

- A key that may be absent in JSON or storage: `Schema.optionalKey`.
- An explicit `undefined`: `Schema.optional`, and only if the contract includes it.
- `Schema.NullOr`, `Schema.UndefinedOr`, or `Schema.NullishOr`: only when null-like values are part of the encoded form.
- Defaults: keep the field required in the normalized type and fill it in while constructing or decoding.

## Brands

Apply the [domain types guide](domain-types-and-state.md) to decide which values deserve a brand or refinement.

- Model scalar IDs and value objects as constrained, branded schemas.
- In most code, put the ordinary schema constraints first and `Schema.brand` after them.
- If the project already defines brands with `Brand` constructors, or you want the check packaged with the brand's constructor, use `Schema.fromBrand`.

## Unions

An internal state machine that is never serialized:

```ts
type Job = Data.TaggedEnum<{
  Queued: { readonly at: number }
  Done: { readonly output: string }
}>

export const Job = Data.taggedEnum<Job>()

const job = Job.Queued({ at: 0 })
const text = Job.$match(job, {
  Queued: ({ at }) => `queued at ${at}`,
  Done: ({ output }) => `done: ${output}`,
})
```

A union that is decoded, encoded, or stored:

```ts
export const InvoiceEvent = Schema.TaggedUnion({
  Created: { id: InvoiceId },
  Voided: { id: InvoiceId, reason: Schema.String },
})

export type InvoiceEvent = typeof InvoiceEvent.Type

const event = InvoiceEvent.cases.Voided.make({ id, reason: "duplicate" })
const text = InvoiceEvent.match(event, {
  Created: ({ id }) => `created ${id}`,
  Voided: ({ id }) => `voided ${id}`,
})
```

- `Data.TaggedEnum` suits in-process control-flow types. It gives you constructors, the `$is` guard, and an exhaustive `$match`.
- `Schema.TaggedStruct` is the ordinary choice for a variant with a `_tag` that Effect owns.
- `Schema.TaggedUnion` is for a union that needs decoding, encoding, persistence, wire validation, JSON Schema derivation, or composition with other schemas.
- If an external contract names its discriminator something else, such as `type` or `kind`, declare each member with `Schema.tag`, and combine them with `Schema.toTaggedUnion("type")` when you want the union helpers.
- When the encoded form leaves the discriminant out, use `Schema.tagDefaultOmit` on purpose.
- Build new data models from structural schemas: `Schema.Struct`, `Schema.TaggedStruct`, or `Schema.TaggedUnion`.

## Errors

The [error guide](errors.md) covers what an error means, its context, translation, and recovery. Schema-based tagged error classes are the accepted class form for typed Effect failures. The example uses `Schema.TaggedError`; some older v4 prereleases expose `Schema.TaggedErrorClass` instead, so use whichever the pinned package exports.

```ts
export class LedgerWriteError extends Schema.TaggedError<LedgerWriteError>()(
  "Ledger.WriteError",
  {
    operation: Schema.String,
    message: Schema.String,
    cause: Schema.Defect(),
  },
) {}
```

- Use a schema union of these classes for errors on a public API or transport.
- `Schema.Defect()` transports a defect-like cause but does not redact it. Keep raw causes internal, and apply the [sensitive-data guide](sensitive-data-and-observability.md) before logging, reporting, or serializing one.

## Quick review

- Does each model derive from one schema, in the chosen record or variant form?
- Does every reused field keep its meaning?
- Are optional and null states deliberate, and does each default produce a required normalized value?
- Does each decoder fit the encoded input and the failure policy it will actually see?
- Do public parsers expose only the inputs and options meant to be public?
- Are cross-field and computed rules enforced at runtime?
- Does every serialized error surface follow the [error guide](errors.md)?
