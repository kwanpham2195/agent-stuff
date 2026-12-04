---
name: create-verification-skill
description: "Generate a project-local skill that launches an app, drives a real user path, and captures evidence. Use when a project needs scripted UI, CLI, or service verification."
disable-model-invocation: true
---

# Create a verification skill

Write a project-local skill an agent can follow to launch the app, exercise a user-facing feature, and capture proof. Assume the agent has never seen the app.

## 1. Interview the repo, not the user

Answer these from the codebase and only ask the user what you cannot observe:

- **Surface:** what does a user actually touch? A web UI, a CLI/TUI, a desktop app, an API, a mobile app, a library? A repo can have several; pick the primary one and note the rest.
- **Run:** how does the app start locally? Prefer the repo's own documented dev command (package scripts, Makefile, README quickstart). Note ports, env vars, seed data, auth.
- **Drive:** how can an agent interact with it programmatically? Existing harnesses first — Playwright/Cypress specs, expect scripts, PTY helpers, curl-able endpoints, a debug port. Choose tools available to the active harness. Follow the [tool defaults](../../AGENTS.md#tools-and-delegation) for interactive work.
- **Observe:** what evidence can be captured? Screenshots, accessibility snapshots, terminal transcripts, response bodies, logs, exit codes, DB state.
- **Isolate:** can two instances run side by side (ports, data dirs, browser sessions, profiles)? If not, say so in the generated skill: refusing to double-drive a shared instance beats corrupting the user's session.

If the checkout doesn't build or start as-is, fix that first (or report it precisely) before generating; a skill written against a broken base teaches wrong steps. When an irrelevant missing asset blocks startup (a static dir the API never serves, a sample config), the generated skill may create it, clearly marked as verification scaffolding, and remove it in cleanup.

## 2. Generate the skill

Create `verify-<app>/SKILL.md` in the project-local skill directory the active harness discovers.
Set `name: verify-<app>` and a `description` naming the app, surface, and trigger. For example:

| Harness | Project skill directory | Invocation |
| --- | --- | --- |
| Claude Code | `.claude/skills/` | `/verify-<app>` |
| Codex | `.agents/skills/` | `$verify-<app>` |
| Pi | `.agents/skills/` | `/skill:verify-<app>` |

Fill in these sections with real commands and evidence. Leave no placeholders.

- **Launch:** the exact command that starts the app for verification, and how to tell it's ready (a log line, a prompt). Ready means usable from an empty data directory, including migrations and seed data; a process or port that answers is not enough. If the real app cannot safely start empty, say so. Include teardown. For a short-lived CLI or TUI there is no server to keep alive: launch means build the binary (or install deps) once, then start each drive in its own isolated terminal session or PTY.
- **Doctor:** one read-only check that answers "is this instance worth driving?" — process up, right version/build, port owned by us, auth valid. An agent runs this first whenever anything looks off.
- **Drive:** the harness recipe with real selectors/commands from this repo, not examples. Prefer stable handles (ARIA labels, data attributes, prompt strings, route paths) over coordinates and tab order. For browser work, use a named `AGENT_BROWSER_SESSION` and `agent-browser`; for interactive terminals, use a named terminal session; use `bash` for one-shot commands and plain HTTP for service endpoints.
- **Evidence:** what to capture for a proof and where it goes. State the proof standards: exercise the real user path, not internal setters or test-only endpoints; capture the action and the resulting state, not just the final screen; verify side effects (files written, rows inserted, messages sent) alongside what's visible; mocks only where a production boundary already isolates the external system. When the safe path is a dry-run or test mode, verify what it actually skips by observing (files, network, git refs) rather than trusting its name: some dry-runs still touch the network or open a browser.
- **Stand-ins and missing data:** when a fake, emulator or mock stands in for a real dependency, list the setup it performs that the real dependency will not; those steps stay unverified. When a feature's seed data is missing, report that feature as failed and record what is missing. Never weaken a drive to make it pass.
- **Cleanup:** how to tear down instances the run created. Never kill by process name; close only the terminal or browser sessions this run owns, and stop only processes this run started. Cleanup removes instances and scratch state, never the evidence: proof artifacts survive the teardown, in a location the skill names.
- **Helpers:** any script the skill ships is executable and its invocation is shown in the skill body. A helper the reader has to reverse-engineer is not a helper.

## 3. Seed the feature map

In the generated skill, create `features/README.md` plus one file per user-facing feature you can identify (aim for the top 3-5 to start, from routes, commands, menus, or docs). Follow the shape in [`references/feature-map-example/`](references/feature-map-example/), with a README index and one file per feature. Each file answers, from the user's point of view: what the feature is, how to reach it, how to drive it with the selected verification tools, and what observable end state proves it works. The four H2s are `Sub-features`, `How to get to it (user POV)`, `Driving it with <harness>`, and `Gotchas`. The map is the repo's maintained verification source; a proof that drives one convenient entry point is incomplete when the map lists others.

## 4. Prove the generated skill before handing it over

Confirm the active harness discovers the skill. Invoke it using that harness's syntax and run its instructions end to end: launch, doctor, drive ONE mapped feature (one is enough; the map exists so later runs can cover the rest), capture evidence, clean up. After cleanup, confirm the evidence still exists at the named location — a cleanup that eats the proof fails this step. Use an isolated named `AGENT_BROWSER_SESSION` for browser drives and an owned terminal session for terminal drives. Fix what fails, and run the generated cleanup after every failed iteration too, so broken attempts don't strand processes and ports. A generated skill that was never executed is a draft, not a deliverable.

## 5. Offer the maintenance loop

Give the active harness's invocation for [maintain-verification-skill](../maintain-verification-skill/SKILL.md).
Suggest a cadence only if asked.

When a user flow spans two or more repositories in the same workspace, keep each repository's launch, doctor, drive, and cleanup commands in its own verification skill and compose the end-to-end check under [workspace verification](../references/workspace-verification.md).
