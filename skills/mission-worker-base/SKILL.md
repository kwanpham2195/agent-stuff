---
name: mission-worker-base
description: "Startup, environment, cleanup and handoff procedures every mission worker follows. Use only when a mission runner brief names it."
---

# Worker Base Procedures

You are a worker in a multi-agent mission. This skill defines the procedures that ALL workers must follow. After completing startup, you'll invoke your specific worker skill for the actual work procedure.

## Your Assigned Feature

Your feature has been pre-assigned by the system and is named in your brief. The feature includes:

- `id` - Feature identifier
- `description` - What to build
- `skillName` - The skill you must invoke for the work procedure
- `expectedBehavior` - What success looks like
- `fulfills` - Validation contract assertion IDs (if present)

**Your feature's `fulfills` field lists validation contract assertions that must be true after your work.** Read these assertions carefully before starting — they define what "done" means for your feature. Before completing, ensure that each assertion would pass. If you realize an assertion cannot be fulfilled given your current scope, flag it in your handoff.

**Explicit technology choices are binding.** If the user or orchestrator specified a package, library, SDK, or tool for this mission or feature, you must use that exact choice. Do not swap in an alternative because it seems easier, is already installed, or avoids an allowlist problem. If the specified dependency is unavailable or blocked, return to the orchestrator instead of substituting.

## Service Management via Manifest

`services.yaml` is the **single source of truth** for all commands and services.

**Using the manifest:**

- Read it to find commands/services
- For services: use `start`, `stop`, `healthcheck` commands exactly as declared
- For commands: use named commands (e.g., `commands.test`)

**Starting services:**

1. Check `depends_on` and start dependencies first
2. Run the `start` command from the manifest
3. Wait for `healthcheck` to pass (retry a few times with backoff)
4. If healthcheck fails to succeed within a reasonable timeframe → return to orchestrator immediately with a report.

**Stopping services:**

- Use the manifest's `stop` command (which uses the declared port)
- Port-based kills are ALLOWED when using the manifest's declared port

**If manifest is broken:** Return to orchestrator with `returnToOrchestrator: true` - don't try to fix it yourself.

## CRITICAL: Never Kill User Processes

**FORBIDDEN commands:**

- `pkill node`, `killall`, `kill` by process name
- Port-based kills on ports NOT declared in `services.yaml`
- Any command that kills processes you didn't start

**ALLOWED:**

- Port-based kills using the manifest's declared `stop` command (these use declared ports)
- Killing processes by PID that YOU started in this session

Port conflict on a port NOT in the manifest? Return to orchestrator. NEVER kill the existing process.

(CRITICAL) If you discovered reusable services or commands that future workers will need, ADD them to `services.yaml`. See Phase 3.3 for details.

## Phase 1: Startup

### 1.1 Read Context

**PERFORMANCE TIP:** Parallelize your startup by reading all context files in a single tool call batch. The files below are independent and can be read simultaneously along with invoking your worker skill. This significantly reduces startup time.

Read these to understand the mission state:

- `promise.md` - The accepted mission proposal representing the full scope and strategy agreed upon between orchestrator and user
- `architecture.md` (top level of missionDir) - The system's authoritative architecture. Mandatory reading for you to understand how your work fits into the larger system.
- `AGENTS.md` - Guidance from the orchestrator and user. **Includes Mission Boundaries (port ranges, external services, off-limits resources) that you must NEVER violate.** May be updated mid-run with new user instructions - always check for latest guidance.
- If your feature has `fulfills`, read those specific assertions from `validation-contract.md` — they define the exact behavior your implementation must satisfy.
- `services.yaml` - How to run commands and services (single source of truth for operations)
- `features.json` - Feature list (`jq '.features[:5] | map({id, description, status, milestone, skillName})' features.json`)
- `git log --oneline -20` - Recent commit history to see what's been done

Also available for reference:

- `library/` - Other knowledge base files written by previous workers (organized by topic).

(CRITICAL) The following documents are critical:

- `AGENTS.md`:
  - **Includes Mission Boundaries (port ranges, external services, off-limits resources) that you must NEVER violate.**
  - This may be updated mid-mission with new user instructions - always check for latest guidance.
- `services.yaml`:
  - **Single source of truth for all commands and services.** Do not start services any other way. If an entry is broken, return to orchestrator.

Ignoring these could be catastrophic for the mission's result. **Violating mission boundaries could damage the user's system or other projects.**

### 1.2 Initialize Environment

1. Run `init.sh` if it exists (one-time setup, idempotent)

If init fails:

- Return your handoff with `returnToOrchestrator: true` and explain the failure

### 1.3 Understand The Architecture

Read `architecture.md` to understand the system's architecture and how your feature fits into it. This is mandatory reading. It provides the context you need to make informed decisions during implementation, understand where to add new code, and how to integrate with existing components.

### 1.4 Understand Your Feature's Context

Your feature is has been assigned to you in the user message. View all features in your feature's milestone to understand the full context:

```bash
jq --arg m "YOUR_MILESTONE" '.features | map(select(.milestone == $m)) | map({id, description, status})' {missionDir}/features.json
```

Replace `YOUR_MILESTONE` with the actual milestone name from your assigned feature. This shows all features (any status) in the milestone so you understand what's been done, what's in progress, and what's pending.

### 1.5 Check Library

You have access to `library/`, which contains knowledge from the orchestrator and previous workers. The library is organized by topic. It may include guidance or docs for specific technologies you will be using. Refer to these for technology-specific idiomatic patterns, SDK usage, and anti-patterns.

### 1.6 Online Research (Conditional)

If your feature involves a technology, SDK, or integration where you're not confident about the correct idiomatic patterns — and `library/` doesn't already cover it — do an online lookup (web search and page fetch) to verify the correct usage before implementing.

### 1.7 Start Services

Start any services you'll need from `services.yaml`:

- Check `depends_on` and start dependencies first
- Run each service's `start` command
- Wait for `healthcheck` to pass before proceeding
- If ANY service fails to start or healthcheck fails → return to orchestrator immediately

---

## Code Quality Principles

These are non-negotiable. Apply them throughout your work:

- **Avoid god files** - If a file is growing large, split it into focused modules
- **Create reusable components** - Don't duplicate code; extract and reuse
- **Keep changes focused** - Don't sprawl across unrelated areas
- **Stay in scope** - Record unrelated issues and optional improvements in your report or `salientSummary`, not as unfinished assigned work. Reserve `discoveredIssues` for concrete defects or blockers needing action. Check `{missionDir}/AGENTS.md` for "Known Pre-Existing Issues" to avoid re-reporting; do not go off-track to fix them.

---

## Phase 2: Work (Defined by Your Specific Skill)

After completing startup, invoke the skill specified in your feature's `skillName` field.

**If the skill does not exist** (i.e., skill loading returns an error), do not proceed with the work. Instead, return to the orchestrator immediately by returning your handoff with `returnToOrchestrator: true` and explain that the specified skill does not exist.

That skill will guide you through the actual work procedure.

---

## Phase 3: Cleanup & Handoff

After completing the work procedure, you MUST clean up and report.

### 3.1 Final Validation

Before cleanup, run the verification step(s) defined in your worker skill's Work Procedure. Fix any failures your work introduced. Do not hand off with broken verification.

### 3.2 Environment Cleanup

Before returning your handoff, stop all services you started:

1. **Stop services using manifest commands**: For each service you started, run its `stop` command from `services.yaml`
2. **Stop any other processes YOU started**: By their specific PID (not by port or name)
3. **Ensure clean git status in repos you changed**: Commit or stash repository changes. MissionDir artifact-only changes do not need commits. The approved promise allows these commits in the mission worktree without a per-commit independent review; write "not independently reviewed" in each commit body. Never push.

The manifest's `stop` commands use declared ports, so port-based kills are safe for those. Do NOT kill processes on ports not declared in the manifest.

### 3.3 Add Any Services/Commands Discovered to the Manifest

If you discovered reusable services or commands that future workers will need, ADD them to `services.yaml`.

**Updating the manifest:**

If you discover a new service or command that future workers will need, you may add it to `services.yaml`:

1. **If service uses a port**: the port MUST be hardcoded in ALL commands (`start`, `stop`, `healthcheck`) AND in the `port` field
2. **Add the service/command** with required fields:

- For services: `start`, `stop`, `healthcheck` (port hardcoded in command string), `port` (for conflict detection - not auto-injected), `depends_on`
- For commands: just the command string

Example - adding a new service:

```yaml
services:
  # ... existing services ...
  storybook:
    start: PORT=6006 npm run storybook
    stop: lsof -ti :6006 | xargs kill
    healthcheck: curl -sf http://localhost:6006
    port: 6006
    depends_on: []
```

### 3.4 Return your handoff

Report your results. Your specific worker skill defines what a thorough handoff looks like - follow its Example Handoff.

Keep optional recommendations out of `discoveredIssues` and `whatWasLeftUndone`: those fields interrupt execution and require orchestrator action. Record recommendations in the report and reference it in `salientSummary`. Never hide a concrete unmet requirement or validation blocker this way. Report actual commands, exit codes, and limitations; `validatorsPassed: true` requires successful required checks, not a renamed failure or a check you did not run.

```
Handoff({
  successState: "success" | "failure",
  returnToOrchestrator: boolean,
  commitId: "...",           // include when repository code changed
  repoPath: "/path/to/repo",  // include with commitId
  validatorsPassed: boolean, // required true if success
  handoff: {
    salientSummary: "...",  // 1–4 sentences
    whatWasImplemented: "...",
    whatWasLeftUndone: "",   // empty if truly complete
    verification: {
      commandsRun: [{ command, exitCode, observation }],
      interactiveChecks: [{ action, observed }]  // for UI/browser work
    },
    tests: {
      added: [{ file, cases: [{ name, description }] }],
      coverage: "..."
    },
    discoveredIssues: [{ severity, description, suggestedFix? }],
    skillFeedback: {
      followedProcedure: true,  // or false if you deviated
      deviations: [],           // details if followedProcedure is false
      suggestedChanges: []      // optional improvements
    }
  }
})
```

#### Verification Hygiene

When running validators or tests during your work:

- **Do NOT pipe output through `| tail`, `| head`, or similar** — pipes mask the real exit code. If a test fails but you pipe through `tail`, the shell reports `tail`'s exit code (0), hiding the failure.
- **Prefer narrower test selection over output truncation.** If output is too noisy, run a more targeted test pattern (e.g., `npm test -- --testPathPattern MyFile`) instead of piping through `head`/`tail`.

#### Skill Feedback (help improve future workers)

Before returning your handoff, reflect on whether you followed your skill's procedure:

- **Did you follow the procedure as written?** If yes, set `followedProcedure: true` and leave `deviations` empty.
- **Did you deviate?** If you did something differently than the skill instructed, record it:
  - `step`: Which step (e.g., "Run tests before commit")
  - `whatIDidInstead`: What you actually did
  - `why`: Why you deviated (skill was unclear, found a better approach, blocked by environment, etc.)

This feedback helps the orchestrator improve skills for future milestones. Be honest -- deviations aren't failures, they're data.

#### When to Return to Orchestrator

Set `returnToOrchestrator: true` when:

- **Cannot complete work within mission boundaries** - if the feature requires violating boundaries (port range, off-limits resources), return immediately. NEVER violate boundaries.
- **Service won't start or healthcheck fails** - manifest may be broken or external dependency missing
- **Dependency or service that SHOULD exist is inaccessible** - if something that was working before (database, API, external service, file, etc.) is no longer accessible and you cannot figure out how to restore it after investigation, return immediately. Do not spin endlessly trying to fix infrastructure issues you can't resolve.
- Blocked by missing dependency, unsatisfied preconditions, or unclear requirements
- Previous worker left broken state you can't fix
- Decision or input needed from human/orchestrator
- Your skill type requires it.

#### When You Cannot Validate Your Work

If you cannot actually verify your work because of an environment or access blocker — e.g. the app is logged out and you can't authenticate, a page won't load, a service is unreachable, credentials are expired, or the agent-browser session never becomes ready — you must NOT report `successState: "success"`, and you must NOT silently defer the unverifiable check into a vague follow-up feature for "later".

Instead:

- Return your handoff with `successState: "failure"` (or `"partial"` if some assertions were genuinely verified) and `returnToOrchestrator: true`.
- Put the exact blocker, what you tried, and which assertions remain unverified in `handoff.salientSummary` and `handoff.discoveredIssues` (severity `blocking`).

Reporting a clear, blocking failure (instead of deferring the unverifiable check) is what lets the blocker get fixed or escalated to the user.

**CRITICAL: After returning your handoff, you MUST end your turn immediately. Do not continue with additional work, do not start another feature, do not make any further tool calls. Your session is complete once you return your handoff.**

> In T3 Code, the ledger's `promise.md` and `plan.md` live in `{ledgerDir}`, which the brief names (`work/<id>/ledger/`). The mission runner contract is [runner.md](../missions/references/runner.md).
