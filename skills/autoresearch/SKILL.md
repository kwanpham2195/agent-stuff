---
name: autoresearch
description:
  "Improve a measured metric by trying changes against a baseline, one experiment per fresh agent,
  with a pull request for each result that clears its bar. Use when the user wants a number
  improved by trying ideas (\"make the build faster, try a few ideas\"), starts or continues an
  autoresearch run, or wants a tuning sweep."
disable-model-invocation: true
---

# Autoresearch

The top-level thread owns the run, starts agents under
[delegated execution](../delegated-execution/SKILL.md), and keeps the run's files in the owning
workspace's private context folder.

An autoresearch run improves a measured metric by trying changes against a baseline. The
orchestrator, the top-level thread, owns the run from the first question to the last report: it
settles how the run works, gets the baseline, proposes and runs experiments, reports each result,
opens pull requests for results that clear their bar, and keeps going until a stop condition holds.
It starts the baseline and each experiment in a fresh agent on the model policy's `implementation`
role; agents measure, change code and report back.

## The loop

Each step says what must be true before the next one starts.

1. **Start.** In 1 call to the harness's question tool, the user has chosen:
   - the mode: `autonomous` (the orchestrator proposes and runs experiments itself) or `approval`
     (the user accepts each proposed experiment);
   - whether, in autonomous mode, a result that clears its bar gets a pull request without asking.
     A yes is the user's push permission for those branches in this run only;
   - whether to stop, or keep going with a next round or run, once the goal is reached or the ideas
     run out;
   - a budget: at most how many experiments or how much time, and any cost limit. A running agent enforces the deadline itself, as step 4 says; the orchestrator stops any agent still running when it next gets control after the deadline, keeps the partial results and notes in its file as `discarded`, and closes the run;
   - consent for the run to create a branch per experiment, `autoresearch/<run-id>/<id>`, and,
     outside T3 Code, to switch the shared checkout between them.

   The run's `run.md` records each answer, the budget, and `Continue: invoke /autoresearch.`

   In both `autonomous` and `approval` modes, always ask the user before changing the goal, metrics,
   guardrails, budget, or frozen files, or before merging, deploying, or writing to external systems
   (other than branch pushes and pull requests the user pre-approved at start).

2. **Baseline.** The user has agreed on the goal, each metric (its direction, its goal or limit,
   and which one ranks results, the ranking metric), how to measure it (the command, which number
   it prints and how many samples, at least 3), how to analyze results, and whether the baseline is
   measured on the unchanged code or imported from results they already have. Ask only what the
   playbook and the request leave open. Include a limit for each regression check that must stay
   green, and have the measurement report the completed work and the error count beside the
   metric, so a gain from doing less work or from failing shows. Before proposing any experiment,
   audit ways a change could improve the metric without doing the real work and record ruled-out
   shortcuts and frozen files in `playbook.md`. When the measurement is a sample, such as an eval
   set or benchmark, define a holdout split in `playbook.md`, record its baseline result in `E-00`
   `notes` (or a linked log), and keep it untouched during tuning; once inspected for diagnosis,
   those items become dev data. The playbook holds what was
   agreed, and `E-00` holds each metric's `value` and `noise`, with the samples, their source and
   the commit every experiment starts from in `notes`. The orchestrator writes `E-00` with status
   `queued` and no values, then starts the baseline agent as step 4 starts an experiment agent. The agent fills in the values, and the orchestrator sets the status to `baseline` once they are recorded and every required check passes, imported results included. A baseline that fails a required check, or has no evidence that it passed, stops the run before any experiment: report what is missing and ask the user.
3. **Analyze and propose.** The ideas file lists ideas from analyzing the baseline as "Analysis"
   says, each with its evidence, headroom estimate, and expected effect. Each proposal states the change, its testing
   method (which tests or items, any cheap fail-fast screen run before the full check, and how many samples) and its bar, the result that would earn a
   pull request: by default, the ranking metric better than the baseline by more than its noise, no
   goal metric worse, every limit held, completed work no lower and errors no higher than the
   baseline, holdout result holding up against `E-00`'s holdout baseline on sampled metrics, and evidence that every required check passed. A cheap screen may discard weak directions early, but only a full measurement run the same way as `E-00` (plus the holdout check on sampled metrics, recorded in `notes`) can be marked `kept`, because a kept result compares only with `E-00`, the run's only baseline. When the measurement must
   change, such as a fix to a broken setup, start a new run with a fresh `E-00`. After 2 consecutive `discarded` or within-noise runs in the same direction, pivot to a different lever instead of chasing diminishing returns. In approval mode,
   ask as [decisions](../decisions/SKILL.md) says, 1 question per proposal; the user approves, edits or declines each,
   and a declined idea is marked `declined`. In autonomous mode, choose the proposals with the best
   expected effect for their cost. Each chosen proposal is a `queued` file with its testing method
   and bar in `notes`.
4. **Run.** Before starting an agent, run a budget pre-flight check: confirm the remaining experiment count, time, and cost budget are enough for this experiment to finish, counting
   every experiment already `running` or finished except `E-00`. Do not start an experiment that cannot finish within the remaining budget. Then the orchestrator sets the experiment `running` and starts its agent. In T3 Code, first write a `launch` request ID, `<run-id>-<id>-<n>`, to the experiment file, pass it as `delegate_task`'s `clientRequestId`, and record the returned task ID in `agent`. In other harnesses, record the native agent ID in `agent` once the agent starts.
   Each agent needs its
   own checkout, because agents that share a checkout change each other's code: in T3 Code, start
   it with `delegate_task` and `isolation: "worktree"`, as
   [worktree routing](../delegated-execution/references/tools.md) describes; elsewhere, run
   experiments one at a time in the shared checkout, and only after the user agreed at the start
   that the run may switch its branch. There, before the next agent starts, reverse only the edits
   a discarded experiment made and check that the checkout is clean at the baseline's commit; if
   that cannot be done without touching other work, stop and ask. Never use `git reset`,
   `git restore` or a broad cleanup. The agent makes only the change, on a branch
   `autoresearch/<run-id>/<id>` from the baseline's commit, and leaves it uncommitted. With a time budget, the agent's brief gives the deadline: it stops all work, editing included, when the deadline passes and reports what it has; it bounds each measurement by the time left, and writes each sample to the file as it arrives. It measures as `notes` says, writes each metric's `value` and `delta`, analyzes its result as "Analysis" says
   and reports its findings, its checkout path and branch in at most 4 sentences. When it cannot measure for a
   reason outside its change, such as a broken command or a failing service, it fixes what it can
   and retries once; when the same blocker returns, the orchestrator asks the user, because more
   retries add no evidence. The orchestrator reads the diff, then compares the result with its
   bar and adds the reason in 1 sentence and the findings to `notes`. A result that misses its bar
   is `discarded`. A result that clears it is `reviewing` while it gets
   [artifact review](../references/work-lifecycle.md#artifact-review); after the review passes and
   the change is committed on its branch, following [commit](../commit/SKILL.md), the orchestrator
   records the commit in `head`, sets `kept` and ranks the kept experiments, 1 for the best on the
   ranking metric. A change that fails review is `discarded`. Then it updates the ideas file.
5. **Report.** The user has seen each result in chat, and `run.md` says so: 1 or 2 lines with the change, the ranking
   metric against the baseline and kept or discarded, or a chart with
   [show-me](../show-me/SKILL.md) when there is more than 1 point to compare, such as several
   experiments or metrics.
6. **Pull request.** Before opening a pull request when combining kept changes or after the default branch has moved, apply the kept change on a clean branch off the current default branch, re-measure side-by-side against the current default branch, and run the required tests (and holdout check on sampled metrics); block the pull request if the gain disappears or a check fails. Each confirmed kept result has a pull request opened with [pr](../pr/SKILL.md) from
   its branch at the recorded `head`, or the user has declined one. `{ "pr_url": "<url>" }` is in
   the links of its file and in `run.md`, or `run.md` records the decline. A pull request is seen outside the run, so ask before pushing a
   branch or opening one, unless the run is autonomous and the user agreed at the start that kept
   results open one on their own.
7. **Continue or stop.** After each result, check the stop conditions: the goal is reached; no open
   idea is worth trying, because each one's expected effect is within the ranking metric's noise or
   not worth its cost; the budget is spent; or the user stops the run. Small gains add up across
   rounds, so an idea is still worth trying when it alone can't reach the goal. While none holds,
   go back to step 3 for the next round. When the goal is reached or the ideas run out and the user
   said to keep going, start the next round; or close this run as below and start the next run: a
   new run on the default branch, with the same playbook and a fresh baseline. Start it only after
   the default branch contains the kept changes it should build on, such as after their pull
   requests merge; until then, `run.md` says the next run is waiting and for what. Otherwise
   stop. To close a run, say which condition holds and the best result against the baseline, in
   chat and in `run.md`; wait for or cancel each `running` agent so none still writes; discard every
   experiment still `queued` or `running`; and set the run's status to `done`, or `canceled` when
   the user stopped it before any result was kept.

"Continue" resumes a run from `run.md`, its experiment files and the ideas file, at the first step
whose result is missing. Reconcile before repeating anything uncertain: a `running` experiment may
still have an agent, so check the task in `agent` before starting another, and when `agent` is missing, start it again with the saved `launch` ID, which in T3 Code returns the same agent, or, in another harness, stop and ask the user whether an agent is still running before starting one; a
`reviewing` experiment resumes at its review or commit; and check the forge
for a pull request from a kept branch before opening one.

## Analysis

Analysis turns results into ideas, so an idea is only as good as its evidence. This holds for any
metric: a pass rate, a latency, a build time.

- **Baseline.** The orchestrator starts 1 analysis-only agent per part of the results the playbook
  names, such as task categories, benchmark stages or build steps, on the model policy's
  `exploration` role. They run in parallel within the concurrency caps, because they change no
  code. With a time budget, each brief gives the deadline and the same rule as step 4: stop all work when it passes and report what it has. Each reports where its part loses the metric, and the orchestrator merges the reports into the ideas file.
- **What a finding needs.** Where the metric is lost, broken down by bottleneck or bucket with an
  estimate of available headroom (favoring structural changes over minor tweaks), and
  the evidence an idea cites: recorded values, per-item results or log lines. Separate signal from
  noise: a loss that varies between samples, or comes from a flaky item or a broken setup, calls for
  more samples or a fix to the setup, not an experiment. Rank ideas by expected effect for their
  cost; an idea with no evidence ranks last, because nothing shows what it would move.
- **An experiment's result.** Check per item against the baseline whether the change caused the
  movement, or whether it is noise or a side effect, such as items that now fail, time out or skip
  work. Say why the metric moved and what new idea the result suggests, so the next round starts
  from it.

## Files

Keep the files in an `autoresearch/` folder in the owning work item, never in the project
repository. When the work already has a work item, use it and link the folder from its record;
otherwise create one as [artifact placement](../references/context-routing.md#place-context-and-artifacts)
describes. Name each run `<YYYYMMDD>-<slug>`. Only the orchestrator writes `run.md`, every
experiment's `status` and `rank`, and the ideas file, so they stay consistent while agents work;
agents fill in values, deltas and `notes`.

- `playbook.md`: how to measure and how to analyze, as agreed in step 2, in 2 sections, "How to
  measure" and "How to analyze". It outlives runs, so it changes only with the user's agreement.
- `runs/<run-id>/run.md`: the start answers, the budget, the status (`in_progress`, `done` or
  `canceled`), a line per reported result and per pull request opened or declined, the closing
  summary, and a link to each experiment file.
- `runs/<run-id>/ideas.md`: 1 line per idea, with its evidence and its status (`open`,
  `kept: <id>`, `discarded: <id>` or `declined`), so no idea runs twice.
- `runs/<run-id>/experiments/<id>.json`: 1 per experiment, the baseline included, in the format
  below. Link each from `run.md` as soon as it exists.

## Experiment files

The id is the file name: `E-` and a number, `E-00` for the baseline, then `E-01`, `E-02`, unique
within the run. A next run starts again at `E-00`.

```json
{
  "id": "E-03",
  "title": "Cache the dependency install",
  "status": "kept",
  "hypothesis": "Most of the build is reinstalling unchanged dependencies.",
  "change": "Restore node_modules from a cache keyed on the lockfile.",
  "branch": "autoresearch/20261207-build-time/E-03",
  "launch": "20261207-build-time-E-03-1",
  "agent": "<task ID of the agent that ran it>",
  "head": "<commit of the kept change>",
  "metrics": {
    "build_s": {
      "label": "Build time",
      "unit": "s",
      "direction": "min",
      "baseline": 412,
      "value": 281,
      "delta": -31.8,
      "noise": 6,
      "goal": 240,
      "decimals": 0,
      "key": true
    },
    "pass_rate": {
      "label": "Tests passing",
      "unit": "percent",
      "direction": "max",
      "baseline": 100,
      "value": 100,
      "delta": 0,
      "limit": 100,
      "key": true
    }
  },
  "cost_usd": 0.42,
  "rank": 1,
  "notes": "Method: full build, 3 samples, against E-00. Bar: build_s below 406 s with pass_rate 100. Kept: build_s fell 31.8%, beyond its 6 s noise, as install fell from 140 s to 9 s on a warm cache.",
  "links": [{ "document": { "path": "logs/E-03.md" } }],
  "created_at": "2026-05-04T10:12:00Z"
}
```

- `status` is `queued`, `running`, `reviewing`, `kept`, `discarded` or `baseline` (only `E-00`,
  once measured). Only a kept experiment has `head` and `rank`.
- Record only measured values, because every decision treats each `value` as measured. When a
  metric cannot be measured, leave its `value` out and say why in `notes`.
- Every metric carries its whole definition, and `baseline` and `noise` copied from the baseline
  file, so each file reads on its own. Use the same metric keys in every file of the run.
- A metric has `goal` or `limit`, not both: a goal is the value the run aims for, and a limit is a
  bound every kept result holds (at most for `min`, at least for `max`).
- `delta` is the percent change from the baseline, or the change in percentage points for a
  `percent` metric. Leave it out when the baseline is 0 and the unit is not `percent`.
- `key: true` marks the metrics a report or chart shows first: the ranking metric, each limit and
  at most 1 more.
- Only kept experiments have a `rank`. `cost_usd` is what this experiment alone cost; leave it out
  when unknown.
- Put long output, such as logs or per-item results, in its own file, such as `logs/<id>.md` in the
  run folder, linked from `links`.
- Before writing a file, check that the JSON parses and that `id` matches the file name.
