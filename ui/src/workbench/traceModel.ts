import { evidenceLabel } from "../knowledge/knowledgeLabels";
import type { TrajectoryEvent } from "../knowledge/trajectoryApi";

export type TraceLane = "user" | "assistant" | "call" | "result" | "reasoning" | "other";
export type TraceFilter = "all" | "messages" | "tools" | "errors";
export const TRACE_FILTERS: readonly TraceFilter[] = ["all", "messages", "tools", "errors"];

export function traceLane(event: TrajectoryEvent): TraceLane {
  if (event.kind === "tool_call") return "call";
  if (event.kind === "tool_result") return "result";
  if (event.kind === "reasoning") return "reasoning";
  const role = event.protocol_role || event.role;
  if (role === "user" && event.kind === "text") return "user";
  if (role === "assistant" && event.kind === "text") return "assistant";
  return "other";
}

// Adapters report failure as outcome "error"; "not_error" is an explicit success.
export function isErrorEvent(event: TrajectoryEvent): boolean {
  return event.outcome === "error";
}

export function matchesFilter(event: TrajectoryEvent, filter: TraceFilter): boolean {
  const lane = traceLane(event);
  if (filter === "messages") return lane === "user" || lane === "assistant";
  if (filter === "tools") return lane === "call" || lane === "result";
  if (filter === "errors") return isErrorEvent(event);
  return true;
}

export function eventTitle(event: TrajectoryEvent, t: (key: string) => string): string {
  if (event.tool?.name) return event.tool.name;
  const lane = traceLane(event);
  if (lane === "user" || lane === "assistant") return evidenceLabel(event.protocol_role || event.role, t);
  return evidenceLabel(event.kind, t);
}

export function eventBody(event: TrajectoryEvent): string {
  const args = event.tool?.arguments;
  if (event.text) return event.text;
  if (args === undefined || args === null) return "";
  return typeof args === "string" ? args : JSON.stringify(args);
}

export function clockTime(timestamp?: string): string {
  if (!timestamp) return "";
  const date = new Date(timestamp);
  return Number.isFinite(date.getTime()) ? date.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", second: "2-digit", hour12: false }) : "";
}

export function prettyArguments(args: unknown): string {
  if (typeof args !== "string") return JSON.stringify(args, null, 2);
  try { return JSON.stringify(JSON.parse(args), null, 2); } catch { return args; }
}
