---
name: install-triage
description: "Scaffold a scheduled Slack triage automation: a Python tool layer (run_triage.py) plus a HEARTBEAT.md agent loop that scans configured Slack channels for actionable messages, dedupes against Linear or Jira, files tickets, and posts a run summary. Use when the user wants to stand up an automated triage bot."
---

# Install Triage

Adapted from Factory's `install-triage` skill. Factory resolves channels through its Slack and ticketing connectors and runs the automation from its own scheduler. Here the tool layer resolves them with the runtime credentials, and the host's scheduler runs it: in T3 Code, `schedule_task`.

Your task is to scaffold a scheduled **triage automation** for this user.

A triage automation runs on a schedule, scans a set of Slack channels for messages that represent distinct, actionable work, dedupes them against an existing ticketing backlog (Linear or Jira), files tickets for the genuinely new/actionable ones, and posts a run summary to a Slack channel. The Python tool layer below does only mechanical I/O; the deployed automation's agent makes every judgement call (actionability, routing, dedupe).

**Before starting, create a todo list from the phases below.**

## Where to scaffold

Ask the user for an automation name and derive a kebab-case slug. The automation lives at `automations/<slug>/` in the owning workspace's private context folder (see [artifact placement](../references/context-routing.md#place-context-and-artifacts)), never inside a project repository: its database and reports hold Slack messages and ticket data.

All paths below are **relative to the automation root**.

## Phase 1 — Gather configuration

The automation is configured entirely by `memory/config.json`:

```json
{
  "name": "Triage",
  "scan_channels_description": "the eng on-call and support channels",
  "scan_channels": [{ "id": "C0123", "name": "engineering" }],
  "summary_channel_description": "#automation-triage",
  "summary_channel": { "id": "C0999", "name": "automation-triage" },
  "ticket_system": "jira",
  "approved_destinations": ["ENG"],
  "default_destination_description": "Engineering",
  "default_destination": {
    "key": "ENG",
    "id": "<project id>",
    "name": "Engineering"
  },
  "ticket_guidance": "Routing rules, labels, default team/project...",
  "window_secs": 3900
}
```

`scan_channels` (an array of `{ "id": "C…", "name": "…" }`), `summary_channel` (a single `{ "id": "C…", "name": "…" }`), and `default_destination` are **required at runtime** — `run_triage.py discover` reads `scan_channels`, posting the summary reads `summary_channel`, and `ticket-context` uses `default_destination` as the low-confidence fallback (the team for Linear, the project for Jira; Jira needs a project to file at all). The `*_description` fields are the user's plain-language descriptions; they are hints for resolving the real values, not substitutes for them. `approved_destinations` lists the team or project keys the user approved in Phase 7; until it is set, the tool layer refuses every ticket write.

If `memory/config.json` already exists, read it and use it as the source of truth for the ticket system and guidance — do NOT re-ask for those. Otherwise use the harness's question tool to collect:

1. Which Slack channels to scan, in the user's words.
2. Which Slack channel to post the run summary to.
3. Which ticketing system (`linear` or `jira`).
4. The default destination — the Linear team / Jira project tickets route to when there's no clear owner.
5. Ticket-filing guidance: routing rules, which labels/issue types to apply, and the default team (Linear) or project (Jira).
6. The schedule: an interval (default hourly) or a time of day with optional weekdays. Turn it into the host scheduler's trigger; in T3 Code, `{"type": "interval", "everyMs": 3600000}` for hourly, or `{"type": "fixed_time", "timeOfDay": "09:00", "weekdays": [1, 2, 3, 4, 5]}`.

Write these into `memory/config.json` as the `*_description` fields, `ticket_system` and `ticket_guidance`. `window_secs` should be the longest gap between runs plus a small overlap: `3900` for an hourly schedule, `90000` for a daily one, and `262800` for weekdays only, which covers the weekend. Phase 3 resolves the real channels and destination once the credentials exist.

## Phase 2 — Secrets (NEVER COMMIT)

The scheduled Python tool layer calls Slack and the ticketing system directly, so `memory/secrets.json` holds its credentials. Setup uses the same credentials to resolve channels and destinations.

Before writing any runtime secret:

1. Create `.gitignore` at the automation root containing:

   ```text
   memory/secrets.json
   data/*.db*
   ```

   `data/*.db*` also covers the `-journal`, `-wal`, and `-shm` sidecars SQLite writes beside `data/triage.db`; they hold ticket and Slack data too. The tool layer also writes `data/.gitignore` (`*`) when it creates `data/`.

2. Collect the credentials with the harness's secret dialog, delivered as files, never through chat. Write `memory/secrets.json` with a short script that reads those files, so no value appears in a command line or output, and set its mode to `600`:
   - Always: `SLACK_BOT_TOKEN` — a Slack bot token with scopes to read the scan channels (`channels:history`, `groups:history`, `channels:read`, `groups:read`, `channels:join`) and post to the summary channel (`chat:write`), plus `files:read` if screenshots are needed. The bot sees a private channel only after someone invites it.
   - When `ticket_system` is `linear`: `LINEAR_API_KEY`.
   - When `ticket_system` is `jira`: `JIRA_BASE_URL` (e.g. `https://acme.atlassian.net`), `JIRA_EMAIL`, and `JIRA_API_TOKEN`. The token is a classic Atlassian API token of the account in `JIRA_EMAIL`, used with basic auth on the site URL. Scoped and service-account tokens need Atlassian's API gateway and are not supported.

   Never echo the secret values back to the user, into logs, reports, or `VISUAL.html`.

## Phase 3 — Write the tool layer and resolve the configuration

1. Copy [scripts/run_triage.py](scripts/run_triage.py) verbatim to `run_triage.py` at the automation root. Do NOT modify it — it is company-agnostic and reads everything from `memory/config.json` and `memory/secrets.json`. Run `python3 run_triage.py --help` and confirm it prints the usage text with no error.
2. Resolve the channel descriptions with `python3 run_triage.py slack-channels`, which lists every channel the bot token can see, following Slack's pagination. Treat a channel missing from the list as unresolved rather than nonexistent: it may be private and need the bot invited.
3. Resolve the default destination with `python3 run_triage.py ticket-context`: the Linear teams, or the Jira projects, issue types and labels.
4. Confirm the resolved scan-channel set, the single summary channel, and the default destination with the user via the question tool (let them add/remove channels).
5. Write them back into `memory/config.json` as `scan_channels`, `summary_channel`, and `default_destination`. The summary channel may be one the bot has not joined yet — that is fine, `run_triage.py` auto-joins a public one on first post.

## Phase 4 — Write HEARTBEAT.md

Copy [templates/HEARTBEAT.md](templates/HEARTBEAT.md) to `HEARTBEAT.md` at the automation root. Then **fill the "Routing & filing guidance" section with the user's `ticket_guidance` from `config.json`** (reproduce it, and expand it into concrete rules if helpful). Set the `schedule` frontmatter to the trigger from Phase 1. Leave the "Authorization" section for Phase 7. Keep the agent loop intact — it references the `ticket-*` subcommands of the tool layer, which abstract over Linear and Jira.

## Phase 5 — Scaffold memory and dashboard

1. **`memory/notes.md`** — create it empty. It holds only the bot's tuning observations. `finalize` creates `memory/run-log.md`, the one-line-per-run receipt log, on the first run.
2. **`reports/`** — create the empty directory.
3. **`VISUAL.html`** — write a self-contained "awaiting first run" placeholder dashboard with the automation name as the `<h1>`. The `finalize` subcommand regenerates this with real data on the first run, so a simple placeholder is fine.

## Phase 6 — Verify

- `python3 run_triage.py --help` prints usage with no error.
- `memory/config.json` and `memory/secrets.json` exist and parse as JSON; `memory/secrets.json` has mode `600`.
- `.gitignore` excludes `memory/secrets.json` and `data/*.db*` (the database and its SQLite sidecars).
- `python3 run_triage.py slack-channels` and `python3 run_triage.py ticket-context` succeed, which proves both credentials can read. Phase 7 checks they can write.
- `HEARTBEAT.md`, `run_triage.py`, and `VISUAL.html` exist.

## Phase 7 — Authorize and schedule

A scheduled run files tickets, replies in Slack threads and posts summaries with no one watching, so it needs the user's standing approval first.

1. Show the user exactly what each run may do: the ticket projects or teams it may file into, the channels it may reply in, the summary channel, and the schedule. Ask for approval with the question tool. Without it, stop here: the automation is installed but not scheduled.
2. Write the approved team or project keys to `approved_destinations` in `memory/config.json`. Fill the "Authorization" section of `HEARTBEAT.md` with that scope and the date and words of the approval, and record the decision in the workspace's decision log.
3. Run `python3 run_triage.py check-access`. It checks the Slack token, the bot's access to each configured channel, and the rights to file, link and attach in each approved destination. It joins public channels the bot is not in yet. Fix every failed check with the user before going on: add a missing Slack scope and reinstall the app, invite the bot to a private channel, or ask a Jira admin for the missing permission. Confirm each check in `unverified` with the user; for Linear, that the API key has write access.
4. Offer one run the user watches before the schedule starts; recommend it for a new automation.
5. Create the schedule with the host's scheduler. In T3 Code, call `schedule_task` with the trigger from Phase 1 as `schedule`, `bindToCurrentThread: false`, `freshSession: true` and the prompt "Run the `<automation name>` triage automation: follow `HEARTBEAT.md` in `<automation root>`." Tell the user the next run time it returns. Scheduled runs never commit or push.

## Changing an existing install

When the automation root already exists, change it in place. Skip Phase 5: keep the existing notes, run log, reports and dashboard.

1. Record the schedule's task ID and whether it is enabled. If a schedule exists, pause it before changing anything: in T3 Code, call `schedule_task` with that `scheduledTaskId` and `enabled: false`, then wait until no run is in progress.
2. To update the tool layer, copy the new `run_triage.py` and `templates/HEARTBEAT.md` together. A heartbeat and a tool layer from different versions can call commands the other lacks. Keep the installed heartbeat's name and schedule fields, and carry its filled "Routing & filing guidance" and "Authorization" sections into the new one.
3. If `memory/notes.md` still has a `## Run log` section from an older version, move it. Append its lines to `memory/run-log.md`, creating the file with a `# Run log` header if needed. Check that every line arrived, then remove the section from `notes.md`. `notes-edit` refuses to work until this is done.
4. To change channels or ticket destinations, resolve the proposed values first with Phase 3 steps 2 and 3. Ask for approval of the exact resolved scope, as in Phase 7 step 1. Then save the configuration and the authorization, as in Phase 3 step 5 and Phase 7 step 2.
5. To change filing guidance, update `ticket_guidance` in `memory/config.json` and the "Routing & filing guidance" section of `HEARTBEAT.md` together.
6. After every change, run the Phase 6 checks and `check-access`, and confirm any `unverified` checks with the user.
7. If a schedule exists, restore it after those checks pass. Call `schedule_task` with the same
   `scheduledTaskId` and set `enabled` to the recorded value. When updating an older install,
   also set `bindToCurrentThread: false` and `freshSession: true`. Then offer one run the user watches.

## New install checklist

- **Files:** `HEARTBEAT.md` with its guidance and authorization filled in, `run_triage.py`, `VISUAL.html`, `.gitignore`, `memory/config.json`, an empty `memory/notes.md`, and an empty `reports/` directory.
- **Credentials:** `memory/secrets.json` has mode `600` and is gitignored. `data/triage.db` and its SQLite sidecars are gitignored; the tool layer creates the database on first use.
- **Verification:** `run_triage.py --help` and `check-access` run cleanly.
- **Scheduling:** the schedule exists only if the user approved it.
