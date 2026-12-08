# Goal: [short title]

## Objective

_Required. One sentence: the outcome, the evidence that proves it, and its scope bounds. Draft this
first._

## Why

_Include when the request does not already say why the work matters now._

## User and problem

_Include when the user is not obvious: who has the problem, in what situation, and what they need._

## Today

_Required. Current behavior and what depends on it: callers, stored data, settings, and uncommitted
or user-customized files._

## Scope

_Required. What this work covers._

## Non-goals

_Required. Related outcomes this work will not deliver, even though someone could expect them. Write
`none` when there are none._

## Constraints

_Required. Limits any solution must respect, and who or what set each one: the user, another owner or
the system. A preferred design is not a constraint. Write `none` when there are none._

## Success criteria

### Must achieve

- **A1:** Given … when … then …
  - Evidence: method, conditions, expected observation, limits of a pass
  - Decision owner: only when a person must accept the result

### Must keep working

_Existing behavior the change could break. Write `none` when nothing is at risk._

- **K1:** Given existing … when … then it still …
  - Evidence: method, conditions, expected observation, limits of a pass

### Must not fail this way

_Plausible failure paths from the pre-mortem. Write `none` when there are none._

- **F1:** Given … when … then … (from the pre-mortem; for a guard, cache, validator or limit, include
  a bypass or poison case)
  - Evidence: method, conditions, expected observation, limits of a pass

## Stop and ask when

_Required. Conditions that should make the agent stop and ask instead of continuing._

## External facts

_Include when a criterion depends on a fact another party owns: the fact, its source, and how it was
checked._

## Open assumptions and decisions

_Include while anything is unresolved: the question and who or what can settle it._

## Approval

_Include while anything is unconfirmed: agreed requirements versus proposed additions still pending
the user._
