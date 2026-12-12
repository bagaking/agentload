import { SectionTabs, type Section } from "../shared/SectionTabs";
import { Activity, ArrowUpRight, BookOpen, Gauge, Radar, Server, TrendingUp } from "lucide-react";
import { metricState } from "../lib/dashboardModel";
import { formatCopy, formatDateTime } from "../lib/format";
import { snapshotHumanReviewSessions } from "../lib/metricSemantics";
import { postHostAction } from "../lib/host";
import { type PopoverView } from "../types/app";
import { type Snapshot } from "../types/snapshot";
import { prefetchPopoverView } from "../shell/panels";
import { RefreshDock } from "../shell/RefreshDock";
import { focusKey } from "../shared/Elements";

const sections: readonly Section<PopoverView>[] = [
  { id: "throughput", label: "throughput", short: "navRate", icon: Gauge },
  { id: "activity", label: "activity", short: "navActivity", icon: TrendingUp },
  { id: "online", label: "online", short: "navOnline", icon: Activity },
  { id: "system", label: "system", short: "navSystem", icon: Server },
  { id: "knowledge", label: "knowledge", short: "navKnowledge", icon: BookOpen },
  { id: "diagnostics", label: "diagnostics", short: "navDiagnostics", icon: Radar },
];
export const POPOVER_VIEWS = sections.map(section => section.id);

export function PopoverFooter({
  t,
  snapshot,
  popoverView,
  refreshing,
  refreshSnapshot,
  setPopoverView,
  refreshInterval,
  chooseRefreshInterval,
}: {
  t: (key: string) => string;
  snapshot: Snapshot | null;
  popoverView: PopoverView;
  refreshing: boolean;
  refreshSnapshot: () => void;
  setPopoverView: (value: PopoverView) => void;
  refreshInterval: number;
  chooseRefreshInterval: (ms: number) => void;
}) {
  const generated = snapshot?.generated_at ? formatDateTime(snapshot.generated_at) : t("noData");
  const stateLabel = snapshot ? metricState(snapshot, t) : t("noData");
  const reviewCount = snapshotHumanReviewSessions(snapshot).length;
  return (
    <footer className="popover-footer">
      <RefreshDock
        t={t}
        generated={generated}
        stateLabel={stateLabel}
        refreshing={refreshing}
        refreshSnapshot={refreshSnapshot}
        refreshInterval={refreshInterval}
        chooseRefreshInterval={chooseRefreshInterval}
        surface="popover"
      />
      <div className="popover-footer-controls">
        <SectionTabs sections={sections} current={popoverView} t={t} label={t("view")}
          className="popover-view-switch" prefix="popover-view-" panel={id => "popover-panel-" + id}
          onSelect={setPopoverView} onWarm={prefetchPopoverView}
          badge={view => view === "online" && reviewCount > 0
            ? <strong className="view-attention-count" title={formatCopy(t("attentionAgentsTooltip"), { count: reviewCount })}>{reviewCount}</strong>
            : null} />
        <button className="footer-link" type="button" data-focus-key={focusKey("open-dashboard", "popover")} onClick={() => postHostAction("open_dashboard")} title={t("dashboard")} aria-label={t("dashboard")}>
          <ArrowUpRight size={14} />
        </button>
      </div>
    </footer>
  );
}
