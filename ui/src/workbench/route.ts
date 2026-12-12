import { useCallback, useEffect, useRef, useState } from "react";
import { workbenchQuery, type WorkbenchLink } from "../lib/host";
import { parseRoute, type WorkbenchRoute, type WorkbenchTab } from "./routeModel";
export { sessionOfEvent, type WorkbenchRoute, type WorkbenchTab } from "./routeModel";

const readRoute = () => parseRoute(location.search);

// The fragment carries the trajectory capability, so route changes only
// rewrite the path and query.
export function useWorkbenchRoute() {
  const visited = useRef<Partial<Record<WorkbenchTab, WorkbenchRoute>>>({});
  const [route, setRoute] = useState(readRoute);
  useEffect(() => {
    const onPop = () => setRoute(readRoute());
    window.addEventListener("popstate", onPop);
    return () => window.removeEventListener("popstate", onPop);
  }, []);
  const navigate = useCallback((next: WorkbenchLink, options?: { replace?: boolean }) => {
    const value: WorkbenchRoute = { tab: next.tab ?? "traces", trace: next.trace, event: next.event, q: next.q };
    const query = workbenchQuery(value);
    const url = `${location.pathname}${query ? `?${query}` : ""}${location.hash}`;
    if (url !== `${location.pathname}${location.search}${location.hash}`) history[options?.replace ? "replaceState" : "pushState"](null, "", url);
    setRoute(value);
  }, []);
  // Store only navigation state, never the content of an inspected record.
  useEffect(() => { visited.current[route.tab] = route; }, [route]);
  const selectTab = useCallback((tab: WorkbenchTab) => {
    if (tab !== route.tab) navigate(visited.current[tab] ?? { tab });
  }, [navigate, route.tab]);
  return { route, navigate, selectTab };
}
