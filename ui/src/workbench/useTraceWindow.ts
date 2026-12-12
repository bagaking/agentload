import { useCallback, useEffect, useRef, useState } from "react";
import { trajectoryFailure, trajectoryRPC, type Coverage, type Slice, type TrajectoryEvent } from "../knowledge/trajectoryApi";

// traj.get returns contiguous, overlapping windows of at most 2×5+1 events
// under a 5 KiB budget. Paging re-centers on the boundary cursor and keeps the
// events not yet seen, so loaded order always equals source order.
export const TRACE_EVENT_LIMIT = 1200;
const PAGE_TARGET = 40;
const WINDOW = { around: 5, max_bytes: 5120 };

export type TraceDirection = "before" | "after";
export type TraceWindow = {
  events: TrajectoryEvent[];
  before?: string;
  after?: string;
  coverage?: Coverage;
  truncated: boolean;
  loading: "open" | TraceDirection | null;
  error: string;
};

const EMPTY: TraceWindow = { events: [], truncated: false, loading: null, error: "" };

export function useTraceWindow(anchor: string | undefined) {
  const [state, setState] = useState<TraceWindow>(EMPTY);
  const latest = useRef(state);
  latest.current = state;
  const controller = useRef<AbortController | null>(null);
  const inflight = useRef<AbortSignal | null>(null);
  const [revision, setRevision] = useState(0);

  useEffect(() => {
    controller.current?.abort();
    if (!anchor) { setState(EMPTY); return; }
    const current = new AbortController();
    controller.current = current;
    setState({ ...EMPTY, loading: "open" });
    trajectoryRPC<Slice>("traj.get", { id: anchor, ...WINDOW }, current.signal)
      .then(slice => { if (!current.signal.aborted) setState({ events: slice.events, before: slice.before, after: slice.after, coverage: slice.coverage, truncated: slice.events.some(event => event.omissions?.length), loading: null, error: "" }); })
      .catch(err => { if (!current.signal.aborted) setState({ ...EMPTY, error: trajectoryFailure(err) }); });
    return () => current.abort();
  }, [anchor, revision]);

  const load = useCallback(async (direction: TraceDirection, target = PAGE_TARGET) => {
    const start = latest.current;
    const signal = controller.current?.signal;
    if (!signal || inflight.current === signal || start.loading || start.error || !start[direction] || start.events.length >= TRACE_EVENT_LIMIT) return;
    inflight.current = signal;
    setState(value => ({ ...value, loading: direction }));
    let cursor: string | undefined = start[direction];
    let events = start.events;
    let coverage = start.coverage;
    let truncated = start.truncated;
    let added = 0;
    const seen = new Set(events.map(event => event.id));
    try {
      while (cursor && added < target && events.length < TRACE_EVENT_LIMIT) {
        const slice: Slice = await trajectoryRPC<Slice>("traj.get", { id: cursor, ...WINDOW }, signal);
        const candidates = slice.events.filter(event => !seen.has(event.id));
        const remaining = TRACE_EVENT_LIMIT - events.length;
        const fresh = direction === "before" ? candidates.slice(Math.max(0, candidates.length - remaining)) : candidates.slice(0, remaining);
        fresh.forEach(event => seen.add(event.id));
        events = direction === "before" ? [...fresh, ...events] : [...events, ...fresh];
        truncated ||= fresh.some(event => event.omissions?.length);
        coverage = slice.coverage;
        added += fresh.length;
        const next: string | undefined = fresh.length < candidates.length
          ? candidates[direction === "before" ? candidates.length - fresh.length - 1 : fresh.length].id
          : slice[direction];
        if (!fresh.length && next === cursor) break;
        cursor = next;
      }
      if (!signal.aborted) setState(value => ({ ...value, events, [direction]: cursor, coverage, truncated, loading: null }));
    } catch (err) {
      if (!signal.aborted) setState(value => ({ ...value, events, [direction]: cursor, loading: null, error: trajectoryFailure(err) }));
    } finally {
      if (inflight.current === signal) inflight.current = null;
    }
  }, []);

  const retry = useCallback(() => {
    if (latest.current.events.length) setState(value => ({ ...value, error: "" }));
    else setRevision(value => value + 1);
  }, []);

  return { ...state, load, retry, capped: state.events.length >= TRACE_EVENT_LIMIT && Boolean(state.before || state.after) };
}
