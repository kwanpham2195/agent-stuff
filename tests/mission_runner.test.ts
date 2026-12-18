// Run with `node --test tests/mission_runner.test.ts`; test_mission_runner.py runs it in the
// Python suite.
import assert from "node:assert/strict";
import { execFileSync } from "node:child_process";
import { existsSync, mkdirSync, mkdtempSync, readdirSync, readFileSync, realpathSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { createServer } from "node:http";
import type { AddressInfo } from "node:net";
import { homedir, tmpdir } from "node:os";
import { basename, dirname, join } from "node:path";
import { test } from "node:test";

import {
  actionableItems,
  applyResult,
  applyStep,
  changedInCommit,
  commitFiles,
  completionProblems,
  continueProblems,
  contractIds,
  coverageProblems,
  acknowledgeWarnings,
  emptyState,
  expectedReviews,
  featuresText,
  handbackMessage,
  handoffNumber,
  hash,
  injectValidators,
  inputProblems,
  ledgerDir,
  loadState,
  localRoots,
  markValidated,
  missionId,
  missionWorktreePath,
  nextFeature,
  notifyOnce,
  parseFeatures,
  parseWorktreeList,
  planRound,
  planStep,
  portable,
  preparedWorktree,
  readSnapshot,
  readmeProblems,
  recover,
  repend,
  runAsync,
  savePrepared,
  settleWorkers,
  WORKER_POLL,
  sessionBrief,
  skillProblems,
  validatedMilestoneProblems,
  validatorProblems,
  withDefaults,
  writeAtomic,
  type AgentHandoff,
  type Feature,
  type MissionConfig,
  type RunnerState,
  type Snapshot,
  type Worktree,
} from "../skills/missions/runner/lib/mission-v1.ts?v=8";

// No test may reach the real `t3` CLI: a stand-in that always fails comes first on PATH, and
// tests that expect messages put their own stand-in before it.
const guardBin = mkdtempSync(join(tmpdir(), "mission-guard-"));
writeFileSync(join(guardBin, "t3"), "#!/bin/sh\necho 'the real t3 is off limits in tests' >&2\nexit 1\n", { mode: 0o755 });
process.env.PATH = `${guardBin}:${process.env.PATH}`;
process.on("exit", () => rmSync(guardBin, { recursive: true, force: true }));

// The runner waits up to a minute for a worker's turn to end; tests wait a few milliseconds.
WORKER_POLL.tries = 2;
WORKER_POLL.delayMs = 5;

const sonnet = { instanceId: "claudeAgent", model: "claude-sonnet-5-5" };
const gpt = { instanceId: "codex", model: "gpt-6" };

const config = (fields: Partial<MissionConfig> = {}): MissionConfig =>
  withDefaults({
    missionDir: "/work/m1/mission",
    repository: "/repo",
    baseRef: "origin/main",
    orchestratorThread: "thread-1",
    workerModel: sonnet,
    validatorModel: gpt,
    helperModel: gpt,
    ...fields,
  });

const feature = (id: string, fields: Partial<Feature> = {}): Feature => ({
  id,
  description: `do ${id}`,
  skillName: "backend",
  milestone: "m1",
  preconditions: [],
  expectedBehavior: [`${id} works`],
  fulfills: [],
  status: "pending",
  ...fields,
});

const handoff = (fields: Partial<AgentHandoff> = {}, inner: Partial<AgentHandoff["handoff"]> = {}): AgentHandoff => ({
  successState: "success",
  returnToOrchestrator: false,
  validatorsPassed: true,
  ...fields,
  handoff: {
    salientSummary: "Done.",
    whatWasImplemented: "the thing",
    whatWasLeftUndone: "",
    verification: { commandsRun: [], interactiveChecks: [] },
    tests: { added: [], coverage: "" },
    discoveredIssues: [],
    skillFeedback: { followedProcedure: true, deviations: [], suggestedChanges: [] },
    ...inner,
  },
});

const worktree: Worktree = {
  branch: "mission/m1",
  head: "abc",
  baseRef: "origin/main",
  ready: true,
  setup: "none",
  preparedAt: "2026-12-06T00:00:00.000Z",
};

const text = (features: ReadonlyArray<Feature>) => featuresText({}, features);
const CONTRACT = "# Contract\n\n## VAL-API-001\nThe API answers.\n\n## VAL-API-002\nIt validates input. See VAL-API-001.\n";

const snapshot = (features: ReadonlyArray<Feature>, fields: Partial<Snapshot> = {}): Snapshot => ({
  featuresText: text(features),
  contractText: CONTRACT,
  validationStateText: JSON.stringify({ assertions: { "VAL-API-001": { status: "passed" }, "VAL-API-002": { status: "passed" } } }),
  missionSkills: ["backend"],
  handoffNames: [],
  unresolvedHandoffText: null,
  worktreePath: "/wt",
  retries: {},
  readmeChanged: {},
  reviewReports: {},
  promiseText: "# Promise\n\nREADME waived: the user keeps the README by hand.\n",
  state: { ...emptyState(), worktree },
  ...fields,
});

// A review report in the format of feature-reviewer.md.
const reviewReport = (featureId: string, handoffPath: string | null = null, fields: Record<string, unknown> = {}) =>
  JSON.stringify({
    featureId,
    handoffPath,
    reviewedAt: "2026-12-06T02:00:00.000Z",
    commitId: null,
    repoPath: null,
    transcriptSkeletonReviewed: true,
    diffReviewed: true,
    status: "pass",
    codeReview: { summary: "Covers the expected behavior.", issues: [] },
    sharedStateObservations: [],
    addressesFailureFrom: null,
    summary: "No blocking issues.",
    ...fields,
  });

const statuses = (featuresJson: string | null) =>
  parseFeatures(featuresJson).features.map((f) => `${f.id}:${f.status}${f.attempts === undefined ? "" : `/${f.attempts}`}`);

// ---- Start and input

test("defaults fill the optional input fields", () => {
  const filled = config();
  assert.equal(filled.maxAttempts, 3);
  assert.equal(filled.skipScrutiny, false);
  assert.equal(filled.skipUserTesting, false);
  assert.equal(filled.agentTimeout, "4 hours");
  assert.equal(filled.reviewersPerMilestone, 1);
  assert.equal(filled.testersPerMilestone, 1);
  assert.deepEqual(inputProblems(filled), []);
});

test("a validator model equal to the worker model is rejected at start", () => {
  const problems = inputProblems(config({ validatorModel: { instanceId: "other", model: sonnet.model } }));
  assert.match(problems.join(), /validatorModel must differ from workerModel/);
});

test("a helper model equal to the worker model is rejected at start", () => {
  const problems = inputProblems(config({ helperModel: { instanceId: "other", model: sonnet.model } }));
  assert.match(problems.join(), /helperModel must differ from workerModel/);
});

test("reviewers and testers per milestone must be whole numbers of at least 1", () => {
  for (const count of [0, -1, 1.5, Number.NaN]) {
    const problems = inputProblems(config({ reviewersPerMilestone: count, testersPerMilestone: count })).join("\n");
    assert.match(problems, /reviewersPerMilestone must be a whole number of at least 1/);
    assert.match(problems, /testersPerMilestone must be a whole number of at least 1/);
  }
  assert.deepEqual(inputProblems(config({ reviewersPerMilestone: 2, testersPerMilestone: 4 })), []);
});

test("a validator brief carries the helper target and both counts; a worker brief does not", () => {
  const cfg = config({
    helperModel: { instanceId: "codex", model: "gpt-6", options: [{ id: "reasoningEffort", value: "high" }] },
    reviewersPerMilestone: 2,
    testersPerMilestone: 3,
  });
  const brief = (skillName: string) =>
    sessionBrief({ config: cfg, feature: feature("v", { skillName }), number: 1, worktree, worktreePath: "/wt", earlier: [] });
  for (const skillName of ["scrutiny-validator", "user-testing-validator"]) {
    assert.ok(brief(skillName).includes("reviewersPerMilestone 2, testersPerMilestone 3"));
    assert.ok(brief(skillName).includes('{"providerInstanceId":"codex","model":"gpt-6","options":{"reasoningEffort":"high"}}'));
  }
  assert.ok(!brief("backend").includes("delegate_task"));
});

test("relative paths, zero attempts and an unreadable timeout are rejected", () => {
  const problems = inputProblems(config({ missionDir: "work/m1", maxAttempts: 0, agentTimeout: "soon" })).join("\n");
  assert.match(problems, /missionDir must be an absolute path/);
  assert.match(problems, /maxAttempts must be a whole number/);
  assert.match(problems, /agentTimeout must be a duration/);
});

// ---- Gates

test("features.json must parse and use each ID once with a known status", () => {
  assert.match(parseFeatures("{").problems.join(), /does not parse/);
  assert.match(parseFeatures('{"items": []}').problems.join(), /"features" array/);
  const twice = text([feature("a"), feature("a")]);
  assert.match(parseFeatures(twice).problems.join(), /a is used more than once/);
  const bad = text([feature("a", { status: "done" as never })]);
  assert.match(parseFeatures(bad).problems.join(), /status must be one of/);
});

test("contract IDs are VAL-* tokens ending in a number, each once", () => {
  assert.deepEqual(contractIds(CONTRACT), ["VAL-API-001", "VAL-API-002"]);
  assert.deepEqual(contractIds("VAL-API is a prefix, VAL-UI-LOGIN-12 is an ID"), ["VAL-UI-LOGIN-12"]);
});

test("coverage: each contract assertion in exactly one feature, each fulfills ID in the contract", () => {
  const ids = contractIds(CONTRACT);
  assert.deepEqual(coverageProblems([feature("a", { fulfills: ["VAL-API-001", "VAL-API-002"] })], ids), []);
  const problems = coverageProblems(
    [feature("a", { fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-001", "VAL-API-009"] })],
    ids,
  ).join("\n");
  assert.match(problems, /VAL-API-001 is in the fulfills of more than one feature: a, b/);
  assert.match(problems, /VAL-API-002 is in no feature's fulfills/);
  assert.match(problems, /b fulfills VAL-API-009, which is not in validation-contract.md/);
});

test("skill names must be mission skills or validators", () => {
  const features = [feature("a"), feature("b", { skillName: "frontend" }), feature("v", { skillName: "scrutiny-validator" })];
  assert.deepEqual(skillProblems(features, ["backend"]), [
    "feature b uses skill frontend, which has no skills/frontend/SKILL.md in the mission folder",
  ]);
});

test("validator features added by hand, removed or moved are refused", () => {
  const state: RunnerState = {
    ...emptyState(),
    injected: [{ milestone: "m1", validators: [{ id: "scrutiny-validator-m1", skillName: "scrutiny-validator" }] }],
  };
  const mine = feature("scrutiny-validator-m1", { skillName: "scrutiny-validator" });
  assert.deepEqual(validatorProblems([mine], state), []);
  const handMade = feature("ut", { skillName: "user-testing-validator" });
  assert.match(validatorProblems([mine, handMade], state).join(), /ut uses user-testing-validator but was added by hand/);
  assert.match(validatorProblems([], state).join(), /scrutiny-validator-m1 for milestone m1 was removed/);
  assert.match(validatorProblems([{ ...mine, milestone: "m2" }], state).join(), /must keep skillName scrutiny-validator and milestone m1/);
});

test("a validated milestone takes no pending feature", () => {
  const state = { ...emptyState(), validated: ["m1"] };
  assert.deepEqual(validatedMilestoneProblems([feature("a", { status: "completed" }), feature("b", { milestone: "m2" })], state), []);
  assert.match(
    validatedMilestoneProblems([feature("late")], state).join(),
    /late joined milestone m1 after it was validated; a validated milestone is closed to additions, so move the work to a follow-up milestone/,
  );
});

test("a failed gate hands back before anything runs and writes nothing but the reset", () => {
  const planned = planRound(snapshot([feature("a", { fulfills: ["VAL-API-001"] })]), config());
  assert.equal(planned.plan.kind, "handback");
  assert.match(JSON.stringify(planned.plan), /VAL-API-002 is in no feature's fulfills/);
  assert.equal(planned.state.active, null);
});

// ---- Validator injection

test("validators go to the top once every implementation feature of the milestone is done", () => {
  const features = [
    feature("b", { milestone: "m2" }),
    feature("a", { status: "completed" }),
    feature("c", { status: "cancelled" }),
  ];
  const first = injectValidators(features, emptyState(), config());
  assert.deepEqual(first.added, ["scrutiny-validator-m1", "user-testing-validator-m1"]);
  assert.deepEqual(first.features.map((f) => f.id).slice(0, 2), first.added);
  assert.deepEqual(first.features.slice(0, 2).map((f) => f.status), ["pending", "pending"]);
  // Once per milestone, even after the validators finish and someone adds work.
  const again = injectValidators(first.features.map((f) => ({ ...f, status: "completed" as const })), first.state, config());
  assert.deepEqual(again.added, ["scrutiny-validator-m2", "user-testing-validator-m2"]);
  assert.equal(again.state.injected.filter((entry) => entry.milestone === "m1").length, 1);
});

test("a milestone with pending work gets no validators", () => {
  const out = injectValidators([feature("a", { status: "completed" }), feature("b")], emptyState(), config());
  assert.deepEqual(out.added, []);
});

test("skipped validators are left out, and a milestone with both skipped is validated at once", () => {
  const done = [feature("a", { status: "completed" })];
  const noScrutiny = injectValidators(done, emptyState(), config({ skipScrutiny: true }));
  assert.deepEqual(noScrutiny.added, ["user-testing-validator-m1"]);
  const neither = injectValidators(done, emptyState(), config({ skipScrutiny: true, skipUserTesting: true }));
  assert.deepEqual(neither.added, []);
  assert.deepEqual(markValidated(neither.features, neither.state).validated, ["m1"]);
});

test("a milestone is validated when all its added validators are completed or cancelled", () => {
  const out = injectValidators([feature("a", { status: "completed" })], emptyState(), config());
  assert.deepEqual(markValidated(out.features, out.state).validated, []);
  const finished = out.features.map((f, i) => ({ ...f, status: i === 0 ? ("completed" as const) : ("cancelled" as const) }));
  assert.deepEqual(markValidated(finished, out.state).validated, ["m1"]);
});

// ---- Rounds

test("the first run prepares the worktree before any feature runs", () => {
  const planned = planRound(
    snapshot([feature("a", { fulfills: ["VAL-API-001", "VAL-API-002"] })], { state: emptyState() }),
    config(),
  );
  assert.deepEqual(planned.plan, { kind: "prepare", reuse: null });
});

test("a missing worktree hands back, and a worktree whose setup failed is prepared again in place", () => {
  const features = [feature("a", { fulfills: ["VAL-API-001", "VAL-API-002"] })];
  assert.equal(planRound(snapshot(features, { worktreePath: null }), config()).plan.kind, "handback");
  const failed = { ...emptyState(), worktree: { ...worktree, ready: false } };
  assert.deepEqual(planRound(snapshot(features, { state: failed }), config()).plan, { kind: "prepare", reuse: "/wt" });
});

test("a round starts the first pending feature, and in_progress from an ended run starts over", () => {
  const features = [
    feature("done", { status: "completed", fulfills: ["VAL-API-001"] }),
    feature("left", { status: "in_progress", attempts: 1, fulfills: ["VAL-API-002"] }),
    feature("next"),
  ];
  const planned = planRound(snapshot(features, { handoffNames: ["left-1.json", "left-2.json", "left-extra-1.json"] }), config());
  assert.equal(planned.plan.kind, "run");
  if (planned.plan.kind !== "run") return;
  assert.equal(planned.plan.featureId, "left");
  assert.equal(planned.plan.number, 3);
  assert.equal(planned.plan.validator, false);
  assert.match(planned.plan.brief, /skills\/missions\/references\/worker-base\.md/);
  assert.match(planned.plan.brief, /handoffs\/left-1\.json\n- .*handoffs\/left-2\.json/);
  // The reset does not count as an attempt. Reset and restarted, features.json needs no write.
  assert.equal(planned.featuresText, null);
  assert.deepEqual(statuses(planned.state.active!.snapshot), ["done:completed", "left:in_progress/1", "next:pending"]);
  assert.equal(planned.state.active?.featureId, "left");
});

test("validators run on the validator model without the worker base skill", () => {
  const features = [feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] })];
  const planned = planRound(snapshot(features), config());
  assert.equal(planned.plan.kind, "run");
  if (planned.plan.kind !== "run") return;
  assert.equal(planned.plan.featureId, "scrutiny-validator-m1");
  assert.equal(planned.plan.validator, true);
  assert.doesNotMatch(planned.plan.brief, /worker-base\.md/);
  assert.match(planned.plan.brief, /Read and follow the scrutiny-validator guide at .*skills\/missions\/references\/scrutiny-validator\.md/);
  assert.match(planned.plan.brief, /skills\/missions\/references\/feature-reviewer\.md/);
});

test("with nothing pending, the run completes only when every assertion passed", () => {
  const injected: RunnerState = {
    ...emptyState(),
    worktree,
    injected: [{ milestone: "m1", validators: [] }],
    validated: ["m1"],
  };
  const features = [feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] })];
  assert.deepEqual(planRound(snapshot(features, { state: injected }), config()).plan, { kind: "complete" });
  const failing = JSON.stringify({ assertions: { "VAL-API-001": { status: "passed" }, "VAL-API-002": { status: "failed" } } });
  const planned = planRound(snapshot(features, { state: injected, validationStateText: failing }), config());
  assert.deepEqual(planned.plan, { kind: "handback", about: "completion", reasons: ["VAL-API-002 is failed"] });
});

test("completion lists assertions that are not passed or missing", () => {
  const ids = ["VAL-A-1", "VAL-A-2", "VAL-A-3"];
  const state = JSON.stringify({ assertions: { "VAL-A-1": { status: "passed" }, "VAL-A-2": { status: "pending" } } });
  assert.deepEqual(completionProblems(state, ids), ["VAL-A-2 is pending", "VAL-A-3 is missing from validation-state.json"]);
  assert.deepEqual(completionProblems(null, ids), ["validation-state.json is missing"]);
});

// ---- Applying a handoff

const running = (features: ReadonlyArray<Feature>, id: string, fields: Partial<RunnerState> = {}): RunnerState => {
  const marked = features.map((f) => (f.id === id ? { ...f, status: "in_progress" as const } : f));
  return { ...emptyState(), worktree, active: { featureId: id, number: 1, snapshot: text(marked) }, ...fields };
};

const apply = (
  features: ReadonlyArray<Feature>,
  id: string,
  result: Parameters<typeof applyResult>[0]["result"],
  fields: { current?: string | null; commitExists?: boolean | null; maxAttempts?: number } = {},
) => {
  const state = running(features, id);
  return applyResult({
    state,
    currentFeaturesText: fields.current === undefined ? state.active!.snapshot : fields.current,
    result,
    commitExists: fields.commitExists ?? null,
    maxAttempts: fields.maxAttempts ?? 3,
    now: "2026-12-06T01:00:00.000Z",
  });
};

test("a clean success completes the feature, moves it to the bottom and goes on", () => {
  const out = apply([feature("a"), feature("b")], "a", { outcome: "done", value: handoff() });
  assert.deepEqual(statuses(out.featuresText), ["b:pending", "a:completed"]);
  assert.equal(out.decision.handback, false);
  assert.equal(out.state.active, null);
  assert.equal(out.state.unresolved, null);
});

test("a partial result goes back to pending, counts the attempt and hands back", () => {
  const out = apply([feature("a"), feature("b")], "a", {
    outcome: "done",
    value: handoff({ successState: "partial" }, { whatWasLeftUndone: "the tests" }),
  });
  assert.deepEqual(statuses(out.featuresText), ["a:pending/1", "b:pending"]);
  assert.equal(out.decision.handback, true);
  assert.deepEqual(out.decision.reasons, ["the handoff says work was left undone", "the feature did not succeed (successState partial)"]);
  assert.deepEqual(out.decision.items, ["whatWasLeftUndone"]);
  assert.equal(out.state.unresolved?.featuresHash, hash(out.featuresText));
});

test("success with discovered issues completes the feature but hands back for triage", () => {
  const issue = { severity: "medium", description: "flaky test elsewhere" };
  const out = apply([feature("a")], "a", { outcome: "done", value: handoff({}, { discoveredIssues: [issue] }) });
  assert.deepEqual(statuses(out.featuresText), ["a:completed"]);
  assert.deepEqual(out.decision.reasons, ["the handoff lists 1 discovered issue"]);
  assert.deepEqual(out.decision.items, ["discoveredIssues[0]"]);
});

test("success without validatorsPassed is not accepted", () => {
  const out = apply([feature("a")], "a", { outcome: "done", value: handoff({ validatorsPassed: false }) });
  assert.deepEqual(statuses(out.featuresText), ["a:pending/1"]);
  assert.match(out.decision.reasons.join(), /validatorsPassed is false/);
  const saved = out.handoff.handoff as AgentHandoff["handoff"];
  assert.equal(saved.discoveredIssues.at(-1)?.source, "runner");
});

test("a commitId that is not in the worktree is not accepted", () => {
  const out = apply([feature("a")], "a", { outcome: "done", value: handoff({ commitId: "deadbeef" }) }, { commitExists: false });
  assert.deepEqual(statuses(out.featuresText), ["a:pending/1"]);
  assert.match(out.decision.reasons.join(), /commitId deadbeef does not exist in the mission worktree/);
});

test("a features.json the agent changed is restored and reported", () => {
  const features = [feature("a"), feature("b")];
  const tampered = text([{ ...feature("a"), status: "completed" }, { ...feature("b"), status: "cancelled" }]);
  const out = apply(features, "a", { outcome: "done", value: handoff() }, { current: tampered });
  // The runner's copy wins: b stays pending, and a is not completed because of the tampering.
  assert.deepEqual(statuses(out.featuresText), ["a:pending/1", "b:pending"]);
  assert.match(out.decision.reasons.join(), /changed features.json; the runner restored/);
});

test("an agent that could not run counts an attempt and hands back with a saved handoff", () => {
  const out = apply([feature("a")], "a", { outcome: "failed", reason: "timed out after 4 hours" });
  assert.deepEqual(statuses(out.featuresText), ["a:pending/1"]);
  assert.deepEqual(out.decision.reasons, ["the agent could not run: timed out after 4 hours"]);
  assert.deepEqual(out.decision.items, ["discoveredIssues[0]"]);
  assert.equal(out.handoff.agentRan, false);
});

test("reaching maxAttempts is named in the handback", () => {
  const out = apply([feature("a", { attempts: 2 })], "a", { outcome: "done", value: handoff({ successState: "failure" }) });
  assert.match(out.decision.reasons.join(), /feature a reached maxAttempts \(3 of 3\)/);
});

test("returnToOrchestrator alone hands back with the outcome as the only item", () => {
  const value = handoff({ returnToOrchestrator: true });
  const out = apply([feature("a")], "a", { outcome: "done", value });
  assert.deepEqual(out.decision.reasons, ["the agent asked to return to the orchestrator"]);
  assert.deepEqual(actionableItems(value), ["outcome"]);
});

test("a validator that completes validates its milestone", () => {
  const added = injectValidators([feature("a", { status: "completed" })], emptyState(), config({ skipUserTesting: true }));
  const state = running(added.features, "scrutiny-validator-m1", { injected: added.state.injected });
  const out = applyResult({
    state,
    currentFeaturesText: state.active!.snapshot,
    result: { outcome: "done", value: handoff() },
    commitExists: null,
    maxAttempts: 3,
    now: "2026-12-06T01:00:00.000Z",
    reviewReports: { a: reviewReport("a") },
  });
  assert.deepEqual(out.state.validated, ["m1"]);
});

// ---- Continue gate

const unresolved = { featureId: "a", handoffPath: "handoffs/a-1.json", featuresHash: hash("same"), items: ["discoveredIssues[0]", "whatWasLeftUndone"] };

test("continue passes once features.json changed after the handoff", () => {
  assert.deepEqual(continueProblems(unresolved, "changed", null), []);
});

test("continue passes when dismissed gives a reason for every actionable item", () => {
  const file = JSON.stringify({
    dismissed: [
      { item: "discoveredIssues[0]", reason: "out of scope, noted in AGENTS.md" },
      { item: "whatWasLeftUndone", reason: "done by feature b" },
    ],
  });
  assert.deepEqual(continueProblems(unresolved, "same", file), []);
});

test("continue is refused when the handoff was not dealt with", () => {
  assert.match(continueProblems(unresolved, "same", "{}").join(), /has no "dismissed" list/);
  const partial = JSON.stringify({ dismissed: [{ item: "discoveredIssues[0]", reason: "ok" }, { item: "whatWasLeftUndone", reason: " " }] });
  assert.match(continueProblems(unresolved, "same", partial).join(), /gives no reason for: whatWasLeftUndone/);
  assert.match(continueProblems(unresolved, "same", null).join(), /handoff file is missing/);
});

test("an open handback blocks the next round until it is dealt with", () => {
  const features = [feature("a", { fulfills: ["VAL-API-001", "VAL-API-002"] })];
  const open = { ...unresolved, featuresHash: hash(text(features)) };
  const state = { ...emptyState(), worktree, unresolved: open };
  const blocked = planRound(snapshot(features, { state, unresolvedHandoffText: "{}" }), config());
  assert.equal(blocked.plan.kind, "handback");
  assert.equal(blocked.featuresText, null);
  const edited = [{ ...features[0]!, description: "clearer" }];
  const goes = planRound(snapshot(edited, { state }), config());
  assert.equal(goes.plan.kind, "run");
  assert.equal(goes.state.unresolved, null);
});

// ---- Messages

test("the handback message names the reason, the handoff and the exact commands", () => {
  const message = handbackMessage({
    runId: "run-7",
    wait: "orchestrator/2",
    missionDir: "/work/m1/mission",
    about: "handoff",
    reasons: ["the handoff lists 1 discovered issue"],
    decision: {
      handback: true,
      reasons: [],
      featureId: "a",
      number: 1,
      handoffPath: "handoffs/a-1.json",
      completed: false,
      attempts: 1,
      items: ["discoveredIssues[0]"],
    },
    maxAttempts: 3,
  });
  assert.match(message, /^Mission run run-7 \(m1\) handed back \(handoff\):/);
  assert.match(message, /Handoff: \/work\/m1\/mission\/handoffs\/a-1\.json/);
  assert.match(message, /"item":"discoveredIssues\[0\]"/);
  assert.ok(message.includes(`t3 workflow signal '{"action":"continue"}' --run run-7 --wait 'orchestrator/2'`));
  assert.ok(message.includes(`t3 workflow signal '{"action":"stop","note":"<why>"}' --run run-7 --wait 'orchestrator/2'`));
});

test("handoff numbers continue after the highest saved one", () => {
  assert.equal(handoffNumber([], "a"), 1);
  assert.equal(handoffNumber(["a-1.json", "a-10.json", "a-2.json", "ab-40.json", "a-x-9.json"], "a"), 11);
});

// ---- Files

// A work item with mission/ and ledger/ side by side, as the skills lay them out.
const missionDir = () => {
  const dir = join(mkdtempSync(join(tmpdir(), "mission-")), "mission");
  mkdirSync(join(dir, "skills", "backend"), { recursive: true });
  mkdirSync(ledgerDir(dir));
  writeFileSync(join(ledgerDir(dir), "promise.md"), "# Promise\n\nREADME waived: the user keeps the README by hand.\n");
  writeFileSync(join(dir, "skills", "backend", "SKILL.md"), "# Backend\n");
  writeFileSync(join(dir, "validation-contract.md"), CONTRACT);
  writeFileSync(
    join(dir, "validation-state.json"),
    JSON.stringify({ assertions: { "VAL-API-001": { status: "pending" }, "VAL-API-002": { status: "pending" } } }),
  );
  writeFileSync(
    join(dir, "features.json"),
    text([feature("a", { fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]),
  );
  return dir;
};

test("atomic writes leave no temporary files", () => {
  const dir = mkdtempSync(join(tmpdir(), "mission-"));
  try {
    writeAtomic(join(dir, "x", "f.json"), "one");
    writeAtomic(join(dir, "x", "f.json"), "two");
    assert.equal(readFileSync(join(dir, "x", "f.json"), "utf8"), "two");
    assert.deepEqual(readdirSync(join(dir, "x")), ["f.json"]);
  } finally {
    rmSync(dir, { recursive: true, force: true });
  }
});

test("a features.json write cut off half way is finished on the next step", () => {
  const dir = missionDir();
  try {
    const before = readFileSync(join(dir, "features.json"), "utf8");
    const after = text([feature("a", { status: "in_progress" }), feature("b")]);
    // As if the step stopped after writing the intent and before writing features.json.
    writeAtomic(join(dir, "runner-state.json"), JSON.stringify({ ...emptyState(), intent: { fromHash: hash(before), text: after } }));
    recover(dir);
    assert.equal(readFileSync(join(dir, "features.json"), "utf8"), after);
    assert.equal(loadState(dir).intent, null);
    // A features.json changed by someone else meanwhile is not overwritten.
    writeAtomic(join(dir, "runner-state.json"), JSON.stringify({ ...emptyState(), intent: { fromHash: hash(before), text: after } }));
    writeFileSync(join(dir, "features.json"), "{}");
    assert.throws(() => recover(dir), /changed while a runner write was unfinished/);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

// The mission worktree as the only registered worktree besides the main checkout.
const registered = (path: string) => () => [
  { path: "/repo", branch: "main" },
  { path: realpathSync(path), branch: worktree.branch },
];

test("plan and apply steps on real files: start, save the handoff, and apply a session only once", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir });
    commitFiles(dir, { ...emptyState(), worktree }, null);
    const plan = planStep(cfg, registered(dir));
    assert.equal(plan.kind, "run");
    assert.deepEqual(statuses(readFileSync(join(dir, "features.json"), "utf8")), ["a:in_progress", "b:pending"]);
    const step = () =>
      applyStep({
        config: cfg,
        featureId: "a",
        number: 1,
        result: { outcome: "done", value: handoff({ successState: "failure" }) },
        commitExists: () => true,
        now: "2026-12-06T01:00:00.000Z",
      });
    const first = step();
    const second = step();
    assert.deepEqual(second, first);
    assert.deepEqual(statuses(readFileSync(join(dir, "features.json"), "utf8")), ["a:pending/1", "b:pending"]);
    const saved = JSON.parse(readFileSync(join(dir, "handoffs", "a-1.json"), "utf8"));
    assert.equal(saved.featureId, "a");
    assert.equal(saved.successState, "failure");
    // The handback is open: the next plan refuses to go on until it is dealt with.
    const blocked = planStep(cfg, registered(dir));
    assert.equal(blocked.kind, "handback");
    writeFileSync(join(dir, "handoffs", "a-1.json"), JSON.stringify({ ...saved, dismissed: [{ item: "outcome", reason: "retry as is" }] }));
    const retry = planStep(cfg, registered(dir));
    assert.equal(retry.kind === "run" && retry.number, 2);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

const git = (cwd: string, ...args: Array<string>) =>
  execFileSync("git", ["-C", cwd, ...args], { encoding: "utf8", stdio: ["ignore", "pipe", "pipe"] }).trim();

// Finding 8: the worktree must be one of the configured repository's registered worktrees.
test("the prepared worktree must be a registered worktree of the repository, checked again later", () => {
  const root = mkdtempSync(join(tmpdir(), "mission-repo-"));
  const dir = missionDir();
  try {
    const repo = join(root, "repo");
    mkdirSync(repo);
    git(repo, "init", "-q", "-b", "main");
    git(repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init");
    git(repo, "worktree", "add", "-q", "-b", "mission/m1", join(root, "wt"));
    const cfg = config({ missionDir: dir, repository: repo });
    const inspect = (path: string) => {
      try {
        return { toplevel: git(path, "rev-parse", "--show-toplevel"), branch: git(path, "rev-parse", "--abbrev-ref", "HEAD"), head: git(path, "rev-parse", "HEAD") };
      } catch {
        return null;
      }
    };
    const value = { worktreePath: repo, branch: "main", head: "x", setup: "none", setupOk: true, notes: "" };
    assert.match(savePrepared({ config: cfg, result: { outcome: "done", value }, inspect, now: "t" }).join(), /is the main checkout/);
    // A worktree of another repository is a git worktree too, but not this mission's.
    const other = join(root, "other");
    mkdirSync(other);
    git(other, "init", "-q", "-b", "main");
    git(other, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init");
    git(other, "worktree", "add", "-q", "-b", "elsewhere", join(root, "other-wt"));
    const foreign = savePrepared({ config: cfg, result: { outcome: "done", value: { ...value, worktreePath: join(root, "other-wt") } }, inspect, now: "t" });
    assert.match(foreign.join(), /other-wt is not a registered worktree of/);
    assert.equal(loadState(dir).worktree, null);

    assert.deepEqual(savePrepared({ config: cfg, result: { outcome: "done", value: { ...value, worktreePath: join(root, "wt") } }, inspect, now: "t" }), []);
    const saved = loadState(dir).worktree;
    assert.equal(saved?.branch, "mission/m1");
    assert.equal(saved?.head, git(repo, "rev-parse", "HEAD"));
    assert.equal(saved?.ready, true);
    // The saved state names the branch only; Git gives the path on each machine.
    assert.equal(missionWorktreePath(repo, saved!.branch), realpathSync(join(root, "wt")));
    assert.equal(missionWorktreePath(repo, "elsewhere"), null);
    assert.equal(missionWorktreePath(repo, "main"), null);

    // Checked before every session: once the worktree is removed from the repository, the next
    // round hands back instead of binding a session to it.
    git(repo, "worktree", "remove", "--force", join(root, "wt"));
    mkdirSync(join(root, "wt"));
    assert.equal(missionWorktreePath(repo, saved!.branch), null);
    const plan = planStep(cfg);
    assert.equal(plan.kind, "handback");
    assert.match(JSON.stringify(plan), /is on the mission branch mission\/m1/);
    assert.match(JSON.stringify(plan), /Registered worktrees: [^"]*\(main, main checkout\)/);
  } finally {
    rmSync(root, { recursive: true, force: true });
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

test("a failed setup keeps the worktree but not ready", () => {
  const out = preparedWorktree({
    config: config(),
    prepared: { worktreePath: "/wt", branch: "b", head: "h", setup: "init.sh", setupOk: false, notes: "npm ci failed" },
    observed: { toplevel: "/wt", branch: "b", head: "h" },
    registered: [
      { path: "/repo", branch: "main" },
      { path: "/wt", branch: "b" },
    ],
    now: "t",
  });
  assert.equal(out.worktree?.ready, false);
  assert.match(out.problems.join(), /setup \(init.sh\) failed in \/wt: npm ci failed/);
});

// ---- The workflow body, driven with fakes of the globals T3 Code injects. The fake runs each
// effect in turn and awaits promises, so asynchronous steps really yield to the event loop.

class Stopped extends Error {}

type Fx = { readonly run: () => unknown; [Symbol.iterator](): Generator<unknown, any, any> };
const fx = (run: () => unknown): Fx => ({
  run,
  *[Symbol.iterator]() {
    return yield this;
  },
});
const drive = async (generator: Generator<unknown, unknown, unknown>): Promise<unknown> => {
  let next = generator.next();
  while (!next.done) next = generator.next(await (next.value as Fx).run());
  return next.value;
};
const some = (value: unknown) => ({ _tag: "Some", value });
const none = { _tag: "None" };

type AgentOutcome =
  | { outcome: "done"; value: unknown; thread?: { threadId: string } }
  | { outcome: "failed"; reason: string; thread?: { threadId: string } };

interface Fake {
  readonly agent: (name: string, options: Record<string, unknown>) => AgentOutcome | Promise<AgentOutcome>;
  readonly signal: (name: string) => { action: "continue" | "stop"; note?: string } | Promise<{ action: "continue" | "stop"; note?: string }>;
  readonly steps: Array<string>;
  readonly agents: Array<{ name: string; options: Record<string, unknown> }>;
  readonly runs?: () => Array<{ id: string; status: string }>;
}

type Workflow = {
  name: string;
  options: { onEnd: (input: unknown, end: { id: string }) => unknown };
  body: (input: unknown, run: { id: string }) => Promise<unknown>;
};

const loadWorkflow = async (fake: Fake, store = new Map<string, unknown>()) => {
  const anything: any = new Proxy(function () {}, { get: () => anything, apply: () => anything });
  const entry = (key: string) => ({
    get: fx(() => (store.has(key) ? some(store.get(key)) : none)),
    update: (fn: (current: unknown) => unknown) =>
      fx(() => {
        const next = fn(store.has(key) ? some(store.get(key)) : none);
        if (next === undefined) store.delete(key);
        else store.set(key, next);
        return next === undefined ? none : some(next);
      }),
  });
  const entries = (prefix: string) =>
    fx(() => [...store].filter(([key]) => key.startsWith(prefix)).map(([key, value]) => ({ key, value })));
  const agent = (name: string, options: Record<string, unknown>) =>
    fx(() => {
      fake.agents.push({ name, options });
      return fake.agent(name, options);
    });
  const g = globalThis as Record<string, unknown>;
  g.Schema = anything;
  g.Option = {
    isSome: (o: { _tag: string }) => o._tag === "Some",
    isNone: (o: { _tag: string }) => o._tag === "None",
    getOrUndefined: (o: { _tag: string; value?: unknown }) => (o._tag === "Some" ? o.value : undefined),
    getOrElse: (o: { _tag: string; value?: unknown }, orElse: () => unknown) => (o._tag === "Some" ? o.value : orElse()),
  };
  g.Effect = {
    fn: (body: (...args: Array<unknown>) => Generator<unknown, unknown, unknown>) => (...args: Array<unknown>) => drive(body(...args)),
    gen: (body: () => Generator<unknown, unknown, unknown>) => fx(() => drive(body())),
    try: ({ try: work, catch: wrap }: { try: () => unknown; catch: (error: unknown) => Error }) =>
      fx(() => {
        try {
          return work();
        } catch (error) {
          throw wrap(error);
        }
      }),
    fail: (error: unknown) =>
      fx(() => {
        throw error;
      }),
    tryPromise: ({ try: work, catch: wrap }: { try: () => Promise<unknown>; catch: (error: unknown) => Error }) =>
      fx(async () => {
        try {
          return await work();
        } catch (error) {
          throw wrap(error);
        }
      }),
  };
  g.T3 = {
    workflow: (name: string, options: unknown, body: unknown) => ({ name, options, body }),
    step: (name: string, _options: unknown, effect: Fx) =>
      fx(() => {
        fake.steps.push(name);
        return effect.run();
      }),
    agent: Object.assign(agent, { try: agent }),
    wait: (name: string) => fx(async () => some(await fake.signal(name))),
    title: () => fx(() => undefined),
    tags: () => fx(() => undefined),
    subject: () => fx(() => undefined),
    stop: (reason: string) =>
      fx(() => {
        throw new Stopped(reason);
      }),
    store: { entry, entries },
    runs: () => fx(() => fake.runs?.() ?? []),
  };
  const module = await import(`../skills/missions/runner/mission.ts?fake=${Math.random()}`);
  return module.default as Workflow;
};

const input = (dir: string, repository: string) => ({
  missionDir: dir,
  repository,
  baseRef: "main",
  orchestratorThread: "thread-1",
  workerModel: sonnet,
  validatorModel: gpt,
  helperModel: gpt,
});

// A stand-in for the `t3` CLI. `thread send`, like the real one, asks the running server to
// deliver the message and waits for its answer. The server lives in the test's own event loop, as
// T3 Code's does in the workflow's: a runner that blocked the event loop while the CLI ran would
// never get the answer, and the stand-in fails after five seconds. `thread show` and
// `workflow show` answer from t3-state.json, which a test changes with `threads` and `runs`.
const fakeT3 = async (root: string) => {
  const sent: Array<string> = [];
  const server = createServer((request, response) => {
    let body = "";
    request.setEncoding("utf8");
    request.on("data", (chunk: string) => (body += chunk));
    request.on("end", () => {
      sent.push(body);
      response.end("Queued.");
    });
  });
  await new Promise<void>((done) => server.listen(0, "127.0.0.1", done));
  const bin = join(root, "bin");
  const stateFile = join(root, "t3-state.json");
  const t3State = { threads: {} as Record<string, string>, unknownThread: "idle" as string | null, runs: {} as Record<string, unknown> };
  const save = () => writeFileSync(stateFile, JSON.stringify(t3State));
  save();
  mkdirSync(bin, { recursive: true });
  writeFileSync(
    join(bin, "t3"),
    `#!/usr/bin/env node
const http = require("node:http");
const fs = require("node:fs");
const [group, command, target] = process.argv.slice(2);
const state = JSON.parse(fs.readFileSync(${JSON.stringify(stateFile)}, "utf8"));
if (group === "thread" && command === "show") {
  const status = state.threads[target] ?? state.unknownThread;
  if (status === null) { process.stderr.write("Thread " + target + " is no longer available."); process.exit(1); }
  process.stdout.write(JSON.stringify({ thread: { threadId: target, status }, messages: [], error: null }));
  process.exit(0);
}
if (group === "workflow" && command === "show") {
  const steps = state.runs[target];
  if (steps === undefined) { process.stderr.write("no run " + target); process.exit(1); }
  process.stdout.write(JSON.stringify({ run: { runId: target }, steps }));
  process.exit(0);
}
if (group !== "thread" || command !== "send") { process.stderr.write("unexpected t3 call"); process.exit(1); }
let body = "";
process.stdin.setEncoding("utf8");
process.stdin.on("data", (chunk) => (body += chunk));
process.stdin.on("end", () => {
  const request = http.request({ host: "127.0.0.1", port: ${(server.address() as AddressInfo).port}, method: "POST", timeout: 5000 }, (response) => {
    response.resume();
    response.on("end", () => process.exit(0));
  });
  request.on("timeout", () => { process.stderr.write("the server did not answer"); process.exit(3); });
  request.on("error", (error) => { process.stderr.write(error.message); process.exit(2); });
  request.end(body);
});
`,
    { mode: 0o755 },
  );
  return {
    bin,
    sent,
    threads: (threads: Record<string, string>, unknownThread: string | null = "idle") => {
      t3State.threads = threads;
      t3State.unknownThread = unknownThread;
      save();
    },
    runs: (runs: Record<string, unknown>) => {
      t3State.runs = runs;
      save();
    },
    close: () => new Promise<void>((done) => server.close(() => done())),
  };
};

const withPath = async <A>(bin: string, work: () => Promise<A>): Promise<A> => {
  const previous = process.env.PATH;
  process.env.PATH = `${bin}:${previous}`;
  try {
    return await work();
  } finally {
    process.env.PATH = previous;
  }
};

const gitRepo = (root: string) => {
  const repo = join(root, "repo");
  mkdirSync(repo);
  git(repo, "init", "-q", "-b", "main");
  git(repo, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "--allow-empty", "-m", "init");
  const wt = join(root, "wt");
  git(repo, "worktree", "add", "-q", "-b", "mission/m1", wt);
  return { repo, wt, head: git(wt, "rev-parse", "HEAD"), wtReal: realpathSync(wt) };
};

// Findings 1 and 5: notifications go through an asynchronous `t3` call the server answers, and
// every handoff names its worker thread for scrutiny.
test("the workflow body runs a mission end to end: prepare, work, validators, handback, completion", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt, head, wtReal } = gitRepo(root);
    let bSessions = 0;
    let scrutinyBrief = "";
    const fake: Fake = {
      steps: [],
      agents: [],
      agent: (name, options) => {
        const thread = { threadId: `thread-${name}` };
        if (name.endsWith("/prepare")) {
          return { outcome: "done", value: { worktreePath: wt, branch: "mission/m1", head, setup: "none", setupOk: true, notes: "" }, thread };
        }
        const brief = String(options.brief);
        if (brief.includes('"id": "b"') && ++bSessions === 1) {
          // The first session of b fails and also edits features.json, which the runner undoes.
          writeFileSync(join(dir, "features.json"), "{}");
          return { outcome: "done", value: handoff({ successState: "failure" }, { whatWasLeftUndone: "all of it" }), thread };
        }
        if (brief.includes("Read and follow the scrutiny-validator guide at ")) {
          scrutinyBrief = brief;
          const accepted = loadState(dir).accepted;
          for (const id of ["a", "b"]) {
            writeAtomic(join(dir, "validation", "m1", "scrutiny", "reviews", `${id}.json`), reviewReport(id, join(dir, accepted[id]!)));
          }
        }
        if (brief.includes("Read and follow the user-testing-validator guide at ")) {
          writeFileSync(
            join(dir, "validation-state.json"),
            JSON.stringify({ assertions: { "VAL-API-001": { status: "passed" }, "VAL-API-002": { status: "passed" } } }),
          );
        }
        return { outcome: "done", value: handoff({ commitId: head, repoPath: wt }), thread };
      },
      signal: (name) => {
        // The orchestrator deals with the handoff by dismissing its item, then continues.
        const open = loadState(dir).unresolved!;
        const file = join(dir, open.handoffPath);
        const saved = JSON.parse(readFileSync(file, "utf8"));
        const dismissed = open.items.map((item) => ({ item, reason: `retry (${name})` }));
        writeFileSync(file, JSON.stringify({ ...saved, dismissed }));
        return { action: "continue" };
      },
    };
    const wf = await loadWorkflow(fake);
    assert.equal(wf.name, "mission");
    const result = await withPath(t3.bin, () => wf.body({ ...input(dir, repo), agentTimeout: "90 minutes" }, { id: "run-1" }));
    assert.deepEqual(result, { mission: basename(root), outcome: "complete", features: 4, rounds: 7 });

    // Who ran where: prepare in a new worktree, everything else bound to it, validators on gpt.
    const runs = fake.agents.map((a) => ({
      name: a.name,
      model: (a.options.model as { model: string }).model,
      workspace: (a.options.workspace as { type: string }).type,
    }));
    assert.deepEqual(runs, [
      { name: "round/1/prepare", model: sonnet.model, workspace: "worktree" },
      { name: "round/2/agent", model: sonnet.model, workspace: "existing_worktree" },
      { name: "round/3/agent", model: sonnet.model, workspace: "existing_worktree" },
      { name: "round/4/agent", model: sonnet.model, workspace: "existing_worktree" },
      { name: "round/5/agent", model: gpt.model, workspace: "existing_worktree" },
      { name: "round/6/agent", model: gpt.model, workspace: "existing_worktree" },
    ]);
    // Only a validator may end a turn while its helpers run and hand off from a later one.
    assert.deepEqual(fake.agents.slice(1).map((a) => a.options.quiet), [undefined, undefined, undefined, "90 minutes", "90 minutes"]);
    assert.ok(fake.agents.slice(1).every((a) => (a.options.workspace as { worktreePath: string }).worktreePath === wtReal));
    assert.ok(fake.steps.includes("handback/1"));

    assert.deepEqual(statuses(readFileSync(join(dir, "features.json"), "utf8")), [
      "a:completed",
      "b:completed/1",
      "scrutiny-validator-m1:completed",
      "user-testing-validator-m1:completed",
    ]);
    assert.deepEqual(readdirSync(join(dir, "handoffs")).sort(), [
      "a-1.json",
      "b-1.json",
      "b-2.json",
      "scrutiny-validator-m1-1.json",
      "user-testing-validator-m1-1.json",
    ]);
    const b1 = JSON.parse(readFileSync(join(dir, "handoffs", "b-1.json"), "utf8"));
    assert.match(JSON.stringify(b1.handoff.discoveredIssues), /changed features.json/);
    assert.equal(b1.workerThread, "thread-round/3/agent");
    assert.deepEqual(loadState(dir).validated, ["m1"]);
    // Scrutiny gets the exact handoff that completed each feature.
    assert.ok(scrutinyBrief.includes(`- a: handoff ${join(dir, "handoffs", "a-1.json")}`));
    assert.ok(scrutinyBrief.includes(`- b: handoff ${join(dir, "handoffs", "b-2.json")}`));

    // Both notifications reached the server while the run was going, each once.
    assert.equal(t3.sent.length, 2);
    assert.match(t3.sent[0]!, /handed back \(handoff\)/);
    assert.match(t3.sent[0]!, /--wait 'orchestrator\/1'/);
    assert.match(t3.sent[1]!, /is complete/);
    assert.deepEqual(loadState(dir).notified, ["run-1/orchestrator/1", "run-1/complete"]);
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

test("the workflow body stops at once when the validator model is the worker model", async () => {
  const fake: Fake = { steps: [], agents: [], agent: () => assert.fail("no agent may run"), signal: () => assert.fail("no wait") };
  const wf = await loadWorkflow(fake);
  await assert.rejects(
    wf.body(
      { missionDir: "/m/mission", repository: "/r", baseRef: "main", orchestratorThread: "t", workerModel: sonnet, validatorModel: sonnet, helperModel: gpt },
      { id: "run-2" },
    ),
    (error: Error) => error instanceof Stopped && /validatorModel must differ/.test(error.message),
  );
  assert.deepEqual(fake.steps, []);
  assert.ok(!existsSync("/m/mission/runner-state.json"));
});

// ---- Finding 1: notifications

test("a notification step that runs again does not send the same notification twice", async () => {
  const dir = missionDir();
  try {
    let sends = 0;
    const send = async () => {
      sends += 1;
    };
    assert.equal(await notifyOnce(dir, "run-1/orchestrator/1", send), "sent");
    assert.equal(await notifyOnce(dir, "run-1/orchestrator/1", send), "already sent");
    assert.equal(await notifyOnce(dir, "run-1/orchestrator/2", send), "sent");
    assert.equal(sends, 2);
    // A failed send records nothing, so the step's retry sends it.
    await assert.rejects(notifyOnce(dir, "run-1/complete", async () => Promise.reject(new Error("down"))), /down/);
    assert.ok(!loadState(dir).notified.includes("run-1/complete"));
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

test("runAsync lets the event loop run while the program waits, and reports a failure", async () => {
  let ticks = 0;
  const timer = setInterval(() => (ticks += 1), 10);
  try {
    const out = await runAsync(process.execPath, ["-e", "setTimeout(() => process.stdout.write(require('fs').readFileSync(0, 'utf8')), 200)"], { cwd: tmpdir(), input: "hello" });
    assert.equal(out, "hello");
    assert.ok(ticks >= 5, `the event loop ran ${ticks} times`);
  } finally {
    clearInterval(timer);
  }
  await assert.rejects(runAsync(process.execPath, ["-e", "process.stderr.write('nope'); process.exit(4)"], { cwd: tmpdir() }), /failed: nope/);
});

// ---- Finding 2: one run per mission folder

// Makes every mission lock key read as held by `owner` until a run writes it.
const seedLock = (store: Map<string, unknown>, owner: string) => {
  const has = store.has.bind(store);
  const get = store.get.bind(store);
  const isLock = (key: string) => key.startsWith("mission/lock/");
  store.has = (key: string) => has(key) || isLock(key);
  store.get = (key: string) => (has(key) ? get(key) : isLock(key) ? owner : undefined);
};

class Started extends Error {}

const lockFake = (runs: () => Array<{ id: string; status: string }>): Fake => ({
  steps: [],
  agents: [],
  // A run that gets the lock goes on to prepare the worktree; the test ends it there.
  agent: () => {
    throw new Started("took the lock");
  },
  signal: () => assert.fail("no wait"),
  runs,
});

test("a second run on the same mission folder, through another path, stops while the first holds it", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt, head } = gitRepo(root);
    symlinkSync(root, join(tmpdir(), `${basename(root)}-link`));
    const aliased = join(tmpdir(), `${basename(root)}-link`, "mission");
    const store = new Map<string, unknown>();
    let second: unknown = null;
    const fakeB: Fake = { steps: [], agents: [], agent: () => assert.fail("run B may not start an agent"), signal: () => assert.fail("no wait"), runs: () => [{ id: "run-A", status: "running" }] };
    const fakeA: Fake = {
      steps: [],
      agents: [],
      agent: async (name) => {
        if (name.endsWith("/prepare")) {
          // While run A works, run B starts on the same folder through a symlink.
          const wfB = await loadWorkflow(fakeB, store);
          second = await wfB.body(input(aliased, repo), { id: "run-B" }).catch((error: Error) => error);
          return { outcome: "done", value: { worktreePath: wt, branch: "mission/m1", head, setup: "none", setupOk: true, notes: "" } };
        }
        return { outcome: "failed", reason: "enough" };
      },
      signal: () => ({ action: "stop", note: "done testing" }),
      runs: () => [],
    };
    const wfA = await loadWorkflow(fakeA, store);
    await withPath(t3.bin, () => wfA.body(input(dir, repo), { id: "run-A" })).catch(() => undefined);
    assert.ok(second instanceof Stopped);
    assert.match((second as Error).message, /run run-A still holds the mission lock/);
    assert.deepEqual([...store.values()], ["run-A"]);
    // Run A's end releases its own lock and no other.
    store.set("mission/lock/other", "run-Z");
    await drive((function* () {
      return yield wfA.options.onEnd(input(dir, repo), { id: "run-A" }) as Fx;
    })());
    assert.deepEqual([...store.entries()], [["mission/lock/other", "run-Z"]]);
    rmSync(join(tmpdir(), `${basename(root)}-link`));
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

test("the lock decision reads the lock's current value: a run that took it after the list keeps it", async () => {
  const dir = missionDir();
  try {
    const store = new Map<string, unknown>();
    // The lock is free when run-1 lists the runs; run-late takes it right after.
    const wf = await loadWorkflow(lockFake(() => (seedLock(store, "run-late"), [])), store);
    const outcome = await wf.body(input(dir, "/nowhere"), { id: "run-1" }).catch((error: Error) => error);
    assert.ok(outcome instanceof Stopped);
    assert.match(outcome.message, /run run-late still holds the mission lock/);
    assert.match(outcome.message, /t3 workflow store delete 'mission\/lock\/[0-9a-f]{16}'/);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

test("a cancelled owner keeps the lock until its cleanup releases it; an ended owner gives it up", async () => {
  for (const [status, takes] of [["cancelled", false], ["running", false], ["waiting", false], ["paused", false], ["completed", true], ["stopped", true]] as const) {
    const dir = missionDir();
    try {
      const store = new Map<string, unknown>();
      seedLock(store, "run-0");
      const wf = await loadWorkflow(lockFake(() => [{ id: "run-0", status }]), store);
      const outcome = await wf.body(input(dir, "/nowhere"), { id: "run-1" }).catch((error: Error) => error);
      if (takes) assert.ok(outcome instanceof Started, status);
      else assert.match((outcome as Error).message, /run run-0 still holds the mission lock/, status);
    } finally {
      rmSync(dirname(dir), { recursive: true, force: true });
    }
  }
});

// ---- Finding 3: a session an earlier run left open

test("a replacement run restores features.json from the interrupted session before reading it", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir });
    commitFiles(dir, { ...emptyState(), worktree }, null);
    assert.equal(planStep(cfg, registered(dir)).kind, "run");
    const before = loadState(dir).active!.snapshot;
    // The worker marks its own feature completed, then the run is cancelled before applying.
    writeFileSync(join(dir, "features.json"), text([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]));
    const next = planStep(cfg, registered(dir));
    assert.equal(next.kind, "handback");
    assert.match(JSON.stringify(next), /session 1 of feature a ended without a result.*restored the copy/);
    assert.equal(readFileSync(join(dir, "features.json"), "utf8"), before);
    assert.equal(loadState(dir).active, null);
    // Finding 4 of the recheck: a replay of that plan step still hands back the warning, which
    // stays until the orchestrator answers it with continue.
    const replayed = planStep(cfg, registered(dir));
    assert.deepEqual(replayed, next);
    acknowledgeWarnings(dir, next.kind === "handback" ? next.reasons : []);
    // After continue, feature a starts again from scratch instead of counting as completed.
    const again = planStep(cfg, registered(dir));
    assert.equal(again.kind === "run" && again.featureId, "a");
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

// ---- Finding 4: validators and work added to their milestone

test("validators wait while implementation work in their milestone is open", () => {
  const added = injectValidators([feature("a", { status: "completed" })], emptyState(), config());
  // A new feature joins m1 after the validators were added, below them.
  const features = [...added.features, feature("late")];
  assert.equal(nextFeature(features)?.id, "late");
  const finished = features.map((f) => (isValidatorId(f.id) ? { ...f, status: "completed" as const } : f));
  assert.deepEqual(markValidated(finished, added.state).validated, []);
});

const isValidatorId = (id: string) => id.startsWith("scrutiny-validator-") || id.startsWith("user-testing-validator-");

test("new work after scrutiny passed sends scrutiny back to pending and defers user testing", () => {
  const added = injectValidators([feature("a", { status: "completed", fulfills: ["VAL-API-001"] })], emptyState(), config());
  const state: RunnerState = { ...added.state, worktree };
  // Scrutiny passed and went to the bottom; user testing is still pending; then work lands in m1.
  const [scrutiny, userTesting, a] = added.features;
  const features = [userTesting!, a!, { ...scrutiny!, status: "completed" as const }, feature("late", { fulfills: ["VAL-API-002"] })];
  const out = repend(features, state);
  assert.deepEqual(out.repended, ["scrutiny-validator-m1"]);
  assert.deepEqual(out.features.map((f) => `${f.id}:${f.status}`), [
    "scrutiny-validator-m1:pending",
    "user-testing-validator-m1:pending",
    "a:completed",
    "late:pending",
  ]);
  const planned = planRound(snapshot(features, { state }), config());
  assert.equal(planned.plan.kind === "run" && planned.plan.featureId, "late");
  assert.deepEqual(statuses(planned.featuresText).slice(0, 2), ["scrutiny-validator-m1:pending", "user-testing-validator-m1:pending"]);
  assert.deepEqual(planned.state.validated, []);
});

test("a milestone whose validators all passed refuses new work and names the follow-up milestone", () => {
  const state: RunnerState = {
    ...emptyState(),
    worktree,
    injected: [{ milestone: "m1", validators: [{ id: "scrutiny-validator-m1", skillName: "scrutiny-validator" }] }],
    validated: ["m1"],
  };
  const features = [
    feature("a", { status: "completed", fulfills: ["VAL-API-001"] }),
    feature("scrutiny-validator-m1", { skillName: "scrutiny-validator", status: "completed" }),
    feature("late", { fulfills: ["VAL-API-002"] }),
  ];
  const planned = planRound(snapshot(features, { state }), config());
  assert.equal(planned.plan.kind, "handback");
  assert.match(JSON.stringify(planned.plan), /closed to additions, so move the work to a follow-up milestone/);
});

test("a milestone records its features when it closes and refuses any later one, whatever its status", () => {
  const added = injectValidators([feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] })], emptyState(), config());
  const finished = added.features.map((f) => ({ ...f, status: "completed" as const }));
  const closed = markValidated(finished, added.state);
  assert.deepEqual(closed.validated, ["m1"]);
  assert.deepEqual(closed.closed.m1, ["scrutiny-validator-m1", "user-testing-validator-m1", "a"]);
  // A feature added already completed or cancelled, or moved in from another milestone, is refused.
  for (const late of [feature("late", { status: "completed" }), feature("late", { status: "cancelled" })]) {
    const planned = planRound(snapshot([...finished, late], { state: { ...closed, worktree } }), config());
    assert.equal(planned.plan.kind, "handback", late.status);
    assert.match(JSON.stringify(planned.plan), /late joined milestone m1 after it was validated/);
  }
  assert.deepEqual(planRound(snapshot(finished, { state: { ...closed, worktree } }), config()).plan, { kind: "complete" });
});

// ---- Finding 5: scrutiny evidence

test("scrutiny passes only with a review report for every completed feature of its milestone", () => {
  const added = injectValidators([feature("a", { status: "completed" }), feature("b", { status: "completed" })], emptyState(), config({ skipUserTesting: true }));
  assert.deepEqual(expectedReviews(added.features, "m1"), ["a", "b"]);
  const state = running(added.features, "scrutiny-validator-m1", { injected: added.state.injected });
  const accepted = { a: "handoffs/a-1.json", b: "handoffs/b-2.json" };
  const withAccepted = { ...state, accepted };
  const run = (reviewReports: Record<string, string | null>) =>
    applyResult({ state: withAccepted, currentFeaturesText: state.active!.snapshot, result: { outcome: "done", value: handoff() }, commitExists: null, maxAttempts: 3, now: "t", reviewReports, workerThread: "thread-9" });
  const good = (id: "a" | "b") => reviewReport(id, `/work/m1/mission/${accepted[id]}`);
  const missing = run({ a: good("a"), b: null });
  assert.equal(missing.decision.completed, false);
  assert.match(missing.decision.reasons.join(), /without a usable review report in validation\/m1\/scrutiny\/reviews: b\.json is missing or not a file/);
  assert.equal(missing.handoff.workerThread, "thread-9");
  // Placeholders do not count: invalid JSON, another feature's report, or a stale handoff.
  assert.match(run({ a: good("a"), b: "not json" }).decision.reasons.join(), /b\.json is not valid JSON/);
  assert.match(run({ a: good("a"), b: good("a") }).decision.reasons.join(), /b\.json names feature "a"/);
  assert.match(
    run({ a: good("a"), b: reviewReport("b", "/work/m1/mission/handoffs/b-1.json") }).decision.reasons.join(),
    /b\.json does not name the accepted handoff handoffs\/b-2\.json/,
  );
  // Recheck 2: identity alone is not a review; the verdict and review fields must be there.
  const bare = JSON.stringify({ featureId: "b", handoffPath: `/work/m1/mission/${accepted.b}` });
  assert.match(
    run({ a: good("a"), b: bare }).decision.reasons.join(),
    /b\.json lacks status \("pass" or "fail"\), reviewedAt, diffReviewed, transcriptSkeletonReviewed: true, codeReview\.summary, codeReview\.issues, sharedStateObservations, summary/,
  );
  assert.match(run({ a: good("a"), b: reviewReport("b", `/work/m1/mission/${accepted.b}`, { status: "ok" }) }).decision.reasons.join(), /b\.json lacks status/);
  assert.equal(run({ a: good("a"), b: good("b") }).decision.completed, true);
});

test("a review report path that is a directory does not count", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir, skipUserTesting: true });
    const done = [feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] })];
    writeFileSync(join(dir, "features.json"), text(done));
    commitFiles(dir, { ...emptyState(), worktree }, null);
    const plan = planStep(cfg, registered(dir));
    assert.equal(plan.kind === "run" && plan.featureId, "scrutiny-validator-m1");
    mkdirSync(join(dir, "validation", "m1", "scrutiny", "reviews", "a.json"), { recursive: true });
    const decision = applyStep({ config: cfg, featureId: "scrutiny-validator-m1", number: 1, result: { outcome: "done", value: handoff() }, commitExists: () => true, now: "t" });
    assert.equal(decision.completed, false);
    assert.match(decision.reasons.join(), /a\.json is missing or not a file/);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

test("the scrutiny brief names each feature's accepted handoff and report path", () => {
  const brief = sessionBrief({
    config: config(),
    feature: feature("scrutiny-validator-m1", { skillName: "scrutiny-validator" }),
    number: 1,
    worktree,
    worktreePath: "/wt",
    earlier: [],
    reviews: [
      { featureId: "a", handoffPath: "handoffs/a-2.json", problem: null },
      { featureId: "b", handoffPath: null, problem: "b.json is missing or not a file" },
    ],
  });
  assert.ok(brief.includes("- a: handoff /work/m1/mission/handoffs/a-2.json; report /work/m1/mission/validation/m1/scrutiny/reviews/a.json (usable)"));
  assert.ok(brief.includes("- b: handoff none recorded"));
  assert.ok(brief.includes("(review needed: b.json is missing or not a file)"));
  assert.match(brief, /`workerThread`/);
});

// ---- Finding 7: attempt limit

test("a feature that used its attempts is not dispatched again without a recorded retry", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir, maxAttempts: 1 });
    commitFiles(dir, { ...emptyState(), worktree }, null);
    assert.equal(planStep(cfg, registered(dir)).kind, "run");
    applyStep({ config: cfg, featureId: "a", number: 1, result: { outcome: "done", value: handoff({ successState: "failure" }) }, commitExists: () => true, now: "t" });
    const file = join(dir, "handoffs", "a-1.json");
    const saved = JSON.parse(readFileSync(file, "utf8"));
    writeFileSync(file, JSON.stringify({ ...saved, dismissed: [{ item: "outcome", reason: "looked at it" }] }));
    // A plain continue is refused: the limit holds.
    const refused = planStep(cfg, registered(dir));
    assert.equal(refused.kind, "handback");
    assert.equal(refused.kind === "handback" && refused.about, "attempts");
    assert.match(JSON.stringify(refused), /feature a used 1 of 1 attempts/);
    assert.equal(refused.kind === "handback" && refused.handoffPath, "handoffs/a-1.json");
    assert.equal(loadState(dir).active, null);
    // The orchestrator records why one more attempt is worth it; the next session runs.
    writeFileSync(file, JSON.stringify({ ...saved, dismissed: [{ item: "outcome", reason: "looked at it" }], retry: { reason: "fixed the fixture" } }));
    const again = planStep(cfg, registered(dir));
    assert.equal(again.kind === "run" && again.number, 2);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

// ---- Finding 9: briefs and handbacks name the T3 inputs

test("the worker brief names the ledger with promise.md and plan.md, not mission.md", () => {
  const brief = sessionBrief({ config: config(), feature: feature("a"), number: 1, worktree, worktreePath: "/wt", earlier: [] });
  assert.ok(brief.includes("The ledger ({ledgerDir}) is /work/m1/ledger: promise.md is the approved proposal and plan.md"));
  assert.doesNotMatch(brief, /mission\.md/);
});

test("a repeated handback carries the handoff path and its open items", () => {
  const features = [feature("a", { fulfills: ["VAL-API-001", "VAL-API-002"] })];
  const open = { featureId: "a", handoffPath: "handoffs/a-1.json", featuresHash: hash(text(features)), items: ["discoveredIssues[0]"] };
  const planned = planRound(snapshot(features, { state: { ...emptyState(), worktree, unresolved: open }, unresolvedHandoffText: "{}" }), config());
  assert.equal(planned.plan.kind, "handback");
  if (planned.plan.kind !== "handback") return;
  const message = handbackMessage({ runId: "run-7", wait: "orchestrator/3", missionDir: "/work/m1/mission", maxAttempts: 3, ...planned.plan });
  assert.match(message, /Handoff: \/work\/m1\/mission\/handoffs\/a-1\.json/);
  assert.ok(message.includes('{"dismissed":[{"item":"discoveredIssues[0]","reason":"<why no action is needed>"}]}'));
  assert.match(message, /Start a new run only after this run has ended/);
});

// ---- Finding 10: README gate

test("completion needs a completed README feature or the user's waiver in promise.md", () => {
  const done = [feature("a", { status: "completed" })];
  assert.match(readmeProblems(done, "# Promise\n", {}).join(), /no README operation: add a final feature with "readme": true/);
  assert.deepEqual(readmeProblems(done, "# Promise\n\nREADME waived: the user said the README stays as is.\n", {}), []);
  const readme = [...done, feature("readme", { readme: true, status: "completed" })];
  assert.deepEqual(readmeProblems(readme, null, { readme: true }), []);
  assert.match(readmeProblems(readme, null, { readme: false }).join(), /README feature readme is completed, but its commit changed no README file/);
  assert.match(readmeProblems([...done, feature("readme", { readme: true, status: "cancelled" })], null, {}).join(), /README feature readme is not completed/);
  assert.match(parseFeatures(text([feature("x", { readme: "yes" as never })])).problems.join(), /readme must be true or false/);

  const state: RunnerState = { ...emptyState(), worktree, injected: [{ milestone: "m1", validators: [] }], validated: ["m1"] };
  const features = [feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] })];
  const planned = planRound(snapshot(features, { state, promiseText: "# Promise\n" }), config());
  assert.equal(planned.plan.kind === "handback" && planned.plan.about, "completion");
  const withReadme = [...features, feature("readme", { readme: true, status: "completed", milestone: "m1" })];
  assert.deepEqual(planRound(snapshot(withReadme, { state, promiseText: null, readmeChanged: { readme: true } }), config()).plan, { kind: "complete" });
  assert.equal(planRound(snapshot(withReadme, { state, promiseText: null, readmeChanged: { readme: false } }), config()).plan.kind, "handback");
});

test("git worktree list output is read with each branch, main checkout first", () => {
  assert.deepEqual(parseWorktreeList("worktree /nonexistent/repo\nHEAD abc\nbranch refs/heads/main\n\nworktree /nonexistent/wt\nHEAD def\ndetached\n"), [
    { path: "/nonexistent/repo", branch: "main" },
    { path: "/nonexistent/wt", branch: null },
  ]);
});

// ---- Recheck 1: a cancelled run keeps the lock until its workers are confirmed stopped

const endRun = (wf: Workflow, payload: unknown, end: { id: string; outcome: string }) =>
  drive(
    (function* () {
      return yield wf.options.onEnd(payload, end as never) as Fx;
    })(),
  );

test("a cancelled run releases the mission lock only once the worker threads themselves report an ended turn", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const store = new Map<string, unknown>([["mission/lock/abc", "run-A"]]);
    const wf = await loadWorkflow(lockFake(() => []), store);
    const payload = input(dir, root);
    // T3 Code asked round 2's worker to stop and marked its step failed, but the turn still runs.
    t3.runs({
      "run-A": [
        { name: "lock", kind: "step", status: "completed", threadId: null },
        { name: "round/1/agent", kind: "agent", status: "completed", threadId: "thread-done" },
        { name: "round/2/agent", kind: "agent", status: "failed", threadId: "thread-w" },
        { name: "onEnd", kind: "step", status: "running", threadId: null },
      ],
    });
    t3.threads({ "thread-w": "running" });
    await assert.rejects(
      withPath(t3.bin, () => endRun(wf, payload, { id: "run-A", outcome: "cancelled" })),
      /lock stays with run run-A: worker thread thread-w \(step round\/2\/agent of run run-A\) is still running/,
    );
    assert.equal(store.get("mission/lock/abc"), "run-A");
    // A thread whose status T3 Code cannot give keeps the lock too.
    t3.threads({}, null);
    await assert.rejects(
      withPath(t3.bin, () => endRun(wf, payload, { id: "run-A", outcome: "cancelled" })),
      /could not tell whether worker thread thread-w/,
    );
    assert.equal(store.get("mission/lock/abc"), "run-A");
    // A later cleanup try, once the turn ended, releases it.
    t3.threads({ "thread-w": "interrupted" });
    await withPath(t3.bin, () => endRun(wf, payload, { id: "run-A", outcome: "cancelled" }));
    assert.equal(store.has("mission/lock/abc"), false);
    // A run that ended any other way with no session left open needs no check (the guard `t3`
    // on PATH would fail it).
    store.set("mission/lock/abc", "run-B");
    await endRun(wf, payload, { id: "run-B", outcome: "stopped" });
    assert.equal(store.has("mission/lock/abc"), false);
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Recheck 2: one retry decision, one session

test("a retry decision authorizes one dispatch; a replay of that dispatch reuses it", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir, maxAttempts: 1 });
    commitFiles(dir, { ...emptyState(), worktree }, null);
    assert.equal(planStep(cfg, registered(dir), "run-1/round/1").kind, "run");
    applyStep({ config: cfg, featureId: "a", number: 1, result: { outcome: "done", value: handoff({ successState: "failure" }) }, commitExists: () => true, now: "t" });
    const file = join(dir, "handoffs", "a-1.json");
    const saved = JSON.parse(readFileSync(file, "utf8"));
    const decide = (reason: string) =>
      writeFileSync(file, JSON.stringify({ ...saved, dismissed: [{ item: "outcome", reason: "seen" }], retry: { reason } }));
    decide("fixed the fixture");
    const first = planStep(cfg, registered(dir), "run-1/round/3");
    assert.equal(first.kind === "run" && first.number, 2);
    // The step runs again after a crash: the same dispatch keeps its reservation.
    const replay = planStep(cfg, registered(dir), "run-1/round/3");
    assert.equal(replay.kind === "run" && replay.number, 2);
    // Session 2 ends without a handoff (run cancelled); a new run must not reuse the decision.
    const later = planStep(cfg, registered(dir), "run-2/round/1");
    assert.equal(later.kind === "handback" && later.about, "attempts");
    assert.match(JSON.stringify(later), /retry decision in handoffs\/a-1\.json was already used/);
    // A new reason is a new decision.
    decide("the service is back");
    const renewed = planStep(cfg, registered(dir), "run-2/round/2");
    assert.equal(renewed.kind === "run" && renewed.number, 2);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

// ---- Recheck 4: the recovery warning survives replays until continue answers it

test("every handback repeats the recovery warning until the orchestrator answers continue", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt } = gitRepo(root);
    const wtReal = realpathSync(wt);
    // An earlier run left session 1 of feature a open, and its worker changed features.json.
    const runner = text([feature("a", { status: "in_progress", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]);
    commitFiles(dir, { ...emptyState(), worktree, active: { featureId: "a", number: 1, snapshot: runner, runId: "run-0", step: "round/2/agent" } }, runner);
    t3.runs({ "run-0": [{ name: "round/2/agent", kind: "agent", status: "failed", threadId: "thread-old" }] });
    writeFileSync(join(dir, "features.json"), text([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]));
    let waits = 0;
    const fake: Fake = {
      steps: [],
      agents: [],
      agent: () => ({ outcome: "failed", reason: "no worker today" }),
      signal: () => (++waits === 1 ? { action: "continue" } : { action: "stop", note: "enough" }),
    };
    const wf = await loadWorkflow(fake);
    const outcome = await withPath(t3.bin, () => wf.body(input(dir, repo), { id: "run-3" })).catch((error: Error) => error);
    assert.ok(outcome instanceof Stopped);
    assert.equal(t3.sent.length, 2);
    assert.match(t3.sent[0]!, /handed back \(resume\)[\s\S]*session 1 of feature a ended without a result/);
    // Answered with continue, so the next handback no longer carries it.
    assert.doesNotMatch(t3.sent[1]!, /ended without a result/);
    assert.deepEqual(loadState(dir).warnings, []);
    assert.ok(fake.steps.includes("handback/1/acknowledged"));
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Recheck 5: the README feature's commit must change a README file

test("a completed README feature counts only when its accepted commit changed a README file", () => {
  const dir = missionDir();
  const root = dirname(dir);
  try {
    const { repo, wt } = gitRepo(root);
    const commit = (file: string) => {
      writeFileSync(join(wt, file), `${file}\n`);
      git(wt, "add", file);
      git(wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", file);
      return git(wt, "rev-parse", "HEAD");
    };
    const codeOnly = commit("app.js");
    const readmeCommit = commit("README.md");
    const features = [feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] }), feature("docs", { readme: true, status: "completed" })];
    writeFileSync(join(dir, "features.json"), text(features));
    const check = (commitId: string) => {
      writeAtomic(join(dir, "handoffs", "docs-1.json"), JSON.stringify({ featureId: "docs", commitId }));
      commitFiles(dir, { ...emptyState(), worktree, accepted: { docs: "handoffs/docs-1.json" } }, null);
      return readSnapshot({ missionDir: dir, repository: repo }).readmeChanged.docs;
    };
    assert.equal(check(codeOnly), false);
    assert.equal(check(readmeCommit), true);
    assert.equal(check("0000000000000000000000000000000000000000"), false);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Round 3, item 1: no restore, dispatch or lock release while a worker's turn may still run

test("a session that returns failed while its thread still runs stays open, unapplied, until the thread ends or is vouched for", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt } = gitRepo(root);
    commitFiles(dir, { ...emptyState(), worktree }, null);
    const workerEdit = text([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]);
    // T3 Code marked the agent step failed (a timeout), but the worker's turn goes on, and it has
    // already edited features.json.
    t3.threads({ "thread-slow": "running" });
    const waits: Array<string> = [];
    const fake: Fake = {
      steps: [],
      agents: [],
      agent: () => {
        if (fake.agents.length > 1) return { outcome: "failed", reason: "no worker today" };
        writeFileSync(join(dir, "features.json"), workerEdit);
        return { outcome: "failed", reason: "timed out", thread: { threadId: "thread-slow" } };
      },
      signal: (name) => {
        waits.push(name);
        if (waits.length <= 2) {
          // Handbacks 1 and 2 are about the worker: the session is still open and unapplied.
          assert.equal(fake.agents.length, 1);
          assert.equal(readFileSync(join(dir, "features.json"), "utf8"), workerEdit);
          assert.equal(loadState(dir).active?.featureId, "a");
          assert.equal(existsSync(join(dir, "handoffs", "a-1.json")), false);
          return waits.length === 1 ? { action: "continue" } : ({ action: "continue", workerStopped: ["thread-slow"] } as never);
        }
        if (waits.length === 3) {
          // Once vouched for, the session is applied: the worker's edit undone, the attempt counted.
          assert.deepEqual(statuses(readFileSync(join(dir, "features.json"), "utf8")), ["a:pending/1", "b:pending"]);
          const open = loadState(dir).unresolved!;
          const file = join(dir, open.handoffPath);
          const saved = JSON.parse(readFileSync(file, "utf8"));
          assert.equal(saved.workerThread, "thread-slow");
          writeFileSync(file, JSON.stringify({ ...saved, dismissed: open.items.map((item) => ({ item, reason: "seen" })) }));
          return { action: "continue" };
        }
        return { action: "stop", note: "enough" };
      },
    };
    const wf = await loadWorkflow(fake);
    const outcome = await withPath(t3.bin, () => wf.body(input(dir, repo), { id: "run-1" })).catch((error: Error) => error);
    assert.ok(outcome instanceof Stopped);
    assert.deepEqual(waits, ["orchestrator/1", "orchestrator/2", "orchestrator/3", "orchestrator/4"]);
    assert.equal(fake.agents.length, 2);
    assert.match(t3.sent[0]!, /handed back \(worker\)[\s\S]*worker thread thread-slow \(session 1 of feature a\) is still running/);
    assert.match(t3.sent[0]!, /t3 thread show/);
    assert.match(t3.sent[0]!, /"workerStopped":\["thread-slow"\]/);
    // A plain continue while the thread still runs hands back again.
    assert.match(t3.sent[1]!, /handed back \(worker\)[\s\S]*thread-slow/);
    assert.match(t3.sent[2]!, /handed back \(handoff\)[\s\S]*timed out/);
    // The vouched thread is not asked about again at the next round.
    assert.equal(loadState(dir).lastSession, null);
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

test("a session whose thread reports an unknown status is not applied; one whose turn ended is", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt } = gitRepo(root);
    commitFiles(dir, { ...emptyState(), worktree }, null);
    t3.threads({}, null);
    let checks = 0;
    const fake: Fake = {
      steps: [],
      agents: [],
      agent: () => ({ outcome: "failed", reason: "the agent's turn was cut short", thread: { threadId: "thread-lost" } }),
      signal: () => {
        checks += 1;
        if (checks === 1) {
          assert.equal(existsSync(join(dir, "handoffs", "a-1.json")), false);
          // The orchestrator checks the thread itself; T3 Code now reports the turn ended.
          t3.threads({ "thread-lost": "interrupted" });
          return { action: "continue" };
        }
        return { action: "stop", note: "enough" };
      },
    };
    const wf = await loadWorkflow(fake);
    const outcome = await withPath(t3.bin, () => wf.body(input(dir, repo), { id: "run-1" })).catch((error: Error) => error);
    assert.ok(outcome instanceof Stopped);
    assert.match(t3.sent[0]!, /handed back \(worker\)[\s\S]*could not tell whether worker thread thread-lost \(session 1 of feature a\) has stopped/);
    assert.match(t3.sent[1]!, /handed back \(handoff\)/);
    assert.ok(existsSync(join(dir, "handoffs", "a-1.json")));
    assert.ok(fake.steps.includes("round/1/stopped/2"));
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

test("a session an earlier run left open is not restored while its thread runs or its status is unknown", async () => {
  const dir = missionDir();
  const root = dirname(dir);
  const t3 = await fakeT3(root);
  try {
    const { repo, wt } = gitRepo(root);
    const runner = text([feature("a", { status: "in_progress", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]);
    commitFiles(
      dir,
      { ...emptyState(), worktree, active: { featureId: "a", number: 1, snapshot: runner, runId: "run-0", step: "round/2/agent" } },
      runner,
    );
    const workerEdit = text([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { fulfills: ["VAL-API-002"] })]);
    writeFileSync(join(dir, "features.json"), workerEdit);
    t3.runs({ "run-0": [{ name: "round/2/agent", kind: "agent", status: "failed", threadId: "thread-old" }] });
    const replay = async (id: string) => {
      const fake: Fake = { steps: [], agents: [], agent: () => assert.fail("no session may start"), signal: () => ({ action: "stop", note: "checking" }) };
      const wf = await loadWorkflow(fake);
      const sentBefore = t3.sent.length;
      const outcome = await withPath(t3.bin, () => wf.body(input(dir, repo), { id })).catch((error: Error) => error);
      assert.ok(outcome instanceof Stopped);
      // Nothing was restored or dispatched: the worker's edit and the open session stay.
      assert.equal(readFileSync(join(dir, "features.json"), "utf8"), workerEdit);
      assert.equal(loadState(dir).active?.featureId, "a");
      return t3.sent.slice(sentBefore).join("\n");
    };
    t3.threads({ "thread-old": "running" });
    assert.match(await replay("run-1"), /handed back \(worker\)[\s\S]*worker thread thread-old \(session 1 of feature a\) is still running/);
    t3.threads({}, null);
    assert.match(await replay("run-2"), /could not tell whether worker thread thread-old/);
    t3.runs({});
    assert.match(await replay("run-3"), /left open by run run-0, whose steps T3 Code could not show/);
  } finally {
    await t3.close();
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Round 3, item 2: a re-run of scrutiny reviews again every feature without a usable report

test("the scrutiny re-run brief marks a report without the verdict and review fields as review needed", () => {
  const added = injectValidators([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { status: "completed", fulfills: ["VAL-API-002"] })], emptyState(), config({ skipUserTesting: true }));
  const accepted = { a: "handoffs/a-1.json", b: "handoffs/b-1.json" };
  const reports = {
    a: reviewReport("a", `/work/m1/mission/${accepted.a}`),
    b: JSON.stringify({ featureId: "b", handoffPath: `/work/m1/mission/${accepted.b}` }),
  };
  const planned = planRound(snapshot(added.features, { state: { ...added.state, worktree, accepted }, reviewReports: { m1: reports } }), config({ skipUserTesting: true }));
  assert.equal(planned.plan.kind, "run");
  const brief = planned.plan.kind === "run" ? planned.plan.brief : "";
  assert.ok(brief.includes("reviews/a.json (usable)"));
  assert.match(brief, /reviews\/b\.json \(review needed: b\.json lacks status \("pass" or "fail"\), reviewedAt/);
  assert.match(brief, /Review again every feature marked "review needed", even on a re-run/);
});

// ---- Round 3, item 3: a deleted README is not a README change

test("a README feature whose commit only deletes or renames away a README does not meet the gate", () => {
  const dir = missionDir();
  const root = dirname(dir);
  try {
    const { repo, wt } = gitRepo(root);
    const commit = (message: string, change: () => void) => {
      change();
      git(wt, "add", "-A");
      git(wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", message);
      return git(wt, "rev-parse", "HEAD");
    };
    commit("add", () => writeFileSync(join(wt, "README.md"), "one\n"));
    const modified = commit("modify", () => writeFileSync(join(wt, "README.md"), "two\n"));
    const deleted = commit("delete", () => git(wt, "rm", "-q", "README.md"));
    commit("restore", () => writeFileSync(join(wt, "README.md"), "three\n"));
    const renamed = commit("rename", () => git(wt, "mv", "README.md", "NOTES.md"));
    const added = commit("add again", () => {
      mkdirSync(join(wt, "docs"));
      writeFileSync(join(wt, "docs", "README.md"), "four\n");
    });
    writeFileSync(join(dir, "features.json"), text([feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] }), feature("docs", { readme: true, status: "completed" })]));
    const check = (commitId: string) => {
      writeAtomic(join(dir, "handoffs", "docs-1.json"), JSON.stringify({ featureId: "docs", commitId }));
      commitFiles(dir, { ...emptyState(), worktree, accepted: { docs: "handoffs/docs-1.json" } }, null);
      return readSnapshot({ missionDir: dir, repository: repo }).readmeChanged.docs;
    };
    assert.equal(check(modified), true);
    assert.equal(check(deleted), false);
    assert.equal(check(renamed), false);
    assert.equal(check(added), true);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Round 4, item 3: the report must say the reviewer read the transcript, and the diff when
// there is a commit

test("scrutiny needs transcriptSkeletonReviewed true, and diffReviewed true when the accepted handoff names a commit", () => {
  const dir = missionDir();
  try {
    const cfg = config({ missionDir: dir, skipUserTesting: true });
    writeFileSync(join(dir, "features.json"), text([feature("a", { status: "completed", fulfills: ["VAL-API-001"] }), feature("b", { status: "completed", fulfills: ["VAL-API-002"] })]));
    // a's accepted handoff names a commit; b's names none.
    writeAtomic(join(dir, "handoffs", "a-1.json"), JSON.stringify({ featureId: "a", commitId: "abc123" }));
    writeAtomic(join(dir, "handoffs", "b-1.json"), JSON.stringify({ featureId: "b" }));
    commitFiles(dir, { ...emptyState(), worktree, accepted: { a: "handoffs/a-1.json", b: "handoffs/b-1.json" } }, null);
    const reviews = join(dir, "validation", "m1", "scrutiny", "reviews");
    const write = (a: Record<string, unknown>, b: Record<string, unknown> = {}) => {
      writeAtomic(join(reviews, "a.json"), reviewReport("a", join(dir, "handoffs", "a-1.json"), a));
      writeAtomic(join(reviews, "b.json"), reviewReport("b", join(dir, "handoffs", "b-1.json"), b));
    };
    let number = 0;
    const attempt = () => {
      const plan = planStep(cfg, registered(dir));
      assert.equal(plan.kind === "run" && plan.featureId, "scrutiny-validator-m1");
      number = plan.kind === "run" ? plan.number : 0;
      const decision = applyStep({ config: cfg, featureId: "scrutiny-validator-m1", number, result: { outcome: "done", value: handoff() }, commitExists: () => true, now: "t" });
      if (!decision.completed) {
        const open = loadState(dir).unresolved!;
        const file = join(dir, open.handoffPath);
        writeFileSync(file, JSON.stringify({ ...JSON.parse(readFileSync(file, "utf8")), dismissed: open.items.map((item) => ({ item, reason: "redo" })) }));
      }
      return decision;
    };
    write({ diffReviewed: false });
    const skippedDiff = attempt();
    assert.equal(skippedDiff.completed, false);
    assert.match(skippedDiff.reasons.join(), /a\.json lacks diffReviewed: true \(the handoff names commit abc123\)/);
    write({ transcriptSkeletonReviewed: false });
    assert.match(attempt().reasons.join(), /a\.json lacks transcriptSkeletonReviewed: true/);
    // The re-run brief marks the feature for review again.
    const rerun = planStep(cfg, registered(dir));
    assert.match(rerun.kind === "run" ? rerun.brief : "", /reviews\/a\.json \(review needed: a\.json lacks transcriptSkeletonReviewed: true\)/);
    // b has no commit, so its diff may go unreviewed.
    write({}, { diffReviewed: false });
    assert.equal(attempt().completed, true);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});

// ---- Round 4, item 4: README paths are read exactly, whatever their characters

test("a README whose path git would quote still counts", () => {
  const dir = missionDir();
  const root = dirname(dir);
  try {
    const { repo, wt } = gitRepo(root);
    const commit = (path: string) => {
      mkdirSync(dirname(join(wt, path)), { recursive: true });
      writeFileSync(join(wt, path), `${path}\n`);
      git(wt, "add", "-A");
      git(wt, "-c", "user.name=t", "-c", "user.email=t@example.com", "commit", "-q", "-m", "readme");
      return git(wt, "rev-parse", "HEAD");
    };
    // Git's default, whatever this machine's config says: without -z, git prints these paths in
    // quotes, as "README.\346\227\245..." and "say \"hi\"/...".
    git(wt, "config", "core.quotePath", "true");
    const translated = commit("README.日本語.md");
    const quoted = commit('say "hi"/README.md');
    writeFileSync(join(dir, "features.json"), text([feature("a", { status: "completed", fulfills: ["VAL-API-001", "VAL-API-002"] }), feature("docs", { readme: true, status: "completed" })]));
    const check = (commitId: string) => {
      writeAtomic(join(dir, "handoffs", "docs-1.json"), JSON.stringify({ featureId: "docs", commitId }));
      commitFiles(dir, { ...emptyState(), worktree, accepted: { docs: "handoffs/docs-1.json" } }, null);
      return readSnapshot({ missionDir: dir, repository: repo }).readmeChanged.docs;
    };
    assert.equal(check(translated), true);
    assert.equal(check(quoted), true);
    assert.deepEqual(changedInCommit(realpathSync(wt), quoted), ['say "hi"/README.md']);
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

// ---- Mission folder placement and portable records

test("the ledger and mission ID come from the work item, for the current and the earlier mission folder", () => {
  for (const [dir, id] of [
    ["/records/work/20261209-docs/evidence/20261209-mission", "20261209-docs-20261209"],
    ["/records/work/20261209-docs/mission/", "20261209-docs"],
  ] as const) {
    assert.equal(ledgerDir(dir), "/records/work/20261209-docs/ledger");
    assert.equal(missionId(dir), id);
  }
});

test("two missions in one work item have different mission IDs", () => {
  const evidence = "/records/work/20261209-docs/evidence";
  assert.notEqual(missionId(`${evidence}/20261209-mission/`), missionId(`${evidence}/20261215-mission/`));
});

test("local folders become placeholders, and repository paths stay", () => {
  const home = homedir();
  const roots = localRoots({
    worktreePath: join(home, ".t3", "worktrees", "app", "m1"),
    missionDir: join(home, "records", "work", "w", "evidence", "20261209-mission"),
    repository: join(home, "code", "app"),
  });
  const text = [
    `${join(home, ".t3", "worktrees", "app", "m1")}/src/a.ts`,
    `${join(home, "records", "work", "w", "evidence", "20261209-mission")}/handoffs/a-1.json`,
    `${join(home, "records", "work", "w", "ledger")}.`,
    `${join(home, "code", "app")}`,
    "/tmp/copy/x",
    join(tmpdir(), "scratch-1"),
    `${home}/.local/bin/tool`,
    "~/.codex/x",
    "src/tmp/a.ts and /tmpfile",
  ].join(" | ");
  assert.equal(
    portable({ text: [text] }, roots).text[0],
    [
      "<mission worktree>/src/a.ts",
      "<mission folder>/handoffs/a-1.json",
      "<ledger>.",
      "<repository>",
      "<scratch>/copy/x",
      "<scratch>/scratch-1",
      "<home>/.local/bin/tool",
      "<agent folder>/x",
      "src/tmp/a.ts and /tmpfile",
    ].join(" | "),
  );
});

test("what the runner saves in the mission folder names no absolute local path", () => {
  const dir = missionDir();
  const root = dirname(dir);
  try {
    const { repo, wt, head, wtReal } = gitRepo(root);
    const cfg = config({ missionDir: dir, repository: repo });
    const inspect = () => ({ toplevel: wtReal, branch: "mission/m1", head });
    const notes = `ran ${join(dir, "init.sh")} in ${wt}`;
    savePrepared({ config: cfg, result: { outcome: "done", value: { worktreePath: wt, branch: "mission/m1", head, setup: "init.sh", setupOk: true, notes } }, inspect, now: "t" });
    assert.equal(planStep(cfg).kind, "run");
    const decision = applyStep({
      config: cfg,
      featureId: "a",
      number: 1,
      result: {
        outcome: "done",
        value: handoff(
          { commitId: head, repoPath: wt },
          { salientSummary: `Copied ${wtReal} to /tmp/copy with ${homedir()}/.local/bin/tool.`, discoveredIssues: [{ severity: "low", description: `see ${repo}/a` }] },
        ),
      },
      commitExists: () => true,
      now: "t",
    });
    const saved = readFileSync(join(dir, "runner-state.json"), "utf8") + readFileSync(join(dir, decision.handoffPath), "utf8");
    for (const local of [root, realpathSync(root), homedir(), "/tmp/copy"]) assert.ok(!saved.includes(local), `${local} in ${saved}`);
    assert.equal(JSON.parse(readFileSync(join(dir, decision.handoffPath), "utf8")).repoPath, "<mission worktree>");
  } finally {
    rmSync(root, { recursive: true, force: true });
  }
});

test("a worktree path saved by an earlier runner is dropped on load", () => {
  const dir = missionDir();
  try {
    writeFileSync(join(dir, "runner-state.json"), JSON.stringify({ version: 1, worktree: { ...worktree, path: join(homedir(), "wt") } }));
    assert.deepEqual(loadState(dir).worktree, worktree);
  } finally {
    rmSync(dirname(dir), { recursive: true, force: true });
  }
});
