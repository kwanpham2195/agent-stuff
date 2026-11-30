# Writing reviewable artifacts

Apply the external `writing-guidelines` skill to prose intended for review when it is available.
Follow the artifact’s required format. Preserve schemas, quoted evidence, raw output and required
template fields. If you cannot fetch the writing guidelines, apply the other rules and report the
skipped check.

When rules conflict, the clarity rules below win. The artifact’s required format and the
repository’s formatter come next, then the writing guidelines. Follow the user's standing style
preferences where the applicable format allows. Skip writing-guidelines rules that
only fit Vercel product docs, such as MDX components, `meta` fields, the TypeScript default and its
model-string list.

## Clarity for non-native readers

- Use the real symbol, file, flag or command name. Don't invent jargon or metaphors.
- One instruction or thought per sentence. Put a condition before the step it guards.
- Keep “the” and “a”. Use one word per meaning and one name per thing.
- Make “it”, “they” and “this” point at one obvious noun. Repeat the noun when in doubt.
- Keep “only” and “not” next to the word they change. Break up long noun strings.
- Use periods, not semicolons or em dashes. No slashes between words, such as “and/or”. No “(s)”
  plurals, idioms or Latin abbreviations.
- Write procedures as direct commands, not passive narration.
- Vary sentence length. Be specific: “a column rename fails the build”, not “changes can cause
  issues”.

Use [docs-review](../docs-review/SKILL.md) for documentation drafts. When you review text you were
not asked to rewrite, report findings and edit only within the requested scope. For agent
instructions, use [Write rules for agents](agent-instructions.md).

For skill structure, invocation metadata and harness-specific checks, read
[writing-for-agents](../writing-for-agents/SKILL.md).
