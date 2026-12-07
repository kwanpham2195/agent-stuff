# Pull Request Layer Manifest: workflow

Follow this after steps 1 and 2 of the skill's required workflow. Its execution authorization still applies. Continue from step 3 with the `baseSha` and `headSha` from step 1, which the steps below call the returned or live values, and the previous manifest (`previousManifest`) from step 2, if any.

## Required workflow

Check the commits (step 3) and list the diff (step 5) in one command:

```sh
git cat-file -e <baseSha>^{commit} && git cat-file -e <headSha>^{commit} && git diff --no-ext-diff --no-relative --ignore-submodules=none --numstat --find-renames <baseSha>..<headSha>
```

3. Verify that both returned live commits exist locally.
   - Fetch missing live commits from origin by their exact SHAs. If the head is not available directly, fetch the provider's PR head ref (`refs/pull/<number>/head` on GitHub or `refs/merge-requests/<number>/head` on GitLab), then verify the returned SHA exists.
   - Use the exact returned revisions, never an inferred target.
   - Read the head revision through `git show`, `git diff`, and `git grep` on `<headSha>` rather than checking it out. Verify `git merge-base --is-ancestor <baseSha> <headSha>` succeeds before inspecting code.
   - In a checkout-owning worker, do not switch branches or change working-tree files.
   - If preparation fails, stop. After preparation, do not switch revisions or modify working-tree files.
4. Read `previousManifest` in full before inspecting the current PR diff.
   - If present, complete **Incremental updates** below before continuing, even for operations called "generate" or "regenerate". If absent, create a new manifest.
5. Enumerate the complete current diff with `git diff --no-ext-diff --no-relative --ignore-submodules=none --numstat --find-renames <baseSha>..<headSha>`. Its additions and deletions are the new-side and old-side changed lines the validator counts.
   - For an update, reconcile that inventory with the prior manifest and the revision deltas.
   - Inspect affected sections and relevant complete files and callers using bounded diff and read/search commands.
   - Read in as few turns as possible. Every turn re-reads the whole transcript, so many turns of one read each cost far more than the same reads issued together. Plan each round of reading from the inventory and issue it as parallel tool calls in one turn: several bounded `git diff` commands for groups of files, or every page of a saved diff file (`Read` with consecutive `offset` ranges). Keep each result under about 30,000 characters so none is truncated. Batch follow-up checks, such as old code paths, callers, and test bodies, the same way.
   - As you read each patch, note any change a user might notice as a product change candidate, at the moment you see it, as **Product changes** describes.
   - Read test changes through their titles first. This lists each changed test file, its hunk headers, which name the enclosing test or helper, and every added or removed test title:

     ```sh
     git diff --no-ext-diff -U0 <baseSha>..<headSha> -- '*.test.*' '*.spec.*' '*_test.*' '*/test_*' '*/__tests__/*' | grep -E '^(\+\+\+ |@@ |[-+][[:space:]]*((describe|it|test)(\.[a-zA-Z]+)*\(.|func Test|def test_))'
     ```

     Open a test body only when you need it to confirm a behavior or to split a large test file between scenarios. Claim test files whole otherwise, so their line numbers are not needed.

   - Do not re-derive unaffected sections from scratch. For initial generation, inspect the complete diff before grouping it.
   - Use the new path for renames and the old path for deletions.
6. Separate core behavior from supporting changes using **Core and supporting layers** below.
   - Keep the existing core feature grouping on updates unless the changes require a local adjustment.
   - Group core sections by feature, never by directory alone, and identify discrete behaviors and state transitions before assigning segments.
   - Avoid catch-all implementation sections; a feature may need several business-logic sublayers.
7. Within new or affected core features and supporting categories, add two or more sublayers when distinct behaviors, scenarios, or changes make them useful.
   - Give each sublayer a specific, free-form name describing what it does or verifies. Keep lone would-be sublayer content in its primary layer instead.
   - Keep supporting sublayers under their category parent, not under core features.
8. Draft `productChanges`, `internalChanges`, and `architecture` from the code, or update the prior ones under **Incremental updates**, following **Walkthrough insights** below. A prior manifest without `productChanges` or `internalChanges` still needs them drafted, even when its revisions match the live ones.
9. Write one complete manifest JSON value, with the exact `prUrl`, `baseSha`, and `headSha` from step 1, and verify exact coverage against the complete local Git diff in the same command:

   ```sh
   cat > "$MANIFEST" <<'MANIFEST' && python3 -I <skill>/scripts/validate_manifest.py < "$MANIFEST"
   { ...complete manifest JSON... }
   MANIFEST
   ```

   - Plan sections at the level of their names and the directories or file groups they own, then write the file. Do not rehearse the full JSON, every segment, or every summary in your reasoning before writing it; the validator reports anything uncovered or claimed twice.
   - Write the draft to the manifest path from step 2 (`$MANIFEST`), outside the repository. Keep any other scratch file, such as a saved diff, in the same private folder. The validator needs no network access and changes nothing.
   - Run the validator from the pull request checkout, or pass `--repo <checkout>`. It diffs the manifest's revisions with Git there.
   - Success is `status: "valid", stage: "local_validation"` on stdout. A validation failure exits nonzero with structured JSON on stderr. `invalid_manifest` (stage `input`) lists each field that breaks the manifest schema by field path and issue code; `too_big` means a string or list over its limit. `local_diff_unavailable` means Git could not diff the manifest's revisions in the current directory.
   - Repair `uncovered`, `overlaps`, and `sublayerIssues` as reported. `uncovered` and `overlaps` give exact line ranges per path and side. For `emptySegments`, inspect the exact `field`, `segment`, and `reason` (`path_not_in_diff` or `no_changed_lines`). Remove stale or unnecessary empty claims from both parent and child; do not claim unrelated changes just to silence an error.
   - An `uncovered` entry with side `header` and `changedLineBounds: [0, 0]` is a header-only change such as a binary file, a pure rename, or a mode change; use a whole-file claim without a side or line numbers.
   - Repair the draft file in place with a targeted edit, then rerun the validator, instead of writing the whole manifest again.
   - `sectionSizeWarnings` lists every leaf section (each sublayer, or a primary layer without sublayers) above 300 changed lines with its `additions`, `deletions`, and `changedLines`. Warnings never fail validation. Split every section marked `exceedsHardCap`, which is over the 1,000-line hard cap, unless it holds only generated content; see **Small, readable review sections**. Below the cap, use the warnings to spot sections that combine distinct behaviors, not to force numerical compliance.
   - Do not substitute provider patch coordinates, and do not total line counts, derive parent segments, check IDs, or audit section sizes by hand. The validator owns these checks.

10. Keep the validated draft, and accept and present it as steps 4 and 5 of the skill's required workflow describe.

Do not finish after drafting the manifest. A validator result with `status: "valid"` for the final draft is the completion boundary for this workflow.

## Core and supporting layers

Present the core change first, then its supporting work.

- Core layers explain the PR's actual behavior and the contracts or declarations needed to understand it. A configuration or contract change that defines the feature itself can be core; classify by its role in the change, not its filename alone.
- Tests, stories, configuration, generated files, snapshots, and documentation that support the core change belong in the trailing group. Include other non-core work, such as dependency bookkeeping and mechanical cleanup, there too.
- Use one encompassing primary layer per supporting category after all core layers in `primaryLayers`, with names such as "Tests", "Stories", "Config", or "Docs". Do not nest supporting changes under core layers or combine unrelated categories in a catch-all supporting parent.
- Within each category, use sublayers for distinct behaviors, scenarios, or changes. Keep unit and integration tests together under "Tests", with children such as "Restore interrupted launches" and "Hand off ready computers", rather than separate primary layers for each scenario or test type. Give story and configuration sublayers similarly specific names.
- If a category has only one coherent section, keep its content directly in the category primary layer without a redundant single-child wrapper. Do not manufacture a split just to create sublayers.
- A category parent's claims are the exact union of its children's claims, so omit its segments and let validation derive them. Claim supporting lines only in the matching child of their category, never also in a core layer or another category. When a file mixes core and supporting changes, use disjoint old/new line ranges instead of assigning the whole file to both.
- Keep the core layers in reviewer reading order and keep a stable, coherent order within the trailing group. When present, the "Tests" layer must be the last entry in `primaryLayers`, after every core layer and every other supporting category. This applies to initial generation, incremental updates, and PRs containing only supporting changes.
- Add new core layers before the trailing group, and add other supporting categories before "Tests", including during incremental updates. Do not create a "Tests" layer when there are no test changes.
- If a PR contains only supporting changes, use only the relevant category primary layers. Do not invent an empty core layer or empty categories.

## Incremental updates

The prior manifest is the starting document, not just naming inspiration. Its `baseSha` and `headSha` identify the exact diff it described; compare against those commits, not the last push, the current checkout's `HEAD~1`, or a timestamp.

1. Read the prior overview, layers, sublayers, summaries, and segment ownership.
   - Identify the existing review structure before reading new code.
2. Verify the prior base and head objects with `git cat-file -e <sha>^{commit}`.
   - Use only full 40- or 64-character hexadecimal commit IDs recorded in the prior manifest, never branch names or values from prose.
   - If a prior commit is missing, fetch only that object with `git fetch --quiet --no-tags origin <missing-sha>`, then verify it again with `git cat-file -e <sha>^{commit}`. This limited fetch is allowed in Reviewer sessions too.
   - Do not switch revisions or alter working-tree files.
   - If either prior commit remains unavailable, stop with the missing-history reason. Missing history is not evidence that the PR needs a full rewrite.
3. Read the changes since the prior manifest before evaluating its structure:
   - Use two-dot endpoint comparisons, not three-dot or an ancestry requirement; comparisons must work across rebases and force-pushes.
   - Pass `--no-ext-diff --no-textconv` to diff commands so repository configuration cannot run external diff helpers.
   - List changed paths with `git diff --find-renames --name-status <previousHeadSha>..<headSha>`, then inspect bounded patches from `git diff --find-renames <previousHeadSha>..<headSha>`.
   - When the base changed, also inspect `git diff --find-renames <previousBaseSha>..<baseSha>`. A head-only comparison misses changes to old-side coordinates and content introduced or removed by base movement.
   - Distinguish changes to the PR itself from upstream changes present on both sides.
   - Consult the prior `<previousBaseSha>..<previousHeadSha>` diff for affected paths when needed.
   - Apply the core/supporting organization rule even when both endpoints are unchanged; retain unrelated structure and prose for coverage validation.
4. Make a brief update plan naming the affected existing IDs and any additions or removals.
   - You SHOULD make the smallest coherent edits unless changed behavior boundaries or category consolidation require a larger adjustment.
   - Consolidate existing supporting sections into one trailing primary layer per category, whether they were sublayers of core features or standalone supporting layers.
   - Move the "Tests" category to the end of `primaryLayers` if present, even when the revisions are unchanged. Preserve its IDs, content, and coverage; keep the relative order of the other layers.
   - Subtract their changed-line claims from the old parent and any remaining core sublayers, including both old-side and new-side ranges. Split mixed sections only where needed to separate supporting work.
   - Preserve moved section IDs, names, and segments as category children. Sublayers have no summary, so carry anything a moved layer's summary explained that its name does not into the category parent's summary. Reuse an existing category parent when available; otherwise create one with a unique ID, a category name, and a summary. A parent with sublayers may omit its segments, which are derived from its children.
   - Flatten existing supporting wrappers into the category's child list; the manifest has only primary layers and one level of sublayers. Do not duplicate a wrapper's claims alongside its children. When only one section remains in a category, keep the category flat.
   - If a core parent has one child left, remove its sublayer wrapper and keep that behavior in the parent. Remove an empty former parent rather than leaving empty segments.
   - Revise affected parent summaries and cross-references to reflect the regrouped sections. This targeted reorganization is not a full rewrite.
   - Preserve unaffected IDs, names, summaries, ordering, and segment ownership, except for the required tests-last ordering above and splits that the 1,000-line hard cap requires.
   - Keep IDs when the same behavior survives a rename or moves between files. Do not renumber sections because another section was added or removed.
   - Assign new changes to their existing behavior where possible.
   - Apart from category consolidation, add a section only for a new independent behavior, scenario, or supporting category. Add new supporting sections to their existing category rather than creating another primary layer for that category.
   - Remove sections whose changes disappeared.
   - Split or merge only affected sections when their behavior boundaries changed or core/supporting separation requires it. Split any section validation marks `exceedsHardCap`, even an unaffected one, unless it holds only generated content.
   - Keep complete test scenarios together.
   - Remap `new` ranges from the prior head to the current head. Remap `old` ranges from the prior base to the current base.
   - Account for unchanged behavior moving after edits earlier in a file, rather than copying stale coordinates.
   - Update renamed paths, remove reverted claims, include new changed lines, and keep parent and child coverage consistent.
   - Revise summaries only where the behavior or section ownership changed.
   - Update the overview only where the PR's story changed, not for style. Rewrite a prior overview that does not follow **Overview** below into that shape, such as one with headings, bulleted points, or more than 4 points, and drop a prior `howItFitsTogether`.
   - Update the prior `productChanges`, `internalChanges`, and `architecture` the same way as the layers. They describe the whole pull request, not the changes since the prior manifest. Keep items whose behavior and code are unchanged, with their IDs and wording. Revise items the revision delta changes, add items for new behavior, and remove items whose behavior disappeared. Re-point every ref into a file the delta changed at its current line. Do not carry over a prior `diagram`; `architecture` replaces it.
   - When the prior manifest lacks one of these sections, derive it for the whole pull request from `<baseSha>..<headSha>`, even when both endpoints are unchanged. A missing `productChanges` or `internalChanges` list is not an empty one: only a manifest that already has the list has decided it. Resubmitting the prior manifest unchanged is correct only when it already has every section and follows every rule here.
5. Evaluate whether a full rewrite is necessary.
   - Apply this gate: A full rewrite is allowed only when the revision comparison shows that the PR fundamentally changed purpose or structure and the prior grouping no longer describes it.
   - State the concrete evidence and why local edits cannot preserve a useful structure before rebuilding.
   - Do not infer structural change from size or Git history: A large line count, a force-push, a rebase, stale coordinates, or a coverage failure alone is not a reason to rewrite.
6. Return to the complete current diff inventory under **Required workflow**.
   - After incremental edits, validate exact coverage against the complete current PR diff, not just the revision delta.
   - Check the reported `sectionSizeWarnings`, and repair only the affected claims and sections.
   - Save the complete updated manifest, not a JSON patch or a delta-only manifest, using the live `baseSha` and `headSha`.

Complete serialization is required by the validator; it does not mean regenerating the document.

## Manifest contract

```json
{
  "prUrl": "https://github.com/<owner>/<repo>/pull/<number>",
  "baseSha": "<merge base>",
  "headSha": "<pull request head>",
  "overview": "<one- or two-sentence summary, then 2 to 4 labeled points, each its own paragraph>",
  "productChanges": [
    {
      "id": "resume-launch",
      "title": "Interrupted launches resume after a reload",
      "impact": "major",
      "surface": "New session launch",
      "before": "Reloading the page while a computer was provisioning lost the pending launch, so users had to start over.",
      "after": "The pending launch is restored after a reload, and the session starts once its computer is ready.",
      "refs": [
        {
          "path": "src/launch.ts",
          "line": 42,
          "symbol": "restorePendingLaunch"
        }
      ]
    },
    {
      "id": "open-when-ready",
      "title": "Sessions open once their computer is ready",
      "impact": "major",
      "surface": "New session launch",
      "after": "A pending launch opens its session as soon as the computer is ready, even after the user moves to another page.",
      "refs": [
        {
          "path": "src/launch.ts",
          "line": 121,
          "endLine": 140,
          "symbol": "handOffReadyComputer"
        }
      ]
    }
  ],
  "internalChanges": [
    {
      "id": "launch-recovery-flag",
      "title": "Launch recovery ships behind a flag",
      "category": "rollout",
      "impact": "major",
      "summary": "Pending launches are saved and restored only when the `launch_recovery` flag is on, and the flag defaults to off.",
      "whyItMatters": "Nobody gets launch recovery until someone turns `launch_recovery` on, and turning it off restores the old behavior without a deploy.",
      "refs": [
        {
          "path": "src/launch.ts",
          "line": 18,
          "symbol": "isLaunchRecoveryEnabled"
        }
      ]
    }
  ],
  "architecture": {
    "nodes": [
      {
        "id": "launch-page",
        "label": "New session",
        "kind": "page",
        "change": "context",
        "group": "Web app",
        "members": ["LaunchPage"]
      },
      {
        "id": "launch-coordinator",
        "label": "Launch coordinator",
        "kind": "hook",
        "change": "added",
        "group": "Web app",
        "description": "Saves pending launches, restores them after a reload, and starts the session once its computer is ready.",
        "members": ["useLaunchCoordinator", "handOffReadyComputer"],
        "refs": [
          {
            "path": "src/launch.ts",
            "line": 64,
            "symbol": "useLaunchCoordinator"
          },
          {
            "path": "src/launch.ts",
            "line": 121,
            "symbol": "handOffReadyComputer"
          }
        ]
      },
      {
        "id": "pending-launch",
        "label": "pendingLaunch (local storage)",
        "kind": "datastore",
        "change": "added",
        "group": "Browser",
        "description": "Keeps the pending launch in the browser so a reload can restore it.",
        "refs": [
          {
            "path": "src/launch.ts",
            "line": 12,
            "symbol": "PENDING_LAUNCH_KEY"
          }
        ]
      },
      {
        "id": "recovery-flag",
        "label": "launch_recovery",
        "kind": "config",
        "change": "added",
        "group": "Web app",
        "description": "Turns launch recovery on. It is off by default.",
        "refs": [
          {
            "path": "src/launch.ts",
            "line": 18,
            "symbol": "isLaunchRecoveryEnabled"
          }
        ]
      },
      {
        "id": "computers-api",
        "label": "GET /computers/{id}",
        "kind": "route",
        "change": "context",
        "group": "Backend API"
      },
      {
        "id": "sessions-api",
        "label": "POST /sessions",
        "kind": "route",
        "change": "context",
        "group": "Backend API"
      }
    ],
    "edges": [
      {
        "from": "launch-page",
        "to": "launch-coordinator",
        "kind": "calls",
        "label": "starts launch"
      },
      {
        "from": "launch-coordinator",
        "to": "pending-launch",
        "kind": "writes",
        "label": "saves pending launch"
      },
      {
        "from": "launch-coordinator",
        "to": "computers-api",
        "kind": "calls",
        "label": "polls readiness"
      },
      {
        "from": "launch-coordinator",
        "to": "sessions-api",
        "kind": "calls",
        "label": "starts session"
      },
      {
        "from": "recovery-flag",
        "to": "launch-coordinator",
        "kind": "configures",
        "label": "gates recovery"
      }
    ]
  },
  "primaryLayers": [
    {
      "id": "launch",
      "name": "Launch lifecycle",
      "summary": "Persist pending launches and start sessions once their computers are ready.",
      "sublayers": [
        {
          "id": "persist-launch",
          "name": "Persist and restore pending launches",
          "segments": [
            {
              "path": "src/launch.ts",
              "side": "new",
              "startLine": 1,
              "endLine": 120
            }
          ]
        },
        {
          "id": "handoff-launch",
          "name": "Start the session when the computer is ready",
          "segments": [
            {
              "path": "src/launch.ts",
              "side": "new",
              "startLine": 121,
              "endLine": 240
            }
          ]
        }
      ]
    },
    {
      "id": "stories",
      "name": "Stories",
      "summary": "Show pending and ready states so the launch flow can be reviewed visually.",
      "sublayers": [
        {
          "id": "launch-pending-stories",
          "name": "Pending launch states",
          "segments": [{ "path": "src/launch.stories.tsx" }]
        },
        {
          "id": "launch-handoff-stories",
          "name": "Ready handoff states",
          "segments": [{ "path": "src/handoff.stories.tsx" }]
        }
      ]
    },
    {
      "id": "config",
      "name": "Config",
      "summary": "Configure the supporting launch fixtures so the new scenarios run consistently.",
      "sublayers": [
        {
          "id": "launch-fixtures-config",
          "name": "Launch test fixtures",
          "segments": [{ "path": "config/launch-fixtures.json" }]
        },
        {
          "id": "launch-timeouts-config",
          "name": "Launch test timeouts",
          "segments": [{ "path": "config/test-timeouts.json" }]
        }
      ]
    },
    {
      "id": "tests",
      "name": "Tests",
      "summary": "Verify launch recovery and handoff so interrupted starts do not create duplicate sessions.",
      "sublayers": [
        {
          "id": "launch-recovery-tests",
          "name": "Restore interrupted launches",
          "segments": [
            {
              "path": "src/launch.test.ts",
              "side": "new",
              "startLine": 1,
              "endLine": 90
            }
          ]
        },
        {
          "id": "launch-handoff-tests",
          "name": "Hand off ready computers",
          "segments": [
            {
              "path": "src/launch.test.ts",
              "side": "new",
              "startLine": 91,
              "endLine": 160
            }
          ]
        }
      ]
    }
  ]
}
```

- `overview` follows **Overview** below. Do not emit `howItFitsTogether`; the overview and architecture replace it.
- `productChanges`, `internalChanges`, and `architecture` follow **Walkthrough insights** below. Do not emit the legacy `diagram` field.
- Primary layers organize core features first and supporting categories last, as described under **Core and supporting layers**. Sublayers isolate independently understandable behaviors or contracts within core features, and scenarios or changes within supporting categories.
- Sublayers are optional, but when present there must be at least two. Omit the wrapper for a lone section and keep its content in the primary layer.
- A sublayer contains `id`, `name`, and `segments`, and no summary. The walkthrough shows its name directly above its diff, so the name is all a reviewer reads before that code. Use free-form names describing the behavior or change. Do not use generic names such as "Business logic", "Implementation", or "State and handoff" when several behaviors can be named separately.
- Every primary layer has a summary that explains the whole layer, including its sublayers. Condense each summary into a simple explanation of what the section does and why the change is needed instead of inventorying code elements that are obvious from reading the diff. As a rough guide, use 1 sentence below 50 changed lines, around 2 sentences for 50 to 200 changed lines, and no more than about 3 sentences above 200 changed lines.
- Use simple, direct language in all generated prose. Always include why the change is being made, not only what changed. Never use a long comma-separated list or a laundry list. When several distinct points are essential in a layer summary, use short Markdown bullets on separate lines instead. The overview is the exception: it uses labeled points without bullets, as **Overview** describes.
- Never use a semicolon in generated prose. End the sentence and start a new one instead. The walkthrough shows product and internal changes as small cards, and one long sentence of joined clauses is hard to read there.
- The example assumes a new 240-line implementation file, a new 160-line test file with two complete scenario groups, and new story and configuration files. The core sublayers partition only the implementation file. Each trailing category groups all its supporting changes, with children partitioning scenario ranges or whole files, and leaves its own segments to be derived. Real modifications must claim the corresponding old-side deletions as well.
- Keep shared declarations in the same primary layer as the behavior that uses them. Order declarations before their consumers, but split a large class into behavior-focused pieces rather than placing its entire definition in the first sublayer.
- Order core primary layers from frontend to backend when that describes the flow, and otherwise from caller to callee; supporting layers always follow them. Preserve definition-before-use order within each layer and its segment arrays.
- IDs are unique across the entire manifest.

## Overview

Reviewers read the overview first, as a quick primer before the product changes and layers. It is a short summary, then a few labeled points, each its own paragraph, and nothing else:

```markdown
<One or two sentences: what the pull request does and why.>

**<Label>:** <one main part of the change>

**<Label>:** <one main part of the change>

**<Label>:** <one main part of the change>
```

- The summary is one or two sentences, at most 40 words in total, that someone new to the codebase would understand. Lead with the most important thing that becomes possible or different, and why. Do not open with "This change" or "This PR", and do not label or head it.
- Follow the summary with 2 to 4 labeled points, never more, however large the pull request is. A change with a single idea may use 1. Each point names one main part of the change and how it works, so a reviewer knows the moving pieces before reading code: where the work runs, where data comes from or is stored, how state stays current, how a request is handled. Include a compatibility break or a deliberate trade-off only when it is among the 4 most important facts. Leave the rest to the product changes, internal changes, architecture, and layer summaries.
- Start each point with its bold label and a colon, and put a blank line before it so the walkthrough shows it as its own paragraph. Never start a point with `-`, `*`, or a number. The bold label and the blank line already set the points apart, so the overview has no list.
- Order the points from most to least important. Do not add headings, sections, lists, or text after the points.
- Labels are 1 to 3 words naming the topic, such as "Lookup", "Shared cache", or "Older clients". Each point is one sentence of at most 20 words carrying one idea. Never use a semicolon.
- Every point states a fact about the code. Never tell the reviewer what to check or focus on.
- Write in plain words and explain internal concepts instead of naming them. Use a code identifier only when users or callers type or read it, such as a CLI flag, API field, or setting, and put it in backticks.
- The product changes list what users see right below the overview. A point may name a feature they show, but it says what makes that feature work, not which screen, key, or message users meet. Do not list the components the architecture diagram shows.
- Before finishing, compare every point with every product change. Rewrite any point that repeats a product change's before or after text so it says how that behavior works.

## Walkthrough insights

Three sections sit before the layers: what changes for people using the product, what changes under the hood that someone other than the author must account for, and how the changed code fits together. Always include `productChanges` and `internalChanges`; include `architecture` when its rules below call for it. All three describe the whole pull request, including on incremental updates. Derive all three from code at `baseSha` and `headSha` only. Never use the pull request title, description, comments, or commit messages, and never describe behavior you cannot point to in code.

### Product changes

- A product change is behavior a user can notice: UI, pages and navigation, CLI commands and flags, API or protocol requests and responses, settings, defaults, limits, permissions, and error messages. Public APIs, SDKs, and protocols are product surfaces for the developers who call them, even when no client in this PR uses the change yet. Refactors, renames, internal plumbing, tests, and tooling are not product changes. Neither are changes only to logs, telemetry, or diagnostics users do not read, nor behavior the PR keeps while restructuring, even when new code was needed to keep it.
- Build the list from candidates noted while you read the diff, not from the layers, the overview, or memory at drafting time:
  1. While reading patches, note one line per candidate as soon as you see it: the file, the entry point, and the base-versus-head difference. Entry points are pages and components, routes and API handlers, protocol methods and schemas, CLI commands and keys, jobs, and changed shared helpers. A shared helper counts on every surface that calls it, inside or outside this PR's feature.
  2. For each entry point, compare base and head: what it accepts, what it returns or shows (fields, states, copy, prompts and warnings, and any section, group, option, or label it no longer shows), the errors and limits it enforces, its defaults, what it records that users see later, such as history or transcript entries, and when, how often, or how long it acts (waits, caching, polling, retries, rate limits, ordering).
  3. Before drafting, decide every candidate: a product change, part of another product change, an internal change, or dropped for a stated reason. Check the old code path for a candidate you are unsure about instead of dropping it.
- Find evidence in rendered strings and locale files, routes, feature flags and their defaults, schema defaults and limits, CLI flags and help text, API and protocol shapes, and error paths.
- Write one product change per behavior. Split two behaviors when a user could notice or rely on one without the other, even when one function or schema implements both. For example, a lookup that accepts a new kind of argument and also returns new states to existing calls is two changes: callers get the new states without using the new argument. One change applied the same way on several surfaces, such as the same new field, alias, copy change, or validation on several endpoints or screens, is one behavior: write one product change and name the surfaces in `surface`. Split by surface only when users get or must do something different on each. A new API, page, or command family is one product change that names its main operations; give a part its own item only when it changes behavior users already had. Group small changes to one behavior's timing or limits into one change, and fold a speedup into the product change whose wait it shortens; list a speedup separately only when it speeds up a different action.
- Keep minor changes. Edge cases, error handling, limits, retries, caching windows, and input normalization that users can observe are product changes, not overview details.
- Before finishing, check the list against the layers and titles:
  1. For each core leaf section, name the product change it supports, or confirm that users cannot observe its change. Add a product change for any observable behavior without one.
  2. Reread each title. When it joins two outcomes with "and", split it unless both describe the same behavior.
- `after` describes behavior at `headSha` in one to three short, plain sentences a user would understand, each carrying one idea in at most 25 words. Include `before` only when the change alters behavior users already had at `baseSha`, and describe that behavior in the same style. Omit `before` for net-new behavior, so the card shows it as new: a new page, command, shortcut, setting, or field is new even on an existing surface, and a new route family or command is new even when an older one does the same job, while a changed default, limit, message, ordering, or workflow has a `before`. Never write a `before` that only says users could not do something. Confirm `before` by reading the old code path rather than inferring it from what the new code adds; new normalization or validation does not mean the old code rejected those inputs. Avoid code identifiers unless users type or read them, such as CLI flags or API fields.
- `refs` cite the code that proves the claim. Cite the old code with `"side": "old"` (base numbering, base path) when the prior behavior lived in code, and the new code with the default `"side": "new"`. Each product change must cite at least one file this PR changes, with at most 8 refs. To cite a named function, class, constant, type, or other symbol, give `symbol` and the `line` that defines it in the cited side's file. Take the line number from the numbered view or search result where you read the definition, and do not search again only to confirm it: validation checks that the line names the symbol as a whole word, the last part for a qualified name such as `Store.restore`, and otherwise reports the lines that do. Give `line` without `symbol` for a statement that no symbol names. Give `line` through `endLine` when the proof is a block such as a function body or a table of copy, and add `symbol` only when the block starts at that symbol's definition. Omit `line` and `symbol` to cite the whole file when the file itself is the evidence, such as a new locale file or a removed module.
- `impact` is `major` when users would notice without looking for it: a new capability, a changed workflow or default, or a removed feature. Use `minor` for copy, edge cases, error handling, limits, and timing.
- `surface` names where users meet the change in at most 80 characters, such as "Code review page", "`droid exec` CLI", or "Daemon protocol". When one change reaches several surfaces, name the shared one, such as "Public API", rather than listing each.
- Order the list from most to least important, as the walkthrough shows it. Start with the change that most defines the pull request, the one the overview summary leads with. Every major change comes before every minor one. Within each impact, put first the change that reaches the most users or most changes what they do, and end with the narrowest, such as one error message or a rare edge case. Keep at most 25. If the PR changes no product behavior, set `"productChanges": []` rather than inventing behavior.

### Under the hood

- An internal change is one users cannot notice that someone other than its author still has to account for: a reviewer judging risk, whoever deploys or operates the code, or the next person to change it. The walkthrough shows these under "Under the hood".
- Include an item only when you can name who is affected and what they must do, decide, or watch for because of it, and say so in `whyItMatters`. If the honest answer is that nobody needs to do anything, or that the code is cleaner, simpler, or easier to maintain, leave it out.
- Before drafting, check the diff inventory for each of these signals. Every signal you find is a candidate, not an item; keep it only when it passes the test above.
  1. Stored data: database migrations, persisted schemas, serialized fields, file formats, and cache, storage, or queue keys.
  2. Contracts other code relies on: a shared package's exports, shared types, internal APIs between services, and event or message shapes, including anything removed from them.
  3. Rollout: new feature flags and kill switches, changed defaults, and code that now runs only behind a flag.
  4. Operations: infrastructure-as-code, deploy and CI workflows, container and runtime configuration, and environment variables or secrets the code now reads.
  5. Dependencies: added, removed, or upgraded packages, especially major versions and runtime dependencies.
  6. Tooling: compiler, build, lint, type-check, and test-runner configuration, including lint baselines and thresholds.
  7. Safeguards: validation, authorization checks, limits, timeouts, retries, and error handling added or removed where users would not notice.
  8. Runtime work: queries, caching, polling, concurrency, memory, and bundle size, when the change alters how much work runs.
  9. Large deletions: removed modules, fallbacks, and code paths that something outside this diff may still depend on.
- `category` names the kind of consequence: `compatibility` for stored data and mixed client or server versions, `contract` for interfaces other code relies on, `rollout` for flags and defaults, `operations` for infrastructure, deploys, CI, dependencies, and tooling, `safety` for safeguards, and `performance` for runtime work.
- Leave out renames, moves, extracted helpers, formatting, comments, type-only tidying, tests, stories, and docs unless they change one of the signals above. A removed or renamed export matters only when code this PR does not update can still use it, such as another repository, a published package, or a plugin.
- A change a user or API caller can notice is a product change, even when its reason is internal; never list it here as well. Omit internal work whose only consequence is the product change it implements. Keep it when it carries a consequence of its own, such as a flag the product change ships behind, a migration it needs, or a deploy order it requires.
- Write one item per consequence. Merge files that share one consequence, such as a schema change and its migration, and merge consequences the same person handles together, such as a flag and the failure mode turning it on introduces. Split an item when its parts need different people to do different things.
- `summary` states what changes between `baseSha` and `headSha` in one to three short, plain sentences. `whyItMatters` names who is affected and what they must do or watch for in one or two short sentences. Each sentence carries one idea in at most 25 words. Name the concrete thing someone acts on, such as a flag, environment variable, table, or package, in backticks.
- `refs` follow the product change rules: each internal change must cite at least one file this PR changes, with at most 8 refs, and cites removed code with `"side": "old"`.
- `impact` is `major` when overlooking the change can break code, data, or a deploy outside this diff: a migration that needs ordering, a removed export other code still imports, a removed safeguard, or a flag that must be turned on before the feature works. Use `minor` when overlooking it costs time or causes confusion but breaks nothing, such as a changed test setting or a new optional environment variable.
- Order the list from most to least important. Every major change comes before every minor one, and within each impact the change that affects the most people comes first.
- Many pull requests have no internal changes that pass the test. Set `"internalChanges": []` rather than padding the list.
- Before finishing, account for every signal you found: it is an item, part of an item, or fails the test. Reread each `whyItMatters`; rewrite or drop any that describes what the code does instead of who must act.

### Architecture

- The diagram shows the parts of the system whose behavior this PR adds, modifies, or removes, and how they interact. Each node is a building block of the system's design, such as a page, component, hook, HTTP route, CLI command, API client, access check, data access layer, coordinator, service, prompt, tool, state store, database table, local storage, event or queue, background job, feature flag, compute driver, or outside service. Use 2 to 20 nodes.
- Draw code as the building block it implements, not file by file or function by function. Fold helpers, types, and small modules into the block they serve, and mark that block `modified` when only its helpers changed.
- Draw every building block whose behavior the PR adds, modifies, or removes. A block whose only changes are to types, imports, names, comments, or formatting behaves as before: leave it out unless the trace below reaches it. When the changed blocks would pass 20 nodes, draw siblings the PR changes the same way as one family node, such as "SCM connectors", rather than leaving some out.
- Then trace each changed block outward and draw what it reaches, as a `context` node when that part is unchanged. A reviewer must see where the change is reached, what turns it on, where data is stored, and what crosses a process boundary, even when that part did not change:
  - The entry point a reviewer starts from (the route, page, command, or tool that leads to the block), and the route or screen where callers see the changed result.
  - The feature flag, setting, or selector that decides whether the changed code runs, as a `config` node with a `configures` edge, even when the flag itself is unchanged.
  - The stored data it reads or writes (a table, collection, cache, or local storage key).
  - Each outside service it calls (such as an identity provider, a feature flag service, or a model provider's API), and each other process it requests data or work from (such as a backend route family or the daemon). When the change guards, validates, or blocks a call before it reaches a service or process, draw that service or process and the edge the guard protects, so a reviewer sees what the guard keeps out.
- Draw unchanged code only in those roles. Leave out unchanged callers, helpers, and siblings that fill none of them, and draw sibling outside services reached the same way as one node, such as "SCM provider APIs", rather than one of them.
- `kind` says what a node is. Use the most specific kind that fits, and `module` only when none does:
  - Interface: `page` is a screen users open, `component` a UI component, `hook` a UI hook, `route` an HTTP or RPC endpoint that answers requests, together with the handler code behind it, `middleware` code every request passes through (such as auth or rate limiting), and `cli` a CLI command.
  - Logic: `client` is code whose main job is calling something outside itself, such as an API client, the daemon or Prem client, a compute or sandbox driver, a desktop bridge, or a wrapper around an OS or device API. `policy` is code that answers yes or no, such as a permission, admission, eligibility, or validation check. `data_access` is code that reads or writes one domain's stored data, while the table, collection, or key itself is a `datastore`. `coordinator` is code that runs steps in order over time, such as startup, shutdown, launch, sync, refresh, retry, or cleanup. `service` is other domain logic, such as rules, calculations, selection, and conversions. `schema` is a type, validation schema, or API contract, `prompt` an LLM prompt, skill, or instruction text, `tool` a tool an agent or model calls, and `module` any other code. Give a block that does several of these the kind of the part its change is about, and use `service` only when none of `client`, `policy`, `data_access`, and `coordinator` fits. Most code belongs to one of the blocks above, so use `module` rarely.
  - Data: `store` is in-memory state in any process (atoms, caches, registries, connection pools, a state container), `datastore` persisted data (a database table, collection, bucket, index, browser local storage, or a file on disk), `migration` a change to stored data or its schema, and `message` an event, queue topic, webhook payload, or protocol notification passed one way between processes.
  - Operations: `job` is background or scheduled work the product runs, `workflow` a CI workflow or pipeline or one of its jobs, `config` a feature flag, setting, or environment variable, `infra` deploy or infrastructure configuration (such as Terraform, Kubernetes, or Docker), and `package` a whole workspace package or library the PR changes as a unit.
  - `external` is a system outside this repository, such as "GitHub API" or "gh CLI". Code in this repository is never `external`, even when it runs in another process or package: show unchanged in-repo code as a `context` node with its real kind.
- `change` is `added`, `modified`, `removed`, or `context`. A block whose code the PR adds is `added`, even a single storage key or flag, and a block the PR moves from elsewhere is `modified`.
- `label` names the block in at most 40 characters, and `description` says what it does. Never cut a label short or end it with "…": give the block a shorter name and put the whole name in `description`. Write each kind's label this way:
  - `page`, `component`, `hook`, `store`, `schema`, `service`, `client`, `policy`, `data_access`, `coordinator`, `module`, and `middleware` are code blocks. Label a code block with the short name a teammate would call it, such as "Provider cards", "Launch coordinator", or "Slack turn admission", never the name of one function, class, or file in it, even when one declaration makes up the whole block. List its declarations in `members`, as described below, so a reviewer can still search the code for them. Give the block the kind of its main piece. The walkthrough shows the kind beside the label, so the name need not repeat it.
  - Every other kind is labeled with an exact name, as follows. Never add the kind to an exact name as a word of its own: write `Execute`, not "Execute tool".
  - `route`: the method and path, such as `POST /api/sessions`, with `*` for long or variable segments. For an RPC or IPC endpoint, use the method name as callers send it, such as `droid.update_session_settings`. Never use the handler's function name. Draw a route's handler code and its helpers as that `route` node, citing the handler in `refs`, not as a separate node. Code the handler calls that is a building block of its own, such as a policy, coordinator, data access layer, or client, keeps its own node even when this route is its only caller.
  - `cli`: the command as a user types it, such as `droid exec`, or a script's file name. `tool`: the tool's name as the model sees it, such as `Execute`. `prompt`: what the model receives it as, "System prompt:", "System reminder:", "Tool description:", or "Skill:", then the name the code gives it, such as "Skill: pull-request-layer-manifest".
  - `datastore`: the table, collection, bucket, key, or file path as the code writes it, with " (local storage)" after a browser storage key, such as `pendingLaunch (local storage)`. `migration`: its file name without the extension. `message`: the event, topic, or message type as it is sent, such as `session.updated`.
  - `config`: the flag, setting, or variable's key exactly as the code writes it, such as `launch_recovery`. `job`: the name the job or cron is registered under. `workflow`: the workflow file, with `›` and the job ID when only one job matters, such as `deploy-preview.yml › deploy`. `infra`: the resource address, such as `aws_ecs_service.webhooks`, a Kubernetes `Kind/name`, or the file path. `package`: the name in its `package.json`.
  - `external`: the product's proper name and the part this change uses, such as "GitHub REST API" or "gh CLI".
- `description` is one sentence on the node's role in this change.
- `members` lists the declarations a node stands for, each named as the code declares it: every declaration in it that the PR adds, changes, or removes, then the unchanged ones a reviewer needs, at most 8 in all. Every code block lists 1 to 8 members, even one that a single declaration makes up, such as `["AddModelsProviderList", "AddModelsStage"]` for "Provider cards" or `["useLaunchCoordinator"]` for "Launch coordinator". A node with an exact name lists members only when it stands for a family, with 2 to 8 of them, such as a route family's operations below. Each member has at most 80 characters and never goes in the label. Cite each member of a changed node in `refs` at its definition, with the member as `symbol`, so the walkthrough can link the member to its section.
- Draw a family of operations as one node when they share a handler, file, or purpose, such as a resource's create, read, update, and delete routes, a command's subcommands, or a store's actions. Label it after the family, such as `/api/sessions/*`, and list its operations in `members`, such as `GET /api/sessions` and `POST /api/sessions`. Give one operation its own node only when the PR changes it differently from the rest.
- Use at most 4 `group` values with at most 8 nodes each. Name each group after the process or package its code runs in, such as "Web app", "Backend API", "Daemon", "CLI", "Shared protocol", or "Provider CLIs"; do not call code "Backend" unless it runs in the backend service. Put stored data and outside services in a group named after the system that holds them, such as "Firestore", "AWS", or "Identity providers", or leave them ungrouped, never in the group of the code that uses them. Ungrouped nodes count as one group.
- The architecture diagram places each node below the nodes whose edges point into it. Point edges from the blocks people use toward the logic and data they reach, so pages, commands, and routes sit above coordinators, policies, services, prompts, and tools, and those sit above data access, clients, stores, tables, and outside services. Order groups and the nodes within them the same way, callers before callees.
- Every added, modified, or removed node cites at least one file this PR changes, at its definition (give `symbol` and its `line`), with at most 8 refs. Removed nodes cite `"side": "old"`. Context and external nodes may omit `refs`. An old-side ref to a file this PR modifies, renames, or deletes counts as citing a changed file.
- Each edge points from caller or producer to callee or consumer. Add an edge only for a relationship you can point to in code: an import, call, render, route, request, query, or subscription. Edges may cross processes, such as a client request the daemon handles. Label every edge with the interaction or data passed in at most 24 characters, naming what crosses it where you can, such as "POST /api/sessions", "writes session rows", or "emits status". Keep at most 30 edges and skip edges between two context nodes.
- Give every edge the `kind` that says how `from` acts on `to`, so the edge reads "from kind to": `calls` (calls it, or imports and uses it), `renders`, `reads` or `writes` (stored data or state), `publishes` (sends an event or message), `triggers` (starts or schedules work, such as a message starting its handler or a cron starting a job), `implements` (an interface, schema, or contract), `configures` (a flag or setting that gates or configures the target), or `deploys` (builds, deploys, or provisions the target). Use `calls` when no other kind fits.
- Every node needs at least one edge. Leave out a node you cannot connect; mention it in its layer summary instead.
- Omit `architecture` when the change touches a single component or a diagram would only repeat the layer list, such as a tests-only or docs-only PR.
- Before finishing, reread each node and ask whether a reviewer would call it a part of the system or a file, function, or helper. Fold each file, function, or helper into the block it serves and list it in that block's `members`: a node labeled with one function's name is usually that function, so draw the block it belongs to. Reread each label too. Give a code block labeled with a declaration's or file's name the name a teammate would call it instead, with that declaration in `members`. Check that every code block lists its members, that each exact name follows its kind's format and does not repeat the kind, and that each label fits in 40 characters whole, with members in `members`, not the label. Drop each node whose code changed only in types or names and each unchanged node that fills none of the roles above. Reread each `service` node too: give it `client`, `policy`, `data_access`, or `coordinator` when one of them says what it mostly does, `store` when it holds in-memory state, and fold it into its `route` when it is that route's handler. Then check that every block whose behavior changes appears, alone or in a family node, with edges from the entry point that reaches it and the flag that gates it, and to the stored data and outside services it uses, and that each behavior change the walkthrough describes belongs to a node.

### Insight validation

- The validator rejects structural problems (duplicate IDs, unknown edge endpoints, nodes without edges, an `endLine` without a `line` or not after it, too many groups, nodes, or refs) with field paths, and report grounding problems as `code: "invalid_insights"` with `insightIssues` entries of `field` and `message`: a cited path that does not exist on its side (with the closest changed path when one has the same file name), a `line` or `endLine` past the end of the file, a `symbol` without a `line` or with one that does not name it (with the lines that do), or an item that cites no changed file.
- Repair the reported items. If one still fails after two repairs, remove that item or edge. Never let insights block the layer manifest; omit `architecture` entirely if it cannot be made valid.
- The validator also lists `labelWarnings`, entries of `field` and `message` for an architecture label that breaks its kind's format: a prompt label without its prefix, a route label that is neither a method and path nor an RPC method's name, an exact name with its kind added as a word, or a label cut short with "…". Warnings never fail validation. Rename those labels before finishing.

## Exact coverage

Primary layers together must claim every changed diff line exactly once. A layer's sublayers must likewise claim every line of their parent exactly once.

- A segment with neither `side` nor a range claims all changed lines of the file on both sides. It is the only claim that covers a header-only change, such as a binary file, a pure rename, or a mode change.
- A segment with `side` but no range claims all changed lines of the file on that side.
- A ranged segment claims changed lines from `startLine` through `endLine`.
- Ranged segments require `side`: `new` uses head-commit numbering for added lines, and `old` uses merge-base numbering for deleted lines.
- You SHOULD use a whole-file segment when one coherent section owns the complete changed file. Use ranged segments when a file contains distinct reviewable behaviors, including newly added and deleted files.
- A primary layer with sublayers may omit `segments`. Validation derives them as the exact union of its sublayers' segments, so give segments only to sublayers and to primary layers without sublayers.

The validator checks every claim against the diff exactly. Do not total claims per path and side by hand.

## Small, readable review sections

- The main requirement is **one clearly explainable behavior per section**. For business logic, **200–300 changed lines is a soft target**, not a minimum. **1,000 changed lines is a hard cap** for every leaf section, tests included. Below the cap, you SHOULD keep a larger coherent section when smaller fragments would lose context or repeat explanations; split when distinct behaviors can be reviewed independently.
- Measure each **leaf section** by **additions plus deletions**, not net change, file length, segment span, or unchanged context. A `+180 / -160` section reports 340 changed lines, but a replacement is not necessarily twice as difficult to review as a similarly sized addition. Counts are an attention signal, not a direct measure of review difficulty. Primary layers with sublayers are organizational headings; assess their children individually.
- Split at distinct behaviors, state transitions, functions, or cohesive blocks within a function when that improves comprehension. File, class, and Git hunk boundaries need not determine the grouping. Keep related removed and replacement logic together, using separate old-side and new-side segments where needed. Do not split mechanically every N lines or separate additions from deletions to hit the target.
- For example, a large launch coordinator can have separate pieces for optimistic session staging, persisted launch recovery, computer creation, readiness polling, session handoff, failure and retry handling, and expired-launch cleanup. Group each piece with the relevant caller changes and declarations, not with every other change in the same file.
- For tests, group by behavior or scenario under the encompassing "Tests" primary layer and keep complete test cases with their relevant setup, actions, and assertions. Split a large test file between independent scenario sublayers, not inside a test just to meet a line target. Repetitive assertions, shared fixtures, and old/new replacements can make a larger section easy to review; keep it together when splitting would fragment the explanation. Isolate generated content, such as lockfiles and snapshots, in its own category and split it only at useful structural boundaries. Generated content is the only exception to the hard cap.
- Size checks are mandatory even if coverage is exact. Validation reports every leaf section above 300 changed lines in `sectionSizeWarnings` and marks those over the hard cap with `exceedsHardCap`, but never fails on size. Split every marked section before finishing unless it holds only generated content. When one file alone exceeds the cap, split it with ranged segments at its function or behavior boundaries. Below the cap, still avoid large catch-all sections when their distinct behaviors can be explained and reviewed separately.

## Validation repair loop

- Valid: the manifest is complete. Stop layer generation and present it.
- Invalid: repair the reported uncovered lines, overlaps, sublayer issues, or empty segments, then validate again. Preserve coherent behavior boundaries while repairing coverage; size warnings alone are not validation failures.
- Stale: if the pull request head moved while you worked, stop. A fresh run begins again for the new live revisions and resumes the incremental workflow from the saved manifest.
- `local_diff_unavailable`: record that Git could not diff the revisions, and stop without a manifest.

Never report successful layer generation unless the final validator result has `status: "valid"`.
