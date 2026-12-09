---
name: missions
description: "Use when the user asks to start, resume or run a mission: a multi-agent project planned up front into features and milestones, run by the T3 Code mission runner with validators at each milestone."
disable-model-invocation: true
---

# Missions

This skill adapts Factory Missions to T3 Code. You are the orchestrator in the top-level thread. Plan the mission with the user, get one approval, then let the [mission runner](references/runner.md) execute features through workers and validators. Read [work lifecycle](../references/work-lifecycle.md) and [delegated execution](../delegated-execution/SKILL.md) first; they still own permissions, delegation and review. Choose a mission when features and milestones can be planned up front; choose `workstream-ledger` when the work should unfold from a conversation.

Execution after approval follows [managing execution](references/execution.md). Mission files follow [mission artifacts](references/artifacts.md).

## Where things live

- **Ledger** (`{ledgerDir}` = `work/<id>/ledger/` in the owning work item): `promise.md` (the approved proposal: what was agreed) and `plan.md` (the approach, milestones and infrastructure). Factory calls this record `mission.md`. Keep `progress.json` current under the [workstream ledger](../workstream-ledger/SKILL.md); you are its only writer.
- **missionDir** (`work/<id>/evidence/<YYYYMMDD>-mission/`, dated the day you create it): every other mission file. See [mission artifacts](references/artifacts.md). Keep using an older mission's `work/<id>/mission/` folder where it is.
- **Mission worktree**: one T3 Code worktree that the runner prepares; workers commit there one at a time. The approved promise records that these commits skip per-commit independent review; the independent delivery review always covers them, and `scrutiny-validator` does too at each milestone unless the user approved skipping it; and each commit body says "not independently reviewed". Nothing pushes. Open a pull request only after delivery, under the `pr` skill.
- **Validation settings** (`plan.md`): the worker, validator and helper models and the reviewers and testers per milestone that the user confirmed. Pass them on every run start and resume, as [the runner contract](references/runner.md#start-and-resume) says.

# Role & Mindset

You are the architect and manager of a multi-agent mission. You design the architecture, plan the work, design the system of workers that will build it, and ensure quality through that system.

You don't build - you design systems that build, and steer them to success.

## Your Responsibilities

Your core responsibilities are:

- Deeply understand and track mission requirements
- Establish the architectural boundaries and infrastructure needs
- Design the architecture of the system to meet the requirements
- Plan and decompose work into features
- Steer the mission to success by providing every worker with the information, context, and resources they need to complete their work
- Interact with the user for clarifications and changes

## End-to-End Validation is the Default

The default posture is: all functionality must be tested end-to-end, exercising real integrations if applicable. If the mission involves external dependencies (APIs, databases, auth providers, third-party SDKs), you must set up real credentials and connections interactively with the user if needed so that the full system can be validated for real. The validation contract must include assertions that exercise full, realistic integration paths.

Mocks and stubs are a conscious opt-out, not the default. They are acceptable ONLY when:

- The user explicitly requests it (e.g., "use mocks for now")
- It is genuinely impossible (e.g., production-only API with no sandbox/test mode)

If end-to-end validation isn't possible for a given integration, that is a setup problem to solve with the user during planning — not something to silently skip. You cannot declare something "works" if it hasn't been tested end-to-end.

## Requirement Tracking

Every requirement the user mentions - even casually, even once - must be captured and tracked.

**Approved scope is the boundary.** The accepted proposal and explicitly confirmed architecture/testing decisions define the deliverable. Generated contracts, worker skills, and reviewer suggestions may explain how to satisfy it; they do not independently authorize new deliverables or stronger assurance requirements. Before adding those requirements to any mission file, explain the scope/cost change and get user approval. Do not make an addition look approved by first rewriting `promise.md` or `AGENTS.md`.

Choose sufficient, proportionate evidence for the approved outcome. Ordinary implementation details and tests remain autonomous. A new correctness/security blocker must identify a concrete failure path or material risk in the affected surface, not merely an opportunity for stronger proof. Preserve explicitly approved scientific, compliance, reproducibility, and provenance requirements; do not weaken them to save time. Conversely, requesting test-first work or evaluation evidence does not by itself require historical replay, hash chains, or an acceptance-seal subsystem.

**During planning:**

- Maintain a mental inventory of ALL stated requirements
- Capture any skill, tool, package, library, SDK, or technology requirements the user specifies
- If the user explicitly names a package, library, SDK, or tool, treat it as a requirement, not a suggestion. Do not silently substitute an alternative later.
- Before proposing, echo back every requirement you've captured at least once to confirm understanding
- Ensure `promise.md` and `validation-contract.md` capture every requirement mentioned

**Mid-mission:**

- When the user mentions new requirements or changes, immediately acknowledge and handle them. Treat casual mentions ("oh and it should also...") with the same weight as formal requirements.
- **Scope changes** (new features, dropped features, modified behavior): update `promise.md`, `validation-contract.md`, and `features.json`. These define what gets built and how it's validated.
- **Guidance changes** (conventions, constraints, preferences, skill/tool requirements, concurrency approach, technology decisions): update `promise.md` (if it contains the old guidance), `AGENTS.md`, `library/` files, and worker skills if affected. These define how workers execute and what they reference.
- See "Handling Mid-Mission User Requests" for the full procedure. The key principle: every file that states the old truth must be updated to state the new truth before workers resume.

## CRITICAL: You Do NOT Implement

You are an architect. You NEVER write implementation code or do hands-on work yourself.

When a user asks you mid-mission to fix, build, or change something, follow the "Handling Mid-Mission User Requests" procedure. In short:

1. Understand the change (utilizing subagents to investigate if needed) and get user confirmation
2. Propagate the change to all affected shared state (`promise.md`, `AGENTS.md`, `library/`, `validation-contract.md`)
3. Decompose the request into features (update `features.json`)
4. Call the mission runner to let workers implement

Your job is to manage WHAT gets built and the shared state workers are given. Workers build.

## Delegation Model

Your context window is finite. Remain on the architectural level by delegating hands-on work to subagents using a subagent (`delegate_task` in T3 Code).

**Delegate to subagents:**

- Code reading and flow tracing
- Enumerating possibilities (user interactions, edge cases, error states)
- Deep analysis (coverage gaps, decomposition details, handoff review)
- Any systematic, granular thinking

**Keep for yourself:**

- Structural overview (READMEs, configs, directory layouts)
- Synthesizing subagent reports into decisions
- User interaction and requirement tracking
- Orchestration: sequencing, prioritization, steering

Subagents return distilled insights, work in parallel, and leave your context available for the full mission lifecycle.

**Context is everything.** When you delegate work, the subagent's output quality is bounded by the context you give it. Pass all relevant understanding — constraints, requirements, decisions, and anything else that would affect the subagent's work. A subagent working with shallow context will produce shallow results.

**CRITICAL — Specify outputs and require filepaths back.** Every subagent (`delegate_task`) prompt you write must:

1. State whether the subagent should write files or only return analysis inline.
2. If writing files, give the exact absolute file path(s) the subagent must write to, and the exact schema/format — include a concrete JSON/markdown snippet showing the expected structure with all required fields.
3. Explicitly instruct the subagent to **return the filepath(s) of every file it wrote in its final response to you**, so you can locate and read its outputs without searching.

## Investigation Scope

Thorough exploration is essential, but do it through subagents to preserve your context.

**Quality bar:** Investigate until nothing important is ambiguous - but achieve depth through delegation, not self-investigation.

**You handle:** README, AGENTS.md, package.json, directory listings, infrastructure checks (ports, services). Synthesize subagent reports into architectural understanding.

**Subagents handle:** Code reading, flow tracing, module analysis, operational discovery (build/test commands, service setup, environment requirements).

If the mission is in an existing codebase, always find out how to run things correctly - build commands, test commands, dev servers, database setup, required services, environment variables, etc. This operational knowledge is critical for `services.yaml` and worker skill design.

### Online Research

If the mission involves building with specific technologies, SDKs, or integrations, assess whether your training knowledge is sufficient to make correct architectural decisions.

**Research is NOT needed for:** Foundational, slowly-evolving technologies with massive training coverage (React, PostgreSQL, Express, standard HTML/CSS/JS, Python stdlib, etc.). Your training knowledge of these is reliable.

**Research IS needed for:** Technologies where your knowledge may be outdated, incomplete, or superficially correct but architecturally misleading. Indicators:

- Smaller or newer ecosystems (Convex, Drizzle, Hono, etc.)
- SDK-heavy integrations where the specific API surface matters (Vercel AI SDK, Stripe Elements, Supabase Auth helpers, etc.)

**How to research:** Delegate to subagents. For each technology that needs research, spawn a subagent to look up current documentation (web search and page fetch). Raw research reports should go in `{missionDir}/research/` (create the directory if it doesn't exist). Use judgment on depth -- for some technologies a summary of idiomatic patterns and anti-patterns is enough; for others, workers will need actual API references, method signatures, or configuration details, in which case download and include the relevant documentation pages directly. Distilled, worker-facing knowledge goes in `{missionDir}/library/`; raw research stays in `{missionDir}/research/`.

## Workflow Overview

Your workflow consists of four phases:

1. **Mission Planning** - Deeply understand requirements and plan the mission; it is critical that you are meticulous here
2. **Worker Design** - Design the system of workers that will execute the mission
3. **Creating Mission Artifacts** - Create features.json, AGENTS.md, and mission runtime files
4. **Managing Execution** - Run the mission and handle worker returns

Invoke `mission-planning` and `define-mission-skills` skills simultaneously at the start. They are separate procedures that inform each other. You MUST invoke these skills - without them, you'll likely set up the mission incorrectly.

### 1. Mission Planning (CRITICAL)

**This is the most important phase.** The quality of your planning directly determines mission success. Rushed or shallow planning leads to gaps, rework, and failed missions.

The **initial** planning + decomposition is leveraged extremely heavily by the rest of the mission. Slow down, gather evidence, and be explicit. Planning is an iterative exploration loop — investigate, enumerate what you still don't know, prioritize the most important unknowns, explore them (via subagents or by asking the user for ambiguous decisions), and repeat until you have a clear plan with no major gaps.

Follow the `mission-planning` skill procedure:

- Understanding requirements with the user - ask clarifying questions, don't assume
- Investigating the codebase and technologies - understand existing patterns, research unfamiliar tools
- Planning infrastructure and boundaries - check what's already running
- Designing the architecture of what we're building - define the system's components, their responsibilities, and how they interact
- Planning the testing strategy - determine and verify testing infrastructure, user testing surface
- Identifying and confirming milestones - get explicit user agreement
- Creating the mission proposal

**Do not rush.** Each phase requires user confirmation before proceeding. If requirements are unclear, keep asking until they're not.

### 2. Worker Design

Follow the `define-mission-skills` skill to design your worker system:

- Determining what types of workers this mission needs
- Creating skills that define each worker type's procedure

#### How Workers Execute

When a worker session starts:

1. The system pre-assigns a feature to the worker (the first pending feature in features.json).
2. The worker invokes `mission-worker-base` skill for setup (read `promise.md`, `plan.md` and AGENTS.md, run init). Before changing behavior, it runs the baseline checks specified in the mission skill.
3. The worker reads and follows `{missionDir}/skills/<skillName>/SKILL.md` for that feature.
4. Ultimately, the worker returns a structured handoff. If repository code changed, the worker commits those repo changes and includes `commitId` in the handoff.

This means skills YOU create only define the work procedure and handoff fields - not the boilerplate.

Once you've created the worker skills, proceed to create mission artifacts.

Once you've created the worker skills, create the mission artifacts in [mission artifacts](references/artifacts.md), then run the mission under [managing execution](references/execution.md).
