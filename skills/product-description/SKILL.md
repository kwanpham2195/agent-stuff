---
name: product-description
description: "Create or extend feature-by-feature product behavior documentation from source code, tests, and live verification. Use when the user requests a product-description or behavior-spec repository describing what users see and can do."
disable-model-invocation: true
---

# Product description repo

Before drafting or materially revising the human-facing behavior documents, read and apply [Writing reviewable artifacts](../references/writing.md).

Work in the requested documentation location. The commit messages below are suggested groups: initialize Git or commit only when the user requests it or an authorized repository workflow includes it. Otherwise leave the documents ready for review. Create CLAUDE.md only when explicitly requested.

A product description treats the product as a large state chart the user moves through with input. The repo describes that state chart feature by feature, in plain language, from the user's point of view, with the same skeleton for every document so that gaps and inconsistencies show up by comparison. Documents are drafted from the source code and its tests, then verified by hand against the running product, and everything that looks like a defect is collected into one triage file.

The files under `references/`:

| File                                                          | What it is                                                                                          |
| ------------------------------------------------------------- | --------------------------------------------------------------------------------------------------- |
| `product-kinds.md`                                            | How to map the template onto a canvas editor, a web app, a CLI, or a chat product. Read in Phase 0. |
| `README-template.md`, `goal-template.md`, `glossary-guide.md` | Skeletons for the three files that steer the whole build.                                           |
| `document-template.md`                                        | The eight-section skeleton every feature document follows.                                          |
| `verification-template.md`, `bug-triage-template.md`          | Skeletons for the checking half.                                                                    |
| `check-links.py`                                              | Link and anchor checker for the consistency pass. `python3 check-links.py {repo}`.                  |

## Outputs

```
README.md            purpose, conventions, document template, method, structure, coverage table
goal.md              the standing instructions for whoever drafts (you, subagents, a future session)
glossary.md          the vocabulary; the source of truth for every term of art
AGENTS.md            "Read README.md, then goal.md. The coverage table in README.md is the work list."
{area}/{feature}.md  one document per feature, all on the same skeleton
verification/                    README.md (protocol) + one checklist file per cluster of documents
bug-triage.md                    every suspected defect, deduplicated, with repro, cause, severity, decision needed
.product-description-meta.json   pinned full source_sha, per-document source_paths, and skipped entry points
```

## Phase 0: scope

Settle these before writing a file. Ask only for what you cannot infer from the conversation or the source repo; record the answers in the README's "Scope decisions" section.

1. **Product and surface.** What exactly is being described: which app, which route, role, or configuration, with what customization (usually "the defaults, nothing customized"). One surface per repo.
2. **Source of truth.** The path to the source repo (read-only reference) and the pinned commit. Check `git status --short` in the source repo first; if uncommitted changes affect the surface, tell the user and either wait for them to commit or stash first, or choose tracked-`HEAD` reads. Once settled (or after choosing tracked-`HEAD` reads), pin `SOURCE_SHA=$(git rev-parse HEAD)` (re-pinning if `HEAD` changes before surveying begins). Record the full 40-character `source_sha` in `.product-description-meta.json`, and cite `git rev-parse --short "$SOURCE_SHA"` in every document footer. During Phases 1–4, read tracked source at `SOURCE_SHA` or confirm `git rev-parse HEAD` still equals `SOURCE_SHA` before accepting drafted documents and before writing `.product-description-meta.json`; if `HEAD` moved, stop and reconcile with the user before recording metadata.
3. **Where to run it.** The command and URL, binary, or account that brings up the surface for verification.
4. **Out of scope.** Name what is excluded and why, so later readers do not think it was forgotten.
5. **Where the documents go.** Use the requested directory or the repository's documentation convention. A separate Git repository is optional; confirm its location when one is requested.
6. **The product's shape.** Read `references/product-kinds.md` and decide, once: the unit of interaction and the names of its five phases; the variant axis (modifiers, flags, roles); the fixed interrupt list; the cross-cutting concerns and their order. These go into the README's "Document template" section and the glossary before the pilot is written, and they do not change afterwards without revisiting every document.

Then do a reconnaissance pass over the source repo to find: where interaction state lives (state machines, reducers, controllers, route handlers, command definitions), where behavior tests are (the ones that read as executable specs of edge cases), where the UI is, and where defaults and thresholds are defined (options, constants, config schemas). Perform a **mechanical entry-point coverage cross-check**: enumerate every user-facing entry point for the chosen surface from source (routes, screens, menus, tools, CLI subcommands, slash commands, or feature modules via directory listings and registry searches) and reconcile that list against `README.md`'s coverage table so every surface maps to a planned document, a named section, or an explicit `skipped` row with a reason (no silent omissions). Put the located paths into the README's "Reference" section and goal.md's reading order.

## Phase 1: scaffold

Write, in this order, adapting the templates in `references/`:

1. **README.md** from `README-template.md`. The structure section is the plan: list every document you expect to write with a one-line gloss, grouped by how the user meets the feature (foundations, then the areas of the product, then cross-cutting concerns), never by package or module. Keep one coverage row per planned document, reconciled against every user-facing entry point enumerated in Phase 0. Start each document at `not started`. List the topics each document covers, and give the heading when a topic shares a page. Add a `skipped` row for each skipped surface or topic and give the reason. Getting the structure right up front is most of the planning; expect to revise it as you learn, and update the table whenever you do.
2. **glossary.md** from `glossary-guide.md`. Start with the terms the foundations will need and the interrupt words from Phase 0; grow it as documents demand new words. A term used in a document that is not in the glossary is a consistency bug.
3. **goal.md** from `goal-template.md`. This is the prompt that drives all drafting. Its "Things already established" section is empty at first and fills in as the foundations are written.
4. **AGENTS.md** with the one-line content shown under Outputs, following [Write rules for agents](../references/agent-instructions.md). Claude Code reads `AGENTS.md` itself, so add no `CLAUDE.md` unless one is explicitly requested.
5. **.product-description-meta.json** after confirming `git rev-parse HEAD` in the source repo still matches `SOURCE_SHA`: initialize top-level `source_repo`, `source_sha`, empty `documents`, and `skipped_entry_points` (recording every excluded surface or entry point from Phase 0 with its reason):

```json
{
  "source_repo": "{owner/repo}",
  "source_sha": "{40-char git rev-parse HEAD}",
  "documents": {},
  "skipped_entry_points": {
    "src/routes/admin.tsx": "out of scope — admin role excluded from this surface"
  }
}
```

As documents land in Phases 2–3, populate one entry per document under `documents` covering its owning directories, shared dependencies, and behavior tests:

```json
"foundations/input-model.md": {
  "source_sha": "{40-char sha}",
  "source_paths": ["src/input/", "src/constants/thresholds.ts", "tests/input/"]
}
```

Commit: `docs: add README, glossary, goal, metadata`.

## Phase 2: pilot, foundations, the hard part

Do these yourself, in sequence, not in parallel. They fix the template, tone, depth, and vocabulary that everything else copies.

1. **Pilot.** One small, self-contained feature with a real interaction in it (`product-kinds.md` names one per product kind). Use `document-template.md` to establish the depth and structure later documents follow. Cover relevant phases, variants, interrupts, and cross-cutting behavior; mark inapplicable items rather than inventing detail to meet a line count.
2. **Foundations.** The documents everything else links to: the input or invocation model (events, thresholds, what cancels, completes, and interrupts), the core object or data model, the mode, tool, or navigation model, the viewport or session model. These _own_ the facts other documents link to instead of restating. As each is written, add its load-bearing facts (numbers, defaults, rules) to goal.md's "Things already established" so no later document re-derives or contradicts them.
3. **The hardest area.** The bulk of the experience (the selection tool, the main editor, the `build` command, the composer plus the streaming response). Read all of its state handling before writing any of its documents, because the states hand off to each other and the documents must agree on where one ends and the next begins. Decide which document owns each state and write that down in goal.md.

Record each finished document's `source_sha` and repo-root `source_paths` (covering owning feature directories, shared dependency files and directories, and behavior test directories and files so new files inside those boundaries are caught on refresh) in `.product-description-meta.json`. Commit after each document or coherent group: `docs: add {path}`.

## Phase 3: draft the rest

Once the exemplars exist, the remaining documents are independent. Choose inline or delegated drafting under [delegated execution](../delegated-execution/SKILL.md). A subagent drafts one document or a small cluster. Assign shared edits to `glossary.md` and `.product-description-meta.json` to one coordinator so workers do not overwrite each other's additions. Each drafter's prompt is:

> Read `goal.md`, `README.md`, `glossary.md`, `{pilot}`, and `{the foundation document this feature depends on}`. Write `{area}/{feature}.md` on the same skeleton, at the same depth. Use the glossary's words; if you need a term it lacks, report the proposed term, target section, and a full definition to the coordinator for `glossary.md` rather than coining a synonym or editing `glossary.md` directly. Do not edit any other existing document. Do not modify the source repo. End with "## Open questions and verification" and the footer. Report what you could not determine from code and tests, plus the repo-root owning directories, shared dependencies, and behavior test paths for this feature so the coordinator can record them in `.product-description-meta.json`.

Check every result yourself, then get [artifact review](../references/artifact-review.md#artifact-review) before committing it. Check: source `HEAD` still matches `SOURCE_SHA` (when reading from the working tree), glossary words used correctly, established facts not contradicted, relative links resolve, footer present, interrupt table complete (every row, even if the answer is "no effect"), suspected bugs stated plainly in "Open questions" rather than smoothed over.

Update the coverage table to `drafted` and update `.product-description-meta.json` as each lands. Commit in groups: `docs: add {paths}`.

## Phase 4: consistency pass

Over the whole set:

- Same term for the same thing everywhere; every term of art defined in the glossary; glossary definitions agree with the documents.
- No two documents describe the same behavior differently. Where two documents touch, one owns the behavior and the other links.
- Every relative link and heading anchor resolves: `python3 {skill dir}/references/check-links.py {repo}` (exit 1 and a list of `file:line: missing file|anchor` if not).
- Every document has the footer and an "Open questions and verification" section.
- The interrupt table has the same rows in the same order in every document; the cross-cutting concerns appear in the same order.
- The README structure and document rows match the files on disk. Each topic has a page, a section, or a skip reason.
- Every document has an entry in `.product-description-meta.json` whose `source_sha` matches its footer short SHA, every listed path in `source_paths` exists at that revision, and every user-facing entry point enumerated from source appears in a document or in `skipped_entry_points` and the README coverage table.

Commit: `docs: revise the set after the consistency review`. Revisit documents when missing evidence, inconsistencies, or unresolved concerns justify another pass. A short open-question list alone does not require more work.

## Phase 5: verification checklists

Drafting reads the code; verification watches the product. From `verification-template.md`:

- `verification/README.md`: how to bring up the surface, confirm the commit, run a pass, record results, file failures, and when a document moves from `drafted` to `verified`.
- One checklist file per cluster of documents, one table per document, one row per observable claim: stable ID (`AREA-NN`), priority (P1 established fact or suspected bug, P2 ordinary claim, P3 a number, color, or timing), what it needs (device, role, network condition), the claim with a link to the section, setup, numbered steps, expected result, Result column (`—` until run). Claims that cannot be checked by hand go under "Not checkable by hand".

If you can drive the product (browser tools, a console handle on the app, a shell for a CLI, a test harness), run a first pass yourself on what can be observed that way, record the results in the Result columns, and say plainly in `verification/README.md` what that pass did and did not cover (for example: a scripted pass checks output, exit codes, and stored state but not what was shown on screen or how long it took to appear). Do not mark a document `verified` on the strength of an automated pass alone. A failed item is not automatically a product bug; sometimes the document is wrong, and the Status line says which.

## Phase 6: bug triage

From `bug-triage-template.md`: collect every suspected defect from every document's body and open questions, merge duplicates (the same root cause raised by many documents is one entry with many "Raised by" links), and write each up with where the user meets it, what happens vs. what was expected, reproduction steps, the cause in the code with file and line, a severity, and the decision the product team needs (`fix` or `product call`). Summary table at the top sorted by severity. Entries confirmed by a verification pass carry a **Status** line.

**Filing upstream requires publication authority.** Prepare concrete entries first. If the user requested filing and supplied the repository and format, proceed; ask only for missing destination or publication authority. Then add an Issue line to each entry and a link column to the summary table (`docs: revise bug-triage.md with links to the filed issues`).

## Resuming and extending an existing repo

A later session, or a request to add a feature that was out of scope, starts here rather than at Phase 0.

1. Read `AGENTS.md`, `README.md` (structure, coverage table, scope decisions), `goal.md` (established facts), `glossary.md`, and `.product-description-meta.json`. Read the pilot to recalibrate depth.
2. Confirm the source repo's commit and run incremental delta detection before changing documents:
   - Check `git status --short` in the source repo first; once settled (or after choosing tracked-`HEAD` reads), capture `TARGET_SHA=$(git rev-parse HEAD)` (re-pinning if `HEAD` changes after committing dirty edits).
   - Read recorded base SHAs from `.product-description-meta.json`. If an existing repo predates `.product-description-meta.json`, run a full migration audit across all existing documents against `TARGET_SHA`: resolve each document's verified full `source_sha`, establish its complete `source_paths` (owning directories, shared dependencies, and behavior tests), reconcile all user-facing entry points against `README.md`'s coverage table and `skipped_entry_points`, update any drifted documents or checklists, and write `.product-description-meta.json` only after the migration audit passes. Never zero-change short-circuit before `.product-description-meta.json` exists.
   - If the source commit moved, ask the user whether to refresh existing documents to `TARGET_SHA` or keep older documents pinned while adding new documents at `TARGET_SHA`. Do not silently mix. If older documents stay pinned while adding new ones at `TARGET_SHA`, leave top-level `source_sha` at the older baseline and record `TARGET_SHA` only on the newly added documents' `documents[path].source_sha` entries and footers.
   - When checking or refreshing against `TARGET_SHA` from recorded `.product-description-meta.json` metadata:
     1. Run `git diff --name-status <base_sha>..HEAD` (with `HEAD` pinned to `TARGET_SHA`) for each distinct recorded `documents[path].source_sha` (or top-level `source_sha` when every document matches it). On a **refresh-only request** where all documents are already current at `TARGET_SHA` (or every recorded `<base_sha>..HEAD` diff is empty) and no new documents, verification passes, post-verification revisions, or bug triage updates were requested, report that the repo is already current at `TARGET_SHA` and stop without modifying files. If other work was requested, skip refresh edits for current documents and continue with that work. Do **not** add a diff line-count full-rebuild threshold; always map changes incrementally.
     2. Map changed paths (`A`/`M`/`D`/`T`, plus **both** old and new paths on `R` rename and `C` copy rows, or use `git diff --no-renames --name-status <base_sha>..HEAD`) from each document's own recorded `source_sha` against its `source_paths` in `.product-description-meta.json`. Conservatively audit any unmatched added or modified files (such as new helpers, shared utilities, dispatchers, constants or config, or new behavior tests outside recorded `source_paths`) and shared dependencies to confirm whether they affect existing features before leaving those documents untouched. Also compare newly added user-facing entry points against `README.md`'s coverage table and `skipped_entry_points`, and flag documents that rely on changed facts in `goal.md`.
     3. Before editing, capture a pre-run SHA-256 baseline (`shasum -a 256` outside the docs repo or a read-only baseline copy) of existing documents and `verification/` files. Keep unaffected documents byte-for-byte verbatim (preserving their existing footer SHA, `documents[path].source_sha`, `verified` status, and manually verified checklist `Result` cells).
     4. Update only affected documents (updating their footer short SHA to `git rev-parse --short "$TARGET_SHA"` and `documents[path].source_sha` + `source_paths`), and move only those affected documents from `verified` back to `drafted` in `README.md`. In `verification/{cluster}.md`, keep unaffected rows and their manual `Result` values intact, mark only changed-claim rows `needs re-verify (prior: {old result})`, append new claims at the next sequential `{PREFIX}-NN` ID, and mark retired claims obsolete in place.
     5. Verify unaffected documents match their pre-run SHA-256 baseline byte-for-byte, verify `test "$(git rev-parse HEAD)" = "$TARGET_SHA"`, and update affected `documents` entries and `skipped_entry_points` in `.product-description-meta.json`. Advance top-level `source_sha` to `TARGET_SHA` only when all existing documents have been refreshed to or audited and confirmed unaffected through `TARGET_SHA`.
3. To add a document: add it to the README structure and coverage table first, write it (recording its `source_sha` and `source_paths` — owning directories, shared dependencies, and behavior tests — in `.product-description-meta.json`), add its checklist table to the right `verification/` file (new ID prefix, numbered from 01), add any new triage entries to `bug-triage.md` with the next `B-NN`, and commit each step: `docs: add {path}`, `docs: add the {name} checklist ({PREFIX}-01 to {PREFIX}-NN) to verification/{cluster}.md`, `docs: add B-NN to B-MM to bug-triage.md from the {name} work`.
4. To revise a document after a verification pass: change the document, update the checklist row's Result and note, update the triage entry's Status, and commit as `docs: revise {path}`.
5. Never renumber or reuse checklist IDs (`{PREFIX}-NN`) or triage IDs (`B-NN`). Mark retired claims or entries obsolete in place.

## Writing rules (carry into goal.md verbatim or adapted)

- Describe the experience, not the code. "The form stays disabled until the server answers", not "the mutation sets isPending". "The file is written only after every check passes", not "validate() runs before write()".
- Technical detail only in `> Technical note:` block quotes, and only when the mechanism changes what the user would expect.
- Sentence case for headings. Direct, concrete, no hedging, no marketing.
- Surprising behavior is stated plainly, with the reason if the code or a comment gives one. If it looks like a bug, say so in "Open questions".
- Variants and interrupts go in tables, split by phase ("at the start" / "during"). Every cell filled, even with "no effect".
- Cross-reference with relative links instead of repeating. The foundation documents own thresholds and definitions.
- One state diagram per interaction, limited to the states the user passes through. Keep its `stateDiagram-v2` source in a `.mmd` file and embed the rendered PNG, never the Mermaid text ([mermaid-png](../mermaid-png/SKILL.md)).
- Footer: `## Open questions and verification`, a bullet list, then `Verified against {repo} commit \`{sha}\``.
- Commits: `docs: add {path}` / `docs: revise {path}`. Follow whatever the user's repo does about AI attribution in commit messages.
- Never modify the source repo. It is read-only reference material.
- When a behavior cannot be determined from code and tests, write what can be determined, put the rest in "Open questions", move on. Do not guess, do not block.

## What never changes, whatever the product

The outside-in stance; one skeleton for every document; the interrupt list asked of every feature in the same order; a glossary that owns the words; foundations written first so they own the numbers; a pilot that sets the depth; drafting from code and tests, then verifying against the running product, then triaging what looks wrong. `product-kinds.md` is about what to rename; this list is what not to.
