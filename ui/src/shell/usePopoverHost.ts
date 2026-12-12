import { useEffect, useRef, type RefObject } from "react";
import type { PopoverView, Theme } from "../types/app";

type HostState = {
  enabled: boolean;
  shellRef: RefObject<HTMLElement | null>;
  popoverView: PopoverView;
  theme: Theme;
  snapshotReady: boolean;
  isSurfaceVisible: () => boolean;
};

export function usePopoverHost({ enabled, shellRef, popoverView, theme, snapshotReady, isSurfaceVisible }: HostState) {
  const popoverResizeRequestRef = useRef<(() => void) | null>(null);

  useEffect(() => {
    const shell = shellRef.current;
    if (!enabled || !shell) return;
    let frame = 0;
    const host = window.webkit?.messageHandlers?.agentLoadAction;
    const notify = () => {
      const ready = popoverView === "knowledge"
        ? Boolean(shell.querySelector('[data-knowledge-ready="true"]'))
        : snapshotReady;
      document.documentElement.dataset.meaningfulReady = String(ready);
      host?.postMessage({ action: "content_ready", ready });
      window.cancelAnimationFrame(frame);
      const generation = window.agentLoadPaintGeneration ?? 0;
      if (!generation) {
        host?.postMessage({ action: "popover_surface_ready", generation, theme });
        return;
      }
      // Give WebKit a paint between mounting the surface and notifying AppKit.
      frame = window.requestAnimationFrame(() => {
        frame = window.requestAnimationFrame(() => {
          if (window.agentLoadPaintGeneration !== generation) return;
          host?.postMessage({ action: "popover_surface_ready", generation, theme });
          if (ready) host?.postMessage({ action: "popover_paint", generation });
        });
      });
    };
    const observer = new MutationObserver(notify);
    if (popoverView === "knowledge") {
      observer.observe(shell, { subtree: true, attributes: true, childList: true, attributeFilter: ["data-knowledge-ready"] });
    }
    // The native show handler already acknowledges a previously mounted surface.
    notify();
    return () => {
      observer.disconnect();
      window.cancelAnimationFrame(frame);
    };
  }, [enabled, shellRef, snapshotReady, popoverView, theme]);

  useEffect(() => {
    if (!enabled) return;
    const target = shellRef.current;
    if (!target) return;
    let resizeFrame = 0;
    let settledTimer = 0;
    let lastHeight = 0;
    const postResize = () => {
      if (!isSurfaceVisible()) return;
      const height = Math.ceil(Math.min(Math.max(target.scrollHeight || 420, 320), 580));
      if (Math.abs(height - lastHeight) < 2) return;
      lastHeight = height;
      window.webkit?.messageHandlers?.agentLoadResize?.postMessage({ height });
    };
    const requestResize = () => {
      if (!isSurfaceVisible() || resizeFrame) return;
      resizeFrame = window.requestAnimationFrame(() => {
        resizeFrame = 0;
        postResize();
      });
    };
    const requestSettledResize = () => {
      requestResize();
      window.clearTimeout(settledTimer);
      settledTimer = window.setTimeout(requestResize, 120);
    };
    const observer = new ResizeObserver(requestSettledResize);
    observer.observe(target);
    popoverResizeRequestRef.current = requestSettledResize;
    const onVisible = () => requestSettledResize();
    const onDocumentVisibility = () => {
      if (isSurfaceVisible()) requestSettledResize();
    };
    requestSettledResize();
    window.addEventListener("agentLoadPopoverShown", onVisible);
    document.addEventListener("visibilitychange", onDocumentVisibility);
    return () => {
      popoverResizeRequestRef.current = null;
      observer.disconnect();
      if (resizeFrame) window.cancelAnimationFrame(resizeFrame);
      window.clearTimeout(settledTimer);
      window.removeEventListener("agentLoadPopoverShown", onVisible);
      document.removeEventListener("visibilitychange", onDocumentVisibility);
    };
  }, [isSurfaceVisible, enabled]);
  useEffect(() => {
    popoverResizeRequestRef.current?.();
  }, [snapshotReady, popoverView, theme]);
}
