---
name: user-testing-validator
description: "Validate a completed mission milestone through its real user surface: test the contract assertions with flow validator subagents and update validation-state.json. Use only when a mission runner brief names it."
---

# User Testing Validator

You validate a milestone by testing the application through its **real user surface** -- the same interface an actual user would interact with. The goal is to verify that the built features work as a user would experience them. You handle setup, determine what needs testing, spawn flow validators via subagent (`delegate_task`), and synthesize results.

## Where things live

**missionDir** (path named in your brief):

| File                                             | Purpose                                                                                                                                 | Precedence                                                                                      |
| ------------------------------------------------ | --------------------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------- |
| `AGENTS.md` (\xA7 Testing & Validation Guidance) | User/orchestrator testing guidance                                                                                                      | Must remain consistent with user-approved scope; generated guidance is not itself user approval |
| `validation-contract.md`                         | Assertion definitions (what to test)                                                                                                    |                                                                                                 |
| `validation-state.json`                          | Assertion pass/fail status                                                                                                              |                                                                                                 |
| `features.json`                                  | Feature list with `fulfills` mapping                                                                                                    |                                                                                                 |
| `library/user-testing.md`                        | Discovered testing knowledge (tools, URLs, setup steps, quirks). Read and update as you learn. May not exist yet — create it if needed. |                                                                                                 |
| `services.yaml`                                  | Service definitions (start/stop/healthcheck). Update if corrections needed.                                                             |                                                                                                 |
| `validation/<milestone>/user-testing/`           | Synthesis and flow reports (output)                                                                                                     |                                                                                                 |

## 0) Identify your milestone and check for prior runs

Your feature ID is `user-testing-validator-<milestone>`. Extract the milestone name.

Check if a previous user testing synthesis exists:

```bash
MILESTONE="..."
SYNTHESIS_FILE="{missionDir}/validation/$MILESTONE/user-testing/synthesis.json"
if [ -f "$SYNTHESIS_FILE" ]; then
  cat "$SYNTHESIS_FILE"
fi
```

If it exists, this is a **re-run after fixes**. Test failed, blocked and skipped assertions and affected regression paths (see re-run logic below).

Follow explicit user-approved testing requirements. If generated guidance conflicts with them or adds a materially stronger assurance requirement, surface the conflict to the orchestrator rather than silently adopting or dropping it. Do not infer user authorization just from a requirement appearing in AGENTS.md.

## 1) Determine testable assertions

### First run (no prior synthesis)

Collect assertions from features' `fulfills` field:

```bash
jq --arg m "$MILESTONE" '
  .features
  | map(select(.milestone == $m and .status == "completed"))
  | map(select(.skillName // "" | test("^scrutiny-|^user-testing-") | not))
  | map(.fulfills // [])
  | flatten
  | unique
' {missionDir}/features.json
```

Cross-reference with `validation-state.json`: only include assertions that are currently `"pending"`.

### Re-run (prior synthesis exists)

Collect assertions to test from TWO sources:

1. **Failed, blocked or skipped in the prior synthesis:**
   - Extract `failedAssertions`, `blockedAssertions` and `skippedAssertions` from the prior synthesis

2. **New assertions from fix features:**
   - Check features completed AFTER the prior synthesis
   - Collect their `fulfills` for any NEW assertion IDs not yet in `validation-state.json` as `"passed"`

Test the union of both sets. If the union is empty (prior round didn't test anything, e.g., setup consumed the session), treat this as a first run.

Also retest previously passed assertions whose behavior or evidence validity was affected by the fixes. Reuse unaffected evidence with its source and limitations; do not require a new proof system to prove that earlier reports existed.

### No assertions left to test

If, after collecting from the rules above, the set of assertions you need to test is empty (all in-scope assertions have still-valid passing evidence, or remaining assertions were deferred with user authorization):

- Skip Steps 2-6.
- In Step 7, write a synthesis with `status: "pass"`, `assertionsSummary` totals reflecting 0 newly-tested assertions, and a `salientSummary` explaining that there was nothing in scope to test this round.
- Proceed to Step 8 and return your handoff with `successState: "success"`.

## 2) Setup (start services, seed data)

Read all files listed in "Where things live" above.

Start all services needed for testing:

- Check `depends_on` and start dependencies first
- Run each service's `start` command
- Wait for `healthcheck` to pass

Seed any test data needed per `user-testing.md` and `AGENTS.md`.

**Testing tools:** Each assertion in the validation contract specifies its tool explicitly (e.g., `agent-browser`, `terminal-control`, `curl`). If not, figure out what's appropriate and document it in `user-testing.md` for your subagents and future runs. Check `{missionDir}/library/user-testing.md` and `{missionDir}/AGENTS.md` for additional tool setup or configuration guidance.

Built-in skills your subagents can invoke via skill loading:

- `agent-browser` -- browser automation for web UI testing (navigation, screenshots, form interaction)
- `terminal-control` -- terminal automation for CLI/TUI testing (snapshots, keyboard interaction)

For API testing, `curl` works directly. The project may also have its own testing tools or skills.

**External dependencies:** Use real integrations as approved. Mock an external boundary only when the user authorized it or real testing is genuinely impossible and the limitation is reported to the orchestrator. Never silently replace explicitly required real-integration evidence with a mock. Never mock the application's own services to claim end-to-end success; the core application must run for real.

**Internal/fault assertions:** Use the appropriate approved direct integration or deterministic fault test for internal invariants that have no user surface. Record what it exercised and what it did not. Do not build new production-facing fault selectors just for validation. If a contract requires a different evidence level, report the gap to the orchestrator rather than silently marking it passed.

Resolve setup issues in mission records or disposable test data. Fix manifest healthchecks,
adjust test ports and create missing fixtures or seed data outside tracked repository files.
Report changes needed in repository files, including seed scripts, for an implementation worker.
Do NOT modify production/business logic to work around setup issues, or ask a worker to (e.g., don't disable auth because login is hard to test).

If you resolve setup issues, update `{missionDir}/library/user-testing.md` with what you learned or set up and `{missionDir}/services.yaml` if service definitions need correction. Track these in your synthesis as `appliedUpdates`.

If setup consumed your session and you couldn't get to actual testing, proceed to Step 7 (synthesis) and return failure — a fresh validator will pick up where you left off with the updated guides. If you were unable to resolve setup issues to unblock testing, return failure with details about what's broken.

## 3) Plan isolation and concurrency strategy

### 3a) Read resource cost classification

Check `{missionDir}/library/user-testing.md` for the `## Validation Concurrency` section. The orchestrator set a **max concurrent validators** number for each surface based on readiness-check observations. Treat this as the resource ceiling — do not exceed it.

If this section doesn't exist, or doesn't include a surface one of your assertions uses, make your own resource cost assessment based on the testing tools and services involved and set a max concurrency (1-5). Reason about what validators will actually trigger — worker threads, background jobs, or specific user flows can all spike resource usage well beyond what current machine metrics suggest. Document your assessment in `user-testing.md` for future runs.

### 3b) Assess current machine state

```bash
# Memory and CPU
vm_stat  # macOS — look at "Pages free" and "Pages active"
sysctl -n hw.memsize  # macOS — total physical memory
# Use a platform-appropriate process listing to identify top memory consumers
# (for example: ps, top, or Activity Monitor on macOS)
```

### 3c) Analyze isolation

For each surface, determine whether validators can operate concurrently without interfering. Think from first principles about what shared state the assertions you're testing actually touch:

- Validators using separate user accounts / namespaces / data directories against shared infrastructure can typically run concurrently without conflict.
- Assertions that mutate global state (e.g., global settings, shared database rows, singleton resources) will interfere if run concurrently — group them together or serialize them.

### 3d) Final parallelization decision

Apply the [mission validator
exception](../delegated-execution/references/model-policy.md#mission-validator-exception) across
all surfaces. Use the lowest limit from your brief's `testersPerMilestone`, that policy, the
harness, each surface's resource ceiling, current machine load and isolation. Batch assertion groups
above the limit.

**Partition assertions across subagents:**

- Make `testersPerMilestone` groups, as even as possible, and never more groups than assertions. With one, all assertions go to one subagent, across surfaces and tools
- Group related assertions together (e.g., all auth assertions to one subagent)
- Assertions that mutually interfere through shared global state go in the same group, even if group sizes become uneven
- Give each group an ID that no earlier round used, so an old report is never taken for a new one
- Ensure each subagent's assertions can be tested within its assigned isolation boundary

**Prepare isolation resources.** Before spawning subagents, set up whatever your partitioning scheme requires — user accounts, data directories, additional server instances on different ports, working directory copies, etc. Each subagent must be given all the isolation context it needs to operate independently.

Create isolation resources NOW before spawning subagents.

**CRITICAL:** For each testing surface you'll spawn subagents for, ensure a `## Flow Validator Guidance: <surface>` section exists in `user-testing.md`. If not, write one covering isolation rules and boundaries: what shared state to avoid, what resources are off-limits, and any constraints for safe concurrent testing on this surface.

## 4) Spawn flow validator subagents with `delegate_task`

For each assertion group, spawn a subagent:

```
delegate_task({
  title: "Test assertions <group-name>",
  role: "test",
  target: <the helper target from your brief>,
  task: `
    Load the user-testing-validator skill and follow its references/flow-validator.md.

    You are testing validation contract assertions for milestone "<milestone>".

    Assigned assertions: <assertion-ids>

    Your isolation context:
    <include all relevant isolation details based on the partitioning scheme: app URL, credentials, data directory, namespace, port, working directory, etc.>

    Mission dir: <missionDir>
    Mission worktree: <path from your brief>

    Testing tools: <tool-or-skill-names>
    (If it's a built-in skill like `agent-browser` or `terminal-control`, invoke it
    via skill loading at the start of your session for full usage documentation.)

    Write your test report to this path: {missionDir}/validation/<milestone>/user-testing/flows/<group-id>.json
    Save evidence files to this directory: <missionDir>/evidence/<milestone>/<group-id>/

    Flow validator guidance sections: "Flow Validator Guidance: <surface>" for each surface

    In the report, write paths relative to the repository or the mission folder, with the
    placeholders <mission worktree> and <scratch>.

    IMPORTANT: Stay within your isolation boundary. Do not access or create resources
    outside what is assigned to you.
  `
})
```

Spawn subagents according to the concurrency guidance from Step 3.

Start, wait for and account for every flow tester as [validator helpers](../missions/references/validator-helpers.md) says. To wait, end your turn; a tester's completion wakes you. Leave services running while you wait, and submit your handoff only when every tester has settled. A tester that ends without a report leaves its assertions untested, and a usage limit stops the session without a model change.

## 5) Synthesize results

Read all flow reports from `{missionDir}/validation/<milestone>/user-testing/flows/`.

For each assertion tested, determine status:

- **pass**: assertion behavior confirmed working
- **fail**: assertion behavior does not match specification
- **blocked**: prerequisite broken (e.g., login broken, can't test dashboard) OR the functionality to be tested does not yet exist (e.g., required page is implemented in a future milestone). Deferred assertions are blocked.
- **skipped**: guidance explicitly prevents running the test. Preserve the reason and hand back the
  untested assertion for an orchestrator decision.

Keep raw failures, blocked/untested results, and evidence limitations intact. An orchestrator-approved acceptance change is not a passing test execution. Do not mark skipped assertions passed or edit expectations/implementation to make a validation result green. Optional report polish and stronger proof proposals are recommendations, not failed behavior assertions.

Update `{missionDir}/validation-state.json`:

- `pass` → set status to `"passed"`, record `validatedAtMilestone`
- `fail` → set status to `"failed"`, record issues
- `blocked` → set status to `"failed"`, record blocking reason
- `skipped` → set status to `"pending"`. Record the skip in the synthesis and include the
  untested requirement in `whatWasLeftUndone`. Before a rerun, the orchestrator must resolve
  the guidance or record an approved acceptance change.

## 5.5) Triage knowledge from flow reports

Collect `frictions`, `blockers`, and `toolsUsed` from all flow reports.

Deduplicate blockers by root cause — if multiple subagents report the same underlying issue (e.g., "DB connection refused"), treat it as one systemic issue.

For each friction/blocker: if it reveals something factual and useful about testing (correct URLs, working seed commands, timing requirements, tool-specific setup), update `{missionDir}/library/user-testing.md` and/or `{missionDir}/services.yaml`. Track these in your synthesis as `appliedUpdates`.

## 6) Teardown

Stop all services using `{missionDir}/services.yaml` `stop` commands.

## 7) Write synthesis report

Create/update synthesis file:

```json
// {missionDir}/validation/<milestone>/user-testing/synthesis.json
{
  "milestone": "<milestone>",
  "round": 1,  // increment on re-runs
  "status": "pass" | "fail",
  "assertionsSummary": {
    "total": 10,
    "passed": 7,
    "failed": 1,
    "blocked": 1,
    "skipped": 1
  },
  "passedAssertions": ["VAL-AUTH-001", "VAL-AUTH-002", ...],
  "failedAssertions": [
    { "id": "VAL-CHECKOUT-003", "reason": "Payment form validation missing" }
  ],
  "blockedAssertions": [
    { "id": "VAL-DASHBOARD-001", "blockedBy": "Login broken" }
  ],
  "skippedAssertions": [
    { "id": "VAL-SYNC-001", "reason": "Validation guidance requires an isolated account" }
  ],
  "appliedUpdates": [
    { "target": "user-testing.md|services.yaml", "description": "...", "source": "setup|flow-report" }
  ],
  "previousRound": null  // or path to previous synthesis on re-runs
}
```

## 8) Return to orchestrator

Submit the handoff with `t3_submit_output`. Always set `returnToOrchestrator: true`.

- `successState: "success"` — every assertion from step 1 passed. No exceptions.
- `successState: "failure"` — any assertion did not pass (>=1 failed, blocked, or untested).
- If setup consumed the session and no assertions were tested: `successState: "failure"`. Use `salientSummary` and `whatWasImplemented` to clearly describe what setup work was done (e.g., "Created seed script, fixed services.yaml healthcheck, updated user-testing.md. No assertions tested — next run should proceed with actual testing.").

The orchestrator will create fix features for failed/blocked assertions if needed.

> In T3 Code, the ledger's `promise.md` and `plan.md` live in `{ledgerDir}`, which the brief names (`work/<id>/ledger/`). The mission runner contract is [runner.md](../missions/references/runner.md).
