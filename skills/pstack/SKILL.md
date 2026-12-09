---
name: pstack
description: "Use when explicitly invoked to apply a pinned pstack playbook and its relevant principles through the active harness."
disable-model-invocation: true
---

# pstack

Upstream: `cursor/plugins` · `pstack/skills/poteto-mode/` · `pstack/skills/principle-*/SKILL.md`

Load upstream files as [wrapped skills](../references/wrapped-skills.md) says. If the revision is unavailable, report it and use the local workflow.

- List the files under `pstack/skills/poteto-mode/playbooks/` at the pinned revision. Use the named playbook or the best match for the requested outcome. If none fits, use the local workflow.
- Read that playbook and the `pstack/skills/principle-*/SKILL.md` leaves that inform the task. Consult the **Principles** section of the upstream `pstack/skills/poteto-mode/SKILL.md` when a principle needs routing. Follow a playbook cross-reference only for a part the chosen playbook needs.
- Apply the playbook’s relevant checks within the request’s scope. The active harness and local instructions own permissions, tool choice, delegation, and PR actions. Use their workflows for those steps. Keep only task outcomes, required approvals, and evidence in the task list.
