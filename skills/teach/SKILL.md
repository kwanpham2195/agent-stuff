---
name: teach
description: "Use when explicitly invoked to explain code, a change or a subsystem so the user understands what it is, how it works and why."
disable-model-invocation: true
---

# teach

Upstream: `cursor/plugins` · `pstack/skills/teach/SKILL.md`

Load it as [wrapped skills](../references/wrapped-skills.md) says before you read anything about the
topic. Then follow its steps, including running `how` and `why`, with these overrides.

## Overrides

- When upstream says to run `how` or `why`, read `pstack/skills/how/SKILL.md` or
  `pstack/skills/why/SKILL.md` in the same pinned folder and follow it, with the overrides in our
  [how](../how/SKILL.md) or [why](../why/SKILL.md) wrapper. Doing that work inline does not count.
- Write through [unslop](../unslop/SKILL.md).
- Draw figures under [show-me](../show-me/SKILL.md) and render Mermaid with
  [mermaid-png](../mermaid-png/SKILL.md). Skip the image-generation tool.
