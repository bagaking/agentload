import React, { useEffect, useRef, useState } from "react";
import type { SessionScope } from "../types/app";
import type { Snapshot } from "../types/snapshot";
import { formatCopy } from "../lib/format";
import { currentKnownSessionCount } from "../lib/metricSemantics";
import { porterReading, type PorterReading, type PorterState } from "./porterState";
import porterWork from "./porter-work.webp";
import porterReview from "./porter-review.webp";
import porterGap from "./porter-gap.webp";
import porterIdle from "./porter-idle.webp";
import porterScan from "./porter-scan.webp";

const PORTER_ART: Record<PorterState, string> = {
  work: porterWork,
  review: porterReview,
  gap: porterGap,
  idle: porterIdle,
  scan: porterScan,
};

type Term = React.ComponentType<{ label: string; tip: string }>;

export function PopoverHero({
  t,
  snapshot,
  pending,
  error,
  controls,
  throughput,
  Term,
  onInspect,
}: {
  t: (key: string) => string;
  snapshot: Snapshot | null;
  pending: boolean;
  error: string | null;
  controls: React.ReactNode;
  throughput: React.ReactNode;
  Term: Term;
  onInspect: (target: Exclude<SessionScope, "projects">) => void;
}) {
  const reading = porterReading(snapshot, pending, error);
  const sweep = useStageSweep();
  const status = heroStatus(t, reading, snapshot);
  const summary = snapshot?.summary;
  const known = snapshot ? currentKnownSessionCount(snapshot.current) : null;
  return (
    <header className={`porter-hero is-${reading.state}`} data-porter={reading.state}>
      <span className="porter-sweep" key={sweep} aria-hidden="true" />
      <PorterArt state={reading.state} />
      <div className="porter-copy">
        <span className="porter-wordmark" aria-label="Agent Load" title={t("heroTagline")}><span>AGENT</span><b>LOAD</b></span>
        <span className={`porter-status ${reading.stale ? "is-stale" : ""}`} role="status" title={error ?? undefined}>
          <i aria-hidden="true" />
          <span>{status}</span>
        </span>
      </div>
      <div className="porter-controls">{controls}</div>
      <div className="porter-readouts">
        <HeroReadout
          className="movement"
          inspectLabel={t("inspectSessions").replace("{scope}", t("metricFresh"))}
          onInspect={() => onInspect("movement")}
          label={<Term label={t("metricFresh")} tip={t("tipActiveBurst")} />}
          value={snapshot ? reading.movementCount : null}
          active={reading.movementCount > 0}
        />
        <HeroReadout
          className="sessions"
          inspectLabel={t("inspectSessions").replace("{scope}", t("metricKnownSessions"))}
          onInspect={() => onInspect("sessions")}
          label={<Term label={t("metricKnownSessions")} tip={t("tipSessions")} />}
          value={known}
          detail={summary ? formatCopy(t("liveIdle"), { live: summary.active_sessions ?? 0, idle: summary.idle_sessions ?? 0 }) : undefined}
        />
        <div className="porter-readout throughput">{throughput}</div>
        <HeroReadout
          className="review"
          inspectLabel={t("inspectSessions").replace("{scope}", t("heroReview"))}
          onInspect={() => onInspect("review")}
          label={<Term label={t("heroReview")} tip={t("tipHeroReview")} />}
          value={snapshot ? reading.reviewCount : null}
          active={reading.reviewCount > 0}
        />
      </div>
    </header>
  );
}

export function heroStatus(t: (key: string) => string, reading: PorterReading, snapshot: Snapshot | null): string {
  if (!snapshot) return reading.state === "scan" ? t("heroStatusScan") : t("heroStatusOffline");
  if (reading.state === "scan") return t("heroStatusRefreshing");
  if (reading.stale) return t("heroStatusStale");
  if (reading.state === "review") return formatCopy(t("heroStatusReview"), { n: reading.reviewCount });
  if (reading.state === "work") return formatCopy(t("heroStatusWork"), { n: reading.movementCount });
  return t("heroStatusIdle");
}

function HeroReadout({ className, label, value, detail, active = false, onInspect, inspectLabel }: { onInspect: () => void; inspectLabel: string; className: string; label: React.ReactNode; value: number | null; detail?: string; active?: boolean }) {
  return (
    <div className={`porter-readout ${className} ${active ? "is-active" : ""}`} role="group">
      <span className="porter-readout-label">{label}</span>
      <strong key={value ?? "none"}>{value ?? "—"}</strong>
      {detail ? <em>{detail}</em> : null}
      {value !== null && <button className="readout-action" type="button" onClick={onInspect} aria-label={inspectLabel} title={inspectLabel} />}
    </div>
  );
}

export function PorterArt({ state }: { state: PorterState }) {
  const ref = useRef<HTMLSpanElement | null>(null);
  const tilt = (event: React.PointerEvent<HTMLSpanElement>) => {
    const target = ref.current;
    if (!target) return;
    const rect = target.getBoundingClientRect();
    const x = (event.clientX - rect.left) / rect.width - 0.5;
    const y = (event.clientY - rect.top) / rect.height - 0.5;
    target.style.setProperty("--tilt-x", `${(-y * 10).toFixed(2)}deg`);
    target.style.setProperty("--tilt-y", `${(x * 14).toFixed(2)}deg`);
  };
  const reset = () => {
    const target = ref.current;
    if (!target) return;
    target.style.removeProperty("--tilt-x");
    target.style.removeProperty("--tilt-y");
  };
  return (
    <span className="porter-art" ref={ref} onPointerMove={tilt} onPointerLeave={reset} aria-hidden="true">
      <img key={state} src={PORTER_ART[state]} alt="" width={256} height={256} decoding="async" draggable={false} />
    </span>
  );
}

// Replays the one-shot stage light each time the native host reveals the
// popover; nothing loops while it sits idle.
function useStageSweep(): number {
  const [generation, setGeneration] = useState(0);
  useEffect(() => {
    const replay = () => setGeneration((value) => value + 1);
    window.addEventListener("agentLoadPopoverShown", replay);
    return () => window.removeEventListener("agentLoadPopoverShown", replay);
  }, []);
  return generation;
}
