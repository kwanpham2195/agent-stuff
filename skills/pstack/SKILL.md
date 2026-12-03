---
name: pstack
description: "Use when explicitly invoked to apply a pinned pstack playbook and its relevant principles through the active harness."
disable-model-invocation: true
---

# pstack

Use [Librarian’s cache](../librarian/SKILL.md) for `cursor/plugins` at revision `b7b93c36be9bcc36a74db438e0fd385d660bc559`. Populate the cache through Librarian if the revision is missing. Read files with `git show <revision>:<path>` in that checkout so a cache refresh cannot change the instructions. If the revision remains unavailable, report it and use the local workflow.

- List the files under `pstack/skills/poteto-mode/playbooks/` at the pinned revision. Use the named playbook or the best match for the requested outcome. If none fits, use the local workflow.
- Read that playbook and the `pstack/skills/principle-*/SKILL.md` leaves that inform the task. Consult the **Principles** section of the upstream `pstack/skills/poteto-mode/SKILL.md` when a principle needs routing. Follow a playbook cross-reference only for a part the chosen playbook needs.
- Apply the playbook’s relevant checks within the request’s scope. The active harness and local instructions own permissions, tool choice, delegation, and PR actions. Use their workflows for those steps. Keep only task outcomes, required approvals, and evidence in the task list.
