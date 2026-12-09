// Mission runner. Runs a mission's features in order, one agent session at a time in one
// worktree, adds each milestone's validators once, and hands control back to the orchestrator
// thread whenever a handoff needs a decision. Code in lib/mission-v1.ts owns every status change
// and every write to the mission folder; agents only return typed handoffs.
//
// Start it from the orchestrator thread:
//   t3 workflow start mission --key '<mission-id>/run-<n>' --input '<json>'
// A new run with the same missionDir continues from the files.
//
// Helpers are imported with a version query: raise `v` here whenever lib/mission-v1.ts changes,
// so the server loads the new copy without a restart. Bump the workflow version on body changes
// and keep the old version while it has unfinished runs.
import { createHash } from "node:crypto";
import { homedir } from "node:os";
import { join } from "node:path";

import {
  acknowledgeWarnings,
  applyStep,
  canonical,
  completeMessage,
  handbackMessage,
  inputProblems,
  missionId,
  notifyOnce,
  paths,
  parseFeatures,
  pendingWarnings,
  planStep,
  prepareBrief,
  readText,
  savePrepared,
  settleWorkers,
  withDefaults,
  type Decision,
  type RunStep,
  type WorkerReaders,
  run,
  runAsync,
} from "./lib/mission-v1.ts?v=6";

const { workflow, step, agent, wait, title, tags, subject, stop, store, runs } = T3;

const S = Schema.String;
const N = Schema.Number;
const B = Schema.Boolean;

const Model = Schema.Struct({
  instanceId: S,
  model: S,
  options: Schema.optional(Schema.Array(Schema.Struct({ id: S, value: Schema.Union([S, B]) }))),
});

const Input = Schema.Struct({
  missionDir: S,
  repository: S,
  baseRef: S,
  orchestratorThread: S,
  workerModel: Model,
  validatorModel: Model,
  helperModel: Model,
  reviewersPerMilestone: Schema.optional(N),
  testersPerMilestone: Schema.optional(N),
  maxAttempts: Schema.optional(N),
  skipScrutiny: Schema.optional(B),
  skipUserTesting: Schema.optional(B),
  agentTimeout: Schema.optional(S),
});

const Handoff = Schema.Struct({
  successState: Schema.Literals(["success", "partial", "failure"]),
  returnToOrchestrator: B,
  validatorsPassed: B,
  commitId: Schema.optional(Schema.NullOr(S)),
  repoPath: Schema.optional(Schema.NullOr(S)),
  handoff: Schema.Struct({
    salientSummary: S,
    whatWasImplemented: S,
    whatWasLeftUndone: S,
    verification: Schema.Struct({
      commandsRun: Schema.Array(Schema.Struct({ command: S, exitCode: N, observation: S })),
      interactiveChecks: Schema.Array(Schema.Struct({ action: S, observed: S })),
    }),
    tests: Schema.Struct({
      added: Schema.Array(
        Schema.Struct({ file: S, cases: Schema.Array(Schema.Struct({ name: S, description: S })) }),
      ),
      coverage: S,
    }),
    discoveredIssues: Schema.Array(
      Schema.Struct({ severity: S, description: S, suggestedFix: Schema.optional(S) }),
    ),
    skillFeedback: Schema.Struct({
      followedProcedure: B,
      deviations: Schema.Array(Schema.Struct({ step: S, whatIDidInstead: S, why: S })),
      suggestedChanges: Schema.Array(S),
    }),
  }),
});

const Prepared = Schema.Struct({
  worktreePath: S,
  branch: S,
  head: S,
  setup: Schema.Literals(["setup-action", "init.sh", "none"]),
  setupOk: B,
  notes: S,
});

const Plan = Schema.Struct({
  kind: Schema.Literals(["handback", "prepare", "run", "complete"]),
  about: S,
  reasons: Schema.Array(S),
  handoffPath: S,
  items: Schema.Array(S),
  reuse: Schema.NullOr(S),
  featureId: S,
  number: N,
  validator: B,
  title: S,
  brief: S,
  worktreePath: S,
});

const DecisionSchema = Schema.Struct({
  handback: B,
  reasons: Schema.Array(S),
  featureId: S,
  number: N,
  handoffPath: S,
  completed: B,
  attempts: N,
  items: Schema.Array(S),
});

const Signal = Schema.Struct({
  action: Schema.Literals(["continue", "stop"]),
  note: Schema.optional(S),
  /** Worker threads (or session keys) the orchestrator confirmed stopped. */
  workerStopped: Schema.optional(Schema.Array(S)),
});

const Workers = Schema.Struct({ problems: Schema.Array(S), keys: Schema.Array(S) });

// Keeps a thrown error's own message, which names the failing command or file.
const asError = (error: unknown) => (error instanceof Error ? error : new Error(String(error)));
const attempt = <A>(work: () => A) => Effect.try({ try: work, catch: asError });
const attemptAsync = <A>(work: () => Promise<A>) =>
  Effect.tryPromise({ try: work, catch: asError });

// A validator waits for its helpers in one turn. If its turn ends early anyway, a helper's
// completion wakes it, so the step waits this long without a turn before it asks for the handoff.
const VALIDATOR_QUIET = "1 hour";

const now = () => new Date().toISOString();

const git = (cwd: string, ...args: Array<string>) =>
  run("git", ["-C", cwd, ...args], { cwd }).trim();

const inspect = (path: string) => {
  try {
    return {
      toplevel: git(path, "rev-parse", "--show-toplevel"),
      branch: git(path, "rev-parse", "--abbrev-ref", "HEAD"),
      head: git(path, "rev-parse", "HEAD"),
    };
  } catch {
    return null;
  }
};

const commitExists = (worktree: string, commit: string) => {
  try {
    git(worktree, "cat-file", "-e", `${commit}^{commit}`);
    return true;
  } catch {
    return false;
  }
};

// The t3 CLI, from the PATH the server was started with, or else where its installer puts it.
const t3Env = () => ({
  PATH: `${process.env.PATH ?? "/usr/bin:/bin"}:${join(homedir(), ".local", "bin")}`,
});
// `t3 thread send` asks this same server to deliver the message, so it must not block the event
// loop that answers it: the child runs asynchronously. Each notification id is sent once; see
// notifyOnce for the window that remains.
const sendToThread = (
  missionDir: string,
  id: string,
  cwd: string,
  threadId: string,
  message: string,
) =>
  notifyOnce(missionDir, id, () =>
    runAsync("t3", ["thread", "send", threadId, "-"], { cwd, env: t3Env(), input: message }),
  );

// One run at a time per mission folder: the lock names the run that holds it. The key is the
// folder's real path, so two spellings of one folder share a lock.
const LOCKS = "mission/lock/";
const lockKey = (missionDir: string) =>
  `${LOCKS}${createHash("sha256").update(canonical(missionDir)).digest("hex").slice(0, 16)}`;
// The run named in the lock keeps it while its body or its cleanup may still touch the mission.
// A cancelled run's onEnd, which releases the lock, runs only after its steps have stopped. A run
// that ended any other way ran its last step already. A run missing from the list may have
// started after the list was read, so it keeps the lock too.
const lockHolder = (
  current: string | undefined,
  me: string,
  statuses: ReadonlyMap<string, string>,
): string => {
  if (current === undefined || current === me) return me;
  const status = statuses.get(current);
  if (status === undefined || status === "running" || status === "waiting" || status === "paused")
    return current;
  if (status === "cancelled") return current;
  return me;
};

// Reads T3 Code without blocking it: a worker thread's status from `t3 thread show`, and a run's
// steps from `t3 workflow show`. Either gives null when T3 Code cannot tell.
const t3Readers = (cwd: string): WorkerReaders => ({
  threadStatus: async (threadId) => {
    try {
      const shown = JSON.parse(
        await runAsync("t3", ["thread", "show", threadId, "--messages", "0", "--json"], {
          cwd,
          env: t3Env(),
        }),
      ) as { thread?: { status?: unknown } };
      return typeof shown.thread?.status === "string" ? shown.thread.status : null;
    } catch {
      return null;
    }
  },
  runSteps: async (runId) => {
    try {
      const shown = JSON.parse(
        await runAsync("t3", ["workflow", "show", runId, "--json"], { cwd, env: t3Env() }),
      ) as { steps?: ReadonlyArray<RunStep> };
      return Array.isArray(shown.steps) ? shown.steps : null;
    } catch {
      return null;
    }
  },
});

const emptyPlan = {
  about: "",
  reasons: [],
  handoffPath: "",
  items: [],
  reuse: null,
  featureId: "",
  number: 0,
  validator: false,
  title: "",
  brief: "",
  worktreePath: "",
};

export default workflow(
  "mission",
  {
    version: 3,
    payload: Input,
    // Releases every mission lock this run holds, once each worker thread it may have left
    // running reports an ended turn. T3 Code can mark an agent step failed after asking its turn to
    // stop, before the turn ends, so the threads themselves are read. Until then the attempt fails,
    // and T3 Code tries onEnd again later (for a cancelled run, 5 tries over about 6.5 hours).
    onEnd: (input, end) =>
      Effect.gen(function* () {
        const held = (yield* store.entries(LOCKS, S)).filter((row) => row.value === end.id);
        if (held.length === 0) return;
        const workers = yield* attemptAsync(() =>
          settleWorkers({
            missionDir: input.missionDir,
            readers: t3Readers(input.repository),
            vouched: [],
            ...(end.outcome === "cancelled" ? { unfinishedOf: end.id } : {}),
            poll: { tries: 3, delayMs: 2_000 },
          }),
        );
        if (workers.problems.length > 0) {
          return yield* Effect.fail(
            new Error(
              `the mission lock stays with run ${end.id}: ${workers.problems.join("; ")}. Check with \`t3 thread show <thread-id>\` and stop the thread in T3 Code; the next cleanup try releases the lock`,
            ),
          );
        }
        for (const row of held) {
          yield* store
            .entry(row.key, S)
            .update((current) =>
              Option.isSome(current) && current.value === end.id
                ? undefined
                : Option.getOrUndefined(current),
            );
        }
      }),
  },
  Effect.fn(function* (input, runInfo) {
    const config = withDefaults(input);
    const rejected = inputProblems(config);
    if (rejected.length > 0) return yield* stop(`input rejected: ${rejected.join("; ")}`);
    const id = missionId(config.missionDir);
    yield* title(`Mission ${id}`);
    yield* tags(["mission"]);
    yield* subject({ threadId: config.orchestratorThread });

    const lock = yield* step(
      "lock",
      { returns: Schema.Struct({ holder: S, key: S }) },
      Effect.gen(function* () {
        const key = yield* attempt(() => lockKey(config.missionDir));
        const statuses = new Map(
          (yield* runs({ workflow: "mission" })).map((row) => [row.id, row.status] as const),
        );
        // The decision reads the lock's current value inside the store's update transaction.
        const after = yield* store
          .entry(key, S)
          .update((current) => lockHolder(Option.getOrUndefined(current), runInfo.id, statuses));
        return { holder: Option.getOrElse(after, () => runInfo.id), key };
      }),
    );
    if (lock.holder !== runInfo.id) {
      return yield* stop(
        `run ${lock.holder} still holds the mission lock for ${config.missionDir}. Wait for it to end and finish its cleanup. If that run no longer exists, or its cleanup gave up, first check with \`t3 workflow show ${lock.holder}\` that none of its agent threads is still working, then remove the lock with \`t3 workflow store delete '${lock.key}'\``,
      );
    }

    const agentOptions = {
      project: config.repository,
      runtimeMode: "full-access" as const,
      timeout: config.agentTimeout,
    };
    let handbacks = 0;

    // Sends a handback and waits for the orchestrator. Returns false when it answers stop.
    const handBack = (
      about: string,
      reasons: ReadonlyArray<string>,
      detail: {
        readonly decision?: Decision;
        readonly handoffPath?: string;
        readonly items?: ReadonlyArray<string>;
      } = {},
    ) =>
      Effect.gen(function* () {
        handbacks += 1;
        const name = `orchestrator/${handbacks}`;
        const sent = yield* step(
          `handback/${handbacks}`,
          { returns: Schema.Struct({ message: S, warnings: Schema.Array(S) }) },
          attemptAsync(async () => {
            // Every handback repeats the recovery warnings until one is answered with continue.
            const warnings = [...pendingWarnings(config.missionDir)];
            const message = handbackMessage({
              runId: runInfo.id,
              wait: name,
              missionDir: config.missionDir,
              about,
              reasons: [...reasons, ...warnings.filter((warning) => !reasons.includes(warning))],
              decision: detail.decision,
              handoffPath: detail.handoffPath,
              items: detail.items,
              maxAttempts: config.maxAttempts,
            });
            await sendToThread(
              config.missionDir,
              `${runInfo.id}/${name}`,
              config.repository,
              config.orchestratorThread,
              message,
            );
            return { message, warnings };
          }),
        );
        const answer = yield* wait(name, { returns: Signal });
        if (Option.isNone(answer)) return { go: false, note: "the wait ended without an answer" };
        const go = answer.value.action === "continue";
        if (go && sent.warnings.length > 0) {
          yield* step(
            `handback/${handbacks}/acknowledged`,
            { returns: B },
            attempt(() => {
              acknowledgeWarnings(config.missionDir, sent.warnings);
              return true;
            }),
          );
        }
        return {
          go,
          note: answer.value.note ?? "",
          workerStopped: go ? [...(answer.value.workerStopped ?? [])] : [],
        };
      });

    // Worker threads the orchestrator confirmed stopped, from its continue answers.
    const vouched: Array<string> = [];

    for (let round = 1; ; round++) {
      // No session starts, and no left-open session is restored, while an earlier worker may
      // still be at work.
      const workers = yield* step(
        `round/${round}/workers`,
        { returns: Workers },
        attemptAsync(() =>
          settleWorkers({
            missionDir: config.missionDir,
            readers: t3Readers(config.repository),
            vouched: [...vouched],
          }),
        ),
      );
      if (workers.problems.length > 0) {
        const answer = yield* handBack("worker", workers.problems, { items: workers.keys });
        if (!answer.go) return yield* stop(`orchestrator stopped the run: ${answer.note}`);
        vouched.push(...answer.workerStopped);
        continue;
      }

      const plan = yield* step(
        `round/${round}/plan`,
        { returns: Plan },
        attempt(() => ({
          ...emptyPlan,
          ...planStep(config, undefined, `${runInfo.id}/round/${round}`, {
            runId: runInfo.id,
            step: `round/${round}/agent`,
          }),
        })),
      );

      if (plan.kind === "complete") {
        const count = yield* step(
          `round/${round}/complete`,
          { returns: N },
          attemptAsync(async () => {
            const features = parseFeatures(readText(paths(config.missionDir).features)).features
              .length;
            await sendToThread(
              config.missionDir,
              `${runInfo.id}/complete`,
              config.repository,
              config.orchestratorThread,
              completeMessage(runInfo.id, config.missionDir, features),
            );
            return features;
          }),
        );
        return { mission: id, outcome: "complete", features: count, rounds: round };
      }

      if (plan.kind === "handback") {
        const answer = yield* handBack(plan.about, plan.reasons, {
          handoffPath: plan.handoffPath,
          items: plan.items,
        });
        if (!answer.go) return yield* stop(`orchestrator stopped the run: ${answer.note}`);
        continue;
      }

      if (plan.kind === "prepare") {
        const prepared = yield* agent.try(`round/${round}/prepare`, {
          ...agentOptions,
          model: config.workerModel,
          title: `Mission ${id}: prepare worktree`,
          workspace:
            plan.reuse === null
              ? {
                  type: "worktree",
                  baseRef: config.baseRef,
                  startFromOrigin: config.baseRef.startsWith("origin/"),
                }
              : { type: "existing_worktree", worktreePath: plan.reuse },
          brief: prepareBrief(config, plan.reuse),
          returns: Prepared,
        });
        const problems = yield* step(
          `round/${round}/prepared`,
          { returns: Schema.Array(S) },
          attempt(() =>
            savePrepared({
              config,
              result:
                prepared.outcome === "done"
                  ? { outcome: "done", value: prepared.value }
                  : { outcome: "failed", reason: prepared.reason },
              inspect,
              now: now(),
            }),
          ),
        );
        if (problems.length > 0) {
          const answer = yield* handBack("worktree", problems);
          if (!answer.go) return yield* stop(`orchestrator stopped the run: ${answer.note}`);
        }
        continue;
      }

      // Later sessions run in the mission worktree: a registered project is a checkout root, so the
      // thread starts in the repository's project and binds the worktree as an existing one.
      const session = yield* agent.try(`round/${round}/agent`, {
        ...agentOptions,
        model: plan.validator ? config.validatorModel : config.workerModel,
        title: plan.title,
        workspace: { type: "existing_worktree", worktreePath: plan.worktreePath },
        brief: plan.brief,
        returns: Handoff,
        quiet: plan.validator ? VALIDATOR_QUIET : undefined,
      });
      // T3 Code can return a failed session while its turn still runs. Nothing restores or writes
      // features.json until the session's own thread reports an ended turn, or the orchestrator
      // vouches that it stopped; the session stays open meanwhile.
      for (let check = 1; ; check++) {
        const current = yield* step(
          `round/${round}/stopped/${check}`,
          { returns: Workers },
          attemptAsync(() =>
            settleWorkers({
              missionDir: config.missionDir,
              readers: t3Readers(config.repository),
              vouched: [...vouched],
              current: { threadId: session.thread?.threadId ?? null },
            }),
          ),
        );
        if (current.problems.length === 0) break;
        const answer = yield* handBack("worker", current.problems, { items: current.keys });
        if (!answer.go) return yield* stop(`orchestrator stopped the run: ${answer.note}`);
        vouched.push(...answer.workerStopped);
      }
      const decision = yield* step(
        `round/${round}/apply`,
        { returns: DecisionSchema },
        attempt(() =>
          applyStep({
            config,
            featureId: plan.featureId,
            number: plan.number,
            result:
              session.outcome === "done"
                ? { outcome: "done", value: session.value }
                : { outcome: "failed", reason: session.reason },
            commitExists,
            now: now(),
            workerThread: session.thread?.threadId ?? null,
          }),
        ),
      );
      if (decision.handback) {
        const answer = yield* handBack("handoff", decision.reasons, { decision });
        if (!answer.go) return yield* stop(`orchestrator stopped the run: ${answer.note}`);
      }
    }
  }),
);
