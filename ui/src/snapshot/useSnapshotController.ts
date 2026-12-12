import { useCallback, useEffect, useRef, useState, type RefObject } from "react";
import { captureViewportState, restoreViewportState } from "./viewport";
import { isPartial, requestSlot, waitForSlot } from "./refresh";
import type { PopoverView, RefreshReason } from "../types/app";
import type { Snapshot, TranscriptStats } from "../types/snapshot";

// Facts from a partial cold-scan snapshot. They describe scan progress only;
// the partial projection itself never becomes the displayed snapshot.
export type PendingProgress = { startedAt: number; transcript?: TranscriptStats; processIncomplete: boolean };

const DEFAULT_REFRESH_INTERVAL_MS = 300_000;
const READER_CONTEXT_TTL_MS = 20_000;
const READER_REFRESH_FLOOR_MS = 60_000;
export const REFRESH_INTERVALS_MS = [30_000, 60_000, 120_000, 300_000, 0] as const;
const REFRESH_INTERVAL_STORAGE_KEY = "agentload.refreshIntervalMs.v5";

type SurfaceView = "popover" | "dashboard";

export function useSnapshotController({
  view,
  popoverView,
  shellRef,
}: {
  view: SurfaceView;
  popoverView: PopoverView;
  shellRef: RefObject<HTMLElement | null>;
}) {
  const [snapshot, setSnapshot] = useState<Snapshot | null>(null);
  const [snapshotPending, setSnapshotPending] = useState(true);
  const [pendingProgress, setPendingProgress] = useState<PendingProgress | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [refreshing, setRefreshing] = useState(false);
  const [refreshInterval, setRefreshInterval] = useState<number>(() => initialRefreshInterval());
  const [surfaceVersion, setSurfaceVersion] = useState(0);
  const lastRenderTokenRef = useRef("");
  const lastSnapshotETagRef = useRef("");
  const lastSnapshotReceivedAtRef = useRef(0);
  const snapshotRef = useRef<Snapshot | null>(null);
  const popoverVisibleRef = useRef(!window.webkit?.messageHandlers?.agentLoadAction);
  const fetchInFlightRef = useRef<Promise<void> | null>(null);
  const refreshTimerRef = useRef<number | null>(null);
  const pendingRetryRef = useRef<number | null>(null);
  const readerActiveUntilRef = useRef(0);

  const isSurfaceVisible = useCallback(
    () => surfaceVisible(view, popoverVisibleRef.current),
    [view],
  );
  const reportError = useCallback((err: unknown) => {
    setSnapshotPending(false);
    setError(err instanceof Error ? err.message : String(err));
  }, []);
  const markReaderInteraction = useCallback(() => {
    readerActiveUntilRef.current = Date.now() + READER_CONTEXT_TTL_MS;
  }, []);
  const fetchSnapshot = useCallback(async (reason: RefreshReason = "auto") => {
    if (reason === "auto" && !surfaceVisible(view, popoverVisibleRef.current)) return;
    if (fetchInFlightRef.current) return fetchInFlightRef.current;
    const fetchWork = (async () => {
      const headers: HeadersInit = {};
      if (reason === "auto" && lastSnapshotETagRef.current) {
        headers["If-None-Match"] = lastSnapshotETagRef.current;
      }
      const response = await fetch("/api/snapshot", { cache: "no-store", headers });
      if (response.status === 304) {
        lastSnapshotReceivedAtRef.current = Date.now();
        setError(null);
        return;
      }
      if (!response.ok) throw new Error(`HTTP ${response.status}`);
      const next = (await response.json()) as Snapshot;
      lastSnapshotETagRef.current = response.headers.get("ETag") || "";
      lastSnapshotReceivedAtRef.current = Date.now();
      if (isPartial(next)) {
        // A cold scan may return a partial snapshot when its waiter times out.
        // Do not promote that empty projection into the durable UI state: the
        // observer keeps the scan flight alive and a short retry will pick up
        // the complete evidence once it is ready.
        setSnapshotPending(true);
        setError(null);
        setPendingProgress((current) => ({
          startedAt: current?.startedAt ?? Date.now(),
          transcript: next.transcript_stats,
          processIncomplete: Boolean(next.process_stats?.incomplete),
        }));
        if (pendingRetryRef.current === null && surfaceVisible(view, popoverVisibleRef.current)) {
          pendingRetryRef.current = window.setTimeout(() => {
            pendingRetryRef.current = null;
            if (surfaceVisible(view, popoverVisibleRef.current)) void fetchSnapshot("initial").catch(reportError);
          }, 2_000);
        }
        return;
      }
      if (pendingRetryRef.current !== null) {
        window.clearTimeout(pendingRetryRef.current);
        pendingRetryRef.current = null;
      }
      setSnapshotPending(false);
      setPendingProgress(null);
      const token = next.refresh_slot_id || next.generated_at || "";
      if (token && token === lastRenderTokenRef.current) {
        snapshotRef.current = next;
        setError(null);
        return;
      }
      const viewport = reason === "auto" && snapshotRef.current ? captureViewportState(shellRef.current) : null;
      lastRenderTokenRef.current = token;
      snapshotRef.current = next;
      setSnapshot(next);
      setError(null);
      if (viewport) restoreViewportState(viewport);
    })();
    fetchInFlightRef.current = fetchWork;
    try {
      await fetchWork;
    } finally {
      fetchInFlightRef.current = null;
    }
  }, [reportError, shellRef, view]);

  const refreshingRef = useRef(false);
  const refresh = useCallback(async (reason: "manual" | "auto") => {
    if (refreshingRef.current) return;
    refreshingRef.current = true;
    setRefreshing(true);
    try {
      const slot = await requestSlot(refreshInterval);
      if (lastRenderTokenRef.current === slot) {
        await fetchSnapshot(reason);
      } else {
        // Manual requests must finish even if the user immediately dismisses
        // the popover. In manual mode there is no automatic refresh on reopen.
        await waitForSlot(slot, () => lastRenderTokenRef.current, () => fetchSnapshot(reason),
          reason === "auto" ? isSurfaceVisible : undefined);
      }
    } catch (err) {
      reportError(err);
    } finally {
      refreshingRef.current = false;
      setRefreshing(false);
    }
  }, [fetchSnapshot, isSurfaceVisible, refreshInterval, reportError]);
  const refreshSnapshot = useCallback(() => refresh("manual"), [refresh]);
  const chooseRefreshInterval = useCallback((next: number) => {
    if (!REFRESH_INTERVALS_MS.includes(next as (typeof REFRESH_INTERVALS_MS)[number])) return;
    window.localStorage.setItem(REFRESH_INTERVAL_STORAGE_KEY, String(next));
    setRefreshInterval(next);
  }, []);

  useEffect(() => {
    void fetchSnapshot("initial").catch(reportError);
  }, [fetchSnapshot, reportError]);

  useEffect(() => () => {
    if (pendingRetryRef.current !== null) window.clearTimeout(pendingRetryRef.current);
  }, []);

  useEffect(() => {
    let cancelled = false;
    const clearTimer = () => {
      if (refreshTimerRef.current !== null) {
        window.clearTimeout(refreshTimerRef.current);
        refreshTimerRef.current = null;
      }
    };
    const schedule = () => {
      clearTimer();
      const wait = effectiveAutoRefreshDelay(view, popoverView, refreshInterval, popoverVisibleRef.current, shellRef.current, readerActiveUntilRef.current);
      if (!wait || cancelled) return;
      const armedAt = Date.now();
      const fire = async () => {
        refreshTimerRef.current = null;
        if (cancelled || !surfaceVisible(view, popoverVisibleRef.current)) return;
        const required = effectiveAutoRefreshDelay(view, popoverView, refreshInterval, popoverVisibleRef.current, shellRef.current, readerActiveUntilRef.current);
        if (!required) return;
        const readyAt = Math.max(armedAt, readerActiveUntilRef.current - READER_CONTEXT_TTL_MS) + required;
        const remaining = readyAt - Date.now();
        if (remaining > 0) {
          refreshTimerRef.current = window.setTimeout(fire, remaining);
          return;
        }
        if (!fetchInFlightRef.current) await refresh("auto");
        if (!cancelled) schedule();
      };
      refreshTimerRef.current = window.setTimeout(fire, wait);
    };
    schedule();
    return () => {
      cancelled = true;
      clearTimer();
    };
  }, [popoverView, refresh, refreshInterval, shellRef, surfaceVersion, view]);

  useEffect(() => {
    const onVisibilityChange = () => {
      setSurfaceVersion(value => value + 1);
      if (!isSurfaceVisible()) {
        if (pendingRetryRef.current !== null) window.clearTimeout(pendingRetryRef.current);
        pendingRetryRef.current = null;
        return;
      }
      if (!snapshotRef.current || snapshotPending) {
        void fetchSnapshot("initial").catch(reportError);
      } else if (refreshInterval && Date.now() - lastSnapshotReceivedAtRef.current >= refreshInterval) {
        void refresh("auto");
      }
    };
    const onPopoverShown = () => {
      popoverVisibleRef.current = true;
      onVisibilityChange();
    };
    const onPopoverHidden = () => {
      popoverVisibleRef.current = false;
      onVisibilityChange();
    };
    document.addEventListener("visibilitychange", onVisibilityChange);
    window.addEventListener("agentLoadPopoverShown", onPopoverShown);
    window.addEventListener("agentLoadPopoverHidden", onPopoverHidden);
    return () => {
      document.removeEventListener("visibilitychange", onVisibilityChange);
      window.removeEventListener("agentLoadPopoverShown", onPopoverShown);
      window.removeEventListener("agentLoadPopoverHidden", onPopoverHidden);
    };
  }, [fetchSnapshot, isSurfaceVisible, snapshotPending, refresh, refreshInterval, reportError]);

  useEffect(() => {
    const shouldMarkReaderEvent = (event: Event) => {
      const target = event.target;
      if (event.type === "scroll" && (target === document || target === document.scrollingElement || target === document.documentElement)) return true;
      return target instanceof Node && Boolean(shellRef.current?.contains(target));
    };
    const onReaderEvent = (event: Event) => {
      if (shouldMarkReaderEvent(event)) markReaderInteraction();
    };
    document.addEventListener("click", onReaderEvent, true);
    document.addEventListener("keydown", onReaderEvent, true);
    document.addEventListener("scroll", onReaderEvent, true);
    return () => {
      document.removeEventListener("click", onReaderEvent, true);
      document.removeEventListener("keydown", onReaderEvent, true);
      document.removeEventListener("scroll", onReaderEvent, true);
    };
  }, [markReaderInteraction, shellRef]);

  return {
    snapshot,
    snapshotPending,
    pendingProgress,
    error,
    refreshing,
    refreshInterval,
    refreshSnapshot,
    chooseRefreshInterval,
    isSurfaceVisible,
    surfaceVisible: isSurfaceVisible(),
  };
}

function initialRefreshInterval(): number {
  const stored = window.localStorage.getItem(REFRESH_INTERVAL_STORAGE_KEY);
  if (stored === null) return DEFAULT_REFRESH_INTERVAL_MS;
  const raw = Number(stored);
  return REFRESH_INTERVALS_MS.includes(raw as (typeof REFRESH_INTERVALS_MS)[number]) ? raw : DEFAULT_REFRESH_INTERVAL_MS;
}

function surfaceVisible(view: SurfaceView, popoverVisible: boolean): boolean {
  if (document.visibilityState && document.visibilityState !== "visible") return false;
  return view !== "popover" || popoverVisible;
}

function effectiveAutoRefreshDelay(
  view: SurfaceView,
  popoverView: PopoverView,
  refreshInterval: number,
  popoverVisible: boolean,
  shell: HTMLElement | null,
  readerActiveUntil: number,
): number {
  if (!refreshInterval || !surfaceVisible(view, popoverVisible)) return 0;
  return readerContextActive(view, popoverView, shell, readerActiveUntil) ? Math.max(refreshInterval, READER_REFRESH_FLOOR_MS) : refreshInterval;
}

function readerContextActive(view: SurfaceView, popoverView: PopoverView, shell: HTMLElement | null, readerActiveUntil: number): boolean {
  if (readerActiveUntil > Date.now()) return true;
  if (document.scrollingElement && document.scrollingElement.scrollTop > 8) return true;
  const root = shell ?? document;
  if (root.querySelector('[aria-expanded="true"]')) return true;
  if (view === "popover") {
    if (popoverView === "throughput" || popoverView === "activity" || popoverView === "diagnostics") return true;
    const scroller = root.querySelector<HTMLElement>(".popover-current-scroll");
    if (scroller && scroller.scrollTop > 8) return true;
  }
  return false;
}
