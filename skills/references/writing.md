# Writing reviewable artifacts

Make text a reviewer can act on quickly. Apply these three skills when you write prose for review,
and when you review it:

1. [technical-writing](../technical-writing/SKILL.md) for the document type, sentences and plain
   syntax.
2. [unslop](../unslop/SKILL.md) for AI patterns: vocabulary, filler, hedging and formatting.
3. [writing guidelines](../writing-guidelines/SKILL.md) for headings, tone and structure.

- **Read them as references.** Reading technical-writing here does not change its setting that only
  the user may invoke it as a skill.
- **Keep the required format.** Preserve schemas, quoted evidence, raw output and required template
  fields.
- **Report skipped checks.** If a skill is unavailable, apply the others and say which check you
  skipped.
- **Precedence.** The artifact's required format, the repository's formatter and repository rules
  win, including the PR and issue writing guides and the [local path rule](../../AGENTS.md#code-quality).
  Then the user's standing style preferences, then technical-writing, unslop and the writing
  guidelines, in that order.
- **Skip source-only rules.** Skip the writing guidelines' MDX components, `meta` fields, TypeScript
  default, model-string list and AI workflow, including its AI disclosure. Skip technical-writing's
  tab indentation and its PR body limits where the PR writing guide allows a table.
- **Real paths.** Read technical-writing's "Write real paths" as repository-relative paths and
  public URLs.
- **Docs drafts.** Review them with [docs-review](../docs-review/SKILL.md).
- **Review within scope.** For text you were not asked to rewrite, report findings and edit only
  within the requested scope.
- **Agent instructions.** Follow [Write rules for agents](agent-instructions.md).
