declare global {
  interface Window {
    agentLoadPaintGeneration?: number;
    webkit?: {
      messageHandlers?: {
        agentLoadAction?: { postMessage: (body: unknown) => void };
        agentLoadResize?: { postMessage: (body: unknown) => void };
      };
    };
  }
}

export type WorkbenchLink = { tab?: "traces" | "knowledge" | "live"; trace?: string; event?: string; q?: string };

export function workbenchQuery(link: WorkbenchLink): string {
  const params = new URLSearchParams();
  for (const [key, value] of Object.entries(link)) if (value) params.set(key, value);
  return params.toString();
}

// The native host only forwards the workbench route keys and keeps its own
// capability fragment; the browser fallback opens the same route.
export function postHostAction(action: "open_dashboard" | "close" | "quit", link?: WorkbenchLink) {
  const query = link ? workbenchQuery(link) : "";
  const host = window.webkit?.messageHandlers?.agentLoadAction;
  if (host) {
    host.postMessage(query ? { action, query } : { action });
    return;
  }
  if (action === "open_dashboard") window.open(`/dashboard${query ? `?${query}` : ""}`, "_blank", "noopener,noreferrer");
  if (action === "close") window.close();
}
