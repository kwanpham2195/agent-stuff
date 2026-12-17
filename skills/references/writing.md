# Writing reviewable artifacts

Make text a reviewer can act on quickly. Each step below names when it applies and what it owns.

## Which rules when

- **Prose rules, always.** While drafting or reviewing any text a person reads (chat, pages, docs,
  PRs, commit messages, comments), apply the [prose rules](#prose). They decide what to keep and
  what to cut.
- **technical-writing for documents.** When writing or reviewing docs, pages, READMEs, RFCs,
  design docs, issues, PR descriptions or commit messages, follow
  [technical-writing](../technical-writing/SKILL.md) for the document type, sentences and plain
  syntax.
- **unslop before showing.** Before showing or publishing an artifact, and when reviewing one, scan
  it with [unslop](../unslop/SKILL.md) for AI vocabulary, filler, hedging and formatting.
- **writing-guidelines when reviewing.** When reviewing a doc or page, or when asked to check style,
  run [writing guidelines](../writing-guidelines/SKILL.md) for headings, tone and structure.
- **docs-review before publishing docs.** Review docs drafts with [docs-review](../docs-review/SKILL.md).
- **Chat replies.** Apply the prose rules and the user's standing style preferences only.

## Limits

- **Keep the required format.** Preserve schemas, quoted evidence, raw output and required template
  fields.
- **Report skipped checks.** If a skill is unavailable, apply the others and say which check you
  skipped.
- **Precedence.** The artifact's required format, the repository's formatter and repository rules
  win, including the PR and issue writing guides and the [local path rule](../../AGENTS.md#code-quality).
  Then the user's standing style preferences, then the prose rules, technical-writing, unslop and
  the writing guidelines, in that order.
- **Skip source-only rules.** Skip the writing guidelines' MDX components, `meta` fields, TypeScript
  default, model-string list and AI workflow, including its AI disclosure. Skip technical-writing's
  tab indentation and its PR body limits where the PR writing guide allows a table.
- **Real paths.** Read technical-writing's "Write real paths" as repository-relative paths and
  public URLs.
- **Review within scope.** For text you were not asked to rewrite, report findings and edit only
  within the requested scope.
- **Agent instructions.** Follow [Write rules for agents](agent-instructions.md).

## Prose

Copied from [HumanLayer's `prose.md`](https://github.com/humanlayer/skills/blob/4d69d20f6e9b57b4fcf0d501ccfb1be961f0f329/plugins/rpi/skills/rpi/references/prose.md).

In an artifact, nobody can ask a follow-up. Open each page and section with the point or the
decision the reader must make, not background. Link to detail instead of offering to expand. Keep
what the format or its writing guide requires, such as motivation, open questions and skipped
checks.

- Answer in plain language, like one person talking to another.
- Keep answers short and concise: the direct answer first, in a few sentences.
- Skip background, caveats, and long lists unless the user asks for more detail.
- If something important doesn't fit, offer to expand in one line instead of including it.
- Do not omit critical information, but prefer brevity.
- Use the real name for things: the code identifier, the user's own words, or a concise
  description or appositive. Don't make up labels like "the switch-back note".
- Avoid nonce terms, and avoid cataphors with unclear antecedents or referents.
- Don't say "it", "that", and similar words unless the referent is obvious. Prefer precision.

Good, in a page's status table:

```markdown
| Target date | 31 Dec 2026 |
```

Bad: "31 December 2026 was requested. It is not committed yet. See open questions."

Orwell's rules, from "Politics and the English Language" (1946):

1. Never use a metaphor, simile, or other figure of speech which you are used to seeing in print.
2. Never use a long word where a short one will do.
3. If it is possible to cut a word out, always cut it out.
4. Never use the passive where you can use the active.
5. Never use a foreign phrase, a scientific word, or a jargon word if you can think of an everyday
   English equivalent.
6. Break any of these rules sooner than say anything outright barbarous.
