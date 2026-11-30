# Write rules for agents

- Keep a rule if removing it would change a decision, action, or check. Cut setup narration, filler, and explanations that repeat the rule.
- Give each rule one home. Put standing rules for all workspaces in the global guide, repository defaults in its AGENTS.md, and task-specific rules in the owning skill or reference. Link the exact section where the decision arises. Remove an overlapping rule only when every runner that needs it supplies the same behavior.
- State when the rule applies and what to do. Keep an exception, permission boundary, or completion check if it changes what the agent can do.
- Keep examples only when they settle an ambiguity. Point to the source for facts that change.
- Before merging a rewrite, trace a normal request and an applicable exception through the remaining instructions. Check that the links resolve.
