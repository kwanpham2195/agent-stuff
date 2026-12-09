# Write rules for agents

Write instructions an agent can act on at a glance. Use the [working vocabulary](glossary.md) for
terms that set scope, authority and completion.

- **Goal first.** Open with what the instruction is for, in one sentence.
- **One rule per line.** Write a bold lead-in ending in a period, then one line of new detail. Put a
  number in it where one applies.
- **Show the output.** Give one good example, and a bad one when the mistake is common. Keep
  examples; do not cut them as repetition.
- **Keep rules that change something.** A rule must change a decision, action or check. Cut setup
  narration, filler and explanations that repeat the rule.
- **Trigger and action.** State when the rule applies and what to do. Keep inputs, exceptions,
  permission boundaries and completion evidence when the reader needs them to act.
- **One home per rule.** Rules for all workspaces go in the global guide, repository defaults in
  its `AGENTS.md`, task rules in the owning skill or reference. Link the exact section where the
  decision arises. Remove an overlap only when each runner still gets the rule.
- **Point to changing facts.** Link the source for facts that change. For agent work records,
  follow [context routing](context-routing.md#place-context-and-artifacts).
- **Prose for explanations only.** Keep connected paragraphs for why something works, not for rules.

Good:

```markdown
- **Deltas only.** Report what changed since the last check-in; collapse the rest into one line.
```

Bad: a paragraph that states the rule, its exceptions and its history in one block.

## Editing instructions

- **List every changed rule.** In the PR description, or the handback when there is no PR, mark
  each removed or changed rule line as moved (destination), reworded (what changed in meaning),
  dropped (reason) or lost.
- **Restore lost rules.** Before merge, restore a rule lost by accident or get an explicit decision
  to drop it.
- **Trace before merging a rewrite.** Walk a normal request, an applicable exception and a handoff
  when the workflow has one. Check that links resolve and a reader can act without prior context.

## Repository instructions

- **Use agents-md.** Write or change a repository `AGENTS.md` with [agents-md](../agents-md/SKILL.md).
  It owns the rules for repository instruction files and the boundary with the workspace index.
- **Short always-loaded guides.** Keep them short enough to read in full. Move situational rules
  out instead of compressing their wording.
- **Ask on contradictions.** When two rules contradict, ask for a decision instead of silently
  keeping the weaker one.
- **Consolidate safely.** Keep existing names and paths, and check inbound references.

## Skills

- **One skill creator.** Use the one the user requests, then the harness's bundled creator, then
  the shared installed creator. Use its validator, and report when none is available.
- **Trigger descriptions.** Write concise trigger-based descriptions without synonym lists.
  Descriptions and always-loaded text cost the most context.
- **Preserve invocation policy.** For a shared explicit-only skill, keep
  `disable-model-invocation: true` in `SKILL.md` for Claude and
  `policy.allow_implicit_invocation: false` in `agents/openai.yaml` for Codex. Check both when
  changing the policy, and check other harnesses separately.
- **Validators do not decide.** A validator rejection alone does not justify removing another
  harness's setting.
- **Routers suggest only.** A router may suggest an explicit-only skill, then waits for the user to
  invoke it.
