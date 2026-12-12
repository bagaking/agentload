import { useEffect, useRef, useState } from "react";
import { watchTrajectoryAccess, type Access } from "../knowledge/trajectoryApi";

type State = { access: Access | null; error: string; pending: boolean };
const checking: State = { access: null, error: "", pending: true };

export function useTrajectoryAccess(active = true) {
  const [state, setState] = useState(checking);
  const watcher = useRef<ReturnType<typeof watchTrajectoryAccess> | null>(null);
  useEffect(() => {
    if (!active) return;
    const current = watchTrajectoryAccess((access, error) => {
      setState(previous => previous.access?.enabled && previous.access.authorized && access?.enabled && access.authorized
        ? previous : { access, error, pending: false });
    });
    watcher.current = current;
    return () => { current.stop(); watcher.current = null; };
  }, [active]);

  function request(enabled?: boolean) {
    setState(checking);
    void watcher.current?.check(enabled);
  }
  const ready = Boolean(state.access?.enabled && state.access.authorized);
  return { ...state, ready, retry: () => request(), enable: () => request(true), disable: () => request(false) };
}
