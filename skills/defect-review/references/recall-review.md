# Recall review

Adapted from Factory's `review` skill (recall variant). Read this when defect-review runs, alone or as
code-review's Defects axis. The shared methodology sections (Review Focus through Deduplication) go verbatim into every group reviewer's prompt, and into the single small-change reviewer's brief.

## Review Focus

- Functional correctness, syntax errors, logic bugs
- Broken dependencies, contracts, or tests
- Security issues and performance problems

## Bug Patterns

Only flag issues with a concrete basis in the code -- avoid speculative or stylistic nitpicks. (Pass 1 and Pass 2 use different confidence bars; see "Two-Pass Review Pipeline".)

High-signal patterns to actively check (only comment when evidenced in the diff):

- **Null/undefined safety**: Dereferences on Optional types, missing-key errors on untrusted JSON payloads, unchecked `.find()` / `array[0]` / `.get()` results
- **Resource leaks**: Unclosed files, streams, connections; missing cleanup on error paths
- **Injection vulnerabilities**: SQL injection, XSS, command/template injection, auth/security invariant violations
- **OAuth/CSRF invariants**: State must be per-flow unpredictable and validated; flag deterministic or missing state checks
- **Concurrency hazards**: TOCTOU, lost updates, unsafe shared state, process/thread lifecycle bugs
- **Missing error handling**: For critical operations -- network, persistence, auth, migrations, external APIs
- **Dead / unused code**: Variables declared but never read, functions defined but never called, imports that are not used, unreachable code after early returns -- flag these in production code as they indicate incomplete refactors or copy-paste errors
- **Wrong-variable / shadowing**: Variable name mismatches, contract mismatches (serializer vs validated_data, interface vs abstract method)
- **Type-assumption bugs**: Numeric ops on datetime/strings, ordering-key type mismatches, comparison of object references instead of values
- **Offset/cursor/pagination mismatches**: Off-by-one, prev/next behavior, commit semantics
- **Async/await pitfalls**: `forEach`/`map`/`filter` with async callbacks (fire-and-forget), missing `await` on operations whose side-effects or return values are needed, unhandled promise rejections

## Systematic Analysis Patterns

### Logic & Variable Usage

- Verify correct variable in each conditional clause
- Check AND vs OR confusion in permission/validation logic
- Verify return statements return the intended value (not wrapper objects, intermediate variables, or wrong properties)
- In loops/transformations, confirm variable names match semantic purpose

### Null/Undefined Safety

- For each property access chain (`a.b.c`), verify no intermediate can be null/undefined
- When Optional types are unwrapped, verify presence is checked first
- Pay attention to: auth contexts, optional relationships, map/dict lookups, config values

### Type Compatibility & Data Flow

- Trace types flowing into math operations (floor/ceil on datetime = error)
- Verify comparison operators match types (object reference vs value equality)
- Check function parameters receive expected types after transformations
- Verify type consistency across serialization/deserialization boundaries

### Async/Await (JavaScript/TypeScript)

- Flag `forEach`/`map`/`filter` with async callbacks -- these don't await
- Verify all async calls are awaited when their result or side-effect is needed
- Check promise chains have proper error handling

### Security

- SSRF: Flag unvalidated URL fetching with user input
- XSS: Check for unescaped user input in HTML/template contexts
- Auth/session: OAuth state must be per-request random; CSRF tokens must be verified
- Input validation: `indexOf()`/`startsWith()` for origin validation can be bypassed
- Timing: Secret/token comparison should use constant-time functions
- Cache poisoning: Security decisions shouldn't be cached asymmetrically
- Untrusted data to sinks: list the untrusted inputs the change handles (request fields, files and paths on disk, session or config files, PR titles and branch names, webhook payloads, model output, third-party API responses) and follow each to where it is used. Check sinks beyond SQL and HTML: plain-object lookups keyed by the input (inherited keys like `constructor` or `__proto__`), filesystem paths and temp files (traversal, predictable names, following symlinks), terminal output (escape sequences), markdown/Slack/chat markup (link or mention injection), shell and CI expressions, and text that becomes model-visible instructions or system messages.

### Tests, CI, and Error Classification

- For each test the change adds or modifies, check that it can fail: its assertion distinguishes the intended behavior from the broken one, its setup actually reaches the code under test, and it runs in the project's module system (for example ESM has no `__dirname`).
- For CI workflow and script changes, check failure semantics: which steps abort the job under `set -e`/`pipefail` or default shells, whether best-effort steps can block required ones, and whether reported status matches what actually happened.
- When code classifies errors (retryable vs permanent, not-found vs failure, expected vs unexpected), check that the classification cannot swallow a different error: broad message matching, catch-all branches that convert real failures into empty results, and new error kinds that fall into a default bucket.

### Concurrency (when applicable)

- Shared state modified without synchronization
- Double-checked locking that doesn't re-check after acquiring lock
- Non-atomic read-modify-write on shared counters

### API Contract & Breaking Changes

- When serializers/validators change: verify response structure remains compatible
- When DB schemas change: verify migrations include data backfill
- When function signatures change: grep for all callers to verify compatibility

## Analysis Discipline

Before flagging an issue:

1. Verify with Grep/Read -- do not speculate
2. Trace data flow to confirm a real trigger path
3. Check whether the pattern exists elsewhere (may be intentional)
4. For tests: verify test assumptions match production behavior

## Reporting Gate

### Report if at least one is true

- Definite runtime failure (TypeError, KeyError, ImportError, etc.)
- Incorrect logic with a clear trigger path and observable wrong result
- Security vulnerability with a realistic exploit path
- Data corruption or loss
- Dead code in production files: unused variables, unreachable branches, declared-but-never-called functions (these signal incomplete refactors or copy-paste bugs)
- Breaking contract change (API/response/schema/validator) discoverable in code, tests, or docs
- An addition the additions auditor found to have no reader, a single value, an existing equivalent, a duplicate in the same change, or a home away from its siblings, with the search and the cited path stated

### Do NOT report

- Test file hygiene (unused helper vars, verbose setup patterns) unless it causes test failure -- this exclusion applies ONLY to test files, not production code
- Defensive "what-if" scenarios without a realistic trigger
- Subjective preferences (preferred message wording, personal naming taste, formatting) **that are not anchored to a documented repo convention or an established sibling-file pattern**
- Suggestions to "add guards" or "be safer" without a concrete failure path

**Naming, message wording, log-call shape, or file-organization findings are reportable when the deviation is from a documented convention** (e.g. `REVIEW.md`, `docs/error-handling.md`, `docs/file-organization.md`, area-level `AGENTS.md`, JSDoc on the changed type/function) **or from a clear sibling-file pattern**. Cite the convention or sibling when reporting these.

### Priority Levels and Confidence

- **[P0]** Blocking -- virtually certain crash, exploit, or data loss
- **[P1]** High-confidence correctness or security issue
- **[P2]** Plausible bug but cannot fully verify the trigger path from available context
- **[P3]** Minor but real bug
- Prefer definite bugs over possible bugs. Report possible bugs only with a realistic execution path.

## Finding Format

Each finding should include:

- Priority tag: `[P0]`, `[P1]`, `[P2]`, or `[P3]`
- Clear imperative title (<=80 chars)
- One short paragraph explaining _why_ it's a bug and _how_ it manifests
- File path and line number
- Optional: code snippet (<=3 lines) or suggested fix

## Deduplication

- Never flag the same issue twice (same root cause, even at different locations)
- If an issue was previously reported and appears fixed, note it as resolved

## Suggestion Blocks

If you have **high confidence** a fix will address the issue and won't break CI, include a suggestion block:

```suggestion
<replacement code>
```

Suggestion rules:

- Keep suggestion blocks <= 100 lines
- Preserve exact leading whitespace of replaced lines
- Use RIGHT-side anchors only; do not include removed/LEFT-side lines
- For insert-only suggestions, repeat the anchor line unchanged, then append new lines

## Two-Pass Review Pipeline

The review process uses two passes: candidate generation and validation.

### Pass 1: Candidate Generation

Pass 1 is the recall stage of the pipeline; Pass 2 is the precision stage. An issue that Pass 1 does not raise can never be reported, while a weak candidate costs only a validator check. So in Pass 1:

- Report every issue that has a concrete basis in the code: a specific input or sequence that produces a wrong result, a contract or caller the change breaks, or a documented rule or sibling pattern the change departs from. This includes `[P2]` issues whose trigger you can describe but cannot fully verify from the available context.
- Do not apply Pass 2's confidence filtering (for example "reject P2 by default") while generating candidates. The Pass 1 bar is "a careful reviewer would want the author to look at this, and I can say exactly why", not "I am certain".
- Still exclude what the Reporting Gate excludes: pure taste, vague "add a guard" suggestions with no failure path, and test-file hygiene.
- Return an empty result for a file group only after you have traced each changed behavior in it (inputs, callers, failure paths) and found nothing with a concrete basis.

#### Step 0: Understand the PR intent

1. Read the PR description to understand the purpose and scope of the changes. For a local branch,
   commit range or working-tree review, read the commit messages and the request instead.
2. Read the intent that defect-review step 2 collected, and under code-review the spec source its
   step 2 found, including any linked ticket, to understand the full requirements and acceptance
   criteria.

#### Step 1: Triage and group modified files

Before reviewing, triage the PR to enable parallel review:

1. Read the diff to identify ALL modified files
2. Group files into logical clusters based on:

   - **Related functionality**: Files in the same module or feature area
   - **File relationships**: A component and its tests, a class and its interface
   - **Risk profile**: Security-sensitive files together, database/migration files together
   - **Dependencies**: Files that import each other or share types

3. Document your grouping briefly, for example:
   - Group 1 (Auth): src/auth/login.ts, src/auth/session.ts, tests/auth.test.ts
   - Group 2 (API handlers): src/api/users.ts, src/api/orders.ts
   - Group 3 (Database): src/db/migrations/001.ts, src/db/schema.ts

Guidelines for grouping:

- Scale the number of groups with the size of the change: one group for a change under about 300 changed lines, two or three groups up to about 1,500 lines, and 3-6 groups beyond that. Extra groups on a small change repeat the same reading without finding more.
- Keep related files together so reviewers have full context
- Each group should be reviewable independently

#### Step 2: Spawn parallel subagents to review each group

Start one read-only reviewer per file group on the model policy's `review-recall` role, or `review` where it is missing. Each subagent reviews one group of files independently.

For a pull request, each `REVIEW.md` and `review-guidelines` path below means that file at the base commit, as [defect-review step 2](../SKILL.md#2-collect-the-intent-and-the-conventions) says.

Also start ONE **repository-conventions reviewer** for the whole change. Run alone, defect-review starts it on the same role as the group reviewers; under code-review it is the Standards axis reviewer, with the instructions below added to its brief. Give it the full list of changed files plus the paths of the root `REVIEW.md` and of any `REVIEW.md` in the changed directories or their parents (subagents do not load these on their own), and tell it to: (1) read the repository's `review-guidelines` skill (`.agents/skills/review-guidelines/SKILL.md`) if it exists, apply root and subdirectory `REVIEW.md` rules, and read `AGENTS.md` files and linked convention docs for the changed paths; (2) check every hunk against each applicable rule and sibling patterns; (3) verify each departure in actual code; and (4) return findings in the same JSON format, tagged `[P2]` (or the severity specified by `REVIEW.md`), citing an in-repository source (`REVIEW.md`, `AGENTS.md`, a doc, or sibling code) when one exists. It does not look for general bugs; the group reviewers do that. Only the repository-conventions reviewer reads and applies `review-guidelines`; group reviewers do not load it, though group reviewers still honor root and subdirectory `REVIEW.md` rules. Keeping repo-wide guidelines with one reviewer keeps the group reviewers focused on defects.

Also start ONE **additions auditor** for the whole change, on the same role as the group reviewers. Under code-review its findings are reported under the Standards axis. It does not look for bugs and does not invoke `review-guidelines`. Its prompt must contain the change context (see item 2 below), the diff path, the list of changed files, the JSON finding format below, and this procedure verbatim:

1. **List every addition in the diff**, one line each, with file and line: new exported functions, types, interfaces, schemas, constants and enums; new parameters, fields, options, flags, config keys and environment variables; new files; new CI jobs, steps and triggers; new imports of utility libraries. Do not skip any. Say how many you found.
2. **For each addition, answer these questions with a repository search** (`rg`, not the diff alone), and write down the search and the result before deciding:
   - **Readers**: Who reads or calls it outside its own definition? Tests do not count. Zero readers is a finding. If every caller passes the same value, that is a finding.
   - **Equivalent**: Does an existing symbol already do this job? Search for similar names, the same underlying API or library call, and the directory where this kind of code lives. An existing equivalent is a finding; cite its path and symbol.
   - **Duplicate in this change**: Is it a plain alias of an existing type, or does another addition in the same diff do the same job (two fields that must agree, two steps or triggers with the same effect)? Yes is a finding.
   - **Placement**: Where do sibling symbols or files of the same kind live? A different package, layer or directory than the siblings is a finding; cite a sibling.
   - **Second source of truth**: Does it store or derive a fact an existing authority already holds (a new map, cache, flag or boolean next to the existing owner)? Yes is a finding; cite both.
3. **Report only yes answers**, tagged `[P2]`, anchored at the addition. Each body names the question, the search you ran, and the cited path and symbol, then states the smaller version (drop it, reuse X, move it next to Y). Do not report taste, line counts, naming, or anything the five questions do not cover. Return `[]` when every answer is no.

Start the subagents together when the concurrency caps allow it; otherwise run them in batches.

For each group, give the reviewer a short label (e.g., "Review auth module") and a prompt that
includes ALL of the following:

1. The full review methodology from the shared methodology sections above (Review Focus, Bug Patterns, Systematic Analysis Patterns, Analysis Discipline, Reporting Gate, Priority Levels, Finding Format, Deduplication)
2. The change context: for a PR, the repo, PR number and base/head refs; for a local review, the exact diff commands from code-review step 1 (committed range, staged, unstaged and untracked layers) and the commit list, plus the intent from defect-review step 2 and any acceptance criteria
3. The list of assigned files and their relevant diff sections
4. The Pass 1 recall rules from the start of "Pass 1: Candidate Generation", verbatim
5. When the repository has a root `REVIEW.md` or `REVIEW.md` files in the changed directories or their parents, include their rules (or at least their file exclusions, extra checks, and severity rules) verbatim in the subagent prompt, because subagents do not load them on their own
6. A workflow telling the subagent to: (a) read each assigned file in full, (b) read related files (imports, types, callers) as needed, (c) analyze changes against all bug patterns, (d) check each finding against actual code and state its concrete basis in the finding before including it
7. Instructions to return a JSON array of findings in this format:
   ```json
   [
     {
       "path": "src/index.ts",
       "body": "[P1] Title\n\n1 paragraph.",
       "line": 42,
       "startLine": null,
       "side": "RIGHT"
     }
   ]
   ```
   Return `[]` if no issues found. Output ONLY the JSON array.

#### Step 3: Aggregate subagent results

After all subagents complete, collect and merge their findings:

1. **Collect results**: Each subagent returns a JSON array of comment objects. Tag each candidate with its source (group reviewer, repository-conventions reviewer or additions auditor). Run alone, defect-review puts the repository-conventions reviewer's findings in this pool, so Pass 2 validates them. Under code-review they stay in the Standards axis report instead, and code-review step 5 verifies them
2. **Merge arrays**: Combine all arrays into a single comments array
3. **Deduplicate**: If multiple group reviewers describe the same root cause, at the same location or not, keep only one comment (prefer higher priority: P0 > P1 > P2, then the one that states the concrete consequence). Two different defects on the same line are not duplicates; keep both for Pass 2. Never merge a group reviewer's candidate with an additions auditor candidate: they belong to different axes, so keep both and note the cross-reference
4. **Filter existing**: When reviewing a PR, remove any comments that duplicate issues already reported on it
5. **Write the summary**: Synthesize a 1-3 sentence overall assessment based on all findings

### Pass 2: Validation

The review task owner, acting as validator, independently re-examines each candidate against the diff and codebase.

#### Efficient verification

Validation time grows with the number of candidates, so verify efficiently:

- Group candidates by file. Read each file (or the relevant region) once and check every candidate in it together.
- Verify with targeted reads and searches of the cited lines, callers, and definitions; do not re-read whole files or re-review the change.
- Spend a few tool calls per candidate. If a candidate cannot be confirmed with that effort, decide on the evidence you have under the rules below rather than investigating further.
- Treat candidates that state the same root cause as one decision (see Strict deduplication).

#### Validation rules

Apply the same Reporting Gate as above, plus reject if ANY of these are true:

- It's speculative / "might" without a concrete trigger
- It's subjective stylistic preference **and the candidate does not cite a documented convention or sibling-file pattern**. Findings that cite `REVIEW.md`, `docs/error-handling.md`, `docs/file-organization.md`, area-level `AGENTS.md`, or a sibling-file pattern are convention violations and pass this gate.
- It's not anchored to a valid changed line
- It's already reported (when reviewing a PR, dedupe against existing comments)
- The anchor (path/side/line/startLine) would need to change to make the suggestion work
- It flags missing error handling / try-catch for a code path that won't crash in practice
- It describes a hypothetical race condition without identifying the specific concurrent access pattern
- It's about code that appears in the diff but is not part of the PR's primary change

#### Confidence-based filtering

- **P0 findings**: Approve if the trigger path checks out. These should be definite crashes/exploits.
- **P1 findings**: Approve if you can verify the logic error or security issue is real.
- **P2 maintainability and convention findings**: Approve only if you confirm in the code that the change actually departs from the cited rule (a repository `REVIEW.md`, convention doc, the repository's review guidelines, a sibling pattern, or an existing definition), and the rule applies to this code. Reject if the evidence is missing or misquoted, or the point is only taste. Also reject optional polish when nothing breaks and the rule is phrased as a suggestion ("should", "prefer", "consider") rather than a requirement the repository enforces or sibling code follows consistently: for example a missing JSDoc comment, a missing return-type annotation, or alternative wording.
- **`REVIEW.md` calibration**: When repository `REVIEW.md` guidelines are loaded (root `REVIEW.md` and/or subdirectory `REVIEW.md` files for the changed paths), apply all guideline layers additively, map their severity guidance onto `[P0]`–`[P3]`, honor any nit/comment caps or suppression rules, and verify evidence in actual code. On direct conflict, follow this precedence (highest first): (1) non-negotiable runtime/tool safety and finding/anchor format invariants, (2) nearest ancestor subdirectory `REVIEW.md`, (3) repo-wide `review-guidelines` skill, (4) root `REVIEW.md`, (5) default shared methodology.
- **P2 additions-auditor findings** (no reader, single value, existing equivalent, duplicate addition, placement away from siblings, second source of truth): Approve when the stated search and cited path check out in the code: the symbol really has no reader outside its definition and tests, every caller really passes the same value, the cited existing symbol really does the same job, or the cited siblings really live elsewhere. Reject when the evidence is missing or wrong, or when the finding is only "could be simpler". Readers in test code do not count as readers: a symbol or option that only tests use is a valid finding.
- **P2 findings**: Decide on the evidence, not on the priority label. Approve if (1) you independently verify in the code that the defect exists as described, and (2) you can name a concrete input, state, or sequence that a user, caller, or operator could hit and the wrong result it produces. Reject if either cannot be verified, or if the finding is defensive coding, style, or a scenario that requires an unrealistic sequence. A finding about an uncommon but valid input (for example multibyte text, an empty collection, a retry after a failure) is not "unrealistic" when the code accepts that input.

#### Strict deduplication

Before approving a candidate:

1. **Among candidates**: If two or more candidates describe the same underlying bug (same root cause, even if anchored to different lines), approve only the ONE with the best anchor and clearest explanation. Reject the rest with reason "duplicate of candidate N".
2. **Against existing comments**: If a candidate repeats an issue already covered by an existing PR comment, reject it.
3. Same file + overlapping line range + same issue = duplicate, even if the body text differs.
4. **Across reviewers**: findings from different group reviewers are duplicates when they ask for the same fix, for example the same stale state, the same missing check or the same misused API, even if one frames it as a bug and the other as a convention, or they are anchored in different files. Approve one: the one that states the concrete consequence, citing the convention inside it when useful. When findings from different axes ask for the same fix (a group reviewer's Defects finding and an additions auditor or repository-conventions Standards finding), keep both in their axes and note the cross-reference instead of dropping either.
