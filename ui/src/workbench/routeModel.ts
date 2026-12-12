import type { WorkbenchLink } from "../lib/host";

export type WorkbenchRoute = WorkbenchLink & { tab: WorkbenchTab };
export type WorkbenchTab = NonNullable<WorkbenchLink["tab"]>;

// Links are hand-editable, so only well-formed ids reach the trace reader. A
// step id alone is enough: its session is part of the id.
export function parseRoute(search: string): WorkbenchRoute {
  const params = new URLSearchParams(search);
  const tab = params.get("tab");
  const event = params.get("event") ?? "";
  const eventSession = sessionOfEvent(event);
  const trace = params.get("trace") ?? "";
  if (tab === "live") return { tab };
  if (tab === "knowledge") return { tab, q: params.get("q") || undefined };
  return {
    tab: "traces",
    trace: eventSession ?? (isSessionID(trace) ? trace : undefined),
    event: eventSession ? event : undefined,
    q: params.get("q") || undefined,
  };
}

function isSessionID(id: string): boolean {
  const parts = id.split(".");
  return parts[0] === "s" && parts.length === 3 && parts.every(Boolean);
}

// Event ids embed their session: e.<source>.<generation>.<offset>.<block>.<digest>.
export function sessionOfEvent(id: string): string | undefined {
  const parts = id.split(".");
  return parts[0] === "e" && parts.length === 6 && parts.every(Boolean) ? `s.${parts[1]}.${parts[2]}` : undefined;
}
