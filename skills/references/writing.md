# Writing reviewable artifacts

Make text a reviewer can act on quickly. Each step below names when it applies and what it owns.

Write so a tired engineer understands on the first read.

## Which rules when

- **Prose rules, always.** While drafting or reviewing any text a person reads (chat, pages, docs,
  PRs, commit messages, comments), apply the [prose rules](#prose). They decide what to keep and
  what to cut.
- **unslop before showing.** Before showing or publishing an artifact, and when reviewing one, scan
  it with [unslop](../unslop/SKILL.md) for AI vocabulary, filler, hedging and formatting.
- **writing-guidelines for style checks.** Run [writing guidelines](../writing-guidelines/SKILL.md)
  for headings, tone and structure inside [docs-review](../docs-review/SKILL.md) Pass 3, or
  standalone when asked to check style.
- **docs-review before publishing docs.** Run [docs-review](../docs-review/SKILL.md) on docs drafts
  before showing or publishing them.
- **Chat replies.** Apply the prose rules and the user's standing style preferences only.

## Limits

- **Precedence.** The artifact's required format, the repository's formatter and repository rules
  win, including the PR and issue writing guides and the [local path rule](../../AGENTS.md#code-quality).
  Then the user's standing style preferences, then the prose rules, unslop and the writing
  guidelines, in that order.
- **Skip source-only rules.** Skip the writing guidelines' MDX components, `meta` fields, TypeScript
  default, model-string list and AI workflow, including its AI disclosure.
- **Agent instructions.** Follow [Write rules for agents](agent-instructions.md).

## Prose

Copied from [HumanLayer's `prose.md`](https://github.com/humanlayer/skills/blob/4d69d20f6e9b57b4fcf0d501ccfb1be961f0f329/plugins/rpi/skills/rpi/references/prose.md)
(MIT, Copyright (c) 2026 HumanLayer).

In an artifact, nobody can ask a follow-up (unlike chat). Open each page and section with the point or the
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
- Use the short, everyday word: "use", not "utilize".
- Don't invent jargon. Use the words a developer would say out loud. Say what a named pattern means the first time.

Orwell's rules, from "Politics and the English Language" (1946):

1. Never use a metaphor, simile, or other figure of speech which you are used to seeing in print.
2. Never use a long word where a short one will do.
3. If it is possible to cut a word out, always cut it out.
4. Never use the passive where you can use the active.
5. Never use a foreign phrase, a scientific word, or a jargon word if you can think of an everyday
   English equivalent.
6. Break any of these rules sooner than say anything outright barbarous.
