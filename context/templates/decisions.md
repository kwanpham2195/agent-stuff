# Workspace decisions

Append lasting decisions in the order the user makes them. Follow the Accepted decisions section of
the context-routing reference for entry fields, replacements and archiving.

In a shared workspace, include `Status` on every new entry. A member uses `- Status: proposed`.
To approve a proposal, a workspace owner appends a new entry with these fields:

```text
- Status: accepted
- Approved by: <owner handle>
- Accepts: <proposal date and title>
```

Keep the proposal unchanged. An entry without a status counts as accepted only if it predates
sharing or belongs to an unshared workspace.
