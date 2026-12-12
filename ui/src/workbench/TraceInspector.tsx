import { lazy, Suspense, useCallback, useEffect, useRef, useState, type ReactNode } from "react";
import { ArrowRight, Copy, FileJson, LoaderCircle, Terminal } from "lucide-react";
import { AttentionDetails, ContextDetails, CoverageNotice, KnowledgeDetails } from "../knowledge/EvidenceViews";
import { evidenceLabel, omissionLabel } from "../knowledge/knowledgeLabels";
import { trajectoryFailure, trajectoryRPC, FAILURE_KEYS, type AttentionResult, type ContextManifest, type Coverage, type Knowledge, type QueryResult, type RelationResult, type Slice, type TrajectoryContext, type TrajectoryEvent, type TrajectorySession } from "../knowledge/trajectoryApi";
import { formatCopy } from "../lib/format";
import { eventTitle, isErrorEvent, prettyArguments, traceLane } from "./traceModel";

const KnowledgeGraph = lazy(async () => ({ default: (await import("../knowledge/KnowledgeGraph")).KnowledgeGraph }));

type Translator = (key: string) => string;
type InspectorTab = "step" | "session" | "graph";
const TABS: readonly InspectorTab[] = ["step", "session", "graph"];
const TAB_KEYS: Record<InspectorTab, string> = { step: "wbInspectStep", session: "wbInspectSession", graph: "wbInspectGraph" };
const RAW_LIMIT = 256 * 1024;

export function TraceInspector({ sessionID, session, event, onJump, t }: { sessionID: string; session?: TrajectorySession; event?: TrajectoryEvent; onJump: (id: string) => void; t: Translator }) {
  const [tab, setTab] = useState<InspectorTab>("step");
  const notes = useSessionKnowledge(sessionID, tab !== "step");
  return <aside className="wb-inspector" aria-label={t("wbInspector")}>
    <div className="wb-tabs-inline" role="tablist" aria-label={t("wbInspector")} onKeyDown={event => {
      const index = TABS.indexOf(tab);
      const next = event.key === "Home" ? TABS[0] : event.key === "End" ? TABS[TABS.length - 1] : event.key === "ArrowRight" ? TABS[(index + 1) % TABS.length] : event.key === "ArrowLeft" ? TABS[(index + TABS.length - 1) % TABS.length] : undefined;
      if (!next) return;
      event.preventDefault();
      setTab(next);
      document.getElementById(`wb-inspect-${next}`)?.focus();
    }}>
      {TABS.map(item => <button type="button" role="tab" key={item} id={`wb-inspect-${item}`} aria-selected={tab === item} aria-controls="wb-inspect-panel" tabIndex={tab === item ? 0 : -1} onClick={() => setTab(item)}>{t(TAB_KEYS[item])}</button>)}
    </div>
    <div className="wb-inspector-body knowledge-prototype" id="wb-inspect-panel" role="tabpanel" aria-labelledby={`wb-inspect-${tab}`}>
      {tab === "step" ? <StepPanel key={event?.id} event={event} onJump={onJump} t={t} />
        : tab === "session" ? <SessionPanel sessionID={sessionID} session={session} notes={notes} onJump={onJump} t={t} />
        : <GraphPanel focusID={event?.id ?? sessionID} knowledge={notes.items} onJump={onJump} t={t} />}
    </div>
  </aside>;
}

function StepPanel({ event, onJump, t }: { event?: TrajectoryEvent; onJump: (id: string) => void; t: Translator }) {
  const raw = useRawRecord(event?.id);
  if (!event) return <p className="wb-empty">{t("wbPickStep")}</p>;
  const lane = traceLane(event);
  const error = isErrorEvent(event);
  const time = event.timestamp ? new Date(event.timestamp) : null;
  const args = event.tool?.arguments;
  const pairKey = lane === "call" ? "wbOpenResult" : "wbOpenCall";
  return <div className="wb-step-detail" data-event-id={event.id}>
    <header className={`wb-detail-head lane-${lane}${error ? " is-error" : ""}`}>
      <i className="wb-glyph" aria-hidden="true" />
      <div><strong>{eventTitle(event, t)}</strong><span>{evidenceLabel(event.kind, t)} · {evidenceLabel(event.protocol_role || event.role, t)}{event.actor.kind !== "unknown" ? ` · ${evidenceLabel(event.actor.kind, t)}` : ""}</span></div>
      {time && Number.isFinite(time.getTime()) ? <time dateTime={event.timestamp}>{time.toLocaleString()}</time> : null}
    </header>
    {event.outcome ? <p className={`wb-outcome-line${error ? " is-error" : ""}`}>{t("wbOutcome")} · {evidenceLabel(event.outcome, t)}</p> : null}
    {event.pair_id ? <button type="button" className="wb-link" onClick={() => onJump(event.pair_id!)}>{t(pairKey)}<ArrowRight size={12} /></button> : null}
    {event.text ? <section><h4>{t("wbStepText")}</h4><pre className="wb-pre">{event.text}</pre></section> : null}
    {event.tool ? <section><h4>{t("wbToolCall")}</h4>
      <dl className="wb-facts"><div><dt>{t("wbTool")}</dt><dd><code>{event.tool.name}</code></dd></div>{event.tool.call_id ? <div><dt>{t("wbCallID")}</dt><dd><code>{event.tool.call_id}</code></dd></div> : null}</dl>
      {args !== undefined && args !== null ? <pre className="wb-pre is-code">{prettyArguments(args)}</pre> : null}
    </section> : null}
    {event.omissions?.length ? <ul className="wb-omissions">{event.omissions.map(item => <li key={item}>{omissionLabel(item, t)}</li>)}</ul> : null}
    <section><h4>{t("wbSource")}</h4>
      <dl className="wb-facts">
        <div><dt>{t("wbEventID")}</dt><dd><code>{event.id}</code></dd></div>
        <div><dt>{t("wbSourceFile")}</dt><dd><code>{event.source.id}</code> · L{event.source.line}</dd></div>
        <div><dt>{t("wbBytes")}</dt><dd>{event.source.offset} + {event.source.length}</dd></div>
        {event.source.native_type ? <div><dt>{t("wbNativeType")}</dt><dd><code>{event.source.native_type}</code></dd></div> : null}
        {event.turn_id ? <div><dt>{t("wbTurn")}</dt><dd><code>{event.turn_id}</code></dd></div> : null}
      </dl>
      <div className="wb-actions">
        <CopyButton value={event.id} label={t("wbCopyID")} icon={<Copy size={12} />} t={t} />
        <CopyButton value={`agentload traj get ${event.id} --around 3`} label={t("wbCopyCLI")} icon={<Terminal size={12} />} t={t} />
      </div>
    </section>
    <section className="wb-raw"><h4>{t("wbRawRecord")}</h4>
      {raw.text ? <>
        <pre className="wb-pre is-code">{raw.formatted && raw.pretty ? raw.pretty : raw.text}</pre>
        <div className="wb-actions">
          <span className="wb-meta">{formatCopy(t("wbRawProgress"), { loaded: raw.loaded, total: raw.total })}</span>
          {raw.pretty ? <button type="button" className="wb-chip-button" aria-pressed={raw.formatted} onClick={raw.toggleFormat}><FileJson size={12} />{t("wbFormatJSON")}</button> : null}
          {raw.next !== undefined ? <button type="button" className="wb-chip-button" disabled={raw.loading || raw.loaded >= RAW_LIMIT} onClick={() => void raw.read(true)}>{raw.loading ? <LoaderCircle size={12} className="wb-spin" /> : null}{raw.loaded >= RAW_LIMIT ? t("wbRawLimit") : t("wbRawReadAll")}</button> : null}
        </div>
      </> : <button type="button" className="wb-chip-button" disabled={raw.loading} onClick={() => void raw.read(false)}>{raw.loading ? <LoaderCircle size={12} className="wb-spin" /> : null}{t("wbRawOpen")}</button>}
      {raw.error ? <p className="wb-error" role="alert">{t(FAILURE_KEYS[raw.error] ?? "knowledgeReadError")}</p> : null}
    </section>
  </div>;
}

function SessionPanel({ sessionID, session, notes, onJump, t }: { sessionID: string; session?: TrajectorySession; notes: SessionKnowledge; onJump: (id: string) => void; t: Translator }) {
  const [open, setOpen] = useState("");
  const [attention, setAttention] = useState<AttentionResult | null>(null);
  const [attentionError, setAttentionError] = useState("");
  const contexts = useSessionContexts(sessionID);
  useEffect(() => {
    const controller = new AbortController();
    setAttention(null); setAttentionError("");
    trajectoryRPC<AttentionResult>("traj.get", { id: sessionID, view: "attention", around: 0, max_bytes: 5120 }, controller.signal)
      .then(setAttention)
      .catch(err => { if (!controller.signal.aborted) setAttentionError(trajectoryFailure(err)); });
    return () => controller.abort();
  }, [sessionID]);
  const record = notes.items.find(item => item.id === open);
  return <div className="wb-session-detail">
    {session ? <dl className="wb-facts">
      <div><dt>{t("wbAgent")}</dt><dd>{session.agent}</dd></div>
      <div><dt>{t("wbSteps")}</dt><dd>{session.event_count}</dd></div>
      {session.last_action ? <div><dt>{t("wbLastAction")}</dt><dd>{session.last_action}</dd></div> : null}
      {session.native_id ? <div><dt>{t("wbNativeID")}</dt><dd><code>{session.native_id}</code></dd></div> : null}
      <div><dt>{t("wbTraceID")}</dt><dd><code>{session.id}</code></dd></div>
    </dl> : null}
    {session?.tools.length ? <div className="wb-tool-chips">{session.tools.slice(0, 24).map(tool => <code key={tool}>{tool}</code>)}</div> : null}
    <section><h4>{t("knowledgeLocalRecords")}</h4>
      {notes.loading && !notes.items.length ? <p className="wb-meta" role="status">{t("wbLoading")}</p> : null}
      {notes.error ? <SectionError code={notes.error} t={t} /> : null}
      <div className="knowledge-records">{notes.items.map(note => <button className="knowledge-record" type="button" key={note.id} data-knowledge-id={note.id} aria-pressed={open === note.id} onClick={() => setOpen(open === note.id ? "" : note.id)}><span>{evidenceLabel(note.kind, t)} · {evidenceLabel(note.state, t)} · {evidenceLabel(note.evidence_state, t)}</span><strong>{note.text}</strong></button>)}</div>
      {!notes.items.length && !notes.loading && !notes.error ? <p className="knowledge-gap">{t("knowledgeNoLocalRecords")}</p> : null}
      {notes.next ? <button type="button" className="knowledge-text-button" disabled={notes.loading} onClick={() => void notes.more()}>{t("knowledgeMoreRecords")}</button> : null}
      <CoverageNotice coverage={notes.coverage} t={t} />
      {record ? <KnowledgeDetails record={record} onRead={onJump} onPick={id => setOpen(id)} t={t} /> : null}
    </section>
    {attentionError ? <SectionError label={t("knowledgeObservedProgress")} code={attentionError} t={t} /> : <AttentionDetails result={attention} onRead={onJump} t={t} />}
    {contexts.error ? <SectionError label={t("knowledgeContext")} code={contexts.error} t={t} /> : null}
    <ContextDetails contexts={contexts.items} scope={contexts.scope} manifest={contexts.manifest} pending={contexts.loading || (Boolean(contexts.error) && !contexts.items.length)} onScope={contexts.setScope} onOpen={id => contexts.open(id, 0)} onMore={offset => contexts.manifest && contexts.open(contexts.manifest.focus_id, offset)} onRead={onJump} t={t} />
  </div>;
}

function SectionError({ label, code, t }: { label?: string; code: string; t: Translator }) {
  const message = t(FAILURE_KEYS[code] ?? "knowledgeReadError");
  return <p className="wb-error" role="alert">{label ? `${label} · ${message}` : message}</p>;
}

function GraphPanel({ focusID, knowledge, onJump, t }: { focusID: string; knowledge: Knowledge[]; onJump: (id: string) => void; t: Translator }) {
  const [graph, setGraph] = useState<RelationResult | null>(null);
  const [error, setError] = useState("");
  useEffect(() => {
    const controller = new AbortController();
    setGraph(null); setError("");
    trajectoryRPC<RelationResult>("traj.get", { id: focusID, view: "relations", around: 3, max_bytes: 5120 }, controller.signal)
      .then(setGraph)
      .catch(err => { if (!controller.signal.aborted) setError(trajectoryFailure(err)); });
    return () => controller.abort();
  }, [focusID]);
  if (error) return <p className="wb-error" role="alert">{t(FAILURE_KEYS[error] ?? "knowledgeReadError")}</p>;
  if (!graph) return <p className="wb-meta" role="status">{t("knowledgeGraphLoading")}</p>;
  return <div className="wb-graph"><Suspense fallback={<p className="wb-meta" role="status">{t("knowledgeGraphLoading")}</p>}>
    <KnowledgeGraph graph={graph} knowledge={knowledge} selectedId={focusID} onPick={id => { if (id.startsWith("e.")) onJump(id); }} onRead={onJump} onReady={() => undefined} t={t} />
  </Suspense></div>;
}

function CopyButton({ value, label, icon, t }: { value: string; label: string; icon: ReactNode; t: Translator }) {
  const [done, setDone] = useState(false);
  useEffect(() => { if (!done) return; const timer = window.setTimeout(() => setDone(false), 1400); return () => window.clearTimeout(timer); }, [done]);
  return <button type="button" className="wb-chip-button" onClick={() => void navigator.clipboard?.writeText(value).then(() => setDone(true)).catch(() => undefined)}>{icon}{done ? t("wbCopied") : label}</button>;
}

type SessionKnowledge = { items: Knowledge[]; coverage?: Coverage; next: string; loading: boolean; error: string; more: () => Promise<void> };
type KnowledgePage = Omit<SessionKnowledge, "more"> & { session: string };

function useSessionKnowledge(sessionID: string, active: boolean): SessionKnowledge {
  const [state, setState] = useState<KnowledgePage>({ session: "", items: [], next: "", loading: false, error: "" });
  const loaded = useRef("");
  useEffect(() => {
    if (!active || loaded.current === sessionID) return;
    loaded.current = sessionID;
    const controller = new AbortController();
    let settled = false;
    setState({ session: sessionID, items: [], next: "", loading: true, error: "" });
    trajectoryRPC<QueryResult>("traj.query", { collection: "knowledge", session_id: sessionID, limit: 20 }, controller.signal)
      .then(value => { settled = true; setState({ session: sessionID, items: value.knowledge ?? [], coverage: value.coverage, next: value.next ?? "", loading: false, error: "" }); })
      .catch(err => {
        if (controller.signal.aborted) return;
        settled = true;
        loaded.current = "";
        setState(value => ({ ...value, loading: false, error: trajectoryFailure(err) }));
      });
    return () => { if (!settled) { controller.abort(); loaded.current = ""; } };
  }, [active, sessionID]);
  const more = useCallback(async () => {
    if (!state.next) return;
    setState(value => ({ ...value, loading: true, error: "" }));
    try {
      const value = await trajectoryRPC<QueryResult>("traj.query", { collection: "knowledge", session_id: sessionID, cursor: state.next, limit: 20 });
      setState(previous => ({ ...previous, items: [...previous.items, ...(value.knowledge ?? []).filter(item => !previous.items.some(other => other.id === item.id))], coverage: value.coverage, next: value.next ?? "", loading: false }));
    } catch (err) { setState(previous => ({ ...previous, loading: false, error: trajectoryFailure(err) })); }
  }, [sessionID, state.next]);
  const current = state.session === sessionID;
  return { items: current ? state.items : [], coverage: current ? state.coverage : undefined, next: current ? state.next : "", loading: current && state.loading, error: current ? state.error : "", more };
}

function useSessionContexts(sessionID: string) {
  const [scope, setScopeValue] = useState("actual_input");
  const [items, setItems] = useState<TrajectoryContext[]>([]);
  const [manifest, setManifest] = useState<ContextManifest | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState("");
  const request = useRef<AbortController | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    setItems([]); setManifest(null); setLoading(true); setError("");
    trajectoryRPC<QueryResult>("traj.query", { collection: "contexts", session_id: sessionID, context_scope: scope, limit: 20 }, controller.signal)
      .then(value => setItems(value.contexts ?? []))
      .catch(err => { if (!controller.signal.aborted) setError(trajectoryFailure(err)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
    return () => controller.abort();
  }, [sessionID, scope]);
  const open = useCallback((id: string, offset: number) => {
    request.current?.abort();
    const controller = new AbortController();
    request.current = controller;
    setLoading(true); setError("");
    trajectoryRPC<ContextManifest>("traj.get", { id, view: "context", around: 0, member_offset: offset, max_bytes: 5120 }, controller.signal)
      .then(setManifest)
      .catch(err => { if (!controller.signal.aborted) setError(trajectoryFailure(err)); })
      .finally(() => { if (!controller.signal.aborted) setLoading(false); });
  }, []);
  useEffect(() => () => request.current?.abort(), []);
  return { scope, setScope: setScopeValue, items, manifest, loading, error, open };
}

function useRawRecord(id?: string) {
  const [state, setState] = useState({ text: "", loaded: 0, total: 0, next: undefined as number | undefined, loading: false, error: "", formatted: true });
  const decoder = useRef<TextDecoder | null>(null);
  const controller = useRef<AbortController | null>(null);
  useEffect(() => () => controller.current?.abort(), [id]);
  const read = useCallback(async (all: boolean) => {
    if (!id) return;
    controller.current?.abort();
    const current = new AbortController();
    controller.current = current;
    let offset = state.next ?? 0;
    if (offset === 0) decoder.current = new TextDecoder("utf-8");
    let text = offset ? state.text : "";
    let total = state.total;
    let next: number | undefined = offset;
    setState(value => ({ ...value, loading: true, error: "" }));
    try {
      do {
        const slice = await trajectoryRPC<Slice>("traj.get", { id, view: "raw", around: 0, raw_offset: offset, max_bytes: 5120 }, current.signal);
        const chunk = slice.raw_chunk;
        if (!chunk || chunk.encoding !== "base64" || !decoder.current) throw new Error("invalid_raw_chunk");
        const bytes = Uint8Array.from(atob(chunk.data), character => character.charCodeAt(0));
        text += decoder.current.decode(bytes, { stream: chunk.next_offset !== undefined });
        total = chunk.total_bytes;
        next = chunk.next_offset;
        offset = next ?? total;
      } while (all && next !== undefined && offset < RAW_LIMIT);
      if (!current.signal.aborted) setState(value => ({ ...value, text, loaded: offset, total, next, loading: false }));
    } catch (err) {
      if (!current.signal.aborted) setState(value => ({ ...value, loading: false, error: trajectoryFailure(err) }));
    }
  }, [id, state.next, state.text, state.total]);
  const pretty = state.text && state.next === undefined ? formatJSON(state.text) : "";
  return { ...state, pretty, read, toggleFormat: () => setState(value => ({ ...value, formatted: !value.formatted })) };
}

function formatJSON(text: string): string {
  try { return JSON.stringify(JSON.parse(text), null, 2); } catch { return ""; }
}
