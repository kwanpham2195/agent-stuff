---
name: product-description
description: "Create or extend feature-by-feature product behavior documentation from source code, tests, and live verification. Use when the user requests a product-description or behavior-spec repository describing what users see and can do."
disable-model-invocation: true
---

# Product description repo

Describe a product feature by feature, in plain language, from the user's point of view. Treat the product as a large state chart that the user moves through with input. Every document uses the same skeleton, so gaps and inconsistencies show up by comparison.

Draft the documents from the source code and its tests. Then verify them by hand against the running product, and collect everything that looks like a defect in one triage file.

- **Writing rules.** Before drafting or materially revising the behavior documents, read and apply [Writing reviewable artifacts](../references/writing.md).
- **Location.** Work in the requested documentation location.
- **Commits.** The commit messages below are suggested groups. Initialize Git or commit only when the user requests it or an authorized repository workflow includes it. Otherwise leave the documents ready for review.
- **CLAUDE.md.** Create it only when explicitly requested.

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

1. **Product and surface.** Name exactly what is being described: which app, which route, role or configuration, and with what customization. That is usually "the defaults, nothing customized". Describe one surface per repo.
2. **Source of truth.** Record the path to the source repo, which is a read-only reference, and [pin its commit](#pin-the-source-commit).
3. **Where to run it.** The command and URL, binary, or account that brings up the surface for verification.
4. **Out of scope.** Name what is excluded and why, so later readers do not think it was forgotten.
5. **Where the documents go.** Use the requested directory or the repository's documentation convention. A separate Git repository is optional. Confirm its location when one is requested.
6. **The product's shape.** Read `references/product-kinds.md` and decide these once:
   - the unit of interaction and the names of its five phases;
   - the variant axis (modifiers, flags, roles);
   - the fixed interrupt list;
   - the cross-cutting concerns and their order.

   Write them into the README's "Document template" section and the glossary before the pilot. Changing them later means revisiting every document.

### Pin the source commit

1. Check `git status --short` in the source repo. If uncommitted changes affect the surface, tell the user. Then either wait for them to commit or stash, or read the tracked files at `HEAD`.
2. Once that is settled, pin `SOURCE_SHA=$(git rev-parse HEAD)`. Pin it again if `HEAD` changes before the survey begins.
3. Record the full 40-character `source_sha` in `.product-description-meta.json`. Cite `git rev-parse --short "$SOURCE_SHA"` in every document footer.
4. During Phases 1 to 4, read tracked source at `SOURCE_SHA`. If you read the working tree instead, confirm that `git rev-parse HEAD` still equals `SOURCE_SHA` before you accept a drafted document and before you write `.product-description-meta.json`.
5. If `HEAD` moved, stop and settle it with the user before you record metadata.

### Survey the source

Read through the source repo to find:

- where interaction state lives (state machines, reducers, controllers, route handlers, command definitions);
- where the behavior tests are (the ones that read as executable specs of edge cases);
- where the UI is;
- where defaults and thresholds are defined (options, constants, config schemas).

Put the paths you find into the README's "Reference" section and goal.md's reading order.

Then **cross-check the entry points mechanically**, so nothing is left out silently:

1. List every user-facing entry point of the chosen surface from source: routes, screens, menus, tools, CLI subcommands, slash commands or feature modules. Use directory listings and registry searches.
2. Compare that list with `README.md`'s coverage table. Every entry point maps to a planned document, a named section, or an explicit `skipped` row with a reason.

## Phase 1: scaffold

Write, in this order, adapting the templates in `references/`:

1. **README.md** from `README-template.md`. Most of the planning is getting its structure right. Expect to revise it as you learn, and update the coverage table whenever you do.
   - **Structure section.** This is the plan. List every document you expect to write, with a one-line gloss.
   - **Grouping.** Group by how the user meets the feature: foundations, then the areas of the product, then cross-cutting concerns. Never group by package or module.
   - **Coverage table.** Keep one row per planned document, checked against every entry point from Phase 0. Start each document at `not started`.
   - **Topics.** List the topics each document covers, and give the heading when a topic shares a page.
   - **Skipped items.** Add a `skipped` row for each skipped surface or topic and give the reason.
2. **glossary.md** from `glossary-guide.md`. Start with the terms the foundations will need and the interrupt words from Phase 0; grow it as documents demand new words. A term used in a document that is not in the glossary is a consistency bug.
3. **goal.md** from `goal-template.md`. This is the prompt that drives all drafting. Its "Things already established" section is empty at first and fills in as the foundations are written.
4. **AGENTS.md** with the one-line content shown under Outputs, following [Write rules for agents](../references/agent-instructions.md). Claude Code reads `AGENTS.md` itself, so add no `CLAUDE.md` unless one is explicitly requested.
5. **.product-description-meta.json**. First confirm that `git rev-parse HEAD` in the source repo still matches `SOURCE_SHA`. Then initialize top-level `source_repo`, `source_sha`, an empty `documents`, and `skipped_entry_points`, which records every excluded surface or entry point from Phase 0 with its reason:

```json
{
  "source_repo": "{owner/repo}",
  "source_sha": "{40-char git rev-parse HEAD}",
  "documents": {},
  "skipped_entry_points": {
    "src/routes/admin.tsx": "out of scope: admin role excluded from this surface"
  }
}
```

As documents land in Phases 2 and 3, add one entry per document under `documents`. Cover its owning directories, shared dependencies, and behavior tests:

```json
"foundations/input-model.md": {
  "source_sha": "{40-char sha}",
  "source_paths": ["src/input/", "src/constants/thresholds.ts", "tests/input/"]
}
```

Commit: `docs: add README, glossary, goal, metadata`.

## Phase 2: pilot, foundations, the hard part

Do these yourself, in sequence, not in parallel. They fix the template, tone, depth, and vocabulary that everything else copies.

1. **Pilot.** Pick one small, self-contained feature with a real interaction in it (`product-kinds.md` names one per product kind). Use `document-template.md` to set the depth and structure that later documents follow. Cover relevant phases, variants, interrupts, and cross-cutting behavior. Mark items that do not apply, rather than inventing detail to meet a line count.
2. **Foundations.** These are the documents everything else links to. They _own_ the facts that other documents link to instead of restating:
   - the input or invocation model (events, thresholds, and what cancels, completes, and interrupts);
   - the core object or data model;
   - the mode, tool, or navigation model;
   - the viewport or session model.

   As you write each one, add its key facts (numbers, defaults, rules) to goal.md's "Things already established". Then no later document works them out again or contradicts them.

3. **The hardest area.** This is the bulk of the experience, such as the selection tool, the main editor, the `build` command, or the composer plus the streaming response. Read all of its state handling before writing any of its documents. The states hand off to each other, and the documents must agree on where one ends and the next begins. Decide which document owns each state and write that down in goal.md.

Record each finished document's `source_sha` and its `source_paths`, relative to the repo root, in `.product-description-meta.json`. Cover the owning feature directories, the shared dependency files and directories, and the behavior test directories and files. A refresh then catches new files inside those boundaries. Commit after each document or coherent group: `docs: add {path}`.

## Phase 3: draft the rest

Once the pilot, foundations and hardest area exist, the remaining documents are independent.

- **Who drafts.** Choose inline or delegated drafting under [delegated execution](../delegated-execution/SKILL.md). A subagent drafts one document or a small cluster.
- **Shared files.** Assign edits to `glossary.md` and `.product-description-meta.json` to one coordinator, so workers do not overwrite each other's additions.

Each drafter's prompt is:

> Read `goal.md`, `README.md`, `glossary.md`, `{pilot}`, and `{the foundation document this feature depends on}`. Write `{area}/{feature}.md` on the same skeleton, at the same depth. End with "## Open questions and verification" and the footer.
>
> - Use the glossary's words. If you need a term it lacks, do not coin a synonym or edit `glossary.md`. Report the proposed term, its target section, and a full definition to the coordinator.
> - Do not edit any other existing document. Do not modify the source repo.
> - Report what you could not determine from code and tests.
> - Report this feature's owning directories, shared dependencies, and behavior test paths, relative to the repo root. The coordinator records them in `.product-description-meta.json`.

Check every result yourself, then get [artifact review](../references/artifact-review.md#artifact-review) before committing it. Check that:

- source `HEAD` still matches `SOURCE_SHA`, when reading from the working tree;
- glossary words are used correctly;
- established facts are not contradicted;
- relative links resolve;
- the footer is present;
- the interrupt table is complete, with every row filled even if the answer is "no effect";
- suspected bugs are stated plainly in "Open questions" rather than smoothed over.

Update the coverage table to `drafted` and update `.product-description-meta.json` as each lands. Commit in groups: `docs: add {paths}`.

## Phase 4: consistency pass

Over the whole set:

- Use the same term for the same thing everywhere. Define every term of art in the glossary, and make sure its definitions agree with the documents.
- No two documents describe the same behavior differently. Where two documents touch, one owns the behavior and the other links.
- Every relative link and heading anchor resolves: `python3 {skill dir}/references/check-links.py {repo}` (exit 1 and a list of `file:line: missing file|anchor` if not).
- Every document has the footer and an "Open questions and verification" section.
- The interrupt table has the same rows in the same order in every document; the cross-cutting concerns appear in the same order.
- The README structure and document rows match the files on disk. Each topic has a page, a section, or a skip reason.
- Every document has an entry in `.product-description-meta.json`. Its `source_sha` matches the footer's short SHA, and every path in its `source_paths` exists at that revision.
- Every user-facing entry point listed from source appears in a document, or in both `skipped_entry_points` and the README coverage table.

Commit: `docs: revise the set after the consistency review`. Revisit documents when missing evidence, inconsistencies, or unresolved concerns justify another pass. A short open-question list alone does not require more work.

## Phase 5: verification checklists

Drafting reads the code; verification watches the product. From `verification-template.md`:

- **`verification/README.md`** explains how to bring up the surface, confirm the commit, run a pass, record results and file failures. It also says when a document moves from `drafted` to `verified`.
- **Checklist files.** Write one file per cluster of documents, with one table per document and one row per observable claim. Claims that cannot be checked by hand go under "Not checkable by hand". Each row has:
  - a stable ID (`AREA-NN`);
  - a priority: P1 for an established fact or suspected bug, P2 for an ordinary claim, P3 for a number, color, or timing;
  - what it needs (device, role, network condition);
  - the claim, with a link to the section;
  - the setup, numbered steps and expected result;
  - a Result column, which holds `—` until run.

If you can drive the product (browser tools, a console handle on the app, a shell for a CLI, a test harness), run a first pass yourself:

- **Record the results** of what you can observe that way in the Result columns.
- **State the coverage.** Say plainly in `verification/README.md` what that pass did and did not cover. For example, a scripted pass checks output, exit codes, and stored state. It does not check what was shown on screen or how long it took to appear.
- **An automated pass is not enough.** Do not mark a document `verified` on the strength of one alone.
- **A failed item is not always a product bug.** Sometimes the document is wrong, and the Status line says which.

## Phase 6: bug triage

From `bug-triage-template.md`, collect every suspected defect from every document's body and open questions.

- **Merge duplicates.** The same root cause raised by many documents is one entry with many "Raised by" links.
- **Write up each entry** with:
  - where the user meets it;
  - what happens and what was expected;
  - reproduction steps;
  - the cause in the code, with file and line;
  - a severity;
  - the decision the product team needs (`fix` or `product call`).
- **Add a summary table** at the top, sorted by severity.
- **Mark confirmed entries.** An entry confirmed by a verification pass carries a **Status** line.

**Filing upstream requires publication authority.** Prepare concrete entries first. If the user requested filing and supplied the repository and format, proceed. Ask only for a missing destination or publication authority. Then add an Issue line to each entry and a link column to the summary table (`docs: revise bug-triage.md with links to the filed issues`).

## Resuming and extending an existing repo

A later session, or a request to add a feature that was out of scope, starts here rather than at Phase 0.

### Read the repo and pin the target commit

1. Read `AGENTS.md`, `README.md` (structure, coverage table, scope decisions), `goal.md` (established facts), `glossary.md`, and `.product-description-meta.json`. Read the pilot to recalibrate depth.
2. Check `git status --short` in the source repo. Settle uncommitted changes as [Pin the source commit](#pin-the-source-commit) says.
3. Capture `TARGET_SHA=$(git rev-parse HEAD)`. Capture it again if `HEAD` changes after uncommitted edits are committed.
4. Read the recorded base SHAs from `.product-description-meta.json`. If that file does not exist, [migrate the repo](#migrate-a-repo-without-metadata) first.
5. If the source commit moved, ask the user to choose. Do not silently mix the two:
   - **Refresh** the existing documents to `TARGET_SHA`.
   - **Keep older documents pinned** and add new documents at `TARGET_SHA`. Leave top-level `source_sha` at the older baseline. Record `TARGET_SHA` only in the new documents' `documents[path].source_sha` entries and footers.
6. Before you change any document, find what changed with steps 1 to 4 of [Refresh from recorded metadata](#refresh-from-recorded-metadata). When you check or refresh the existing documents, run all of its steps.

### Migrate a repo without metadata

Audit every existing document against `TARGET_SHA`. Never report "no changes" and stop before `.product-description-meta.json` exists.

1. Find each document's verified full `source_sha`.
2. Establish its complete `source_paths`: owning directories, shared dependencies, and behavior tests.
3. Compare all user-facing entry points with `README.md`'s coverage table and `skipped_entry_points`.
4. Update any documents or checklists that no longer match the source.
5. Write `.product-description-meta.json` only after the audit passes.

### Refresh from recorded metadata

Always map changes incrementally. Do **not** add a rule that rebuilds everything when the diff passes some number of lines.

1. **Find the changes.** Run `git diff --name-status <base_sha>..HEAD`, with `HEAD` pinned to `TARGET_SHA`, for each distinct recorded `documents[path].source_sha`. Use the top-level `source_sha` when every document matches it.
2. **Stop early only when nothing is left to do.** The repo is current when every document is already at `TARGET_SHA`, or every recorded `<base_sha>..HEAD` diff is empty.
   - If it is current and the user asked only for a refresh, report that the repo is already current at `TARGET_SHA`. Stop without modifying files.
   - If the user asked for other work, such as new documents, verification passes, revisions after verification, or bug triage updates, skip the refresh edits for current documents and continue with that work.
3. **Map changed paths to documents.** Compare the `A`, `M`, `D` and `T` rows from each document's own `source_sha` with its `source_paths`. For `R` rename and `C` copy rows, match **both** the old and new paths, or use `git diff --no-renames --name-status <base_sha>..HEAD`.
4. **Check what the mapping can miss** before you leave a document untouched:
   - Audit added or modified files that match no `source_paths`, such as new helpers, shared utilities, dispatchers, constants or config, or new behavior tests. Audit shared dependencies too. Confirm whether they affect existing features.
   - Compare new user-facing entry points with `README.md`'s coverage table and `skipped_entry_points`.
   - Flag documents that rely on changed facts in `goal.md`.
5. **Save a baseline before editing.** Record SHA-256 hashes of the existing documents and `verification/` files with `shasum -a 256`, stored outside the docs repo, or keep a read-only copy.
6. **Leave unaffected documents byte-for-byte unchanged.** That includes the footer SHA, `documents[path].source_sha`, `verified` status, and `Result` cells that someone verified by hand.
7. **Update only the affected documents.**
   - Set the footer to `git rev-parse --short "$TARGET_SHA"`, and update `documents[path].source_sha` and `source_paths`.
   - Move only these documents from `verified` back to `drafted` in `README.md`.
8. **Update their checklists** in `verification/{cluster}.md`.
   - Keep unaffected rows and their manual `Result` values.
   - Mark only rows whose claim changed `needs re-verify (prior: {old result})`.
   - Append new claims at the next `{PREFIX}-NN` ID in sequence.
   - Mark retired claims obsolete in place.
9. **Verify.** Check that unaffected documents match the baseline byte-for-byte, and that `test "$(git rev-parse HEAD)" = "$TARGET_SHA"` passes.
10. **Record the result.** Update the affected `documents` entries and `skipped_entry_points` in `.product-description-meta.json`. Advance top-level `source_sha` to `TARGET_SHA` only when every existing document was refreshed to `TARGET_SHA`, or audited and confirmed unaffected through it.

### Add a document

Commit each step.

1. Add the document to the README structure and coverage table.
2. Write it. Record its `source_sha` and `source_paths` (owning directories, shared dependencies, and behavior tests) in `.product-description-meta.json`. Commit: `docs: add {path}`.
3. Add its checklist table to the right `verification/` file, with a new ID prefix numbered from 01. Commit: `docs: add the {name} checklist ({PREFIX}-01 to {PREFIX}-NN) to verification/{cluster}.md`.
4. Add any new triage entries to `bug-triage.md` with the next `B-NN`. Commit: `docs: add B-NN to B-MM to bug-triage.md from the {name} work`.

### Revise a document after a verification pass

Change the document, the checklist row's Result and note, and the triage entry's Status. Commit: `docs: revise {path}`.

Never renumber or reuse checklist IDs (`{PREFIX}-NN`) or triage IDs (`B-NN`). Mark retired claims or entries obsolete in place.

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
- When a behavior cannot be determined from code and tests, write what can be determined, put the rest in "Open questions", and move on. Do not guess, and do not let it block the work.

## What never changes, whatever the product

`product-kinds.md` says what to rename for each product. Keep these the same for every product:

- the outside-in view;
- one skeleton for every document;
- the interrupt list, asked of every feature in the same order;
- a glossary that owns the words;
- foundations written first, so they own the numbers;
- a pilot that sets the depth;
- the order of work: draft from code and tests, verify against the running product, then triage what looks wrong.
