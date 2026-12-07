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

- **clean** — every feature got source and live coverage; nothing worth shipping. No branch, no PR.
- **changed** — verified doc, harness, or map corrections are committed locally, with one PR when publication is authorized.
- **blocked** — coverage could not finish or a proven fix could not ship safely. Say exactly what blocked it.

## Edit scope

Only edit the verification skill's own directory (its SKILL.md, change-mode.md, features/, and any harness scripts it owns). Never edit product code during a run: a behavior the map describes that the app no longer does is either doc drift (fix the map) or a product regression (report it, don't paper over it in docs).

## Pass

0. **Locate the target.** Find a skill with launch and drive instructions and a feature map in the
   project's `.agents/skills/`. Confirm discovery. If several skills match,
   ask which one to audit. If none match, give the harness's invocation for
   [create-verification-skill](../create-verification-skill/SKILL.md).

1. **Index hygiene.** Read the feature map README and glob its sibling files. Fix missing, extra, duplicate, or dead entries. Check the `Change routing` table too: every feature has a row, every glob matches files, and every adjacent flow names an existing flow ID. Before linking change mode, tag every driving and evidence step with the sub-feature IDs it serves. Create whichever of `change-mode.md` and the routing table is missing, from [create-verification-skill](../create-verification-skill/SKILL.md), and keep existing project instructions. Make sure `SKILL.md` links `[Change mode](change-mode.md)` and keeps the full audit as the default. After changing the entry link, the routing table or `change-mode.md`, invoke change mode through `SKILL.md` during the live pass. For a mapped diff, check the expected flow IDs and confirm each one ran its tagged steps. For a no-app diff, confirm zero app flows. Lightweight; no generated inventory.

2. **Source wave.** Use [delegated execution](../delegated-execution/SKILL.md) for substantial independent source reads within its effort, model, and concurrency limits. Group related feature files into bounded read-only assignments and queue excess work. Keep small reads inline. Each assignment explains "how does this user-facing feature work?" from source, flags likely doc drift with citations, and returns one concise live-verification recipe. Children never drive the app and never edit files. Return shape: feature summary / source entry points / likely drift or none / one recipe.

3. **Reconcile.** Every feature file has a returned summary. Merge overlapping recipes into as few app states as practical. Spot-check cited drift; don't re-prove clean claims. Sweep recent churn for user-facing surfaces missing from the map — require a concrete source path before calling one missing. Changed source paths that match no routing row are routing drift when they serve a mapped feature; fix the row.

4. **Live pass.** Required even when source looks clean. The coordinator invokes the verification skill through the active harness and owns all driving. Follow the skill's launch model — use a named `AGENT_BROWSER_SESSION` and `agent-browser` for browser or Electron surfaces, a named terminal session for interactive CLI/TUI surfaces, and `bash` or plain HTTP for one-shot commands and services. Exercise every feature at least once, and hold three invariants the whole pass, whatever the failure: (1) never drive an instance you haven't health-checked since it last did something surprising — doctor before first drive, doctor on each fresh session where sessions are the unit, doctor again after any failed drive, and where doctor can't see the failure (a wedged UI state on a healthy process), reset to a known state or relaunch rather than hoping; (2) evidence captured so far survives every cleanup, checked at its named location, not assumed; (3) nothing a drive started outlives that drive's usefulness — failed-iteration residue is cleaned whether the session is stuck, exited, or shared (for a shared instance, clean the residue, not the instance). A doctor failure caused by skill drift is drift: fix it under edit scope and retry once — restart whatever the fix invalidated, nothing more — before calling the pass `blocked`. A feature that can't be reached is `verified-unreachable` only with the concrete prerequisite (auth, entitlement, OS, external state) and the route attempted; if the map omits that prerequisite, that's drift. Any harness fix from triage gets re-driven live before it ships. Final teardown happens after the last drive of the run — including those re-proofs — so nothing outlives the run (evidence stays, per the skill).

5. **Triage.** Wrong or missing user-POV description → doc drift, fix it. Working behavior the harness can't drive → harness gap, fix it; a harness fix follows the same helpers rule as generation (scripts executable, invocation documented in the skill body). App behavior that's actually broken → product gap; record it for the user, keep it out of this PR. If a verified launch, doctor, or drive change affects a combined flow in [workspace verification](../references/workspace-verification.md), note that workspace procedure for update in the report.

6. **Ship or stop.** For changed: inspect and commit verified corrections under [commit](../commit/SKILL.md). Prepare the PR content and publish one PR only within the user's authorization; ask about publication after the concrete change is ready when needed. For clean or blocked, report the outcome and coverage honestly.

Keep concise run notes (features covered, unreachable prerequisites, confirmed drift, outcome) in a scratch location; don't commit them.
