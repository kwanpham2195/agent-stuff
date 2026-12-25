---
name: wiki
description: "Generate or incrementally update comprehensive codebase documentation for a repository. Use when the user asks to create, build, or refresh a repository wiki mapping architecture, subsystems, features, and history."
disable-model-invocation: true
---

# Wiki generation

Use this skill for a developer-facing codebase map (architecture, subsystems, features, and history) pinned to a source revision. Use [product-description](../product-description/SKILL.md) for live-verified user-facing product behavior.

Read a repository, then produce a set of interconnected documentation pages that explain what the code does and how it fits together. The output is a directory of Markdown files with a `.wiki-meta.json` manifest at its root.

## Preflight: locate the repository and destination

**Locate the repository first.** Check that the current directory (or the repository path the user named) is inside a Git repository (`git rev-parse --show-toplevel`). If none is found, ask the user for the repository path. If the run is non-interactive and you cannot ask, stop and tell the user: "This command must be run from within a git repository or a folder that contains one."

Set `REPO_ROOT` to the repository root and `<repo>` to the repository name. Run every repository Git and survey command from `REPO_ROOT`.

**Resolve or choose the wiki destination (`WIKI_DIR`).** Check in order:

1. Use the destination path the user already named, if any.
2. Otherwise check for an existing wiki in the owning workspace's `knowledge/wiki/<repo>/` (resolve the workspace via [work records](../references/work-records.md#place-context-and-artifacts)) or in-repo `docs/wiki/`.
3. If an existing wiki exists in one location, reuse it when refreshing (or confirm reuse with the user). If wikis exist in multiple locations, ask which one is authoritative before writing.
4. On a first run (when no prior wiki exists and the user has not named a destination):
   - **Interactive runs:** Ask the user with the harness's question tool or [decisions](../decisions/SKILL.md), offering three choices:
     1. **Owning workspace `knowledge/wiki/<repo>/` (recommended, default):** Keeps generated docs in the workspace's private context repository outside the target repository's working tree. If no workspace owns the repository yet, fall back to option 2 or 3 unless the user asks to register a workspace first.
     2. **In-repo `docs/wiki/`:** Stores the wiki inside the target repository for team-shared documentation.
     3. **Custom path:** Another local directory the user names, such as a notes vault or standalone docs folder.
   - **Non-interactive runs:** Default to the owning workspace's `knowledge/wiki/<repo>/` when a workspace owns the repository. If no workspace owns the repository, stop and report that a destination is needed.

Do not point `WIKI_DIR` directly at a `<repo>.wiki.git` checkout, even if the user names one. Generate the wiki into a local directory first, then publish flattened pages and images to `<repo>.wiki.git` in Step 5 so nested subdirectories and `.wiki-meta.json` never pollute the GitHub Wiki checkout.

**Compute `WIKI_REL` when in-repo.** If `$WIKI_DIR` lives inside `REPO_ROOT`, record its repository-relative path as `WIKI_REL` (for example, `docs/wiki`) so Git pathspecs (`-- "$WIKI_REL"` and `":!$WIKI_REL"`) match cleanly.

**Pin the source revision up front.** Check `git status --short` (ignoring `$WIKI_REL` when in-repo) before capturing `SOURCE_COMMIT` and `SOURCE_BRANCH`:

1. If uncommitted source changes exist, tell the user before surveying. Either wait for them to commit or stash first, or read tracked source at `HEAD` with `git ls-tree -r --name-only "$SOURCE_COMMIT"` and `git show "$SOURCE_COMMIT:<path>"` once step 2 captures `SOURCE_COMMIT`. Never create a Git worktree yourself.
2. Once the working tree settles (or after choosing tracked-`HEAD` reads), capture the pinned snapshot in `REPO_ROOT`:

   ```bash
   SOURCE_COMMIT=$(git rev-parse HEAD)
   SOURCE_BRANCH=$(git rev-parse --abbrev-ref HEAD)
   ```

3. If `HEAD` changes before surveying starts (for example after committing dirty changes), re-pin `SOURCE_COMMIT` and `SOURCE_BRANCH` and restart revision-dependent checks from Step 0.

## 0. Resolve base wiki

Before generating a new wiki from scratch, check whether a previous wiki already exists. If it does and the codebase hasn't changed much, only regenerate the pages affected by recent changes (INCREMENTAL MODE). If the codebase has changed significantly or no previous wiki exists, generate the entire wiki from scratch (FULL MODE).

**Fetch the full git history first.** Computing the delta (B) and the `git log` and `git blame` content in Steps 2-3 all need commits older than HEAD. CI checkouts are often shallow: `actions/checkout` fetches only the latest commit unless the workflow sets `fetch-depth: 0`. Before anything else in this step, run:

```bash
if [ "$(git rev-parse --is-shallow-repository)" = "true" ]; then
  git fetch --unshallow origin
fi
```

Run it even when you expect FULL MODE. If the fetch fails, continue: B falls back to FULL MODE when the base commit is missing, and Step 5 reports the failure.

### A. Locate an existing base wiki

Check `$WIKI_DIR`:

1. **Existing wiki directory (`$WIKI_DIR`).** Check if `$WIKI_DIR` exists with all three conditions met:

   - The directory contains at least one `.md` file
   - A `.wiki-meta.json` file exists inside it
   - The `.wiki-meta.json` contains a non-empty `commitHash` field

   If all three conditions are met, use `$WIKI_DIR` as the base wiki. Read `commitHash` from `.wiki-meta.json`. This is the commit the wiki was last generated from.

   If `$WIKI_DIR` has `.md` files inside the target repository (such as `docs/wiki/`) but `.wiki-meta.json` is missing or has no `commitHash` (for example, the wiki was committed by hand), recover the base commit from git history:

   ```bash
   git log -1 --format=%H -- "$WIKI_REL"
   ```

   If this prints a commit:

   1. Use `$WIKI_DIR` as the base wiki and record that commit as a provisional fallback `commitHash`.
   2. Reconstruct provisional base metadata (`commitHash`, `$SOURCE_BRANCH` as `branch`, `pageOrder` listing every generated wiki `.md` file under `$WIKI_DIR` sorted by path, and `source_paths` seeded from existing "Key source files" tables and directory layouts where possible) in working state (in memory or a temporary file outside `$WIKI_DIR`). Do **not** write `.wiki-meta.json` inside `$WIKI_DIR` yet.
   3. Mark the run as fallback-unverified because that commit is the last commit touching the wiki rather than a verified generation commit, so the delta in B can undercount and is empty whenever that commit equals `$SOURCE_COMMIT`.

   Fallback-commit rules:

   - Treat an empty diff as **INCREMENTAL MODE, never SKIP**.
   - In Step 1, audit all existing pages against current source files at `$SOURCE_COMMIT` (or fall back to FULL MODE).
   - Write `.wiki-meta.json` with `$SOURCE_COMMIT` as a trusted `commitHash` only after Step 4 passes, so an interrupted run never leaves an unverified `commitHash` on disk.

   If `$WIKI_DIR` lives outside `REPO_ROOT` (such as workspace `knowledge/wiki/<repo>/` or a custom path) and `.wiki-meta.json` is missing or has no `commitHash`, or if `git log` prints nothing, proceed in **FULL MODE**.

   **Protect non-wiki files in `$WIKI_DIR`:** Before discarding or overwriting files in FULL MODE (or claiming `.md` files in `pageOrder`), check whether `$WIKI_DIR` holds files this skill did not generate, such as a shared notes vault or an existing `docs/` folder without `.wiki-meta.json`. If it does, write into a new subdirectory or ask the user before modifying existing files.

2. **No base wiki available.** If no existing wiki exists at `$WIKI_DIR`, proceed in **FULL MODE** (skip the rest of Step 0 and go directly to Step 1 with the standard full-generation flow).

### B. Compute delta

Once you have a base wiki and its `commitHash`, list changed files and count changed lines since the wiki was generated:

```bash
git diff --name-only <wikiCommit> "$SOURCE_COMMIT" -- . ':!*.lock' ':!package-lock.json' ':!*.generated.*'
git diff --shortstat <wikiCommit> "$SOURCE_COMMIT" -- . ':!*.lock' ':!package-lock.json' ':!*.generated.*'
```

When computing the delta:

- When `$WIKI_DIR` lives inside `REPO_ROOT`, append `":!$WIKI_REL"` (the repository-relative path, never an absolute path) to both commands so wiki-only edits do not inflate source churn.
- Determine whether anything changed from the filtered `--name-only` file list, so pure renames and binary updates with zero line insertions or deletions are never skipped.
- Use the sum of insertions and deletions from `--shortstat` only for the `> 10,000` changed lines full-regeneration threshold.

**Mode selection:**

| Delta result                                | Mode             | Action                                                                                           |
| ------------------------------------------- | ---------------- | ------------------------------------------------------------------------------------------------ |
| `git diff` command fails                    | FULL MODE        | Discard prior generated wiki files and generate from scratch (after checking for non-wiki files) |
| > 10,000 changed lines (`--shortstat`)      | FULL MODE        | Discard prior generated wiki files and generate from scratch (after checking for non-wiki files) |
| 0 changed files (`--name-only` is empty)    | SKIP             | Tell the user "Wiki is already up to date" and stop. Do not proceed to Steps 1-5                 |
| ≥ 1 changed file and ≤ 10,000 changed lines | INCREMENTAL MODE | Continue to Steps 1-3 using their incremental mode subsections                                   |

Delta selection rules:

- **SKIP requires verified metadata:** The SKIP row applies only when `.wiki-meta.json` recorded a trusted `commitHash` from a prior run.
- **Fallback audit:** When the commit came from the `git log` fallback in A.1, treat 0 changed files as INCREMENTAL MODE with a full-page audit, never SKIP.
- **Small breaking changes:** INCREMENTAL MODE checks per-page `source_paths` in `.wiki-meta.json`, so even small diffs refresh every affected page.

### C. Corner case handling

| Condition                                                                    | Action                                                                                                                                                                                                       |
| ---------------------------------------------------------------------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ |
| `git diff` fails (the commit no longer exists, or the history fetch failed)  | Fall back to FULL MODE; Step 5 reports the git error                                                                                                                                                         |
| In-repo `$WIKI_DIR` exists without `.wiki-meta.json` or without `commitHash` | Use `git log -1 --format=%H -- "$WIKI_REL"` as a fallback commit (INCREMENTAL MODE with full-page audit; hold provisional metadata out of `.wiki-meta.json` until Step 4 passes; never SKIP); else FULL MODE |
| External `$WIKI_DIR` exists without `.wiki-meta.json` or `commitHash`        | Check for non-wiki files first; write into a new subdirectory or ask before changing them, else run FULL MODE                                                                                                |
| `$WIKI_DIR` exists but has no `.md` files                                    | Treat as no base wiki and run FULL MODE                                                                                                                                                                      |
| Wiki was generated on a different branch                                     | Use `git merge-base <wikiCommit> "$SOURCE_COMMIT"` to find common ancestor, diff from there                                                                                                                  |
| 0 changed files on a recorded `commitHash`                                   | Tell the user "Wiki is already up to date" and skip generation                                                                                                                                               |

## 1. Survey the repository

Before writing anything, build a mental model of the codebase. The survey has two passes: a structural scan and a deep code scan.

If Preflight selected tracked-`HEAD` reads because the working tree has uncommitted source changes, list and read repository files via `git ls-tree -r --name-only "$SOURCE_COMMIT"` and `git show "$SOURCE_COMMIT:<path>"` instead of reading dirty working-tree files.

### Pass 1: Structural scan

Read these files (when they exist):

- `README.md`, `AGENTS.md`, `CONTRIBUTING.md` — project intent and conventions
- `package.json`, `Cargo.toml`, `go.mod`, `pyproject.toml` — dependencies and scripts
- `docs/` directory — existing documentation
- Entry points (`src/index.ts`, `main.go`, `app.py`, etc.) — how the application starts
- CI/CD config (`.github/workflows/`, `.gitlab-ci.yml`, `Jenkinsfile`, `azure-pipelines.yml`, etc.)
- Build tool config (`webpack.config.*`, `vite.config.*`, `Makefile`, `build/`, `Gulpfile.*`, etc.)
- Lint/quality config (`eslint.config.*`, custom lint plugins, `rustfmt.toml`, `.golangci.yml`, etc.)
- Directory listing of the project root and key subdirectories

Build a map of:

- **What the project does** — its purpose in one or two sentences
- **Major subsystems** — the main areas of the codebase (e.g., API layer, database models, CLI, frontend components)
- **Key data flows** — how data moves through the system (request → handler → database → response)
- **External dependencies** — databases, APIs, message queues, third-party services
- **Build and test commands** — how to build, test, and run the project

### Pass 2: Deep code scan

The structural scan catches what's visible from directory names and config files. The deep scan catches features, domains, and capabilities that are only visible in the code itself. Probe the codebase for signals that reveal topics the structural scan missed:

- Use `rg` to find feature flag names in constants files — each flag often represents a distinct capability worth documenting
- Scan frontend route definitions and page components — each route group is a user-facing feature
- Scan API endpoint groups — each controller or router file represents a domain area
- Look inside `src/features/`, `src/modules/`, `src/domains/`, or equivalent directories — the names and contents reveal product capabilities
- Scan for service classes, event handlers, and job/worker definitions — these reveal background systems
- Check for domain-specific directories that don't map to obvious top-level names

The goal is to discover the **complete list of topics** the wiki should cover. The structural scan gives you the skeleton; the deep scan fills in the muscle. A feature like "Analytics" might not have its own top-level directory but lives inside `src/features/analytics/` or is revealed by a set of feature flags and API endpoints.

### Exhaustive subsystem discovery

After both passes, walk every top-level source directory (and one level below) to check for subsystems you missed. For each directory that contains its own service, module, or feature, decide:

- **Tier 1** — core subsystems most contributors will encounter. Full dedicated page.
- **Tier 2** — important but specialized. Shorter dedicated page.
- **Tier 3** — niche or thin wrapper. A paragraph in an "Other subsystems" page with directory pointers.

Small repos may only need a few domain pages. Large repos should have as many as the codebase warrants. Do not cap arbitrarily — let the repo's actual structure determine coverage.

### Often-missed areas

After scanning the source tree, check for these commonly overlooked areas:

- **Custom lint/analysis rules** — plugins or config that enforce project-specific conventions
- **Automation workflows** — CI/CD, bots, scheduled jobs, code generation scripts
- **CLI or dev tools** — internal tools and repo helper directories such as `scripts`, `tools`, or `bin`
- **Test infrastructure** — custom test frameworks, fixtures, or automation harnesses beyond standard test runners
- **Multi-language components** — if the repo has code in a second language (e.g., Rust CLI in a TypeScript project), document it

If any of these are non-trivial, they deserve coverage — either as their own page or as a section in a related page.

### Survey output

At the end of the survey, produce a **survey context document** — a compact summary that will be shared with sub-agents. This document should include:

- **Repo summary** — 3-5 sentences: what the project is, its tech stack, and high-level structure
- **Architecture overview** — major components and how they connect
- **Discovered topics** — the complete list of features, systems, apps, packages, and primitives found during both scan passes
- **Key patterns** — coding conventions, error handling patterns, testing patterns
- **Glossary seeds** — project-specific terms encountered during the scan
- **Directory-to-purpose map** — which source directories map to which topics

### Coverage cross-check

Before moving to planning, reconcile two independent topic sources to ensure nothing is missed:

**Source A: Discovered topics.** The topics found during Pass 1 (structural scan) and Pass 2 (deep code scan). These include cross-cutting features that don't map to a single directory (e.g., "LLM integration" spanning multiple packages, "authentication" touching frontend, backend, and CLI).

**Source B: Directory enumeration.** For each lens that applies to the repo, run `ls` on the corresponding source directories and list every subdirectory:

- For apps: list every directory under `apps/` (or the repo's equivalent)
- For packages: list every workspace package directory
- For features: list every subdirectory under the feature directory (e.g., `src/features/`, `packages/frontend/src/features/`, or wherever the repo organizes features)
- For systems: list the top-level source directories that contain service or module code

**Reconciliation:** Merge both lists. For every item on either list, decide:

1. **Wiki page** — the item becomes a planned page (or section within a page), and its repository-root paths will be recorded in `source_paths` inside `.wiki-meta.json`
2. **Skip with reason** — the item is intentionally excluded, with a specific reason recorded in `skipped_directories` inside `.wiki-meta.json` (e.g., "empty directory — 0 source files", "deprecated — only test fixtures remain", "thin wrapper — covered in parent package page", "internal tooling — 3 files, not worth a standalone page")

The discovered topics catch things that directories miss (cross-cutting concerns, emergent patterns). The directory enumeration catches things that discovery misses (features the agent didn't encounter in the files it read). Together they produce comprehensive coverage.

Silent omissions are not acceptable. If a source directory exists with non-trivial code and has no wiki topic, that's a gap that must be justified with an explicit recorded reason.

### Incremental mode

When in incremental mode (Step 0 selected INCREMENTAL MODE), skip the full structural scan and deep code scan of the entire repo. Instead:

1. Run `git diff --name-status <wikiCommit> "$SOURCE_COMMIT"` and `git diff --stat <wikiCommit> "$SOURCE_COMMIT"` (appending `":!$WIKI_REL"` when `$WIKI_DIR` lives inside `REPO_ROOT`) to get changed, added, renamed, copied, and deleted paths
2. Map changed paths against per-page `source_paths` in `.wiki-meta.json` (or the provisional working metadata from Step 0.A.1) to identify every affected wiki page:
   - On rename (`R`) and copy (`C`) rows from `--name-status`, map both the old path and the new path (or run `git diff --no-renames --name-only <wikiCommit> "$SOURCE_COMMIT"`) so pages mapped to the old location also refresh.
   - If an existing wiki predates `source_paths`, inspect existing pages' "Key source files" tables and directory layouts to seed the mapping, then record `source_paths` during this run.
   - When running from a `git log` fallback commit (Step 0.A.1), the diff can be empty or incomplete, so audit all existing pages against current source files at `$SOURCE_COMMIT` (or fall back to FULL MODE) instead of assuming untouched pages are current.
3. Read affected existing wiki pages to understand the current structure and coverage
4. Survey only the changed directories and files in the codebase — read their source code to understand what changed
5. `ls` all top-level source directories and compare against existing wiki page coverage and `skipped_directories` to catch new subsystems the diff alone wouldn't surface
6. Check if any documented source paths (including paths recorded in `source_paths`) no longer exist — deleted subsystems or files that need their wiki pages removed or updated

**Output:** A scoped survey context that includes the diff summary, `source_paths` hit map, list of affected wiki pages, new areas needing pages, and areas needing page removal. This replaces the full survey context document in incremental mode.

## 2. Plan the table of contents

Design a page tree before writing any prose. The wiki has three tiers of content: always-present pages, organizational lenses, and conditional sections.

### Always-present pages

These pages appear in every wiki, in this order:

1. `overview/` — introductory material grouped under one section
   - `index.md` — project overview: what it does, who uses it, quick links
   - `architecture.md` — system architecture with rendered Mermaid diagrams (via [mermaid-png](../mermaid-png/SKILL.md))
   - `getting-started.md` — prerequisites, install, build, test, run
   - `glossary.md` — project-specific terms and domain vocabulary
2. `by-the-numbers.md` — codebase statistics snapshot (see below)
3. `lore.md` — timeline and history of the codebase (see below)
4. `how-to-contribute/` — how to work in this codebase
   - `index.md` — work pickup, PR process, review expectations, definition of done
   - `development-workflow.md` — branch, code, test, PR, merge cycle
   - `testing.md` — frameworks, patterns, how to run, mock, and cover
   - `debugging.md` — logs, common errors, troubleshooting runbook
   - `patterns-and-conventions.md` — error handling, coding style, cross-cutting concerns
   - `tooling.md` — build system, linters, code generators, CI tooling (if the repo's tooling is the product itself, promote this to a top-level section instead)

### By the numbers

A top-level `by-the-numbers.md` page that gives a quantitative snapshot of the codebase. Start the page with a "Data collected on [date]" note so readers know how current the numbers are.

Include these sections:

- **Size** — lines of code by language (with a rendered horizontal bar chart), total source files vs test files vs config files, package/module count for monorepos
- **Activity** — commits per week/month (recent trend), most actively changed files/directories in the last 90 days (churn hotspots)
- **Bot-attributed commits** — percentage of commits with bot co-authorship (e.g., `dependabot[bot]`, `github-actions[bot]`, `copilot[bot]`). This is a lower bound on AI-assisted or automated work since inline AI tools leave no trace in git history. Be transparent about what's counted.
- **Complexity** — average file size by directory, deepest import chains, number of exported symbols per package

Render charts with [mermaid-png](../mermaid-png/SKILL.md) (such as `xychart-beta` horizontal bar charts or `pie` charts for language breakdown, or other Mermaid chart types where a visual helps). Save each `.mmd` source and `.png` output under `assets/` beside `by-the-numbers.md`, embed the PNG with a relative link, and inspect it visually. Use tables for lists of files and directories.

**Never include individual contributor stats** (top committers, lines per person, leaderboards). The by-the-numbers page is about the codebase, not the people. Per-person metrics create toxic comparisons and don't belong in team documentation. The `maintainers.md` page handles ownership mapping separately.

**Inline stats in other pages:** In addition to this summary page, weave relevant stats into existing pages:

- Language breakdown in `architecture.md`
- Churn hotspots in `cleanup-opportunities/` (if that section exists)
- File counts, bus factor (unique committers), and test-to-code ratio per subsystem on each domain page
- Dependency counts in `reference/dependencies.md`

### Lore

A top-level `lore.md` page that tells the story of how the codebase evolved. This is a narrative history, not a technical reference. It answers "what happened here and when?"

**Boundaries with other sections:**

- `by-the-numbers.md` = current snapshot (what the codebase looks like today)
- `lore.md` = timeline and history (what changed and when)
- `fun-facts.md` = light trivia (easter eggs, amusing discoveries)
- `background/` = technical rationale (why decisions were made)

**Every event, era, and milestone must include a date or month** (e.g., "Mar 2023", "Q4 2024"). Derive dates from git commit timestamps, tag dates, and file creation dates. If an exact date isn't available, use the month of the earliest relevant commit.

Include these sections:

- **Eras** — group the codebase history into 3-8 major phases, each with a short narrative description and key event bullet points. Derive from git history: tag dates, large merge commits, contributor patterns, directory creation dates. Example: "The TypeScript Migration (Mar–Aug 2023): The entire backend was rewritten from JavaScript to TypeScript over 5 months..."
- **Longest-standing features** — code or subsystems that have survived the most refactors and are still actively used. Include when they were first introduced and how many changes they've weathered.
- **Deprecated features** — things that were built, used, and then removed or replaced. Identify from directory names, README mentions, obvious `@deprecated` annotations, and removed routes. What was the feature, when was it introduced, when was it deprecated, and what replaced it.
- **Major rewrites** — large changes that touched many files. What existed before, what replaced it, and when. Derive from git history (large PRs, branch names with "migration" or "rewrite").
- **Growth trajectory** — how the codebase expanded over time: when packages/apps were added, contributor growth signals from git log.

**Speculation:** When the "why" behind a change isn't clear from commits, use natural hedging language ("appears to have been", "likely replaced due to"). No special formatting for speculative content.

### Organizational lenses

Five lenses are available for organizing the codebase deep-dives. Use any combination based on what the repo actually contains. At least one lens is required. Most repos use 2-3. The **features** lens is strongly encouraged — it's the most intuitive entry point for new engineers ("what does this thing do?"). Even small repos typically have user-visible or developer-visible capabilities worth documenting. Only skip it if the repo is a single-purpose library with no distinct features.

| Concept                     | Default label   | Also called                                     | When to use                                                                 |
| --------------------------- | --------------- | ----------------------------------------------- | --------------------------------------------------------------------------- |
| Deployable units            | `applications/` | `services/`, `apps/`                            | Repo ships multiple distinct runtimes                                       |
| Internal building blocks    | `systems/`      | `services/`, `modules/`, `subsystems/`          | Architectural components that don't map to a single app or package          |
| Cross-cutting capabilities  | `features/`     | `capabilities/`, `workflows/`                   | User-visible or developer-visible things that span multiple systems         |
| Workspace packages          | `packages/`     | `libraries/`, `crates/`, `modules/`             | Monorepo with shared libraries worth documenting individually               |
| Foundational domain objects | `primitives/`   | `core-concepts/`, `domain-models/`, `entities/` | Types/concepts that appear across 3+ systems (e.g., session, user, message) |

**Choosing labels:** Mirror the repo's own vocabulary. If the repo has an `apps/` directory, call the section `apps/`, not `applications/`. If the repo calls things "services," use `services/`. The default labels are fallbacks for when the repo has no existing convention.

**Placement rules:**

- Place each concept where the repo's structure suggests it belongs. If agent logic lives in `packages/core`, document it under packages, not systems.
- The systems lens is for things that don't have a natural home in apps or packages — emergent architectural patterns, cross-package systems, infrastructure that spans multiple directories.
- Do not duplicate content across lenses. If something is documented under packages, the relevant app page should cross-link to it, not repeat it.

**Heuristics for identifying each lens:**

- If it has its own entry point and deployment, it's an **application**
- If it's a workspace package that other packages import, it's a **package**
- If it's a module with internal logic and clear boundaries that doesn't map to a single package, it's a **system**
- If it's a type or concept that appears in 3+ systems, it's a **primitive**
- If understanding it requires tracing through multiple systems or apps, it's a **feature**

### Conditional sections

Include these based on your judgment after surveying the repo. Skip any that don't apply.

- `api/` — if the repo exposes REST, GraphQL, WebSocket, or other APIs
- `deployment/` — if there's a non-trivial deployment process (CI/CD, environments, rollback, infrastructure)
- `security/` — if there are meaningful trust boundaries (auth, authorization, secrets, input validation)
- `background/` — if the repo has meaningful history (design decisions, pitfalls/danger zones, migration context)
- `how-to-monitor/` — if the repo runs as a service with logging, metrics, tracing, or alerting infrastructure
- `cleanup-opportunities/` — if the repo has dead code, accumulated TODOs/FIXMEs, oversized files, or outdated dependencies. Only include if there is actual content to report (see below)
- `fun-facts.md` — easter eggs, origin stories, oldest code, naming origins

### How to monitor

This conditional section documents how to see what the system is doing. Only generate it for repos that run as services with logging, metrics, or tracing infrastructure. Not applicable to libraries, CLI tools, or packages.

Sub-pages:

- `logging.md` — where logs go, how to query them, log levels and conventions, structured logging patterns, how to add new log statements
- `metrics.md` — what metrics are tracked, key SLIs/SLOs, available dashboards, how to add new metrics
- `tracing.md` — distributed tracing setup, how to trace a request end-to-end, span naming conventions, how to instrument new code paths
- `alerting.md` — what alerts exist, alert thresholds and rationale, escalation paths, known noisy alerts, how to add new alerts

Skip any sub-page the repo has no infrastructure for. If only one sub-page has content, collapse `how-to-monitor/` into a single `how-to-monitor.md` file instead of a directory.

### Cleanup opportunities

This conditional section surfaces actionable maintenance work. Only generate it if the scan finds meaningful content. Possible sub-pages:

- `dead-ends.md` — files, exports, or modules that nothing imports. The code equivalent of a ghost town.
- `todos-and-fixmes.md` — accumulated TODO, FIXME, and HACK comments with file locations. Include the oldest ones.
- `complexity-hotspots.md` — the largest source files, deepest nesting, or most complex functions. A gentle nudge toward refactoring.
- `dependency-freshness.md` — outdated or unmaintained dependencies. The oldest dependency still in use.

Skip any sub-page that has no findings. If only one sub-page has content, collapse `cleanup-opportunities/` into a single `cleanup-opportunities.md` file instead of a directory.

### Maintainers

Include a top-level `maintainers.md` page that maps subsystems to the people who know them. This page uses two data sources:

- **CODEOWNERS file** (if it exists) — official ownership assignments
- **Git blame / git log** — the 2-3 most recent or frequent committers per directory or subsystem

Present as a table:

```markdown
| Subsystem      | Official owners (CODEOWNERS) | Recent contributors (git history) | Last activity |
| -------------- | ---------------------------- | --------------------------------- | ------------- |
| Authentication | @alice                       | alice, bob                        | 2 weeks ago   |
| CLI            | @charlie, @dave              | charlie, eve                      | 3 days ago    |
```

If the repo has no CODEOWNERS file, omit that column and derive all data from git history. If the repo has very few contributors (e.g., a solo project), skip this page entirely.

### Per-page active contributors

Each domain page (apps, systems, features, packages, primitives) should include an "Active contributors" byline as the very first line after the page heading, before the Purpose section:

```markdown
# Authentication

Active contributors: alice, bob

## Purpose

...
```

Derive the names from CODEOWNERS (if available) merged with the top 2-3 recent committers from git blame for that subsystem's directory. Use first names or GitHub usernames, no @ symbols.

**Exclude bot accounts** from contributor lists — filter out usernames ending in `[bot]` (e.g., `dependabot[bot]`, `github-actions[bot]`, `renovate[bot]`). Bots are not people you'd reach out to with questions. This applies to both the per-page active contributors byline and the maintainers page.

**Use the default branch for contributor data.** When deriving contributors from git blame or git log, always query against the default branch (`main` or `dev`), not the current branch. Feature branches skew contributor data toward whoever is working on that branch. Use `git log origin/main -- <path>` or `git log origin/dev -- <path>` to get accurate contributor history.

### Bottom sections

These appear at the end of every wiki:

- `reference/` — configuration, data models, external dependencies
- `maintainers.md` — subsystem ownership table (conditional, skip for solo projects; always the very last page)

### Page ordering

The sidebar ordering is critical for navigation. Every page must appear in its defined position — do NOT group childless pages together at the top or bottom.

The full ordering in the wiki is:

1. overview/ (index, architecture, getting-started, glossary)
2. by-the-numbers.md (if present)
3. lore.md (if present)
4. fun-facts.md (if present)
5. how-to-contribute/
6. [organizational lenses, in whatever order makes sense]
7. [conditional sections: api, deployment, security, how-to-monitor, background, cleanup-opportunities]
8. reference/
9. maintainers.md (if applicable, always last)

**Ordering rules:**

- Each page stays in its defined position regardless of whether it has children. `by-the-numbers.md` appears after `overview/` even though it has no children, not at the top with other childless pages.
- The `pageOrder` array in `.wiki-meta.json` must exactly follow this ordering. It controls the navigation and sidebar display order.
- Within a lens section (e.g., `apps/`), order pages from most important to least important. The `index.md` is always first.
- Conditional sections appear in the order listed above (api → deployment → security → how-to-monitor → background → cleanup-opportunities), not alphabetically.

### Nesting rules

- Any page can expand into a directory with sub-pages, except the four pages inside `overview/` (`index.md`, `architecture.md`, `getting-started.md`, `glossary.md`) which are always single files
- Maximum depth: 2 levels from any lens root (e.g., `apps/cli.md` or `apps/cli/index.md` + `apps/cli/tui-rendering.md`). No deeper.
- Every content subdirectory (excluding the wiki root and `assets/` directories) must contain an `index.md`
- For large repos (50+ source directories or 10+ distinct subsystems), lean toward splitting pages rather than cramming. A 3000-word page covering an entire subsystem is less useful than three focused pages covering its distinct aspects. Critical sub-agents decide whether to create sub-pages based on what they find in the code.
- For small repos, default to single pages and only split when a topic has clearly distinct sub-areas
- Deployment and security start as single pages; expand to directories only if the repo has enough substance

### Naming rules

- Use lowercase filenames with hyphens: `getting-started.md`, not `GettingStarted.md`
- File names use lowercase with hyphens. No spaces, no uppercase.

### Page title rules

Page titles (the `# Heading` at the top of each `.md` file) should be concise noun phrases that match how the team refers to the thing. The section hierarchy already provides context, so titles should not repeat it.

- **Don't prepend directory paths.** Title is "CLI", not "apps/cli — CLI Architecture".
- **Don't append generic suffixes.** Title is "Apps", not "Apps Overview". Title is "Packages", not "Packages — Overview". The only exception is `overview/index.md` which may include the project name (e.g., `"<Project> overview"`).
- **Don't repeat the parent section name.** A page at `features/sessions.md` is titled "Sessions", not "Features — Sessions".
- **Match the team's vocabulary.** If the team calls it "the daemon", title is "Daemon", not "Background Service Process".
- **Keep it short.** Aim for 1-3 words. If a title needs more, the page probably covers too much and should be split.

### Incremental mode

When in incremental mode, start from the existing TOC (from the base wiki's `.wiki-meta.json` `pageOrder` or the provisional working metadata from Step 0.A.1) instead of designing the page tree from scratch. Only plan the changes:

- **Pages to update** — pages whose underlying source code changed (identified from `source_paths` and the scoped survey)
- **Pages to create** — new subsystems or features that were added since the last wiki generation and need new pages
- **Pages to remove** — subsystems that were deleted and whose wiki pages should be removed
- **Pages to keep unchanged** — pages whose source code did not change; preserve these verbatim from the base wiki without regenerating or rewording them

Special page rules:

- `by-the-numbers.md` should always be refreshed — it depends on git history and codebase stats which have changed since the last generation
- `lore.md` should only be refreshed if the delta is substantial enough to warrant new history entries. Use your judgment based on the nature of changes — a major rewrite or new subsystem warrants an update, minor bugfixes do not

## 3. Generate pages (with sub-agent delegation)

Page generation uses a top-level agent for orchestration and foundation pages, then delegates domain pages to sub-agents under [delegated-execution](../delegated-execution/SKILL.md) for depth and parallelism.

### Execution DAG

```text
1. SURVEY (top-level)
   Structural scan + deep code scan + coverage cross-check
   Produce: survey_context, source_paths seeds, skipped_directories
        │
        ▼
2. PLAN (top-level)
   Decide lens sections, list all pages, mark criticality
   Produce: page_plan (JSON with per-page briefs + source_paths)
        │
        ▼
3. FOUNDATION PAGES (top-level, sequential)
   Write: overview/*, how-to-contribute/patterns-and-conventions
   These establish shared vocabulary and conventions
        │
        ├────────────────────────────────────────┐
        ▼                                        ▼
4a. LENS PAGES (sub-agents, parallel)     4b. DATA PAGES (sub-agents, parallel)
    Critical pages: 1 agent each               by-the-numbers
    Normal pages: batched 3-5                  lore
    Read-only drafters return content,         fun-facts
    or isolated/serialized writers write
    assigned pages (+ assets/)
        │                                        │
        ├────────────────────────────────────────┘
        ▼
5. REMAINING PAGES (sub-agents, parallel)
   how-to-contribute/ (remaining pages)
   Conditional sections: api, deployment, security,
     how-to-monitor, background, cleanup-opportunities
   reference/ + maintainers.md
        │
        ▼
6. ASSEMBLY (top-level)
   Cross-link & source-path verification, .wiki-meta.json
        │
        ▼
7. REVIEW & PUBLISH
   Independent docs-review, commit (PR / GitHub Wiki only with approval)
```

### Planning and delegation

After the survey, the top-level agent produces a **page plan** — a structured list of every page the wiki will contain. For each page, the plan includes:

- **Path** — the file path (e.g., `apps/cli/index.md`)
- **Title** — the page heading
- **Criticality** — `critical` (gets a dedicated sub-agent) or `normal` (batched with related pages)
- **Content brief** — 2-3 sentences describing what the page should cover and what code paths to read
- **Relevant source paths** — specific files/directories the sub-agent should read (also recorded in `.wiki-meta.json` under `source_paths`)
- **Related pages** — titles, paths, and one-line summaries of other pages being written, so the agent knows what to link to instead of explaining

**Criticality guidelines:** Pages covering apps, packages, or features with large codebases, high churn, or central architectural roles are strong candidates for dedicated agents. Examples: a CLI with 50+ source files, a core library imported by most other packages, a feature that spans 5+ directories. The agent uses its judgment from the survey — these are guidelines, not hard rules.

**Depth guidelines for sub-agents:** A single page should not try to cover a complex subsystem end-to-end. Sub-agents should create sub-pages when:

- The subsystem has 3+ clearly distinct internal areas (e.g., a CLI has TUI rendering, exec mode, skills system, session management — each deserves its own page)
- A single page would exceed ~2000 words to cover the topic adequately
- The subsystem has multiple entry points or distinct user-facing modes

Examples of when to split:

- A CLI app with 50+ source files and 4000+ line entry points → sub-pages for each major subsystem (e.g., `cli/tui-rendering.md`, `cli/exec-mode.md`, `cli/skills.md`, `cli/session-management.md`)
- A backend with distinct API groups, auth system, and job runner → sub-pages for each
- A frontend package with 10+ feature modules → sub-pages for the most complex ones

Examples of when NOT to split:

- A utility package with 5 files and a single purpose → one page
- A simple microservice with one handler → one page
- A config or constants package → one page

### Foundation pages (sequential)

The top-level agent writes these pages sequentially before any sub-agents run:

1. `overview/index.md` — project overview
2. `overview/architecture.md` — system architecture with rendered Mermaid diagrams
3. `overview/getting-started.md` — prerequisites, install, build, test, run
4. `overview/glossary.md` — project-specific terms
5. `how-to-contribute/patterns-and-conventions.md` — coding patterns and conventions

These pages establish the shared vocabulary and architectural context that sub-agents reference. They must be complete before delegation begins.

### Lens and data pages (parallel)

Spawn sub-agents under [delegated-execution](../delegated-execution/SKILL.md#scope-and-ownership) in two parallel groups. Follow the single-writer rule from [delegation tools](../delegated-execution/references/tools.md) (keep one active writer per checkout, never create Git worktrees yourself):

- **Read-only parallel drafters (preferred):** Sub-agents read their assigned source paths (including read-only Git commands such as `git show`, `git ls-tree`, `git log`, and `git blame`) and return drafted Markdown pages, `.mmd` diagram sources, and exact `source_paths` to the top-level agent. The top-level agent writes all files into `$WIKI_DIR` and renders diagrams via `mermaid-png`.
- **Direct writers:**
  - When `$WIKI_DIR` lives outside `REPO_ROOT` (such as workspace `knowledge/wiki/<repo>/` or a custom path), a target-repo worktree does not isolate `$WIKI_DIR`. Keep direct writers serial (one active writer at a time) and disallow Git commands that modify repository state.
  - When `$WIKI_DIR` lives inside `REPO_ROOT` (such as `docs/wiki/`), either serialize direct writers or isolate parallel writers with the harness's built-in isolation (`isolation: "worktree"` in T3 Code, `Workspace: "share"` or `"branch"` in Antigravity). Give each writer disjoint page and `assets/` paths. In T3 worktree isolation, let the child commit on its worktree branch and return its branch and head SHA for the parent to review and integrate per [delegation tools](../delegated-execution/references/tools.md).

**4a. Lens pages** — all organizational lens pages (apps, systems, features, packages, primitives):

- **Critical pages** get a dedicated sub-agent each. The sub-agent reads the relevant code, writes the page, and autonomously decides whether sub-pages are warranted. If a topic has clearly distinct sub-areas, the agent creates sub-pages (capped at 2 levels: `section/page.md`). The top-level agent does NOT pre-plan sub-pages for critical pages — the sub-agent explores and decides.
- **Normal pages** are batched 3-5 per sub-agent, grouped by relatedness (e.g., 3 small packages together, or 2 related features). Batched pages are typically single files without sub-pages.

**4b. Data pages** — run in parallel with lens pages since they only need git history and source file structure:

- `by-the-numbers.md`
- `lore.md`
- `fun-facts.md`

### Remaining pages (parallel)

After all lens pages complete, spawn sub-agents for:

- `how-to-contribute/` remaining pages (development-workflow, testing, debugging, tooling) as one batch
- Each conditional section as its own sub-agent or small batch: api, deployment, security, how-to-monitor, background, cleanup-opportunities
- `reference/` + `maintainers.md` as one batch

These pages can now cross-reference lens pages since they're complete.

### Sub-agent prompt template

Every sub-agent receives a prompt with this structure:

```text
You are writing wiki page(s) for [repo].

## Shared Context
[The survey_context document from Step 1 — compact repo overview,
architecture, key patterns, glossary terms. Same for all agents.]

## Your Assignment
Pages: [list of pages this agent is responsible for]
Criticality: [critical or normal]
Source mode: [working tree | tracked HEAD via git show <SOURCE_COMMIT>:<path> and git ls-tree]
Content brief: [2-3 sentences per page describing what to cover]
Relevant source paths: [specific files/directories to read]

## Related Pages (link to these, don't duplicate their content)
- apps/cli (apps/cli/index.md): "CLI architecture, entry points, and TUI rendering"
- features/llm-integration (features/llm-integration.md): "LLM provider abstraction and streaming"
- ...

## Rules
- Follow the page template (sections 3a-3f in the wiki skill)
- Maximum nesting: 2 levels (section/page.md)
- For critical pages: explore the code and create sub-pages if the topic
  has clearly distinct sub-areas. Write both the index.md and sub-pages.
- For normal pages: write single-file pages unless complexity demands splitting
- Draft Mermaid diagrams as .mmd sources for mermaid-png when they clarify
  data flows or component relationships (render to assets/<name>.png and
  visually inspect when writing directly, or return the .mmd source and
  target asset filename when read-only; never embed raw mermaid blocks)
- Cross-link to related pages listed above instead of re-explaining their topics
- Read-only Git commands (git show, git ls-tree, git log, git blame) are allowed; do not run Git commands that modify repository state unless you are an isolated in-repo worktree writer committing your own branch per delegation tools
- [Return drafted Markdown, .mmd diagram sources, and source_paths to the parent | Write only your assigned paths under WIKI_DIR]
- Return the exact repository-root source_paths (directories or files) covered by each page
```

The **shared context** is the same for all agents — the compact survey document. The **per-page brief** is tailored by the top-level agent during planning. This ensures no sub-agent re-discovers what the survey already found, and no sub-agent explains what another page covers.

For each page:

### 3a. Read the relevant code

Open and read the actual source files for the section you are writing (at `$SOURCE_COMMIT` via `git show "$SOURCE_COMMIT:<path>"` when using tracked-`HEAD` reads). Do not guess or hallucinate file contents. If a file is too large, read the parts that matter for the current section.

### 3b. Write prose

Explain what the code does in plain language. Start with the high-level purpose, then drill into specifics. Every claim should be traceable to a specific file or function.

Each domain page should include these sections (skip any that don't apply to the subsystem):

0. **Active contributors** — a one-line byline immediately after the heading (see "Per-page active contributors" in Section 2)
1. **Purpose** — what this subsystem does, in 2-3 sentences
2. **Directory layout** — a file tree showing the key files and folders
3. **Key abstractions** — a table of the most important types (classes, interfaces, traits, structs, functions) with their file path and a one-line description
4. **How it works** — the main data/control flow, with a rendered diagram (via [mermaid-png](../mermaid-png/SKILL.md)) if it involves 3+ components
5. **Integration points** — how this subsystem connects to others (what it imports, what calls it, what events it emits/listens to)
6. **Entry points for modification** — 2-3 sentences telling a developer where to start if they need to change or extend this subsystem

Let the complexity of the subsystem determine how long the page is. A thin wrapper might only need sections 1, 3, and 5. A complex subsystem might need all six with multiple diagrams.

### 3c. Add rendered Mermaid diagrams

Route every diagram in the wiki through [mermaid-png](../mermaid-png/SKILL.md). Never leave raw ` ```mermaid ` code blocks in final wiki Markdown pages.

Use diagrams to illustrate:

- **Architecture** — system components and how they connect (`graph TD` or `graph LR`)
- **Data flows** — request lifecycle, event pipelines, processing stages (`sequenceDiagram` or `graph LR`)
- **State machines** — authentication flows, order states, build pipelines (`stateDiagram-v2`)

Diagram guidelines:

- Keep diagrams focused (5 to 15 nodes maximum). Split larger diagrams into multiple smaller ones.
- Label edges with the action or data being passed, and use subgraphs to group related components.
- When color by meaning helps show the main path, failures, or owners, use the classes from [the palette](../mermaid-png/references/palette.md) (at most 5 classes per figure).
- Save each diagram's `.mmd` source and rendered `.png` inside an `assets/` folder beside the Markdown page that embeds it (for example, `overview/assets/architecture.mmd` and `overview/assets/architecture.png`), and link to the PNG with a relative path.
- Open and visually inspect every rendered PNG before finishing. Fix clipped labels, crossed lines, or cramped layouts in the `.mmd` source and re-render.
- If rendering still fails after fixing the source, follow [mermaid-png](../mermaid-png/SKILL.md#when-it-fails) and use a plain-text view from [show-me](../show-me/SKILL.md) instead of raw Mermaid text.

Example (`overview/assets/request-flow.mmd`, rendered and embedded in `overview/architecture.md`):

```text
graph LR
    Client -->|HTTP request| APIGateway
    APIGateway -->|validate + route| Handler
    Handler -->|query| Database
    Database -->|rows| Handler
    Handler -->|JSON response| Client
```

Render with `mermaid-png`:

```sh
mermaid-png overview/assets/request-flow.mmd overview/assets/request-flow.png
```

Embed in Markdown:

```markdown
![Request flow](assets/request-flow.png)
```

Do not use Mermaid for simple relationships that a sentence can explain. A diagram should earn its place by showing something that is hard to describe in words.

### 3d. Add file references

Each domain page must include a **"Key source files"** table listing the most important files for that subsystem:

```markdown
| File                        | Purpose                                        |
| --------------------------- | ---------------------------------------------- |
| `src/auth/middleware.ts`    | Validates JWT tokens, attaches user to request |
| `src/auth/token-service.ts` | Token creation, refresh, and revocation        |
```

The table should cover whatever files are important — don't pad it with trivial files and don't skip files just because there are few.

Reference every file you mention in prose. When mentioning a class, interface, function, or type, include its file path in backticks on first mention. Always use the **full path from the repository root** (e.g., `apps/backend/src/auth/middleware.ts`, not just `middleware.ts`). Readers should be able to go from the documentation to the code in one step.

### 3e. Cross-link pages

Link between pages using relative markdown links:

```markdown
For details on how the auth middleware integrates with the API layer,
see [API authentication](../api/authentication.md).
```

Each page should link to at least one other page. The reader should be able to navigate the wiki without using the sidebar.

### 3f. Fun facts content

The `fun-facts.md` page is optional but encouraged. Pick the 3-5 most interesting topics for the specific repo from this list:

- **Oldest surviving code** — find the oldest file or function via git blame. How old is it? Has it changed much?
- **Dependency archaeology** — the oldest dependency still in use, or the one with the most major version bumps
- **Naming origins** — why is the project or its internal tools named what they are? Engineers name things weirdly and there's usually a story
- **TODO/FIXME count** — how many TODO/FIXME/HACK comments exist? What's the oldest one?
- **The longest file** — which source file has the most lines? A gentle call-out that doubles as a refactoring hint

Do not force all of these into every wiki. Pick only the ones where the repo has something genuinely interesting to say. If nothing stands out, skip fun-facts entirely.

### Incremental mode

When in incremental mode, capture a baseline SHA-256 checksum manifest (`shasum -a 256` stored outside `$WIKI_DIR`) or read-only baseline copy of existing `.md` files and `assets/` files before modifying anything, then update `$WIKI_DIR` using a copy-and-update strategy instead of generating all pages from scratch:

1. **Preserve unaffected pages verbatim.** Keep unchanged pages and their referenced `assets/` files byte-for-byte identical to the baseline copy — do not regenerate, reformat, or reword them.
2. **Delegate sub-agents only for pages that need updating or creating.** Sub-agents receive the same shared context plus the scoped survey context from Step 1 plus the existing page content they are updating (so they can preserve structure and only modify what changed).
3. **Remove obsolete pages and orphaned assets.** Delete pages that Step 2 marked for removal, delete any unreferenced `assets/` files (`.png` and `.mmd`) that belonged only to those pages, and prune stale inbound links from affected pages.
4. **Prepare updated metadata in working state.** Update `pageOrder`, `source_paths`, and `skipped_directories` in working state so Step 4 writes `.wiki-meta.json` inside `$WIKI_DIR` only after assembly verification passes.

### Optional media

This skill omits automated QA screenshot capture and automated overview video generation. Use [product-description](../product-description/SKILL.md) when live user-surface screenshots or verification checklists are needed. If the user explicitly asks for an animated walkthrough or overview video, use [visual-explainer](../visual-explainer/SKILL.md).

## 4. Assemble, verify, and write the meta file

### Assembly verification

Before writing final metadata or invoking review, run these checks across `$WIKI_DIR`:

1. **Links, images, and diagrams:** Verify every internal relative Markdown link (and heading anchor, when present) and every relative image link (`assets/*.png` plus its sibling `.mmd` source) resolves, confirm every page links to at least one other page, verify every diagram PNG was visually inspected, and confirm no raw ` ```mermaid ` code blocks remain in generated `.md` pages.
2. **Source paths:** Verify every inline-code repository-root file path in prose and "Key source files" tables exists in `REPO_ROOT` at `$SOURCE_COMMIT` (unless explicitly marked as missing or removed in history).
3. **Structure and size:** Verify every content subdirectory (excluding the wiki root and `assets/` directories) contains an `index.md`, every `.md` file starts with a level-1 `# Title`, tree depth is at most 2 levels from any lens root, each page is under 500KB, and total page count is at most 200.
4. **Coverage reconciliation:** Verify every non-trivial source directory discovered in Step 1 appears either under `source_paths` for at least one wiki page or under `skipped_directories` with an explicit reason.
5. **Incremental preservation:** In incremental mode, verify every unaffected page (and its `assets/` files) matches its pre-run SHA-256 baseline (or read-only baseline copy) captured in Step 3 byte-for-byte, regardless of Git staging or tracking status.

### Write `.wiki-meta.json`

After verifying all pages, create or update `.wiki-meta.json` in `$WIKI_DIR`. The `pageOrder` array is critical — it controls sidebar and navigation order, and `source_paths` and `skipped_directories` drive future incremental refreshes.

Confirm that `REPO_ROOT` still matches the pinned `$SOURCE_COMMIT` before recording `$SOURCE_COMMIT` as `commitHash` and `$SOURCE_BRANCH` as `branch`:

```bash
test "$(git rev-parse HEAD)" = "$SOURCE_COMMIT"
```

If `HEAD` moved during generation, resolve the mismatch before writing `.wiki-meta.json`.

Schema:

```json
{
  "generatedAt": "2025-01-15T10:30:00Z",
  "commitHash": "abc123def456",
  "branch": "main",
  "pageCount": 49,
  "topLevelSections": [
    "overview",
    "by-the-numbers",
    "lore",
    "fun-facts",
    "how-to-contribute",
    "apps",
    "systems",
    "features",
    "packages",
    "primitives",
    "api",
    "deployment",
    "security",
    "how-to-monitor",
    "background",
    "cleanup-opportunities",
    "reference",
    "maintainers"
  ],
  "pageOrder": [
    "overview/index.md",
    "overview/architecture.md",
    "overview/getting-started.md",
    "overview/glossary.md",
    "by-the-numbers.md",
    "lore.md",
    "fun-facts.md",
    "how-to-contribute/index.md",
    "how-to-contribute/development-workflow.md",
    "how-to-contribute/testing.md",
    "how-to-contribute/debugging.md",
    "how-to-contribute/patterns-and-conventions.md",
    "how-to-contribute/tooling.md",
    "apps/index.md",
    "apps/cli/index.md",
    "apps/cli/command-structure.md",
    "apps/cli/tui-rendering.md",
    "apps/daemon.md",
    "systems/index.md",
    "systems/auth.md",
    "features/index.md",
    "features/wiki-generation.md",
    "packages/index.md",
    "packages/common.md",
    "primitives/index.md",
    "primitives/session.md",
    "api/index.md",
    "api/rest-endpoints.md",
    "deployment.md",
    "security.md",
    "how-to-monitor/index.md",
    "how-to-monitor/logging.md",
    "how-to-monitor/metrics.md",
    "how-to-monitor/tracing.md",
    "how-to-monitor/alerting.md",
    "background/index.md",
    "background/design-decisions.md",
    "background/pitfalls.md",
    "background/migration-context.md",
    "cleanup-opportunities/index.md",
    "cleanup-opportunities/dead-ends.md",
    "cleanup-opportunities/todos-and-fixmes.md",
    "cleanup-opportunities/complexity-hotspots.md",
    "cleanup-opportunities/dependency-freshness.md",
    "reference/index.md",
    "reference/configuration.md",
    "reference/data-models.md",
    "reference/dependencies.md",
    "maintainers.md"
  ],
  "source_paths": {
    "apps/cli/index.md": ["apps/cli/cmd", "apps/cli/main.go"],
    "systems/auth.md": ["internal/auth"],
    "features/wiki-generation.md": ["internal/wiki", "apps/cli/wiki.go"]
  },
  "skipped_directories": {
    "test/fixtures": "test fixtures only — zero production source files"
  }
}
```

The example above is abbreviated. In practice, set `pageCount` to the exact length of `pageOrder` (matching every generated wiki `.md` file in `$WIKI_DIR` after keeping non-wiki files separate per Step 0.A), list every generated wiki `.md` file in `pageOrder`, map every source-backed page in `source_paths`, and record every intentionally excluded non-trivial directory with its reason in `skipped_directories`. The `pageOrder` sequence must match Section 2: overview → by-the-numbers → lore → fun-facts → how-to-contribute → lenses → conditional → reference → maintainers.

## 5. Review and publish

### Independent docs-review

Run [docs-review](../docs-review/SKILL.md) before committing generated or updated wiki pages. Use a fresh read-only reviewer that did not write the pages, fix accepted findings, re-verify affected links and `source_paths`, and recheck substantive edits within the round limit in [artifact review](../references/artifact-review.md#artifact-review).

### Commit and publication rules

This skill does not auto-publish or upload headlessly. Follow [commit](../commit/SKILL.md), [pr](../pr/SKILL.md), and standard repository approval rules based on `$WIKI_DIR`:

- **Owning workspace (`knowledge/wiki/<repo>/`):**
  - Once assembly checks and `docs-review` pass, commit locally in the workspace context repository under [commit](../commit/SKILL.md) and link the wiki from `## Knowledge` in the workspace `AGENTS.md`.
  - If a large initial wiki exceeds the workspace's new-file limit per commit, pass `CONTEXT_ALLOW_MANY_FILES=1` when authorized or commit in clean batches.
  - Push only when asked or covered by a standing `push_context` grant.
- **In-repo (`docs/wiki/`):**
  - Leave files ready or commit locally only when authorized for that repository.
  - Push or open a pull request under [pr](../pr/SKILL.md) only when explicitly asked.
- **Custom path or GitHub Wiki (`<repo>.wiki.git`):**
  - Generate into a local `$WIKI_DIR` first and ask before pushing anywhere.
  - When the user explicitly asks to publish `$WIKI_DIR` to a GitHub Wiki (`<repo>.wiki.git`), run these steps into the separate `.wiki.git` checkout:
    1. Confirm the GitHub Wiki tab already has at least one initialized page.
    2. Flatten nested page paths with `--` separators (excluding `.wiki-meta.json`) and rewrite internal relative page links to flattened page names.
    3. Copy rendered `.png` diagrams into an `assets/` folder in the wiki checkout (disambiguated if needed so files from different sections do not collide) and rewrite relative image links to match.
    4. Generate `_Sidebar.md` from `pageOrder`.
    5. Push to `<repo>.wiki.git` only with explicit user approval.

### Final report

In your final report, state:

- Destination path (`$WIKI_DIR`) and mode (`FULL`, `INCREMENTAL`, or `SKIP`)
- Target repository `commitHash` and branch
- Page counts: created, updated, removed, and preserved unchanged (plus total pages)
- Number of skipped directories recorded in `skipped_directories`
- Assembly verification and `docs-review` outcomes, plus commit status
- Any warnings collected along the way (for example, shallow-unshallow failure or fallback from missing `.wiki-meta.json`)

## Content principles

Apply [reviewable writing](../references/writing.md) alongside these codebase-wiki principles:

### Progressive disclosure

Start every page with a 1–3 sentence summary of what the page covers. Follow with an overview section that explains the main concepts. Put implementation details, edge cases, and configuration options later in the page.

A reader skimming the first paragraph of each page should get a useful overview of the entire system.

### Page size limit

Keep individual pages under 500KB. If a page approaches this limit, split it into sub-pages. For example, a large API reference page could become a directory with one page per endpoint group.

### Human writing rules

Write documentation that reads like a person wrote it. Technical docs are especially prone to AI-sounding patterns because the subject matter is dry. Fight that tendency.

**Specific rules to follow:**

1. **Cut inflated significance.** Do not write "serves as a testament to," "pivotal role in the evolving landscape," "setting the stage for," or "underscores the importance of." Just state what the thing does.

   Bad: "The authentication module serves as a critical pillar in the application's security landscape."
   Good: "The authentication module validates JWT tokens and attaches user context to requests."

2. **Cut promotional language.** Do not write "boasts," "vibrant," "rich," "profound," "showcasing," "exemplifies," "commitment to," "groundbreaking," "renowned," or "breathtaking." Technical docs describe; they do not sell.

   Bad: "The codebase boasts a rich set of vibrant utilities that showcase the team's commitment to developer experience."
   Good: "The `utils/` directory has helpers for string formatting, date parsing, and retry logic."

3. **Kill superficial -ing analyses.** Do not tack "highlighting," "ensuring," "reflecting," "symbolizing," "showcasing," or "contributing to" onto sentences to add fake depth.

   Bad: "The service processes events asynchronously, ensuring scalability while highlighting the system's robust architecture."
   Good: "The service processes events asynchronously. It pulls from an SQS queue and can handle ~500 events/second per instance."

4. **Avoid AI vocabulary words.** These words appear far more often in AI-generated text: additionally, crucial, delve, emphasizing, enduring, enhance, fostering, garner, interplay, intricate/intricacies, landscape (abstract), pivotal, showcase, tapestry (abstract), testament, underscore (verb), vibrant. Replace them with plainer alternatives.

5. **Skip the rule of three.** Do not force ideas into groups of three to sound comprehensive (e.g., "innovation, inspiration, and industry insights"). If there are two things, list two. If there are four, list four.

6. **Do not use copula avoidance.** Write "X is Y" or "X has Y" instead of "X serves as Y," "X stands as Y," "X represents Y," "X boasts Y," "X features Y," or "X offers Y."

   Bad: "The config module serves as the central hub for environment variable management."
   Good: "The config module reads environment variables and exports typed constants."

7. **Do not use negative parallelisms.** Avoid "It's not just X, it's Y" and "Not only X but Y" constructions.

8. **Use sentence case in headings.** Write "Getting started with authentication," not "Getting Started With Authentication."

9. **Cut filler phrases.** Replace "in order to" with "to," "due to the fact that" with "because," "it is important to note that" with nothing (just state the fact).

10. **Be specific, not vague.** Replace "industry experts believe" with a concrete reference. Replace "several components" with the actual component names. Replace "various configurations" with the actual config options.

11. **Avoid em dash overuse.** Use commas or periods instead of em dashes (—) in most cases. One em dash per page is fine; three or more is a pattern.

12. **Do not use chatbot artifacts.** Never write "I hope this helps," "Let me know if," "Here is an overview of," "Certainly!", or "Great question!" These are conversation patterns, not documentation.

### Concrete file references

Every factual claim about the code should point to the source file. Do not say "the system handles authentication" without saying where. Do not say "the database schema includes a users table" without pointing to the migration or model file.

When mentioning source files in inline code (backticks), always use the **full path from the repository root**. Using just the filename creates ambiguity and broken source links.

- Good: `apps/backend/src/app/api/v0/wiki/route.ts`
- Good: `.github/workflows/release-cut.yml`
- Bad: `route.ts` (ambiguous)
- Bad: `release-cut.yml` (missing directory path)

If you cannot find the file that implements something, say so: "The retry logic is referenced in `config.ts` but the implementation was not found in the current codebase."

### Mermaid diagram usage

Include at least one rendered Mermaid diagram in `overview/architecture.md` via [mermaid-png](../mermaid-png/SKILL.md). Include rendered diagrams in domain pages when they help explain data flows or component relationships. Save each `.mmd` source and `.png` output in an `assets/` folder beside the page, never leave raw ` ```mermaid ` blocks in wiki Markdown, and visually inspect every rendered PNG. Do not add diagrams to every page: a page about configuration options or environment variables probably does not need one.

## File structure specification

The generated wiki follows this layout:

```text
<wiki-dir>/
├── .wiki-meta.json

# Always present (in this order)
├── overview/                             # Introductory material
│   ├── assets/                           # Rendered diagram .png files and .mmd sources
│   ├── index.md                          # Project overview
│   ├── architecture.md                   # System architecture with rendered Mermaid diagrams
│   ├── getting-started.md                # Prerequisites, install, build, test, run
│   └── glossary.md                       # Project-specific terms and vocabulary
├── by-the-numbers.md                     # Codebase statistics snapshot
├── lore.md                               # Timeline, eras, deprecated features, rewrites
├── fun-facts.md                          # Easter eggs, origin stories, oldest code
├── how-to-contribute/                    # How to work in this codebase
│   ├── index.md
│   ├── development-workflow.md
│   ├── testing.md
│   ├── debugging.md
│   ├── patterns-and-conventions.md
│   └── tooling.md

# Organizational lenses (use any combination, at least one required)
# Labels mirror the repo's own vocabulary
├── <apps|services|applications>/         # Deployable units
│   ├── index.md
│   ├── <simple-app>.md                   # Single page for simple apps
│   └── <complex-app>/                    # Directory for complex apps
│       ├── index.md
│       └── <sub-topic>.md
├── <systems|modules|subsystems>/         # Internal building blocks
│   ├── index.md
│   ├── <simple-system>.md
│   └── <complex-system>/                 # 3rd level for complex subsystems
│       ├── index.md
│       └── <sub-topic>.md
├── <features|capabilities|workflows>/    # Cross-cutting capabilities
│   ├── index.md
│   ├── <simple-feature>.md
│   └── <complex-feature>/                # Features that span many systems deserve sub-pages
│       ├── index.md
│       └── <sub-topic>.md
├── <packages|libraries|crates>/          # Workspace packages
│   ├── index.md
│   ├── <simple-package>.md
│   └── <complex-package>/
│       ├── index.md
│       └── <sub-topic>.md
├── <primitives|core-concepts|entities>/  # Foundational domain objects
│   ├── index.md
│   └── *.md

# Conditional sections (judgment based on survey)
├── api/                                  # If the repo exposes APIs
│   ├── index.md
│   └── *.md
├── deployment.md                         # Single page or directory
├── security.md                           # Single page or directory
├── how-to-monitor/                       # Logging, metrics, tracing, alerting (services only)
│   ├── index.md
│   ├── logging.md                        # Where logs go, how to query, log levels
│   ├── metrics.md                        # What's tracked, dashboards, SLIs
│   ├── tracing.md                        # Distributed tracing, request tracing
│   └── alerting.md                       # Alerts, thresholds, escalation, noisy alerts
├── background/                           # Design decisions, pitfalls, migration context
│   ├── index.md
│   └── *.md
├── cleanup-opportunities/                # Dead code, TODOs, complexity hotspots, stale deps
│   ├── index.md
│   ├── dead-ends.md                      # Unused files, exports, modules
│   ├── todos-and-fixmes.md               # Accumulated TODO/FIXME/HACK comments
│   ├── complexity-hotspots.md            # Largest files, deepest nesting
│   └── dependency-freshness.md           # Outdated or unmaintained dependencies

# Always present (bottom)
├── reference/
│   ├── index.md
│   ├── configuration.md
│   ├── data-models.md
│   └── dependencies.md
└── maintainers.md                        # Subsystem ownership table (conditional, always last)
```

**Rules:**

- Every `.md` file must start with a level-1 heading (`# Title`). Navigation and sidebar tools extract the title from this heading.
- Every content subdirectory (excluding the wiki root and `assets/` directories) must contain an `index.md`. Any section directory (or the wiki root, for top-level pages such as `by-the-numbers.md`) may contain an `assets/` folder for its diagrams.
- File names use lowercase with hyphens. No spaces, no uppercase.
- The `.wiki-meta.json` file is for tracking and incremental refresh purposes and is not rendered as a wiki page.
- The four pages inside `overview/` (`index.md`, `architecture.md`, `getting-started.md`, `glossary.md`) are always single files. All other pages can expand into directories with sub-pages.
- Maximum tree depth: 2 levels from any lens root (e.g., `apps/cli/command-structure.md`). No deeper.
- For large repos, critical sub-agents decide whether to split into sub-pages. A complex subsystem like an editor core or extension host should have its own directory with focused sub-pages, not a single monolithic page.
- Maximum 200 pages per wiki run. If a project needs more, prioritize the most important subsystems.
