import React, { useEffect, useId, useMemo, useState } from "react";
import { ChevronDown, Server } from "lucide-react";
import { confidenceLabel, freshnessLabel, mappingMethodLabel, normalizedRole, roleLabel, sessionIdentity, toolDisplayName } from "../lib/activityModel";
import { countLabel, formatAge, formatBytesPerSecond, formatCompactCPU, formatCPU, formatMemory, shortID } from "../lib/format";
import { sessionProcessPressure } from "../lib/metricSemantics";
import { type Selection } from "../types/app";
import { type LiveProcess, type LiveSession, type ProcessDiagnostic, type Snapshot } from "../types/snapshot";
import { ToolIcon, HostAppButton, ProcessHostInline, RowHoverDetail, focusKey } from "../shared/Elements";

const PROCESS_LEDGER_INITIAL_LIMIT = 40;
type ProcessFilter =
  | { kind: "all"; id: "all" }
  | { kind: "runtime"; id: string }
  | { kind: "host"; id: string }
  | { kind: "role"; id: "direct" | "subagent" | "unknown" | "unmapped" };
export function PopoverProcessPanel({
  t,
  snapshot,
  selection,
  setSelection,
  context,
}: {
  t: (key: string) => string;
  snapshot: Snapshot;
  selection: Selection;
  setSelection: (value: Selection) => void;
  context: "online" | "system";
}) {
  const [expandedPID, setExpandedPID] = useState<string | null>(null);
  const [showOverflow, setShowOverflow] = useState(false);
  const headingID = useId();
  const listID = useId();
  const processes = useMemo(() => [...(snapshot.live_processes ?? [])]
    .sort((a, b) => {
      if ((b.mapped_active_sessions ?? 0) !== (a.mapped_active_sessions ?? 0)) return (b.mapped_active_sessions ?? 0) - (a.mapped_active_sessions ?? 0);
      if ((b.mapped_sessions ?? 0) !== (a.mapped_sessions ?? 0)) return (b.mapped_sessions ?? 0) - (a.mapped_sessions ?? 0);
      const resourceDelta = (b.cpu_percent ?? 0) - (a.cpu_percent ?? 0);
      if (resourceDelta) return resourceDelta;
      return (a.pid ?? 0) - (b.pid ?? 0);
    }), [snapshot.live_processes]);
  const initialLimit = context === "online" ? 3 : 8;
  const visibleProcesses = showOverflow ? processes : processes.slice(0, initialLimit);
  const hiddenCount = Math.max(0, processes.length - initialLimit);
  const overflowLabel = countLabel(t, showOverflow ? "lessCount" : "moreCount", hiddenCount);
  const heading = context === "online" ? t("currentAgentProcesses") : t("processDiagnostics");
  const processStats = snapshot.process_stats;
  const processState = processStats?.incomplete
    ? (processStats.last_known ? t("processEvidenceIncomplete") : t("processEvidenceUnavailable"))
    : null;
  return (
    <section className={`popover-process-panel ${context}-process-panel`} aria-labelledby={headingID}>
      <div className="popover-project-head">
        <div>
          <span className="note-kicker">{t("processLedger")}</span>
          <h2 id={headingID}>{heading}</h2>
        </div>
        <span className={processState ? "process-evidence-state" : undefined}>{processState || `${processes.length} ${t("processes")}`}</span>
      </div>
      {processes.length ? (
        <div className="popover-process-list" id={listID} role="list">
        {visibleProcesses.map((process) => {
          const processID = String(process.pid ?? "");
          const expanded = expandedPID === processID;
          const selected = selection.type === "process" && selection.id === processID;
          const projectText = processProjectSummary(t, process, " / ");
          const hostText = process.host_app?.name || t("hostAppUnknown");
          const metrics = context === "online" ? [
            { label: t("pid"), value: String(process.pid ?? t("unavailable")) },
            { label: t("mappedSessions"), value: String(process.mapped_sessions ?? 0) },
            { label: t("cpu"), value: formatCompactCPU(process.cpu_percent) },
            { label: t("memoryShort"), value: formatMemory(process.memory_bytes, t) },
          ] : [
            { label: t("pid"), value: String(process.pid ?? t("unavailable")) },
            { label: t("cpu"), value: formatCompactCPU(process.cpu_percent) },
            { label: t("memoryShort"), value: formatMemory(process.memory_bytes, t) },
            { label: t("diskIO"), value: processDiskIORatePair(t, process) },
          ];
          const metricsText = metrics.map((metric) => `${metric.label} ${metric.value}`).join(" · ");
          const processLabel = `${processIdentity(process, t)} · ${t("pid")} ${process.pid ?? t("unavailable")} · ${projectText} · ${process.mapped_sessions ?? 0} ${t("mappedSessions")} · ${hostText} · ${metricsText}`;
          const detailsID = `${listID}-details-${processID || "unknown"}`;
          return (
            <article className={`popover-process-card ${expanded ? "is-expanded" : ""} ${selected ? "is-selected" : ""}`} key={processID || process.command} role="listitem">
              <button
                className="popover-process-head"
                type="button"
                onClick={() => {
                  setExpandedPID(expanded ? null : processID);
                  if (processID) setSelection({ type: "process", id: processID });
                }}
                aria-pressed={selected}
                aria-expanded={expanded}
                aria-controls={expanded ? detailsID : undefined}
                aria-label={processLabel}
              >
                <ChevronDown size={12} aria-hidden="true" />
                <ToolIcon t={t} tool={process.tool || "unknown"} />
                <span className="popover-process-mainline">
                  <strong>{processIdentity(process, t)}</strong>
                  <b title={processProjectSummary(t, process, "\n")}>{projectText}</b>
                </span>
                <ProcessHostInline t={t} host={process.host_app} fallback={hostText} />
                <span className="popover-process-metrics" aria-label={metricsText}>
                  {metrics.map((metric) => (
                    <span key={metric.label}>
                      <b>{metric.label}</b>
                      <strong>{metric.value}</strong>
                    </span>
                  ))}
                </span>
              </button>
              {expanded ? <ProcessDiagnosticDetails id={detailsID} t={t} process={process} setSelection={setSelection} /> : null}
            </article>
          );
        })}
        </div>
      ) : (
        <div className="popover-process-empty" role="status">
          <Server size={17} aria-hidden="true" />
          <span>
            <strong>{t("noVisibleAgentProcesses")}</strong>
            <em>{t("noVisibleAgentProcessesDetail")}</em>
          </span>
        </div>
      )}
      {processes.length > 0 && hiddenCount > 0 ? (
        <button
          className={`session-tree-more online-process-more ${showOverflow ? "is-expanded" : ""}`}
          type="button"
          onClick={() => setShowOverflow((value) => !value)}
          aria-controls={listID}
          aria-expanded={showOverflow}
        >
          <ChevronDown size={11} aria-hidden="true" />
          <span>{overflowLabel}</span>
        </button>
      ) : null}
    </section>
  );
}

export const ProcessLedger = React.memo(function ProcessLedger({ t, snapshot, selection, setSelection }: { t: (key: string) => string; snapshot: Snapshot; selection: Selection; setSelection: (value: Selection) => void }) {
  const [showOverflow, setShowOverflow] = useState(false);
  const [filter, setFilter] = useState<ProcessFilter>({ kind: "all", id: "all" });
  const rows = useMemo(() => [...(snapshot.live_processes ?? [])].sort((a, b) => {
    if ((b.mapped_active_sessions ?? 0) !== (a.mapped_active_sessions ?? 0)) return (b.mapped_active_sessions ?? 0) - (a.mapped_active_sessions ?? 0);
    if ((b.mapped_sessions ?? 0) !== (a.mapped_sessions ?? 0)) return (b.mapped_sessions ?? 0) - (a.mapped_sessions ?? 0);
    return (a.pid ?? 0) - (b.pid ?? 0);
  }), [snapshot.live_processes]);
  const filteredRows = useMemo(() => rows.filter((process) => processMatchesFilter(process, filter)), [filter, rows]);
  useEffect(() => {
    setShowOverflow(false);
  }, [filter.kind, filter.id]);
  const hiddenCount = Math.max(0, filteredRows.length - PROCESS_LEDGER_INITIAL_LIMIT);
  const visibleRows = showOverflow ? filteredRows : filteredRows.slice(0, PROCESS_LEDGER_INITIAL_LIMIT);
  const overflowLabel = countLabel(t, showOverflow ? "lessCount" : "moreCount", hiddenCount);
  return (
    <div className="process-ledger-shell">
      <ProcessAuditFilters t={t} snapshot={snapshot} filter={filter} setFilter={setFilter} />
      <div className="process-filter-readout">
        <span>{processFilterLabel(t, filter)}</span>
        <em>{filteredRows.length}/{rows.length} {t("processes")}</em>
      </div>
      <div className="process-ledger" role="table" aria-label={t("processLedger")}>
      <div className="process-row head" role="row">
        <span>{t("processes")}</span>
        <span>{t("tools")}</span>
        <span>{t("projects")}</span>
        <span>{t("roleMix")}</span>
        <span>{t("sessions")}</span>
        <span>{t("resources")}</span>
        <span>{t("host")}</span>
      </div>
      {visibleRows.map((process) => (
        <ProcessLedgerRow t={t} process={process} selection={selection} setSelection={setSelection} key={process.pid ?? process.command} />
      ))}
      {hiddenCount ? (
        <div className="process-ledger-more-row" role="row">
          <button className={`session-tree-more process-ledger-more ${showOverflow ? "is-expanded" : ""}`} type="button" onClick={() => setShowOverflow((value) => !value)} aria-expanded={showOverflow} aria-label={overflowLabel} title={overflowLabel}>
            <ChevronDown size={12} aria-hidden="true" />
            <span>{overflowLabel}</span>
          </button>
        </div>
      ) : null}
      </div>
    </div>
  );
});

const ProcessLedgerRow = React.memo(function ProcessLedgerRow({ t, process, selection, setSelection }: { t: (key: string) => string; process: LiveProcess; selection: Selection; setSelection: (value: Selection) => void }) {
  const processID = String(process.pid ?? "");
  const sessions = process.session_ids ?? [];
  const [showAllSessions, setShowAllSessions] = useState(false);
  const [expanded, setExpanded] = useState(false);
  const host = process.host_app;
  const selected = selection.type === "process" && selection.id === processID;
  const hiddenSessionCount = Math.max(0, sessions.length - 3);
  const visibleSessions = showAllSessions ? sessions : sessions.slice(0, 3);
  const sessionOverflowLabel = countLabel(t, showAllSessions ? "lessCount" : "moreCount", hiddenSessionCount);
  const processHoverDetail = `${processResourceText(t, process.cpu_percent, process.memory_bytes)} · ${t("runtimeDuration")} ${process.elapsed || t("unavailable")} · ${process.mapped_sessions ?? 0} ${t("mappedSessions")}`;
  const processHoverMeta = process.command || t("unavailable");
  return (
    <div className={`process-row process-detail-row ${selected ? "is-selected" : ""} ${expanded ? "is-expanded" : ""}`} role="row">
      <span className="process-cell process-main-cell" role="cell">
        <button className="process-expand" type="button" onClick={() => setExpanded((value) => !value)} aria-expanded={expanded} aria-label={expanded ? t("collapseDetails") : t("expandDetails")}>
          <ChevronDown size={12} aria-hidden="true" />
        </button>
        <button className="process-main" type="button" data-focus-key={focusKey("process", processID)} aria-current={selected ? "true" : undefined} onClick={() => setSelection({ type: "process", id: processID })}>
          <Server size={13} />
          <span className="process-name">{processIdentity(process, t)}</span>
          <em>{t("pid")} {process.pid ?? t("unavailable")}</em>
        </button>
      </span>
      <span className="process-cell tool-cell" role="cell"><ToolIcon t={t} tool={process.tool || "unknown"} />{toolDisplayName(process.tool)}</span>
      <span className="process-project-cell" role="cell" title={processProjectSummary(t, process, "\n")}>{processProjectSummary(t, process, " / ")}</span>
      <span className="process-role-mix" role="cell" aria-label={process.evidence_summary || t("roleMix")}>
        <ProcessRolePill label={t("mainShort")} value={process.main_sessions ?? 0} tone="main" />
        <ProcessRolePill label={t("subagentShort")} value={process.subagent_sessions ?? 0} tone="subagent" />
        <ProcessRolePill label={t("unknown")} value={process.unknown_role_sessions ?? 0} tone="unknown" />
        {(process.mapped_sessions ?? 0) === 0 ? <ProcessRolePill label={t("unmatched")} value={1} tone="unmapped" /> : null}
      </span>
      <div className={`process-session-preview ${showAllSessions ? "is-expanded" : ""}`} role="cell" aria-label={t("sessions")}>
        {sessions.length ? visibleSessions.map((sessionID) => (
          <button className="session-chip" type="button" key={sessionID} data-focus-key={focusKey("process-session", processID, sessionID)} onClick={() => setSelection({ type: "session", id: sessionIdentity({ tool: process.tool, session_id: sessionID }) })}>
            <span>{shortID(sessionID)}</span>
          </button>
        )) : <span className="muted-inline">{t("unavailable")}</span>}
        {hiddenSessionCount ? (
          <button
            className={`session-chip more ${showAllSessions ? "is-expanded" : ""}`}
            type="button"
            onClick={() => setShowAllSessions((value) => !value)}
            aria-expanded={showAllSessions}
            aria-label={sessionOverflowLabel}
          >
            {showAllSessions ? countLabel(t, "lessCount", hiddenSessionCount) : `+${hiddenSessionCount}`}
          </button>
        ) : null}
      </div>
      <span className={`process-resource-cell ${(process.cpu_percent ?? 0) > 0 ? "is-hot" : ""}`} role="cell" aria-label={`${processResourceText(t, process.cpu_percent, process.memory_bytes)} · ${process.elapsed || t("unavailable")}`}>
        <b>{formatMemory(process.memory_bytes, t)}</b>
        <em>{formatCPU(process.cpu_percent)} {t("cpu")}</em>
      </span>
      <span className="process-host-cell" role="cell">
        {host ? <HostAppButton t={t} host={host} /> : null}
        <span>{host?.name || t("unavailable")}</span>
      </span>
      <RowHoverDetail title={`${processIdentity(process, t)} · ${t("pid")} ${process.pid ?? t("unavailable")}`} detail={processHoverDetail} meta={processHoverMeta} />
      {expanded ? <ProcessDiagnosticDetails t={t} process={process} setSelection={setSelection} /> : null}
    </div>
  );
});

function ProcessDiagnosticDetails({ id, t, process, setSelection }: { id?: string; t: (key: string) => string; process: LiveProcess; setSelection: (value: Selection) => void }) {
  const processID = String(process.pid ?? "");
  const sessions = process.session_ids ?? [];
  const evidence = process.mapped_session_evidence ?? [];
  const [diagnostic, setDiagnostic] = useState<ProcessDiagnostic | null>(null);
  useEffect(() => {
    if (!process.pid) return;
    let cancelled = false;
    fetch(`/api/process-diagnostic/${encodeURIComponent(String(process.pid))}`, { cache: "no-store" })
      .then((response) => (response.ok ? response.json() : null))
      .then((next: ProcessDiagnostic | null) => {
        if (!cancelled) setDiagnostic(next);
      })
      .catch(() => {
        if (!cancelled) setDiagnostic(null);
      });
    return () => {
      cancelled = true;
    };
  }, [process.pid]);
  const diagnosticCommand = diagnostic?.command || process.command || "";
  const diagnosticSessionPaths = diagnostic?.session_paths ?? [];
  const routeItems = processRouteItems(t, process, diagnostic);
  const mappedProjects = processMappedProjects(process);
  return (
    <div id={id} className="process-row-details" role="cell">
      <div className="process-route-detail">
        <span>{t("route")}</span>
        <div className="process-route-stack">
          {routeItems.map((item) => (
            <em key={item.label}><b>{item.label}</b><strong>{item.value}</strong></em>
          ))}
        </div>
      </div>
      <div className="process-command-full">
        <span>{t("launchScript")}</span>
        <code>{diagnosticCommand || t("unavailable")}</code>
      </div>
      <div className="process-resource-detail">
        <span>{t("resources")}</span>
        <strong>{processResourceText(t, process.cpu_percent, process.memory_bytes)}</strong>
        <em>{t("runtimeDuration")} {process.elapsed || t("unavailable")} · {process.mapped_sessions ?? 0} {t("mappedSessions")} / {process.mapped_active_sessions ?? 0} {t("activeShort")}</em>
      </div>
      <div className="process-io-detail">
        <span>{t("diskIO")}</span>
        <strong>{processDiskIOText(t, process)}</strong>
        <em>{t("networkIO")} · {t("unsupported")}</em>
      </div>
      <div className="process-session-full-list">
        <span>{t("sessionIds")}</span>
        <code>{sessions.length ? sessions.join("\n") : t("unavailable")}</code>
      </div>
      <div className="process-session-full-list">
        <span>{t("evidencePath")}</span>
        <code>{diagnosticSessionPaths.length ? diagnosticSessionPaths.join("\n") : t("unavailable")}</code>
      </div>
      <div className="process-evidence-lines">
        <span>{t("mappedRoutes")}</span>
        {evidence.length ? evidence.map((item, index) => (
          <button className="process-evidence-line" type="button" key={item.session_id || `${processID}-evidence-${index}`} onClick={() => setSelection({ type: "session", id: sessionIdentity(item) })}>
            <span>{roleLabel(t, normalizedRole(item.role))}</span>
            <strong>{item.project || t("unassigned")}</strong>
            <code>{item.session_id || t("unavailable")}</code>
            <em>{mappingMethodLabel(t, item.mapping_method)} · {freshnessLabel(t, item.freshness)} · {confidenceLabel(t, item.confidence)} · {t("age")} {formatAge(item.last_event_age_seconds, t)} · {t("provenance")} {(item.provenance ?? []).join(", ") || t("unavailable")}</em>
          </button>
        )) : <span className="muted-inline">{t("unmappedProcessDetail")}</span>}
      </div>
      <div className="process-route-projects">
        <span>{t("projects")}</span>
        <code>{mappedProjects.length ? mappedProjects.join("\n") : t("unassigned")}</code>
      </div>
    </div>
  );
}

function processMappedProjects(process: LiveProcess): string[] {
  return Array.from(new Set((process.mapped_session_evidence ?? []).map((item) => item.project || "").filter(Boolean))).sort((a, b) => a.localeCompare(b));
}

function processProjectSummary(t: (key: string) => string, process: LiveProcess, separator: string): string {
  const projects = processMappedProjects(process);
  return projects.length ? projects.join(separator) : t("unassigned");
}

function processRouteItems(t: (key: string) => string, process: LiveProcess, diagnostic?: ProcessDiagnostic | null): Array<{ label: string; value: string }> {
  const projects = processMappedProjects(process);
  const host = diagnostic?.host_app ?? process.host_app;
  return [
    { label: t("process"), value: `${processIdentity(process, t)} · ${t("pid")} ${process.pid ?? t("unavailable")}` },
    { label: t("tool"), value: toolDisplayName(process.tool) },
    { label: t("host"), value: host?.bundle_path || host?.name || t("unavailable") },
    { label: t("projects"), value: projects.length ? projects.join(" / ") : t("unassigned") },
    { label: t("sessions"), value: `${process.mapped_sessions ?? 0} ${t("mapped")} · ${process.mapped_active_sessions ?? 0} ${t("active")}` },
  ];
}

function processDiskIOText(t: (key: string) => string, process: LiveProcess): string {
  const readRate = formatBytesPerSecond(process.disk_read_bytes_per_sec, t);
  const writeRate = formatBytesPerSecond(process.disk_write_bytes_per_sec, t);
  const readTotal = formatMemory(process.disk_read_bytes, t);
  const writeTotal = formatMemory(process.disk_write_bytes, t);
  return `${t("read")} ${readRate} (${readTotal}) · ${t("write")} ${writeRate} (${writeTotal})`;
}

function processDiskIORatePair(t: (key: string) => string, process: LiveProcess): string {
  return `${formatBytesPerSecond(process.disk_read_bytes_per_sec, t)} / ${formatBytesPerSecond(process.disk_write_bytes_per_sec, t)}`;
}

function ProcessAuditFilters({ t, snapshot, filter, setFilter }: { t: (key: string) => string; snapshot: Snapshot; filter: ProcessFilter; setFilter: (filter: ProcessFilter) => void }) {
  const runtime = snapshot.runtime_process_summary ?? [];
  const hosts = snapshot.host_app_process_summary ?? [];
  const rows = snapshot.live_processes ?? [];
  const roleFilters: ProcessFilter[] = [
    { kind: "role", id: "direct" },
    { kind: "role", id: "subagent" },
    { kind: "role", id: "unknown" },
    { kind: "role", id: "unmapped" },
  ];
  return (
    <div className="process-audit-filters" aria-label={t("processFilters")}>
      <button className={`process-filter-chip ${isSameProcessFilter(filter, { kind: "all", id: "all" }) ? "is-selected" : ""}`} type="button" onClick={() => setFilter({ kind: "all", id: "all" })}>
        <span>{t("all")}</span>
        <strong>{rows.length}</strong>
      </button>
      {runtime.map((item) => (
        <button className={`process-filter-chip runtime ${isSameProcessFilter(filter, { kind: "runtime", id: item.key || item.tool || "" }) ? "is-selected" : ""}`} type="button" key={`runtime-${item.key || item.tool}`} onClick={() => setFilter({ kind: "runtime", id: item.key || item.tool || "" })}>
          <span>{t("tool")} · {toolDisplayName(item.display_name || item.tool)}</span>
          <strong>{item.pid_count ?? 0}</strong>
          <em>{`${processResourceText(t, item.cpu_percent, item.memory_bytes)} · ${processSummaryMix(t, item.direct_sessions, item.subagent_sessions, item.unknown_role_sessions, item.unmapped_processes)}`}</em>
        </button>
      ))}
      {hosts.slice(0, 4).map((item) => (
        <button className={`process-filter-chip host ${isSameProcessFilter(filter, { kind: "host", id: item.key || item.name || "" }) ? "is-selected" : ""}`} type="button" key={`host-${item.key || item.name}`} onClick={() => setFilter({ kind: "host", id: item.key || item.name || "" })}>
          <span>{t("host")} · {item.name || t("hostUnknown")}</span>
          <strong>{item.pid_count ?? 0}</strong>
          <em>{`${processResourceText(t, item.cpu_percent, item.memory_bytes)} · ${processSummaryMix(t, item.direct_sessions, item.subagent_sessions, item.unknown_role_sessions, item.unmapped_processes)}`}</em>
        </button>
      ))}
      {roleFilters.map((item) => (
        <button className={`process-filter-chip role ${isSameProcessFilter(filter, item) ? "is-selected" : ""}`} type="button" key={`role-${item.id}`} onClick={() => setFilter(item)}>
          <span>{processRoleFilterName(t, item.id)}</span>
        </button>
      ))}
    </div>
  );
}

function ProcessRolePill({ label, value, tone }: { label: string; value: number; tone: string }) {
  return <span className={`process-role-pill ${tone} ${value > 0 ? "has-value" : ""}`}><b>{value}</b><em>{label}</em></span>;
}

export function processResourceTotals(processes: LiveProcess[] = []): { cpu: number; memory: number } {
  return processes.reduce((total, process) => ({
    cpu: total.cpu + (process.cpu_percent ?? 0),
    memory: total.memory + (process.memory_bytes ?? 0),
  }), { cpu: 0, memory: 0 });
}

export function processResourceText(t: (key: string) => string, cpu?: number, memory?: number): string {
  return `${formatCPU(cpu)} ${t("cpu")} · ${formatMemory(memory, t)}`;
}

export function sessionProcessResourceText(t: (key: string) => string, session: LiveSession): string {
  if (sessionProcessPressure(session) <= 0) return t("unavailable");
  return processResourceText(t, session.process_cpu_percent, session.process_memory_bytes);
}

function processMatchesFilter(process: LiveProcess, filter: ProcessFilter): boolean {
  if (filter.kind === "all") return true;
  if (filter.kind === "runtime") return (process.tool || "unknown") === filter.id;
  if (filter.kind === "host") return processHostKey(process) === filter.id;
  if (filter.id === "direct") return (process.main_sessions ?? 0) > 0;
  if (filter.id === "subagent") return (process.subagent_sessions ?? 0) > 0;
  if (filter.id === "unknown") return (process.unknown_role_sessions ?? 0) > 0;
  return (process.mapped_sessions ?? 0) === 0;
}

function processHostKey(process: LiveProcess): string {
  const host = process.host_app;
  if (!host?.name) return "";
  return host.pid ? `${host.name}:${host.pid}` : host.name;
}

function processIdentity(process: LiveProcess, t: (key: string) => string): string {
  return process.display_name || toolDisplayName(process.tool) || process.command?.split(/\s+/)[0] || t("process");
}

function isSameProcessFilter(a: ProcessFilter, b: ProcessFilter): boolean {
  return a.kind === b.kind && a.id === b.id;
}

function processFilterLabel(t: (key: string) => string, filter: ProcessFilter): string {
  if (filter.kind === "all") return t("allProcesses");
  if (filter.kind === "runtime") return `${t("runtimeField")} · ${toolDisplayName(filter.id)}`;
  if (filter.kind === "host") return `${t("host")} · ${filter.id}`;
  return `${t("role")} · ${processRoleFilterName(t, filter.id)}`;
}

function processRoleFilterName(t: (key: string) => string, id: ProcessFilter["id"]): string {
  switch (id) {
    case "direct":
      return t("main");
    case "subagent":
      return t("subagent");
    case "unknown":
      return t("unknown");
    case "unmapped":
      return t("unmatched");
    default:
      return t("all");
  }
}

function processSummaryMix(t: (key: string) => string, direct = 0, subagent = 0, unknown = 0, unmapped = 0): string {
  return `${t("mainShort")} ${direct} · ${t("subagentShort")} ${subagent} · ${t("unknown")} ${unknown} · ${t("unmatched")} ${unmapped}`;
}
