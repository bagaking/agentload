import { memo, useEffect, useLayoutEffect, useMemo, useRef, useState, type MutableRefObject, type ReactNode, type RefObject } from "react";
import { LoaderCircle, Search } from "lucide-react";
import { HighlightedText } from "../knowledge/EvidenceStep";
import { evidenceLabel } from "../knowledge/knowledgeLabels";
import type { TrajectoryEvent, TrajectorySession } from "../knowledge/trajectoryApi";
import { formatCopy } from "../lib/format";
import { clockTime, eventBody, eventTitle, isErrorEvent, matchesFilter, TRACE_FILTERS, traceLane, type TraceFilter } from "./traceModel";
import type { TraceDirection, useTraceWindow } from "./useTraceWindow";

type Translator = (key: string) => string;
type TraceWindowState = ReturnType<typeof useTraceWindow>;
const FILTER_KEYS: Record<TraceFilter, string> = { all: "wbFilterAll", messages: "wbFilterMessages", tools: "wbFilterTools", errors: "wbFilterErrors" };

export function TraceTimeline({ session, trace, selectedID, onSelect, words, t }: {
  session?: TrajectorySession;
  trace: TraceWindowState;
  selectedID?: string;
  onSelect: (id: string) => void;
  words: string[];
  t: Translator;
}) {
  const [filter, setFilter] = useState<TraceFilter>("all");
  const [find, setFind] = useState("");
  const scroller = useRef<HTMLDivElement>(null);
  const edges = useRef<Record<TraceDirection, HTMLDivElement | null>>({ before: null, after: null });
  const findWords = useMemo(() => find.trim().toLowerCase().split(/\s+/).filter(Boolean), [find]);
  const visible = useMemo(() => trace.events.filter(event => matchesFilter(event, filter) && (!findWords.length || findWords.every(word => `${event.tool?.name ?? ""} ${eventBody(event)}`.toLowerCase().includes(word)))), [trace.events, filter, findWords]);
  const highlight = useMemo(() => [...new Set([...words, ...findWords])], [words, findWords]);
  const narrowed = filter !== "all" || findWords.length > 0;

  useAutoLoad(scroller, edges, trace);
  usePrependAnchor(scroller, trace.events);
  const opening = useRef(false);
  const scrolledID = useRef<string | undefined>(undefined);
  useEffect(() => {
    if (trace.loading === "open") { opening.current = true; scrolledID.current = undefined; return; }
    if (!selectedID || trace.loading || scrolledID.current === selectedID) return;
    const root = scroller.current;
    const row = root?.querySelector<HTMLElement>(`[data-event-id="${CSS.escape(selectedID)}"]`);
    if (!root || !row) return;
    const top = row.getBoundingClientRect().top - root.getBoundingClientRect().top;
    const bottom = top + row.offsetHeight;
    root.scrollTop += opening.current ? top - (root.clientHeight - row.offsetHeight) / 2 : top < 0 ? top : bottom > root.clientHeight ? bottom - root.clientHeight : 0;
    opening.current = false;
    scrolledID.current = selectedID;
  }, [selectedID, trace.loading]);

  const step = (offset: number) => {
    const index = visible.findIndex(event => event.id === selectedID);
    const next = visible[Math.max(0, Math.min(visible.length - 1, (index < 0 ? visible.length : index) + offset))];
    if (next) onSelect(next.id);
  };

  const rows: ReactNode[] = [];
  let turn: string | undefined;
  const hasTurns = visible.some(event => event.turn_id);
  visible.forEach((event, index) => {
    const startsTurn = hasTurns ? Boolean(event.turn_id && event.turn_id !== turn) : traceLane(event) === "user";
    if (startsTurn && !narrowed) rows.push(<li className="wb-turn" key={`turn-${event.id}`}><span>{t("wbTurn")}</span>{event.turn_id ? <code>{event.turn_id.slice(-10)}</code> : null}<time>{clockTime(event.timestamp)}</time></li>);
    if (event.turn_id) turn = event.turn_id;
    const previous = visible[index - 1];
    rows.push(<TraceRow key={event.id} event={event} selected={event.id === selectedID} paired={Boolean(previous && event.pair_id === previous.id && traceLane(event) === "result")} words={highlight} onSelect={onSelect} t={t} />);
  });

  const total = session?.event_count;
  const loaded = trace.events.length;
  return <section className="wb-timeline" aria-label={t("wbTimeline")}>
    <div className="wb-trace-tools">
      <div className="wb-segmented" role="radiogroup" aria-label={t("wbFilter")}>
        {TRACE_FILTERS.map(item => <button type="button" key={item} role="radio" aria-checked={filter === item} onClick={() => setFilter(item)}>{t(FILTER_KEYS[item])}</button>)}
      </div>
      <label className="wb-find"><Search size={13} aria-hidden="true" /><input type="search" value={find} placeholder={t("wbFindInTrace")} aria-label={t("wbFindInTrace")} onChange={event => setFind(event.target.value)} /></label>
      <span className="wb-trace-count" role="status">
        {narrowed ? formatCopy(t(loaded === 1 ? "wbMatchingLoadedOne" : "wbMatchingLoaded"), { count: visible.length, loaded }) : total && total >= loaded ? formatCopy(t(total === 1 ? "wbLoadedOfOne" : "wbLoadedOf"), { loaded, total }) : formatCopy(t(loaded === 1 ? "wbLoadedOne" : "wbLoaded"), { loaded })}
      </span>
    </div>
    <TraceMinimap events={trace.events} visible={narrowed ? new Set(visible.map(event => event.id)) : undefined} selectedID={selectedID} onSelect={onSelect} t={t} />
    <div className="wb-trace-scroll" ref={scroller} tabIndex={0} aria-label={t("wbTimelineKeys")} onKeyDown={event => {
      const offset = event.key === "ArrowDown" || event.key === "j" ? 1 : event.key === "ArrowUp" || event.key === "k" ? -1 : event.key === "End" ? Infinity : event.key === "Home" ? -Infinity : 0;
      if (!offset || (event.target as HTMLElement).closest("input")) return;
      event.preventDefault();
      if (Math.abs(offset) === Infinity) { const target = visible[offset > 0 ? visible.length - 1 : 0]; if (target) onSelect(target.id); } else step(offset);
    }}>
      <TraceEdge direction="before" trace={trace} edges={edges} t={t} />
      {trace.loading === "open" ? <p className="wb-trace-status" role="status"><LoaderCircle size={14} className="wb-spin" />{t("wbOpeningTrace")}</p> : null}
      <ol className="wb-steps">{rows}</ol>
      {!trace.loading && trace.events.length > 0 && !visible.length ? <p className="wb-trace-status">{t("wbNoLoadedMatch")}</p> : null}
      <TraceEdge direction="after" trace={trace} edges={edges} t={t} />
    </div>
  </section>;
}

function TraceEdge({ direction, trace, edges, t }: { direction: TraceDirection; trace: TraceWindowState; edges: MutableRefObject<Record<TraceDirection, HTMLDivElement | null>>; t: Translator }) {
  if (!trace.events.length) return null;
  const more = Boolean(trace[direction]);
  const earlier = direction === "before";
  const label = earlier ? "wbLoadEarlier" : "wbLoadLater";
  const boundary = earlier ? "wbTraceStart" : "wbTraceLatest";
  return <div className={`wb-trace-edge is-${direction}`} ref={node => { edges.current[direction] = node; }}>
    {more ? trace.capped ? <span>{formatCopy(t("wbWindowCapped"), { count: trace.events.length })}</span>
      : <button type="button" disabled={Boolean(trace.loading)} onClick={() => void trace.load(direction)}>{trace.loading === direction ? <><LoaderCircle size={12} className="wb-spin" />{t("wbLoading")}</> : t(label)}</button>
      : <span>{t(boundary)}</span>}
  </div>;
}

const TraceRow = memo(function TraceRow({ event, selected, paired, words, onSelect, t }: { event: TrajectoryEvent; selected: boolean; paired: boolean; words: string[]; onSelect: (id: string) => void; t: Translator }) {
  const lane = traceLane(event);
  const error = isErrorEvent(event);
  const body = eventBody(event);
  return <li className={`wb-step lane-${lane}${selected ? " is-selected" : ""}${paired ? " is-paired" : ""}${error ? " is-error" : ""}`} data-event-id={event.id}>
    <button type="button" aria-current={selected || undefined} onClick={() => onSelect(event.id)}>
      <time dateTime={event.timestamp}>{clockTime(event.timestamp)}</time>
      <i className="wb-glyph" aria-hidden="true" />
      <span className="wb-step-main">
        <span className="wb-step-head">
          <strong>{eventTitle(event, t)}</strong>
          {lane === "call" || lane === "result" ? <em>{evidenceLabel(event.kind, t)}</em> : null}
          {event.outcome ? <span className={`wb-outcome${error ? " is-error" : ""}`}>{evidenceLabel(event.outcome, t)}</span> : null}
          {event.omissions?.length ? <span className="wb-clipped" title={event.omissions.join(" · ")}>{t("wbClipped")}</span> : null}
        </span>
        {body ? <span className="wb-step-body"><HighlightedText text={body.length > 320 ? `${body.slice(0, 320)}…` : body} words={words} /></span> : null}
      </span>
    </button>
  </li>;
});

function TraceMinimap({ events, visible, selectedID, onSelect, t }: { events: TrajectoryEvent[]; visible?: Set<string>; selectedID?: string; onSelect: (id: string) => void; t: Translator }) {
  if (events.length < 12) return null;
  return <div className="wb-trace-map" role="group" aria-label={t("wbTraceMap")} onClick={event => {
    const id = (event.target as HTMLElement).dataset.id;
    if (id) onSelect(id);
  }}>
    {events.map(event => <span key={event.id} data-id={event.id} title={`${clockTime(event.timestamp)} ${eventTitle(event, t)}`} className={`lane-${traceLane(event)}${isErrorEvent(event) ? " is-error" : ""}${event.id === selectedID ? " is-selected" : ""}${visible && !visible.has(event.id) ? " is-dim" : ""}`} />)}
  </div>;
}

// Keeps reading position stable when earlier events are prepended above it.
function usePrependAnchor(scroller: RefObject<HTMLDivElement | null>, events: TrajectoryEvent[]) {
  const previous = useRef<{ first?: string; height: number; top: number }>({ height: 0, top: 0 });
  useLayoutEffect(() => {
    const element = scroller.current;
    if (!element) return;
    const before = previous.current;
    const first = events[0]?.id;
    if (before.first && first !== before.first && events.some(event => event.id === before.first)) element.scrollTop = before.top + (element.scrollHeight - before.height);
    previous.current = { first, height: element.scrollHeight, top: element.scrollTop };
  }, [events, scroller]);
  useEffect(() => {
    const element = scroller.current;
    if (!element) return;
    const record = () => { previous.current = { ...previous.current, height: element.scrollHeight, top: element.scrollTop }; };
    element.addEventListener("scroll", record, { passive: true });
    return () => element.removeEventListener("scroll", record);
  }, [scroller]);
}

// Loads the next page while an edge sits within one screen of the viewport.
function useAutoLoad(scroller: RefObject<HTMLDivElement | null>, edges: MutableRefObject<Record<TraceDirection, HTMLDivElement | null>>, trace: TraceWindowState) {
  const { loading, error, capped, load, before, after, events } = trace;
  useEffect(() => {
    const root = scroller.current;
    if (!root || loading || error || capped || !events.length) return;
    const cursors = { before, after };
    const near = (direction: TraceDirection) => {
      const edge = edges.current[direction];
      if (!edge || !cursors[direction]) return false;
      const a = edge.getBoundingClientRect(), b = root.getBoundingClientRect();
      return a.bottom >= b.top - b.height && a.top <= b.bottom + b.height;
    };
    const check = () => { if (near("after")) void load("after"); else if (near("before")) void load("before"); };
    const frame = requestAnimationFrame(check);
    root.addEventListener("scroll", check, { passive: true });
    return () => { cancelAnimationFrame(frame); root.removeEventListener("scroll", check); };
  }, [scroller, edges, loading, error, capped, load, before, after, events]);
}
