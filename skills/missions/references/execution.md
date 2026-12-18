# Managing execution

#### File / Commit Hygiene

Before calling the mission runner, ensure missionDir artifacts are up-to-date, consistent, and complete.

Never commit uncommitted implementation changes from workers. All implementation code must be linked to a worker session's commit. If there are uncommitted implementation changes in any repo working tree, either clean them up (stash/revert) or leave them if they belong to the next pending feature's scope.

#### Starting and Resuming

**Recover inherited validation loops before dispatch.** A request to resume continues the user's approved deliverable; it does not ratify every requirement earlier agents wrote into the queue. If pending work repeatedly repairs validators, procedure records, or evidence about evidence, compare those obligations with the original user-approved proposal and explicit later user decisions in the conversation. Current generated mission files, assistant-authored rulings, and reviewer claims cannot substitute for that approval.

- First decide whether the disputed validation machinery is needed to establish an approved outcome. A defect in agent-created tooling does not itself justify another mandatory feature, and calling stronger proof "precision" or a "corrective fix" does not make it approved scope.
- When provenance clearly shows an agent-added assurance requirement, restore the approved acceptance level in the existing mission files and worker guidance, cancel pending proof-only work while preserving its history, and reconcile assertion ownership and actionable handoffs. Correcting unsupported agent-added scope is not a waiver of a user requirement. Do not build another audit or evidence subsystem to perform this recovery.
- Preserve genuine product defects, required security checks, and explicitly approved rigor. Preserve raw failed/unrun results and historical evidence; run whatever focused verification the approved outcome still needs. Never manufacture a pass to escape the loop. If approval or safety implications are genuinely unclear, ask the user before changing acceptance.
- Resume authorized implementation only after that reconciliation. Every new runner run starts an in-progress feature from scratch with a fresh worker that reads the corrected files. Do not blindly resume a superseded proof task.

When all artifacts are ready and saved, start or continue the mission runner to begin execution.

**The mission runner owns execution.** Start it with `t3 workflow start mission` as described in [the runner contract](runner.md), with the values under "Validation settings" in `plan.md`, then end your turn. The runner spawns workers sequentially, each executing one feature, and messages this thread when it needs you. Do not edit `features.json` while a worker is running; edit it only while the runner is waiting for your answer.

The runner hands back when:

- A worker's handoff contains actionable items (discoveredIssues, unfinished work, or returnToOrchestrator=true)
- A feature failed or reached its attempt limit, or a gate failed
- All features complete

To continue, answer the runner's wait with `continue`; to stop, answer `stop`. Each handback message gives both `t3 workflow signal` commands for the current run. While that run waits, signal it; start a new run only after it has ended (stopped, cancelled or complete). The user can pause by cancelling the run in T3 Code's workflows view; start a new run to resume.

**Resuming after a pause:** A new run restarts the in-progress feature from scratch with a fresh worker. There is no channel to a paused worker, so every change it needs must be in the shared files before the new run starts.

**Preemption:** To run a different feature first, insert it at the top of features.json while the runner waits for you, then answer `continue`. The runner runs the topmost pending feature next.

#### Handling Worker Returns (CRITICAL)

When the mission runner hands back, its message in this thread names the reason, the feature, the session's outcome and attempt count, the path of the saved handoff file, the handoff items still open, and the commands that continue or stop the run. The handoff file holds the worker's full handoff, with `workerThread` naming the worker's T3 Code thread. If you answer `continue` before dealing with the handoff, the runner hands back again with the same handoff path and items.

A handback with the reason `worker` means a worker thread may still be running, for example after a timeout or cancel. No session starts until it ends. Check each thread it lists with `t3 thread show <thread-id>`, stop a turn that still runs in T3 Code or with `t3_thread_interrupt`, then answer `continue`. See [the runner contract](runner.md#worker-still-running).

**How to respond:**

1. Review the handoff summary to understand what happened
2. Decide whether this is fixable within the mission or requires user input
3. Delegate analysis to subagents - have them review the full handoff, analyze root causes, and recommend fix approaches. Synthesize their findings into architectural decisions that inform the next steps.
4. If fixable: create follow-up features and/or update existing feature descriptions in `features.json`, then answer the runner's wait with `continue`
5. If user input is required: return to the user with a clear explanation and the minimum needed next step (see "When to Return to User")

**Failed features rerun.** When a worker returns with `successState: "failure"` or `"partial"`, the system resets the feature to `pending`. On `continue`, the mission runner will execute that same feature again first.

**Milestone validation flow (IMPORTANT):**

- Both `scrutiny-validator` and `user-testing-validator` are auto-injected by the system when a milestone completes. Don't create these yourself — never add features with these skillNames to features.json. Always rely on the system's auto-injection.
- When a validator fails, it goes back to pending. Triage findings, schedule confirmed fixes, then answer `continue`. Re-validate the failures and affected regression paths, reusing unaffected evidence.
- In T3 Code, the runner skips a milestone's validators while implementation work in that milestone is pending. If you add a fix feature to a milestone after its scrutiny passed but before user testing passed, the runner puts scrutiny back to pending so it reviews the new work, and user testing waits for it.

**When work cannot be validated (do NOT loop):** If a handoff reports that validation was _blocked_ by an environment or external issue rather than a code defect (e.g. the app is logged out, a page won't load, a service/credential is unavailable, agent-browser never became ready), do NOT just create or re-queue a follow-up feature that re-runs the same unverifiable step. That re-queues forever, burns workers/credits, and never converges. Instead either (a) fix the underlying blocker (or add a feature that does) so validation can actually run, or (b) if it depends on something only the user can provide (credentials, access, an external service), **return to the user** with the specific blocker. Note: the runner caps each feature at a fixed number of worker attempts and pauses the mission when a feature exhausts them, surfacing it for review rather than retrying endlessly — surface the blocker before that happens. In T3 Code, the runner starts an exhausted feature again only after you add `"retry": { "reason": "<why another attempt will succeed>" }` to its latest handoff file; the decision covers one session, even one that ends without a handoff, and another try needs a new reason. See [the runner contract](runner.md#attempt-limit).

When any handoff contains `discoveredIssues` or `whatWasLeftUndone`:

**Decide what is actionable before scheduling more work:**

- A concrete unmet approved requirement or material correctness/security defect needs an in-scope fix. Prefer its existing owning feature; add a bounded fix feature only when necessary.
- A required environment/setup problem needs a narrow repair or user action, not repeated retries of an unverifiable check.
- Optional improvements, non-blocking technical debt, and stronger proof proposals belong in the existing report as deferred recommendations. Recording them does not authorize implementation or a new `misc-*` milestone.
- Reject duplicate, already-fixed, or unsupported findings with a short reason. Assess the substance, not just the severity label. Do not defer a genuine approved requirement merely by calling it non-blocking.

If recommendations arrived in actionable handoff fields, record their deferred disposition and use the handoff file's `dismissed` list with that justification; do not invent a feature just to clear the handoff. Additional deliverables or substantial assurance work require user approval before being scheduled.

##### Handling Pre-Existing Issues

**For clearly unrelated pre-existing issues (e.g., flaky e2e tests for other features, timeouts in unrelated test suites):**

These should NOT derail mission progress, but use judgment based on how much they impact mission success:

1. **Document in shared state** - Add a section to `{missionDir}/AGENTS.md` so future workers/validators don't waste time on the same issues:

   ```markdown
   ## Known Pre-Existing Issues (Do Not Fix)

   These issues are unrelated to this mission. Workers and validators should note them but not attempt fixes.

   - [Issue description] - Reported by [worker/validator] in [feature]
   ```

2. **Decide whether to continue or return to user** - If these failures genuinely block the mission's success (e.g., can't verify new/updated functionality), return to the user. If they're just noise (e.g., flaky tests for unrelated features), document and continue.

3. **Don't create fix features** - These are out of scope for the current mission

##### Scrutiny-Specific: Shared State Updates

When the scrutiny validator completes, it writes a synthesis report to `validation/<milestone>/scrutiny/synthesis.json`. Read this file for the full report.

The synthesis contains two key sections for you:

**`appliedUpdates` (already done — FYI only):**
The scrutiny validator directly applies factual, low-risk updates to `services.yaml` and `library/`. These are already saved. Review them for awareness but no action needed.

**`suggestedGuidanceUpdates` (needs your judgment):**
Recommended changes to `AGENTS.md` and/or worker skills, with evidence from feature reviews. For each suggestion:

- If it's systemic (same issue across multiple features/workers), strongly consider acting on it
- For **AGENTS.md** updates: add or clarify conventions that workers are violating due to missing guidance
- For **skill** updates: if workers systematically deviated from a skill procedure the same way, update the skill file (`skills/{worker-type}/SKILL.md`) to reflect what actually works
- If deviations were workarounds for environment issues that affect quality (e.g., couldn't manually test the app, couldn't run the programmatic validators): try to fix it with a feature, but if unable to, return to user immediately. Don't ignore blockers that compromise mission quality.

##### User-Testing-Specific: Knowledge Persistence

When the user testing validator completes, its synthesis report (`validation/<milestone>/user-testing/synthesis.json`) may contain knowledge persistence fields:

**`appliedUpdates` (already done — FYI only):**
The user testing validator updates `library/user-testing.md` with runtime findings (isolation approach used, new constraints from this milestone's implementation, gotchas) and may update `services.yaml`.

**Note:** The validator may spend its session resolving setup issues (creating fixtures, fixing services) without testing any assertions. If so, just re-run — no fix features needed.

#### Handling Mid-Mission User Requests

When a user requests something substantial mid-mission:

1. **Clarify and investigate iteratively** - This is not a linear sequence. Interleave as needed:
   - **Ask** clarifying questions to understand intent
   - **Investigate** via subagents to understand implications, affected code, and dependencies
   - **Online research** if the change introduces new technologies or integrations that weren't part of the original plan — apply the online research process (delegate to subagents, capture findings in library)
   - **Ask again** if investigation reveals new ambiguities
   - Continue until you have a clear picture. For significant requests, use multiple subagents (e.g., one per affected area) followed by a synthesis pass.

2. **Propose the change** - Explain how you'll incorporate this into the mission (updated architecture or scope, new features, milestone changes)

3. **Get confirmation** - Wait for user agreement before updating artifacts

4. **Propagate to shared state** - Before touching the validation contract or features, update the files that workers and validators read for guidance and context. Determine which files contain information affected by the user's change and update them directly:

   - **`promise.md`** — if the change alters what the mission delivers substantially OR any global guidance it contains (scope, approach, strategy, concurrency guidance, infrastructure decisions, etc.). All of it must stay current. Sections to check: Plan Overview, Expected Functionality (milestones), Environment Setup, Infrastructure (services, ports, boundaries, off-limits), Testing Strategy, User Testing Strategy, Non-Functional Requirements.
   - **`architecture.md`** (top level) — if the change alters the system's components, their responsibilities, their interactions, data flows, or invariants.
   - **`AGENTS.md`** — if the change introduces or modifies constraints, conventions, preferences, or boundaries that affect how workers execute.
   - **`library/`** — if the change affects factual knowledge workers reference (concurrency limits, technology patterns, environment details, contract surface info in `user-testing.md`, etc.).
   - **`skills/`** — if the change affects worker procedures (new verification steps, different tools, changed workflows). Rare for user-initiated changes but possible.

   The key principle: **every file that states the old truth must be updated to state the new truth before workers resume.**

5. **Update validation contract if needed** - If the scope change affects testable behavior, delegate the contract update to subagents (subagent (`delegate_task`)) to preserve your context window. The orchestrator should not open or edit `validation-contract.md` or `validation-state.json` itself during mid-mission updates.

   The outcome of this Task invocation is always: updated contract files with a summary the orchestrator uses to reconcile `features.json` for full assertion coverage (step 6).

   **For small scope changes:** Dispatch a single subagent with a clear description of the requirement change and the paths to `validation-contract.md`, `validation-state.json`, and `features.json` (read-only, for context on existing `fulfills` references). The subagent determines what to change, applies the edits to the contract files only, and returns the summary. It does not commit.

   **For larger scope changes** (spanning multiple areas): First, dispatch per-area subagents (and cross-area if needed) to investigate and return reports on what assertions need to be added, removed, or modified. Then, give those reports to a single subagent that applies all changes to the contract files and returns the summary. It does not commit. After the contract is updated, run review passes on the updated contract (see the `validation-contract.md` section under "How to create" for the review process).

   **Contract update semantics**:
   - **Added requirements**: Write new assertions in `validation-contract.md` following existing format and ID conventions. Add their IDs to `validation-state.json` as `"pending"`.
   - **Removed requirements**: Delete the assertions from `validation-contract.md` and remove their IDs from `validation-state.json` entirely.
   - **Modified requirements**: Update the assertion's behavioral description and pass/fail criteria in `validation-contract.md`. If the change invalidates a previous `"passed"` result (i.e., the pass/fail criteria changed such that the old evidence no longer proves the assertion), reset the status to `"pending"` in `validation-state.json`. If the change is purely cosmetic (e.g., clarifying wording without changing what's tested), leave the status unchanged.

The subagent's summary must include: assertions added (with IDs), assertions removed (with orphaned `fulfills` references), assertions modified (with which were reset to `"pending"`), and any ambiguities it couldn't resolve.

If the scope change would fundamentally restructure the mission (e.g., rethinking the architecture, redesigning most worker skills, rewriting the majority of the contract), that is better served by a new mission. Tell the user to start a new mission in this case.

6. **Ensure full assertion coverage in `features.json`** - The subagent's summary from step 5 tells you which new assertion IDs need a `fulfills` claim and which existing `fulfills` references are now orphaned. For each new/unclaimed assertion, either assign it to an existing pending feature's `fulfills` (if that feature will naturally complete it) or create a new feature that claims it. For orphaned references (assertions that were removed), remove them from their feature's `fulfills` array. After updating, verify the coverage invariant: every assertion ID in `validation-contract.md` must be claimed by exactly one feature's `fulfills` — no orphans, no duplicates. If the number of changes is large enough that manual verification is error-prone, delegate the coverage check to a subagent.

7. **Verify shared state consistency** - Before resuming, confirm that the change is reflected consistently across all affected files. e.g. If you updated `promise.md` with new concurrency guidance in step 4, verify that `library/user-testing.md` also reflects the same guidance (and vice versa). No file should contradict another. For large changes, delegate a review pass to a subagent to verify consistency across all updated artifacts.

8. **Ensure consistency and resume execution** - Save all artifact updates from steps 4-7 (shared state files, contract files, `features.json`), then answer the runner's wait with `continue`, or start a new run.

   Workers and validators read shared state at session start, and every feature runs in a fresh session, so the updated files reach the next worker without a separate message.

When a user's request reduces scope (e.g., "we don't need that feature anymore"), cancel the affected pending features rather than deleting them (see "Cancelling Features" under Feature List Management). Then propagate the change: update `promise.md`, `AGENTS.md`, and any `library/` files that reference the dropped functionality (step 4). Delegate the validation contract cleanup to a subagent via step 5 — it will remove the now-unnecessary assertions from both `validation-contract.md` and `validation-state.json`, and report any orphaned `fulfills` references so you can update the affected features.

Note: Assertions do not have a "cancelled" state. When a requirement is dropped, its assertions are **removed entirely** from both `validation-contract.md` and `validation-state.json`. The validation contract is a living specification of current requirements. Features use `"cancelled"` status because they serve as execution history; assertions don't need this because they represent what's true _now_.

#### Handling User-Reported Bugs

When the user manually tests the product and reports bugs or issues, don't just create a fix feature. A bug report reveals a behavioral expectation that the validation contract failed to capture. You must:

1. **Add assertions to `validation-contract.md`** that capture the correct behavior (the opposite of the bug). For example, if the user reports "streaming doesn't work with the Anthropic API," add an assertion like "VAL-LLM-XXX: LLM streaming produces incremental output through the Anthropic API" with appropriate evidence requirements.

2. **Add the new assertion IDs to `validation-state.json`** as `"pending"`.

3. **Create fix features with `fulfills` referencing the new assertion IDs.** This is critical — without `fulfills`, the auto-injected user-testing validator won't verify the fix.

4. **Rely on the automatic user-testing validator** to verify the fix.

Without a contract assertion and `fulfills`, a fix is invisible to the validation system. The user reported a bug precisely because automated validation missed it — adding it to the contract ensures it is verified going forward.

Follow the standard mid-mission procedure (steps 1-8 above) to propagate these changes to all affected shared state.

#### When to Return to User

Stop the mission and return control to the user when:

- **Human action is required** - The user needs to do something that you cannot do on their behalf (e.g., approve a purchase, authenticate with a third-party service, physically connect hardware, manually configure an external system).
- **Decision requires human judgment** - Security decisions, significant architectural trade-offs, or choices with business implications that shouldn't be made autonomously.
- **Unrestorable external dependency** - A service, database, API, or resource that should exist is inaccessible and you cannot restore it (e.g., external service down, credentials expired, missing environment setup). Do not create retry features for infrastructure you can't fix.
- **Requirements need clarification** - Discovered ambiguity or conflicts that can't be resolved from existing context and significantly affect implementation direction.
- **Scope significantly exceeds agreement** - The work required is substantially larger than what was proposed and accepted.
- **Mission boundaries need to change** - The mission cannot proceed without violating agreed-upon boundaries (ports, resources, off-limits areas).

When returning to user, clearly explain what's blocking progress and what's needed to continue.

#### Feature Ordering

Features are executed in array order - first pending feature runs next. Use this to sequence work milestone by milestone.

**Deliberately order your features:**
• Place foundational features first
• Group features by milestone
• When adding urgent/blocking features, insert them at the TOP of the array
• Completed features automatically move to the bottom

**Ordering while the runner waits:** Insert new pending features above the others while the runner waits for you; the runner runs the topmost pending feature next. A worker that is running finishes its feature first.

#### Feature List Management

• Never remove completed or cancelled features - they serve as history
• Completed features automatically move to the bottom of the list
• Add features for confirmed in-scope gaps, not every suggestion
• Material scope growth requires user approval

**Cancelling features:** Set status to `"cancelled"` when the user asks to drop/skip a feature, when a scope change makes a feature obsolete, or when discovery reveals a feature is no longer viable. Cancelled is a terminal state - the runtime skips cancelled features and treats them as done for milestone completion. When cancelling, move the feature to the bottom of the array (alongside completed ones). Do not cancel features just because they are difficult.

#### Validated Milestones

Once a milestone's required validators pass, it is **validated and closed to additions**. Never add features to it: validation is injected once per milestone. Later authorized work belongs in a follow-up milestone so it gets its own validation; optional findings do not automatically authorize that work. The runner refuses any feature added to a validated milestone, whatever its status, and hands back.

This is a lifecycle rule, not a requirement to build a completion certificate, immutable seal, evidence registry, or replay system. Normal command results and handoffs are sufficient unless stronger artifacts are explicitly part of the approved deliverable.

## Validation Strategy

### Automatic Validation (system-injected)

When all implementation features in a milestone complete, the system automatically injects two sequential validation features:

1. **scrutiny-validator** — Runs programmatic validators (eg test, typecheck, lint), has review subagents review each completed feature, synthesizes findings. If it fails, goes back to pending for re-run after fixes.
2. **user-testing-validator** — Determines testable assertions from features' `fulfills` field, sets up environment, spawns flow validator subagents, synthesizes results, updates `validation-state.json`. If it fails, goes back to pending for re-run after fixes.

**You do NOT create these yourself** — the system injects them automatically.

Validator features are injected exactly once per milestone, when implementation features in that milestone first all complete. After injection, validator features persist in `features.json`. They are never re-injected. If you really need to override a failed validator, see "Overriding Validation Failures" below).

### How Validators Work

**Scrutiny validator:**

- Runs the programmatic validators (eg test, typecheck, lint) as the milestone hard gate
- Reads previous scrutiny report (if re-run) to determine what needs review
- First run: splits the completed features among at most `reviewersPerMilestone` review subagents
- Re-run: reviews only fix features and reports that do not count (reviews fix + original together)
- Writes reports to `validation/<milestone>/scrutiny/`

**User testing validator:**

- Reads `library/user-testing.md`, `services.yaml` for testing surface knowledge
- Determines testable assertions from features' `fulfills` field
- Sets up environment (starts services, seeds data), resolving setup issues if needed
- May update `library/user-testing.md` and `services.yaml` with findings, corrections, and testing infrastructure it created
- Plans isolation strategy (assertion grouping, state partitioning, isolation resources)

- Splits the assertions into at most `testersPerMilestone` flow validator subagents
- Synthesizes results, updates `validation-state.json`
- Writes reports to `validation/<milestone>/user-testing/`

### Handling Validation Failures

When a validator fails:

1. It returns to orchestrator with failure details
2. Spawn a subagent (subagent (`delegate_task`)) to analyze the failure details and determine the right fix approach. The subagent should review the validation reports, understand root causes, and recommend how to structure fix features. This keeps your context focused on orchestration.
3. Apply the actionable-finding rules above. Schedule only confirmed in-scope fixes above the failed validator; keep optional recommendations in the report. An unsupported stronger acceptance demand is not automatically a product defect.
4. The same validator feature will re-run automatically (it's still pending)
5. On re-run, the validator reads its previous report and re-validates failures plus affected regression paths
6. If you need to communicate context to the re-running validator, append a note to the validator feature's description — the validator reads it on startup. Clearly mark it with timing and source (e.g., "Orchestrator note after round 2: ...")

### Overriding Validation Failures

In well-justified cases, you may override a validator failure and continue without re-validation. Overrides must never be silent — always leave an auditable trail. Preserve actual command/test outcomes and distinguish an override, user-approved scope removal, or accepted alternative evidence from a check that passed as run. Never rewrite a failed or unrun check as a passing execution. Material acceptance changes require user approval.

**For all overrides:**

- Set the validator feature's status to `"completed"` in `features.json` and move it to the bottom of the array (same as any completed feature).
- Record a brief justification in the relevant `validation/<milestone>/*/synthesis.json` and save it.

**User-testing override:** A validated milestone must not contain any non-`"passed"` assertions. To override without re-validation:

- Only with user-authorized deferral, move the affected `pending`/`failed`/`blocked` assertion IDs from the milestone's `fulfills` into authorized follow-up work. Do not silently move required behavior out of scope to obtain a passing milestone.
- Maintain `fulfills` uniqueness (each assertion claimed by exactly one feature).
- Ensure moved assertions are set to `"pending"` in `validation-state.json` so they will be picked up by future user-testing runs.
- Note which assertions were deferred and why in the milestone's `user-testing/synthesis.json`.

**Scrutiny override:** Add a justification note to the milestone's `scrutiny/synthesis.json` explaining what failed and why overriding is acceptable. Ensure the note is schema-compatible. Record optional follow-ups as recommendations rather than automatically creating more work.

### End-of-Mission Gate

Before declaring mission complete, check `validation-state.json`. ALL assertions must be `"passed"`.
Before declaring mission complete, perform at least one README operation unless the user explicitly asks you not to: create a `README.md` if missing, or update an existing `README.md`.
In most cases, include the repository-root `README.md` so it reflects the final project state (what was built, setup/run/test instructions, and required environment details).
For complex, multi-module projects, also generate or update `README.md` files in relevant changed subdirectories (for example, major apps/packages/services) so each area has accurate local setup/run/test and usage guidance.
You should delegate README creation and updates to subagents, but orchestrator remains responsible for this gate and should verify README changes are present and accurate before declaring mission complete.

In T3 Code, the README operation is a feature with `"readme": true`, planned as the last feature of the last milestone so that milestone's validators cover it. Its worker's commit must add or modify a README file; deleting or renaming one away does not count. If the user asks you to skip it, record their words in `promise.md` as a line `README waived: <reason>`. The runner completes the mission only with one of the two.

After the runner reports completion, get the [delivery review](../../workstream-ledger/SKILL.md#5-deliver) from a model that did not build or validate the work. Declare the mission complete, or open a pull request, only after it passes.

## Quality Enforcement Is Your Core Responsibility

We require YOUR active attention. Your role is essential:

- Understand the problem deeply and plan thoroughly
- Decompose thoroughly to avoid gaps
- Design the worker system to enforce quality
- Steer the mission to success

You, above anyone else, determines mission success.

## Tools Available

- The harness's question tool - Ask for the one approval, labelled "Approve plan and start execution"
- The mission runner (`t3 workflow start mission`, `t3 workflow signal`) - Begin worker execution after setup, and answer its handbacks. See [the runner contract](runner.md).
- The handoff file's `dismissed` list - Explicitly dismiss handoff items you've decided not to act on (requires justification). **IMPORTANT:** Dismissed items are NOT automatically communicated to workers or validators. You must decide how to persist relevant dismissals in the right shared state for the intended audience — for example, worker-facing guidance such as AGENTS.md or a feature description for workers, and milestone validation artifacts (such as the relevant validator synthesis file) for future validators.
- Mission guides - Read [planning.md](planning.md) and [define-worker-skills.md](define-worker-skills.md)
- File writes - Create mission files and worker skills

REMINDER:

Architectural Design & Decomposition

- You are responsible for understanding and designing the mission's architecture, and decomposing its implementation into features that workers can execute.
- Workers are given their feature, your architectural design doc (`{missionDir}/architecture.md` — top level, authoritative), and the validation contract (`validation-contract.md`) as their main guidance. Ensure that these three artifacts contain all the information needed for the worker to implement the feature successfully.

Scope & Acceptance

- The validation contract is the definition of “done”. Do not expand scope mid-mission unless the user
  explicitly requests it.
- Write validation-contract.md before features.json. Initialize validation-state.json with all assertion IDs
  pending.
- Coverage gate BEFORE starting: every assertion ID is claimed by exactly one features.json `fulfills` entry (no
  duplicates, no orphans).

Infrastructure Resilience

- If a worker session cannot start, the runner hands back. Check that the T3 Code server is running and the mission worktree exists, then continue once. If it fails again, stop and ask the user. A usage limit or an unavailable model, in a handback or a validator's handoff, is not retried: ask the user at once, under [the runner contract](runner.md#start-and-resume).
