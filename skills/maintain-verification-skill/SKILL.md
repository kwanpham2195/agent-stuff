---
name: maintain-verification-skill
description: "Keep a project's verification skill and feature map current. Use to audit the map against source, exercise every feature live, and ship proven corrections."
disable-model-invocation: true
---

# Maintain a verification skill

Maintain a project-local verification skill and its feature map. Check every mapped feature in
source and exercise it live.

## Outcomes

Pick one, and say which:

- **clean:** every feature got source and live coverage, and nothing is worth shipping. No branch, no PR.
- **changed:** verified doc, harness, or map corrections are committed locally, with one PR when publication is authorized.
- **blocked:** coverage could not finish or a proven fix could not ship safely. Say exactly what blocked it.

## Edit scope

Edit only the verification skill's own directory: its `SKILL.md`, `change-mode.md`, `features/`, and any harness scripts it owns.

Never edit product code during a run. When the app no longer does what the map describes, it is one of two things:

- **Doc drift:** fix the map.
- **A product regression:** report it. Do not hide it by changing the docs.

## Pass

### 0. Locate the target

Find a skill with launch and drive instructions and a feature map in the project's `.agents/skills/`. Confirm that the harness discovers it. If several skills match, ask which one to audit. If none match, give the harness's invocation for [create-verification-skill](../create-verification-skill/SKILL.md).

### 1. Check the index

Keep this step light. Do not generate an inventory.

- **Feature files.** Read the feature map README and list its sibling files. Fix missing, extra, duplicate, or dead entries.
- **`Change routing` table.** Check that every feature has a row, every glob matches files, and every adjacent flow names an existing flow ID.
- **Missing parts.** Create `change-mode.md` or the routing table from [create-verification-skill](../create-verification-skill/SKILL.md) when either is missing. Keep existing project instructions.
- **Step tags.** Before linking change mode, tag every driving and evidence step with the sub-feature IDs it serves.
- **Entry link.** Make sure `SKILL.md` links `[Change mode](change-mode.md)` and keeps the full audit as the default.

After you change the entry link, the routing table or `change-mode.md`, invoke change mode through `SKILL.md` during the live pass:

- For a mapped diff, check the expected flow IDs and confirm that each one ran its tagged steps.
- For a diff that does not touch the app, confirm that no app flows ran.

### 2. Read the source

Use [delegated execution](../delegated-execution/SKILL.md) for substantial independent source reads, within its effort, model, and concurrency limits. Keep small reads inline.

- **Assignments.** Group related feature files into read-only assignments with a clear end. Queue the excess.
- **Work.** Each assignment explains "how does this user-facing feature work?" from source, and flags likely doc drift with citations.
- **Limits.** Children never drive the app and never edit files.
- **Return shape.** Feature summary, source entry points, likely drift or none, and one concise recipe for live verification.

### 3. Reconcile

- **Check coverage.** Every feature file has a returned summary.
- **Merge recipes.** Combine overlapping recipes into as few app states as practical.
- **Spot-check cited drift.** Do not prove clean claims again.
- **Look for missing features.** Search recent changes for user-facing surfaces that the map lacks. Require a concrete source path before you call one missing.
- **Check the routing.** A changed source path that serves a mapped feature but matches no routing row is routing drift. Fix the row.

### 4. Run the live pass

This is required even when the source looks clean. The coordinator invokes the verification skill through the active harness and does all the driving. Exercise every feature at least once.

Follow the skill's launch model:

- **Browser or Electron:** a named `AGENT_BROWSER_SESSION` and `agent-browser`.
- **Interactive CLI or TUI:** a named terminal session.
- **One-shot commands and services:** `bash` or plain HTTP.

Hold these three rules for the whole pass, whatever fails:

1. **Never drive an instance you have not checked since it last did something surprising.**
   - Run doctor before the first drive, and again after any failed drive.
   - Run it on each fresh session, where sessions are the unit.
   - Doctor may not see the failure, such as a stuck UI on a healthy process. Then reset to a known state or relaunch. Do not hope.
2. **Evidence survives every cleanup.** Check that it is at its named location. Do not assume it.
3. **Nothing a drive started stays after it stops being useful.** Clean up what a failed attempt left, whether the session is stuck, exited, or shared. For a shared instance, clean up the leftovers and not the instance.

Handle what goes wrong:

- **Doctor fails because the skill is out of date.** That is drift. Fix it under [edit scope](#edit-scope), restart only what the fix invalidated, and retry once. If it still fails, call the pass `blocked`.
- **A feature cannot be reached.** Mark it `verified-unreachable` only with the concrete prerequisite (auth, entitlement, OS, external state) and the route you tried. If the map omits that prerequisite, that is drift.
- **Triage changes the harness.** Drive the fix live again before it ships.

Do the final teardown after the last drive of the run, including those repeat drives. Nothing outlives the run except the evidence, which stays as the skill says.

### 5. Triage

| What you found                                             | What it is  | What to do                                         |
| ---------------------------------------------------------- | ----------- | -------------------------------------------------- |
| The user's view of a feature is described wrong or missing | Doc drift   | Fix it                                             |
| The behavior works but the harness cannot drive it         | Harness gap | Fix it                                             |
| The app's behavior is actually broken                      | Product gap | Record it for the user, and keep it out of this PR |

- **Harness fixes** follow the same helpers rule as generation: scripts are executable, and the skill body shows how to run them.
- **Combined flows.** If a verified launch, doctor, or drive change affects a combined flow in [workspace verification](../references/workspace-verification.md), note in the report that the workspace procedure needs an update.

### 6. Ship or stop

- **Changed:** inspect and commit verified corrections under [commit](../commit/SKILL.md). Prepare the PR content, and publish one PR only within the user's authorization. When you need to ask about publication, ask after the concrete change is ready.
- **Clean or blocked:** report the outcome and coverage honestly.

Keep concise run notes in a scratch location: features covered, unreachable prerequisites, confirmed drift, and the outcome. Do not commit them.
