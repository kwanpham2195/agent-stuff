---
name: statechart
description: "Check a TLA+ model with TLC or a Lean 4 proof and draw it as Mermaid. Report shortest bug paths for TLA+, and plain-English lemma graphs, proof trees, gaps, failing steps, native code, and custom axioms for Lean 4. Use for /statechart."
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
- Do not show `chart.mmd`, `lemmas.mmd` or `proof.mmd` as Mermaid text in chat or at hand-off. Render
  them as PNGs with [mermaid-png](../mermaid-png/SKILL.md), or follow
  `$UPSTREAM/pstack/skills/statechart/references/render.md` for the themed Pele SVG.
