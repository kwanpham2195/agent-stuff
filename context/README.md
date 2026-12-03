# Local and shared context

Keep the context root in a private directory outside any public repository. The root has its own
Git history and never has a remote.

```text
<context root>/
├── index.md       # workspace registrations, checkout paths, grants and claims
├── hooks/         # privacy hooks for shared workspace repositories
├── notes/         # private notes by workspace ID
├── templates/     # workspace, project, work and research templates
└── workspaces/    # each subdirectory has its own Git history
```

The root repository ignores each `workspaces/<id>/` checkout. Run Git from the repository that owns
the file. Workspaces stay private and local by default. A workspace owner can approve sharing the
workspace through a private remote after a privacy review.

```text
workspaces/<id>/
├── index.md       # repository identities, people, team policy and links
├── decisions.md   # lasting workspace decisions
├── issues/        # local tracker, when selected
├── memory/        # optional project knowledge, with a MEMORY.md index
├── projects/      # optional goals that group work
├── verification/  # optional cross-repository check procedures
└── work/          # one folder per bounded outcome
```

For a shared workspace, keep checkout paths, host projects, grants and active claims in the private
root index. Keep personal memory and notes drawn from transcripts, profiles or other workspaces
under `notes/<workspace-id>/` in the root.

- [Register a local workspace](../skills/references/work-lifecycle.md#initialize-local-context-history)
- [Share a workspace](../skills/references/work-lifecycle.md#share-a-workspace)
- [Join a shared workspace](../skills/references/work-lifecycle.md#join-a-shared-workspace)
- [Route context and place records](../skills/references/context-routing.md)
