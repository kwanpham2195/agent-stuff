---
name: teach
description: "Explain a body of work plainly so a person actually understands it. Runs the `how` and `why` skills and weaves what they find into one clear explanation. Use for 'teach me this', 'help me really understand X', 'explain this change or subsystem to me'."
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
