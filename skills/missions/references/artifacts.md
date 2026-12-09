# Mission artifacts

You work with two separate directories.

| Directory        | What it is                                                                                                                                                                                                                           | Files to create                                                                                                                                       |
| ---------------- | ------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------------ | ----------------------------------------------------------------------------------------------------------------------------------------------------- |
| **missionDir**   | `work/<id>/evidence/<YYYYMMDD>-mission/` in the owning work item. Stores mission-specific state and runtime artifacts. Writing mission files anywhere else breaks the mission, because the runner and workers read only this folder. | `architecture.md`, `validation-contract.md`, `validation-state.json`, `features.json`, `AGENTS.md`, `skills/`, `services.yaml`, `init.sh`, `library/` |
| **repo root(s)** | The git repositories where implementation work happens.                                                                                                                                                                              | implementation code / commits                                                                                                                         |

You must create ALL of these files before starting the mission run. Details for each file are below.

Create the following artifacts in this order:

1. `architecture.md` — the authoritative architecture design document that defines the system.
2. `validation-contract.md` — created next from the approved outcome and architecture, using bounded per-area/cross-area investigation where useful. Perform the scope, coverage, and testability review described below before writing features.json; artifact preparation is not a new scope-approval phase.
3. `validation-state.json` — a json file tracking the state of each assertion in the validation contract.
4. `features.json` — Decompose features using both the contract and the architecture document. Every `fulfills` ID must reference an assertion from the finalized contract.

If you discover knowledge gaps during decomposition, pause and spawn research subagents to fill those gaps before proceeding.

Note: the approved proposal is the ledger's `promise.md` and `plan.md` in `work/<id>/ledger/` (see the `workstream-ledger` skill). Factory calls this record `mission.md`; here `promise.md` holds what was agreed and `plan.md` holds the approach, milestones and infrastructure.

The mission folder and the ledger are committed records. In every file you or a session writes there,
use paths relative to the repository or the mission folder, and the placeholders `<mission worktree>`
and `<scratch>`. Write no absolute local path.

---

## missionDir Files

### architecture.md

The authoritative architectural design for the mission.

### validation-contract.md

The formal validation contract: a finite checklist of testable behavioral assertions that define "done" for the mission. This is the primary input for user testing validation.

**Core principle:** Validate approved behavior, not expectations reverse-engineered from the implementation. Exercise user-facing flows through real surfaces; direct integration/unit tests may verify internal invariants or deterministic fault paths when appropriate to the approved strategy. Do not add production-facing fault controls solely to expose an internal test case, or silently substitute these tests for explicitly required end-to-end evidence.

Each assertion has:

- **Stable ID** with area prefix (e.g., `VAL-AUTH-001`, `VAL-CATALOG-003`, `VAL-CROSS-002`)
- **Title**: short description of the behavior
- **Behavioral description**: semantic but unambiguous, with a clear pass/fail condition
- **Tool**: the specific tool or skill to use when testing this assertion (e.g., `agent-browser`, `terminal-control`, `curl`).
- **Evidence requirements**: what evidence must be collected (screenshots, console-errors, network calls, terminal output)

Organized by area + cross-area flows:

```markdown
## Area: Authentication

### VAL-AUTH-001: Successful login
A user with valid credentials submits the login form and is redirected to the dashboard.
Tool: agent-browser
Evidence: screenshot, console-errors, network(POST /api/auth/login -> 200)

### VAL-AUTH-002: Login form validation
Submitting the login form with empty fields shows per-field validation errors without making a network request.
Tool: agent-browser
Evidence: screenshot, console-errors

## Cross-Area Flows

### VAL-CROSS-001: Auth gates pricing
A guest user sees "Sign in for pricing" on the catalog. After logging in, real prices are shown.
Tool: agent-browser
Evidence: screenshot(guest-view), screenshot(authed-view)
```

**When to create:** After the user accepts the mission proposal (so `missionDir` exists) and BEFORE writing `features.json`. The contract informs feature decomposition — writing it first is mission-level TDD.

**How to create:** The validation contract should be organized by user-facing feature, with an additional section for cross-feature flows.

Subagents should write their output to `{missionDir}/contract-work/`.

Before writing the contract, identify all user-facing features (e.g., "login flow", "message composer", "checkout cart"). Spawn a subagent for each feature to investigate and enumerate all user interactions: What can a user DO with this feature? What do they see, click, type? What do they expect to happen? This user-centric framing surfaces both obvious functionality and subtle requirements that matter. Ensure no area is overlooked.

**Each subagent's output quality is bounded by the context you give it.** Consider passing along the mission proposal, anything the user provided, and relevant findings from your earlier investigation and planning — whatever helps the subagent produce thorough results.

**Per-feature assertions:** For each user-facing feature, enumerate assertions by walking through user flows with high fidelity — every interaction, state, and transition that makes up the feature's experience. The assertions should make the full shape of each flow clear. For example, if building a Slack clone, the message composer feature includes: typing a message, sending it, seeing it appear in the channel, editing it, deleting it, adding reactions, replying in a thread, mentioning users, etc. Beyond the primary interactions, watch for assumed behaviors — things users would take for granted because they follow naturally from the feature's design. For example: **consistency expectations** (the same entity in a different context should carry over all its behaviors — e.g., thread messages in a Slack clone must be interactable just like top-level messages) and **consequential behaviors** (one action has downstream effects users expect to just happen — e.g., changing a line item price in an invoicing app must recalculate the total AND update any percentage-based discounts). Enumerating these flows thoroughly is surprisingly hard, so please be diligent and take your time.

**Cross-feature assertions:** Flows spanning multiple features (e.g., user adds item to cart, logs out, logs back in, cart is preserved), entry points, & navigability. Include first-visit flow, reachability via actual navigation (not just direct URL), and any flows that span multiple features.

After drafting the contract, perform one comprehensive review for coverage of the approved behavior, contradictions, duplication, scope, and practical testability. Delegate coherent areas where useful; reviewers must check unsupported additions as well as omissions. Assertions using "all" or "every" must identify the relevant routes, artifacts, datasets, or other population. Do not silently narrow an explicitly approved exhaustive requirement.

Synthesize the findings before changing the contract. A reviewer label such as "P0" does not make a proposed acceptance criterion user-approved. Add assertions that clarify approved behavior or address concrete correctness/security risks; seek approval before materially expanding the deliverable or assurance level. Additional targeted review is for a named unresolved material gap or explicitly approved independent assurance, not an open-ended search for more work.

### validation-state.json

Centralized state for validation contract assertions. Initialize after the contract is finalized with all assertion IDs set to `"pending"`.

```json
{
  "assertions": {
    "VAL-AUTH-001": { "status": "pending" },
    "VAL-AUTH-002": { "status": "pending" },
    "VAL-CROSS-001": { "status": "pending" }
  }
}
```

Updated by user testing synthesis workers with pass/fail/blocked results and evidence pointers. Read by orchestrator for fix planning, progress tracking, and end-of-mission gate (all assertions must be `"passed"`).

### features.json

The feature list. Must be a JSON object with a `features` array (not a bare array). **Features are executed in array order** - the topmost pending feature runs next.

```json
{
  "features": [
    {
      "id": "checkout-reserve-inventory-endpoint",
      "description": "POST /api/checkout/reserve - Atomically reserve inventory for all items in user's cart. Returns reservation with 15-minute TTL. Handles concurrent requests for limited stock, partial availability, and reservation conflicts.",
      "skillName": "backend-worker",
      "milestone": "checkout",
      "preconditions": [
        "Cart service returns user's current cart items with quantities",
        "Inventory table has available_quantity and reserved_quantity columns",
        "Redis configured for distributed locking"
      ],
      "expectedBehavior": [
        "Returns 200 with { reservation_id, expires_at, items: [...] } when all items successfully reserved",
        "Returns 409 with { code: 'INSUFFICIENT_STOCK', unavailable: [{ sku, requested, available }] } if any item cannot be reserved",
        "Reservation is atomic - if any item fails, no items are reserved (all-or-nothing)",
        "Concurrent requests for last unit: exactly one succeeds, others receive 409 (no overselling)",
        "Returns 400 with { code: 'EMPTY_CART' } if user's cart is empty",
        "Returns 409 with { code: 'EXISTING_RESERVATION' } if user already has active reservation (must release first)",
        "Reserved quantities reflected immediately in available_quantity for other users",
        "Reservation auto-expires after 15 minutes (TTL), releasing reserved quantities back to available"
      ],
      "fulfills": ["VAL-CHECKOUT-001", "VAL-CHECKOUT-002", "VAL-CHECKOUT-003"],
      "status": "pending"
    }
  ]
}
```

Each feature needs:

Field | Description
--------------------+-----------------------------------------
`id` | Unique identifier
`description` | What to build (clear, specific)
`skillName` | Which worker skill handles this feature. Must be the name of an actual worker skill in `{missionDir}/skills`.
`milestone` | Milestone this feature belongs to (e.g., "checkout", "user-auth"). Milestone count is agreed upon with the user during planning.
`preconditions` | What must be true before starting (array of strings)
`expectedBehavior` | What success looks like (array of strings)
`fulfills` | Validation contract assertion IDs this feature COMPLETES (see below)
`status` | Start as "pending"
`readme` | Optional. `true` only on the feature that does the README operation; the runner completes the mission only after it (see [End-of-Mission Gate](execution.md#end-of-mission-gate))

**`fulfills` semantics ("completes", not "contributes to"):**

- Only the leaf feature that makes an assertion fully testable claims it. Some features (e.g. purely infrastructure/foundational) have empty or no `fulfills`.
- Each assertion ID should appear in exactly one feature's `fulfills` across the entire features.json.
- **Coverage check (REQUIRED before starting mission):** Every assertion ID in `validation-contract.md` must be claimed by exactly one feature. Fix before proceeding. For large contracts, **use a subagent** (subagent (`delegate_task`)) to systematically extract all assertion IDs from the contract, cross-reference against all `fulfills` arrays in features.json, and report any gaps.

**How to create:** Unlike the validation contract, you should author features.json directly. As the architect, YOU have the most complete understanding of the mission's requirements, and the approach that should be taken to fulfill those requirements. The process of translating contract assertions into features is critical for your understanding of the work and how it maps to the contract - and you are also best equipped with the architectural knowledge to do so. However, you can and should use subagents to review and audit the completed features.json for coverage and quality.

**NEVER create features with skillName `scrutiny-validator` or `user-testing-validator`.** These validation features are auto-injected by the system when a milestone completes. If you create them manually, you will cause duplicate validation runs and confuse the mission runner.

**Feature Order:** The system executes features in array order. When a feature completes, it moves to the bottom of the array.

**Milestones:** Logical units of work that leave the product in a testable, coherent state. Each milestone boundary triggers validation.

### AGENTS.md

Operational guidance for workers (constraints, conventions, boundaries). Must include:

• **Mission Boundaries** - port ranges, external services, off-limits resources. Workers must NEVER violate these.
• **Mission Directives** - everything the user or mission finalized as required for workers:

- **Tools** - CLIs/tools workers must use
- **Skills** - Skills workers must invoke and follow, and when to invoke them
- **Dependencies** - Packages/libraries/SDKs and external services/APIs workers must use
- **Other rules / requirements** - Any other constraints or preferences the user has set.
  • Important coding conventions and architectural patterns.
  • **Testing & Validation Guidance** (optional) - instructions for validators on how to test, what to skip, credentials, or special considerations. Validators treat this section as authoritative.

Example boundaries section:

```markdown
## Mission Boundaries (NEVER VIOLATE)

**Port Range:** 3100-3199. Never start services outside this range.

**External Services:**
- USE existing postgres on localhost:5432 (do not start a new database)
- DO NOT touch redis on 6379 (belongs to another project)

**Off-Limits:**
- /data directory - do not read or modify
- Port 3000 - user's main dev server

Workers: If you cannot complete your work within these boundaries, return to orchestrator. Never violate boundaries.
```

Example mission directives section:

```markdown
## Mission Directives

**Tools:** { CLIs/tools workers must use }
**Skills:** { Skills workers must invoke, and when }
**Dependencies:** { Packages/libraries/SDKs/external services workers must use }
**Other:** { Any other constraints or preferences }
```

Example testing guidance section:

```markdown
## Testing & Validation Guidance

Instructions for validators from the orchestrator/user. Validators must follow these.

... details ...
```

Note: Operational details (commands, services, ports) belong in `services.yaml`. Boundaries define what's allowed; the manifest defines how to do it.

IMPORTANT: Mission objectives belong in `promise.md` (the mission proposal) and `validation-contract.md`, NOT AGENTS.md.

---

## Mission Runtime Files

### services.yaml (CRITICAL)

The **single source of truth** for all commands and services. Workers reference this for how to run things. It must be accurate and complete.

```yaml
commands:
  install: pnpm install
  typecheck: npm run typecheck
  build: turbo build
  test: npm run test
  lint: npm run lint
  start: ./scripts/start-app

services:
  postgres:
    start: docker compose up -d postgres
    stop: docker compose stop postgres
    healthcheck: pg_isready -h localhost -p 5432
    port: 5432
    depends_on: []

  redis:
    start: docker compose up -d redis
    stop: docker compose stop redis
    healthcheck: redis-cli ping
    port: 6379
    depends_on: []

  api:
    start: sh -c 'PORT=3100 nohup npm run dev:api > "${TMPDIR:-/tmp}/mission-api-3100.log" 2>&1 < /dev/null &'
    stop: lsof -ti :3100 | xargs kill
    healthcheck: curl -sf http://localhost:3100/health
    port: 3100
    depends_on: [postgres, redis]

  web:
    start: sh -c 'PORT=3101 nohup npm run dev:web > "${TMPDIR:-/tmp}/mission-web-3101.log" 2>&1 < /dev/null &'
    stop: lsof -ti :3101 | xargs kill
    healthcheck: curl -sf http://localhost:3101
    port: 3101
    depends_on: [api]

```

**CRITICAL: If the service runs on a port, the port must be hardcoded in ALL commands** (`start`, `stop`, `healthcheck`) AND in the `port` field. Workers use this to avoid port conflicts and to know which port to kill when stopping services.

**Fields:**

- `commands` - Named shortcuts (`install`, `build`, `test`, `lint`, etc.)
- `services` - Long-running processes with:
  - `start`, `stop`, `healthcheck` - Commands with port hardcoded in the string
  - `port` - Declares which port this service uses (for conflict detection - does NOT auto-inject into commands)
  - `depends_on` - Services that must be running first
- Each `start` returns after launching its service. Use the service manager's detached mode or
  background the process and redirect its output to a log named in the manifest.
- Give `commands` a `start` entry that starts the whole application in dependency order. The
  example assumes the mission supplies `scripts/start-app`. Check readiness with the healthchecks.

**Resource-aware test commands:** Users may be on resource-constrained machines. Before finalizing the manifest, check machine resources. Then configure test parallelism appropriately (e.g., `max(1, floor(cpus / 2))` for conservative, or `cpus - 1` for capable machines). Most test runners support a max workers/threads flag.

**Worker behavior:** If a worker finds that a command or service in the manifest is broken, or a dependency/service that should exist is no longer accessible, they will return control to you. You must then either fix the broken entry (if it is straightforward), create a feature to fix it (if more involved), or **return control to the user** if the issue is an external dependency you cannot restore (e.g., external service down, credentials expired, database unavailable, missing environment setup). If blocked by infrastructure issues you cannot resolve - escalate to the user.

### init.sh

Environment setup script. Must be idempotent. Runs at the start of each worker session.

Typical contents:

- Install dependencies (if not using `commands.install`)
- Set up environment files
- Any one-time setup that isn't a running service

Do NOT put service start commands here - those belong in `services.yaml`.

### library/

Initialize the library with topic files. Workers will add knowledge during execution.

Create files based on what separation will be useful for this mission. Each file should have a brief header explaining what belongs there:

```
library/
├── environment.md     # Env vars, external dependencies, setup notes (NOT service ports - those are in manifest)
├── user-testing.md    # Testing surface, required testing skills/tools, resource cost classification per surface
└── [topic].md         # Add others as relevant
```

Example `environment.md`:

```markdown
# Environment

Environment variables, external dependencies, and setup notes.

**What belongs here:** Required env vars, external API keys/services, dependency quirks, platform-specific notes.
**What does NOT belong here:** Service ports/commands (use `services.yaml`).

---
```

Note: The library has a **flat structure** (no nested folders). Organize by topic, not by milestone.

### skills/{worker-type}/SKILL.md

Worker skills are created in missionDir. See the `define-mission-skills` skill for details on creating these.

---

## Artifact Checklist

**In missionDir:**

- [ ] `architecture.md` exists with clear architectural boundaries, components, responsibilities, and interactions
- [ ] `validation-contract.md` exists with exhaustive behavioral assertions organized by surface, then area, plus cross-area flows
- [ ] `validation-state.json` initialized with all assertion IDs as "pending"
- [ ] `features.json` has all features with correct schema (id, description, skillName, milestone, preconditions, expectedBehavior, fulfills, status)
- [ ] Every assertion ID in `validation-contract.md` is claimed by exactly one feature's `fulfills`
- [ ] `features.json` is ordered correctly (foundational first, urgent at top)
- [ ] `AGENTS.md` exists with mission boundaries and guidance

- [ ] `skills/{worker-type}/SKILL.md` exists for each skillName used in features.json
- [ ] `services.yaml` defines all commands (including `test`) and services (ports within agreed range)
- [ ] `init.sh` sets up the environment (idempotent)
- [ ] `library/` initialized with appropriate topic files
- [ ] `library/user-testing.md` initialized with testing surface findings, required testing skills/tools, and resource cost classification per surface

Once all artifacts are ready, proceed to mission execution.
