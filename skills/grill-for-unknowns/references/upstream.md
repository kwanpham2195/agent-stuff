# Upstream

This skill is an adapted copy of `grill-for-unknowns` by Nico Bailon, released under the MIT
license. The license and copyright lines are in [LICENSE](../LICENSE).

- Source: [nicobailon/grill-for-unknowns](https://github.com/nicobailon/grill-for-unknowns)
- Copied from commit `d8d5f4b422b8be1301dd4a515d96589eaddc5f3c`

The upstream skill combines these sources:

- Matt Pocock's `grill-with-docs`, which composes `grilling` and `domain-modeling` into one session.
- Matt Pocock's `grilling` and `domain-modeling` skills, which supply the one question at a time
  interview with a recommended answer and the shared vocabulary step.
- Thariq's "Finding Your Unknowns" article, which supplies the map and territory framing, the four
  unknowns types and the blindspot pass.

## Changes in this copy

- Decisions go to the workspace `decisions.md`, not to ADR files. Domain terms go to a repository
  glossary only when one exists, and no `CONTEXT.md` is created.
- Session ledger, implementation notes and launch packet templates are dropped. The work record and
  the delegated brief hold that content.
- The confirmation step and the stage order defer to `define-outcome` and `rpi`. Confirmation covers
  only open assumptions and proposed criteria.
- Prototypes, the post-work explanation and the question tool rule link to local skills and rules.
- The multi-subagent role split (docs scout, codebase scout, prototype scout, implementer, reviewer)
  is dropped. `delegated-execution` owns role choice.
- The `version`, `author` and `related_skills` fields and the Hermes metadata are removed, and the
  description is rewritten.
- A new rule holds questions when the user says not to ask yet.
- A new rule has a subagent return its questions and unknowns to its parent, which alone asks
  the user.
- The deviation policy has one home, in `delegated-execution`.
- When hands-on work is delegated by default, delegation alone triggers the skill only before a long run.
- Wording is edited to the local writing rules. The upstream "ask experts" and "search prior art"
  taxonomy text is kept.
