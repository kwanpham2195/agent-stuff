---
name: code-review
description:
  "Review committed, pull-request, or working-tree changes along two separate axes: repository
  standards and the originating spec. Use when the user asks to review a branch, PR, WIP changes, or
  changes since a named ref."
---

Two-axis review of the selected change set:

- **Standards** — does the code conform to this repo's documented coding standards?
- **Spec** — does the code faithfully implement the originating issue / PRD / spec?

The review task owner sizes and runs the review in step 4, then reports both axis outputs to the
thread or parent that asked for it. That requester keeps acceptance. Without authority for the
review, pause. A reviewer assignment never allows code edits, publishing, or messages to anyone
else.

Before dispatch, read [delegated execution](../delegated-execution/SKILL.md) and its current
[model policy](../delegated-execution/references/model-policy.md). For T3-owned reviews, follow
[T3 routing](../delegated-execution/references/t3-routing.md).

## Process

### 1. Select the review source

Use the source the user supplied. A pull request already supplies a base and a head: resolve both,
review the exact PR head SHA. Inspect it through the available forge or Git objects. Switch
branches only with authorization. A committed review uses the named commit, branch, tag, or merge-base. A WIP review includes
the working tree even when no committed base was supplied.

For a named fixed point, preserve the requested comparison semantics. The default committed-range
command is `git diff <fixed-point>...HEAD` (three-dot, comparing from the merge-base), with commits
from `git log <fixed-point>..HEAD --oneline`. If the user asks for an exact commit comparison or
supplies a two-dot range, use that exact range instead of silently substituting a merge-base
comparison.

For WIP changes, capture the committed range when a base exists, then inspect the working-tree
layers separately: `git diff` for unstaged changes, `git diff --cached` for staged changes, and
`git ls-files --others --exclude-standard` for untracked files. Include those paths in the review
scope and do not treat them as committed history.

Before going further, confirm every supplied ref resolves (`git rev-parse <ref>`) and that the
selected change set is non-empty. A bad ref or empty change set should fail here, before delegation
or the review axes.

### 2. Identify the spec source

Look for the originating spec, in this order:

1. A path the user passed as an argument.
2. The PR description and the issues it or the commit messages reference (`#123`, `Closes #45`,
   GitLab `!67`, etc.).
3. The request in this thread, and the owning work item's brief or acceptance contract when the task
   names one.
4. A PRD/spec file under `docs/`, `specs/`, or `.scratch/` matching the branch name or feature.
5. If nothing is found, ask the user where the spec is. A delegated reviewer returns the question to
   its parent instead. If there is no spec, do not launch a Spec reviewer; report "no spec
   available" under the Spec axis.

### 3. Identify the standards sources

Anything in the repo that documents how code should be written, such as `AGENTS.md`, `CLAUDE.md`,
`CODING_STANDARDS.md` or `CONTRIBUTING.md`, plus [coding-standards](../coding-standards/SKILL.md) as
the general rules. Where they conflict, the repo wins. Give reviewers the absolute path of each
source; they cannot see the parent's skill list.

On top of whatever the repo documents, the Standards axis always carries the **smell baseline**
below — a fixed set of Fowler code smells (_Refactoring_, ch.3) plus one local smell, Needless
Scaffolding, that applies even when a repo documents nothing. Two rules bind it:

- **The repo overrides.** A documented repo standard always wins; where it endorses something the
  baseline would flag, suppress the smell.
- **Always a judgement call.** Each smell is a labelled heuristic ("possible Feature Envy"), never a
  hard violation — and, like any standard here, skip anything tooling already enforces.

Each smell reads _what it is_ → _how to fix_; match it against the diff:

- **Mysterious Name** — a function, variable, or type whose name doesn't reveal what it does or holds. → rename it; if no honest name comes, the design's murky.
- **Duplicated Code** — the same logic shape appears in more than one hunk or file in the change. → extract the shared shape, call it from both.
- **Feature Envy** — a method that reaches into another object's data more than its own. → move the method onto the data it envies.
- **Data Clumps** — the same few fields or params keep travelling together (a type wanting to be born). → bundle them into one type, pass that.
- **Primitive Obsession** — a primitive or string standing in for a domain concept that deserves its own type. → give the concept its own small type.
- **Repeated Switches** — the same `switch`/`if`-cascade on the same type recurs across the change. → replace with polymorphism, or one map both sites share.
- **Shotgun Surgery** — one logical change forces scattered edits across many files in the diff. → gather what changes together into one module.
- **Divergent Change** — one file or module is edited for several unrelated reasons. → split so each module changes for one reason.
- **Speculative Generality** — abstraction, parameters, or hooks added for needs the spec doesn't have. → delete it; inline back until a real need shows.
- **Message Chains** — long `a.b().c().d()` navigation the caller shouldn't depend on. → hide the walk behind one method on the first object.
- **Middle Man** — a class or function that mostly just delegates onward. → cut it, call the real target direct.
- **Refused Bequest** — a subclass or implementer that ignores or overrides most of what it inherits. → drop the inheritance, use composition.

### 4. Run the review axes

Treat a change as small if it fits in one pass, changes about 150 lines or fewer across about
five files or fewer, and has no material correctness, security, privacy, compatibility or
concurrency risk. Use these dispatch rules:

1. If delegation is unavailable or unauthorized, the task owner reviews each available axis
   inline and keeps the evidence and findings separate.
2. For a small change, use one read-only reviewer for the available axes or review them inline.
   If the user requests independent axes, assign one reviewer per available axis.
3. For a larger change, assign one read-only reviewer per available axis.

The [code-review exception](../delegated-execution/references/model-policy.md#code-review-exception)
allows the two axis reviewers to run concurrently. Serialize them when a lower limit applies.
Reserve capacity for the full subtree under the
[model policy](../delegated-execution/references/model-policy.md#concurrent-subagents).
Each reviewer gets the exact changed head, diff, criteria, source scope, remaining budget,
required evidence and stop conditions. Reviewers may use read-only exploration help only when
their brief and the root reservation allow it under
[T3 exploration nesting](../delegated-execution/SKILL.md#t3-exploration-nesting).
The reviewer owns the verdict. The requester owns acceptance.

**Standards sub-agent prompt** — include:

- The full diff command and commit list.
- The list of standards-source files you found in step 3, **plus the smell baseline from step 3**
  pasted in full — the sub-agent has no other access to it.
- The brief: "Report — per file/hunk where relevant — (a) every place the diff violates a documented
  standard: cite the standard (file + the rule); and (b) any baseline smell you spot: name it and
  quote the hunk. Distinguish hard violations from judgement calls — documented-standard breaches
  can be hard, but baseline smells are always judgement calls, and a documented repo standard
  overrides the baseline. Skip anything tooling enforces. Findings only, no preamble."

**Spec sub-agent prompt** — include:

- The diff command and commit list.
- The path or fetched contents of the spec.
- The brief: "Report: (a) requirements the spec asked for that are missing or partial; (b) behaviour
  in the diff that wasn't asked for (scope creep); (c) requirements that look implemented but where
  the implementation looks wrong. Quote the spec line for each finding. Findings only, no preamble."

For consequential safety or compatibility assumptions, or an explicit impact review, read
[impact analysis](references/impact-analysis.md). Include its evidence in the applicable Standards
or Spec axis and preserve unverified risks as such.

**Optional adversarial review** — when the user requests it or the change carries a material risk named above, read [adversarial review](references/adversarial-review.md) after the axis runs finish.

When the user asks an agent to review and also change the work, follow
[review and fix](../delegated-execution/references/review-and-fix.md). Its edits are proposals until
the parent reads the diff and reruns the checks.

Route added-comment checks to the comment sweep in
[PR writing standards](../write-pr/SKILL.md#the-comment-sweep); do not duplicate that sweep
here.

### 5. Aggregate

Before drafting or materially revising the human-facing review report, read and apply
[Writing reviewable artifacts](../references/writing.md).

Check each consequential finding against the changed-head source. Drop refuted ones and say how many
were dropped and why. Label the ones you could not verify. Then present the two reports under
`## Standards` and `## Spec` headings. Do **not** merge or rerank findings across axes — the two
axes are deliberately separate (see _Why two axes_).

When an adversarial round ran, put its reconciled findings under their own `## Adversarial` heading.

End with a one-line summary: total findings per axis, and the worst issue _within each axis_ (if
any). Don't pick a single winner across axes — that's the reranking the separation exists to
prevent.

## Why two axes

A change can pass one axis and fail the other:

- Code that follows every standard but implements the wrong thing → **Standards pass, Spec fail.**
- Code that does exactly what the issue asked but breaks the project's conventions → **Spec pass,
  Standards fail.**

Reporting them separately stops one axis from masking the other.
