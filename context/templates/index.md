# Local context

Workspaces are the sole context and work ownership boundary. Routing uses this directory and each
workspace index; paths are hints and repository identities are supporting evidence. Unknown,
overlapping, or uncertain mappings require a question rather than silent registration or merging.
Small work stays inline.

## Registered workspaces

Add one link per registered workspace:

```md
- [workspace-name](workspaces/workspace-id/index.md) - repository identity: `github.com/owner/repository`
```

## Machine-local workspace data

Add one section per workspace. Keep this index in the private context root.

```md
### <workspace-id>
- Registered directories:
  - `/absolute/path`
- Host project:
- Grants: push after commit (yes/no); issue creation (destination, policy); memory scope; run workspace verification (yes/no)
- Claims:
  - `<work-id>`: <session or job>
- Private notes: `notes/<workspace-id>/`
```

Record only grants the current user approved. A missing grant requires a question before acting.
