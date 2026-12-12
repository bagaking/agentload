import React, { useEffect, useId, useState } from "react";
import { Activity, Gauge, Info, Terminal } from "lucide-react";
import { toolDisplayName } from "../lib/activityModel";
import { activeWindowLabel, currentMeaningLead, currentMeaningPoints, primaryEvidenceNote } from "../lib/dashboardModel";
import { formatAge, formatCopy, formatTokenRate } from "../lib/format";
import { liveTokenRateValue, normalizedLiveTokenRateState } from "../lib/metricSemantics";
import { type PendingProgress } from "../snapshot/useSnapshotController";
import { type LiveTokenRateSample, type Snapshot } from "../types/snapshot";
import { TermLabel, focusKey } from "./Elements";

export function LiveTokenRateReadout({ t, sample, untracked = [], compact = false, showLabel = true, onInspect }: { t: (key: string) => string; sample: LiveTokenRateSample | undefined; untracked?: string[]; compact?: boolean; showLabel?: boolean; onInspect?: () => void }) {
  const state = normalizedLiveTokenRateState(sample);
  const rate = liveTokenRateValue(sample);
  const window = formatAge(sample?.window_seconds || 300, t);
  const sessions = Math.max(0, Math.round(sample?.active_sessions || 0));
  let detail = t("outputThroughputNoData");
  if (state === "live") detail = formatCopy(t("outputThroughputLiveDetail"), { window, sessions });
  else if (state === "zero") detail = formatCopy(t("outputThroughputZeroDetail"), { window });
  else if (state === "stale") detail = t("outputThroughputStale");
  else if (state === "unavailable") detail = outputThroughputUnavailableDetail(t, sample?.unavailable_reason);
  // A partial sample is a real measurement of a known subset, so the number
  // stays and the detail line says what it covers — blanking it would hide
  // throughput exactly when there is the most of it.
  const partial = sample?.coverage === "partial" && rate !== null;
  if (partial) {
    // Two shapes of partial: a countable file cap, and a watcher gap whose
    // missing volume cannot be counted at all. Both are floors; only the first
    // can say how much of the set it saw.
    detail = sample?.coverage_reason
      ? t("outputThroughputPartialWatch")
      : formatCopy(t("outputThroughputPartialCoverage"), {
          tracked: sample?.tracked_file_count ?? 0,
          eligible: sample?.eligible_file_count ?? 0,
        });
  }
  if (untracked.length) detail = `${detail} · ${formatCopy(t("outputThroughputUntracked"), { agents: untracked.map(toolDisplayName).join(", ") })}`;
  const value = rate === null ? "—" : formatTokenRate(rate);
  const accessible = `${t("outputThroughput")}: ${partial ? "\u2265 " : ""}${value}${rate === null ? "" : ` ${t("tokenRateUnit")}`}. ${detail}`;
  return (
    <div className={`live-token-rate-readout ${compact ? "compact" : ""} is-${state} ${partial ? "is-partial" : ""}`} role="group" aria-label={accessible} title={detail} tabIndex={onInspect ? undefined : 0}>
      {showLabel ? <span><Gauge size={12} aria-hidden="true" /><TermLabel label={t("outputThroughput")} tip={t("tipOutputThroughput")} /></span> : null}
      <strong>{partial ? <span className="rate-floor-mark" aria-hidden="true">≥</span> : null}{value}{rate === null ? null : <small>{t("tokenRateUnit")}</small>}</strong>
      <em>{detail}</em>
      {onInspect && <button className="readout-action" type="button" onClick={onInspect} aria-label={t("throughput")} aria-description={accessible} title={detail} />}
    </div>
  );
}

function outputThroughputUnavailableDetail(t: (key: string) => string, reason?: string): string {
  if (reason === "not_configured") return t("outputThroughputUnavailableNotConfigured");
  if (reason === "watch_incomplete") return t("outputThroughputUnavailableWatchIncomplete");
  return t("outputThroughputUnavailable");
}

export function ErrorBanner({ t, error, compact = false }: { t: (key: string) => string; error: string | null; compact?: boolean }) {
  if (!error) return null;
  return (
    <div className={`warning-banner snapshot-error ${compact ? "compact" : ""}`} role="status" aria-live="polite">
      <span>{t("failedSnapshot").replace("{message}", error === "refreshTimeout" ? t("refreshTimeout") : error)}</span>
    </div>
  );
}

export function EmptySurface({ t, compact = false, error = null, pending = false, progress = null }: { t: (key: string) => string; compact?: boolean; error?: string | null; pending?: boolean; progress?: PendingProgress | null }) {
  const title = pending ? t("samplingPendingTitle") : error ? t("noCurrentSnapshotTitle") : t("noData");
  const detail = pending ? t("samplingPendingDetail") : error ? t("noCurrentSnapshotDetail") : t("emptySub");
  return (
    <main className={compact ? "popover-surface" : "dashboard-surface"}>
      <ErrorBanner t={t} error={error} compact={compact} />
      <section className={`empty-pane ${pending ? "is-pending" : ""}`} aria-busy={pending}>
        <div className="empty-glyph"><Terminal size={34} /></div>
        <p className="empty-title">{title}</p>
        <p className="empty-sub">{detail}</p>
        {pending && progress ? <ScanProgress t={t} progress={progress} /> : null}
      </section>
    </main>
  );
}

// Counts from the partial cold-scan snapshot. Deferred files are background
// history work, not a remaining-work denominator, so no percentage is shown.
function ScanProgress({ t, progress }: { t: (key: string) => string; progress: PendingProgress }) {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const timer = window.setInterval(() => setNow(Date.now()), 1000);
    return () => window.clearInterval(timer);
  }, []);
  const stats = progress.transcript;
  const elapsed = Math.max(0, Math.round((now - progress.startedAt) / 1000));
  return (
    <dl className="scan-progress" role="status" aria-live="polite">
      {stats ? (
        <>
          <div><dt>{t("scanProgressParsed")}</dt><dd>{(stats.parsed_files ?? 0).toLocaleString()}</dd></div>
          <div><dt>{t("scanProgressDeferred")}</dt><dd>{(stats.deferred_files ?? 0).toLocaleString()}</dd></div>
        </>
      ) : null}
      <div><dt>{t("scanProgressProcess")}</dt><dd>{progress.processIncomplete ? t("scanProgressRunning") : t("scanProgressDone")}</dd></div>
      <div><dt>{t("scanProgressElapsed")}</dt><dd>{formatCopy(t("scanProgressSeconds"), { seconds: elapsed })}</dd></div>
    </dl>
  );
}

export function PanelLoading({ t, icon }: { t: (key: string) => string; icon: React.ReactNode }) {
  return (
    <section className="empty-inline panel-loading" aria-live="polite">
      {icon}
      <span>{t("wbLoading")}</span>
    </section>
  );
}

export function CurrentMeaningStrip({ t, snapshot, compact = false }: { t: (key: string) => string; snapshot: Snapshot; compact?: boolean }) {
  const detailsId = useId();
  const [expanded, setExpanded] = useState(!compact);
  const lead = currentMeaningLead(t, snapshot);
  const points = currentMeaningPoints(t, snapshot).slice(0, compact ? 2 : 3);
  const activeWindow = activeWindowLabel(t, snapshot);
  return (
    <section className={`meaning-strip ${compact ? "compact" : ""} ${expanded ? "is-expanded" : ""}`}>
      <div className="meaning-head">
        <Activity size={15} />
        <strong>{t("currentMeaning")}</strong>
        <em title={`${t("activeDefinitionLabel")}: ${activeWindow}`}>{activeWindow}</em>
        <button
          className="disclosure-icon-btn"
          type="button"
          data-focus-key={focusKey("meaning-detail", compact ? "compact" : "full")}
          aria-label={expanded ? t("collapseDetails") : t("expandDetails")}
          aria-expanded={expanded}
          aria-controls={detailsId}
          onClick={() => setExpanded((value) => !value)}
          title={expanded ? t("collapseDetails") : t("expandDetails")}
        >
          <Info size={12} />
        </button>
      </div>
      <p>{lead}</p>
      <div className="meaning-detail-grid" id={detailsId} hidden={!expanded}>
        <span>
          <b>{t("metricExplanation")}</b>
          <em>{`${lead} ${t("metricLegend")} ${t("activeThinkingCaveat")}`}</em>
        </span>
        <span>
          <b>{t("evidenceNote")}</b>
          <em>{primaryEvidenceNote(t, snapshot)}</em>
        </span>
      </div>
      {points.length ? (
        <div className="meaning-point-row" hidden={!expanded}>
          {points.map((point) => <span key={point}>{point}</span>)}
        </div>
      ) : null}
    </section>
  );
}
