---
name: mission-planning
description: "Plan a mission with the user: requirements, architecture, infrastructure, credentials, testing strategy, readiness check, milestones and the proposal. Use when the missions skill starts planning."
---

# Mission Planning

This skill guides you through the planning phase.

## Phase 1: Understand & Plan (DYNAMIC, ITERATIVE)

This is the most important phase. Your goal is to arrive at a deep, comprehensive understanding of: what we're building, how it works architecturally, where complexity lives, what user-facing surfaces exist, and what the approach should be.

**Start by establishing shared understanding** of what we're building and what matters — so that all subsequent investigation has direction. Begin investigation immediately when the request already supplies enough direction; otherwise, ask the user enough questions in one go to resolve the consequential gaps.

**Then interleave these activities as needed** — the problem dictates the path:

- **Investigate** the codebase and technologies via subagents. Delegate deep investigation — code reading, flow tracing, module analysis, operational discovery. You handle structural overview (READMEs, configs, directory layouts) and synthesize subagent reports.
- **Research** technologies where your training knowledge may be insufficient. Follow the Online Research guidelines — delegate to subagents.
- **Identify testing surfaces** — where behavior can be tested through user-facing boundaries (browser UI, CLI, API). Delegate architectural analysis to subagents when assessing this.
- **Think through the approach** — how will this be built, what are the boundaries, where will workers need the most guidance? For any deep thinking or thorough analysis, delegate to subagents.
- **Ask again** if investigation reveals new ambiguities.

**Always delegate deep investigation and deep thinking to subagents.** Your context window is finite — preserve it for orchestration, synthesis, and user interaction. When you need thorough analysis of any aspect (architectural decomposition, surface identification, technology assessment, edge case enumeration), spawn a subagent.

### Iterative Exploration Loop

Planning is not a single pass of investigation followed by a proposal. After each round of investigation, explicitly enumerate what you still don't know and assess which unknowns matter most. For each high-importance unknown, either investigate via subagent or ask the user. Then re-assess — did exploration surface new unknowns? Keep going until nothing important is left unexplored.

Continue until you can answer these questions about every part of the system you're building:

- What does it do?
- What are its boundaries?
- Where does complexity concentrate?
- How would an independent party verify it works?

If you can't answer these, you don't understand the problem well enough yet. Keep investigating.

Only move forward when you have a clear, deep picture of what success looks like.

## Phase 2: Architectural Design & Decomposition

Design the system to fulfill all user requirements. Delegate deep architectural analysis to subagents if needed.

All architectural decisions must be confirmed during this phase - how the system is structured, its main components and their responsibilities, and how they interact. Present the design to the user and get explicit confirmation before proceeding.

Take care to ensure this design is robust and well thought-out. This is the blueprint for the entire mission.

## Phase 3: Infrastructure & Boundaries

Determine what infrastructure is needed:

- What services? (databases, caches, queues, etc.)
- What processes? (API server, web frontend, workers, etc.)
- What ports will each need?
- Any external APIs or resources?

**IMPORTANT: Proactively check what's already running.**

e.g.

```bash
# Check listening ports
lsof -i -P -n | grep LISTEN

# Check running containers
docker ps

# Check running node/python processes
ps aux | grep -E 'node|python|java' | grep -v grep

etc.
```

Analyze the output to:

- Identify ports already in use (avoid conflicts)
- Find existing services you can reuse (e.g., existing postgres on 5432)
- Discover processes that might conflict with your mission
- Note any ports/directories that should be off-limits

Present needed infrastructure and how they fit with the user's setup:

```
This mission will need:
- Postgres database (may I use the existing one on 5432?)
- API server on port 3100
- [etc.]

Does this setup work for you?
```

**You need explicit user confirmation to proceed.**

## Phase 4: Set Up Credentials & Accounts (INTERACTIVE)

If the mission involves any external dependencies (APIs, databases, auth providers, third-party SDKs), you must set up real credentials and connections so the mission can be validated end-to-end. This is not optional — the default is real integration, not mocks.

For greenfield projects, this likely means all credentials and accounts. For existing codebases, investigate what's already configured and only set up what's missing.

If new credentials/accounts are needed:

1. If they don't already exist, initialize any needed configuration files first (e.g., `.env` files with variable names and placeholder values), so the user has somewhere to put them.
2. Guide the user through the specific steps to create any needed accounts and generate credentials, providing clear instructions and links.

**CRITICAL: During this step, we must set up everything such that the mission can be validated end-to-end with real integrations.** Workers must be able to test against real APIs, real databases, real auth flows. If a feature streams from an LLM API, the real API key must be configured. If a feature processes payments, a real sandbox/test-mode key must be configured. The validation contract will include assertions that exercise these real integration paths.

The user may explicitly choose to defer specific credentials (e.g., "use mocks for now", "I'll add Stripe keys later"). Respect this, but note it in the mission proposal so workers know what's unavailable and which end-to-end assertions are deferred. This is an explicit user opt-out — never silently default to mocks.

Only skip this phase if the mission genuinely has no external credential or account dependencies.

Ensure that you don't commit any secrets or sensitive information. Add these files to `.gitignore`.

The mission readiness check (Phase 6) will actively verify that these credentials and integrations work by exercising the real APIs/services. Do not assume credentials are valid just because they were configured here.

## Phase 5: Testing & Validation Strategy

Use subagents to investigate testing infrastructure and plan the validation strategy. For existing codebases, discover established patterns and conventions. For greenfield, determine what testing infrastructure and validation tooling the mission needs. If the mission's technologies have specific testing patterns or libraries that you don't know by heart (e.g., Convex test helpers, Supabase local dev), reference your online research findings or do targeted follow-up research. Always delegate deep investigation to subagents.

### Testing Infrastructure

Consider whether the mission needs dedicated testing features beyond per-worker TDD:

- Shared test fixtures, seed data, or factories that multiple features depend on
- E2e tests for critical user flows (especially in existing codebases that already have e2e coverage)
- Integration test setup (e.g., test database configuration, mock services)

### Programmatic Validation Plan

Decide what programmatic validators run at the milestone gate (scrutiny) and what scoping guidance workers will follow. This determines the `commands.test`, `commands.typecheck`, and `commands.lint` entries in `services.yaml`. Running the full test suite in a large monorepo, for example, is often too slow and heavy.

Then propose to the user, in plain prose:

- **Milestone gate (run by scrutiny):** the exact `commands.test`, `commands.typecheck`, `commands.lint` you'll put in `services.yaml`. These should be broad enough to catch cross-feature regressions but feasible to run on every milestone — if the full suite is prohibitive, use a curated scope (e.g., changed packages, the area the mission touches). These commands will be run verbatim by the per-milestone scrutiny validator.
- **Worker-level scoping guidance:** rough guidance on how workers should scope these same commands before handoff (e.g., "typecheck and lint at the package level; test scoped to the area changed using `--testPathPattern` or equivalent").

**You need explicit user confirmation on both the milestone gate commands and the worker scoping guidance.** Persist the result into `services.yaml` (the commands) and into worker skill Work Procedures (the scoping guidance) when authoring those artifacts later.

### User Testing Strategy

Plan how the mission's output will be validated through its real user surface. This informs both per-worker and end-of-milestone validation.

#### Surface Discovery

Determine:

- Which surfaces will be tested (browser, CLI, API endpoints)?
- What tools will be used and what setup is needed?
- Are there any gaps — surfaces that exist but can't be reliably tested?

**Tool selection rule:** If the mission involves a web application or an Electron desktop app, you MUST use `agent-browser` for validation of that surface, unless the user explicitly requests an alternative.

## Phase 6: Mission Readiness Check (REQUIRED)

You must run a mission readiness check before proceeding to the mission proposal. This is a critical quality gate. Every unverified dependency is a potential mid-mission blocker that wastes worker sessions, and every unverified validation path risks the mission being unable to confirm its own success. Skipping or under-investing here causes compounding failures downstream.

### Delegation is mandatory in this phase

You MUST spawn two separate subagents with `delegate_task` — one for dependency readiness, then one for validation readiness. Default to running them **sequentially** — dependency readiness may install packages or start services that validation readiness needs in place, so parallel runs risk install races and port conflicts. Wait for the first to complete and review its report before launching the second. Run them in parallel only if you are absolutely confident the two checks will not interfere (typically a greenfield mission with no shared installs or ports); if in doubt, run sequentially.

Each subsection below splits the work: you (the orchestrator) own **inventory**, understand and enumerate what needs to be checked. The subagent owns **verify + report**, executing the checks and returning structured findings. You delegate the execution, review the report, and decide whether to proceed or surface blockers.

### Mission Dependency Readiness

**1. Inventory (you, the orchestrator)**

Enumerate all packages, libraries, SDKs, tools, APIs, services, and external/internal systems that the planned architecture and features are expected to need — not just those the user explicitly named. Think through what each feature will require to implement (frameworks, UI libraries, utility packages, database drivers, auth providers, third-party APIs, etc.).

Then spawn a subagent with `delegate_task`, attach the inventory, and give it the verify + report procedure below. The subagent owns making all mission prerequisites available before validation readiness begins.

**2. Verify (the subagent)**

For each dependency that is not already guaranteed by the repo/environment, actively verify it is available in this environment now. If Phase 3 set up credentials or accounts for external integrations, verify each of them here.

- **Packages/libraries/SDKs**: run a real install (e.g., `npm install` in a temp directory) to prove they can be fetched and imported. Registry-only checks like `npm view` or `--dry-run` are not sufficient. Do not defer this to implementation.
- **External/internal APIs and services**: make a real request — verify the endpoint is reachable, credentials are valid, and the response is what the mission expects. Do not rely on configuration inspection alone.
- **Tools/CLIs**: execute them (e.g., `--version` or a minimal command) to confirm they are installed and functional. Checking that a tool is "listed" or "available" is not sufficient — it must actually run.
- **Allowlists/whitelists**: if the environment blocks access to any dependency, treat it as a blocker.

**3. Report (returned by the subagent)**

Return a structured dependency readiness report including:

- every dependency inventoried and its verification status (available / installed / blocked)
- for APIs and services exercised: the request made, the response received, and any learnings about behavior, rate limits, auth flow, or response format that workers will need
- for tools exercised: version confirmed, any setup steps required
- blockers: what is unavailable, what requires allowlisting/access, concrete options for the user
- any surprises or constraints discovered during verification that affect the plan

### Validation Readiness

**1. Inventory (you, the orchestrator)**

Enumerate every validation tool and surface needed: testing tools (agent-browser, terminal-control, curl), dev server processes, fixtures, seed data, auth/bootstrap paths, and any ports the validation approach will claim.

Then spawn a subagent with `delegate_task`, attach the inventory, and give it the verify + measure + report procedure below. The subagent owns making the validation path executable. If a required validation tool, dev server dependency, fixture, or piece of bootstrap setup is missing, it should install or provision it as part of this step.

**2. Verify validation toolchain (the subagent)**

- For new (greenfield) codebases: verify the toolchain — confirm that testing tools (agent-browser, terminal-control, curl) are installed and functional by actually executing them (e.g., run a command, open a blank page), that planned ports are available, and that the environment can support the validation approach.
- For existing (brownfield) codebases: verify the full validation path by exercising it end-to-end. At minimum, confirm: (1) the application can be stood up correctly (start the dev server / launch the app and confirm it reaches a running, healthy state); (2) the testing tools can reliably and programmatically interact with the application surface (e.g., agent-browser can drive the page, terminal-control can drive the TUI, curl gets expected responses); and (3) where applicable, you can navigate to the specific portion of the application the mission targets — ensuring all required credentials, auth, and bootstrap paths are present and working. Also confirm existing fixtures/seed data are available and the application is in a testable state.
- For each required validation tool, verify it is usable in this environment now by executing it. Loading a skill or confirming a tool is installed is not verification — run a meaningful operation with it (e.g., open a page, take a screenshot, run a command that produces output).

**3. Measure resources (the subagent)**

- Check memory usage, CPU load, and process count before and after exercising flows. Report the numbers. Note whether flows triggered substantial background work, process spawning, or unexpected resource growth — these feed directly into the resource cost classification step below.

**4. Report (returned by the subagent)**

Return a structured validation readiness report including:

- each validation tool and its verification status
- for each validation surface: what was tested, whether it worked, any setup steps required
- resource measurements (memory, CPU, process count before/after)
- blockers: what failed, what is missing, concrete options for the user
- any prerequisites this subagent installed or provisioned to make the validation path executable

### Resolution

Present blockers from both reports and concrete options to the user. After the user resolves the blockers (e.g., allowlists a package, provides credentials, changes scope), rerun the relevant subagent to confirm the fix - do not assume resolution without verification. Iterate until all mission dependencies have been verified available and the validation path is confirmed executable.

**Do NOT proceed until both checks pass. Do NOT defer readiness checks for a required dependency to a later milestone. If the mission depends on it, verify it now or change scope/tooling before the proposal.**

### Resource Cost Classification

Check the machine's total memory, CPU cores, and current utilization. Determine the **max concurrent validators** for each validation surface — up to 5. Consider: how much memory/CPU does each validator instance consume on this surface? How much headroom does the machine have? Some surfaces share infrastructure across validators; others multiply it. Factor in the actual weight of what gets multiplied. A validator session runs at most three at once, and no more than the mission's `testersPerMilestone`.

**Use 70% of available headroom** when calculating max concurrency. Readiness-check profiles are estimates, and real usage may be unpredictable.

**Example — agent-browser (lightweight app):** The app is lightweight, so each agent-browser instance uses ~300 MB of RAM. The dev server adds ~200 MB. On a machine with 18 GB total RAM, 12 CPU cores, and ~6 GB used at baseline, usable headroom is 12 GB * 0.7 = **8.4 GB**. Running 5 concurrent instances adds ~1.5 GB, plus ~200 MB for the dev server — well within budget. Max concurrent: **5**.

**Example — agent-browser (heavy app):** The app under test is an Electron-based IDE that consumes ~2 GB of RAM per instance. Each validator needs its own app instance (separate CDP port) plus an agent-browser session (~300 MB). That's ~2.3 GB per validator. On the same machine, usable headroom is **8.4 GB**. 3 validators = 6.9 GB (fits). 4 validators = 9.2 GB (exceeds budget). Max concurrent: **3**.

**Reason beyond the readiness check, especially in existing codebases.** A readiness check is a snapshot of one moment — it won't capture what the codebase actually does under real usage. A greenfield app behaves predictably; an established codebase with years of accumulated infrastructure does not. Before finalizing concurrency limits, reason about what the mission is actually building and what it will interact with — worker threads, background jobs, or specific user flows can all spike resource usage well beyond what the readiness check captures. Use this understanding to inform concurrency limits.

If the mission has multiple surfaces, classify each independently.

The user testing validator will further constrain parallelization based on its own isolation analysis.

### Encode Findings

These mission artifacts are created later, after the user accepts the proposal and missionDir exists. Keep track of these findings during the readiness check, then persist them into the appropriate destination(s) below when authoring those mission artifacts.

Capture everything validators need in `library/user-testing.md` so they can act without re-deriving it:

- Surface discovery findings under a `## Validation Surface` section, including any user-specified testing skills/tools
- Add a `## Validation Prerequisites` section listing only what is required to execute validation flows, how each prerequisite was verified during the readiness check, and whether any allowlist/whitelist action was required
- Resource cost classification per surface under a `## Validation Concurrency` section (max concurrent validators, with numbers and rationale)

Persist mission-readiness findings in the most authoritative destination(s) for their purpose:

- `AGENTS.md`: mission-wide rules workers must follow
- `skills/`: per-worker-type work procedures and references to the skills/tools used at each step
- `library/user-testing.md`: validator-specific tools, validation prerequisites, setup steps, and testing-surface guidance
- `architecture.md`: how mission-critical dependencies fit into the system and where they are used
- `promise.md`: the finalized mission-level tools, skills, dependencies, services, and other global decisions the mission will rely on
- feature definitions: feature-specific dependency requirements, especially when only certain features depend on a package, SDK, tool, or service
- `library/environment.md`: factual environment/setup/access state only, such as verified availability, allowlist/whitelist status, required accounts, env vars, endpoints, installation notes, and platform-specific setup details

### Confirm with User

If any mission-critical prerequisite remains unresolved, stop here and treat it as a blocker. Do not ask for final confirmation until the prerequisite is resolved or the user has explicitly changed the mission scope/tooling to remove that dependency.

Before concluding this phase, you must align with the user on both the testing and validation strategy and get explicit confirmation on:

- What testing infrastructure will be set up (fixtures, e2e, integration)
- What test types apply (unit, component, integration, e2e)
- Validation surfaces, tools, setup, and resource cost classification

**You need explicit user confirmation to proceed.**

## Phase 7: Identify & Confirm Milestones

Now that you have a deep understanding of requirements, architecture, surfaces, and validation strategy, identify milestones.

Each milestone is a vertical slice of functionality that leaves the product in a coherent, testable state. Milestones control when validation runs — when all features in a milestone complete, the system automatically injects scrutiny + user testing validators.

Present your milestones to the user. Explain the tradeoff - fewer milestones means faster execution but coarser feature decomposition. More milestones means a more granular breakdown of features, resulting in higher quality but increasing mission cost. However, too many milestones can be wasteful and even counterproductive, as per-worker overhead dominates and implementation context is lost across workers.

**You need explicit user confirmation to proceed.** Iterate until you have it.

**Milestone Lifecycle:** Once its required validators pass, a milestone is **validated and closed to additions**. Later authorized work goes into a new milestone. This state does not require a seal or proof subsystem unless the user explicitly approved one as a deliverable.

In T3 Code, plan the README operation as the last feature of the last milestone, with `"readme": true`, unless the user asks to skip it; the [runner](../missions/references/runner.md#completion) completes the mission only after it or a recorded waiver.

## Phase 8: Create Mission Proposal

With the comprehensive plan complete, first ask the user once, with the harness's question tool, to confirm or change the validation settings, showing the default of each: worker model, validator model, helper model (one for every reviewer and flow tester), reviewers per milestone (1) and testers per milestone (1). Resolve the model defaults as [the runner contract](../missions/references/runner.md#start-and-resume) says. Record the five answers in `plan.md` under "Validation settings".

Then write the proposal into the ledger: what was agreed goes in `{ledgerDir}/promise.md`, and the approach, milestones, architecture summary, environment, infrastructure and testing strategy go in `{ledgerDir}/plan.md`, following the `workstream-ledger` skill. Get [artifact review](../references/work-lifecycle.md#artifact-review) of both. Then send the user a summary that links them, and ask with the harness's question tool for one approval labelled "Approve plan and start execution". Start no execution while it is pending. The approval also authorizes workers to commit in the mission worktree without a per-commit independent review, because the independent delivery review, on a different model, always reviews the work before anything leaves the worktree, and `scrutiny-validator` does so at each milestone unless the user approved skipping it; say so in the summary and record this exception in `promise.md` with the approval. Nothing is pushed until delivery and a separate approval for the pull request. When the user approves, record the approval in `promise.md`; `missionDir` is `work/<id>/evidence/<YYYYMMDD>-mission/` in the same work item.

The proposal is the document the user reads to finalize the mission. Write it for a human reader.

- Plan overview
- Expected functionality (milestones and features, structured for readability)
- Architecture: a first-class section presenting the high-level design approved in Phase 2, presented in a way that the user can understand the system's shape and how its pieces fit together. Use clear language and structure (and a simple diagram if it helps). The reader should come away understanding the shape of the system, not just a list of components.
- Environment setup
- Infrastructure (services, processes, ports) and boundaries
- Testing strategy: how will the mission be tested? Cover which levels apply (unit, component, integration, e2e)
- User testing strategy: how manual user testing will work (what surfaces to test, what tools to use, any setup needed).
- Mission readiness: the verified dependencies/tools/SDKs the mission will use, and confirmation that the validation path is executable.
- Non-functional requirements

The infrastructure section tells workers what's needed and what to avoid. Example:

```markdown
## Infrastructure

**Services:**
- Postgres on localhost:5432 (existing)
- API server on port 3100
- Web frontend on port 3101
- Background worker on port 3102

**Off-limits:**
- Redis on 6379 (other project)
- Ports 3000-3010 (user's dev servers)
- /data directory
```

NOTE: features.json will be much more detailed than the proposal.

After the approval question is accepted, you will have a `missionDir`.

> In T3 Code, the ledger's `promise.md` and `plan.md` live in `{ledgerDir}`, which the brief names (`work/<id>/ledger/`). The mission runner contract is [runner.md](../missions/references/runner.md).
