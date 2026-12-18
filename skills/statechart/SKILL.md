---
name: statechart
description: "Check a TLA+ model of a system that moves between states, such as a product flow, a protocol, or a service, and draw it as a Mermaid statechart. The report gives the shortest path to each state that breaks a rule. Use for /statechart, or to show a bug as a path through states."
disable-model-invocation: true
---

# statechart

Upstream: `cursor/plugins` · `pstack/skills/statechart/SKILL.md`

Load and follow it as [wrapped skills](../references/wrapped-skills.md) says, with these overrides.

## Overrides

- `<skill dir>` is `$UPSTREAM/pstack/skills/statechart` in the pinned folder returned by
  `wrapped-skills.sh`. Run `$UPSTREAM/pstack/skills/statechart/scripts/statechart` and read
  `$UPSTREAM/pstack/skills/statechart/references/render.md` from there.
- Follow [guide-me diagnostics](../guide-me/references/diagnostics.md#event-order) for when to run
  a statechart check and where to store evidence bundles in a workspace.
- Do not show `chart.mmd` as Mermaid text in chat or at hand-off. Render it as a PNG with
  [mermaid-png](../mermaid-png/SKILL.md), or follow
  `$UPSTREAM/pstack/skills/statechart/references/render.md` for the themed Pele SVG.
