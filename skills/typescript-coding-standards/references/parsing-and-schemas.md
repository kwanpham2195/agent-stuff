# TypeScript parsing and schemas

The [shared guidance on parsing and provenance](../../coding-standards/references/parsing-and-evidence.md) applies in full. Until it is parsed, treat data as `unknown` or as the boundary's DTO type. `satisfies` and field types give compile-time evidence only; they do not prove rules spanning fields.

## Picking a library

Choose the first option that applies: whatever schema library the project already has, then Effect Schema within Effect projects, then Standard Schema compatibility for helpers meant to be generic, then Zod 4. A small domain type may instead get a handwritten parser if that reads more clearly. Typed parse failures follow the [error guide](errors.md).

```ts
const SignupBody = z.strictObject({ email: EmailSchema, plan: PlanSchema });
```

Generic `isRecord`, `isObject`, or `isArray` guards are not substitutes for concrete parsers, so do not export them. Local `Array.isArray` or object checks inside a parser are fine. A cast that applies a brand must meet the [safety guide](typescript-safety.md).

## Provenance

A typed decoder is for input that is already assignable to its encoded type. Never widen or cast a value just to make it qualify. For decoder selection in Effect, see [decoder selection and public parsers](effect-schema-and-data.md#pick-the-decoder-by-the-input-you-hold).

```ts
const raw: unknown = JSON.parse(text);
const input = SignupBody.parse(raw);
// Never: JSON.parse(text) as SignupBody
// Never: schema.parse(body); service.create(body); // throws away refined output
```

Every representation type a schema owns should be derived from that schema. When Effect Schema itself yields the final branded domain type, derive from it directly and skip any intermediate representation.

## Parsers and names

- Parsers are `parseX(input): Result<X, ParseXError>`.
- Smart constructors are `makeX` or `createX`.
- Real type predicates are `isX(value): value is X`.
- `assertX` is for tests or frameworks that need a throw.
- Do not rename parsers to `validateX` or `normalizeX`.

Keep reusable codecs private next to the boundary or schema, and export deliberate wrappers, usually taking one argument. Library parse options stay private unless the low-level contract includes them. The Effect schema notes show the private-codec-plus-wrapper pattern.
