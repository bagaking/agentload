import React, { useEffect, useState } from "react";
import { Bot, ChevronDown, Gauge, GitBranch, Search, Server } from "lucide-react";
import { confidenceLabel, freshnessLabel, toolDisplayName } from "../lib/activityModel";
import { buildRailItems, coordinationPostureLabel, dashboardProjectMeta, deferredScanValue, mappingHealthText, metricState, primaryEvidenceNote, statusTone, transcriptScanNote, transcriptScanSummary } from "../lib/dashboardModel";
import { clampPct, countLabel, formatCopy, formatDateTime, formatPct, formatRefreshInterval, pctPart } from "../lib/format";
import { currentKnownSessionCount, currentProcessPressureCount, currentRecentMovementCount, summaryMappedProcessCount, summaryMappingCoveragePct, summaryUnmappedProcessCount, tokenEvidenceAgents, untrackedMovingAgents } from "../lib/metricSemantics";
import { type TrendLane, type TrendRange } from "../trend/types";
import { type RailItem, type RailTab, type Selection } from "../types/app";
import { type AgeBucketSnapshot, type LiveTokenRateSample, type Snapshot } from "../types/snapshot";
import { TrendSuite } from "../shell/panels";
import { RefreshDock } from "../shell/RefreshDock";
import { LiveTokenRateReadout, ErrorBanner, EmptySurface, PanelLoading, CurrentMeaningStrip } from "../shared/Status";
import { ProjectAtlas } from "../projects/ProjectAtlas";
import { ProcessLedger, processResourceTotals, processResourceText } from "../processes/ProcessLedger";
import { Readout, ToolIcon, TermLabel, focusKey } from "../shared/Elements";

const INSPECTOR_INITIAL_LIMIT = 12;
export function DashboardSurface({
  t,
  snapshot,
  snapshotPending,
  liveTokenRate,
  error,
  running,
  refreshSnapshot,
  refreshInterval,
  chooseRefreshInterval,
  selection,
  setSelection,
  railTab,
  setRailTab,
  query,
  setQuery,
  trendRange,
  setTrendRange,
  trendSelection,
  setTrendSelection,
}: {
  t: (key: string) => string;
  snapshot: Snapshot | null;
  snapshotPending: boolean;
  liveTokenRate: LiveTokenRateSample | undefined;
  error: string | null;
  running: boolean;
  refreshSnapshot: () => void;
  refreshInterval: number;
  chooseRefreshInterval: (ms: number) => void;
  selection: Selection;
  setSelection: (value: Selection) => void;
  railTab: RailTab;
  setRailTab: (tab: RailTab) => void;
  query: string;
  setQuery: (value: string) => void;
  trendRange: TrendRange;
  setTrendRange: (value: TrendRange) => void;
  trendSelection: Record<TrendLane, string | undefined>;
  setTrendSelection: React.Dispatch<React.SetStateAction<Record<TrendLane, string | undefined>>>;
}) {
  if (!snapshot) return <EmptySurface t={t} error={error} pending={snapshotPending} />;
  const railItems = buildRailItems(t, snapshot, railTab, query);
  return (
    <main className="dashboard-surface">
      <ErrorBanner t={t} error={error} />
      <DashboardMasthead t={t} snapshot={snapshot} refreshInterval={refreshInterval} />
      <section className="dash-front-band">
        <section className="dash-field-index">
          <DashboardBandHead kicker={t("runtimeField")} title={t("activityCounts")} meta={dashboardProjectMeta(t, snapshot)} />
          <DashboardFieldGrid t={t} snapshot={snapshot} liveTokenRate={liveTokenRate} />
          <CurrentMeaningStrip t={t} snapshot={snapshot} compact />
        </section>
        <DashboardEvidenceColumn t={t} snapshot={snapshot} />
      </section>

      <section className="dash-atlas-band">
        <DashboardBandHead kicker={t("liveLedger")} title={t("projectSessionTree")} meta={`${snapshot.live_sessions?.length ?? 0} ${t("sessions")}`} />
        <div className="dash-atlas-grid">
          <div className="dash-atlas-panel">
            <ProjectAtlas t={t} snapshot={snapshot} liveTokenRate={liveTokenRate} selection={selection} setSelection={setSelection} limit={14} />
          </div>
          <DashboardSideRails t={t} snapshot={snapshot} />
        </div>
      </section>

      <React.Suspense fallback={<PanelLoading t={t} icon={<Gauge size={15} />} />}>
        <TrendSuite
          t={t}
          snapshot={snapshot}
          range={trendRange}
          setRange={setTrendRange}
          trendSelection={trendSelection}
          setTrendSelection={setTrendSelection}
        />
      </React.Suspense>

      <section className="dash-ledger-band">
        <DashboardBandHead kicker={t("liveLedger")} title={t("processLedger")} meta={`${snapshot.live_processes?.length ?? 0} ${t("processes")}`} />
        <ProcessLedger t={t} snapshot={snapshot} selection={selection} setSelection={setSelection} />
      </section>

      <DashboardInspectorStrip
        t={t}
        activeTab={railTab}
        setActiveTab={setRailTab}
        query={query}
        setQuery={setQuery}
        items={railItems}
        selection={selection}
        setSelection={setSelection}
      />

      <footer className="dashboard-footer">
        <RefreshDock
          t={t}
          generated={snapshot.generated_at ? formatDateTime(snapshot.generated_at) : t("unavailable")}
          stateLabel={metricState(snapshot, t)}
          refreshing={running}
          refreshSnapshot={refreshSnapshot}
          refreshInterval={refreshInterval}
          chooseRefreshInterval={chooseRefreshInterval}
          surface="dashboard"
        />
        <span className="dashboard-footer-note">{transcriptScanSummary(t, snapshot.transcript_stats ?? {})}</span>
      </footer>
    </main>
  );
}

// The masthead is a report header: state, identity, and the meta line. Its
// refresh controls moved to the footer dock, where both surfaces keep them.
function DashboardMasthead({
  t,
  snapshot,
  refreshInterval,
}: {
  t: (key: string) => string;
  snapshot: Snapshot;
  refreshInterval: number;
}) {
  const stats = snapshot.transcript_stats ?? {};
  const generated = snapshot.generated_at ? formatDateTime(snapshot.generated_at) : t("unavailable");
  const sourceState = stats.cached ? t("cached") : t("fresh");
  const subtitle = [sourceState, formatRefreshInterval(refreshInterval, t), generated].join(" · ");
  return (
    <section className="dashboard-masthead" aria-labelledby="dashboard-masthead-title">
      <div className="dashboard-masthead-copy">
        <div className="dashboard-masthead-kicker">
          <span className={`field-status ${statusTone(snapshot)}`}>{metricState(snapshot, t)}</span>
        </div>
        <h1 id="dashboard-masthead-title">{t("wbLiveTitle")}</h1>
        <p>{subtitle}</p>
      </div>
      <div className="dashboard-masthead-side">
        <div className="dashboard-masthead-meta">
          <span>
            <b>{t("observed")}</b>
            <strong>{generated}</strong>
          </span>
          <span>
            <b>{t("localSource")}</b>
            <strong>{sourceState}</strong>
          </span>
          <span>
            <b>{t("projectCounts")}</b>
            <strong>{dashboardProjectMeta(t, snapshot)}</strong>
          </span>
        </div>
      </div>
    </section>
  );
}

function DashboardBandHead({ kicker, title, meta }: { kicker: string; title: string; meta?: string }) {
  return (
    <div className="dash-band-head">
      <div>
        <span className="note-kicker">{kicker}</span>
        <h2>{title}</h2>
      </div>
      {meta ? <span>{meta}</span> : null}
    </div>
  );
}

function DashboardInspectorStrip({
  t,
  activeTab,
  setActiveTab,
  query,
  setQuery,
  items,
  selection,
  setSelection,
}: {
  t: (key: string) => string;
  activeTab: RailTab;
  setActiveTab: (tab: RailTab) => void;
  query: string;
  setQuery: (value: string) => void;
  items: RailItem[];
  selection: Selection;
  setSelection: (value: Selection) => void;
}) {
  const [showOverflow, setShowOverflow] = useState(false);
  useEffect(() => {
    setShowOverflow(false);
  }, [activeTab, query]);
  const hiddenCount = Math.max(0, items.length - INSPECTOR_INITIAL_LIMIT);
  const visibleItems = showOverflow ? items : items.slice(0, INSPECTOR_INITIAL_LIMIT);
  const overflowLabel = countLabel(t, showOverflow ? "lessCount" : "moreCount", hiddenCount);
  return (
    <section className="dash-inspector-strip" aria-label={t("inspect")}>
      <div className="dash-inspector-title">
        <span className="note-kicker">{t("inspect")}</span>
        <strong>{t("projects")} / {t("sessions")} / {t("processes")}</strong>
      </div>
      <div className="dash-inspector-controls">
        <div className="rail-tabs" role="tablist">
          {(["projects", "sessions", "processes"] as RailTab[]).map((tab) => (
            <button key={tab} className={`rail-tab ${activeTab === tab ? "is-active" : ""}`} type="button" role="tab" data-focus-key={focusKey("dashboard-inspector-tab", tab)} onClick={() => setActiveTab(tab)}>
              {tab === "projects" ? <GitBranch size={14} /> : tab === "sessions" ? <Bot size={14} /> : <Server size={14} />}
              {t(tab)}
            </button>
          ))}
        </div>
        <div className="rail-search">
          <Search size={15} />
          <input value={query} onChange={(event) => setQuery(event.target.value)} placeholder={t("search")} autoComplete="off" spellCheck={false} />
        </div>
      </div>
      <div className="dash-inspector-list">
        <button className={`ledger-chip overview ${selection.type === "overview" ? "is-selected" : ""}`} type="button" data-focus-key={focusKey("dashboard-inspector-item", "overview")} onClick={() => setSelection({ type: "overview", id: "overview" })}>
          <span>{t("overview")}</span>
          <em>/api</em>
        </button>
        {visibleItems.map((item) => (
          <button
            className={`ledger-chip ${selection.id === item.id && selection.type === item.type ? "is-selected" : ""}`}
            type="button"
            key={`${item.type}-${item.id}`}
            data-focus-key={focusKey("dashboard-inspector-item", item.type, item.id)}
            onClick={() => setSelection({ type: item.type, id: item.id } as Selection)}
          >
            <span>{item.title}</span>
            <em>{item.value}</em>
          </button>
        ))}
        {hiddenCount ? (
          <button className={`session-tree-more inspector-more ${showOverflow ? "is-expanded" : ""}`} type="button" data-focus-key={focusKey("dashboard-inspector-more", activeTab)} onClick={() => setShowOverflow((value) => !value)} aria-expanded={showOverflow} aria-label={overflowLabel} title={overflowLabel}>
            <ChevronDown size={12} aria-hidden="true" />
            <span>{overflowLabel}</span>
          </button>
        ) : null}
      </div>
    </section>
  );
}

function DashboardFieldGrid({ t, snapshot, liveTokenRate }: { t: (key: string) => string; snapshot: Snapshot; liveTokenRate: LiveTokenRateSample | undefined }) {
  const current = snapshot.current ?? {};
  const summary = snapshot.summary ?? {};
  const active = currentRecentMovementCount(current);
  const sessions = currentKnownSessionCount(current);
  const mapped = summaryMappedProcessCount(summary);
  const unmatched = summaryUnmappedProcessCount(summary);
  const pids = currentProcessPressureCount(current);
  const coverage = clampPct(summaryMappingCoveragePct(summary));
  const resources = processResourceTotals(snapshot.live_processes);
  return (
    <>
      <div className="dash-field-grid">
        <article className="dash-support-cell burst">
          <span><TermLabel label={t("metricFresh")} tip={t("tipActiveBurst")} /></span>
          <strong>{active}</strong>
          <em>{t("activeBurstHint")}</em>
        </article>
        <article className="dash-support-cell session">
          <span><TermLabel label={t("metricKnownSessions")} tip={t("tipSessions")} /></span>
          <strong>{sessions}</strong>
          <em>{t("liveIdle").replace("{live}", String(summary.active_sessions ?? 0)).replace("{idle}", String(summary.idle_sessions ?? 0))}</em>
        </article>
        <article className="dash-support-cell mapping">
          <span><TermLabel label={t("mappingHealth")} tip={t("tipMappingHealth")} /></span>
          <strong>{formatPct(summaryMappingCoveragePct(summary))}</strong>
          <em>{`${mapped} ${t("mapped")} / ${unmatched} ${t("unmatched")}`}</em>
        </article>
      </div>
      <LiveTokenRateReadout t={t} sample={liveTokenRate} untracked={untrackedMovingAgents(snapshot, tokenEvidenceAgents(snapshot))} />
      <div className="dash-process-diagnostic" aria-label={t("processPressure")}>
        <span><Server size={12} aria-hidden="true" /><TermLabel label={t("processPressure")} tip={t("tipPids")} /></span>
        <strong>{pids}</strong>
        <em>{`${processResourceText(t, resources.cpu, resources.memory)} · ${formatCopy(t("processDiagnosticFormula"), { pids, mapped, unmatched })}`}</em>
        <i aria-hidden="true"><b style={{ width: `${coverage}%` }} /></i>
      </div>
    </>
  );
}

function DashboardEvidenceColumn({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const stats = snapshot.transcript_stats ?? {};
  const summary = snapshot.summary ?? {};
  return (
    <aside className="dash-evidence-column">
      <DashboardBandHead kicker={t("evidenceColumn")} title={t("runtimeEvidence")} meta={t("scanAndMapping")} />
      <div className="dash-evidence-block">
        <div className="evidence-grid">
          <Readout label={t("scan")} tip={t("tipScanner")} value={`${stats.parsed_files ?? 0}/${stats.scanned_files ?? 0}`} />
          <Readout label={t("deferred")} tip={t("tipDeferredScan")} value={deferredScanValue(t, stats)} />
          <Readout label={t("tail")} tip={t("tipTailScan")} value={String(stats.tail_parsed_files ?? 0)} />
          <Readout label={t("metricMatched")} tip={t("tipMappingHealth")} value={formatPct(summaryMappingCoveragePct(summary))} />
        </div>
        <EvidenceHealth t={t} snapshot={snapshot} />
      </div>
      <div className="dash-evidence-block tool-split">
        <div className="dash-mini-head">
          <h3>{t("toolSplit")}</h3>
          <span>{t("topLiveMix")}</span>
        </div>
        <ToolMix t={t} snapshot={snapshot} />
      </div>
    </aside>
  );
}

function EvidenceHealth({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const stats = snapshot.transcript_stats ?? {};
  const summary = snapshot.summary ?? {};
  const current = snapshot.current ?? {};
  const coverage = clampPct(summaryMappingCoveragePct(summary));
  const tone = coverage >= 80 ? "good" : coverage >= 50 ? "warn" : "bad";
  return (
    <section className={`evidence-health ${tone}`} aria-label={t("evidenceHealth")}>
      <article className="evidence-note mapping-note">
        <div className="evidence-note-head">
          <span><TermLabel label={t("mappingHealth")} tip={t("tipMappingHealth")} /></span>
          <strong>{formatPct(summaryMappingCoveragePct(summary))}</strong>
        </div>
        <div className="mapping-meter" style={{ "--coverage": `${coverage}%` } as React.CSSProperties}>
          <i />
        </div>
        <p>{mappingHealthText(t, snapshot)}</p>
      </article>
      <article className="evidence-note scanner-note">
        <div className="evidence-note-head">
          <span><TermLabel label={t("scanState")} tip={t("tipScanner")} /></span>
          <strong>{stats.cached ? t("cached") : t("fresh")}</strong>
        </div>
        <p>{transcriptScanSummary(t, stats, snapshot.history?.retained_sample_count)}</p>
        <p>{transcriptScanNote(t, stats)}</p>
      </article>
      <article className="evidence-note signal-note">
        <div className="evidence-note-head">
          <span>{t("evidenceNote")}</span>
          <strong>{coordinationPostureLabel(snapshot, t)}</strong>
        </div>
        <p>{primaryEvidenceNote(t, snapshot)}</p>
        <em>{currentProcessPressureCount(current)} {t("processesObserved")}</em>
      </article>
    </section>
  );
}

function DashboardSideRails({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  return (
    <aside className="dash-atlas-side">
      <section className="dash-side-module">
        <div className="dash-mini-head"><h3>{t("calibration")}</h3><span>{t("currentMeaning")}</span></div>
        <CalibrationRail t={t} snapshot={snapshot} />
      </section>
      <section className="dash-side-module">
        <div className="dash-mini-head"><h3>{t("candidateWorkitems")}</h3><span>{t("sessionProcessMix")}</span></div>
        <CandidateWorkitemsRail t={t} snapshot={snapshot} limit={3} />
      </section>
      <section className="dash-side-module">
        <div className="dash-mini-head"><h3>{t("sessionAge")}</h3><span>{t("currentFreshnessBuckets")}</span></div>
        <AgeRail t={t} buckets={snapshot.age_buckets ?? []} />
      </section>
      <section className="dash-side-module">
        <div className="dash-mini-head"><h3>{t("evidenceConfidence")}</h3><span>{t("confidence")}</span></div>
        <ConfidenceGrid t={t} snapshot={snapshot} />
      </section>
    </aside>
  );
}

function CalibrationRail({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const current = snapshot.current ?? {};
  const summary = snapshot.summary ?? {};
  const trustedScale = Math.max(1, currentRecentMovementCount(current), currentKnownSessionCount(current));
  const mapped = summaryMappedProcessCount(summary);
  const unmatched = summaryUnmappedProcessCount(summary);
  const pids = currentProcessPressureCount(current);
  const coverage = clampPct(summaryMappingCoveragePct(summary));
  const rows = [
    {
      key: "burst",
      label: t("active"),
      tip: t("tipActiveBurst"),
      value: currentRecentMovementCount(current),
      primary: t("activeBurstHint"),
      secondary: t("currentScale"),
      pct: pctPart(currentRecentMovementCount(current), trustedScale),
    },
    {
      key: "session",
      label: t("metricKnownSessions"),
      tip: t("tipSessions"),
      value: currentKnownSessionCount(current),
      primary: t("knownSessions"),
      secondary: t("liveIdle")
        .replace("{live}", String(summary.active_sessions ?? 0))
        .replace("{idle}", String(summary.idle_sessions ?? 0)),
      pct: pctPart(currentKnownSessionCount(current), trustedScale),
    },
    {
      key: "mapping",
      label: t("mappingHealth"),
      tip: t("tipMappingHealth"),
      value: formatPct(summaryMappingCoveragePct(summary)),
      primary: t("processEvidenceMapped"),
      secondary: `${mapped} ${t("mapped")} · ${unmatched} ${t("unmatched")}`,
      pct: coverage,
    },
  ];
  return (
    <div className="calibration-rail">
      {rows.map((row) => (
        <article className={`calibration-row ${row.key}`} key={row.key}>
          <div className="calibration-row-head">
            <span><TermLabel label={row.label} tip={row.tip} /></span>
            <strong>{row.value}</strong>
          </div>
          <i aria-hidden="true"><b style={{ width: `${clampPct(row.pct, 4)}%` }} /></i>
          <p>{row.primary}</p>
          <em>{row.secondary}</em>
        </article>
      ))}
      <article className="calibration-row process-diagnostic">
        <div className="calibration-row-head">
          <span><TermLabel label={t("processPressure")} tip={t("tipPids")} /></span>
          <strong>{pids}</strong>
        </div>
        <i aria-hidden="true"><b style={{ width: `${coverage}%` }} /></i>
        <p>{t("visibleProcesses")}</p>
        <em>{formatCopy(t("processDiagnosticFormula"), { pids, mapped, unmatched })}</em>
      </article>
    </div>
  );
}

function AgeRail({ t, buckets }: { t: (key: string) => string; buckets: AgeBucketSnapshot[] }) {
  const max = Math.max(1, ...buckets.map((bucket) => bucket.count ?? 0));
  return (
    <div className="age-rail">
      {buckets.length ? buckets.map((bucket) => (
        <div className="age-row" key={bucket.label || "bucket"}>
          <span>{bucket.label || t("unavailable")}</span>
          <i><b style={{ width: `${clampPct(((bucket.count ?? 0) / max) * 100, 3)}%` }} /></i>
          <strong>{bucket.count ?? 0}</strong>
        </div>
      )) : <span className="muted-inline">{t("unavailable")}</span>}
    </div>
  );
}

function ConfidenceGrid({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const fromProjects = (snapshot.project_focus ?? []).flatMap((project) => project.confidence_breakdown ?? []);
  const counts = new Map<string, number>();
  fromProjects.forEach((item) => {
    const level = confidenceLabel(t, item.level);
    counts.set(level, (counts.get(level) ?? 0) + (item.count ?? 0));
  });
  if (!counts.size) {
    (snapshot.live_sessions ?? []).forEach((session) => {
      const level = confidenceLabel(t, session.confidence);
      counts.set(level, (counts.get(level) ?? 0) + 1);
    });
  }
  const risk = snapshot.coordination_risk ?? {};
  const summary = snapshot.summary ?? {};
  const facts = [
    { label: t("candidateCoverage"), value: formatPct(risk.candidate_workitem_coverage_pct), warn: false },
    { label: t("lowConfidence"), value: String(risk.low_confidence_session_count ?? 0), warn: (risk.low_confidence_session_count ?? 0) > 0 },
    { label: t("stale"), value: String(risk.stale_session_count ?? 0), warn: (risk.stale_session_count ?? 0) > 0 },
    { label: t("unmatched"), value: String(risk.orphan_process_count ?? summaryUnmappedProcessCount(summary)), warn: (risk.orphan_process_count ?? summaryUnmappedProcessCount(summary)) > 0 },
  ];
  return (
    <div className="confidence-grid">
      {facts.map((fact) => (
        <span className={fact.warn ? "warn" : ""} key={fact.label}><b>{fact.label}</b><strong>{fact.value}</strong></span>
      ))}
      {Array.from(counts.entries()).map(([level, count]) => (
        <span key={level}><b>{level}</b><strong>{count}</strong></span>
      ))}
    </div>
  );
}

function CandidateWorkitemsRail({ t, snapshot, limit = 5 }: { t: (key: string) => string; snapshot: Snapshot; limit?: number }) {
  const rows = [...(snapshot.candidate_workitems ?? [])]
    .sort((a, b) => (b.session_count ?? 0) - (a.session_count ?? 0))
    .slice(0, limit);
  if (!rows.length) return <span className="muted-inline">{t("unavailable")}</span>;
  return (
    <div className="candidate-rail">
      {rows.map((item, index) => (
        <article className="candidate-row" key={item.key || `${item.project}-${item.tool}-${index}`}>
          <div className="candidate-main">
            <ToolIcon t={t} tool={item.tool || "unknown"} />
            <span>
              <strong>{item.project || t("unassigned")}</strong>
              <em>{freshnessLabel(t, item.freshness_bucket)} · {confidenceLabel(t, item.confidence)}</em>
            </span>
          </div>
          <div className="candidate-mix" title={t("sessionProcessMix")}>
            <b>{item.session_count ?? 0}</b>
            <i>/</i>
            <b>{item.process_count ?? 0}</b>
          </div>
        </article>
      ))}
    </div>
  );
}

function ToolMix({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const tools = Object.entries(snapshot.current_by_tool ?? {}).sort((a, b) => currentKnownSessionCount(b[1]) - currentKnownSessionCount(a[1]));
  return (
    <div className="tool-mix">
      {tools.length ? tools.slice(0, 4).map(([tool, metrics]) => (
        <span className="tool-mix-item" key={tool}>
          <ToolIcon t={t} tool={tool} />
          <strong>{toolDisplayName(tool)}</strong>
          <em>{currentRecentMovementCount(metrics)}/{currentKnownSessionCount(metrics)}</em>
        </span>
      )) : <span className="muted-inline">{t("unavailable")}</span>}
    </div>
  );
}
