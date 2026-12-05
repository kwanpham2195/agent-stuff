# Writing reviewable artifacts

Apply these three skills when you write prose intended for review, and when you review it:

1. [technical-writing](../technical-writing/SKILL.md) for the document type, sentences and plain
   syntax.
2. [unslop](../unslop/SKILL.md) for AI patterns: vocabulary, filler, hedging and formatting.
3. [writing guidelines](../writing-guidelines/SKILL.md) for headings, tone and structure.

Read each linked `SKILL.md` as a writing reference. Reading technical-writing here does not change
its own setting that only the user may invoke it as a skill.

Follow the artifact’s required format. Preserve schemas, quoted evidence, raw output and required
template fields. If a skill is unavailable, apply the others and report the skipped check.

When rules conflict, the artifact’s required format, the repository’s formatter and the applicable
repository rules win. These rules include the PR and issue writing guides and the
[local path rule](../../AGENTS.md#code-quality). The user's standing style preferences come next,
then technical-writing, then unslop, then the writing guidelines. Skip rules that fit only their
source's own product or workflow:

- the writing guidelines' MDX components, `meta` fields, TypeScript default, model-string list and
  AI workflow, including its AI disclosure;
- technical-writing's tab indentation and its PR body limits where the PR writing guide allows a
  table.

Read technical-writing's "Write real paths" as repository-relative paths and public URLs.

Use [docs-review](../docs-review/SKILL.md) for documentation drafts. When you review text you were
not asked to rewrite, report findings and edit only within the requested scope. For agent
instructions, use [Write rules for agents](agent-instructions.md).
