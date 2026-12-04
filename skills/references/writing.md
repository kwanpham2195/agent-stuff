# Writing reviewable artifacts

Apply these three skills when you write prose intended for review, and when you review it:

1. [technical-writing](../technical-writing/SKILL.md) for the document type, sentences and plain
   syntax.
2. [unslop](../unslop/SKILL.md) for AI patterns: vocabulary, filler, hedging and formatting.
3. [writing guidelines](../writing-guidelines/SKILL.md) for headings, tone and structure.

Follow the artifact’s required format. Preserve schemas, quoted evidence, raw output and required
template fields. If a skill is unavailable, apply the others and report the skipped check.

When rules conflict, the artifact’s required format and the repository’s formatter win. The user's
standing style preferences come next, then technical-writing, then unslop, then the writing
guidelines. Skip rules that fit only their source's own product or repository. These include the
writing guidelines' MDX components, `meta` fields, TypeScript default and model-string list, and
technical-writing's tab indentation.

Use [docs-review](../docs-review/SKILL.md) for documentation drafts. When you review text you were
not asked to rewrite, report findings and edit only within the requested scope. For agent
instructions, use [Write rules for agents](agent-instructions.md).
