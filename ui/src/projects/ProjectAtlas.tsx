import React, { useMemo, useState } from "react";
import { ChevronDown, Gauge, GitBranch, Info, Layers, Server } from "lucide-react";
import { orderedProjects, projectEvidenceItems, sessionsForProject, tokenUsageProvenanceLabel, toolDisplayName } from "../lib/activityModel";
import { countLabel, formatAge, formatCompactCPU, formatCompactMemory, formatCPU, formatCopy, formatMemory, formatTokenRate, formatTokenUsageSummary, safeID, tokenUsageHasValue } from "../lib/format";
import { projectLiveTokenRateValue, projectProcessPressureCount, projectProcessResources, projectRoleCounts, sessionHumanReviewCount, tokenEvidenceAgents, toolKnownSessionCount, toolRecentMovementCount } from "../lib/metricSemantics";
import { type ProjectMetricObject, type ProjectMetricScope, type RoleCounts, type Selection } from "../types/app";
import { type LiveTokenRateSample, type ProjectSnapshot, type ProjectTool, type Snapshot } from "../types/snapshot";
import { type HoverDetailPayload, type HoverDetailSink } from "../popover/SessionHover";
import { SessionTree } from "./SessionTree";
import { processResourceText } from "../processes/ProcessLedger";
import { ToolIcon, RowHoverDetail, focusKey } from "../shared/Elements";

export const ProjectAtlas = React.memo(function ProjectAtlas({
  t,
  snapshot,
  liveTokenRate,
  selection,
  setSelection,
  compact = false,
  limit,
  setHoverDetail,
}: {
  t: (key: string) => string;
  snapshot: Snapshot;
  liveTokenRate?: LiveTokenRateSample;
  selection: Selection;
  setSelection: (value: Selection) => void;
  compact?: boolean;
  limit?: number;
  setHoverDetail?: HoverDetailSink;
}) {
  const allProjects = useMemo(() => orderedProjects(snapshot, liveTokenRate), [snapshot, liveTokenRate]);
  const clippedProjects = limit ? allProjects.slice(0, limit) : allProjects;
  const hiddenProjectCount = Math.max(0, allProjects.length - clippedProjects.length);
  const [showOverflow, setShowOverflow] = useState(false);
  const overflowLabel = countLabel(t, showOverflow ? "lessCount" : "moreCount", hiddenProjectCount);
  const projects = showOverflow ? allProjects : clippedProjects;
  return (
    <section className={`project-atlas ${compact ? "compact" : ""}`} aria-label={t("projectSessionTree")}>
      {projects.length ? (
        <div className="project-columns" aria-hidden="true">
          <span>#</span>
          <span>{t("projects")}</span>
          <span>{t("sessions")}</span>
          <span>{t("tools")}</span>
        </div>
      ) : null}
      <div className="project-tree-list">
        {projects.length ? projects.map((project, index) => {
          const projectId = safeID(project.project);
          return (
            <ProjectTreeRow
              key={projectId}
              t={t}
              snapshot={snapshot}
              liveTokenRate={liveTokenRate}
              project={project}
              selection={selection}
              setSelection={setSelection}
              compact={compact}
              rank={index + 1}
              setHoverDetail={setHoverDetail}
            />
          );
        }) : (
          <section className="empty-inline">
            <Layers size={18} />
            <span>{t("noData")}</span>
          </section>
        )}
        {hiddenProjectCount ? (
          <button className={`session-tree-more project-tree-more ${showOverflow ? "is-expanded" : ""}`} type="button" onClick={() => setShowOverflow((value) => !value)} aria-expanded={showOverflow} aria-label={overflowLabel} title={overflowLabel}>
            <ChevronDown size={12} aria-hidden="true" />
            <span>{overflowLabel}</span>
          </button>
        ) : null}
      </div>
    </section>
  );
});

const ProjectTreeRow = React.memo(function ProjectTreeRow({
  t,
  snapshot,
  liveTokenRate,
  project,
  selection,
  setSelection,
  compact,
  rank,
  setHoverDetail,
}: {
  t: (key: string) => string;
  snapshot: Snapshot;
  liveTokenRate?: LiveTokenRateSample;
  project: ProjectSnapshot;
  selection: Selection;
  setSelection: (value: Selection) => void;
  compact: boolean;
  rank: number;
  setHoverDetail?: HoverDetailSink;
}) {
  const [expanded, setExpanded] = useState(rank === 1);
  const sessions = useMemo(() => sessionsForProject(snapshot, project), [snapshot, project]);
  const counts = projectRoleCounts(project, sessions);
  const processPressure = projectProcessPressureCount(project);
  const projectResources = projectProcessResources(snapshot, sessions);
  const resourceText = processResourceText(t, projectResources.cpu, projectResources.memory);
  const projectId = safeID(project.project);
  const title = project.project || t("unassigned");
  const tokenAgents = useMemo(() => tokenEvidenceAgents(snapshot), [snapshot]);
  const tokenRate = projectLiveTokenRateValue(liveTokenRate, project, tokenAgents);
  const text = formatTokenRate(tokenRate, liveTokenRate?.coverage);
  const unit = tokenRate === null ? "" : t("tokenRateUnit");
  const rate = { text, unit, title: `${t("outputThroughput")}: ${text} ${unit}`.trim() };
  const evidenceItems = projectEvidenceItems(t, project, compact);
  const projectAge = formatAge(project.last_event_age_seconds, t);
  const toolSummary = (project.tools ?? []).map((tool) => `${toolDisplayName(tool.tool)} ${toolRecentMovementCount(tool)}/${toolKnownSessionCount(tool)}`).join(" · ") || t("unavailable");
  const reviewCount = sessionHumanReviewCount(sessions);
  const reviewTitle = formatCopy(t("attentionProjectTooltip"), { count: reviewCount });
  const projectHoverDetail = `${counts.activeTotal} ${t("active")} / ${counts.total} ${t("sessions")} · ${processPressure} ${t("processes")} · ${rate.title} · ${resourceText}${reviewCount ? ` · ${reviewCount} ${t("attentionAgentsShort")}` : ""}`;
  const projectHoverMeta = `${t("lastEvent")} ${projectAge} · ${t("tools")}: ${toolSummary}`;
  const projectHoverPayload: HoverDetailPayload = { kind: "project", id: projectId, title, detail: projectHoverDetail, meta: projectHoverMeta };
  const selected = selection.type === "project" && selection.id === projectId;
  // The main checkout is stored as a worktree with an empty name; only the
  // named ones are worth badging on the collapsed row.
  const namedWorktrees = (project.worktrees ?? []).filter((w): w is typeof w & { name: string } => !!w.name);
  const rowClassName = [
    "project-tree-row",
    expanded ? "expanded" : "",
    selected ? "is-selected" : "",
    counts.activeTotal > 0 ? "has-active" : "",
    reviewCount > 0 ? "has-attention" : "",
  ].filter(Boolean).join(" ");
  const selectProject = () => {
    if (!selected) setSelection({ type: "project", id: projectId });
    setExpanded(selected ? !expanded : true);
  };
  const disclosureLabel = expanded ? t("collapseDetails") : t("expandDetails");
  const showProjectHover = (event: React.PointerEvent<HTMLElement> | React.FocusEvent<HTMLElement>) => setHoverDetail?.(projectHoverPayload, event);
  const clearProjectHover = () => setHoverDetail?.(null);
  const clearProjectFocusHover = (event: React.FocusEvent<HTMLElement>) => {
    if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
    clearProjectHover();
  };
  return (
    <article className={rowClassName}>
      <div className="project-tree-head" onPointerEnter={showProjectHover} onPointerLeave={clearProjectHover} onFocus={showProjectHover} onBlur={clearProjectFocusHover}>
        <span className="project-rank">{rank}</span>
        <button className="project-disclosure" type="button" onClick={() => setExpanded(value => !value)} aria-expanded={expanded} aria-label={disclosureLabel}>
          <ChevronDown size={15} aria-hidden="true" />
        </button>
        <button className="project-select" type="button" data-focus-key={focusKey("project", projectId)} onClick={selectProject} aria-current={selected ? "true" : undefined} aria-expanded={expanded} aria-label={title}>
          <span>{title}</span>
          {project.branches?.length ? (
            <span className="project-branch-badge" title={project.branches.join(", ")}>
              <GitBranch size={9} aria-hidden="true" />
              {project.branches[0]}
              {project.branches.length > 1 ? ` +${project.branches.length - 1}` : ""}
            </span>
          ) : namedWorktrees.length ? (
            <span className="project-branch-badge" title={namedWorktrees.map((w) => w.name).join(", ")}>
              <GitBranch size={9} aria-hidden="true" />
              {namedWorktrees[0].name}
              {namedWorktrees.length > 1 ? ` +${namedWorktrees.length - 1}` : ""}
            </span>
          ) : null}
          {reviewCount ? <i className="project-review-chip" title={reviewTitle} aria-label={reviewTitle}><Info size={10} aria-hidden="true" />{reviewCount}</i> : null}
          <small>{projectAge}</small>
        </button>
        {compact ? <ProjectCompactMetrics t={t} counts={counts} processCount={processPressure} cpu={projectResources.cpu} memory={projectResources.memory} rate={rate} /> : <ProjectMetricMatrix t={t} counts={counts} processCount={processPressure} resourceText={resourceText} rate={rate} />}
        <ToolStrip t={t} tools={project.tools ?? []} />
      </div>
      {expanded ? (
        <>
          <div className="project-evidence-strip" aria-label={t("evidence")}>
            {evidenceItems.map((item) => (
              <span className={`project-evidence-chip ${item.tone ?? ""}`} key={item.label}>
                <b>{item.label}</b>
                <em>{item.value}</em>
              </span>
            ))}
          </div>
          <SessionTree t={t} sessions={sessions} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
        </>
      ) : null}
      {setHoverDetail ? null : <RowHoverDetail title={title} detail={projectHoverDetail} meta={projectHoverMeta} />}
    </article>
  );
});

type RateLabel = { text: string; unit: string; title: string };

function ProjectCompactMetrics({ t, counts, processCount, cpu, memory, rate }: { t: (key: string) => string; counts: RoleCounts; processCount: number; cpu: number; memory: number; rate: RateLabel }) {
  const activeMainTitle = projectMetricCellTitle(t, "active", "main", counts.activeMain);
  const activeSubagentTitle = projectMetricCellTitle(t, "active", "subagent", counts.activeSub);
  const activeTotalTitle = projectMetricCellTitle(t, "active", "total", counts.activeTotal);
  const allMainTitle = projectMetricCellTitle(t, "all", "main", counts.main);
  const allSubagentTitle = projectMetricCellTitle(t, "all", "subagent", counts.sub);
  const allTotalTitle = projectMetricCellTitle(t, "all", "total", counts.total);
  const activeTitle = `${activeTotalTitle} · ${activeMainTitle} · ${activeSubagentTitle}`;
  const allTitle = `${allTotalTitle} · ${allMainTitle} · ${allSubagentTitle}`;
  const processTitle = projectMetricProcessTitle(t, processCount);
  const resourceTitle = `${t("processCPU")}: ${formatCPU(cpu)} · ${t("processMemory")}: ${formatMemory(memory, t)}`;
  const signalTitle = `${rate.title} · ${resourceTitle}`;
  return (
    <div className="project-compact-metrics" aria-label={t("metricSessions")}>
      <span className={`project-compact-cluster active${counts.activeTotal ? "" : " is-zero"}`} aria-label={activeTitle} title={activeTitle}>
        <b>{t("activeShort")}</b>
        <strong aria-label={activeTotalTitle}>{counts.activeTotal}</strong>
        <em aria-label={`${activeMainTitle} · ${activeSubagentTitle}`}>
          <span>{t("mainShort")[0]}{counts.activeMain}</span>
          <span>{t("subagentShort")[0]}{counts.activeSub}</span>
        </em>
      </span>
      <span className={`project-compact-cluster all${counts.total ? "" : " is-zero"}`} aria-label={allTitle} title={allTitle}>
        <b>{t("allShort")}</b>
        <strong aria-label={allTotalTitle}>{counts.total}</strong>
        <em aria-label={`${allMainTitle} · ${allSubagentTitle}`}>
          <span>{t("mainShort")[0]}{counts.main}</span>
          <span>{t("subagentShort")[0]}{counts.sub}</span>
        </em>
      </span>
      <span className={`project-compact-proc${processCount ? "" : " is-zero"}`} aria-label={processTitle} title={processTitle}>
        <i>{t("processShort")}</i>
        <strong>{processCount}</strong>
      </span>
      <span className="project-compact-signals" aria-label={signalTitle} title={signalTitle}>
        <em className={`throughput${rate.unit ? "" : " unavailable"}`}><b>{t("outputRateShort")}</b><strong>{rate.text}</strong></em>
        <em><b>{t("cpu")}</b><strong>{formatCompactCPU(cpu)}</strong></em>
        <em><b>{t("memoryShort")}</b><strong>{formatCompactMemory(memory)}</strong></em>
      </span>
    </div>
  );
}

function ProjectMetricMatrix({ t, counts, processCount, resourceText, rate }: { t: (key: string) => string; counts: RoleCounts; processCount: number; resourceText: string; rate: RateLabel }) {
  const activeTitle = projectMetricGroupTitle(t, "active", counts);
  const allTitle = projectMetricGroupTitle(t, "all", counts);
  const mainTitle = projectMetricObjectTitle(t, "main");
  const subagentTitle = projectMetricObjectTitle(t, "subagent");
  const totalTitle = projectMetricObjectTitle(t, "total");
  const processTitle = projectMetricProcessTitle(t, processCount);
  return (
    <div className="project-matrix" aria-label={t("metricSessions")}>
      <span />
      <b aria-label={mainTitle}>{t("main")}</b>
      <b aria-label={subagentTitle}>{t("subagent")}</b>
      <b aria-label={totalTitle}>{t("total")}</b>
      <b aria-label={activeTitle}>{t("active")}</b>
      <ProjectMetricNumber t={t} scope="active" metric="main" value={counts.activeMain} />
      <ProjectMetricNumber t={t} scope="active" metric="subagent" value={counts.activeSub} />
      <ProjectMetricNumber t={t} scope="active" metric="total" value={counts.activeTotal} />
      <b aria-label={allTitle}>{t("all")}</b>
      <ProjectMetricNumber t={t} scope="all" metric="main" value={counts.main} />
      <ProjectMetricNumber t={t} scope="all" metric="subagent" value={counts.sub} />
      <ProjectMetricNumber t={t} scope="all" metric="total" value={counts.total} />
      <span className="project-proc" aria-label={processTitle}>
        <Server size={12} />
        <strong>{processCount}</strong>
        <em>{resourceText}</em>
      </span>
      <span className={`project-throughput${rate.unit ? "" : " unavailable"}`} aria-label={rate.title} title={rate.title}>
        <Gauge size={12} />
        <strong>{rate.text}</strong>
        <em>{rate.unit}</em>
      </span>
    </div>
  );
}

function ProjectMetricNumber({ t, scope, metric, value }: { t: (key: string) => string; scope: ProjectMetricScope; metric: ProjectMetricObject; value: number }) {
  const title = projectMetricCellTitle(t, scope, metric, value);
  return <strong aria-label={title}>{value}</strong>;
}

function ToolStrip({ t, tools }: { t: (key: string) => string; tools: ProjectTool[] }) {
  if (!tools.length) return null;
  return (
    <div className="tool-strip" aria-label={t("projectToolStripLabel")}>
      {tools.map((tool) => {
        const toolName = tool.tool || "unknown";
        const baseTitle = formatCopy(t("projectToolBadgeTooltip"), {
          tool: toolDisplayName(toolName),
          active: toolRecentMovementCount(tool),
          sessions: toolKnownSessionCount(tool),
        });
        const tokenTitle = tool.token_usage && tokenUsageHasValue(tool.token_usage) ? `${t("tokenUsage")}: ${formatTokenUsageSummary(tool.token_usage, t)}` : "";
        const title = tokenTitle ? `${baseTitle} ${tokenTitle}` : baseTitle;
        const provenance = tool.token_usage_source ? ` ${t("tokenSource")}: ${tokenUsageProvenanceLabel(t, tool.token_usage_source, tool.token_usage_confidence)}` : "";
        const movement = toolRecentMovementCount(tool);
        return (
          <span className={`tool-mark${movement ? "" : " is-zero"}`} key={toolName} aria-label={`${title}${provenance}`}>
            <ToolIcon t={t} tool={toolName} title={`${title}${provenance}`} />
            <strong>{movement}</strong>
            <small>/{toolKnownSessionCount(tool)}</small>
          </span>
        );
      })}
    </div>
  );
}

function projectMetricGroupTitle(t: (key: string) => string, scope: ProjectMetricScope, counts: RoleCounts): string {
  const active = scope === "active";
  return formatCopy(t("projectMetricGroupTooltip"), {
    group: projectMetricScopeLabel(t, scope),
    main: active ? counts.activeMain : counts.main,
    subagent: active ? counts.activeSub : counts.sub,
    sessions: active ? counts.activeTotal : counts.total,
    detail: projectMetricScopeHelp(t, scope),
  });
}

function projectMetricCellTitle(t: (key: string) => string, scope: ProjectMetricScope, metric: ProjectMetricObject, value: number): string {
  return formatCopy(t("projectMetricCellTooltip"), {
    scope: projectMetricScopeLabel(t, scope),
    metric: projectMetricObjectLabel(t, metric),
    value,
    detail: `${projectMetricScopeHelp(t, scope)} ${projectMetricObjectHelp(t, metric)}`,
  });
}

function projectMetricProcessTitle(t: (key: string) => string, value: number): string {
  return formatCopy(t("projectMetricProcessTooltip"), {
    value,
    detail: t("projectMetricProcessHelp"),
  });
}

function projectMetricObjectTitle(t: (key: string) => string, metric: ProjectMetricObject): string {
  return `${projectMetricObjectLabel(t, metric)}: ${projectMetricObjectHelp(t, metric)}`;
}

function projectMetricScopeLabel(t: (key: string) => string, scope: ProjectMetricScope): string {
  return scope === "active" ? t("active") : t("all");
}

function projectMetricScopeHelp(t: (key: string) => string, scope: ProjectMetricScope): string {
  return t(scope === "active" ? "projectMetricActiveGroupHelp" : "projectMetricAllGroupHelp");
}

function projectMetricObjectLabel(t: (key: string) => string, metric: ProjectMetricObject): string {
  if (metric === "main") return t("main");
  if (metric === "subagent") return t("subagent");
  return t("total");
}

function projectMetricObjectHelp(t: (key: string) => string, metric: ProjectMetricObject): string {
  if (metric === "main") return t("projectMetricMainHelp");
  if (metric === "subagent") return t("projectMetricSubagentHelp");
  return t("projectMetricTotalHelp");
}
