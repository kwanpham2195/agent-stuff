# Response styles

Read this reference when the user asks to change reply style or add a standing instruction to
replies during a session. Use the same plain-language wording in Claude Code, Codex, Cursor, and
T3 Code.

## Default style

Follow the `Writing and presentation` preferences in `USER.md`. When `USER.md` sets no preference,
reply in plain, direct prose.

## Built-in styles

| Style   | Behavior                                                                                                                                                                                                           |
| ------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `brief` | Lead with the answer in the fewest sentences that remain accurate. Omit setup narration, preamble, and background. Keep warnings, blockers, failed checks, and required decisions intact.                          |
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
  need to make". On the next turn, return to the active thread style, or to the `USER.md` default
  when no thread style is set.
- **Current thread.** A style or injected rule stays active until reset when the user explicitly
  says "for this thread" (or "until I say otherwise"), for example "brief for this thread" or "for
  this thread, end every reply with the decision I need to make".
- **Reset.** "Default style" or "reset style" clears the thread style and every standing reply rule,
  and returns to the `USER.md` default. "Drop the standing reply rule" clears only that rule and
  keeps the thread style.
- **Lasting preferences.** Style switches do not edit `USER.md`. Update `USER.md` only when the
  user explicitly asks to make the change permanent across sessions.

## Relation to bro and harness features

- Use [bro](../bro/SKILL.md) to rewrite the previous reply in simpler everyday words. Use this
  reference to set the style of upcoming replies.
- Use plain-language requests for these switches, not harness style commands. Claude Code's
  [output styles](https://code.claude.com/docs/en/output-styles) switch through `/output-style`
  (v2.1.269 or later) or `/config`, and apply from the next message (v2.1.251 or later). A switch is
  saved to the project's `.claude/settings.local.json`, so it does not fit a one-reply or
  one-thread style. Codex has no equivalent.

## Guardrails

- Never drop failed checks, blockers, unverified claims, or required review gates to fit `brief`.
- Apply injected reply rules to chat replies only. Never copy them into repository files, commits,
  or pull request descriptions.
- When drafting an artifact for review (such as a pull request description, design doc, or
  documentation page), [Writing reviewable artifacts](writing.md) and the artifact's required format
  still govern the artifact itself.
