# Changelog

## Unreleased

- Removed the `orbstack` skill. Agents already know the Docker and OrbStack commands it listed.

- Vendor PDFs, API specs and other outside documents have a set place: the project's `reference/sources/`, with a short page beside it. [`compound`](skills/compound/SKILL.md) saves them too.

- Added [`compound`](skills/compound/SKILL.md), which runs only by name or from `retro`. It turns what a chat learned into lasting workspace docs.

- Agents check workspace docs, past decisions and current code before answering questions about your systems.

- Agents keep fewer records. A new unshared workspace has no `decisions.md`. Lasting rules go in the
  file that owns them, and commit messages say why. Shared
  workspaces keep the log, and existing logs are kept. Agents save review and evidence files only
  when needed, and [`recall`](skills/recall/SKILL.md) can answer "what did we decide about X".

- The skills built on Cursor's pstack use version 0.15.51. `/statechart` can also draw Lean 4 proofs,
  and the eval playbook in `/pstack` has stricter rules for comparing two versions of a skill or
  prompt.

- The hook that protects uncommitted changes now also refuses `git worktree remove --force`,
  `git rm --force`, `git checkout-index --force` and `git read-tree --reset -u`. It also checks Git
  commands that `find` runs through `-exec` and similar options.

- The review limit counts every subagent when Antigravity starts several in one call. If one is over
  the limit, none of them start.

- The `review-of:` line in a review brief is read when it is indented, in a list or quote, bold or in
  backticks.

- `missions`, `first-principles` and `api-design` no longer send every investigation to subagents.
  They do so when the reading is large and splits well. Required subagents in a mission, such as the
  validators and readiness checks, still run.

- `catch-up`, `workstream-ledger`, `autoresearch` and the pull request layer page describe how short a
  summary should be instead of setting fixed word limits.

- `automation-memory`, `onboard-project`, `product-description`, `setup-environment` and `wiki` no
  longer load by themselves. Call them by name, such as `/wiki`. Guides that link to them still work.
  [Skills](docs/skills.md#when-a-skill-runs) now lists every skill that you must call by name.

- Agents now prefer a background subagent when you want to keep talking while a longer, well defined
  task runs. See [`delegated-execution`](skills/delegated-execution/SKILL.md).

- `show-me` loads its review and walkthrough rules only when it needs them, so a quick figure loads
  less text.

- The README has one prompt that your agent can follow to install agent-stuff. The new
  [install guide](docs/install.md) has the steps, what setup changes, and how to remove agent-stuff.

- The pull request layer page opens on a reading order and shows one layer at a time, with previous
  and next links and a mark for each section you have read. Diffs show the unchanged lines around each
  change and highlight the words that differ. The page fits phones, chat and wide windows. A section
  shows up to 300 changed lines instead of 80.

- The model policy uses Claude Opus 5.6 and Sonnet 5.6 instead of 5.5. Sonnet roles that relied on the
  default effort now name `high`, because Sonnet 5.6 starts at medium in T3 Code.

- A reviewer no longer needs a different model from the author. It is still a fresh agent that did not
  do the work. `missions` accepts one model for the worker, the validator and the helpers. See
  [Reviewer model](skills/delegated-execution/references/model-policy.md#reviewer-model).

- `agentctl doctor` now reports installed files that are missing, changed or unreadable, a lost record
  of installed files, a model policy that is not valid YAML, and an `agentctl` built from older Go
  code. Each finding names the repair. A session start warns when a main file or `agentctl` itself is
  missing. See [Health checks](docs/agentctl.md#health-checks).

  After you upgrade, run `agentctl apply`. The session start hook changed, so Codex skips it until you
  run `/hooks` and trust it again.

- `agentctl apply` writes the Cursor rule only when the Cursor folder exists.

- The resumption eval has four cases for the new review and decision rules, and `--self-test` checks
  their graders without a model. A run that reads the real agent home is discarded and tried again.
  See [Resumption gate](evals/resumption/README.md).

- The kind of work now decides [what gets a review](skills/references/artifact-review.md#what-gets-a-review).
  Plans, research, reports and chat answers get none unless you ask, or a step that is hard to undo
  depends on them. Code and published text still get a review before the commit.

- Agents no longer read the whole decision log when they start. They read the entry titles and
  [the decisions that affect the task](skills/references/context-routing.md#read-the-decision-log).

- `USER.md` is optional. "Make a note" creates it when it is missing.

- The [README](README.md) is now a short guide for a new user: install, first task, daily use. The
  details moved to [skills](docs/skills.md), [agentctl](docs/agentctl.md) and
  [workspaces](docs/workspaces.md). The repository checks moved to
  [Contributing](CONTRIBUTING.md#run-repository-checks).

- The two long shared guides are split by situation, so an agent loads only the part it needs. New
  guides: [artifact review](skills/references/artifact-review.md),
  [saving and resuming](skills/references/saving-and-resuming.md),
  [work records](skills/references/work-records.md) and
  [workspace setup](skills/references/workspace-setup.md). The rules did not change, and links to the
  moved sections now use the new files.

- `docs-review` and `wiki` follow the review round limit instead of allowing only one recheck.

- `missions` now asks for one approval of the whole plan instead of a confirmation at each planning
  phase. It still asks about open choices and before it uses a service that already exists.

- `define-goal` no longer waits for approval only because a change touches many files or packages.
  It still waits for API, schema, persisted format, external integration and `rpi` work.

- `commit` no longer asks for the commit SHA in the report.

- [Artifact review](skills/references/artifact-review.md#artifact-review) no longer allows a review
  limit in one step and only one recheck in the next. Rechecks follow the limit. The details of what
  `agentctl apply` links moved from the work lifecycle guide to
  [Linked code roots](docs/agentctl.md#linked-code-roots).

- The resumption eval gained four cases: a next slice the owner picks, work moved to a newer record,
  a withdrawn approval and a launch with no recorded result. Runs now go in parallel, set with
  `--jobs`. See [Resumption gate](evals/resumption/README.md).

- The shell hook for Claude Code, Codex and Antigravity now refuses Git commands that discard
  uncommitted changes, in every directory. It also looks through `timeout`, `nice`, `stdbuf`,
  `xargs` and `sudo`. A heredoc body is now inspected only when a shell reads it as its script, apart
  from command substitutions in an unquoted one. For `checkout` with one argument, the hook asks Git
  whether it names a commit or a tracked path. This also applies to the existing Git hook bypass rules. See
  [Discard guard](docs/agentctl.md#discard-guard).

- `agentctl check` now checks how changed work and project records relate. It reports bad or missing
  `related` and `supersedes` IDs, `supersedes` loops and duplicates, a `done` or `dropped` record
  without closure text, and a closed project with open work. See
  [Record checks](docs/agentctl.md#record-checks).

- `agentctl doctor` now warns when Codex skips an installed `agentctl` hook because it is untrusted,
  changed since it was trusted, or disabled. It asks the `codex` on `PATH` through
  `codex app-server`, starts it only in a Codex home that already records hook trust, and skips the
  check when Codex is not installed.

- Extended the review round limit to Codex and Antigravity. Codex checks T3 Code's `delegate_task`
  (`mcp__t3_code__delegate_task` and `mcp__t3_code_direct__delegate_task`). Antigravity checks
  `invoke_subagent` and T3 Code's `delegate_task` through `call_mcp_tool`, counting a subagent's
  calls against its root conversation. `agentctl apply` rewrites installed Codex and Antigravity
  entries with the old shell-only matchers. Codex `spawn_agent` stays unchecked because its hook
  payload carries the brief encrypted, and Antigravity warnings go to the hook log only.
  `hooks.pre_tool_on_failure = "block"` now fails closed only for shell calls. The 1 MiB input cap
  applies only to them and to input that does not parse. Stdin that does not end within 3 seconds
  gets the configured failure behavior. A workspace resolution error skips the review check instead
  of counting against the session. See [Review round limit](docs/agentctl.md#review-round-limit).

- Added a review round limit to the Claude Code `PreToolUse` hook. The managed matcher is now
  `Bash|Agent|mcp__t3-code__delegate_task`, and `agentctl apply` rewrites an installed entry with the
  old matcher. Review launches (role `review`, or a `review-of:` line) count per work item and
  artifact, or per session, with a ceiling of three rounds. Added `agentctl review grant`, `status`
  and `rev`. Errors fail open with a `systemMessage` warning, and a config load error now warns at
  Claude Code session start. See [Review round limit](docs/agentctl.md#review-round-limit).
  `evals/resumption/run.py` gained `--agentctl` to run with the hook installed.

- Keep review limits through compaction. [Artifact review](skills/references/artifact-review.md#artifact-review)
  now records `review round N of M` in the work record before each review launch, starts each review
  brief with a `review-of: <work-id> target=<artifact> rev=<revision>` line, and stops at the limit to
  ask the user. [Checkpoint before context is lost](skills/references/saving-and-resuming.md#checkpoint-before-context-is-lost)
  keeps active limits in the work record, [`recall`](skills/recall/SKILL.md) copies them into the
  working summary, and [review and fix](skills/delegated-execution/references/review-and-fix.md)
  checks the count before launch. The `SessionStart` reminder after `resume` or `compact` now says to
  reread active limits. Added [`evals/resumption/`](evals/resumption/README.md), a manual behaviour
  check with a stub `delegate_task` server.

- Fixed the `owner_thread` diagnostic in `agentctl check`: a v2 link is
  `t3-thread://v2/<environment>/<thread>`, not `<project>/<id>`. Added a shared fixture,
  [`internal/check/testdata/t3-thread-links.txt`](internal/check/testdata/t3-thread-links.txt), that
  every reader of thread links should agree with, and a test that runs the checker against it.

- Added the explicit-only [`reload`](skills/reload/SKILL.md) skill (`disable-model-invocation: true`
  and `agents/openai.yaml`) to re-read global rules, `USER.md`, model policy, workspace rules, and
  named or active skills from disk in an open thread without running `recall`.

- Separated `infra_error` from `model_fail` in `scripts/eval`: results are now `PASS`,
  `MODEL_FAIL`, or `INFRA_ERROR` (replacing `FAIL` and `BLOCKED`), a nonzero harness exit counts
  as `INFRA_ERROR`, and each run reports token usage (`n/a` when the harness emits none) plus a
  summary line. Added [`evals/README.md`](evals/README.md), which sets the result format for
  behavioural evals: pass rate beside token cost per reasoning effort tier.

- Hardened `agentctl` hooks and skill checks: added `hooks.pre_tool_on_failure = "open" | "block"`
  for fail-closed `PreToolUse` error handling (keeping `SessionStart` fail-open); added per-entry
  JSON-path hook diagnostics in `agentctl doctor` and safe refusal (`ActionConflict`) to overwrite
  malformed hook configs in `agentctl apply`; expanded `internal/check/secrets.go` (PGP private key
  blocks, `.NET` XML `<add>` tags, and additional secret keys); and wired `CheckSkills`
  (`agentctl check --skills` and `agentctl doctor`) to scan skill prompts and scripts for embedded
  secrets.

- Hardened review, security, and research skills: added fail-closed base-commit guideline fallback
  and untrusted-evidence/no-secret-echo rules to [`code-review`](skills/code-review/SKILL.md),
  [`defect-review`](skills/defect-review/SKILL.md), and
  [`security-review`](skills/security-review/SKILL.md) (plus narrow third-party fetches); added
  safe temp checkout flags, strict top-level JSON scorer validation, and shallow-clone merge-base
  checks to [`pr-risk-assessment`](skills/pr-risk-assessment/SKILL.md) and
  [`pull-request-layer-manifest`](skills/pull-request-layer-manifest/SKILL.md); added a
  check-unchanged-code-first rule to [`pr`](skills/pr/SKILL.md); expanded secret redaction in
  [`classify.py`](skills/learn-review-guidelines/scripts/classify.py) (PGP blocks, `.NET` XML
  `<add>` tags, and additional secret keys) with unit tests; added non-string YAML frontmatter
  tests in [`skills_test.go`](internal/check/skills_test.go); added anti-gaming baseline audits,
  holdout splits, headroom analysis, two-tier fail-fast screening, plateau pivoting, budget
  pre-flight checks, and ship-time default-branch confirmation to
  [`autoresearch`](skills/autoresearch/SKILL.md); and added proof-of-concept exploit replay
  verification to [`cve-remediation`](skills/cve-remediation/files/triage.md).

- Folded the 5 mission-internal sub-skills (`mission-planning`, `define-mission-skills`,
  `mission-worker-base`, `scrutiny-validator`, `user-testing-validator`) into
  [`skills/missions/references/`](skills/missions/SKILL.md) (updating
  [`mission-v1.ts`](skills/missions/runner/lib/mission-v1.ts) to pass direct guide paths) and
  switched 10 high-ceremony/scaffolding skills (`autoresearch`, `cve-remediation`,
  `install-code-review`, `install-triage`, `learn-review-guidelines`, `pr-risk-assessment`,
  `prepare-system-design-interview`, `readiness-fix`, `readiness-report`, `statechart`) to
  explicit-only (`disable-model-invocation: true` + `agents/openai.yaml`). Upgrade note: if you
  copied `skills/missions/runner/mission.ts` and its `lib/` folder into `~/.t3/workflows/` instead
  of symlinking them, replace both copies after `agentctl update` before starting or resuming a
  mission.

- Scoped the question-widget ban in [`decisions`](skills/decisions/SKILL.md) to judgment calls
  (deferring approvals and settings to [`AGENTS.md`](AGENTS.md)) and replaced the labeled form
  template in [`grill-for-unknowns`](skills/grill-for-unknowns/SKILL.md) with plain prose under
  `decisions`.

- Removed raw ` ```mermaid ` fence instructions and examples from
  [`catch-up`](skills/catch-up/SKILL.md), [`decisions`](skills/decisions/SKILL.md), and
  [`workstream-ledger`](skills/workstream-ledger/references/progress.md), routing diagrams through
  [`mermaid-png`](skills/mermaid-png/SKILL.md).

- Updated the global browser default in [`AGENTS.md`](AGENTS.md) and [`README.md`](README.md) to
  prefer the harness's built-in browser (`preview_*` in T3 Code) when available, using
  `agent-browser` only when asked or as fallback.

- Added opt-in `%% legend:` rendering to
  [`mermaid-png`](skills/mermaid-png/scripts/mermaid-png.mjs) (supporting `classDef`, built-in
  palette names, and raw CSS colors with multi-row wrapping across `.png` and `.html` output) and
  replaced the caption color-key rule in
  [`palette.md`](skills/mermaid-png/references/palette.md#legends) with four in-image legend rules.

- Simplified [`writing.md`](skills/references/writing.md) and
  [`agent-instructions.md`](skills/references/agent-instructions.md), retired the
  `technical-writing` wrapper along with `response-styles.md` and `historical-investigation.md`,
  and updated links across `AGENTS.md`, `README.md`, `bro`, `guide-me`, `lifecycle-phases.md`, and
  `context/templates/research.md` (routing history questions to [`why`](skills/why/SKILL.md)).

- Trimmed [`rpi`](skills/rpi/SKILL.md) overrides: upstream `workflow.md` now owns the four flows,
  downstream RPI documents link the saved `define-goal` contract instead of copying its items, and
  the redundant traceability, validation-plan, `guide-me`, and verification text is removed. Updated
  [`lifecycle-phases.md`](skills/references/lifecycle-phases.md) to match.

- Rewrote [`define-goal`](skills/define-goal/SKILL.md) and its
  [contract template](skills/define-goal/references/contract-template.md) around three rigor tiers
  (`Tiny`, `Standard`, `Bigger`), a `Passing looks like` preview with a one-image PNG rule
  (`Measured` or `Sketch`), and numbered `Done when`, `Still works`, and `Must not happen` items
  with inline checks, and updated cross-references in `rpi`, `onboard-project`, `grill-for-unknowns`,
  `lifecycle-phases`, `workspace-verification`, and `README.md`.

- Consolidated [`THIRD-PARTY.md`](THIRD-PARTY.md) into a short credits list of upstream authors
  and sources, removed inline adaptation and comparison notes from skill docs, `README.md`, and
  `ruff.toml`, kept all required `LICENSE` and `PELE-LICENSE` files intact, and ensured modified
  Apache-2.0 skill files (`agents-md`, `librarian`, and `update-changelog`) carry inline change
  notices.

- Added a pre-re-review rule in
  [`delegated-execution`](skills/delegated-execution/SKILL.md#review-and-recovery) to treat each
  review finding as a rule across every reader and writer of the same data, and confirm a small
  reproduction fails on the old code before re-review.

- Wrapped `statechart` and `technical-writing` from `cursor/plugins` as model-invocable skills
  with `agents/openai.yaml` (`allow_implicit_invocation: true`), updated `guide-me` and `README.md`
  references, and removed their stale external-skill allowlist entries and explicit-only notes.
  Before running `agentctl update`, back up or remove any previously installed standalone
  `statechart` and `technical-writing` directories from your agent home (for example with
  `npx skills remove -g statechart technical-writing`) so `agentctl` does not abort on unowned
  destination collisions.

- Enabled model invocation on `how`, `typescript-coding-standards`, `why`, and `write-design-doc` by
  removing `disable-model-invocation: true` and setting `allow_implicit_invocation: true` in
  `agents/openai.yaml` (adding a model trigger to `write-design-doc` and removing stale
  explicit-only notes from `coding-standards`, `typescript-coding-standards`, and
  `lifecycle-phases.md`).
- Added `disable-model-invocation: true` and `agents/openai.yaml`
  (`allow_implicit_invocation: false`) to `egm` and `visual-pr`.
- Replaced `rpi`'s description with a model trigger matching `AGENTS.md`.
- Updated `wrapped-skills.md` and `scripts/upstream-diff.py --check` to allow local invocation-policy
  overrides (`disable-model-invocation` and `policy.allow_implicit_invocation`) while keeping all
  other upstream frontmatter and `agents/openai.yaml` fields verbatim.

- Fixed [`pull-request-layer-manifest`](skills/pull-request-layer-manifest/scripts/render_layers.py)
  HTML layout to wrap long diff lines with an aligned `+/-` gutter, wrap long file paths inside
  padded `Where` and `File` table cells, and add even horizontal page padding across chat and
  standalone viewports.

- Added an intent-grouped 32-type Mermaid diagram decision index (omitting `info`) with verified
  Pele 1.13.0 headers and `flowchart` boundaries to
  [`mermaid-png`](skills/mermaid-png/SKILL.md#choose-a-diagram-type), and redirected Mermaid type
  selection from [`show-me`](skills/show-me/SKILL.md) to it.

- Fixed [`mermaid-png`](skills/mermaid-png/scripts/mermaid-png.mjs) colors for
  `color-mix(in srgb, ...)` cluster halos, SVG attribute scoping, and `.html` chart-label
  contrast in light and dark themes. Documented coloring syntax for all 32 Mermaid 12.1.0
  diagram types in [palette](skills/mermaid-png/references/palette.md) and noted 32 types plus
  `info` support in [`SKILL.md`](skills/mermaid-png/SKILL.md).

- Updated [`wiki`](skills/wiki/SKILL.md) to route diagrams through
  [`mermaid-png`](skills/mermaid-png/SKILL.md) with sibling `.mmd` and `.png` files under
  `assets/` (removing the stale pie-chart restriction), add a non-interactive destination fallback
  and non-wiki file protection guard, read tracked `HEAD` via `git show` instead of creating
  worktrees, keep `.wiki.git` as a publish-only Step 5 target, align parallel writers with
  [`delegated-execution`](skills/delegated-execution/SKILL.md), and fix fallback metadata and
  `index.md` checks.

- Gave [`mermaid-png`](skills/mermaid-png/SKILL.md) PNG output a calm light theme with
  muted chart series colors, and added a [palette](skills/mermaid-png/references/palette.md)
  of `classDef` classes for coloring diagrams by meaning.

- Replaced `ayo` with [`guide-me`](skills/guide-me/SKILL.md): added a read-only Ask default for setup
  and skill questions, added [`references/setup.md`](skills/guide-me/references/setup.md) for
  interactive `USER.md`, validated `model-policy.local.yaml`, and optional project onboarding setup,
  and preserved explicit-task routing and all existing playbooks.

- Added [`api-design`](skills/api-design/SKILL.md) and [`effect`](skills/effect/SKILL.md) (with all
  nine reference files, copied unchanged from Kit Langton's skills and verified against `skills.json`
  SHA-256 digests), routed Effect v4 guidance from
  [`typescript-coding-standards`](skills/typescript-coding-standards/SKILL.md) and
  [`coding-standards`](skills/coding-standards/SKILL.md) to [`effect`](skills/effect/SKILL.md),
  removed the nine replaced `skills/typescript-coding-standards/references/effect*.md` files, and
  preserved [Alchemy guidance](skills/typescript-coding-standards/references/effect-alchemy.md).

- Improved [`product-description`](skills/product-description/SKILL.md) with a mechanical
  entry-point coverage cross-check in Phase 0/1, structured `source_sha` and per-document
  `source_paths` tracking in `.product-description-meta.json`, and rename-safe delta-based
  incremental refresh that preserves unaffected docs, manual verification results, and stable
  checklist/triage IDs.

- Added the [`wiki`](skills/wiki/SKILL.md) skill (adapted from Factory's `wiki` skill) to generate
  and incrementally refresh codebase wikis pinned to a Git revision, with workspace/in-repo/custom
  destination choice, per-page `source_paths` and `skipped_directories` tracking in
  `.wiki-meta.json`, assembly verification, and `docs-review` gating.

- Fixed `agentctl` path and file preservation bugs: verify ancestor directories and target file
  types before deleting retired files in `agentctl update`, skip Git-tracked workspace skills and
  remove untracked markers safely in `apply` and `workspace unlink`, block symlinked
  `.agents`/`.claude` parent directories, escape Gitignore metacharacters in `.git/info/exclude`,
  and forward custom `--agent-home` in generated Git hooks.

- Added light and dark SVG diagrams for Missions Lifecycle (`docs/assets/missions-lifecycle-light.svg`
  and `docs/assets/missions-lifecycle-dark.svg`) and Review and Security Gates
  (`docs/assets/review-security-gates-light.svg` and
  `docs/assets/review-security-gates-dark.svg`), embedded under [Missions](docs/skills.md#missions) and
  [Review](docs/skills.md#review) in `README.md`.

- Added light and dark Software Factory Flows SVG diagrams under `docs/assets/` and a new
  [Software factory flows](docs/skills.md#software-factory-flows) section with a linked skill table in
  `README.md`.

- Added Antigravity delegation and model-policy support: documented Antigravity Orchestrator
  no-option rules, T3 vs docs default thinking behavior, and planner-model review pairing in
  [model policy](skills/delegated-execution/references/model-policy.md), added a direct Antigravity
  harness table to [delegation tools](skills/delegated-execution/references/tools.md), and added
  `direct.antigravity` role defaults to `model-policy.yaml`.

- Added Git >= 2.54 `hook.agentctl-*` config-hook support to `agentctl` (coexisting with repo hook
  managers, migrating off legacy `$AGENT_HOME/hooks` `core.hooksPath`, installing `post-checkout`
  auto-projection for new code-root worktrees, extending shell `PreToolUse` guards to `hook.*`,
  and checking enabled state in `agentctl doctor`) while keeping `core.hooksPath` shims on older Git.

- Added Antigravity agent hooks (`SessionStart` + shell `PreToolUse` via named key `agentctl` in
  `~/.gemini/config/hooks.json`) to `agentctl`, and Antigravity session discovery
  (`conversation_summaries.db` snapshots + `transcript.jsonl` metadata) to `scripts/find-sessions.py`.

- Fixed `agentctl` Antigravity skill reconciliation to preserve existing non-symlink
  installer-owned skill directories while continuing to report regular files and foreign
  symlinks as conflicts.

- Completed Slice 4 `agentctl` cutover: updated `AGENTS.md`, `README.md`, `CONTRIBUTING.md`,
  templates, skills, CI, and helper scripts (`scripts/check`, `scripts/check-markdown-links.py`,
  `scripts/eval`, and `tomllib`-based `scripts/find-sessions.py`) for `agentctl`, and removed
  retired scripts, `context/hooks/*`, and obsolete tests.

- Added `agentctl` Slice 3 workspace resolution, harness JSON hooks, and agent hooks (`agentctl resolve`, Claude `settings.json` / Codex `hooks.json` hook merging with `.agentctl.bak` backups and `doctor` checks, `<500 B` `SessionStart` capsules, and `PreToolUse` shell Git hook bypass blocking).

- Added `agentctl check` (Slice 2: `--staged`, `--push`, `--all`, `--skills [dir]`, and explicit
  paths with `--json`), batched `gitx.Snapshot` reading (`git cat-file --batch` / `--batch-check`),
  all seven checkers (`privacy`, `secrets`, `content`, `hygiene`, `frontmatter`, optional `format`,
  and `SkillTree` skill validation), `pre-commit` / `pre-push` Git hook enforcement, and `doctor`
  Check 4 workspace skill diagnostics.
- Added the `agentctl` Go CLI foundation (Slice 1: `setup`, `update`, `apply`, `diff`, `doctor`,
  `workspace`, and `hook git`) with strict `config.toml` and `workspaces.toml` loading, bare Git
  cache sync, tracked-repo side rules, and read-only health diagnostics. Removed the unused
  `updated:` field from [the workspace template](context/templates/workspace.md) and set the
  executable bit on `scripts/find-sessions.py`.
- Simplified `model-policy.yaml` and `delegated-execution`'s
  [model policy](skills/delegated-execution/references/model-policy.md) to ordered
  `provider/model[:level]` lists per role under `t3.roles` with a `max_thinking: high` cap. Dropped
  `t3.difficulties`, `t3.fallbacks`, `task-research`, and `task-implementation`, and added a role
  table to [delegated-execution](skills/delegated-execution/SKILL.md#choose-the-role).

- Added `scripts/link-workspace` (with `--check` and `--sync`) and `post-merge`, `post-checkout` and
  `post-rewrite` context hooks to link a workspace's shared `AGENTS.md`, `<id>-` skills and optional
  `notes/<id>/AGENTS.local.md` into its code root. Documented workspace instruction layout,
  precedence, approval rules and the sub-repository/worktree startup fallback in `context-routing`
  and `work-lifecycle`.
- Renamed the workspace index file from `workspaces/<id>/index.md` to `workspaces/<id>/AGENTS.md` in
  templates, skills, docs and scripts (`check-context-privacy.py` and `find-sessions.py`). Both
  scripts still read legacy `index.md` files during migration. Private root `context/index.md`, work
  record `index.md` and project `index.md` files keep their names.
- `pull-request-layer-manifest` links files and lines for pull requests on a GitHub Enterprise host.
  The renderer's new `--link-host` option names the host whose PR URLs get links; it defaults to
  `github.com`, and any other host still gets none.
- Agents no longer create a changelog in repositories that do not keep one. `update-changelog`
  stops and reports instead, and the post-landing changelog check skips those repositories.
- `workstream-ledger` follows Factory's original more closely. Unrelated work continues while a
  decision is pending, pilots can run before approval, and the agent writes `progress.json` itself
  or delegates it with the full format. The delivery reviewer comes from model policy, a runner
  takeover follows the shared resume rules, and the ledger no longer adds its own closure gate.
- `ketchup` now replies in the `catch-up` format and asks each waiting call as `decisions` says,
  one per message, instead of listing every call in one long reply.
- Added `catch-up`, `decisions` and `first-principles`, copied unchanged from Kit Langton's skills.
  Status replies from `next-action`, `recall` and `ayo` now follow `catch-up`. Questions to the user
  in AGENTS.md, `grill-for-unknowns` and `triage-work` now follow `decisions`, which asks in chat
  instead of a question widget. `grill-for-unknowns` sends apparent tool limits to
  `first-principles`.
- Judgment calls in `cve-remediation` triage, `readiness-fix`, `security-review`, `egm` and
  `autoresearch` proposals now follow `decisions`. Approvals and settings forms, such as mission
  and CVE approvals and install settings, keep the question popup so T3 shows the thread as waiting.
- Tightened `delegated-execution` after a prompt audit. Children now return deviation questions to
  their parent instead of asking the user, and only workers and long runs get the deviation policy.
  Agents choose whether a child inherits the parent's context or starts from a brief. The advisor
  runs a one-shot consultation when dialogue is unavailable, and review-and-fix reviewers use a
  different model. Removed fixed steps and model names that current models do not need.
- Added wrapped skills: a local skill that runs an upstream skill at a pinned revision with local
  overrides. `skills/references/upstream-pins.json` holds one revision per upstream repository, and
  `wrapped-skills.sh` extracts that revision into a read-only cache folder.
  `scripts/upstream-diff.py` shows what changed upstream before you bump a pin, and
  `validate-skills.py` checks that every wrapper's repository is pinned.
- Added `teach`, `how` and `why`, which wrap pstack's skills. `pstack` and `egm` now load upstream
  the same way, and `egm` uses a pinned revision instead of the latest commit.
- Made `rpi` and `visual-pr` wrapped skills and retired `skills/references/rpi-local.md`; its rules
  are now the wrappers' overrides. Remove the `npx`-installed `rpi` and `visual-pr` from your agent
  home after you update.
- Stopped writing "not independently reviewed" in commit messages and published artifacts. Agents
  now report it only in chat, the handback and local records.
- Added a `Principles` section to `coding-standards`: a named one-line summary of each shared
  reference, in the style of pstack's principle index.
- Added the mission run inputs `helperModel`, `reviewersPerMilestone` and `testersPerMilestone`.
  Planning asks you to confirm them. Each milestone now starts one reviewer and one tester by
  default, and one reviewer can cover several features. A new run needs `helperModel`.
- Fixed mission validators that handed off while their reviewers or testers still ran. A usage limit
  now stops the validator and asks you, with no model change.
- Moved the mission folder to `work/<id>/evidence/<YYYYMMDD>-mission/`; an older `work/<id>/mission/`
  folder still works. Run keys for the new folder use `<work-id>-<YYYYMMDD>`. The runner no longer
  saves absolute local paths in mission records. Keep the mission worktree on its branch.
- Raised the `mission` workflow to version 3. Finish or stop running missions before you install it.
- Renamed `define-outcome` to `define-goal`. After `./scripts/install --update`, merge the new
  `define-goal` trigger from the repository `AGENTS.md` into your installed `AGENTS.md`, and remove
  the old `skills/define-outcome` folder from your agent home.
- Made agents use `define-goal` when you ask to plan work or define a goal, and before changing
  files when no stated check proves the work is done. Exploration and trivial edits skip it.
- Added `Why`, `Non-goals` and `Constraints` to the `define-goal` contract and kept the solution
  out of it. Durable contracts require `Non-goals` and `Constraints`, and include `Why` when the
  request does not already say it. RPI PRDs carry non-goals and constraints in their Scope
  section.
- Added `simplify`, adapted from Factory: three reviewers, in parallel where the runtime allows,
  check a finished change for reuse, compatibility provenance and efficiency, then the agent fixes
  the verified issues. It runs only when you name it, and `ayo` routes cleanup requests to it. In
  Claude Code it replaces the bundled `/simplify`.
- Made `onboard-project` offer optional setup in one question after the baseline: a repository
  `AGENTS.md`, worktree setup, a verification skill, a workspace model policy, workspace memory and
  sharing.
- Added an optional security pass to automatic pull request review. It defaults to off.
- Defaulted automatic review to P0 through P2 and excluded generated, build, coverage and lock
  files. Configs without `min_priority` now drop P3 findings and keep findings that have no priority.
  Configs without `ignore_paths` now use the default skip list. Both filters are configurable.
  An enabled security pass still checks changed lockfiles.
- Pinned pull request review rules to the pull request's base commit.
- Allowed read-only review helpers in unattended pull request reviews.
- Limited CVE remediation to three assigned fix agents and queued additional tasks.
- Set mission workers to Sol medium and validators to Terra high by default. Missions still
  require distinct worker and validator models.
- Added the `review-recall` role (Terra high). Defect review's first-pass reviewers now use it instead of `review`.
- Reserved repository fixes for implementation workers during mission validation.
- Restored the recorded enabled state after updating a triage schedule.
- Required a configured status check before CVE remediation can automatically merge a low-severity fix.
