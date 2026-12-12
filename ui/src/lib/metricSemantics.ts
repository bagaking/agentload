import type { RoleCounts } from "../types/app";
import type { CurrentMetrics, LiveSession, LiveTokenRateSample, LiveTokenRateState, ProjectSnapshot, Snapshot, SnapshotSummary } from "../types/snapshot";
import type { TrendLane, TrendPoint, TrendThroughputProjectSample } from "../trend/types";

export type SessionRole = "main" | "subagent" | "unknown";
export type ProcessResourceTotals = { cpu: number; memory: number };

export function normalizedLiveTokenRateState(sample?: LiveTokenRateSample): LiveTokenRateState {
  return rateState(sample?.state);
}

function rateState(state?: string): LiveTokenRateState {
  if (state === "live" || state === "zero" || state === "stale" || state === "unavailable") return state;
  return "no_data";
}

export function liveTokenRateValue(sample?: LiveTokenRateSample): number | null {
  return measuredRate(normalizedLiveTokenRateState(sample), sample?.output_tokens_per_second);
}

function measuredRate(state: LiveTokenRateState | null, value?: number | null): number | null {
  if ((state !== "live" && state !== "zero") || typeof value !== "number" || !Number.isFinite(value) || value < 0) return null;
  return value;
}

// Agents whose transcripts record output tokens, per the registry's capability
// matrix. Throughput can only be measured for their sessions.
export function tokenEvidenceAgents(snapshot?: Snapshot | null): ReadonlySet<string> {
  return new Set((snapshot?.capability_matrix ?? [])
    .filter((row) => row.output_usage === "supported")
    .map((row) => String(row.agent || "").trim().toLowerCase())
    .filter(Boolean));
}

// A project missing from the sample measured zero only when one of its agents
// records tokens at all; otherwise its throughput is unavailable, not zero.
export function projectLiveTokenRateValue(sample: LiveTokenRateSample | undefined, project: ProjectSnapshot, tokenAgents: ReadonlySet<string>): number | null {
  if (liveTokenRateValue(sample) === null || !Array.isArray(sample?.projects)) return null;
  const key = String(project.project || "unassigned").trim() || "unassigned";
  const item = sample.projects.find((candidate) => String(candidate.project || "unassigned").trim() === key);
  // A partial window has no evidence of zero for a missing project.
  if (!item && sample.coverage === "partial") return null;
  if (!item) return (project.tools ?? []).some((tool) => tokenAgents.has(String(tool.tool || "").trim().toLowerCase())) ? 0 : null;
  const value = item.output_tokens_per_second;
  return typeof value === "number" && Number.isFinite(value) && value >= 0 ? value : null;
}

// Agents moving right now whose transcripts record no output tokens, such as
// Cursor: their work is real but outside what throughput measures.
export function untrackedMovingAgents(snapshot: Snapshot | null | undefined, tokenAgents: ReadonlySet<string>): string[] {
  const agents = new Set<string>();
  for (const session of snapshot?.live_sessions ?? []) {
    const tool = String(session.tool || "").trim().toLowerCase();
    if (tool && sessionHasRecentMovement(session) && !tokenAgents.has(tool)) agents.add(tool);
  }
  return [...agents].sort();
}

export function normalizedRole(role?: string): SessionRole {
  const value = String(role || "").trim().toLowerCase();
  if (value === "main" || value === "main_agent" || value === "user") return "main";
  if (value === "sub" || value === "subagent" || value === "agent") return "subagent";
  return "unknown";
}

export function sessionHasRecentMovement(session: LiveSession): boolean {
  return Boolean(session.active_burst);
}

export function sessionNeedsHumanReview(session: LiveSession): boolean {
  return session.needs_review === true;
}

export function snapshotHumanReviewSessions(snapshot?: Snapshot | null): LiveSession[] {
  return (snapshot?.live_sessions ?? []).filter(sessionNeedsHumanReview);
}

export function sessionHumanReviewCount(sessions: LiveSession[]): number {
  return sessions.reduce((total, session) => total + (sessionNeedsHumanReview(session) ? 1 : 0), 0);
}

export function projectRecentMovementCount(project: { active_burst_count?: number }): number {
  return project.active_burst_count ?? 0;
}

export function projectHasRecentMovement(project: { active_burst_count?: number }): boolean {
  return projectRecentMovementCount(project) > 0;
}

export function sessionProcessPressure(session: LiveSession): number {
  return session.process_count ?? 0;
}

export function projectProcessPressureCount(project: { process_count?: number }): number {
  return project.process_count ?? 0;
}

export function projectKnownSessionCount(project: { session_count?: number }): number {
  return project.session_count ?? 0;
}

export function toolRecentMovementCount(tool: { active_burst_count?: number }): number {
  return tool.active_burst_count ?? 0;
}

export function toolKnownSessionCount(tool: { session_count?: number }): number {
  return tool.session_count ?? 0;
}

export function projectRoleCounts(project: { main_agent_sessions?: number; subagent_sessions?: number; unknown_role_sessions?: number; session_count?: number; active_burst_count?: number }, sessions: LiveSession[]): RoleCounts {
  const counts: RoleCounts = {
    main: project.main_agent_sessions ?? 0,
    sub: project.subagent_sessions ?? 0,
    unknown: project.unknown_role_sessions ?? 0,
    total: project.session_count ?? 0,
    activeMain: 0,
    activeSub: 0,
    activeUnknown: 0,
    activeTotal: project.active_burst_count ?? 0,
  };
  for (const session of sessions) {
    if (!sessionHasRecentMovement(session)) continue;
    const role = normalizedRole(session.session_role);
    if (role === "main") counts.activeMain++;
    else if (role === "subagent") counts.activeSub++;
    else counts.activeUnknown++;
  }
  return counts;
}

export function currentRecentMovementCount(current?: CurrentMetrics): number {
  return current?.active_burst_concurrency ?? 0;
}

export function currentKnownSessionCount(current?: CurrentMetrics): number {
  return current?.session_concurrency ?? 0;
}

export function currentProcessPressureCount(current?: CurrentMetrics): number {
  return current?.pid_concurrency ?? 0;
}

export function currentHasRecentMovement(current?: CurrentMetrics): boolean {
  return currentRecentMovementCount(current) > 0;
}

export function currentHasAnyMetric(current?: CurrentMetrics): boolean {
  return typeof current?.active_burst_concurrency === "number" || typeof current?.session_concurrency === "number" || typeof current?.pid_concurrency === "number";
}

export function summaryMappedProcessCount(summary?: SnapshotSummary): number {
  return summary?.mapped_processes ?? 0;
}

export function summaryUnmappedProcessCount(summary?: SnapshotSummary): number {
  return summary?.unmapped_processes ?? 0;
}

export function summaryMappingCoveragePct(summary?: SnapshotSummary): number {
  return summary?.mapping_coverage_pct ?? 0;
}

export function projectProcessResources(snapshot: Snapshot, sessions: LiveSession[]): ProcessResourceTotals {
  const sessionKeys = new Set(sessions.filter(session => session.session_id)
    .map(session => `${session.tool}\x00${session.session_id}`));
  let cpu = 0;
  let memory = 0;
  for (const process of snapshot.live_processes ?? []) {
    // One PID may have many mappings. Count the row once and match by tool
    // as well as native ID, just as the observer does.
    const matched = process.mapped_session_evidence?.some(evidence =>
      sessionKeys.has(`${evidence.tool}\x00${evidence.session_id}`));
    if (!matched) continue;
    cpu += process.cpu_percent ?? 0;
    memory += process.memory_bytes ?? 0;
  }
  return { cpu, memory };
}

export function trendPrimaryValue(lane: TrendLane, point: TrendPoint): number | null {
  const value = lane === "history"
    ? point.active_burst_concurrency
    : lane === "runtime"
      ? point.pid_concurrency
      : trendOutputThroughputValue(point);
  return typeof value === "number" && Number.isFinite(value) ? value : null;
}

export function trendOutputThroughputValue(point: TrendPoint): number | null {
  return measuredRate(trendOutputThroughputState(point), point.output_tokens_per_second);
}

export function trendOutputThroughputState(point: TrendPoint): LiveTokenRateState | null {
  return point.throughput_sampled ? rateState(point.output_token_throughput_state) : null;
}

export function trendOutputThroughputActiveSessions(point: TrendPoint): number | null {
  const value = point.output_token_active_sessions;
  return trendOutputThroughputValue(point) !== null && typeof value === "number" && Number.isFinite(value) && value >= 0 ? Math.round(value) : null;
}

export function trendOutputThroughputWindowSeconds(point: TrendPoint): number | null {
  const value = point.output_token_throughput_window_seconds;
  return point.throughput_sampled && typeof value === "number" && Number.isFinite(value) && value > 0 ? Math.round(value) : null;
}

export function trendOutputThroughputProjects(point: TrendPoint): TrendThroughputProjectSample[] | null {
  if (trendOutputThroughputValue(point) === null || !Array.isArray(point.output_token_projects)) return null;
  return point.output_token_projects
    .map((project) => ({
      project: String(project.project || "").trim(),
      output_tokens_per_second: project.output_tokens_per_second,
      active_sessions: project.active_sessions,
    }))
    .filter((project) => project.project && typeof project.output_tokens_per_second === "number" && Number.isFinite(project.output_tokens_per_second) && project.output_tokens_per_second > 0)
    .sort((a, b) => (b.output_tokens_per_second ?? 0) - (a.output_tokens_per_second ?? 0) || String(a.project).localeCompare(String(b.project)));
}

export function trendContextSessionValue(point: TrendPoint): number | null {
  return typeof point.session_concurrency === "number" && Number.isFinite(point.session_concurrency) ? point.session_concurrency : null;
}

export function trendMappingCoverageValue(point: TrendPoint): number | null {
  return typeof point.mapping_coverage_pct === "number" && Number.isFinite(point.mapping_coverage_pct) ? point.mapping_coverage_pct : null;
}

export function trendMappedProcessCount(point: TrendPoint): number | null {
  return typeof point.mapped_processes === "number" && Number.isFinite(point.mapped_processes) ? point.mapped_processes : null;
}

export function trendUnmappedProcessCount(point: TrendPoint): number | null {
  return typeof point.unmapped_processes === "number" && Number.isFinite(point.unmapped_processes) ? point.unmapped_processes : null;
}
