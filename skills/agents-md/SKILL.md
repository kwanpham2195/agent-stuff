---
name: agents-md
description: Create, update or audit a repository AGENTS.md, at the root or in a subfolder. Use when writing agent instructions for a codebase, or when repository rules sit in a workspace index.
---

# AGENTS.md

A repository `AGENTS.md` tells any agent or contributor how to work on that code. It is committed
with the code, so it must read correctly to someone who has only the repository. Apply the general
rules in [Write rules for agents](../references/agent-instructions.md) as well.

## AGENTS.md or workspace index

Both files orient an agent before work starts. They answer different questions. The workspace index
says which workspace owns a folder and what work is open there. `AGENTS.md` says how to work on the
code. [Context routing](../references/context-routing.md) owns the rules for the index.

| Question about a line                                              | Home                              |
| :----------------------------------------------------------------- | :-------------------------------- |
| Would someone with only the repository need it to work correctly?  | `AGENTS.md`                       |
| Does it depend on one machine, a user's approvals or current work? | Workspace index or `decisions.md` |
| Is it a finding or task state from one session?                    | The work record                   |

When you find a repository rule in a workspace index, move it to the repository's `AGENTS.md`. Leave
identity, routing, approvals and links in the index. Apply the
[local path rule](../../AGENTS.md#code-quality) to everything you move.

## Before you write

1. Read the existing `AGENTS.md` or `CLAUDE.md` files at the root and in subfolders. Read
   `README.md`, `CONTRIBUTING.md`, the build manifests and the CI configuration.
2. Run each build, test and lint command you plan to list. List only commands you ran or saw pass in
   CI. Say which ones you could not run.
3. If the repository needs a separate `CLAUDE.md` for Claude Code, start it with `@AGENTS.md` so the
   shared rules still load. Check the installed harness's discovery behavior before you change entry
   files.

## What the root file holds

Include only the sections that change what an agent does:

- Rules for contributors: commits, PRs, review and writing style.
- A project overview of two or three sentences.
- The top-level folder layout and where new code goes.
- Build, test and lint commands.
- Code style rules that tools do not enforce.
- Testing rules.
- Security rules and the invariants a change must keep.

A subfolder `AGENTS.md` holds only rules for that folder. Keep it shorter than the root file.

## Keep it short

Keep the root file under 150 lines and a subfolder file under 60. Put each rule in the narrowest
folder where it applies. Each folder has at most one `AGENTS.md`.

Move situational rules into a skill or a reference under `docs/`, and link it with one line that says
when to read it. Don't compress a rule's wording to fit the limit. When documentation that would
have helped you is missing, add it under `docs/` and link it. Update it when it goes stale.

## Write rules that stay true as code changes

- Map by role at folder level: a top-level folder tree and tables that say where new code or a task
  goes. Don't list individual files, option values, plugin inventories or load order. Point to a
  discovery step instead, such as an `rg` search or a command.
- Write workflows as numbered steps.
- When the code has several ways to do something, use a decision table. Mark cells with "Yes", not
  symbols.
- Quote a snippet of up to 10 lines only when it shows a pattern to copy. Cite its file path.
- Add only a few domain rules, such as "Use the money type for every amount".
- Pair each "don't" with what to do instead.
- Leave out generated dates, commit stamps, session findings and task state.

This decision table, from `agent-substrate/substrate`, stays true as files are added:

| Situation                                       | Location                      |
| :---------------------------------------------- | :---------------------------- |
| Only used by one binary                         | `cmd/<binary>/internal/<pkg>` |
| Shared across binaries, not for external import | `internal/<pkg>`              |
| Public API for external consumers               | `pkg/<pkg>`                   |

A row such as "Neovim keymap: `lua/user/keymaps.lua`" names one file and goes stale when the file
moves. Write "Keymaps: search `vim.keymap.set` under `lua/`" instead.

## Check before handback

1. Count the lines against the limits above.
2. Check that every link resolves and every listed command was verified.
3. Trace one normal task, such as adding a test, using only the repository. The reader must be able
   to act without your context.
4. List every removed or changed rule in the PR description, as
   [Write rules for agents](../references/agent-instructions.md) requires.
5. Have [docs-review](../docs-review/SKILL.md) check the file against this skill, on a model
   different from the author.

Good examples to read: the
[agent-substrate/substrate AGENTS.md](https://github.com/agent-substrate/substrate/blob/main/AGENTS.md)
and the [dmmulroy/.dotfiles AGENTS.md](https://github.com/dmmulroy/.dotfiles/blob/main/AGENTS.md).
Copy their structure, their task tables and their "don't, do instead" lists. Don't copy the
dotfiles file's generated header, its dated audit block or its rows that name single files.
