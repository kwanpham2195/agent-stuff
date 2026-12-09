---
name: how
description: "Use when explicitly invoked to explain how code works: architecture, runtime flow, or where something should live."
disable-model-invocation: true
---

# how

Upstream: `cursor/plugins` · `pstack/skills/how/SKILL.md`

Load and follow it as [wrapped skills](../references/wrapped-skills.md) says, with these overrides.

## Overrides

- Run the explorer as one read-only subagent under
  [delegated-execution](../delegated-execution/SKILL.md), or inline when delegation is not
  permitted. Upstream's Cursor `Task` call is not a tool here.
