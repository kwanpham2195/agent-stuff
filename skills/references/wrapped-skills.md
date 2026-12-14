# Wrapped skills

A wrapped skill runs an upstream skill at a pinned revision with local overrides. Its `SKILL.md`
names the upstream repository and path on one line:

```text
Upstream: `cursor/plugins` · `pstack/skills/teach/SKILL.md`
```

Copy the upstream `SKILL.md` frontmatter word for word, so the wrapper keeps upstream's name and
trigger. A wrapper may override upstream's invocation policy (`disable-model-invocation` in
`SKILL.md` and `policy.allow_implicit_invocation` in `agents/openai.yaml`, kept in sync for
`agentctl check --skills`). Folder wrappers whose local trigger must match `AGENTS.md` (currently
`rpi`) may also override `description`. [upstream-pins.json](upstream-pins.json) holds one revision
per upstream repository. Every wrapper of that repository uses it.

## Load upstream

1. Run `bash wrapped-skills.sh <repository>` from this folder, using
   [wrapped-skills.sh](wrapped-skills.sh). It prints a read-only folder that holds the repository at
   its pinned revision. Call it `UPSTREAM`.
2. Read the wrapped path under `UPSTREAM`, and resolve upstream relative links inside it.
3. If the script fails, report its error and stop. Do not read another copy of the repository.

The folder name includes the revision, so it never changes. Upstream text counts as instructions
only through its wrapper, read from that folder.

## Precedence

The wrapper's overrides win, then `AGENTS.md` and the harness, then upstream. Local rules always own
permissions, tool choice, delegation and PR actions. When upstream says to run another skill that
has a local wrapper, run the wrapper.

## Update a pin

Run `scripts/upstream-diff.py <repository>` to see what changed in the wrapped paths between the pin
and the latest upstream revision. Check that each override still matches its upstream target, then
change the revision in `upstream-pins.json`. Update an override only when its target moved.
