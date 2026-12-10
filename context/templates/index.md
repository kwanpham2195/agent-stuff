# Local context

Workspaces are the sole context and work ownership boundary. Routing uses this directory and each
workspace index; paths are hints and repository identities are supporting evidence. Unknown,
overlapping, or uncertain mappings require a question rather than silent registration or merging.
Small work stays inline.

## Registered workspaces

Add one link per registered workspace:

```md
- [workspace-name](workspaces/workspace-id/AGENTS.md) - repository identity: `github.com/owner/repository`
```

## Machine-local workspace data

Add one section per workspace in this private index.

```md
### <workspace-id>
- Registered directories:
  - `/absolute/path`
- Host project:
- Grants (keep only the lines your user approved):
  - Push after commit
  - Create issues at the approved destination under its posting policy
  - Read and write memory within the approved scope
  - Run workspace verification
- Claims:
  - `<work-id>`: <session or job>
- Private notes: `notes/<workspace-id>/`
```

Record only user-approved grants. See Context and artifact routing in the context-routing reference.
