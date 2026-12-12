import { useCallback, useEffect, useMemo, useRef, useState } from "react";
import { ArrowUpRight, BookOpen, LoaderCircle, Search, X } from "lucide-react";
import { CoverageNotice, EntityDetails, KnowledgeDetails } from "../knowledge/EvidenceViews";
import { HighlightedText } from "../knowledge/EvidenceStep";
import { evidenceLabel } from "../knowledge/knowledgeLabels";
import { FAILURE_KEYS, querySelector, trajectoryFailure, trajectoryRPC, type Coverage, type Entity, type Knowledge, type QueryResult, type Selector, type Slice } from "../knowledge/trajectoryApi";
import { formatCopy } from "../lib/format";
import type { WorkbenchLink } from "../lib/host";
import { sessionOfEvent, type WorkbenchRoute } from "./route";

type Translator = (key: string) => string;
type Navigate = (next: WorkbenchLink, options?: { replace?: boolean }) => void;
type Mode = "knowledge" | "entities";
const PAGE = 30;
const KNOWLEDGE_KINDS = ["", "observation", "candidate", "verification", "counterexample"];
const KNOWLEDGE_STATES = ["", "active", "withdrawn"];
const ENTITY_KINDS = ["", "skill", "tool", "path", "term", "version"];

export function KnowledgeLibrary({ route, navigate, t }: { route: WorkbenchRoute; navigate: Navigate; t: Translator }) {
  const query = route.q ?? "";
  const [draft, setDraft] = useState(query);
  const [mode, setMode] = useState<Mode>("knowledge");
  const [kind, setKind] = useState("");
  const [state, setState] = useState("");
  const [selectedID, setSelectedID] = useState("");
  const [linked, setLinked] = useState<Knowledge | null>(null);
  const list = useLibrary(mode, query, kind, state);
  const words = useMemo(() => { try { return (querySelector(query).text ?? "").split(/\s+/).filter(Boolean); } catch { return []; } }, [query]);
  useEffect(() => setDraft(query), [query]);
  useEffect(() => { setSelectedID(""); setLinked(null); }, [mode, query, kind, state]);

  const openTrace = useCallback((id: string) => {
    const trace = id.startsWith("s.") ? id : sessionOfEvent(id);
    if (trace) navigate({ tab: "traces", trace, event: id.startsWith("e.") ? id : undefined });
  }, [navigate]);
  const pickLinked = useCallback(async (id: string) => {
    const listed = list.knowledge.find(item => item.id === id);
    if (listed) { setSelectedID(id); setLinked(null); return; }
    try { const slice = await trajectoryRPC<Slice>("traj.get", { id, around: 0, max_bytes: 5120 }); if (slice.knowledge) { setLinked(slice.knowledge); setSelectedID(id); } } catch { /* the list keeps the current selection */ }
  }, [list.knowledge]);
  const submit = (value: string) => navigate({ tab: "knowledge", q: value.trim() || undefined });

  const record = linked?.id === selectedID ? linked : list.knowledge.find(item => item.id === selectedID);
  const entity = list.entities.find(item => item.id === selectedID);
  const firstSource = record?.sources[0]?.event_id ?? entity?.occurrences[0]?.event_id;
  const kinds = mode === "knowledge" ? KNOWLEDGE_KINDS : ENTITY_KINDS;
  const count = mode === "knowledge" ? list.knowledge.length : list.entities.length;

  return <div className="wb-library">
    <aside className="wb-rail" aria-label={t("wbLibrary")}>
      <div className="wb-segmented is-wide" role="radiogroup" aria-label={t("wbLibrary")}>
        {(["knowledge", "entities"] as const).map(item => <button type="button" role="radio" key={item} aria-checked={mode === item} onClick={() => { setMode(item); setKind(""); setState(""); }}>{t(item === "knowledge" ? "wbKnowledgeRecords" : "wbEntities")}</button>)}
      </div>
      <form className="wb-search" role="search" onSubmit={event => { event.preventDefault(); submit(draft); }}>
        <Search size={14} aria-hidden="true" />
        <input type="search" value={draft} placeholder={t(mode === "knowledge" ? "wbSearchKnowledge" : "wbSearchEntities")} aria-label={t(mode === "knowledge" ? "wbSearchKnowledge" : "wbSearchEntities")} onChange={event => setDraft(event.target.value)} />
        {draft ? <button type="button" className="wb-icon" aria-label={t("knowledgeClear")} onClick={() => { setDraft(""); submit(""); }}><X size={13} /></button> : null}
      </form>
      <div className="wb-chips" role="radiogroup" aria-label={t("wbKind")}>
        {kinds.map(item => <button type="button" role="radio" key={item || "all"} aria-checked={kind === item} onClick={() => setKind(item)}>{item ? evidenceLabel(item, t) : t("wbFilterAll")}</button>)}
      </div>
      {mode === "knowledge" ? <div className="wb-chips" role="radiogroup" aria-label={t("wbState")}>
        {KNOWLEDGE_STATES.map(item => <button type="button" role="radio" key={item || "all"} aria-checked={state === item} onClick={() => setState(item)}>{item ? evidenceLabel(item, t) : t("wbAnyState")}</button>)}
      </div> : null}
      <div className="wb-rail-head"><span>{t(mode === "knowledge" ? "wbKnowledgeRecords" : "wbEntities")}</span><span role="status">{list.loading ? <LoaderCircle size={12} className="wb-spin" /> : formatCopy(t("knowledgeDisplayedCount"), { count })}</span></div>
      <ol className="wb-record-list">
        {mode === "knowledge" ? list.knowledge.map(item => <li key={item.id}>
          <button type="button" className={`wb-record kind-${item.kind}${item.state === "withdrawn" ? " is-withdrawn" : ""}`} aria-current={selectedID === item.id || undefined} onClick={() => { setSelectedID(item.id); setLinked(null); }}>
            <span className="wb-record-top"><span className="wb-kind-tag">{evidenceLabel(item.kind, t)}</span><span>{evidenceLabel(item.state, t)} · {evidenceLabel(item.evidence_state, t)}</span></span>
            <strong><HighlightedText text={item.text} words={words} /></strong>
            <span className="wb-record-foot">{formatCopy(t(item.sources.length === 1 ? "wbSourceCountOne" : "wbSourceCount"), { count: item.sources.length })}{item.sources[0]?.agent ? ` · ${item.sources[0].agent}` : ""}</span>
          </button>
        </li>) : list.entities.map(item => <li key={item.id}>
          <button type="button" className="wb-record" aria-current={selectedID === item.id || undefined} onClick={() => setSelectedID(item.id)}>
            <span className="wb-record-top"><span className="wb-kind-tag">{evidenceLabel(item.kind, t)}</span><span>{formatCopy(t(item.count === 1 ? "wbMentionCountOne" : "wbMentionCount"), { count: item.count })}</span></span>
            <strong><HighlightedText text={item.label} words={words} /></strong>
            {item.literal !== item.label ? <span className="wb-record-foot"><code>{item.literal}</code></span> : null}
          </button>
        </li>)}
      </ol>
      {!list.loading && !list.error && !count ? <p className="wb-empty">{t(query || kind || state ? "knowledgeNoMatches" : mode === "knowledge" ? "knowledgeNoLocalRecords" : "wbNoEntities")}</p> : null}
      {list.loading ? <div className="wb-search-progress" role="status"><span>{t("knowledgeSearching")}</span><button type="button" onClick={list.cancel}>{t("knowledgeSearchCancel")}</button></div> : null}
      {list.error ? <div className="wb-error" role="alert"><span>{t(FAILURE_KEYS[list.error] ?? "knowledgeReadError")}</span><button type="button" className="wb-chip-button" onClick={list.retry}>{t("knowledgeRetry")}</button></div> : null}
      {list.next ? <button type="button" className="wb-more" disabled={list.loading} onClick={() => void list.more()}>{t("knowledgeMoreResults")}</button> : null}
      <CoverageNotice coverage={list.coverage} t={t} />
    </aside>
    <section className="wb-library-detail knowledge-prototype" aria-label={t("wbInspector")}>
      {record || entity ? <>
        {firstSource ? <button type="button" className="wb-primary" onClick={() => openTrace(firstSource)}>{t("wbOpenInTrace")}<ArrowUpRight size={13} /></button> : null}
        {record ? <KnowledgeDetails record={record} onRead={openTrace} onPick={id => void pickLinked(id)} t={t} /> : entity ? <EntityDetails entity={entity} onRead={openTrace} t={t} /> : null}
      </> : <div className="wb-trace-empty"><BookOpen size={22} aria-hidden="true" /><strong>{t("wbPickRecord")}</strong><p>{t("wbPickRecordDetail")}</p></div>}
    </section>
  </div>;
}

function useLibrary(mode: Mode, query: string, kind: string, state: string) {
  const [value, setValue] = useState<{ knowledge: Knowledge[]; entities: Entity[]; next: string; coverage?: Coverage; loading: boolean; error: string }>({ knowledge: [], entities: [], next: "", loading: true, error: "" });
  const [revision, setRevision] = useState(0);
  const request = useRef<AbortController | null>(null);
  const paging = useRef<AbortController | null>(null);
  const selector = useMemo((): Selector | null => {
    try {
      const parsed = querySelector(query);
      const base: Selector = { ...parsed, collection: mode, limit: PAGE };
      return mode === "knowledge" ? { ...base, kind: kind || parsed.kind, state: state || parsed.state } : { ...base, entity_kind: kind || parsed.entity_kind };
    } catch { return null; }
  }, [mode, query, kind, state]);
  useEffect(() => {
    request.current?.abort();
    if (!selector) { setValue({ knowledge: [], entities: [], next: "", loading: false, error: "invalid_query" }); return; }
    const controller = new AbortController();
    request.current = controller;
    setValue({ knowledge: [], entities: [], next: "", loading: true, error: "" });
    trajectoryRPC<QueryResult>("traj.query", selector, controller.signal)
      .then(result => { if (!controller.signal.aborted) setValue({ knowledge: result.knowledge ?? [], entities: result.entities ?? [], next: result.next ?? "", coverage: result.coverage, loading: false, error: "" }); })
      .catch(err => { if (!controller.signal.aborted) setValue({ knowledge: [], entities: [], next: "", loading: false, error: trajectoryFailure(err) }); });
    return () => controller.abort();
  }, [selector, revision]);
  const more = useCallback(async () => {
    const controller = request.current;
    if (!selector || !value.next || value.loading || !controller || controller.signal.aborted || paging.current === controller) return;
    paging.current = controller;
    setValue(previous => ({ ...previous, loading: true, error: "" }));
    try {
      const result = await trajectoryRPC<QueryResult>("traj.query", { ...selector, cursor: value.next }, controller.signal);
      if (controller.signal.aborted) return;
      setValue(previous => ({
        knowledge: [...previous.knowledge, ...(result.knowledge ?? []).filter(item => !previous.knowledge.some(other => other.id === item.id))],
        entities: [...previous.entities, ...(result.entities ?? []).filter(item => !previous.entities.some(other => other.id === item.id))],
        next: result.next ?? "", coverage: result.coverage, loading: false, error: "",
      }));
    } catch (err) {
      if (!controller.signal.aborted) setValue({ knowledge: [], entities: [], next: "", loading: false, error: trajectoryFailure(err) });
    } finally {
      if (paging.current === controller) paging.current = null;
    }
  }, [selector, value.next, value.loading]);
  const cancel = useCallback(() => {
    request.current?.abort();
    setValue({ knowledge: [], entities: [], next: "", loading: false, error: "query_cancelled" });
  }, []);
  const retry = useCallback(() => setRevision(current => current + 1), []);
  return { ...value, more, cancel, retry };
}
