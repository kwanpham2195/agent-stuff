# Local and shared context

Keep the private context root outside public repositories. See
[local history setup](../skills/references/work-lifecycle.md#initialize-local-context-history).

```text
<context root>/
├── index.md       # workspace registrations, checkout paths, grants and claims
├── hooks/         # privacy hooks for shared workspace repositories
├── notes/         # private notes by workspace ID
├── templates/     # workspace, project, work and research templates
└── workspaces/    # each subdirectory has its own Git history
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
