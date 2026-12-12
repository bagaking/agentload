import { useEffect, useRef, useState } from "react";
import { CheckCircle2, Pause, RefreshCw } from "lucide-react";
import { formatRefreshInterval } from "../lib/format";
import { REFRESH_INTERVALS_MS } from "../snapshot/useSnapshotController";
import { focusKey } from "../shared/Elements";

// The refresh timestamp plus its cadence menu. Both surfaces put this in their
// bottom-left corner, so it lives in one component rather than two that drift.
export function RefreshDock({
  t,
  generated,
  stateLabel,
  refreshing,
  refreshSnapshot,
  refreshInterval,
  chooseRefreshInterval,
  surface,
}: {
  t: (key: string) => string;
  generated: string;
  stateLabel: string;
  refreshing: boolean;
  refreshSnapshot: () => void;
  refreshInterval: number;
  chooseRefreshInterval: (ms: number) => void;
  surface: "popover" | "dashboard";
}) {
  const [cadenceOpen, setCadenceOpen] = useState(false);
  const cadenceRef = useRef<HTMLDivElement | null>(null);
  const triggerRef = useRef<HTMLButtonElement>(null);
  const closeMenu = () => {
    setCadenceOpen(false);
    triggerRef.current?.focus({ preventScroll: true });
  };
  useEffect(() => {
    if (!cadenceOpen) return;
    cadenceRef.current?.querySelector<HTMLButtonElement>('[aria-checked="true"]')?.focus({ preventScroll: true });
    const onPointerDown = (event: PointerEvent) => {
      if (!cadenceRef.current?.contains(event.target as Node | null)) setCadenceOpen(false);
    };
    const onKeyDown = (event: KeyboardEvent) => {
      if (event.key === "Escape") {
        event.preventDefault();
        closeMenu();
      }
    };
    document.addEventListener("pointerdown", onPointerDown, true);
    document.addEventListener("keydown", onKeyDown, true);
    return () => {
      document.removeEventListener("pointerdown", onPointerDown, true);
      document.removeEventListener("keydown", onKeyDown, true);
    };
  }, [cadenceOpen]);
  return (
    <div className="footer-meta" role="group" aria-label={t("refresh")}>
      <button
        className={`footer-refresh ${refreshing ? "is-refreshing" : ""}`}
        type="button"
        data-focus-key={focusKey("refresh-dock", surface)}
        onClick={refreshSnapshot}
        disabled={refreshing}
        title={`${refreshing ? t("running") : t("refresh")} · ${stateLabel} · ${generated}`}
        aria-label={`${refreshing ? t("running") : t("refresh")} · ${generated}`}
        aria-busy={refreshing}
      >
        <RefreshCw size={11} className={refreshing ? "spin" : ""} aria-hidden="true" />
        <span className="footer-time">{generated}</span>
      </button>
      <div className="footer-cadence" ref={cadenceRef} onBlur={event => {
        if (event.relatedTarget && !event.currentTarget.contains(event.relatedTarget)) setCadenceOpen(false);
      }}>
        <button
          className={`footer-cadence-pill ${refreshInterval ? "" : "is-paused"}`}
          type="button"
          data-focus-key={focusKey("refresh-interval", surface)}
          onClick={() => setCadenceOpen((value) => !value)}
          ref={triggerRef}
          aria-haspopup="menu"
          aria-expanded={cadenceOpen}
          title={`${t("autoRefresh")}: ${formatRefreshInterval(refreshInterval, t)}`}
          aria-label={`${t("autoRefresh")}: ${formatRefreshInterval(refreshInterval, t)}`}
        >
          {refreshInterval ? <span>{formatRefreshInterval(refreshInterval, t)}</span> : <Pause size={9} aria-hidden="true" />}
        </button>
        {cadenceOpen ? (
          <div className="footer-cadence-menu" role="menu" aria-label={t("autoRefresh")} onKeyDown={event => {
            const items = Array.from(event.currentTarget.querySelectorAll("button"));
            const index = items.indexOf(document.activeElement as HTMLButtonElement);
            const last = items.length - 1;
            const destination: Record<string, number> = {
              ArrowUp: index === 0 ? last : index - 1, ArrowDown: index === last ? 0 : index + 1, Home: 0, End: last,
            };
            const next = items[destination[event.key]];
            if (next) {
              event.preventDefault();
              next.focus();
            }
          }}>
            {REFRESH_INTERVALS_MS.map((ms) => {
              const selected = ms === refreshInterval;
              return (
                <button
                  key={ms}
                  type="button"
                  role="menuitemradio"
                  tabIndex={-1}
                  aria-checked={selected}
                  className={selected ? "is-selected" : ""}
                  onClick={() => {
                    chooseRefreshInterval(ms);
                    closeMenu();
                  }}
                >
                  <span>{formatRefreshInterval(ms, t)}</span>
                  {selected ? <CheckCircle2 className="cadence-check" size={12} aria-hidden="true" /> : null}
                </button>
              );
            })}
          </div>
        ) : null}
      </div>
    </div>
  );
}
