---
name: coding-standards
description:
  "Use when designing or changing code in any language. Apply shared engineering standards and the
  additions for each language touched."
---

# Coding standards

Build correct by construction: preserve evidence, parse meaningful values, expose expected failures
through precise native contracts, keep effects behind cohesive owners, and test observable behavior.

Read and apply the [shared workflow and reference chooser](references/workflow.md), including every
reference triggered by the changed behavior. Shared references own engineering policy; language
skills add native contracts, syntax, libraries, and tooling.

## Principles

Each line names a principle and summarizes its shared reference, which holds the full rule.

- **Trace, Then Prove It Works** ([workflow](references/workflow.md)): trace each operation to its
  owner, verify the real artifact rather than a proxy, and migrate callers then delete the old path
  instead of keeping compatibility layers.
- **Model the Domain** ([domain values and state](references/domain-types-and-state.md)): make
  illegal states unrepresentable. Give IDs, units and constrained values their own types, validate
  once at creation, and use legal state transitions instead of scattered booleans.
- **Boundary Discipline** ([parsing and evidence](references/parsing-and-evidence.md)): parse raw
  data into domain types at the boundary and trust internal types. Parse again wherever data
  re-enters, even data this process wrote.
- **Make Failures Matchable** ([errors](references/errors.md)): expose known failures as precise
  categories callers branch on, not messages. Keep defects separate, and translate at the owner
  that knows the policy.
- **Minimize Reader Load** ([modules and dependencies](references/modules-and-dependencies.md)):
  give each concept one owner and keep business logic in pure functions behind a thin shell.
  Collapse wrappers that only forward; keep an abstraction only when deleting it spreads complexity.
- **Keep Imports Inert** ([configuration and resources](references/configuration-and-resources.md)):
  read config once at startup, give every resource one owner, and pass time, randomness and IDs in
  as explicit inputs.
- **Guard Stored Invariants** ([persistence](references/persistence.md)): keep storage details
  private, choose the decoder from version evidence, and enforce invariants with constraints and
  atomic writes, not a read followed by a write.
- **Make Operations Idempotent**
  ([workflows and idempotency](references/workflows-transactions-and-idempotency.md)): converge to
  the same end state however many times a step runs. Give every retry path a strategy, propagate
  cancellation, and treat a lost response as an unknown outcome.
- **Protect Secrets End to End**
  ([sensitive data and observability](references/sensitive-data-and-observability.md)): wrap
  secrets from input to final I/O, log only approved fields, and keep correlation context
  connected.
- **Test Behavior, Not Implementation** ([testing](references/testing.md)): assert what callers can
  observe, so a test fails when the behavior breaks and survives internal changes. Replace
  dependencies through real seams, never by patching modules.
- **Document What the Signature Cannot Show** ([documentation](references/documentation.md)): put
  constraints, failures and effects at the declaration, in durable vocabulary for its audience.
- **Keep Code Searchable** ([discoverable code](references/discoverable-code.md)): reuse the
  repository's vocabulary, keep event names and error phrases as full literals, and give each
  implementation one home.

## Language additions

Then load additions for every language touched:

- TypeScript or Effect: [TypeScript standards](../typescript-coding-standards/SKILL.md) (which
  routes Effect v4 code to [Effect](../effect/SKILL.md)). Read its files directly; this does not
  alter its explicit-only invocation policy.
- Go: [Go standards](../go-coding-standards/SKILL.md).
- Mixed changes: load each applicable language's additions and keep prescriptions scoped to that
  language.
- Other languages: apply shared rules through native precise contracts/error channels and compatible
  local conventions. Report the precedent followed; do not import TypeScript/Effect/Go syntax or
  libraries.

Standalone language skills read the shared workflow directly. Reuse references already loaded.
Report incompatible required contracts and blocked local changes under the shared workflow rather
than weakening policy or initiating an unrelated migration.
