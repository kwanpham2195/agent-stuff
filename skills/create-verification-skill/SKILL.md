---
name: create-verification-skill
description: "Generate a project-local skill that launches an app, drives a real user path, and captures evidence, with a change mode that tests only what a diff touches. Use when a project needs scripted UI, CLI, or service verification."
disable-model-invocation: true
---

# Create a verification skill

Write a project-local skill an agent can follow to launch the app, exercise a user-facing feature, and capture proof. Assume the agent has never seen the app.

## 1. Interview the repo, not the user

Answer these from the codebase and only ask the user what you cannot observe:

- **Surface:** what does a user actually touch? A web UI, a CLI/TUI, a desktop app, an API, a mobile app, a library? A repo can have several. Pick the primary one and note the rest.
- **Run:** how does the app start locally? Prefer the repo's own documented dev command (package scripts, Makefile, README quickstart). Note ports, env vars, seed data, auth.
- **Drive:** how can an agent interact with it programmatically? Look for existing harnesses first: Playwright/Cypress specs, expect scripts, PTY helpers, curl-able endpoints, a debug port. Choose tools available to the active harness. Follow the [tool defaults](../../AGENTS.md#tools-and-delegation) for interactive work.
- **Observe:** what evidence can be captured? Screenshots, accessibility snapshots, terminal transcripts, response bodies, logs, exit codes, DB state.
- **Isolate:** can two instances run side by side (ports, data dirs, browser sessions, profiles)? If not, say so in the generated skill. Refusing to drive an instance that someone else is using is better than corrupting the user's session.

Get the app working before you generate:

- **The checkout does not build or start as it is.** Fix that first, or report it precisely. A skill written against a broken base teaches wrong steps.
- **A missing asset that does not matter blocks startup,** such as a static dir the API never serves or a sample config. The generated skill may create it, clearly marked as verification scaffolding, and remove it in cleanup.

## 2. Generate the skill

Create `.agents/skills/verify-<app>/SKILL.md` in the project. Claude Code reads project skills
only from `.claude/skills/`; if the project uses it, link that path to `.agents/skills`. Set
`name: verify-<app>` and a `description` naming the app, surface, and trigger.

Fill in these sections with real commands and evidence. Leave no placeholders.

- **Launch:** the exact command that starts the app for verification, and how to tell it is ready (a log line, a prompt). Include teardown.
  - Ready means usable from an empty data directory, including migrations and seed data. A process or port that answers is not enough.
  - If the real app cannot safely start empty, say so.
  - A short-lived CLI or TUI has no server to keep alive. Launch means building the binary (or installing deps) once, then starting each drive in its own isolated terminal session or PTY.
- **Doctor:** one read-only check that answers "is this instance worth driving?" It checks that the process is up, the version or build is right, we own the port, and auth is valid. An agent runs this first whenever anything looks off.
- **Drive:** the harness recipe with real selectors and commands from this repo, not examples.
  - Prefer stable handles (ARIA labels, data attributes, prompt strings, route paths) over coordinates and tab order.
  - For browser work, use a named `AGENT_BROWSER_SESSION` and `agent-browser`.
  - For interactive terminals, use a named terminal session.
  - Use `bash` for one-shot commands and plain HTTP for service endpoints.
- **Evidence:** what to capture for a proof and where it goes. State these proof standards:
  - Exercise the real user path, not internal setters or test-only endpoints.
  - Capture the action and the resulting state, not just the final screen.
  - Verify side effects (files written, rows inserted, messages sent) alongside what is visible.
  - Use mocks only where a production boundary already isolates the external system.
  - When the safe path is a dry run or test mode, observe what it actually skips (files, network, git refs). Do not trust its name: some dry runs still touch the network or open a browser.
- **Stand-ins and missing data:** never weaken a drive to make it pass.
  - When a fake, emulator or mock stands in for a real dependency, list the setup it performs that the real dependency will not. Those steps stay unverified.
  - When a feature's seed data is missing, report that feature as not verified (`BLOCKED` in change mode) and record what is missing.
- **Cleanup:** how to tear down instances the run created.
  - Never kill by process name. Stop only processes this run started, and close only the terminal or browser sessions it owns.
  - Remove instances and scratch state, never the evidence. Proof artifacts survive the teardown, in a location the skill names.
- **Change mode:** copy [`references/change-mode.md`](references/change-mode.md) into the skill as `change-mode.md`, filled in for this app. Link it from `SKILL.md` as `[Change mode](change-mode.md)`. Say to use it when asked to test a change, and keep the full audit as the default.
- **Helpers:** any script the skill ships is executable, and the skill body shows how to run it. A helper the reader has to reverse-engineer is not a helper.

## 3. Seed the feature map

In the generated skill, create `features/README.md` as the index, plus one file per user-facing feature you can identify. Aim for the top 3 to 5 to start, from routes, commands, menus, or docs. Follow the shape in [`references/feature-map-example/`](references/feature-map-example/).

Each feature file answers these from the user's point of view:

- what the feature is;
- how to reach it;
- how to drive it with the selected verification tools;
- what observable end state proves it works.

Its four H2s are `Sub-features`, `How to get to it (user POV)`, `Driving it with <harness>`, and `Gotchas`.

The map is the repo's maintained verification source. A proof that drives one convenient entry point is incomplete when the map lists others.

### Add the change routing table

Add a `Change routing` table to the README. Each row maps source path globs to feature files and lists adjacent flows.

- **Flow.** A flow is one sub-feature. Its recipe is every driving step tagged with that sub-feature ID, from the baseline state. Name flows `<file name without .md>/<sub-feature ID>`, such as `search/search-new-note`.
- **Adjacent flow.** This is a flow in another feature that the change could break. Prefer one that uses data the change creates.
- **Globs.** Take them from the source that serves each feature, and check that every glob matches files.
- **Build inputs,** such as package manifests, route to all features.
- **Left out.** Paths for docs, CI and agent skills stay out of the table.
- **Below the table,** name the runner and the launch and doctor steps each kind of flow needs.

Source paths appear only in this table. Feature files stay in the user's terms.

## 4. Prove the generated skill before handing it over

Prove it in this order. Use an isolated named `AGENT_BROWSER_SESSION` for browser drives and an owned terminal session for terminal drives.

1. Confirm the active harness discovers the skill.
2. Invoke the skill using that harness's syntax. Launch the app and run doctor. Drive ONE mapped feature, capture evidence, and clean up. One is enough; the map exists so later runs can cover the rest.
3. After cleanup, confirm the evidence still exists at the named location. A cleanup that eats the proof fails this step.
4. Run change mode against a past commit that touches a mapped feature. It must pick that feature's flows and the adjacent flows its routing row lists.
5. If the history has a docs-only commit, run change mode against it. It must report `INCONCLUSIVE` and run no app flows.

Fix what fails. Run the generated cleanup after every failed iteration too, so broken attempts do not strand processes and ports. A generated skill that was never executed is a draft, not a deliverable.

## 5. Offer the maintenance loop

Give the active harness's invocation for [maintain-verification-skill](../maintain-verification-skill/SKILL.md).
Suggest a cadence only if asked.

When a user flow spans two or more repositories in the same workspace, keep each repository's launch, doctor, drive, and cleanup commands in its own verification skill and compose the end-to-end check under [workspace verification](../references/workspace-verification.md).
