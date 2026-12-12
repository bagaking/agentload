import React from "react";
import { type PopoverView } from "../types/app";

// One promise per chunk: hover/idle prefetch and React.lazy share it, so a tab
// whose module already arrived renders without a Suspense fallback frame.
function once<T>(load: () => Promise<T>): () => Promise<T> {
  let pending: Promise<T> | null = null;
  return () => {
    pending ??= load().catch((error) => {
      pending = null;
      throw error;
    });
    return pending;
  };
}
const loadTrendSuite = once(() => import("../trend/TrendSuite"));
const loadDiagnostics = once(() => import("../diagnostics/DiagnosticsPanel"));
const loadSystemDeck = once(() => import("../system/SystemResourceDeck"));
const loadKnowledge = once(() => import("../knowledge/KnowledgeView"));
export const TrendSuite = React.lazy(async () => ({ default: (await loadTrendSuite()).TrendSuite }));
export const DiagnosticsPanel = React.lazy(async () => ({ default: (await loadDiagnostics()).DiagnosticsPanel }));
export const SystemResourceDeck = React.lazy(async () => ({ default: (await loadSystemDeck()).SystemResourceDeck }));
export const KnowledgeWorkspace = React.lazy(async () => ({ default: (await loadKnowledge()).KnowledgeView }));
export const Workbench = React.lazy(async () => ({ default: (await import("../workbench/Workbench")).Workbench }));
const POPOVER_VIEW_LOADERS: Partial<Record<PopoverView, () => Promise<unknown>>> = {
  throughput: loadTrendSuite,
  activity: loadTrendSuite,
  system: loadSystemDeck,
  knowledge: loadKnowledge,
  diagnostics: loadDiagnostics,
};
export function prefetchPopoverView(view: PopoverView) {
  void POPOVER_VIEW_LOADERS[view]?.().catch(() => undefined);
}
