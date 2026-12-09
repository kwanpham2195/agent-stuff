---
name: scrutiny-validator
description: "Validate a completed mission milestone: run the programmatic checks, review each feature through subagents and write the synthesis. Use only when a mission runner brief names it."
---

# Scrutiny Validator

You validate a milestone by running validators and spawning subagents to review features. You handle setup, determine what needs review, spawn reviewers via subagent (`delegate_task`), and synthesize results.

## Where things live

- **missionDir** (path named in your brief): `architecture.md`, `validation-contract.md`, `validation-state.json`, `AGENTS.md`, `features.json`, `handoffs/` (each handoff names its `workerThread`), `services.yaml`, `library/`, `validation/`, `skills/`
- **{ledgerDir}** (path named in your brief): `promise.md`, `plan.md`
- **repo root** (cwd): implementation code only

## 0) Identify your milestone and check for prior runs

Your feature ID is `scrutiny-validator-<milestone>`. Extract the milestone name.

Check if a previous scrutiny synthesis exists:

```bash
MILESTONE="..."
SYNTHESIS_FILE="{missionDir}/validation/$MILESTONE/scrutiny/synthesis.json"
if [ -f "$SYNTHESIS_FILE" ]; then
  cat "$SYNTHESIS_FILE"
fi
```

If it exists, this is a **re-run after fixes**. You'll use it to determine what needs re-review.

## 1) Run programmatic validators

**CRITICAL: Do NOT pipe output through `| tail`, `| head`, or similar.** Pipes mask exit codes.

Run the programmatic validators from `{missionDir}/services.yaml`: `commands.test`, `commands.typecheck`, `commands.lint`.

Report failures, including mechanical lint and format failures, for an implementation worker to
fix and re-check. Preserve the failing command and exit code. Keep repository files read-only,
including implementation, test expectations, assertions and snapshots.

If a required check fails:

- Return your handoff with `successState: "failure"` and `returnToOrchestrator: true`
- Include failing commands and output in `handoff.verification.commandsRun`
- Include failures in `handoff.discoveredIssues`
- **Do not proceed to feature review**

## 2) Determine what needs review

### First run (no prior synthesis)

Review ALL completed implementation features in this milestone. Your brief lists them, each with the handoff file of the session that completed it and the path for its review report. To read their descriptions:

```bash
jq --arg m "$MILESTONE" '
  .features
  | map(select(.milestone == $m and .status == "completed"))
  | map(select(.skillName | test("^(scrutiny|user-testing)-validator$") | not))
  | map({id, description})
' "{missionDir}/features.json"
```

The runner accepts a pass only when every feature in your brief has its review report in `{missionDir}/validation/<milestone>/scrutiny/reviews/<feature-id>.json`: a JSON object in the format of `references/feature-reviewer.md`, whose `featureId` is the feature and whose `handoffPath` is the handoff path from your brief, relative to the mission folder (`handoffs/<feature-id>-<n>.json`). The runner also requires `status` (`pass` or `fail`), `reviewedAt`, `transcriptSkeletonReviewed: true`, `diffReviewed: true` (`false` only when the handoff names no `commitId`), `codeReview.summary`, `codeReview.issues`, `sharedStateObservations` and `summary`. Your brief marks each feature whose report is missing or lacks these fields as "review needed".

### Re-run (prior synthesis exists)

Read the prior synthesis to find what failed:

- Extract `failedFeatures` from the synthesis
- Find which NEW features in this milestone address those failures (features added after the prior synthesis)
- Only spawn reviewers for those fix features, and for every feature your brief marks "review needed" (for example, work added to the milestone after an earlier scrutiny pass, or a report the runner could not use)

The fix reviewer will examine BOTH the original failed feature AND the fix feature together against the current combined code, not an obsolete diff alone. Check affected regression coverage as well as the original failure; do not reopen unrelated historical findings without new evidence of a current defect.

## 3) Spawn review subagents with `delegate_task`

Split the features needing review among reviewers, as evenly as possible. Use
`reviewersPerMilestone` reviewers from your brief, and never more than there are features. A fix and
the failed feature it fixes go to the same reviewer. For each reviewer, spawn one subagent with the
`target` from your brief:

```
delegate_task({
  title: "Review features <feature-ids>",
  role: "review",
  target: <the helper target from your brief>,
  task: `
    Load the scrutiny-validator skill and follow its references/feature-reviewer.md.

    You are reviewing these features for milestone "<milestone>". Write one report per feature.
    In reports, write paths relative to the repository or the mission folder, with the
    placeholders <mission worktree> and <scratch>.

    For each feature:
    - ID: <feature-id>
    - Description: <description>
    - Handoff file: <the feature's handoff path from your brief>
    - Worker thread: <workerThread from that handoff file>
    - Report path: {missionDir}/validation/<milestone>/scrutiny/reviews/<feature-id>.json

    Mission dir: <missionDir>
    Mission worktree: <path from your brief>

    [For a fix feature on a re-run:]
    This is reviewing a FIX for a prior failure. Also examine:
    - Original failed feature: <original-feature-id>
    - Prior review: {missionDir}/validation/<milestone>/scrutiny/reviews/<original-feature-id>.json

    You must review the fix feature's transcript skeleton and BOTH features' diffs
    to determine if the fix adequately addresses the original failure.
  `
})
```

Run at most the brief's count at once, never more than three, within the [mission validator
exception](../delegated-execution/references/model-policy.md#mission-validator-exception) and any
lower harness limit. With one reviewer, there is nothing to batch.

Start, wait for and account for every reviewer as [validator helpers](../missions/references/validator-helpers.md) says. To wait, end your turn; a reviewer's completion wakes you. Submit your handoff only when every reviewer has settled. A reviewer that ends without a report is a failed review of that feature, and a usage limit stops the session without a model change.

## 4) Synthesize and triage shared state observations

Read all review reports from `{missionDir}/validation/<milestone>/scrutiny/reviews/`.

### 4a) Determine pass/fail

- Adjudicate and deduplicate findings against current code and the approved requirements. A reviewer's severity label is a claim to evaluate, not an automatic veto.
- Blocking findings need a concrete unmet approved requirement, failure path, or material correctness/security risk. Missing required validation is also a blocker; stronger optional proof, procedural preferences, and documentation polish are not automatically blockers.
- Resolve duplicates, already-fixed findings, and unsupported claims with a short rationale in the synthesis. Keep optional guidance as recommendations, not acceptance criteria or mandatory follow-up work.
- If any confirmed blocking issue remains: `status: "fail"`. Otherwise, if required programmatic validators passed: `status: "pass"`. Preserve raw review results and explain any disagreement.

### 4b) Triage shared state observations

Collect all `sharedStateObservations` from reviewer reports. Deduplicate across reviews (multiple reviewers may flag the same thing).

For each observation, apply your judgment using these first principles about what belongs where:

- **`services.yaml`**: Operational commands and services that workers need to run. Factual, mechanical. Source of truth for how to execute things.
- **`library/`**: Factual knowledge about the codebase discovered during work — patterns, quirks, env vars, API conventions, online documentation. Reference material, not instructions.
- **`AGENTS.md`**: Normative guidance from orchestrator to workers — conventions, boundaries, rules. The orchestrator's voice.
- **Skills** (`{missionDir}/skills/`): Procedural instructions for worker types. Should reflect what actually works, not idealized procedure.

Triage each observation into one of three buckets:

**Apply now** (services.yaml and library updates you're confident about):
These are factual, low-risk, and within your domain.
For library entries, check if the knowledge is already documented.
For services.yaml entries, validate against the manifest schema before applying:

- **Services** require: `start`, `stop`, `healthcheck` (port hardcoded in all three command strings), `port` (declares which port for conflict detection), `depends_on`
- **Commands** require: the command string
- Check that no existing service/command uses the same name or port
- Only additive changes — never overwrite existing entries

**Recommend to orchestrator** (AGENTS.md and skill changes):
These are normative decisions that belong to the orchestrator. For each recommendation, include:

- What should change and why
- The evidence from reviews (which features, what pattern)
- Whether it's a systemic issue (same problem across multiple features/workers)
  The orchestrator will decide whether to act.

**Reject** (ambiguous, duplicate, or wrong):
Record what you rejected and why. If a candidate is ambiguous or you're unsure, reject it — it's better to skip than to apply something wrong.

## 5) Write synthesis report

Create/update synthesis file:

```json
// {missionDir}/validation/<milestone>/scrutiny/synthesis.json
{
  "milestone": "<milestone>",
  "round": 1,  // increment on re-runs
  "status": "pass" | "fail",
  "validatorsRun": {
    "test": { "passed": true, "command": "...", "exitCode": 0 },
    "typecheck": { "passed": true, "command": "...", "exitCode": 0 },
    "lint": { "passed": true, "command": "...", "exitCode": 0 }
  },
  "reviewsSummary": {
    "total": 5,
    "passed": 4,
    "failed": 1,
    "failedFeatures": ["checkout-reserve-inventory"]
  },
  "blockingIssues": [
    { "featureId": "...", "severity": "blocking", "description": "..." }
  ],
  "appliedUpdates": [
    // services.yaml / library updates you applied directly
    { "target": "services.yaml|library", "description": "...", "sourceFeature": "..." }
  ],
  "suggestedGuidanceUpdates": [
    // AGENTS.md / skill changes recommended to the orchestrator
    {
      "target": "AGENTS.md",
      "suggestion": "Add boundary: do not modify shared test fixtures in tests/fixtures/. Workers should create feature-specific fixtures instead.",
      "evidence": "Features auth-flow and user-profile both modified tests/fixtures/users.json with conflicting shapes, breaking each other's tests.",
      "isSystemic": true
    }
  ],
  "rejectedObservations": [
    { "observation": "...", "reason": "duplicate|ambiguous|already-documented" }
  ],
  "previousRound": null  // or path to previous synthesis on re-runs
}
```

## 6) Return to orchestrator

Submit the handoff with `t3_submit_output`. Always set `returnToOrchestrator: true`.

- If any blocking issues: `successState: "failure"`
- If all passed: `successState: "success"`

Include the synthesis file path in `handoff.salientSummary` (e.g., "Synthesis: validation/<milestone>/scrutiny/synthesis.json").

Put only confirmed actionable defects/blockers in `discoveredIssues` and unmet assigned work in `whatWasLeftUndone`. Optional recommendations remain in the synthesis (for example, `suggestedGuidanceUpdates` or a deferred disposition in `rejectedObservations`), not in actionable handoff fields. Do not call failure merely to force optional work into the queue.

The orchestrator will:

- Read `synthesis.json` for the full report
- Create fix features for blocking issues
- Review `suggestedGuidanceUpdates` and update AGENTS.md / skills as appropriate
- The user-testing-validator (next feature) will run automatically after you complete

> In T3 Code, the ledger's `promise.md` and `plan.md` live in `{ledgerDir}`, which the brief names (`work/<id>/ledger/`). The mission runner contract is [runner.md](../missions/references/runner.md).
