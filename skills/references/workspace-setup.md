# Workspace setup

Read this to set up, link, share or join a workspace, or to choose where its issues live. For daily
work in a shared workspace, follow
[shared workspace sync](saving-and-resuming.md#shared-workspace-sync).

## First-time context setup

Once workspace creation is authorized, follow
[Initialize local context history](#initialize-local-context-history) to initialize
`$AGENT_HOME/workspaces/<id>/`, record it in `$AGENT_HOME/workspaces.toml`, install Git hooks, and
handle missing history.

## Initialize local context history

Keep `$AGENT_HOME/workspaces/<id>/` in its own private Git repository, never tracked inside another
repo until the owner approves [sharing](#share-a-workspace). After the user approves registration, run
`agentctl workspace init <id> [--remote <url>]`, which:

1. Creates a starter `$AGENT_HOME/workspaces/<id>/AGENTS.md` following the
   [workspace](../../context/templates/workspace.md) template structure, and initializes Git
   history.
2. Registers the workspace path and grants in `$AGENT_HOME/workspaces.toml`.
3. Installs workspace Git hooks via `agentctl apply`.

Attach each code root with `agentctl workspace link <id> <path>`. If history is missing later, stop
and ask before recreating it.

## Workspace issue tracker setup

During registration, ask where issues should live. The user may defer. For an unshared workspace,
record the approved destination, repository routing, creation policy and approver under
`Issue tracking` in the workspace `AGENTS.md`. For a shared workspace, record team tracker policy
there, the user's `issue_target` grant in `$AGENT_HOME/workspaces.toml`, and personal creation
policy in `$AGENT_HOME/local/<id>/AGENTS.local.md`.

Before creating an issue, resolve the workspace or repository scope. Use the requested destination
or approved default. If the default is missing or deferred, follow the setup above. In shared
workspaces, use the destination and creation policy in the private grant. Ask if the request
conflicts with the grant, scope is ambiguous or authorization is missing. Keep requested drafts
as drafts and honor required draft review. Use the `issue` skill to verify remote access. If access
is unavailable, report it and ask before switching destinations.

Drafting grants no approval to publish. Neither drafting nor creating an issue authorizes
assignment, status changes, implementation or sharing private context. A plan alone grants no
approval to create an issue.

## Link workspace instructions

Attach a code root with `agentctl workspace link <id> <code root>`, then run `agentctl apply`. Detach
it with `unlink`. `agentctl diff` previews changes without writing, and `agentctl doctor` checks
links, hooks and instruction sizes.
[Workspace instructions and skills](#workspace-instructions-and-skills) lists what
lands in the code root.

## Workspace instructions and skills

A workspace may keep shared instructions in `$AGENT_HOME/workspaces/<id>/AGENTS.md` and shared skills
in `$AGENT_HOME/workspaces/<id>/skills/<id>-<name>/SKILL.md`. Prefix every workspace skill folder
with `<id>-` so it cannot shadow a global skill. Personal rules for that workspace live in
`$AGENT_HOME/local/<id>/AGENTS.local.md` and never enter shared repositories.

Run `agentctl workspace link <id> <code root>` and `agentctl apply` (see
[Link workspace instructions](#link-workspace-instructions)) to project these files
into a code root:

- `AGENTS.md` and `CLAUDE.md` link to `workspaces/<id>/AGENTS.md` when not tracked by Git.
- When a Git code root tracks `AGENTS.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and links `GEMINI.md` when `antigravity` is enabled.
- When a Git code root tracks `CLAUDE.md`, `agentctl apply` leaves it untouched, emits `SkipTracked`
  (`exit 0`), and writes a digest-checked `.claude/rules/<id>.md` when `claude` is enabled.
- `AGENTS.local.md` and `CLAUDE.local.md` link to `$AGENT_HOME/local/<id>/AGENTS.local.md`
  whenever that file exists and the destination is not tracked (`AGENTS.md` ends with
  `@[local rules](AGENTS.local.md)`).
- `.agents/workspace` links to `workspaces/<id>/`.
- `.claude/skills/<id>-<name>` links to each workspace skill; `.agents/skills/<id>-<name>` holds a
  digest-tracked copy refreshed by `agentctl apply` and workspace Git hooks.

[Instruction precedence and approval](context-routing.md#instruction-precedence-and-approval) says which layer wins and who approves changes.

## Share a workspace

1. Get the owner's approval to use a private remote. Confirm access and
   [decision authority](context-routing.md#accepted-decisions). Apply the
   [People protection rule](context-routing.md#context-and-artifact-routing).
2. Move the old private repository aside and run `git init` at the registered path for one snapshot
   commit so old private Git history (including deleted content) stays private.
3. Keep local registrations, grants, and `$AGENT_HOME/local/<id>/AGENTS.local.md` out of the
   snapshot. If the code root has local rules, move team rules into the shared workspace
   `AGENTS.md` with owner approval and personal rules into `$AGENT_HOME/local/<id>/AGENTS.local.md`.
   Strip `owner_thread`, private session links, and machine paths (including in onboarding
   baselines); on request, preserve portable details in a [Handoff](saving-and-resuming.md#resume-and-hand-off).
4. Fill in `## People`, `## Sync`, and repository identities in `AGENTS.md`, and set `shared: true`
   in its YAML frontmatter. If `decisions.md` is missing, create it and its link under
   [shared decision log](context-routing.md#shared-decision-log).
5. Configure hooks with `agentctl apply`, stage the snapshot, and run `agentctl check --staged`
   plus manual review under [first publication checks](context-privacy-check.md#review-findings).
6. Commit, add the private remote, and push with authorization. Members join with
   `agentctl workspace join <id> <remote>`. If a push exposes a secret, rotate it first; the
   workspace owner then rewrites the exposed history, and each member re-clones.

## Join a shared workspace

1. Confirm the private remote URL with an owner, register locally with
   `agentctl workspace join <id> <remote>`, and attach code roots with
   `agentctl workspace link <id> <path>`.
2. Fill in grants (`push_context`, `issue_target`) in `$AGENT_HOME/workspaces.toml` if approved and
   set your handle in `USER.md`. Check `## People` and any `decisions.md`.
3. Run `agentctl apply` to configure global harnesses, workspace Git hooks (`hook.agentctl-*`
   config entries on Git >= 2.54 so existing repo hook managers coexist, or `$AGENT_HOME/hooks/` via
   repo-local `core.hooksPath` on older Git), and code-root links. On Git < 2.54, `apply` refuses
   to overwrite a foreign `core.hooksPath` unless `--force-hooks` is passed.
4. Run `agentctl check --all` in the clone to confirm the checkout is clean.
5. Inspect pending drift or tracking status with `agentctl diff` and `agentctl doctor`.
