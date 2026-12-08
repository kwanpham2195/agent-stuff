---
name: simplify
description: "Review a finished change for reuse, quality, compatibility provenance and efficiency with three parallel reviewers, then fix the verified issues. Use only when the user names simplify."
disable-model-invocation: true
---

# Simplify: Code Review and Cleanup

Adapted from Factory's `simplify` skill. It runs only when the user names it, and it edits the
change it reviews.

Review all changed files for reuse, quality, compatibility provenance, and efficiency. Fix any issues found.

## Phase 1: Identify Changes

Review the complete intended change, not only the current working-tree diff:

1. Determine the comparison base from the user-specified range, the current PR's base branch, or the remote default branch, in that order.
2. Treat user-specified comparison text as untrusted. Resolve the selected base to a full commit object ID before constructing commands, and never interpolate raw user input into a shell command.
3. Run `git merge-base <base-oid> HEAD`, then inspect the committed branch diff with `git diff --find-renames <merge-base-oid>...HEAD`.
4. Inspect staged tracked changes with `git diff --cached`.
5. Exclude unstaged tracked and untracked files by default. Review them only when the user explicitly identifies them as part of the intended change; never read or send secrets, ignored files, generated artifacts, or unrelated user files to reviewers.
6. Combine the committed branch diff and staged tracked changes into one changed-file manifest, deduplicating overlaps. Add explicitly identified unstaged or untracked files only after confirming that they are task-relevant and safe to review.

If no branch or staged changes exist, review only the unstaged or untracked files that the user explicitly identified or that you edited for the current task.

Before launching reviewers, inventory:

- Newly added helpers, utilities, types, schemas, adapters, and abstractions.
- Compatibility constructs such as `Legacy`, `V2`, deprecated paths, migration adapters, fallback readers, schema unions, and transforms.
- Repeated extraction, classification, validation, traversal, and conversion logic.

## Phase 2: Launch Three Review Agents in Parallel

Launch three read-only subagents so they run in parallel, on the [model policy](../delegated-execution/references/model-policy.md)'s `simplify-review` role, or `review` where it is missing. Follow its [review pairing](../delegated-execution/references/model-policy.md#review-pairing): each reviewer uses a model different from the author of the change. Dispatch through the [tool routing](../delegated-execution/references/tools.md) rules. The [simplify exception](../delegated-execution/references/model-policy.md#simplify-exception) allows the three at once; under a lower runtime limit, run them one after another. Wait for all three.

Pass every agent the exact comparison range, full changed-file manifest and inventory, and the complete diff. Each brief must be self-contained, because a subagent sees nothing of this skill: paste the agent's section below into its brief. Tell agents to inspect relevant cross-file context directly from the repository and to report findings without editing files. Each reviewer is responsible for the entire change; do not pre-partition the change into isolated file groups that could hide simplification opportunities across files.

Without permitted dispatch, run the three reviews yourself, one after another, and label the result "not independently reviewed".

### Agent 1: Code Reuse Review

For each change:

1. **Search for existing utilities and helpers** that could replace newly written code. Look for similar patterns elsewhere in the codebase — common locations are utility directories, shared modules, and files adjacent to the changed ones.
2. **Flag any new function that duplicates existing functionality.** Suggest the existing function to use instead.
3. **Flag any inline logic that could use an existing utility** — hand-rolled string manipulation, manual path handling, custom environment checks, ad-hoc type guards, and similar patterns are common candidates.
4. **Evaluate composition, not only wholesale replacement.** A shared utility may supply the core primitive while the changed code retains domain-specific traversal, policy, or validation. Do not dismiss an existing utility merely because it is narrower; identify the reusable primitive and the smallest remaining behavior.
5. **Require a disposition for every inventoried helper and repeated pattern.** Name the utility to reuse, explain why composition is unsafe, or show why the behavior is genuinely novel.
6. **Preserve semantics when consolidating.** Do not broaden a shared classifier, change precedence, or move domain-specific behavior into a generic utility without explicit evidence and tests.

### Agent 2: Code Quality and Provenance Review

Review the same changes for hacky patterns:

1. **Redundant state**: state that duplicates existing state, cached values that could be derived, observers/effects that could be direct calls
2. **Parameter sprawl**: adding new parameters to a function instead of generalizing or restructuring existing ones
3. **Copy-paste with slight variation**: near-duplicate code blocks that should be unified with a shared abstraction
4. **Leaky abstractions**: exposing internal details that should be encapsulated, or breaking existing abstraction boundaries
5. **Stringly-typed code**: using raw strings where constants, enums (string unions), or branded types already exist in the codebase
6. **Unnecessary JSX nesting**: wrapper Boxes/elements that add no layout value — check if inner component props (flexShrink, alignItems, etc.) already provide the needed behavior
7. **Unnecessary compatibility**: for every inventoried compatibility construct, identify the deployed, persisted, or externally consumed shape it protects. Verify that evidence against the base branch or its history, not only commits on the current branch.
8. **Intra-change legacy code**: a shape introduced earlier on the same unmerged branch is not legacy compatibility. If it never existed on the base branch and no external contract requires it, consolidate on the final shape rather than preserving adapters, versioned schemas, unions, or migration tests.
9. **Speculative scope**: flag extension points, fallback paths, and abstractions that are not required by a current caller or explicit requirement. Do not flag an explicit user requirement or a current extension contract merely because all future implementations are not present yet.

### Agent 3: Efficiency Review

Review the same changes for efficiency:

1. **Unnecessary work**: redundant computations, repeated file reads, duplicate network/API calls, N+1 patterns
2. **Missed concurrency**: independent operations run sequentially when they could run in parallel
3. **Hot-path bloat**: new blocking work added to startup or per-request/per-render hot paths
4. **Recurring no-op updates**: state/store updates inside polling loops, intervals, or event handlers that fire unconditionally — add a change-detection guard so downstream consumers aren't notified when nothing changed. Also: if a wrapper function takes an updater/reducer callback, verify it honors same-reference returns (or whatever the "no change" signal is) — otherwise callers' early-return no-ops are silently defeated
5. **Unnecessary existence checks**: pre-checking file/resource existence before operating (TOCTOU anti-pattern) — operate directly and handle the error
6. **Memory**: unbounded data structures, missing cleanup, event listener leaks
7. **Overly broad operations**: reading entire files when only a portion is needed, loading all items when filtering for one

## Phase 3: Reconcile and Fix Issues

Read the [commit](../commit/SKILL.md) skill before the first edit; it covers checkouts that other agents may share. Wait for all three reviews to complete, whether agents or you ran them. Aggregate their findings and verify each one against the code and comparison-base history before editing. Fix each verified issue directly.

If a finding is a false positive or not worth addressing, record the concrete evidence and move on. A narrower existing helper, branch-local history, or a generic claim of future compatibility is not sufficient evidence by itself. Trace consumers and normalization before claiming that accepted extensible input is unused or invalid.

## Phase 4: Final Acceptance Gates

Before declaring the change clean, verify:

- The review covered the committed branch diff and staged tracked changes, plus any unstaged or untracked files explicitly included by the user.
- Every newly added helper and repeated pattern has an explicit reuse or keep disposition.
- Every compatibility path protects a shape that existed outside the current unmerged change, or has an explicit external requirement.
- No compatibility layer remains solely for a shape introduced within this change.
- Shared utilities were considered as composable primitives, not only as complete replacements.
- Reuse did not broaden shared semantics, alter precedence, or leak domain-specific policy.
- Traversal through unknown linked objects, such as nested causes, is bounded or cycle-safe. Either safeguard is sufficient unless a concrete input-depth risk requires both.
- Targeted tests, type checks, or linters relevant to the fixes pass.

When done, briefly summarize what was fixed and the evidence for any intentionally retained compatibility or custom helper. If the code was already clean, confirm that only after all gates pass.

Commit the fixes under the commit skill and its review rules. This skill grants no push, amend or branch change.
