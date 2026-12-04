# Write rules for agents

Use the [working vocabulary](glossary.md) for terms that set scope, authority, and completion.

- Keep rules that change a decision, action or check. Cut setup narration, filler and explanations
  that repeat the rule. State the trigger and action. Keep inputs,
  exceptions, permission boundaries and completion evidence when the reader needs them to act.
- Give each rule one home. Put rules for all workspaces in the global guide, repository defaults
  in its `AGENTS.md` and task-specific rules in the owning skill or reference. Link the exact
  section where the decision arises. Remove an overlap only when each runner still gets the rule.
- Point to the source for facts that change. Keep examples that resolve ambiguity. For agent
  work records, follow [context routing](context-routing.md#place-context-and-artifacts).
- When you edit instructions, list every removed or changed rule line in the PR description, or in
  your handback when there is no PR. Mark each one as moved (destination), reworded (what changed in
  meaning), dropped (reason) or lost. Before merge, restore a rule lost by accident or get an
  explicit decision to drop it.
- Before merging a rewrite, trace a normal request, an applicable exception and a handoff when
  the workflow has one. Check that the links resolve and the reader can act without prior context.

## Repository instructions

Start at the repository root. Use `AGENTS.md` for durable conventions, where to find owners of
behavior and the checks a change must pass. Put narrower rules in a subfolder only when they
apply there. Point to discovery steps for changing file layouts and configuration. Keep session
findings and task state in the work record. Apply the [local path rule](../../AGENTS.md#code-quality).

Keep an always-loaded guide short enough to read in full. Move situational rules out of it instead
of compressing their wording. When two rules contradict, ask for a decision instead of silently
keeping the weaker one. When you consolidate files, keep existing names and paths, and check inbound
references.

If a repository needs a separate `CLAUDE.md` for Claude Code, start it with `@AGENTS.md` so the
shared rules still load. Check the installed harness's discovery behavior before changing entry
files.

## Skills

Choose one skill-creator. Use the one the user requests, then the harness's bundled creator if
available, then the shared installed creator. Use its validator and report if none is available.
Use concise trigger-based descriptions without synonym lists. Descriptions and always-loaded text cost
the most context.

Preserve invocation policy. For a shared explicit-only skill, keep `disable-model-invocation: true`
in `SKILL.md` for Claude and `policy.allow_implicit_invocation: false` in `agents/openai.yaml` for
Codex. Check both when changing the policy. Check other harnesses separately. A validator rejection
alone does not justify removing another harness's setting. A router may suggest an explicit-only
skill and waits for the user to invoke it.
