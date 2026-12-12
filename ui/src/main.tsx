import "./knowledge/trajectoryApi";
import React, { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { createRoot } from "react-dom/client";
import { copy, type Lang } from "./i18n";
import { tokenEvidenceAgents, untrackedMovingAgents } from "./lib/metricSemantics";
import { PopoverHero } from "./brand/PopoverHero";
import { useLiveTokenRate } from "./live/useLiveTokenRate";
import { useSnapshotController } from "./snapshot/useSnapshotController";
import { type TrendLane, type TrendRange } from "./trend/types";
import { type SessionScope, type PopoverView, type RailTab, type Selection, type Theme } from "./types/app";
import { Workbench, prefetchPopoverView } from "./shell/panels";
import { PopoverSurface } from "./popover/PopoverSurface";
import { POPOVER_VIEWS, PopoverFooter } from "./popover/PopoverFooter";
import { usePopoverHost } from "./shell/usePopoverHost";
import { LiveTokenRateReadout } from "./shared/Status";
import { TopbarControls, initialLang, htmlLang, initialTheme } from "./shell/Preferences";
import { TermLabel } from "./shared/Elements";
import "./tailwind.css";
import "./styles.css";
import "./styles/system-view.css";
import "./styles/popover-footer.css";
import "./styles/trend-range.css";
import "./styles/dashboard-footer.css";
import "./styles/metric-help.css";
import "./styles/popover-tabs.css";
import "./styles/system-process.css";
import "./styles/diagnostics.css";
import "./styles/lineage.css";
import "./styles/system-resource-inspector.css";
import "./styles/activity-process-trend.css";
import "./styles/throughput-trend.css";
import "./styles/online-processes.css";
import "./styles/brand-stage.css";


const DashboardSurface = React.lazy(async () => ({ default: (await import("./dashboard/DashboardSurface")).DashboardSurface }));

function App() {
  const view = window.location.pathname === "/dashboard" ? "dashboard" : "popover";
  const [lang, setLang] = useState<Lang>(() => initialLang());
  const [theme, setTheme] = useState<Theme>(() => initialTheme());
  const [railTab, setRailTab] = useState<RailTab>("projects");
  const [query, setQuery] = useState("");
  const [selection, setSelection] = useState<Selection>({ type: "overview", id: "overview" });
  const [popoverView, setPopoverView] = useState<PopoverView>(() => {
    const requested = new URLSearchParams(window.location.search).get("view");
    return POPOVER_VIEWS.includes(requested as PopoverView) ? requested as PopoverView : "online";
  });
  const [scope, setScope] = useState<SessionScope>("projects");
  const [trendRange, setTrendRange] = useState<TrendRange>("1D");
  const [trendSelection, setTrendSelection] = useState<Record<TrendLane, string | undefined>>({ history: undefined, runtime: undefined, throughput: undefined });
  const shellRef = useRef<HTMLDivElement | null>(null);
  const { snapshot, snapshotPending, pendingProgress, error, refreshing, refreshInterval, refreshSnapshot, chooseRefreshInterval, isSurfaceVisible, surfaceVisible } = useSnapshotController({ view, popoverView, shellRef });
  const liveTokenRate = useLiveTokenRate(surfaceVisible);

  usePopoverHost({
    enabled: view === "popover", shellRef, popoverView, theme, isSurfaceVisible,
    snapshotReady: Boolean(snapshot && !snapshotPending),
  });
  const t = useCallback((key: string) => copy[lang][key] || copy.en[key] || key, [lang]);
  const hasSnapshot = Boolean(snapshot);
  useEffect(() => {
    if (view !== "popover" || !hasSnapshot) return;
    // Warm the other tab chunks once the first surface has painted, so a later
    // switch mounts immediately instead of flashing a loading panel.
    const timer = window.setTimeout(() => POPOVER_VIEWS.forEach(prefetchPopoverView), 900);
    return () => window.clearTimeout(timer);
  }, [hasSnapshot, view]);
  useEffect(() => {
    document.documentElement.dataset.theme = theme;
    window.localStorage.setItem("agentload.theme", theme);
  }, [theme]);
  useEffect(() => {
    document.body.dataset.view = view;
  }, [view]);
  useEffect(() => {
    document.documentElement.lang = htmlLang(lang);
    window.localStorage.setItem("agentload.lang", lang);
  }, [lang]);
  const compact = view === "popover";
  const untrackedAgents = useMemo(() => untrackedMovingAgents(snapshot, tokenEvidenceAgents(snapshot)), [snapshot]);

  return (
    <div className={`app app-${view}`} ref={shellRef} onContextMenu={(event) => {
      if (compact && window.webkit?.messageHandlers?.agentLoadAction && !window.getSelection()?.toString() && !(event.target instanceof Element && event.target.closest("input, textarea, a, [contenteditable]"))) event.preventDefault();
    }}>
      {view === "popover" ? (
        <>
          <PopoverHero
            t={t}
            snapshot={snapshot}
            pending={snapshotPending}
            error={error}
            Term={TermLabel}
            onInspect={target => {
              setScope(target);
              setPopoverView("online");
            }}
            controls={<TopbarControls t={t} lang={lang} setLang={setLang} theme={theme} setTheme={setTheme} compact />}
            throughput={<LiveTokenRateReadout t={t} sample={liveTokenRate} untracked={untrackedAgents} compact onInspect={() => setPopoverView("throughput")} />}
          />
          <PopoverSurface
            t={t}
            snapshot={snapshot}
            snapshotPending={snapshotPending}
            pendingProgress={pendingProgress}
            scope={scope}
            setScope={setScope}
            liveTokenRate={liveTokenRate}
            error={error}
            selection={selection}
            setSelection={setSelection}
            popoverView={popoverView}
            trendRange={trendRange}
            setTrendRange={setTrendRange}
            trendSelection={trendSelection}
            setTrendSelection={setTrendSelection}
            surfaceVisible={surfaceVisible}
          />
          <PopoverFooter
            t={t}
            snapshot={snapshot}
            popoverView={popoverView}
            refreshing={refreshing}
            refreshSnapshot={refreshSnapshot}
            setPopoverView={setPopoverView}
            refreshInterval={refreshInterval}
            chooseRefreshInterval={chooseRefreshInterval}
          />
        </>
      ) : (
        <React.Suspense fallback={null}>
          <Workbench
            t={t}
            snapshot={snapshot}
            pending={snapshotPending}
            error={error}
            controls={<TopbarControls t={t} lang={lang} setLang={setLang} theme={theme} setTheme={setTheme} compact={false} />}
            live={<React.Suspense fallback={<p className="wb-loading" role="status">{t("wbLoading")}</p>}><DashboardSurface
              t={t}
              snapshot={snapshot}
              snapshotPending={snapshotPending}
              liveTokenRate={liveTokenRate}
              error={error}
              running={refreshing}
              refreshSnapshot={refreshSnapshot}
              refreshInterval={refreshInterval}
              chooseRefreshInterval={chooseRefreshInterval}
              selection={selection}
              setSelection={setSelection}
              railTab={railTab}
              setRailTab={setRailTab}
              query={query}
              setQuery={setQuery}
              trendRange={trendRange}
              setTrendRange={setTrendRange}
              trendSelection={trendSelection}
              setTrendSelection={setTrendSelection}
            /></React.Suspense>}
          />
        </React.Suspense>
      )}
    </div>
  );
}

createRoot(document.getElementById("root")!).render(
  <React.StrictMode>
    <App />
  </React.StrictMode>,
);
