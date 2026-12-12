import React, { useCallback, useEffect, useRef, useState } from "react";
import { Activity, BookOpen, Cpu, Gauge, Radar, TrendingUp } from "lucide-react";
import { deferredScanValue } from "../lib/dashboardModel";
import { formatAge, formatDateTime, formatPct } from "../lib/format";
import { currentHasRecentMovement, summaryMappedProcessCount, summaryMappingCoveragePct, summaryUnmappedProcessCount } from "../lib/metricSemantics";
import { type PendingProgress } from "../snapshot/useSnapshotController";
import { useLiveSystemResources } from "../system/useLiveSystemResources";
import { type TrendLane, type TrendRange } from "../trend/types";
import { type SessionScope, type PopoverView, type Selection } from "../types/app";
import { type LiveTokenRateSample, type Snapshot } from "../types/snapshot";
import { TrendSuite, DiagnosticsPanel, SystemResourceDeck, KnowledgeWorkspace } from "../shell/panels";
import { type HoverDetailPayload, type HoverDetailSink, type HoverDetailState, PopoverHoverInspector, hoverPointFromEvent, hoverInspectorPlacement } from "./SessionHover";
import { ErrorBanner, EmptySurface, PanelLoading, CurrentMeaningStrip } from "../shared/Status";
import { SessionBrowser } from "./SessionBrowser";
import { PopoverProcessPanel, processResourceTotals } from "../processes/ProcessLedger";
import { TermLabel } from "../shared/Elements";

export function PopoverSurface({
  t,
  snapshot,
  snapshotPending,
  pendingProgress,
  scope,
  setScope,
  liveTokenRate,
  error,
  selection,
  setSelection,
  popoverView,
  trendRange,
  setTrendRange,
  trendSelection,
  setTrendSelection,
  surfaceVisible,
}: {
  t: (key: string) => string;
  snapshot: Snapshot | null;
  snapshotPending: boolean;
  pendingProgress: PendingProgress | null;
  scope: SessionScope;
  setScope: (scope: SessionScope) => void;
  liveTokenRate: LiveTokenRateSample | undefined;
  error: string | null;
  selection: Selection;
  setSelection: (value: Selection) => void;
  popoverView: PopoverView;
  trendRange: TrendRange;
  setTrendRange: (value: TrendRange) => void;
  trendSelection: Record<TrendLane, string | undefined>;
  setTrendSelection: React.Dispatch<React.SetStateAction<Record<TrendLane, string | undefined>>>;
  surfaceVisible: boolean;
}) {
  const [hoverDetail, setHoverDetailState] = useState<HoverDetailState | null>(null);
  const hideHoverDetailTimerRef = useRef<number | null>(null);
  const hoverInspectorRef = useRef<HTMLElement | null>(null);
  const hoverKindRef = useRef<HoverDetailPayload["kind"] | null>(null);
  const clearHoverDetailTimer = useCallback(() => {
    if (hideHoverDetailTimerRef.current !== null) {
      window.clearTimeout(hideHoverDetailTimerRef.current);
      hideHoverDetailTimerRef.current = null;
    }
  }, []);
  // Position is written straight to the floating node so pointer moves never
  // re-render the popover tree; only enter/leave update the payload state.
  const positionHoverInspector = useCallback((x: number, y: number) => {
    const node = hoverInspectorRef.current;
    const kind = hoverKindRef.current;
    if (!node || !kind) return;
    const placement = hoverInspectorPlacement(kind, x, y);
    node.style.left = `${placement.left}px`;
    node.style.top = `${placement.top}px`;
    node.style.setProperty("--hover-width", `${placement.width}px`);
  }, []);
  const setHoverDetail = useCallback<HoverDetailSink>((detail, event) => {
    clearHoverDetailTimer();
    if (!detail) {
      hoverKindRef.current = null;
      hideHoverDetailTimerRef.current = window.setTimeout(() => {
        setHoverDetailState((current) => current ? { ...current, visible: false } : null);
      }, 140);
      return;
    }
    hoverKindRef.current = detail.kind;
    setHoverDetailState({ detail, visible: true });
    const point = hoverPointFromEvent(event);
    positionHoverInspector(point.x, point.y);
  }, [clearHoverDetailTimer, positionHoverInspector]);
  const onSurfacePointerMove = useCallback((event: React.PointerEvent<HTMLDivElement>) => {
    if (!hoverKindRef.current) return;
    positionHoverInspector(event.clientX, event.clientY);
  }, [positionHoverInspector]);
  useEffect(() => {
    clearHoverDetailTimer();
    hoverKindRef.current = null;
    setHoverDetailState(null);
  }, [clearHoverDetailTimer, popoverView, snapshot?.generated_at, snapshot?.refresh_slot_id, scope]);
  useEffect(() => () => clearHoverDetailTimer(), [clearHoverDetailTimer]);

  const scrollRef = useRef<HTMLDivElement>(null);
  useEffect(() => {
    scrollRef.current?.scrollTo(0, 0);
  }, [popoverView, scope]);

  const online = popoverView === "online";
  const trend = popoverView === "throughput" || popoverView === "activity";
  if (!snapshot && popoverView !== "knowledge") {
    return <EmptySurface t={t} compact error={error} pending={snapshotPending} progress={pendingProgress} />;
  }
  return (
    <main className="popover-surface">
      <div className="popover-current-surface" onPointerMove={onSurfacePointerMove}>
        <div className="popover-current-scroll" ref={scrollRef}>
          <ErrorBanner t={t} error={error} compact />
          <div className="popover-view-shell">
            <section className="popover-view-panel online" id="popover-panel-online" role="tabpanel"
              aria-labelledby="popover-view-online" hidden={!online}>
              {snapshot && <section className="popover-panel audit-shell">
                <SessionBrowser t={t} snapshot={snapshot} liveTokenRate={liveTokenRate} scope={scope} setScope={setScope}
                  selection={selection} setSelection={setSelection} setHoverDetail={setHoverDetail} />
                <PopoverRuntimeInstrument t={t} snapshot={snapshot} />
                <PopoverProcessPanel t={t} snapshot={snapshot} selection={selection} setSelection={setSelection} context="online" />
                <ScanBoundary t={t} snapshot={snapshot} />
              </section>}
            </section>
            {!online && <section className={`popover-view-panel ${popoverView}`} id={`popover-panel-${popoverView}`}
              role="tabpanel" aria-labelledby={`popover-view-${popoverView}`}>
              {popoverView === "knowledge" && (
                <React.Suspense fallback={<PanelLoading t={t} icon={<BookOpen size={15} />} />}>
                  <KnowledgeWorkspace t={t} surfaceVisible={surfaceVisible} />
                </React.Suspense>
              )}
              {snapshot && trend && (
                <React.Suspense fallback={<PanelLoading t={t} icon={popoverView === "throughput" ? <Gauge size={15} /> : <TrendingUp size={15} />} />}>
                  <TrendSuite t={t} snapshot={snapshot} compact lane={popoverView} range={trendRange} setRange={setTrendRange}
                    trendSelection={trendSelection} setTrendSelection={setTrendSelection} />
                </React.Suspense>
              )}
              {snapshot && popoverView === "system" && (
                <PopoverSystemPanel t={t} snapshot={snapshot} selection={selection} setSelection={setSelection} active={surfaceVisible} />
              )}
              {snapshot && popoverView === "diagnostics" && (
                <React.Suspense fallback={<PanelLoading t={t} icon={<Radar size={15} />} />}>
                  <DiagnosticsPanel t={t} snapshot={snapshot} active={surfaceVisible} />
                </React.Suspense>
              )}
            </section>}
          </div>
        </div>
        {online && <PopoverHoverInspector t={t} detail={hoverDetail} inspectorRef={hoverInspectorRef} />}
      </div>
    </main>
  );
}

function PopoverSystemPanel({ t, snapshot, selection, setSelection, active }: { t: (key: string) => string; snapshot: Snapshot; selection: Selection; setSelection: (value: Selection) => void; active: boolean }) {
  const { resources, history } = useLiveSystemResources(snapshot.system_resources, active);
  const processes = snapshot.live_processes ?? [];
  const processTotals = processResourceTotals(processes);
  const sampledAt = resources?.sampled_at ? formatDateTime(resources.sampled_at) : t("unavailable");
  return (
    <section className="popover-panel system-shell">
      <div className="system-headline">
        <div>
          <span className="note-kicker">{t("system")}</span>
          <h2>{t("systemResources")}</h2>
        </div>
        <span>{t("liveSample")} · {sampledAt}</span>
      </div>
      <React.Suspense fallback={<PanelLoading t={t} icon={<Cpu size={15} />} />}>
        <SystemResourceDeck
          t={t}
          resources={resources}
          history={history}
          processCount={processes.length}
          processCPU={processTotals.cpu}
          processMemory={processTotals.memory}
          mappedProcesses={summaryMappedProcessCount(snapshot.summary)}
          unmappedProcesses={summaryUnmappedProcessCount(snapshot.summary)}
          processEvidenceComplete={!snapshot.process_stats?.incomplete}
        />
      </React.Suspense>
      <PopoverProcessPanel t={t} snapshot={snapshot} selection={selection} setSelection={setSelection} context="system" />
    </section>
  );
}

function PopoverRuntimeInstrument({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const current = snapshot.current ?? {};
  const summary = snapshot.summary ?? {};
  const active = currentHasRecentMovement(current);
  const mapped = summaryMappedProcessCount(summary);
  const unmatched = summaryUnmappedProcessCount(summary);
  // Recent movement and known sessions live in the hero readouts above every
  // tab; repeating them here would show the same number twice in one view.
  return (
    <section className={`popover-instrument ${active ? "is-active" : ""}`} aria-label={t("runtimeField")}>
      <dl className="instrument-readout">
        <div className="instrument-readout-row mapping">
          <dt><TermLabel label={t("mappingHealth")} tip={t("tipMappingHealth")} /></dt>
          <dd>
            <strong>{formatPct(summaryMappingCoveragePct(summary))}</strong>
            <em>{`${mapped} ${t("mapped")} / ${unmatched} ${t("unmatched")}`}</em>
          </dd>
        </div>
      </dl>
      <CurrentMeaningStrip t={t} snapshot={snapshot} compact />
    </section>
  );
}

function ScanBoundary({ t, snapshot }: { t: (key: string) => string; snapshot: Snapshot }) {
  const stats = snapshot.transcript_stats ?? {};
  const pieces = [
    { label: t("parsed"), value: stats.parsed_files ?? 0 },
    { label: t("candidates"), value: stats.scanned_files ?? 0 },
    { label: t("deferred"), value: deferredScanValue(t, stats) },
    { label: t("tail"), value: stats.tail_parsed_files ?? 0 },
    { label: t("source"), value: stats.cached ? t("cached") : t("fresh") },
    { label: t("scanWindow"), value: formatAge(stats.foreground_scan_lookback_seconds, t) },
  ];
  return (
    <section className="scan-boundary" aria-label={t("scan")}>
      <div className="scan-boundary-main">
        <Activity size={15} />
        <span>{t("scan")}</span>
      </div>
      <div className="scan-boundary-grid">
        {pieces.map((piece) => (
          <span className="scan-readout" key={piece.label} title={`${piece.label}: ${piece.value}`}>
            <b>{piece.label}</b>
            <strong>{piece.value}</strong>
          </span>
        ))}
      </div>
    </section>
  );
}
