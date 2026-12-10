# Local and shared context

Keep private context outside public repositories. See
[local history setup](../skills/references/work-lifecycle.md#initialize-local-context-history).

```text
<agent home>/
├── config.toml            # harness paths, check options, hook settings
├── workspaces.toml        # 0600 workspace paths, code roots, grants (managed by agentctl)
├── hooks/                 # managed Git hook shims invoking agentctl hook git
├── local/<id>/            # private per-workspace notes (optional AGENTS.local.md)
├── context/templates/     # workspace, project, work and research templates
└── workspaces/<id>/       # each workspace folder has its own Git history
```

Run Git from the repository that owns the file.

```text
workspaces/<id>/
├── AGENTS.md      # repository identities, people, team policy and links
├── decisions.md   # lasting workspace decisions
├── issues/        # local tracker, when selected
├── memory/        # optional project knowledge, with a MEMORY.md index
├── projects/      # optional goals that group work
├── skills/        # optional workspace skills, named <id>-<name>/
├── verification/  # optional cross-repository check procedures
└── work/          # one folder per bounded outcome
```

- [Register a local workspace](../skills/references/work-lifecycle.md#initialize-local-context-history)
- [Share a workspace](../skills/references/work-lifecycle.md#share-a-workspace)
- [Join a shared workspace](../skills/references/work-lifecycle.md#join-a-shared-workspace)
- [Route context and place records](../skills/references/context-routing.md)
