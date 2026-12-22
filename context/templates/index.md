# Local context

Workspaces are the sole context and work ownership boundary. Machine-local directories, remotes, and
user-approved grants live in `$AGENT_HOME/workspaces.toml` and are managed by `agentctl`. Unknown,
overlapping, or uncertain mappings require a question rather than silent registration or merging.
Small work stays inline.

## Registered workspaces

- Manage workspace registrations with `agentctl workspace init|join|link|unlink|rm|status`.
- Keep private per-workspace rules in `$AGENT_HOME/local/<workspace-id>/AGENTS.local.md`.
- See [context routing](../../skills/references/context-routing.md) and
  [workspace setup](../../skills/references/workspace-setup.md#link-workspace-instructions).
