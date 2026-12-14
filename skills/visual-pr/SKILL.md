---
name: visual-pr
description: Only use when the user explicitly invokes this skill by name.
disable-model-invocation: true
---

# visual-pr

Upstream: `humanlayer/skills` · `plugins/visual-pr/skills/visual-pr/`

Load the upstream folder as [wrapped skills](../references/wrapped-skills.md) says, then follow its
`SKILL.md`.

## Overrides

Use `visual-pr` only when the user asks for it by name. It writes the PR body from its template.

- Keep HumanLayer out of everything published: no HumanLayer task URLs, `.humanlayer` paths, app
  permalinks or credits in the PR title, body, commits or comments. Its header links only a public
  ticket or issue URL, or is omitted.
- Never put local paths or links to private context in the PR. Save the description draft as
  `pr-description.md` in the work item's `review/` folder, not under `.humanlayer/tasks`.
- Save any `show-me` HTML beside that draft and link it in chat as an ordinary file. Do not use
  `task-artifact` fences.
- The [pr](../pr/SKILL.md) skill owns branching, commits, pushes, issue links, and attribution.
  Apply its rules in place of upstream instructions for those actions. Run an upstream push step
  only when the user authorized the push.
- The final answer reports the real draft path in place of "cloud permalink from hook".
