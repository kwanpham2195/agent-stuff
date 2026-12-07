# Change mode template

Copy everything below the line into the generated skill as `change-mode.md`, beside its `SKILL.md`. Replace `<app>` and `<default branch>`. Keep the rules; they come from Factory's `install-qa` orchestrator.

---

# Change mode for `<app>`

Change mode tests only what a change touches. It drives the app as a user would and gives one result per flow and one for the run. The full audit in `SKILL.md` stays the default; use change mode when asked to test a change.

## 1. Choose what to compare

Pick the comparison and record it in the report:

- **Pull request:** compare the merge base of the base branch with the head commit.
- **Past change:** use the base and head revisions you were given. Compare those exact revisions.
- **Local work:** compare `<default branch>`'s merge base with the working tree, including staged, unstaged and untracked files.

Record the comparison. If a revision cannot be resolved, report the run as `BLOCKED`. Do not build or launch yet; step 5 does that only when flows apply.

## 2. Map changed files to features

List the changes with `git diff --name-status -M <base> <head>`, or against the working tree for local work. For local work, list each untracked file with `git ls-files --others --exclude-standard` and read it as an addition. Read the full diff.

Map each path to features with the `Change routing` table in `features/README.md`. For a rename, match both the old and the new path. For a deletion, match the old path.

A path that matches no row needs a look before you set it aside. Check how the app uses it. Source files, build inputs and runtime config affect the app. So can a Markdown file the app renders, or a CI file that sets build flags. Set aside docs, CI and agent skill files only after confirming the app does not use them. If an unmatched path could change what the app does, such as a new product folder, list it as unresolved routing. Do not guess a feature. Still run the flows for the paths that did match. Unresolved routing makes the run at best `INCONCLUSIVE`.

If an app-affecting path leaves no runnable flow, the run is `INCONCLUSIVE`. If you confirm no path affects the app, report `INCONCLUSIVE`: "No app code changed; QA not applicable for this diff." Run no app flows, and do not launch the app.

## 3. Pick the flows

A flow is one sub-feature. Its recipe is every driving step tagged with that sub-feature ID, run in order from the baseline state. A step marked as evidence for a flow runs with it. Name a flow `<file name without .md>/<sub-feature ID>`, for example `create-note/create-save`. The flows are a menu, not a checklist.

1. Read the diff and pick the flows that exercise the changed behavior.
2. Add the adjacent flows the routing table lists. Add any other flow that shows the change works with existing features. For example, a new command also appears in help and in search.
3. Do not pick flows unrelated to the change.
4. If no mapped flow covers the change, write an ad hoc flow. Give it an ID, its setup, the action and the expected result, and list it in the report.
5. Do not run unit tests, lint, type checks or other automated suites. Change mode is functional QA through the user path.

Remove duplicates. For each selected flow, note the launch and doctor steps from `SKILL.md` that it needs.

## 4. Test quality gate

- Change first. At least half the flows test the new or changed behavior itself.
- Integration flows count. A flow that shows the change works with an existing feature is not a smoke test.
- No unrelated flows.
- Include at least one negative flow: an error case or a boundary related to the change.
- Drive the app as a real user would.
- If you cannot say what the change does, report `INCONCLUSIVE` rather than `PASS`.

## 5. Check the instance

Build and launch the code being tested: the head revision, or the working tree for local work. Record the revision you tested. Run only the launch and doctor steps the selected flows need. If a check fails, mark each flow that depends on it `BLOCKED`, with the error and how to fix it. Continue with the other flows.

Never fall back to a shared dev, staging or production instance. Those run different code than the change, so a result from them says nothing about it. Start a local instance, or report `BLOCKED`.

## 6. Run the flows

Start every flow from the baseline state in `features/README.md`. If you cannot restore it, mark the flows that need it `BLOCKED` and continue with the others. Capture text evidence after each significant action, following the proof standards in `SKILL.md`. Label each piece with the flow ID and what it proves.

- **`FAIL`:** the observed result differs from the expected result.
- **`BLOCKED`:** a missing prerequisite, such as missing seed data, stopped the flow before its action.

Never silently skip a flow. If a flow cannot run, report it as `BLOCKED` with what was tried and how the user can fix it. Then continue; one failure never ends the run.

After a `FAIL`, reset the data the flow used and run doctor again. If both succeed and a second attempt is safe, run the flow once more. If it passes, the result is `FLAKY`. If the retry cannot start, keep `FAIL` and record why. Record every attempt.

After the last flow, run cleanup from `SKILL.md` and confirm the evidence is still at its named location.

## 7. Report

Each flow gets exactly one result:

| Result         | Meaning                                                           |
| -------------- | ----------------------------------------------------------------- |
| `PASS`         | The tested flow works.                                            |
| `FAIL`         | The tested flow is broken.                                        |
| `BLOCKED`      | The flow could not run.                                           |
| `FLAKY`        | The flow passes and fails across reruns.                          |
| `INCONCLUSIVE` | No matching app or flow, or the evidence cannot support a result. |

The run result is the first result present in this order: `FAIL`, `BLOCKED`, `FLAKY`, `INCONCLUSIVE`, `PASS`. Count unresolved routing and an unmet quality gate as `INCONCLUSIVE` inputs. A run with no flows gets the result from step 1 or 2.

Write the report in this shape, and keep it short:

```markdown
## QA Report

Run result: <result>. Compared `<base>` with `<head or working tree>`; tested <revision>.
Features: <feature files>.

| #   | Flow ID | Feature | Result | Notes |
| --- | ------- | ------- | ------ | ----- |

### Action required

<failed or blocked flows, unresolved routing paths, and any unmet quality gate>

<details>
<summary>Evidence</summary>

<evidence paths and text excerpts, labeled by flow ID and what each proves>

</details>
```

- For a no-app run, write the no-app message under the run result and leave the table empty.
- Do not report setup steps such as build, launch or doctor as flows. Only report flows that check behavior a user can see.
- Do not restate what the diff does. The reviewer already knows.

## 8. Suggest skill updates

After the report, check whether a `BLOCKED` or `FAIL` result revealed something about the test environment that future runs need. Examples: a flag that must be on, a slow dependency that needs a longer wait, or a different start command.

Check the feature file's `Gotchas` first; do not suggest what is already there. Do not suggest fixes for wrong selectors or typos in this skill; fix those under the maintenance workflow. Do not suggest changes for behavior the diff changed on purpose.

If there is a new insight, add this section to the report. Do not edit the skill during the run.

```markdown
## Suggested skill updates (N found)

| #   | Severity | File and heading | Issue | Exact text to insert or replace |
| --- | -------- | ---------------- | ----- | ------------------------------- |
```

Severity is `breaking` (fails every run), `degraded` (fails sometimes or slows runs) or `info` (helps future runs). Omit the section when nothing is new.
