import type { ActiveElementIdentity, ViewportState } from "../types/app";

export function captureViewportState(shell: HTMLElement | null): ViewportState {
  const active = document.activeElement instanceof HTMLElement ? document.activeElement : null;
  const selectors = [".popover-current-scroll", ".popover-surface", ".dashboard-surface", ".project-tree-list", ".ledger-nav-list"];
  const scrollTargets = selectors.flatMap((selector) => {
    const root = shell ?? document;
    return Array.from(root.querySelectorAll<HTMLElement>(selector)).map((element, index) => ({
      selector,
      index,
      top: element.scrollTop,
      left: element.scrollLeft,
    }));
  });
  return {
    windowX: window.scrollX,
    windowY: window.scrollY,
    activeElement: active,
    activeIdentity: activeElementIdentity(active),
    scrollTargets,
  };
}

export function restoreViewportState(state: ViewportState) {
  window.requestAnimationFrame(() => {
    state.scrollTargets.forEach((target) => {
      const element = document.querySelectorAll<HTMLElement>(target.selector)[target.index];
      if (!element) return;
      element.scrollTop = target.top;
      element.scrollLeft = target.left;
    });
    window.scrollTo(state.windowX, state.windowY);
    const active = state.activeElement?.isConnected ? state.activeElement : findElementFromIdentity(state.activeIdentity);
    if (active && document.activeElement !== active) active.focus({ preventScroll: true });
  });
}

function activeElementIdentity(active: HTMLElement | null): ActiveElementIdentity | null {
  if (!active) return null;
  const keyed = active.closest<HTMLElement>("[data-focus-key]");
  if (keyed?.dataset.focusKey) return { type: "focus-key", key: keyed.dataset.focusKey };
  if (active.id) return { type: "selector", selector: `#${CSS.escape(active.id)}` };
  return null;
}

function findElementFromIdentity(identity: ActiveElementIdentity | null): HTMLElement | null {
  if (!identity) return null;
  if (identity.type === "selector") return document.querySelector<HTMLElement>(identity.selector);
  const nodes = Array.from(document.querySelectorAll<HTMLElement>("[data-focus-key]"));
  return nodes.find((node) => node.dataset.focusKey === identity.key) ?? null;
}
