// Helpers for the `mission` workflow, which runs a mission's features one at a time in one
// worktree and hands control back to the orchestrator thread. Every decision is a pure function of
// the mission files; the small I/O layer at the end reads the files, calls them and writes the
// result. Agents never set a feature's status: only code here does.
//
// The loader keeps an imported module by its address, so the workflow imports this file with a
// version query (`./lib/mission-v1.ts?v=1`). Raise the number in every importer when this file
// changes; the server then loads the new copy without a restart.
import { execFileSync, spawn } from "node:child_process";
import { createHash, randomBytes } from "node:crypto";
import {
  existsSync,
  mkdirSync,
  statSync,
  readdirSync,
  readFileSync,
  realpathSync,
  renameSync,
  rmSync,
  writeFileSync,
} from "node:fs";
import { homedir, tmpdir } from "node:os";
import { basename, dirname, isAbsolute, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

export const SCRUTINY = "scrutiny-validator";
export const USER_TESTING = "user-testing-validator";
export const VALIDATOR_SKILLS: ReadonlyArray<string> = [SCRUTINY, USER_TESTING];
export const WORKER_BASE_REF = "worker-base.md";

/** Folder holding the missions skill's internal role guides (worker-base, validators, helpers). */
export const missionsReferencesDir = (): string => {
  const adjacent = resolve(dirname(fileURLToPath(import.meta.url)), "..", "..", "references");
  if (existsSync(join(adjacent, WORKER_BASE_REF))) return adjacent;
  const agentHome = process.env.AGENT_HOME?.trim() || join(homedir(), ".agents");
  return join(agentHome, "skills", "missions", "references");
};
export const STATUSES = ["pending", "in_progress", "completed", "cancelled"] as const;
export type Status = (typeof STATUSES)[number];

export const DEFAULTS = {
  maxAttempts: 3,
  reviewersPerMilestone: 1,
  testersPerMilestone: 1,
  skipScrutiny: false,
  skipUserTesting: false,
  agentTimeout: "4 hours",
};

export interface ModelSelection {
  readonly instanceId: string;
  readonly model: string;
  readonly options?: ReadonlyArray<{ readonly id: string; readonly value: string | boolean }>;
}

export interface MissionInput {
  readonly missionDir: string;
  readonly repository: string;
  readonly baseRef: string;
  readonly orchestratorThread: string;
  readonly workerModel: ModelSelection;
  readonly validatorModel: ModelSelection;
  /** The one model for scrutiny reviewers and flow testers. */
  readonly helperModel: ModelSelection;
  readonly reviewersPerMilestone?: number | undefined;
  readonly testersPerMilestone?: number | undefined;
  readonly maxAttempts?: number | undefined;
  readonly skipScrutiny?: boolean | undefined;
  readonly skipUserTesting?: boolean | undefined;
  readonly agentTimeout?: string | undefined;
}

export interface MissionConfig {
  readonly missionDir: string;
  readonly repository: string;
  readonly baseRef: string;
  readonly orchestratorThread: string;
  readonly workerModel: ModelSelection;
  readonly validatorModel: ModelSelection;
  readonly helperModel: ModelSelection;
  readonly reviewersPerMilestone: number;
  readonly testersPerMilestone: number;
  readonly maxAttempts: number;
  readonly skipScrutiny: boolean;
  readonly skipUserTesting: boolean;
  readonly agentTimeout: string;
}

export interface Feature {
  readonly id: string;
  readonly description: string;
  readonly skillName: string;
  readonly milestone: string;
  readonly preconditions: unknown;
  readonly expectedBehavior: unknown;
  readonly fulfills: ReadonlyArray<string>;
  readonly status: Status;
  readonly attempts?: number;
  /** The mission's README operation. Completion needs it completed, or a waiver in promise.md. */
  readonly readme?: boolean;
  readonly [key: string]: unknown;
}

export interface Issue {
  readonly severity: string;
  readonly description: string;
  readonly suggestedFix?: string;
  readonly source?: "runner";
}

/** What a worker or validator returns, as the spec's Handoff type. */
export interface AgentHandoff {
  readonly successState: "success" | "partial" | "failure";
  readonly returnToOrchestrator: boolean;
  readonly validatorsPassed: boolean;
  readonly commitId?: string | null | undefined;
  readonly repoPath?: string | null | undefined;
  readonly handoff: {
    readonly salientSummary: string;
    readonly whatWasImplemented: string;
    readonly whatWasLeftUndone: string;
    readonly verification: unknown;
    readonly tests: unknown;
    readonly discoveredIssues: ReadonlyArray<Issue>;
    readonly skillFeedback: unknown;
  };
}

export type AgentResult =
  | { readonly outcome: "done"; readonly value: AgentHandoff }
  | { readonly outcome: "failed"; readonly reason: string };

/**
 * The mission worktree as saved. Its path is local to one machine and runner-state.json is
 * committed with the mission records, so `git worktree list` gives the path from the branch.
 */
export interface Worktree {
  readonly branch: string;
  readonly head: string;
  readonly baseRef: string;
  /** False when setup failed: the next round runs setup again in the same worktree. */
  readonly ready: boolean;
  readonly setup: string;
  readonly preparedAt: string;
}

export interface Decision {
  readonly handback: boolean;
  readonly reasons: ReadonlyArray<string>;
  readonly featureId: string;
  readonly number: number;
  readonly handoffPath: string;
  readonly completed: boolean;
  readonly attempts: number;
  /** The handoff items the orchestrator must deal with before `continue`. */
  readonly items: ReadonlyArray<string>;
}

export interface RunnerState {
  readonly version: 1;
  readonly worktree: Worktree | null;
  /** Milestones whose validators were added, with the features added. Each milestone once. */
  readonly injected: ReadonlyArray<{
    readonly milestone: string;
    readonly validators: ReadonlyArray<{ readonly id: string; readonly skillName: string }>;
  }>;
  /** Milestones whose validators all finished. They take no new pending features. */
  readonly validated: ReadonlyArray<string>;
  /** The feature a session is running for, with features.json as the runner wrote it. */
  readonly active: {
    readonly featureId: string;
    readonly number: number;
    readonly snapshot: string;
    /** The run and agent step that run the session, to find its thread from another run. */
    readonly runId?: string;
    readonly step?: string;
  } | null;
  /**
   * The thread of the latest session whose result was applied, until the runner has seen that
   * thread's turn end: a session can fail or time out while its worker is still at work.
   */
  readonly lastSession: {
    readonly threadId: string;
    readonly featureId: string;
    readonly number: number;
  } | null;
  /** The last handback about a handoff, until features.json changes or `dismissed` covers it. */
  readonly unresolved: {
    readonly featureId: string;
    readonly handoffPath: string;
    readonly featuresHash: string;
    readonly items: ReadonlyArray<string>;
  } | null;
  readonly last: Decision | null;
  /** A features.json write in flight: finished by `recover` if a step stopped half way. */
  readonly intent: { readonly fromHash: string | null; readonly text: string } | null;
  /** Notifications already delivered to the orchestrator thread, by notification id. */
  readonly notified: ReadonlyArray<string>;
  /** For each completed feature, the handoff of the session that completed it. */
  readonly accepted: Readonly<Record<string, string>>;
  /** The features of each validated milestone when it closed. Nothing else may join it. */
  readonly closed: Readonly<Record<string, ReadonlyArray<string>>>;
  /**
   * Retry decisions already used: `<handoff path>#<hash of the reason>` to the dispatch (run and
   * round) that used it. A replay of that dispatch reuses it; any other dispatch needs a new one.
   */
  readonly retriesUsed: Readonly<Record<string, string>>;
  /** Recovery warnings the orchestrator has not yet answered with `continue`. */
  readonly warnings: ReadonlyArray<string>;
}

export const emptyState = (): RunnerState => ({
  version: 1,
  worktree: null,
  injected: [],
  validated: [],
  active: null,
  unresolved: null,
  last: null,
  intent: null,
  notified: [],
  accepted: {},
  closed: {},
  retriesUsed: {},
  warnings: [],
  lastSession: null,
});

export const hash = (text: string): string => createHash("sha256").update(text).digest("hex");

const sameModel = (a: ModelSelection, b: ModelSelection) => a.model.trim() === b.model.trim();

const DURATION = /^\d+(?:\.\d+)?\s*(?:millis|milliseconds?|seconds?|minutes?|hours?|days?|weeks?)$/;

/** The input with the spec's defaults filled in. */
export const withDefaults = (input: MissionInput): MissionConfig => ({
  missionDir: input.missionDir,
  repository: input.repository,
  baseRef: input.baseRef,
  orchestratorThread: input.orchestratorThread,
  workerModel: input.workerModel,
  validatorModel: input.validatorModel,
  helperModel: input.helperModel,
  reviewersPerMilestone: input.reviewersPerMilestone ?? DEFAULTS.reviewersPerMilestone,
  testersPerMilestone: input.testersPerMilestone ?? DEFAULTS.testersPerMilestone,
  maxAttempts: input.maxAttempts ?? DEFAULTS.maxAttempts,
  skipScrutiny: input.skipScrutiny ?? DEFAULTS.skipScrutiny,
  skipUserTesting: input.skipUserTesting ?? DEFAULTS.skipUserTesting,
  agentTimeout: input.agentTimeout ?? DEFAULTS.agentTimeout,
});

/** Problems that reject a run at start. Validators and their helpers must not use the workers' model. */
export const inputProblems = (config: MissionConfig): Array<string> => {
  const problems: Array<string> = [];
  if (!isAbsolute(config.missionDir))
    problems.push(`missionDir must be an absolute path, got ${JSON.stringify(config.missionDir)}`);
  if (!isAbsolute(config.repository))
    problems.push(`repository must be an absolute path, got ${JSON.stringify(config.repository)}`);
  if (config.baseRef.trim() === "") problems.push("baseRef is empty");
  if (config.orchestratorThread.trim() === "") problems.push("orchestratorThread is empty");
  for (const [name, model] of [
    ["workerModel", config.workerModel],
    ["validatorModel", config.validatorModel],
    ["helperModel", config.helperModel],
  ] as const) {
    if (model.instanceId.trim() === "" || model.model.trim() === "")
      problems.push(`${name} needs an instanceId and a model`);
  }
  if (sameModel(config.workerModel, config.validatorModel)) {
    problems.push(
      `validatorModel must differ from workerModel; both use ${config.workerModel.model.trim()}. Resolve separate implementation and review-recall selections`,
    );
  }
  if (sameModel(config.workerModel, config.helperModel)) {
    problems.push(
      `helperModel must differ from workerModel; both use ${config.workerModel.model.trim()}. Resolve the review role with the review pairing rule`,
    );
  }
  for (const name of ["maxAttempts", "reviewersPerMilestone", "testersPerMilestone"] as const) {
    if (!Number.isInteger(config[name]) || config[name] < 1)
      problems.push(`${name} must be a whole number of at least 1, got ${config[name]}`);
  }
  if (!DURATION.test(config.agentTimeout.trim())) {
    problems.push(
      `agentTimeout must be a duration such as "4 hours", got ${JSON.stringify(config.agentTimeout)}`,
    );
  }
  return problems;
};

const isStrings = (value: unknown): value is Array<string> =>
  Array.isArray(value) && value.every((item) => typeof item === "string");

export interface ParsedFeatures {
  readonly root: Record<string, unknown>;
  readonly features: Array<Feature>;
  readonly problems: Array<string>;
}

/** features.json read and checked: `{ "features": [Feature, ...] }` with unique IDs. */
export const parseFeatures = (text: string | null): ParsedFeatures => {
  if (text === null) return { root: {}, features: [], problems: ["features.json is missing"] };
  let data: unknown;
  try {
    data = JSON.parse(text);
  } catch (error) {
    return {
      root: {},
      features: [],
      problems: [`features.json does not parse: ${(error as Error).message}`],
    };
  }
  if (
    typeof data !== "object" ||
    data === null ||
    !Array.isArray((data as { features?: unknown }).features)
  ) {
    return {
      root: {},
      features: [],
      problems: ['features.json must be an object with a "features" array'],
    };
  }
  const root = data as Record<string, unknown>;
  const problems: Array<string> = [];
  const seen = new Set<string>();
  const features = (root.features as Array<unknown>).map((raw, index) => {
    const feature = (typeof raw === "object" && raw !== null ? raw : {}) as Record<string, unknown>;
    const where =
      typeof feature.id === "string" && feature.id !== ""
        ? `feature ${feature.id}`
        : `feature ${index + 1}`;
    if (typeof raw !== "object" || raw === null || Array.isArray(raw))
      problems.push(`${where} is not an object`);
    for (const key of ["id", "skillName", "milestone"]) {
      if (typeof feature[key] !== "string" || (feature[key] as string).trim() === "")
        problems.push(`${where}: ${key} must be a non-empty string`);
    }
    if (typeof feature.description !== "string")
      problems.push(`${where}: description must be a string`);
    for (const key of ["preconditions", "expectedBehavior"]) {
      if (!(typeof feature[key] === "string" || isStrings(feature[key])))
        problems.push(`${where}: ${key} must be a string or a list of strings`);
    }
    if (!isStrings(feature.fulfills))
      problems.push(`${where}: fulfills must be a list of assertion IDs`);
    if (!STATUSES.includes(feature.status as Status)) {
      problems.push(
        `${where}: status must be one of ${STATUSES.join(", ")}, got ${JSON.stringify(feature.status)}`,
      );
    }
    const attempts = feature.attempts;
    if (attempts !== undefined && !(Number.isInteger(attempts) && (attempts as number) >= 0)) {
      problems.push(`${where}: attempts must be a whole number`);
    }
    if (feature.readme !== undefined && typeof feature.readme !== "boolean")
      problems.push(`${where}: readme must be true or false`);
    if (typeof feature.id === "string") {
      if (seen.has(feature.id)) problems.push(`feature ID ${feature.id} is used more than once`);
      seen.add(feature.id);
    }
    return feature as unknown as Feature;
  });
  return { root, features: problems.length > 0 ? [] : features, problems };
};

/** features.json text for these features, keeping any other top-level keys. */
export const featuresText = (
  root: Record<string, unknown>,
  features: ReadonlyArray<Feature>,
): string => `${JSON.stringify({ ...root, features }, null, 2)}\n`;

const ASSERTION = /\bVAL(?:-[A-Z0-9]+)*-\d+\b/g;

/** Assertion IDs in validation-contract.md, such as VAL-AUTH-001, in order of first mention. */
export const contractIds = (text: string): Array<string> => [
  ...new Set(text.match(ASSERTION) ?? []),
];

export const isValidator = (feature: Pick<Feature, "skillName">): boolean =>
  VALIDATOR_SKILLS.includes(feature.skillName);

/** Each skillName must be a mission skill (skills/<name>/SKILL.md) or one of the two validators. */
export const skillProblems = (
  features: ReadonlyArray<Feature>,
  missionSkills: ReadonlyArray<string>,
): Array<string> => {
  const known = new Set([...missionSkills, ...VALIDATOR_SKILLS]);
  return features
    .filter((feature) => !known.has(feature.skillName))
    .map(
      (feature) =>
        `feature ${feature.id} uses skill ${feature.skillName}, which has no skills/${feature.skillName}/SKILL.md in the mission folder`,
    );
};

/** Every contract assertion is in exactly one feature's fulfills, and every fulfills ID is in the contract. */
export const coverageProblems = (
  features: ReadonlyArray<Feature>,
  ids: ReadonlyArray<string>,
): Array<string> => {
  const problems: Array<string> = [];
  if (ids.length === 0)
    problems.push("validation-contract.md names no assertion IDs such as VAL-AUTH-001");
  const contract = new Set(ids);
  const owners = new Map<string, Array<string>>();
  for (const feature of features) {
    for (const id of new Set(feature.fulfills)) {
      if (!contract.has(id))
        problems.push(
          `feature ${feature.id} fulfills ${id}, which is not in validation-contract.md`,
        );
      owners.set(id, [...(owners.get(id) ?? []), feature.id]);
    }
  }
  for (const id of ids) {
    const owner = owners.get(id) ?? [];
    if (owner.length === 0) problems.push(`${id} is in no feature's fulfills`);
    if (owner.length > 1)
      problems.push(`${id} is in the fulfills of more than one feature: ${owner.join(", ")}`);
  }
  return problems;
};

/** Validator features are the runner's: none added by hand, none removed or changed. */
export const validatorProblems = (
  features: ReadonlyArray<Feature>,
  state: RunnerState,
): Array<string> => {
  const recorded = new Map(
    state.injected.flatMap((entry) =>
      entry.validators.map((v) => [v.id, { ...v, milestone: entry.milestone }] as const),
    ),
  );
  const problems: Array<string> = [];
  for (const feature of features) {
    const record = recorded.get(feature.id);
    if (record === undefined) {
      if (isValidator(feature)) {
        problems.push(
          `feature ${feature.id} uses ${feature.skillName} but was added by hand; the runner adds validators once per milestone, so remove it`,
        );
      }
    } else if (record.skillName !== feature.skillName || record.milestone !== feature.milestone) {
      problems.push(
        `validator feature ${feature.id} must keep skillName ${record.skillName} and milestone ${record.milestone}`,
      );
    }
  }
  const ids = new Set(features.map((feature) => feature.id));
  for (const [id, record] of recorded) {
    if (!ids.has(id))
      problems.push(
        `validator feature ${id} for milestone ${record.milestone} was removed from features.json`,
      );
  }
  return problems;
};

/**
 * A validated milestone is closed to additions: no feature may join it after its validators
 * passed, whatever its status. Milestones validated before their features were recorded fall back
 * to refusing pending features.
 */
export const validatedMilestoneProblems = (
  features: ReadonlyArray<Feature>,
  state: RunnerState,
): Array<string> => {
  const validated = new Set(state.validated);
  return features
    .filter((feature) => {
      if (!validated.has(feature.milestone)) return false;
      const members = state.closed[feature.milestone];
      return members === undefined ? feature.status === "pending" : !members.includes(feature.id);
    })
    .map(
      (feature) =>
        `feature ${feature.id} joined milestone ${feature.milestone} after it was validated; a validated milestone is closed to additions, so move the work to a follow-up milestone, which gets its own validators`,
    );
};

const done = (feature: Feature) => feature.status === "completed" || feature.status === "cancelled";

/** Milestones in the order their first implementation feature appears. */
export const milestones = (features: ReadonlyArray<Feature>): Array<string> => [
  ...new Set(
    features.filter((feature) => !isValidator(feature)).map((feature) => feature.milestone),
  ),
];

const slug = (text: string) =>
  text
    .toLowerCase()
    .replace(/[^a-z0-9]+/g, "-")
    .replace(/^-+|-+$/g, "") || "milestone";

const validatorFeature = (skillName: string, milestone: string, taken: Set<string>): Feature => {
  const base = `${skillName}-${slug(milestone)}`;
  let id = base;
  for (let n = 2; taken.has(id); n++) id = `${base}-${n}`;
  taken.add(id);
  const scrutiny = skillName === SCRUTINY;
  return {
    id,
    description: scrutiny
      ? `Scrutiny validation for milestone ${milestone}: run the programmatic validators and review every completed feature of the milestone.`
      : `User testing validation for milestone ${milestone}: test the assertions its features fulfill and record each result in validation-state.json.`,
    skillName,
    milestone,
    preconditions: [
      `Every implementation feature of milestone ${milestone} is completed or cancelled.`,
    ],
    expectedBehavior: [
      scrutiny
        ? `Tests, type checks and lint pass, and the review report is in validation/${milestone}/scrutiny/.`
        : `Every assertion of milestone ${milestone} has a status in validation-state.json, and the report is in validation/${milestone}/user-testing/.`,
    ],
    fulfills: [],
    status: "pending",
  };
};

/**
 * Adds the validators of every milestone whose implementation features are all completed or
 * cancelled and that never had them: scrutiny, then user testing, at the top of the list. Skipped
 * validators are left out; a milestone with both skipped is recorded with none.
 */
export const injectValidators = (
  features: ReadonlyArray<Feature>,
  state: RunnerState,
  skip: { readonly skipScrutiny: boolean; readonly skipUserTesting: boolean },
): { features: Array<Feature>; state: RunnerState; added: Array<string> } => {
  const had = new Set(state.injected.map((entry) => entry.milestone));
  const taken = new Set(features.map((feature) => feature.id));
  const top: Array<Feature> = [];
  const records: Array<RunnerState["injected"][number]> = [];
  for (const milestone of milestones(features)) {
    if (had.has(milestone)) continue;
    const work = features.filter(
      (feature) => !isValidator(feature) && feature.milestone === milestone,
    );
    if (!work.every(done)) continue;
    const skills = [
      ...(skip.skipScrutiny ? [] : [SCRUTINY]),
      ...(skip.skipUserTesting ? [] : [USER_TESTING]),
    ];
    const added = skills.map((skill) => validatorFeature(skill, milestone, taken));
    top.push(...added);
    records.push({
      milestone,
      validators: added.map((feature) => ({ id: feature.id, skillName: feature.skillName })),
    });
  }
  return {
    features: [...top, ...features],
    state: { ...state, injected: [...state.injected, ...records] },
    added: top.map((feature) => feature.id),
  };
};

/** Whether an implementation feature of the milestone is still pending or in progress. */
const hasOpenWork = (features: ReadonlyArray<Feature>, milestone: string) =>
  features.some(
    (feature) => !isValidator(feature) && feature.milestone === milestone && !done(feature),
  );

/**
 * Records as validated every milestone whose added validators are all completed or cancelled and
 * whose implementation features are all done.
 */
export const markValidated = (
  features: ReadonlyArray<Feature>,
  state: RunnerState,
): RunnerState => {
  const byId = new Map(features.map((feature) => [feature.id, feature]));
  const validated = [...state.validated];
  for (const entry of state.injected) {
    if (validated.includes(entry.milestone)) continue;
    if (hasOpenWork(features, entry.milestone)) continue;
    const finished = entry.validators.every((v) => {
      const feature = byId.get(v.id);
      return feature !== undefined && done(feature);
    });
    if (finished) validated.push(entry.milestone);
  }
  if (validated.length === state.validated.length) return state;
  const closed = { ...state.closed };
  for (const milestone of validated) {
    if (closed[milestone] === undefined && !state.validated.includes(milestone)) {
      closed[milestone] = features
        .filter((feature) => feature.milestone === milestone)
        .map((feature) => feature.id);
    }
  }
  return { ...state, validated, closed };
};

/**
 * New implementation work in a milestone whose validators were added but did not all pass yet:
 * a validator that already completed no longer covers the milestone, so it goes back to pending.
 * The milestone's validators move to the top again, scrutiny first, and wait for that work.
 */
export const repend = (
  features: ReadonlyArray<Feature>,
  state: RunnerState,
): { features: Array<Feature>; repended: Array<string> } => {
  const closed = new Set(state.validated);
  const repended: Array<string> = [];
  const lifted: Array<Feature> = [];
  let rest = [...features];
  for (const entry of state.injected) {
    if (closed.has(entry.milestone) || !hasOpenWork(features, entry.milestone)) continue;
    const ids = entry.validators.map((v) => v.id);
    const stale = rest.filter(
      (feature) => ids.includes(feature.id) && feature.status === "completed",
    );
    if (stale.length === 0) continue;
    repended.push(...stale.map((feature) => feature.id));
    for (const id of ids) {
      const feature = rest.find((candidate) => candidate.id === id);
      if (feature === undefined) continue;
      lifted.push(feature.status === "completed" ? { ...feature, status: "pending" } : feature);
    }
    rest = rest.filter((feature) => !ids.includes(feature.id));
  }
  return repended.length === 0
    ? { features: [...features], repended }
    : { features: [...lifted, ...rest], repended };
};

/** A feature left in_progress by an earlier run goes back to pending and starts from scratch. */
export const resetInProgress = (
  features: ReadonlyArray<Feature>,
): { features: Array<Feature>; reset: Array<string> } => {
  const reset = features
    .filter((feature) => feature.status === "in_progress")
    .map((feature) => feature.id);
  return {
    features: features.map((feature) =>
      feature.status === "in_progress" ? { ...feature, status: "pending" } : feature,
    ),
    reset,
  };
};

/**
 * The first pending feature, skipping a validator while implementation work in its milestone is
 * still open: validation runs only on a finished milestone.
 */
export const nextFeature = (features: ReadonlyArray<Feature>): Feature | undefined =>
  features.find(
    (feature) =>
      feature.status === "pending" &&
      !(isValidator(feature) && hasOpenWork(features, feature.milestone)),
  );

/** The orchestrator's recorded reason to try once more, from the latest handoff file, or null. */
export const retryReason = (latestHandoffText: string | null): string | null => {
  if (latestHandoffText === null) return null;
  try {
    const retry = (JSON.parse(latestHandoffText) as { retry?: { reason?: unknown } }).retry;
    return typeof retry?.reason === "string" && retry.reason.trim() !== "" ? retry.reason : null;
  } catch {
    return null;
  }
};

const withStatus = (features: ReadonlyArray<Feature>, id: string, status: Status) =>
  features.map((feature) => (feature.id === id ? { ...feature, status } : feature));

/** The session numbers of a feature's saved handoffs, from the file names in handoffs/, ascending. */
export const handoffNumbers = (names: ReadonlyArray<string>, featureId: string): Array<number> => {
  const prefix = `${featureId}-`;
  return names
    .filter((name) => name.startsWith(prefix) && name.endsWith(".json"))
    .map((name) => name.slice(prefix.length, -".json".length))
    .filter((rest) => /^\d+$/.test(rest))
    .map(Number)
    .sort((a, b) => a - b);
};

/** The next free handoff number for a feature. */
export const handoffNumber = (names: ReadonlyArray<string>, featureId: string): number => {
  const used = handoffNumbers(names, featureId);
  return used.length === 0 ? 1 : used.at(-1)! + 1;
};

export const handoffFile = (featureId: string, number: number) =>
  `handoffs/${featureId}-${number}.json`;

/** Where scrutiny's feature reviewers write their reports, relative to the mission folder. */
export const reviewsDir = (milestone: string) => `validation/${milestone}/scrutiny/reviews`;

/**
 * Why a feature's review report does not count, or null when it does: it must be a JSON object
 * whose `featureId` is the feature and whose `handoffPath` names the handoff that completed it.
 */
export const reviewReportProblem = (
  featureId: string,
  text: string | null,
  acceptedHandoff: string | null,
  /** The `commitId` of the accepted handoff, or null when it names none. */
  acceptedCommit: string | null = null,
): string | null => {
  if (text === null) return `${featureId}.json is missing or not a file`;
  let report: unknown;
  try {
    report = JSON.parse(text);
  } catch {
    return `${featureId}.json is not valid JSON`;
  }
  if (typeof report !== "object" || report === null || Array.isArray(report))
    return `${featureId}.json is not a JSON object`;
  const fields = report as Record<string, unknown>;
  const { featureId: named, handoffPath } = fields;
  if (named !== featureId) return `${featureId}.json names feature ${JSON.stringify(named)}`;
  if (acceptedHandoff !== null) {
    const names =
      typeof handoffPath === "string" &&
      (handoffPath === acceptedHandoff || handoffPath.endsWith(`/${acceptedHandoff}`));
    if (!names)
      return `${featureId}.json does not name the accepted handoff ${acceptedHandoff} in handoffPath`;
  }
  // The verdict and review fields of the report format in feature-reviewer.md.
  const filled = (value: unknown) => typeof value === "string" && value.trim() !== "";
  const review = fields.codeReview as Record<string, unknown> | null | undefined;
  const missing = [
    ...(fields.status === "pass" || fields.status === "fail" ? [] : ['status ("pass" or "fail")']),
    ...(filled(fields.reviewedAt) ? [] : ["reviewedAt"]),
    // The diff can be skipped only when the accepted handoff names no commit.
    ...(fields.diffReviewed === true || (acceptedCommit === null && fields.diffReviewed === false)
      ? []
      : [acceptedCommit === null ? "diffReviewed" : `diffReviewed: true (the handoff names commit ${acceptedCommit})`]),
    ...(fields.transcriptSkeletonReviewed === true ? [] : ["transcriptSkeletonReviewed: true"]),
    ...(typeof review === "object" && review !== null && filled(review.summary) ? [] : ["codeReview.summary"]),
    ...(typeof review === "object" && review !== null && Array.isArray(review.issues) ? [] : ["codeReview.issues"]),
    ...(Array.isArray(fields.sharedStateObservations) ? [] : ["sharedStateObservations"]),
    ...(filled(fields.summary) ? [] : ["summary"]),
  ];
  return missing.length === 0 ? null : `${featureId}.json lacks ${missing.join(", ")}`;
};

/** The features scrutiny must review: the milestone's completed implementation features. */
export const expectedReviews = (features: ReadonlyArray<Feature>, milestone: string) =>
  features
    .filter(
      (feature) =>
        !isValidator(feature) && feature.milestone === milestone && feature.status === "completed",
    )
    .map((feature) => feature.id);

/** The handoff items the orchestrator must act on or dismiss. Without any, the outcome itself. */
export const actionableItems = (handoff: AgentHandoff): Array<string> => {
  const items = handoff.handoff.discoveredIssues.map((_, index) => `discoveredIssues[${index}]`);
  if (handoff.handoff.whatWasLeftUndone.trim() !== "") items.push("whatWasLeftUndone");
  return items.length > 0 ? items : ["outcome"];
};

const runnerIssue = (description: string): Issue => ({
  severity: "blocking",
  description,
  source: "runner",
});

const couldNotRun = (reason: string): AgentHandoff => ({
  successState: "failure",
  returnToOrchestrator: true,
  validatorsPassed: false,
  handoff: {
    salientSummary: `The agent could not run: ${reason}`,
    whatWasImplemented: "",
    whatWasLeftUndone: "",
    verification: { commandsRun: [], interactiveChecks: [] },
    tests: { added: [], coverage: "" },
    discoveredIssues: [],
    skillFeedback: { followedProcedure: false, deviations: [], suggestedChanges: [] },
  },
});

/**
 * Why the run must hand back after this session. Empty means start the next round. `handoff` is
 * what the agent returned, without the runner's issues, which come in `runnerIssues`.
 */
export const handbackReasons = (input: {
  readonly handoff: AgentHandoff | null;
  readonly couldNotRun: string | null;
  readonly runnerIssues: ReadonlyArray<Issue>;
  readonly completed: boolean;
  readonly attempts: number;
  readonly maxAttempts: number;
  readonly featureId: string;
}): Array<string> => {
  const reasons: Array<string> = [];
  if (input.couldNotRun !== null) reasons.push(`the agent could not run: ${input.couldNotRun}`);
  for (const issue of input.runnerIssues) reasons.push(`runner: ${issue.description}`);
  const handoff = input.handoff;
  if (handoff !== null) {
    const own = handoff.handoff.discoveredIssues.length;
    if (own > 0) reasons.push(`the handoff lists ${own} discovered issue${own === 1 ? "" : "s"}`);
    if (handoff.handoff.whatWasLeftUndone.trim() !== "")
      reasons.push("the handoff says work was left undone");
    if (handoff.returnToOrchestrator) reasons.push("the agent asked to return to the orchestrator");
    if (handoff.successState !== "success")
      reasons.push(`the feature did not succeed (successState ${handoff.successState})`);
  }
  if (!input.completed && input.attempts >= input.maxAttempts) {
    reasons.push(
      `feature ${input.featureId} reached maxAttempts (${input.attempts} of ${input.maxAttempts})`,
    );
  }
  return reasons;
};

export interface Applied {
  readonly featuresText: string;
  readonly handoff: Record<string, unknown>;
  readonly state: RunnerState;
  readonly decision: Decision;
}

/**
 * Applies one session's result. The features come from the copy the runner wrote before the
 * session, so a change the agent made to features.json is undone and reported. Success with
 * validatorsPassed, an existing commit, nothing left undone and no tampering completes the feature
 * and moves it to the bottom; anything else puts it back to pending and counts the attempt.
 */
export const applyResult = (input: {
  readonly state: RunnerState;
  readonly currentFeaturesText: string | null;
  readonly result: AgentResult;
  /** Whether commitId exists in the worktree; null when no commitId was given. */
  readonly commitExists: boolean | null;
  readonly maxAttempts: number;
  readonly now: string;
  /** The T3 Code thread the session ran in, when it started. */
  readonly workerThread?: string | null;
  /**
   * For scrutiny: each expected feature's review report text, or null when the report is missing
   * or not a regular file.
   */
  readonly reviewReports?: Readonly<Record<string, string | null>>;
  /** For scrutiny: the commit each feature's accepted handoff names, or null. */
  readonly acceptedCommits?: Readonly<Record<string, string | null>>;
}): Applied => {
  const active = input.state.active;
  if (active === null)
    throw new Error("runner-state.json has no active feature to apply a result to");
  const parsed = parseFeatures(active.snapshot);
  if (parsed.problems.length > 0)
    throw new Error(`the saved features.json copy is invalid: ${parsed.problems.join("; ")}`);
  const feature = parsed.features.find((candidate) => candidate.id === active.featureId);
  if (feature === undefined)
    throw new Error(`feature ${active.featureId} is not in the saved features.json copy`);

  const ranAgent = input.result.outcome === "done";
  const agentHandoff =
    input.result.outcome === "done" ? input.result.value : couldNotRun(input.result.reason);
  const runnerIssues: Array<Issue> = [];
  const tampered =
    input.currentFeaturesText === null || hash(input.currentFeaturesText) !== hash(active.snapshot);
  if (tampered)
    runnerIssues.push(
      runnerIssue(
        "The agent changed features.json; the runner restored the copy from before the session.",
      ),
    );
  if (input.commitExists === false)
    runnerIssues.push(
      runnerIssue(`commitId ${agentHandoff.commitId} does not exist in the mission worktree.`),
    );
  if (ranAgent && agentHandoff.successState === "success" && !agentHandoff.validatorsPassed) {
    runnerIssues.push(
      runnerIssue(
        'successState is "success" but validatorsPassed is false, so the runner does not accept it.',
      ),
    );
  }
  if (ranAgent && agentHandoff.successState === "success" && feature.skillName === SCRUTINY) {
    const problems = expectedReviews(parsed.features, feature.milestone).flatMap((id) => {
      const problem = reviewReportProblem(
        id,
        input.reviewReports?.[id] ?? null,
        input.state.accepted[id] ?? null,
        input.acceptedCommits?.[id] ?? null,
      );
      return problem === null ? [] : [problem];
    });
    if (problems.length > 0) {
      runnerIssues.push(
        runnerIssue(
          `scrutiny passed without a usable review report in ${reviewsDir(feature.milestone)}: ${problems.join("; ")}.`,
        ),
      );
    }
  }
  const couldNot = input.result.outcome === "failed" ? input.result.reason : null;
  const saved =
    couldNot === null
      ? runnerIssues
      : [runnerIssue(`The agent could not run: ${couldNot}`), ...runnerIssues];
  const handoff: AgentHandoff = {
    ...agentHandoff,
    handoff: {
      ...agentHandoff.handoff,
      discoveredIssues: [...agentHandoff.handoff.discoveredIssues, ...saved],
    },
  };
  // Any runner issue (tampering, a missing commit, missing review reports) keeps it pending.
  const completed =
    ranAgent &&
    handoff.successState === "success" &&
    handoff.validatorsPassed &&
    runnerIssues.length === 0 &&
    handoff.handoff.whatWasLeftUndone.trim() === "";

  const attempts = (feature.attempts ?? 0) + (completed ? 0 : 1);
  const rest = parsed.features.filter((candidate) => candidate.id !== feature.id);
  const features = completed
    ? [...rest, { ...feature, status: "completed" as const }]
    : parsed.features.map((candidate) =>
        candidate.id === feature.id
          ? { ...candidate, status: "pending" as const, attempts }
          : candidate,
      );
  const text = featuresText(parsed.root, features);
  const reasons = handbackReasons({
    handoff: ranAgent ? agentHandoff : null,
    couldNotRun: couldNot,
    runnerIssues,
    completed,
    attempts,
    maxAttempts: input.maxAttempts,
    featureId: feature.id,
  });
  const handoffPath = handoffFile(feature.id, active.number);
  const items = reasons.length > 0 ? actionableItems(handoff) : [];
  const decision: Decision = {
    handback: reasons.length > 0,
    reasons,
    featureId: feature.id,
    number: active.number,
    handoffPath,
    completed,
    attempts,
    items,
  };
  const state = markValidated(features, {
    ...input.state,
    active: null,
    last: decision,
    accepted: completed
      ? { ...input.state.accepted, [feature.id]: handoffPath }
      : input.state.accepted,
    lastSession:
      input.workerThread === undefined || input.workerThread === null
        ? null
        : { threadId: input.workerThread, featureId: feature.id, number: active.number },
    unresolved: decision.handback
      ? { featureId: feature.id, handoffPath, featuresHash: hash(text), items }
      : null,
  });
  return {
    featuresText: text,
    handoff: {
      featureId: feature.id,
      attempt: active.number,
      skillName: feature.skillName,
      milestone: feature.milestone,
      savedAt: input.now,
      agentRan: ranAgent,
      completed,
      workerThread: input.workerThread ?? null,
      ...handoff,
    },
    state,
    decision,
  };
};

/**
 * Problems that keep a handback open on `continue`: features.json must have changed since the
 * handoff, or the handoff file must give a `dismissed` reason for every actionable item.
 */
export const continueProblems = (
  unresolved: NonNullable<RunnerState["unresolved"]>,
  currentFeaturesText: string | null,
  handoffText: string | null,
): Array<string> => {
  if (currentFeaturesText !== null && hash(currentFeaturesText) !== unresolved.featuresHash)
    return [];
  const unchanged = `features.json has not changed since the handoff ${unresolved.handoffPath}`;
  if (handoffText === null) return [`${unchanged}, and the handoff file is missing`];
  let data: unknown;
  try {
    data = JSON.parse(handoffText);
  } catch (error) {
    return [`${unchanged}, and the handoff file does not parse: ${(error as Error).message}`];
  }
  const dismissed = (data as { dismissed?: unknown }).dismissed;
  if (!Array.isArray(dismissed))
    return [`${unchanged}, and the handoff file has no "dismissed" list`];
  const reasons = new Map<string, string>();
  for (const entry of dismissed) {
    if (
      typeof entry === "object" &&
      entry !== null &&
      typeof entry.item === "string" &&
      typeof entry.reason === "string"
    ) {
      if (entry.reason.trim() !== "") reasons.set(entry.item, entry.reason);
    }
  }
  const missing = unresolved.items.filter((item) => !reasons.has(item));
  return missing.length === 0
    ? []
    : [`${unchanged}, and its "dismissed" list gives no reason for: ${missing.join(", ")}`];
};

/** Problems that keep the mission from completing: every assertion must be `passed`. */
export const completionProblems = (
  validationStateText: string | null,
  ids: ReadonlyArray<string>,
): Array<string> => {
  if (validationStateText === null) return ["validation-state.json is missing"];
  let data: unknown;
  try {
    data = JSON.parse(validationStateText);
  } catch (error) {
    return [`validation-state.json does not parse: ${(error as Error).message}`];
  }
  const assertions = (data as { assertions?: unknown } | null)?.assertions;
  if (typeof assertions !== "object" || assertions === null || Array.isArray(assertions)) {
    return ['validation-state.json must be an object with an "assertions" object'];
  }
  const problems: Array<string> = [];
  for (const [id, entry] of Object.entries(assertions as Record<string, unknown>)) {
    const status = (entry as { status?: unknown } | null)?.status;
    if (status !== "passed")
      problems.push(`${id} is ${typeof status === "string" ? status : "without a status"}`);
  }
  for (const id of ids)
    if (!(id in (assertions as object)))
      problems.push(`${id} is missing from validation-state.json`);
  return problems;
};

/** A line in promise.md that records the user's decision to skip the README operation. */
export const README_WAIVER = /^README waived:[ \t]*\S/m;

/** Whether a file path from a commit is a README file, in any folder. */
export const isReadmePath = (path: string): boolean => /^readme(?:\.[^/]*)?$/i.test(basename(path));

/**
 * README gate: the mission completes only after a completed feature marked
 * `"readme": true` whose commit changed a README file, or with the user's waiver recorded in
 * promise.md. `readmeChanged` says, for each completed README feature, whether its accepted
 * commit changed a README file.
 */
export const readmeProblems = (
  features: ReadonlyArray<Feature>,
  promiseText: string | null,
  readmeChanged: Readonly<Record<string, boolean>>,
): Array<string> => {
  if (promiseText !== null && README_WAIVER.test(promiseText)) return [];
  const readme = features.filter((feature) => feature.readme === true);
  const completed = readme.filter((feature) => feature.status === "completed");
  if (completed.some((feature) => readmeChanged[feature.id] === true)) return [];
  const waiver =
    'or, if the user asked to skip it, record their words in promise.md as a line "README waived: <reason>"';
  if (completed.length > 0) {
    return [
      `the README feature ${completed.map((feature) => feature.id).join(", ")} is completed, but its commit changed no README file`,
      waiver,
    ];
  }
  return [
    readme.length > 0
      ? `the README feature ${readme.map((feature) => feature.id).join(", ")} is not completed`
      : 'no README operation: add a final feature with "readme": true that creates or updates README.md',
    waiver,
  ];
};

export interface Snapshot {
  readonly featuresText: string | null;
  readonly contractText: string | null;
  readonly validationStateText: string | null;
  readonly missionSkills: ReadonlyArray<string>;
  readonly handoffNames: ReadonlyArray<string>;
  readonly unresolvedHandoffText: string | null;
  /** Where the repository's worktree on the saved branch is now, or null when there is none. */
  readonly worktreePath: string | null;
  /** When there is none: the registered worktrees, or null when git cannot list them. */
  readonly registered?: ReadonlyArray<RegisteredWorktree> | null;
  /** For each feature whose latest handoff records a retry decision: that handoff and reason. */
  readonly retries: Readonly<Record<string, { readonly handoffPath: string; readonly reason: string }>>;
  /** For each completed README feature: whether its accepted commit changed a README file. */
  readonly readmeChanged: Readonly<Record<string, boolean>>;
  /** For each milestone, the text of each regular-file review report, by feature ID. */
  readonly reviewReports: Readonly<Record<string, Readonly<Record<string, string>>>>;
  /** For each feature with an accepted handoff, the commit that handoff names, or null. */
  readonly acceptedCommits?: Readonly<Record<string, string | null>>;
  /** promise.md in the ledger, or null when it is missing. */
  readonly promiseText: string | null;
  readonly state: RunnerState;
}

export type Plan =
  | {
      readonly kind: "handback";
      readonly about: "handoff" | "gates" | "worktree" | "completion" | "attempts" | "resume";
      readonly reasons: ReadonlyArray<string>;
      /** The handoff the handback is about, relative to the mission folder. */
      readonly handoffPath?: string;
      /** The handoff items still to deal with. */
      readonly items?: ReadonlyArray<string>;
    }
  | { readonly kind: "prepare"; readonly reuse: string | null }
  | {
      readonly kind: "run";
      readonly featureId: string;
      readonly number: number;
      readonly validator: boolean;
      readonly title: string;
      readonly brief: string;
      readonly worktreePath: string;
    }
  | { readonly kind: "complete" };

export interface Planned {
  readonly plan: Plan;
  readonly state: RunnerState;
  /** New features.json text, or null to leave it as it is. */
  readonly featuresText: string | null;
}

/**
 * The work item that holds the mission folder: two levels up from
 * `work/<id>/evidence/<YYYYMMDD>-mission/`, and one level up from the earlier `work/<id>/mission/`.
 */
const workItemDir = (missionDir: string): string => {
  const parent = dirname(missionDir.replace(/\/+$/, ""));
  return basename(parent) === "evidence" ? dirname(parent) : parent;
};

/**
 * The mission's ID, unique per mission folder: `<work-id>-<YYYYMMDD>` for
 * `work/<id>/evidence/<YYYYMMDD>-mission/`, the work item's name for the earlier
 * `work/<id>/mission/`, and the folder's own name elsewhere.
 */
export const missionId = (missionDir: string): string => {
  const trimmed = missionDir.replace(/\/+$/, "");
  const name = basename(trimmed);
  const work = basename(workItemDir(trimmed));
  if (basename(dirname(trimmed)) === "evidence") return `${work}-${name.replace(/-mission$/, "")}`;
  return name === "mission" ? work : name;
};

/** The ledger folder: the work item's `ledger/`, with promise.md and plan.md. */
export const ledgerDir = (missionDir: string): string => join(workItemDir(missionDir), "ledger");

const registeredText = (registered: ReadonlyArray<RegisteredWorktree> | null | undefined) =>
  registered == null
    ? "Git could not list the registered worktrees."
    : `Registered worktrees: ${registered
        .map(
          (entry, index) =>
            `${entry.path} (${entry.branch ?? "no branch"}${index === 0 ? ", main checkout" : ""})`,
        )
        .join("; ")}.`;

/**
 * One round's decision. In order: the open handback must be dealt with, features in_progress go
 * back to pending, the gates must pass, the worktree must be ready and registered, validators are
 * added for finished milestones (or sent back to pending when new work joined their milestone),
 * and the first pending feature starts unless it used its attempts. With none pending, completion.
 */
export const planRound = (
  snapshot: Snapshot,
  config: MissionConfig,
  /** The run and round planning this dispatch; a replay of the same round passes the same. */
  dispatch = "",
  /** The run and agent step that will run the session, recorded with the active session. */
  session: { readonly runId: string; readonly step: string } | null = null,
): Planned => {
  let state = snapshot.state;
  const keep = (plan: Plan): Planned => ({ plan, state, featuresText: null });
  if (state.unresolved !== null) {
    const open = continueProblems(
      state.unresolved,
      snapshot.featuresText,
      snapshot.unresolvedHandoffText,
    );
    if (open.length > 0) {
      return keep({
        kind: "handback",
        about: "handoff",
        reasons: open,
        handoffPath: state.unresolved.handoffPath,
        items: state.unresolved.items,
      });
    }
    state = { ...state, unresolved: null };
  }

  const parsed = parseFeatures(snapshot.featuresText);
  if (parsed.problems.length > 0)
    return keep({ kind: "handback", about: "gates", reasons: parsed.problems });
  const reset = resetInProgress(parsed.features);
  let features = reset.features;
  state = markValidated(features, { ...state, active: null });
  const write = (plan: Plan): Planned => {
    const text = featuresText(parsed.root, features);
    return { plan, state, featuresText: text === snapshot.featuresText ? null : text };
  };

  const ids = contractIds(snapshot.contractText ?? "");
  const gates = [
    ...(snapshot.contractText === null ? ["validation-contract.md is missing"] : []),
    ...skillProblems(features, snapshot.missionSkills),
    ...coverageProblems(features, snapshot.contractText === null ? [] : ids).filter(
      (problem) => snapshot.contractText !== null || !problem.startsWith("validation-contract.md"),
    ),
    ...validatorProblems(features, state),
    ...validatedMilestoneProblems(features, state),
  ];
  if (gates.length > 0) return write({ kind: "handback", about: "gates", reasons: gates });

  const worktree = state.worktree;
  if (worktree === null) return write({ kind: "prepare", reuse: null });
  const worktreePath = snapshot.worktreePath;
  if (worktreePath === null) {
    return write({
      kind: "handback",
      about: "worktree",
      reasons: [
        `no worktree of ${config.repository} is on the mission branch ${worktree.branch}; check that branch out again in the mission worktree. ${registeredText(snapshot.registered)}`,
      ],
    });
  }
  if (!worktree.ready) return write({ kind: "prepare", reuse: worktreePath });

  const injected = injectValidators(features, state, config);
  features = injected.features;
  state = injected.state;
  features = repend(features, state).features;
  state = markValidated(features, state);

  const next = nextFeature(features);
  if (next === undefined) {
    const open = [
      ...completionProblems(snapshot.validationStateText, ids),
      ...readmeProblems(features, snapshot.promiseText, snapshot.readmeChanged),
    ];
    return write(
      open.length > 0
        ? { kind: "handback", about: "completion", reasons: open }
        : { kind: "complete" },
    );
  }
  const used = next.attempts ?? 0;
  if (used >= config.maxAttempts) {
    const latest = handoffNumbers(snapshot.handoffNames, next.id).at(-1);
    const latestPath = latest === undefined ? "" : handoffFile(next.id, latest);
    const retry = snapshot.retries[next.id];
    const key =
      retry === undefined || retry.handoffPath !== latestPath
        ? null
        : `${retry.handoffPath}#${hash(retry.reason)}`;
    const usedBy = key === null ? undefined : state.retriesUsed[key];
    if (key === null || (usedBy !== undefined && usedBy !== dispatch)) {
      return write({
        kind: "handback",
        about: "attempts",
        reasons: [
          key === null
            ? `feature ${next.id} used ${used} of ${config.maxAttempts} attempts; the runner starts it again only after a recorded retry decision`
            : `feature ${next.id} used ${used} of ${config.maxAttempts} attempts, and the retry decision in ${latestPath} was already used by a session that ended without a handoff; record a new retry reason to try again`,
        ],
        handoffPath: latestPath,
        items: [],
      });
    }
    // The decision is used by this dispatch only.
    state = { ...state, retriesUsed: { ...state.retriesUsed, [key]: dispatch } };
  }
  features = withStatus(features, next.id, "in_progress");
  const snapshotText = featuresText(parsed.root, features);
  const number = handoffNumber(snapshot.handoffNames, next.id);
  state = {
    ...state,
    active: {
      featureId: next.id,
      number,
      snapshot: snapshotText,
      ...(session === null ? {} : { runId: session.runId, step: session.step }),
    },
  };
  const earlier = handoffNumbers(snapshot.handoffNames, next.id).map((n) =>
    handoffFile(next.id, n),
  );
  const reports = snapshot.reviewReports[next.milestone] ?? {};
  return write({
    kind: "run",
    featureId: next.id,
    number,
    validator: isValidator(next),
    title: `Mission ${missionId(config.missionDir)}: ${next.id} (${number})`,
    brief: sessionBrief({
      config,
      feature: { ...next, status: "in_progress" },
      number,
      worktree,
      worktreePath,
      earlier,
      reviews:
        next.skillName === SCRUTINY
          ? expectedReviews(features, next.milestone).map((featureId) => ({
              featureId,
              handoffPath: state.accepted[featureId] ?? null,
              problem: reviewReportProblem(
                featureId,
                reports[featureId] ?? null,
                state.accepted[featureId] ?? null,
                snapshot.acceptedCommits?.[featureId] ?? null,
              ),
            }))
          : [],
    }),
    worktreePath,
  });
};

const HANDOFF_RULES = `Submit the handoff once with t3_submit_output:
- successState: "success" only when the feature is complete, "partial" when some of it is done, "failure" otherwise.
- validatorsPassed: true only when the required checks ran and passed.
- commitId: the commit you made, when repository code changed. repoPath: leave it out.
- handoff.whatWasLeftUndone: empty only when the feature is truly complete.
- handoff.discoveredIssues: confirmed defects or blockers that need action. Put optional recommendations in salientSummary.
- returnToOrchestrator: true for every validator handoff and when a worker needs an orchestrator decision.`;

/** What a validator passes to delegate_task for every reviewer or flow tester. */
const helperSettings = (config: MissionConfig): string => {
  const { instanceId, model, options = [] } = config.helperModel;
  const target = {
    providerInstanceId: instanceId,
    model,
    options: Object.fromEntries(options.map((option) => [option.id, option.value])),
  };
  return `Validation settings for this run: reviewersPerMilestone ${config.reviewersPerMilestone}, testersPerMilestone ${config.testersPerMilestone}. Start every reviewer and flow tester with \`delegate_task\` and this exact \`target\`: ${JSON.stringify(target)}. To wait for helpers, end your turn; each completion wakes you. Then call \`task_status\` for every helper, and call \`t3_submit_output\` only when all of them have settled, as the skill's helper rules say. If that model hits a usage limit or cannot run, use no other model: submit your handoff with \`returnToOrchestrator: true\` and name the model, so the orchestrator asks the user.`;
};

const PORTABLE_RULE =
  "The mission records are committed. In your handoff and in every file you write in the mission folder or the ledger, write paths relative to the repository or the mission folder, with the placeholders <mission worktree> and <scratch>. Write no absolute local path there, and give any helper you start the same rule.";

/** The brief for one worker or validator session. */
export const sessionBrief = (input: {
  readonly config: MissionConfig;
  readonly feature: Feature;
  readonly number: number;
  readonly worktree: Worktree;
  readonly worktreePath: string;
  readonly earlier: ReadonlyArray<string>;
  /** For scrutiny: the features to review, with the handoff that completed each. */
  readonly reviews?: ReadonlyArray<{
    readonly featureId: string;
    readonly handoffPath: string | null;
    /** Why its report does not count, or null when it does. */
    readonly problem: string | null;
  }>;
}): string => {
  const { config, feature, worktree } = input;
  const dir = config.missionDir;
  const ledger = ledgerDir(dir);
  const validator = isValidator(feature);
  const refsDir = missionsReferencesDir();
  const helperGuide = join(
    refsDir,
    feature.skillName === SCRUTINY ? "feature-reviewer.md" : "flow-validator.md",
  );
  const skills = validator
    ? `Read and follow the ${feature.skillName} guide at ${join(refsDir, `${feature.skillName}.md`)} to validate milestone ${feature.milestone}. You may delegate only the feature reviews or isolated flow tests that guide specifies (pointing each helper directly to ${helperGuide}), within its caps. ${helperSettings(config)}`
    : `Read and follow the worker base guide at ${join(refsDir, WORKER_BASE_REF)}. Then read and follow the mission skill at ${join(dir, "skills", feature.skillName, "SKILL.md")}.`;
  const repositoryWork = validator
    ? "Leave repository fixes to implementation workers. Write mission validation records and use disposable fixtures outside tracked repository files."
    : "Commit your changes there.";
  const earlier =
    input.earlier.length === 0
      ? "This feature has no earlier handoffs."
      : `Earlier handoffs for this feature, oldest first; read them before you start:\n${input.earlier.map((path) => `- ${join(dir, path)}`).join("\n")}`;
  const reviews = input.reviews ?? [];
  const review =
    feature.skillName !== SCRUTINY
      ? ""
      : reviews.length === 0
        ? `\n\nMilestone ${feature.milestone} has no completed implementation features to review.`
        : `\n\nFeatures to review in milestone ${feature.milestone}. Each handoff names the worker's T3 Code thread in \`workerThread\`. Give each reviewer the feature's handoff path and its report path. The runner accepts a pass only when every feature below has a usable report in the format of ${join(refsDir, "feature-reviewer.md")}, whose \`featureId\` is the feature and whose \`handoffPath\` is the handoff path below, written relative to the mission folder (\`handoffs/...\`). Review again every feature marked \"review needed\", even on a re-run.\n${reviews
            .map(
              (entry) =>
                `- ${entry.featureId}: handoff ${entry.handoffPath === null ? "none recorded (completed without a runner session)" : join(dir, entry.handoffPath)}; report ${join(dir, reviewsDir(feature.milestone), `${entry.featureId}.json`)} (${entry.problem === null ? "usable" : `review needed: ${entry.problem}`})`,
            )
            .join("\n")}`;
  return `You run one feature of a mission. The mission runner, which is code, owns features.json, runner-state.json and handoffs/ in the mission folder: never edit them and never set a feature's status. If features.json changes during your session, the runner restores it and reports it.

1. ${skills}
2. The mission folder (missionDir) is ${dir}. The ledger ({ledgerDir}) is ${ledger}: promise.md is the approved proposal and plan.md the approach, milestones and infrastructure. Read the files your skill names, such as promise.md and plan.md in the ledger and AGENTS.md, validation-contract.md and validation-state.json in the mission folder.
3. Work only in the mission worktree ${input.worktreePath} (branch ${worktree.branch}). ${repositoryWork} Do not push.
4. This is session ${input.number} for the feature. After ${config.maxAttempts} failed attempts the run hands the feature back to the orchestrator. ${earlier}${review}
5. ${PORTABLE_RULE}

The feature:
${JSON.stringify(feature, null, 2)}

${HANDOFF_RULES}`;
};

/** The brief for the agent that prepares, or repairs, the mission worktree. */
export const prepareBrief = (config: MissionConfig, reuse: string | null): string => {
  const where =
    reuse === null
      ? `This thread runs in a new T3 Code worktree of ${config.repository}, started from ${config.baseRef}.`
      : `This thread runs in the existing mission worktree ${reuse}. Its setup failed before; run it again.`;
  return `You prepare the worktree a mission runs in. Do not change, commit or push repository files yourself; only setup may create files.

${where}

1. Call t3_project_read for this thread's project. If the project has a setup action, T3 Code ran it when this thread started; check that it finished and that the worktree is usable.
2. Otherwise, if ${join(config.missionDir, "init.sh")} exists, run it with bash from the worktree root and wait for it to finish.
3. If neither exists, nothing needs to run.

Submit once with t3_submit_output: worktreePath is the worktree root from \`git rev-parse --show-toplevel\`; branch and head are from \`git rev-parse --abbrev-ref HEAD\` and \`git rev-parse HEAD\`; setup is "setup-action", "init.sh" or "none"; setupOk is false only when setup failed; notes says briefly what ran and any failure output.`;
};

export interface Prepared {
  readonly worktreePath: string;
  readonly branch: string;
  readonly head: string;
  readonly setup: string;
  readonly setupOk: boolean;
  readonly notes: string;
}

/**
 * The worktree the prepare agent reported, checked against what git says about it. It must be one
 * of the repository's registered worktrees other than the main checkout. Git's branch and HEAD
 * are recorded. A failed setup keeps the worktree but marks it not ready.
 */
export const preparedWorktree = (input: {
  readonly config: MissionConfig;
  readonly prepared: Prepared;
  /** What git reports for the path, or null when it is not a git worktree root. */
  readonly observed: {
    readonly toplevel: string;
    readonly branch: string;
    readonly head: string;
  } | null;
  /** The repository's worktrees from `git worktree list`, main checkout first; null on failure. */
  readonly registered: ReadonlyArray<RegisteredWorktree> | null;
  readonly now: string;
}): { worktree: Worktree | null; problems: Array<string> } => {
  const { prepared, observed, registered } = input;
  if (!isAbsolute(prepared.worktreePath)) {
    return {
      worktree: null,
      problems: [
        `the prepare agent returned worktree path ${JSON.stringify(prepared.worktreePath)}, which is not absolute`,
      ],
    };
  }
  if (observed === null)
    return { worktree: null, problems: [`${prepared.worktreePath} is not a git worktree`] };
  if (registered === null || registered.length === 0) {
    return {
      worktree: null,
      problems: [`git could not list the worktrees of ${input.config.repository}`],
    };
  }
  if (observed.toplevel === registered[0]!.path) {
    return {
      worktree: null,
      problems: [`${prepared.worktreePath} is the main checkout, not a new worktree`],
    };
  }
  const listed = registered.slice(1).find((entry) => entry.path === observed.toplevel);
  if (listed === undefined) {
    return {
      worktree: null,
      problems: [`${observed.toplevel} is not a registered worktree of ${input.config.repository}`],
    };
  }
  if (listed.branch === null) {
    return {
      worktree: null,
      problems: [`${observed.toplevel} is on no branch; the mission worktree needs one`],
    };
  }
  const worktree: Worktree = {
    branch: listed.branch,
    head: observed.head,
    baseRef: input.config.baseRef,
    ready: prepared.setupOk,
    setup: `${prepared.setup}: ${prepared.notes}`.trim(),
    preparedAt: input.now,
  };
  return {
    worktree,
    problems: prepared.setupOk
      ? []
      : [`setup (${prepared.setup}) failed in ${observed.toplevel}: ${prepared.notes}`],
  };
};

/** The message the orchestrator thread receives at a handback. */
export const handbackMessage = (input: {
  readonly runId: string;
  readonly wait: string;
  readonly missionDir: string;
  readonly about: string;
  readonly reasons: ReadonlyArray<string>;
  readonly decision?: Decision | undefined;
  /** For a handback without a new decision: the handoff it is about and its open items. */
  readonly handoffPath?: string | undefined;
  readonly items?: ReadonlyArray<string> | undefined;
  readonly maxAttempts: number;
}): string => {
  const lines = [
    `Mission run ${input.runId} (${missionId(input.missionDir)}) handed back (${input.about}):`,
    ...input.reasons.map((reason) => `- ${reason}`),
  ];
  const decision = input.decision;
  const handoffPath = decision?.handoffPath ?? input.handoffPath ?? "";
  const handoff = handoffPath === "" ? "" : join(input.missionDir, handoffPath);
  const exhausted =
    decision !== undefined && !decision.completed && decision.attempts >= input.maxAttempts;
  if (decision !== undefined) {
    lines.push(
      "",
      `Feature: ${decision.featureId}, session ${decision.number}, ${decision.completed ? "completed" : `back to pending after ${decision.attempts} of ${input.maxAttempts} attempts`}.`,
    );
  }
  if (handoff !== "") lines.push(`Handoff: ${handoff}`);
  const retry = JSON.stringify({ retry: { reason: "<why another attempt will succeed>" } });
  if (input.about === "handoff") {
    const items = decision?.items ?? input.items ?? [];
    lines.push(
      "",
      `Before continue, deal with the handoff: change features.json, or add to ${handoff === "" ? "the handoff file" : handoff} a "dismissed" list with a reason for each item, for example`,
      JSON.stringify({
        dismissed: items.map((item) => ({ item, reason: "<why no action is needed>" })),
      }),
      `Items: ${items.join(", ")}.`,
    );
    if (exhausted) {
      lines.push(
        `The feature used all its attempts. To run it again, also add ${retry} to the handoff file; otherwise cancel it or move its work to another feature.`,
      );
    }
  } else if (input.about === "attempts") {
    lines.push(
      "",
      handoff === ""
        ? "To run the feature again, cancel it and add a new feature for the remaining work."
        : `To run the feature once more, add ${retry} to ${handoff}. Otherwise cancel it or move its work to another feature.`,
    );
  } else if (input.about === "worker") {
    const keys = input.items ?? [];
    lines.push(
      "",
      "Do not edit the mission files while a worker may still be at work. Check each thread with `t3 thread show <thread-id>` and stop a running one in T3 Code (or with t3_thread_interrupt), then continue; the runner checks again.",
      "If you confirmed a worker stopped, or its thread no longer exists, name it in your continue answer:",
      `t3 workflow signal '${JSON.stringify({ action: "continue", workerStopped: keys })}' --run ${input.runId} --wait '${input.wait}'`,
    );
  } else if (input.about === "resume") {
    lines.push("", "Check features.json against what you intended, then continue.");
  } else {
    lines.push(
      "",
      "Fix the problems above in the mission folder before continue; the runner checks them again.",
    );
  }
  lines.push(
    "",
    "Answer this run's wait. Start a new run only after this run has ended (stopped, cancelled or complete).",
    "Continue:",
    `t3 workflow signal '{"action":"continue"}' --run ${input.runId} --wait '${input.wait}'`,
    "Stop:",
    `t3 workflow signal '{"action":"stop","note":"<why>"}' --run ${input.runId} --wait '${input.wait}'`,
  );
  return lines.filter((line, index, all) => !(line === "" && all[index - 1] === "")).join("\n");
};

export const completeMessage = (runId: string, missionDir: string, features: number): string =>
  `Mission run ${runId} (${missionId(missionDir)}) is complete: no feature is pending, every assertion in validation-state.json is passed and the README gate is met (${features} features). The run has ended.`;

// ---- Files. Every write goes to a temporary file in the same folder and is renamed into place.

export const paths = (missionDir: string) => ({
  features: join(missionDir, "features.json"),
  contract: join(missionDir, "validation-contract.md"),
  validationState: join(missionDir, "validation-state.json"),
  state: join(missionDir, "runner-state.json"),
  handoffs: join(missionDir, "handoffs"),
  skills: join(missionDir, "skills"),
  promise: join(ledgerDir(missionDir), "promise.md"),
});

export const writeAtomic = (path: string, text: string): void => {
  mkdirSync(dirname(path), { recursive: true });
  const temporary = join(
    dirname(path),
    `.${basename(path)}.${process.pid}.${randomBytes(4).toString("hex")}.tmp`,
  );
  try {
    writeFileSync(temporary, text, { flag: "wx" });
    renameSync(temporary, path);
  } catch (error) {
    rmSync(temporary, { force: true });
    throw error;
  }
};

export const readText = (path: string): string | null =>
  existsSync(path) ? readFileSync(path, "utf8") : null;

export const loadState = (missionDir: string): RunnerState => {
  const text = readText(paths(missionDir).state);
  if (text === null) return emptyState();
  const data = JSON.parse(text) as RunnerState;
  if (data.version !== 1)
    throw new Error(`runner-state.json has version ${String(data.version)}, expected 1`);
  const state = { ...emptyState(), ...data };
  if (state.worktree === null) return state;
  // An earlier runner saved the worktree's absolute path; the branch beside it is enough.
  const { path: _path, ...worktree } = state.worktree as Worktree & { readonly path?: string };
  return { ...state, worktree };
};

const stateText = (state: RunnerState) => `${JSON.stringify(state, null, 2)}\n`;

/**
 * Writes the runner state and, when given, features.json. The state is written first with the
 * features write as an intent, so a step stopped half way is finished by `recover`.
 */
export const commitFiles = (
  missionDir: string,
  state: RunnerState,
  features: string | null,
): void => {
  const files = paths(missionDir);
  if (features === null) {
    writeAtomic(files.state, stateText({ ...state, intent: null }));
    return;
  }
  const current = readText(files.features);
  writeAtomic(
    files.state,
    stateText({
      ...state,
      intent: { fromHash: current === null ? null : hash(current), text: features },
    }),
  );
  writeAtomic(files.features, features);
  writeAtomic(files.state, stateText({ ...state, intent: null }));
};

/** Finishes a features.json write that a stopped step left behind. */
export const recover = (missionDir: string): void => {
  const state = loadState(missionDir);
  if (state.intent === null) return;
  const files = paths(missionDir);
  const current = readText(files.features);
  const currentHash = current === null ? null : hash(current);
  if (currentHash !== state.intent.fromHash && current !== state.intent.text) {
    throw new Error(
      "features.json changed while a runner write was unfinished; check it and remove `intent` from runner-state.json",
    );
  }
  if (current !== state.intent.text) writeAtomic(files.features, state.intent.text);
  writeAtomic(files.state, stateText({ ...state, intent: null }));
};

const listNames = (folder: string): Array<string> =>
  existsSync(folder) ? readdirSync(folder) : [];

const isFile = (path: string): boolean => {
  try {
    return statSync(path).isFile();
  } catch {
    return false;
  }
};

/** A path with its symlinks resolved, or made absolute when it does not exist. */
export const canonical = (path: string): string => {
  try {
    return realpathSync(path);
  } catch {
    return resolve(path);
  }
};

export interface RegisteredWorktree {
  readonly path: string;
  /** The checked-out branch, or null for a detached or bare worktree. */
  readonly branch: string | null;
}

export type ListWorktrees = (repository: string) => ReadonlyArray<RegisteredWorktree> | null;

/** The worktrees in `git worktree list --porcelain` output, main checkout first. */
export const parseWorktreeList = (porcelain: string): Array<RegisteredWorktree> =>
  porcelain.split("\n\n").flatMap((block) => {
    const value = (key: string) =>
      block
        .split("\n")
        .find((line) => line.startsWith(`${key} `))
        ?.slice(key.length + 1);
    const path = value("worktree");
    if (path === undefined) return [];
    const branch = value("branch")?.replace(/^refs\/heads\//, "") ?? null;
    return [{ path: canonical(path), branch }];
  });

/** The repository's registered worktrees, main checkout first, or null when git fails. */
export const registeredWorktrees: ListWorktrees = (repository) => {
  try {
    return parseWorktreeList(
      run("git", ["-C", repository, "worktree", "list", "--porcelain"], { cwd: repository }),
    );
  } catch {
    return null;
  }
};

/**
 * Where the existing worktree on this branch is, other than the main checkout, or null when the
 * repository has none.
 */
export const missionWorktreePath = (
  repository: string,
  branch: string,
  registered: ListWorktrees = registeredWorktrees,
): string | null => {
  const found = registered(repository)
    ?.slice(1)
    .find((entry) => entry.branch === branch);
  return found !== undefined && existsSync(found.path) ? found.path : null;
};

/**
 * The local folders replaced by placeholders in what the runner saves, longest first, so a folder
 * inside another one keeps its own name.
 */
export const localRoots = (input: {
  readonly worktreePath: string | null;
  readonly missionDir: string;
  readonly repository: string;
  readonly home?: string;
}): Array<readonly [string, string]> => {
  const named: Array<readonly [string | null, string]> = [
    [input.worktreePath, "<mission worktree>"],
    [input.missionDir, "<mission folder>"],
    [ledgerDir(input.missionDir), "<ledger>"],
    [input.repository, "<repository>"],
    [tmpdir(), "<scratch>"],
    ["/tmp", "<scratch>"],
    ["/private/tmp", "<scratch>"],
    [input.home ?? homedir(), "<home>"],
  ];
  const roots = new Map<string, string>();
  for (const [folder, placeholder] of named) {
    if (folder === null) continue;
    for (const spelling of [folder, canonical(folder)]) {
      const root = spelling.replace(/\/+$/, "");
      if (root !== "" && !roots.has(root)) roots.set(root, placeholder);
    }
  }
  return [...roots].sort(([a], [b]) => b.length - a.length);
};

const escapeRegExp = (text: string) => text.replace(/[.*+?^${}()|[\]\\]/g, "\\$&");

/** A copy of the value with the local folders in every string replaced by their placeholders. */
export const portable = <A>(value: A, roots: ReadonlyArray<readonly [string, string]>): A => {
  const clean = (text: string) =>
    roots
      .reduce(
        (done, [root, placeholder]) =>
          done.replace(
            new RegExp(`(?<![\\w.~-])${escapeRegExp(root)}(?![\\w-]|\\.\\w)`, "g"),
            placeholder,
          ),
        text,
      )
      .replace(/(?<![\w.-])(?:~|\$HOME|\$\{HOME\})(?=\/)/g, "<home>")
      // A harness folder under home is local detail too.
      .replace(/<home>\/\.(?:agents|claude|codex|cursor|opencode|pi|t3)(?![\w-])/g, "<agent folder>");
  const walk = (item: unknown): unknown => {
    if (typeof item === "string") return clean(item);
    if (Array.isArray(item)) return item.map(walk);
    if (typeof item !== "object" || item === null) return item;
    return Object.fromEntries(Object.entries(item).map(([key, entry]) => [key, walk(entry)]));
  };
  return walk(value) as A;
};

/** The `commitId` a saved handoff names, or null when it names none or cannot be read. */
export const handoffCommit = (missionDir: string, handoffPath: string | undefined): string | null => {
  if (handoffPath === undefined) return null;
  try {
    const commit = JSON.parse(readText(join(missionDir, handoffPath)) ?? "null")?.commitId;
    return typeof commit === "string" && commit.trim() !== "" ? commit.trim() : null;
  } catch {
    return null;
  }
};

/** The files a commit added or modified, from git in the worktree, or null when git cannot tell. */
export const changedInCommit = (worktree: string, commit: string): Array<string> | null => {
  try {
    // Only files the commit added or modified; a deleted README is not a README operation. With
    // -z, git prints each path as it is, ended by NUL, instead of quoting unusual names.
    return run(
      "git",
      ["-C", worktree, "show", "-z", "--no-renames", "--diff-filter=AM", "--name-only", "--format=", commit],
      { cwd: worktree },
    )
      .split("\0")
      .filter((path) => path !== "");
  } catch {
    return null;
  }
};

export const readSnapshot = (
  config: Pick<MissionConfig, "missionDir" | "repository">,
  registered: ListWorktrees = registeredWorktrees,
  changedFiles: (worktree: string, commit: string) => ReadonlyArray<string> | null = changedInCommit,
): Snapshot => {
  const missionDir = config.missionDir;
  const files = paths(missionDir);
  const state = loadState(missionDir);
  const featuresJson = readText(files.features);
  const features = parseFeatures(featuresJson).features;
  const handoffNames = listNames(files.handoffs);
  const retries: Record<string, { handoffPath: string; reason: string }> = {};
  for (const feature of features) {
    const latest = handoffNumbers(handoffNames, feature.id).at(-1);
    if (latest === undefined) continue;
    const handoffPath = handoffFile(feature.id, latest);
    const reason = retryReason(readText(join(missionDir, handoffPath)));
    if (reason !== null) retries[feature.id] = { handoffPath, reason };
  }
  const worktreePath =
    state.worktree === null
      ? null
      : missionWorktreePath(config.repository, state.worktree.branch, registered);
  // A README feature counts only when the commit of the session that completed it changed a
  // README file in the mission worktree.
  const readmeChanged: Record<string, boolean> = {};
  for (const feature of features) {
    if (feature.readme !== true || feature.status !== "completed") continue;
    const commit = handoffCommit(missionDir, state.accepted[feature.id]);
    const changed =
      commit !== null && worktreePath !== null ? changedFiles(worktreePath, commit) : null;
    readmeChanged[feature.id] = changed !== null && changed.some(isReadmePath);
  }
  const validation = join(missionDir, "validation");
  const reviewReports = Object.fromEntries(
    listNames(validation).map((milestone) => {
      const folder = join(missionDir, reviewsDir(milestone));
      const reports: Record<string, string> = {};
      for (const name of listNames(folder)) {
        if (name.endsWith(".json") && isFile(join(folder, name)))
          reports[name.slice(0, -".json".length)] = readText(join(folder, name)) ?? "";
      }
      return [milestone, reports];
    }),
  );
  return {
    featuresText: featuresJson,
    contractText: readText(files.contract),
    validationStateText: readText(files.validationState),
    missionSkills: listNames(files.skills).filter((name) =>
      existsSync(join(files.skills, name, "SKILL.md")),
    ),
    handoffNames,
    unresolvedHandoffText:
      state.unresolved === null ? null : readText(join(missionDir, state.unresolved.handoffPath)),
    worktreePath,
    ...(state.worktree !== null && worktreePath === null
      ? { registered: registered(config.repository) }
      : {}),
    retries,
    readmeChanged,
    reviewReports,
    acceptedCommits: Object.fromEntries(
      Object.entries(state.accepted).map(([id, path]) => [id, handoffCommit(missionDir, path)]),
    ),
    promiseText: readText(files.promise),
    state,
  };
};

/**
 * Settles a session that an earlier run left open: a run cancelled or stopped mid-session never
 * applied its result, so the worker may have changed features.json. The copy from before that
 * session comes back, and the session is closed. When the file had changed, the warning is kept
 * in runner-state.json until the orchestrator answers a handback that carried it with `continue`.
 */
export const reconcileInterrupted = (missionDir: string): void => {
  recover(missionDir);
  const state = loadState(missionDir);
  const active = state.active;
  if (active === null) return;
  const current = readText(paths(missionDir).features);
  const changed = current !== active.snapshot;
  const warning = `session ${active.number} of feature ${active.featureId} ended without a result, and features.json had changed during it; the runner restored the copy from before that session`;
  commitFiles(
    missionDir,
    {
      ...state,
      active: null,
      warnings: changed && !state.warnings.includes(warning) ? [...state.warnings, warning] : state.warnings,
    },
    changed ? active.snapshot : null,
  );
};

/** Thread statuses after which the thread's turn has ended (T3 Code's `idle` and terminal runs). */
export const ENDED_THREAD_STATUSES: ReadonlyArray<string> = [
  "idle",
  "completed",
  "interrupted",
  "failed",
  "cancelled",
  "rolled_back",
];

/** How long the runner waits for a worker's turn to end before it hands back. Tests shorten it. */
export const WORKER_POLL = { tries: 30, delayMs: 2_000 };

export interface RunStep {
  readonly name: string;
  readonly kind: string;
  readonly status: string;
  readonly threadId?: string | null;
}

/** How the runner reads T3 Code: each returns null when it cannot tell. */
export interface WorkerReaders {
  readonly threadStatus: (threadId: string) => Promise<string | null>;
  readonly runSteps: (runId: string) => Promise<ReadonlyArray<RunStep> | null>;
}

const sleep = (ms: number) => new Promise((done) => setTimeout(done, ms));

/**
 * Confirms that no worker of this mission may still be at work: the open session of an earlier
 * run, the latest applied session (a session that failed or timed out may leave its turn running),
 * and, with `unfinishedOf`, every agent step of that run that did not complete. Each worker's own
 * thread must report an ended turn; an unknown status counts as still at work. `vouched` holds the
 * keys the orchestrator confirmed stopped. Clears `lastSession` once it is confirmed.
 */
export const settleWorkers = async (input: {
  readonly missionDir: string;
  readonly readers: WorkerReaders;
  readonly vouched: ReadonlyArray<string>;
  readonly unfinishedOf?: string;
  /**
   * The thread of the open session that just returned, from its `agent.try` result. It replaces
   * the lookup of that session's step; null when the session never started a thread.
   */
  readonly current?: { readonly threadId: string | null };
  readonly poll?: { readonly tries: number; readonly delayMs: number };
}): Promise<{ problems: Array<string>; keys: Array<string> }> => {
  const poll = input.poll ?? WORKER_POLL;
  const state = loadState(input.missionDir);
  const problems: Array<string> = [];
  const keys: Array<string> = [];
  const workers: Array<{ key: string; threadId: string | null; label: string }> = [];
  const unknown = (key: string, problem: string) => {
    if (input.vouched.includes(key)) return;
    problems.push(problem);
    keys.push(key);
  };
  const stepsOf = new Map<string, ReadonlyArray<RunStep> | null>();
  const steps = async (runId: string) => {
    if (!stepsOf.has(runId)) stepsOf.set(runId, await input.readers.runSteps(runId));
    return stepsOf.get(runId)!;
  };

  const active = state.active;
  if (active !== null && input.current !== undefined) {
    const label = `session ${active.number} of feature ${active.featureId}`;
    const threadId = input.current.threadId;
    if (threadId !== null) workers.push({ key: threadId, threadId, label });
  } else if (active !== null) {
    const label = `session ${active.number} of feature ${active.featureId}`;
    if (active.runId === undefined || active.step === undefined) {
      unknown(`session:${active.featureId}-${active.number}`, `${label} was left open, and the runner does not know which run ran it`);
    } else {
      const found = await steps(active.runId);
      const step = found?.find((candidate) => candidate.name === active.step);
      const key = `${active.runId}:${active.step}`;
      if (found === null) {
        unknown(key, `${label} was left open by run ${active.runId}, whose steps T3 Code could not show`);
      } else if (step !== undefined) {
        if (step.threadId) workers.push({ key: step.threadId, threadId: step.threadId, label });
        else if (step.status === "running")
          unknown(key, `${label} was left open by run ${active.runId}, which may still be starting its worker`);
      }
    }
  }
  if (state.lastSession !== null) {
    const last = state.lastSession;
    workers.push({
      key: last.threadId,
      threadId: last.threadId,
      label: `session ${last.number} of feature ${last.featureId}`,
    });
  }
  if (input.unfinishedOf !== undefined) {
    const found = await steps(input.unfinishedOf);
    if (found === null) {
      unknown(`run:${input.unfinishedOf}`, `T3 Code could not show the steps of run ${input.unfinishedOf}`);
    } else {
      for (const step of found) {
        if (step.kind !== "agent" || step.status === "completed") continue;
        if (step.threadId)
          workers.push({ key: step.threadId, threadId: step.threadId, label: `step ${step.name} of run ${input.unfinishedOf}` });
        else if (step.status === "running")
          unknown(`${input.unfinishedOf}:${step.name}`, `step ${step.name} of run ${input.unfinishedOf} may still be starting its worker`);
      }
    }
  }

  const seen = new Set<string>();
  for (const worker of workers) {
    if (seen.has(worker.key) || input.vouched.includes(worker.key)) continue;
    seen.add(worker.key);
    let status: string | null = null;
    for (let attempt = 1; attempt <= poll.tries; attempt++) {
      status = await input.readers.threadStatus(worker.threadId!);
      if (status !== null && ENDED_THREAD_STATUSES.includes(status)) break;
      if (attempt < poll.tries) await sleep(poll.delayMs);
    }
    if (status !== null && ENDED_THREAD_STATUSES.includes(status)) continue;
    unknown(
      worker.key,
      status === null
        ? `T3 Code could not tell whether worker thread ${worker.threadId} (${worker.label}) has stopped`
        : `worker thread ${worker.threadId} (${worker.label}) is still ${status}`,
    );
  }

  if (problems.length === 0 && state.lastSession !== null) {
    recover(input.missionDir);
    commitFiles(input.missionDir, { ...loadState(input.missionDir), lastSession: null }, null);
  }
  return { problems, keys };
};

/** Removes the warnings a handback carried, once the orchestrator answered it with `continue`. */
export const acknowledgeWarnings = (missionDir: string, warnings: ReadonlyArray<string>): void => {
  recover(missionDir);
  const state = loadState(missionDir);
  const left = state.warnings.filter((warning) => !warnings.includes(warning));
  if (left.length !== state.warnings.length) commitFiles(missionDir, { ...state, warnings: left }, null);
};

/** The recovery warnings still waiting for the orchestrator's `continue`. */
export const pendingWarnings = (missionDir: string): ReadonlyArray<string> =>
  loadState(missionDir).warnings;

/**
 * Plans a round from the mission files and writes what the plan changed. Open recovery warnings
 * hand back before anything is planned. `dispatch` names the run and round; it defaults to a new
 * value, as for a round no earlier call planned.
 */
export const planStep = (
  config: MissionConfig,
  registered: ListWorktrees = registeredWorktrees,
  dispatch: string = randomBytes(8).toString("hex"),
  session: { readonly runId: string; readonly step: string } | null = null,
): Plan => {
  reconcileInterrupted(config.missionDir);
  const warnings = pendingWarnings(config.missionDir);
  if (warnings.length > 0) return { kind: "handback", about: "resume", reasons: [...warnings] };
  const planned = planRound(readSnapshot(config, registered), config, dispatch, session);
  commitFiles(config.missionDir, planned.state, planned.featuresText);
  return planned.plan;
};

/**
 * Saves a session's handoff and applies it. Running it again for the same session returns the
 * decision it already made.
 */
export const applyStep = (input: {
  readonly config: MissionConfig;
  readonly featureId: string;
  readonly number: number;
  readonly result: AgentResult;
  readonly commitExists: (worktree: string, commit: string) => boolean;
  readonly now: string;
  readonly workerThread?: string | null;
  readonly registered?: ListWorktrees;
}): Decision => {
  const dir = input.config.missionDir;
  recover(dir);
  const state = loadState(dir);
  const active = state.active;
  if (active === null || active.featureId !== input.featureId || active.number !== input.number) {
    const last = state.last;
    if (last !== null && last.featureId === input.featureId && last.number === input.number)
      return last;
    throw new Error(
      `runner-state.json has no session ${input.number} of feature ${input.featureId} to apply`,
    );
  }
  const commit = input.result.outcome === "done" ? input.result.value.commitId : undefined;
  const worktreePath =
    state.worktree === null
      ? null
      : missionWorktreePath(input.config.repository, state.worktree.branch, input.registered);
  const commitExists =
    typeof commit === "string" && commit.trim() !== "" && state.worktree !== null
      ? worktreePath !== null && input.commitExists(worktreePath, commit.trim())
      : null;
  const milestone = parseFeatures(active.snapshot).features.find(
    (feature) => feature.id === active.featureId,
  )?.milestone;
  const applied = applyResult({
    state,
    currentFeaturesText: readText(paths(dir).features),
    result: input.result,
    commitExists,
    maxAttempts: input.config.maxAttempts,
    now: input.now,
    workerThread: input.workerThread ?? null,
    reviewReports:
      milestone === undefined
        ? {}
        : Object.fromEntries(
            expectedReviews(parseFeatures(active.snapshot).features, milestone).map((id) => {
              const path = join(dir, reviewsDir(milestone), `${id}.json`);
              return [id, isFile(path) ? readText(path) : null];
            }),
          ),
    acceptedCommits: Object.fromEntries(
      Object.entries(state.accepted).map(([id, path]) => [id, handoffCommit(dir, path)]),
    ),
  });
  const roots = localRoots({
    worktreePath,
    missionDir: dir,
    repository: input.config.repository,
  });
  const decision = portable(applied.decision, roots);
  // repoPath names the mission worktree however the agent spelled it.
  const repoPath = applied.handoff.repoPath;
  const saved = portable(
    typeof repoPath === "string" && repoPath !== ""
      ? { ...applied.handoff, repoPath: "<mission worktree>" }
      : applied.handoff,
    roots,
  );
  writeAtomic(join(dir, decision.handoffPath), `${JSON.stringify(saved, null, 2)}\n`);
  commitFiles(dir, { ...applied.state, last: decision }, applied.featuresText);
  return decision;
};

/** Saves the prepared worktree in runner-state.json and gives the problems to hand back. */
export const savePrepared = (input: {
  readonly config: MissionConfig;
  readonly result:
    | { readonly outcome: "done"; readonly value: Prepared }
    | { readonly outcome: "failed"; readonly reason: string };
  readonly inspect: (path: string) => { toplevel: string; branch: string; head: string } | null;
  readonly now: string;
  readonly registered?: ListWorktrees;
}): Array<string> => {
  if (input.result.outcome === "failed")
    return [`the prepare agent could not run: ${input.result.reason}`];
  const prepared = input.result.value;
  const seen =
    isAbsolute(prepared.worktreePath) && existsSync(prepared.worktreePath)
      ? input.inspect(prepared.worktreePath)
      : null;
  const checked = preparedWorktree({
    config: input.config,
    prepared,
    observed: seen === null ? null : { ...seen, toplevel: canonical(seen.toplevel) },
    registered: (input.registered ?? registeredWorktrees)(input.config.repository),
    now: input.now,
  });
  if (checked.worktree !== null) {
    recover(input.config.missionDir);
    commitFiles(
      input.config.missionDir,
      {
        ...loadState(input.config.missionDir),
        // Only setup carries free text; the branch must stay as git names it.
        worktree: {
          ...checked.worktree,
          setup: portable(
            checked.worktree.setup,
            localRoots({
              worktreePath: seen === null ? null : seen.toplevel,
              missionDir: input.config.missionDir,
              repository: input.config.repository,
            }),
          ),
        },
      },
      null,
    );
  }
  return checked.problems;
};

/**
 * Sends one notification to the orchestrator thread at most once after it was recorded: the
 * delivered id goes into runner-state.json right after the send, and a step that runs again skips
 * an id already there. A crash between the send and that write can still send it twice.
 */
export const notifyOnce = async (
  missionDir: string,
  id: string,
  send: () => Promise<unknown>,
): Promise<"sent" | "already sent"> => {
  if (loadState(missionDir).notified.includes(id)) return "already sent";
  await send();
  recover(missionDir);
  const state = loadState(missionDir);
  commitFiles(missionDir, { ...state, notified: [...state.notified, id] }, null);
  return "sent";
};

const failure = (program: string, args: ReadonlyArray<string>, detail: string) =>
  new Error(`${[program, ...args].join(" ")} failed: ${detail}`);

/** Run a program without a shell and return its stdout; throws with stderr on failure. */
export const run = (
  program: string,
  args: ReadonlyArray<string>,
  options: { readonly cwd: string; readonly env?: Record<string, string>; readonly input?: string },
): string => {
  try {
    return execFileSync(program, args, {
      cwd: options.cwd,
      env: { ...process.env, ...options.env },
      input: options.input ?? "",
      encoding: "utf8",
      timeout: 120_000,
      stdio: ["pipe", "pipe", "pipe"],
    });
  } catch (error) {
    const failed = error as { stderr?: string; stdout?: string; message?: string };
    const detail = [failed.stderr, failed.stdout]
      .filter((part) => part && part.trim() !== "")
      .join("\n");
    throw failure(program, args, detail.trim() || failed.message || "unknown error");
  }
};

/**
 * `run` without blocking the event loop. Use it for any program that calls back into the T3 Code
 * server, such as the `t3` CLI: the server answers it on the same event loop.
 */
export const runAsync = (
  program: string,
  args: ReadonlyArray<string>,
  options: {
    readonly cwd: string;
    readonly env?: Record<string, string>;
    readonly input?: string;
    readonly timeoutMs?: number;
  },
): Promise<string> =>
  new Promise((resolvePromise, reject) => {
    const child = spawn(program, [...args], {
      cwd: options.cwd,
      env: { ...process.env, ...options.env },
      stdio: ["pipe", "pipe", "pipe"],
    });
    let stdout = "";
    let stderr = "";
    child.stdout.setEncoding("utf8").on("data", (chunk: string) => (stdout += chunk));
    child.stderr.setEncoding("utf8").on("data", (chunk: string) => (stderr += chunk));
    const timer = setTimeout(() => child.kill("SIGTERM"), options.timeoutMs ?? 120_000);
    child.on("error", (error) => {
      clearTimeout(timer);
      reject(failure(program, args, error.message));
    });
    child.on("close", (code, signal) => {
      clearTimeout(timer);
      if (code === 0) return resolvePromise(stdout);
      const detail = [stderr, stdout].filter((part) => part.trim() !== "").join("\n");
      reject(failure(program, args, detail.trim() || `exited with ${code ?? signal}`));
    });
    child.stdin.on("error", () => {});
    child.stdin.end(options.input ?? "");
  });
