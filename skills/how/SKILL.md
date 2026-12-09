---
name: how
description: "Use for \"how does X work\", code walkthroughs before changing something, and placement / ownership / layering questions (\"where should this live\", \"which package owns this\", \"is this the right layer\"). Explains subsystem architecture, runtime flow, onboarding mental models. Use why for motivation."
disable-model-invocation: true
---

# how

Upstream: `cursor/plugins` · `pstack/skills/how/SKILL.md`

Load and follow it as [wrapped skills](../references/wrapped-skills.md) says, with these overrides.

## Overrides

- Run the explorer as one read-only subagent under
  [delegated-execution](../delegated-execution/SKILL.md), or inline when delegation is not
  permitted. Upstream's Cursor `Task` call is not a tool here.
