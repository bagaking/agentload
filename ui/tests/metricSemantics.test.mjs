import assert from "node:assert/strict";
import test from "node:test";
import {
  currentKnownSessionCount, currentProcessPressureCount, currentRecentMovementCount,
  liveTokenRateValue, projectLiveTokenRateValue, projectProcessResources, projectRoleCounts, snapshotHumanReviewSessions,
  tokenEvidenceAgents, trendOutputThroughputValue, trendPrimaryValue, untrackedMovingAgents,
} from "../src/lib/metricSemantics.ts";

test("a visible PID does not imply a session or recent movement", () => {
  const observation = { pid_concurrency: 1, active_burst_concurrency: 0, session_concurrency: 0 };
  assert.equal(currentProcessPressureCount(observation), 1);
  assert.equal(currentKnownSessionCount(observation), 0);
  assert.equal(currentRecentMovementCount(observation), 0);
  assert.equal(trendPrimaryValue("history", observation), 0);
  assert.equal(trendPrimaryValue("runtime", observation), 1);
  assert.equal(trendPrimaryValue("runtime", {}), null);
});

test("review follows backend evidence, including agents with partial timing", () => {
  const idle = { session_role: "main", freshness: "idle", active_burst: false };
  const review = { ...idle, tool: "codex", needs_review: true };
  const snapshot = { live_sessions: [
    review, { ...idle, tool: "cursor", needs_review: false }, idle,
  ] };
  assert.deepEqual(snapshotHumanReviewSessions(snapshot), [review]);
});

test("active role splits follow the observed roles and keep unknown roles separate", () => {
  const project = { main_agent_sessions: 1, subagent_sessions: 2, unknown_role_sessions: 1, session_count: 4, active_burst_count: 3 };
  const sessions = ["main", "subagent", undefined, "subagent"].map((session_role, i) => ({ session_role, active_burst: i < 3 }));
  assert.deepEqual(projectRoleCounts(project, sessions), {
    main: 1, sub: 2, unknown: 1, total: 4, activeMain: 1, activeSub: 1, activeUnknown: 1, activeTotal: 3,
  });
});

test("one process is counted once per project and native IDs are tool-specific", () => {
  const a = { tool: "claude", session_id: "one" };
  const b = { tool: "claude", session_id: "two" };
  const snapshot = { live_processes: [
    { mapped_session_evidence: [a, b], session_ids: ["one", "two"], cpu_percent: 120, memory_bytes: 512 },
    { mapped_session_evidence: [{ tool: "codex", session_id: "one" }], session_ids: ["one"], cpu_percent: 30, memory_bytes: 64 },
  ] };
  assert.deepEqual(projectProcessResources(snapshot, [a, b]), { cpu: 120, memory: 512 });
  assert.deepEqual(projectProcessResources(snapshot, [{ tool: "cursor", session_id: "one" }]), { cpu: 0, memory: 0 });
});

test("live samples and history agree on missing, stale, measured zero and positive values", () => {
  for (const [state, value, expected] of [
    ["no_data", 0, null], ["unavailable", 0, null], ["stale", 32, null], ["zero", 0, 0],
    ["live", 42, 42], ["live", null, null], ["live", -1, null], ["live", NaN, null],
  ]) {
    const sample = { state, output_tokens_per_second: value };
    assert.equal(liveTokenRateValue(sample), expected);
    const point = { output_token_throughput_state: state, output_tokens_per_second: value };
    assert.equal(trendOutputThroughputValue(point), null);
    assert.equal(trendOutputThroughputValue({ ...point, throughput_sampled: true }), expected);
  }
});

test("lack of output coverage does not suppress movement or create measured zeros", () => {
  const snapshot = {
    capability_matrix: [{ agent: "codex", output_usage: "supported" }, { agent: "cursor", output_usage: "unavailable" }],
    live_sessions: [{ tool: "cursor", active_burst: true }, { tool: "codex", active_burst: true }],
  };
  const agents = tokenEvidenceAgents(snapshot);
  const sample = { state: "live", output_tokens_per_second: 3, projects: [{ project: "other", output_tokens_per_second: 3 }] };
  assert.deepEqual(untrackedMovingAgents(snapshot, agents), ["cursor"]);
  assert.equal(projectLiveTokenRateValue(sample, { project: "a", tools: [{ tool: "cursor" }] }, agents), null);
  assert.equal(projectLiveTokenRateValue(sample, { project: "b", tools: [{ tool: "codex" }] }, agents), 0);
});

test("partial project rates show a floor and no measured zero for absent projects", async () => {
  const { formatTokenRate } = await import("../src/lib/format.ts");
  const agents = new Set(["codex"]);
  const sample = { state: "live", output_tokens_per_second: 12, coverage: "partial", projects: [{ project: "A", output_tokens_per_second: 12 }] };
  const rate = project => projectLiveTokenRateValue(sample, { project, tools: [{ tool: "codex" }] }, agents);
  assert.equal(formatTokenRate(rate("A"), sample.coverage), "≥12.0");
  assert.equal(formatTokenRate(rate("a"), sample.coverage), "—");
  assert.equal(formatTokenRate(rate("A")), "12.0");
});

test("output includes reasoning and a reasoning-only record cannot establish total usage", async () => {
  const { tokenUsageTotal, tokenUsageParts } = await import("../src/lib/format.ts");
  const usage = { input_tokens: 5, output_tokens: 7, reasoning_output_tokens: 3, cache_creation_input_tokens: 2, cache_read_input_tokens: 1 };
  assert.equal(tokenUsageTotal(usage), 15);
  assert.equal(tokenUsageTotal({ ...usage, total_tokens: 42 }), 42);
  assert.equal(tokenUsageTotal({ reasoning_output_tokens: 3 }), undefined);
  assert.deepEqual(tokenUsageParts({ reasoning_output_tokens: 3 }, key => key), [{ label: "tokenReasoning", value: "3" }]);
});
