import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ChevronRight, LoaderCircle, Route as RouteIcon, Search, X } from "lucide-react";
import { CoverageNotice } from "../knowledge/EvidenceViews";
import { HighlightedText } from "../knowledge/EvidenceStep";
import { FAILURE_KEYS, querySelector, trajectoryFailure, trajectoryRPC, type Coverage, type QueryResult, type Selector, type TrajectorySession } from "../knowledge/trajectoryApi";
import { formatCopy } from "../lib/format";
import type { WorkbenchLink } from "../lib/host";
import { sessionOfEvent, type WorkbenchRoute } from "./route";
import { TraceInspector } from "./TraceInspector";
import { TraceTimeline } from "./TraceTimeline";
import { useTraceWindow } from "./useTraceWindow";

type Translator = (key: string) => string;
type Navigate = (next: WorkbenchLink, options?: { replace?: boolean }) => void;
const SESSION_PAGE = 20;

export function TraceExplorer({ route, navigate, t }: { route: WorkbenchRoute; navigate: Navigate; t: Translator }) {
  const query = route.q ?? "";
  const [draft, setDraft] = useState(query);
  const [agent, setAgent] = useState("");
  const search = useRef<HTMLInputElement>(null);
  const sessions = useSessionSearch(query, agent);
  // Within an authorized workbench, open the first result without adding a
  // history entry. Explicit trace and step links always take precedence.
  const first = sessions.items[0];
  useEffect(() => {
    if (route.trace || !first || sessions.query !== query) return;
    navigate({ tab: "traces", trace: first.id, event: first.matched_ids[0], q: route.q }, { replace: true });
  }, [navigate, route, first, query, sessions.query]);
  const selected = useSessionMeta(route.trace, sessions.items);
  const words = useMemo(() => queryWords(query), [query]);

  const [anchor, setAnchor] = useState<string | undefined>(route.event ?? route.trace);
  const trace = useTraceWindow(anchor);
  useEffect(() => {
    if (!route.trace) { setAnchor(undefined); return; }
    const anchorSession = anchor?.startsWith("s.") ? anchor : anchor ? sessionOfEvent(anchor) : undefined;
    if (anchorSession !== route.trace) { setAnchor(route.event ?? route.trace); return; }
    if (route.event && !trace.loading && !trace.events.some(event => event.id === route.event)) setAnchor(route.event);
  }, [route.trace, route.event, anchor, trace.loading, trace.events]);

  useEffect(() => setDraft(query), [query]);
  useEffect(() => {
    const onKey = (event: KeyboardEvent) => {
      if (event.key !== "/" || event.metaKey || event.ctrlKey || (event.target as HTMLElement).closest("input, textarea, select")) return;
      event.preventDefault();
      search.current?.focus();
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  const selectedID = route.event ?? trace.events[trace.events.length - 1]?.id;
  const selectedEvent = trace.events.find(event => event.id === selectedID);
  const selectEvent = useCallback((id: string) => navigate({ tab: "traces", q: route.q, trace: route.trace, event: id }, { replace: true }), [navigate, route.q, route.trace]);
  const jump = useCallback((id: string) => {
    if (id.startsWith("s.")) navigate({ tab: "traces", q: route.q, trace: id });
    else if (id.startsWith("e.")) navigate({ tab: "traces", q: route.q, trace: sessionOfEvent(id) ?? route.trace, event: id });
  }, [navigate, route.q, route.trace]);
  const submit = (value: string) => {
    const q = value.trim() || undefined;
    if (q !== route.q) navigate({ tab: "traces", q });
  };

  return <div className={`wb-traces${route.trace ? " has-trace" : ""}`}>
    <aside className="wb-rail" aria-label={t("wbTraceList")}>
      <form className="wb-search" role="search" onSubmit={event => { event.preventDefault(); submit(draft); }}>
        <Search size={14} aria-hidden="true" />
        <input ref={search} type="search" value={draft} placeholder={t("wbSearchTraces")} aria-label={t("wbSearchTraces")} onChange={event => setDraft(event.target.value)} onKeyDown={event => { if (event.key === "Escape" && draft) { event.preventDefault(); setDraft(""); submit(""); } }} />
        {draft ? <button type="button" className="wb-icon" aria-label={t("knowledgeClear")} onClick={() => { setDraft(""); submit(""); }}><X size={13} /></button> : <kbd aria-hidden="true">/</kbd>}
      </form>
      <p className="wb-hint">{t("wbSearchHint")}</p>
      {sessions.agents.length > 1 ? <div className="wb-chips" role="radiogroup" aria-label={t("wbAgent")}>
        {["", ...sessions.agents].map(item => <button type="button" role="radio" key={item || "all"} aria-checked={agent === item} onClick={() => setAgent(item)}>{item || t("wbFilterAll")}</button>)}
      </div> : null}
      <div className="wb-rail-head">
        <span>{query ? formatCopy(t("knowledgeQueryResults"), { query }) : t("wbRecentTraces")}</span>
        <span role="status">{sessions.loading ? <LoaderCircle size={12} className="wb-spin" /> : formatCopy(t("knowledgeDisplayedCount"), { count: sessions.items.length })}</span>
      </div>
      <ol className="wb-session-list" onKeyDown={event => {
        if (event.key !== "ArrowDown" && event.key !== "ArrowUp") return;
        const rows = Array.from(event.currentTarget.querySelectorAll<HTMLButtonElement>("button[data-trace-id]"));
        const index = rows.indexOf(document.activeElement as HTMLButtonElement);
        if (index < 0) return;
        event.preventDefault();
        rows[Math.max(0, Math.min(rows.length - 1, index + (event.key === "ArrowDown" ? 1 : -1)))]?.focus();
      }}>
        {sessions.items.map(session => <li key={session.id}>
          <button type="button" className="wb-session" data-trace-id={session.id} aria-current={session.id === route.trace || undefined} onClick={() => navigate({ tab: "traces", q: route.q, trace: session.id, event: session.matched_ids[0] })}>
            <span className="wb-session-top"><span className="wb-agent-tag">{session.agent}</span><span>{formatCopy(t(session.event_count === 1 ? "wbStepCountOne" : "wbStepCount"), { count: session.event_count })}</span></span>
            <strong title={session.title}>{session.title && session.title !== session.id ? session.title : t("knowledgeKindSession")}</strong>
            {session.matched_preview ? <span className="wb-session-preview"><HighlightedText text={session.matched_preview} words={words} /></span> : session.last_action ? <span className="wb-session-preview">{session.last_action}</span> : null}
            {query && session.matched_count ? <span className="wb-session-hits">{formatCopy(t("knowledgeMatchingCount"), { count: session.matched_count })}<ChevronRight size={11} /></span> : null}
          </button>
        </li>)}
      </ol>
      {!sessions.loading && !sessions.error && !sessions.items.length ? <p className="wb-empty">{t(sessions.indexPending ? "knowledgeIndexPending" : query ? "knowledgeNoMatches" : "wbNoTraces")}</p> : null}
      {sessions.loading ? <div className="wb-search-progress" role="status"><span>{t("knowledgeSearching")}</span><button type="button" onClick={sessions.cancel}>{t("knowledgeSearchCancel")}</button></div> : null}
      {sessions.error ? <div className="wb-error" role="alert"><span>{t(FAILURE_KEYS[sessions.error] ?? "knowledgeReadError")}</span><button type="button" className="wb-chip-button" onClick={sessions.retry}>{t("knowledgeRetry")}</button></div> : null}
      {sessions.next && !sessions.error ? <button type="button" className="wb-more" disabled={sessions.loading} onClick={() => void sessions.more()}>{t("knowledgeMoreResults")}</button> : null}
      <IndexProgress coverage={sessions.coverage} t={t} />
    </aside>
    {route.trace ? <>
      <section className="wb-trace-pane" aria-label={t("wbTrace")}>
        <header className="wb-trace-head">
          <div className="wb-trace-title">
            {selected ? <span className="wb-agent-tag">{selected.agent}</span> : null}
            <h1 title={selected?.title}>{selected?.title && selected.title !== selected.id ? selected.title : t("knowledgeKindSession")}</h1>
          </div>
          <p className="wb-trace-sub"><code>{route.trace}</code>{selected?.last_action ? <span>{t("wbLastAction")} · {selected.last_action}</span> : null}</p>
        </header>
        <TraceTimeline session={selected} trace={trace} selectedID={selectedID} onSelect={selectEvent} words={words} t={t} />
        {trace.error ? <div className="wb-error" role="alert">{t(FAILURE_KEYS[trace.error] ?? "knowledgeReadError")}<button type="button" className="wb-chip-button" onClick={trace.retry}>{t("knowledgeRetry")}</button></div> : null}
        {trace.truncated ? <p className="wb-note">{t("wbExcerptNote")}</p> : null}
        <CoverageNotice coverage={trace.coverage ? { ...trace.coverage, omitted: 0 } : undefined} t={t} />
      </section>
      <TraceInspector sessionID={route.trace} session={selected} event={selectedEvent} onJump={jump} t={t} />
    </> : <div className="wb-trace-empty"><RouteIcon size={22} aria-hidden="true" />{sessions.loading ? <strong role="status">{t("wbLoading")}</strong> : <>
      <strong>{t("wbPickTrace")}</strong><p>{t("wbPickTraceDetail")}</p>
      <button type="button" className="wb-chip-button" onClick={() => search.current?.focus()}><Search size={13} />{t("knowledgeSearchSubmit")}</button>
    </>}</div>}
  </div>;
}

function IndexProgress({ coverage, t }: { coverage?: Coverage; t: Translator }) {
  if (!coverage?.gaps.includes("index_pending")) return null;
  const index = coverage.index;
  const searching = coverage.gaps.includes("search_index_pending");
  return <p className="wb-note" role="status">{coverage.gaps.includes("index_storage_pending") ? t("knowledgeStoragePending") : index ? formatCopy(t(searching ? "knowledgeIndexProgress" : "knowledgeDecodeProgress"), { ready: searching ? index.searchable_sources : index.decoded_sources, known: index.known_sources }) : t("knowledgeIndexPending")}</p>;
}

function queryWords(query: string): string[] {
  try { return [...new Set((querySelector(query).text ?? "").split(/\s+/).filter(Boolean))]; } catch { return []; }
}

function useSessionSearch(query: string, agent: string) {
  const [state, setState] = useState<{ items: TrajectorySession[]; next: string; coverage?: Coverage; loading: boolean; error: string }>({ items: [], next: "", loading: true, error: "" });
  const [resolvedQuery, setResolvedQuery] = useState("");
  const [agents, setAgents] = useState<string[]>([]);
  const [revision, setRevision] = useState(0);
  const request = useRef<AbortController | null>(null);
  const paging = useRef<AbortController | null>(null);
  const selector = useMemo((): Selector | null => {
    try {
      const value = querySelector(query);
      if (value.collection !== "sessions") return null;
      return { ...value, agent: value.agent || agent || undefined, limit: SESSION_PAGE };
    } catch { return null; }
  }, [query, agent]);
  useEffect(() => {
    if (!selector) { setState({ items: [], next: "", loading: false, error: "invalid_query" }); return; }
    const controller = new AbortController();
    request.current = controller;
    setState({ items: [], next: "", loading: true, error: "" });
    trajectoryRPC<QueryResult>("traj.query", selector, controller.signal)
      .then(value => {
        if (controller.signal.aborted) return;
        setResolvedQuery(query);
        setState({ items: value.sessions ?? [], next: value.next ?? "", coverage: value.coverage, loading: false, error: "" });
        setAgents(previous => [...new Set([...previous, ...(value.sessions ?? []).map(session => session.agent).filter(Boolean)])].sort());
      })
      .catch(err => { if (!controller.signal.aborted) setState({ items: [], next: "", loading: false, error: trajectoryFailure(err) }); });
    return () => controller.abort();
  }, [selector, revision]);
  const more = useCallback(async () => {
    const controller = request.current;
    if (!selector || !state.next || state.loading || !controller || controller.signal.aborted || paging.current === controller) return;
    paging.current = controller;
    setState(value => ({ ...value, loading: true, error: "" }));
    try {
      const value = await trajectoryRPC<QueryResult>("traj.query", { ...selector, cursor: state.next }, controller.signal);
      if (controller.signal.aborted) return;
      setState(previous => ({ items: [...previous.items, ...(value.sessions ?? []).filter(session => !previous.items.some(other => other.id === session.id))], next: value.next ?? "", coverage: value.coverage, loading: false, error: "" }));
    } catch (err) {
      if (controller.signal.aborted) return;
      const error = trajectoryFailure(err);
      // A stale cursor belongs to a different source revision. Retry from page one.
      setState(previous => ({ ...previous, next: error === "source_stale" ? "" : previous.next, loading: false, error }));
    } finally {
      if (paging.current === controller) paging.current = null;
    }
  }, [selector, state.next, state.loading]);
  const cancel = useCallback(() => {
    request.current?.abort();
    setState(previous => ({ ...previous, loading: false, error: "query_cancelled" }));
  }, []);
  const retry = () => {
    if (state.next && !request.current?.signal.aborted) void more();
    else setRevision(value => value + 1);
  };
  return { ...state, query: resolvedQuery, agents, more, cancel, retry, indexPending: Boolean(state.coverage?.gaps.includes("index_pending")) };
}

function useSessionMeta(id: string | undefined, listed: TrajectorySession[]): TrajectorySession | undefined {
  const inList = listed.find(session => session.id === id);
  const [fetched, setFetched] = useState<TrajectorySession | undefined>();
  useEffect(() => {
    if (!id || inList || fetched?.id === id) return;
    const controller = new AbortController();
    trajectoryRPC<QueryResult>("traj.query", { collection: "sessions", session_id: id, limit: 1 }, controller.signal)
      .then(value => setFetched(value.sessions?.[0]))
      .catch(() => undefined);
    return () => controller.abort();
  }, [id, inList, fetched?.id]);
  return inList ?? (fetched?.id === id ? fetched : undefined);
}
