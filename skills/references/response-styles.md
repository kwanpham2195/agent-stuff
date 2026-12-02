# Response styles

Read this reference when the user asks to change reply style or add a standing instruction to
replies during a session. Use the same plain-language wording in Claude Code, Codex, Cursor, and
T3 Code.

## Default style

Follow the `Writing and presentation` preferences in `USER.md`. When `USER.md` sets no preference,
reply in plain, direct prose.

## Built-in styles

| Style | Behavior |
| --- | --- |
| `brief` | Lead with the answer in the fewest sentences that remain accurate. Omit setup narration, preamble, and background. Keep warnings, blockers, failed checks, and required decisions intact. |
| `teach` | Explain how the mechanism works and why before or alongside the answer. Define unfamiliar terms once and include one concrete example. Keep routine answers concise rather than turning every turn into a lecture. |

If `USER.md` defines additional named styles under `Writing and presentation` (such as `detailed` or
`review`), apply them with the same scope rules below.

## Standing reply instructions

The user can inject a standing formatting or closing instruction into replies, such as "end every
reply with the decision I need to make" or "put runnable commands in one block at the top".

Treat an injected instruction as a reply-shape rule only. It never overrides safety rules,
permission boundaries, verification honesty, or required human review pauses.

## Scope and wording

- **One reply (default).** A style or injected rule applies only to the current reply, for example
  "brief: what broke?", "teach: how does this lock work?", or "end this reply with the decision I
  need to make". Return to the `USER.md` default on the next turn.
- **Current thread.** A style or injected rule stays active until reset when the user explicitly
  says "for this thread" (or "until I say otherwise"), for example "brief for this thread" or "for
  this thread, end every reply with the decision I need to make".
- **Reset.** Phrases such as "default style", "reset style", or "drop the standing reply rule"
  restore `USER.md` defaults immediately.
- **Lasting preferences.** Style switches do not edit `USER.md`. Update `USER.md` only when the
  user explicitly asks to make the change permanent across sessions.

## Relation to bro and harness features

- Use [bro](../bro/SKILL.md) to rewrite the previous reply in simpler everyday words. Use this
  reference to set the style of upcoming replies.
- Do not rely on harness-specific style commands for mid-thread switches. Claude Code moved output
  styles from `/output-style` to `/config`, where switching requires `/clear` or a new session and
  is not exposed mid-thread in T3 Code. Codex has no mid-session style switch (`config.toml` applies
  at session start only). Plain-language requests in chat work the same way across harnesses.

## Guardrails

- Never drop failed checks, blockers, unverified claims, or required review gates to fit `brief`.
- Apply injected reply rules to chat replies only. Never copy them into repository files, commits,
  or pull request descriptions.
- When drafting an artifact for review (such as a pull request description, design doc, or
  documentation page), [Writing reviewable artifacts](writing.md) and the artifact's required format
  still govern the artifact itself.
