---
name: define-goal
description:
  "Define a goal before choosing a solution: a one-screen review with a passing preview, numbered
  Done when, Still works, and Must not happen checks, constraints, and out-of-scope bounds. Use when
  the user wants to plan work or define a goal, or before changing files without a stated done
  check, except for exploration and trivial edits."
---

# Define a goal

Match rigor to scope using three tiers:

- **Tiny** (1 to 2 files in one module, reversible, clear intent, no open decisions): do not pause
  for approval before work. Still run one check from each group (`Done when`, `Still works`,
  `Must not happen`) and report them at handback.
- **Standard** (everything else that is not tiny or bigger): present the one-screen goal review
  inline before work; confirm proposed criteria or an open choice when anything is unconfirmed.
- **Bigger** (touches more than 3 files, touches 2 or more packages or apps, changes an API, schema,
  persisted format, or external integration, or goes through [rpi](../rpi/SKILL.md)): add the
  bigger-goal fields below and save the contract in the owning work item's `review/` folder (never
  in a project repository).

The goal states what must be true and the limits any solution must respect. It does not choose the
solution or authorize implementation or publishing. Pause before work only when asked to plan, when
adding or changing requirements, when proposed criteria or a blocking decision need confirmation, or
on a bigger goal that changes an API, schema, persisted format or external integration or goes
through [rpi](../rpi/SKILL.md). When a goal is bigger only by its file or package count, show the
review, save the contract and continue.

## Every goal (one screen)

Every goal review fits on one screen and spends words only on what an agent cannot learn from the
repository:

- **Goal (`Direct` or `RPI`):** one line stating what will be true, tagged `RPI` when
  [AGENTS.md](../../AGENTS.md) selects [rpi](../rpi/SKILL.md) and `Direct` otherwise. Reject vague
  activity goals (such as "improve X" or "make progress") until sharpened into a verifiable outcome.
- **Passing looks like (`Measured` or `Sketch`):** concrete preview using real data whenever it
  exists, labeled `Measured` (observed from the real system or data; never invent baselines) or
  `Sketch`. Pick the form that fits the kind of goal:
  - **Fix:** the check run today showing the problem (fails before the fix, passes after).
  - **New feature:** a sample of passing output or a mockup.
  - **Improvement:** today's number next to the target.
  - **Research or decision:** the shape of the answer.
  - **Docs or cleanup:** a before and after excerpt.
- **At most one image (optional):** include an image only when it reads faster than text, rendered
  as a PNG through [mermaid-png](../mermaid-png/SKILL.md) or [show-me](../show-me/SKILL.md) (never
  raw Mermaid text) and labeled `Measured` (real data) or `Sketch` according to the image's own
  data (scope maps and mockups are `Sketch`):
  - **UI goals:** a mockup or annotated screenshot, with required details marked apart from
    illustrative ones.
  - **Bigger goals:** the scope map, when no other image case applies and it reads faster than text.
  - **Improvements:** a small chart of today's number against the target.
  - **Flow or state changes:** a before and after diagram.
  - **Fixes, docs, and tiny goals:** no image (even on a bigger fix or docs goal, keep `Scope map`
    as text).
- **Three numbered check groups:** plain headings `Done when`, `Still works`, and `Must not happen`:
  - Number each group `1`, `2`, `3` and refer to items by heading and number (such as `Done when 1`,
    `Still works 2`, `Must not happen 1`). Numbers stay fixed once the user approves them.
  - Write plain assertions without letter codes or Given/When/Then phrasing. Put each item's check
    inline (a test, command, or human check), using a quantitative threshold when the domain
    supports it or a clear binary check otherwise. State the fixture, environment, or decision owner
    inline only when it affects the verdict.
  - **Done when:** observable outcomes that prove the goal succeeded.
  - **Still works:** existing behavior, callers, stored data, settings, or user-customized files the
    change could break.
  - **Must not happen:** plausible failure paths from a short pre-mortem (assuming the change
    shipped and failed, asking why; for a guard, cache, validator, or limit, include a bypass or
    poison case). Skip cases with no plausible path.
- **Constraints** and **Out of scope:** include only when not empty. `Constraints` holds hard limits
  any solution must respect and who set them; a preferred design is not a constraint. `Out of scope`
  holds related outcomes this work will not deliver.
- **Decision:** include only when unresolved; cap at one blocking decision with `My pick`. Settle
  multiple blocking calls one per turn with [decisions](../decisions/SKILL.md) first. State
  reversible choices as defaults instead of asking.

## Bigger goals add

- **Scope map:** what changes and what stays untouched. Render it as a compact PNG diagram (via
  [mermaid-png](../mermaid-png/SKILL.md) or [show-me](../show-me/SKILL.md), labeled `Sketch`) only
  when no other image case applies and it reads faster than text; otherwise write a two-line text
  list (one line for what changes, one for what stays untouched).
- **Appetite and stop when:** concrete bounds (files, schemas, dependencies, or timebox),
  stop-and-ask triggers, and the review tier (for example, full P0/P1 review or a P0-only pass).
  Never include a cost estimate.
- **Not tested:** one line naming what passing checks do not prove (untested surfaces, profiles, or
  data).
- **Saved file:** write the contract from [the contract template](references/contract-template.md)
  in the owning work item's `review/` folder (see [context routing](../references/context-routing.md))
  and link it from plans, PRDs, and issues so downstream docs reference approved numbers
  (`Done when 1`) instead of duplicating or renumbering them.

## Check and confirm

Investigate factual questions yourself first, and ask only questions requiring user intent or
judgment. Distinguish user requirements, observed facts, and your proposals. Never invent baselines,
users, targets, constraints, or approval, and leave an unknown decision owner unresolved rather than
assigning one. When a check depends on an external fact another party owns (such as a vendor limit
or tenant field types), probe or ask before fixing a number, and note its source and how you checked
it. For complex or unfamiliar work, use [grill-for-unknowns](../grill-for-unknowns/SKILL.md) to
uncover hidden assumptions before presenting the goal.

Mark new proposed criteria as pending until confirmed, and present unresolved assumptions, proposed
criteria, and any single blocking decision for confirmation. Existing explicit requirements need no
redundant approval. Do not proceed past a consequential unresolved decision (research and prototypes
may continue within authorized scope). Once approved, keep item numbers fixed and never weaken a
criterion to match the implementation. If growing scope or feedback changes the goal, record the
change and approval before continuing.

Keep required checks distinct from checks actually run; criteria stay pending until verified, and
passing automated checks do not substitute for required human acceptance. Report any incomplete or
untested criteria instead of declaring the goal done.

Example small goal review (illustrative values):

```text
Goal [Direct]: The nightly invoice export starting at 01:00 finishes before 06:00 for accounts up to 200k invoices.
Passing looks like (Measured): Today's 200k-invoice run started at 01:00 and finished at 06:42; target is ready before 06:00.

Done when:
1. Export finishes before 06:00 from a 01:00 start on the 200k-invoice fixture (check: export benchmark script exits 0 under 5h; owner: finance lead).

Still works:
1. CSV column names and column order match the current schema (check: schema snapshot test passes).

Must not happen:
1. Truncated or missing trailing rows pass as complete (check: row-count assertion on 200k fixture passes).

Constraints: Keep existing CSV columns and order; no new infrastructure (platform team).
Out of scope: New export format; exporting credit notes.
```

Weak: `"Make the export faster."`
