import { useEffect, useId, useRef, useState } from "react";
import { ArrowUpRight, ChevronDown } from "lucide-react";
import { evidenceLabel, omissionLabel } from "./knowledgeLabels";
import type { TrajectoryEvent } from "./trajectoryApi";
import { formatCopy } from "../lib/format";

type ReadingProps = {
  words: string[];
  showRefs: boolean;
  rawPending: boolean;
  onReadRaw: (id: string) => void;
  t: (key: string) => string;
};

export function HighlightedText({ text, words }: { text: string; words: string[] }) {
  if (!words.length) return text;
  const escaped = [...words].sort((a, b) => b.length - a.length).map(word => word.replace(/[.*+?^${}()|[\]\\]/g, "\\$&"));
  return text.split(new RegExp(`(${escaped.join("|")})`, "giu")).map((part, index) => index % 2 ? <mark key={index}>{part}</mark> : part);
}

function EvidenceStep({ event, index, focus, preview, words, showRefs, rawPending, onReadRaw, t }: ReadingProps & {
  event: TrajectoryEvent;
  index: number;
  focus: boolean;
  preview?: string;
}) {
  const bodyID = useId();
  const body = useRef<HTMLPreElement>(null);
  const [expanded, setExpanded] = useState(false);
  const [overflow, setOverflow] = useState(false);
  const text = preview ?? event.text;
  const args = event.tool?.arguments;
  const contents = text + (args ? `${text ? "\n" : ""}${typeof args === "string" ? args : JSON.stringify(args, null, 2)}` : "");
  const timestamp = event.timestamp ? new Date(event.timestamp) : null;
  const hasTime = timestamp && Number.isFinite(timestamp.getTime());

  useEffect(() => {
    const element = body.current;
    if (!element) return;
    const measure = () => setOverflow(element.scrollHeight > parseFloat(getComputedStyle(element).lineHeight) * 6 + 1);
    measure();
    const observer = new ResizeObserver(measure);
    observer.observe(element);
    return () => observer.disconnect();
  }, [contents]);

  return <li className={`knowledge-step${focus ? " is-match" : ""}`} data-event-id={event.id}>
    <div className="knowledge-step-heading">
      <span className="knowledge-step-number" aria-hidden="true">{String(index + 1).padStart(2, "0")}</span>
      <strong>{event.tool?.name || evidenceLabel(event.kind, t)}</strong>
      <span className="knowledge-step-role">{evidenceLabel(event.protocol_role || event.role, t)}</span>
      {focus ? <span className="knowledge-step-match">{t("knowledgeMatchedStep")}</span> : null}
      {hasTime ? <time dateTime={event.timestamp} title={timestamp.toLocaleString()}>{timestamp.toLocaleTimeString(undefined, { hour: "2-digit", minute: "2-digit", hour12: false })}</time> : null}
    </div>
    {contents ? <pre id={bodyID} ref={body} className="knowledge-step-body" data-expanded={expanded} data-overflow={overflow}>
      <HighlightedText text={contents} words={words} />
    </pre> : null}
    <div className="knowledge-step-actions">
      {overflow || expanded ? <button type="button" className="knowledge-text-button knowledge-expand" aria-expanded={expanded} aria-controls={bodyID} onClick={() => setExpanded(value => !value)}>
        {t(expanded ? "collapseDetails" : "expandDetails")}<ChevronDown size={11} />
      </button> : null}
      <button type="button" className="knowledge-text-button knowledge-raw-button" disabled={rawPending} onClick={() => onReadRaw(event.id)}>{t("knowledgeRaw")}<ArrowUpRight size={10} /></button>
      {event.omissions?.length ? <span className="knowledge-step-omission" title={event.omissions.map(item => omissionLabel(item, t)).join("\n")}>{t("knowledgeExcerptOmitted")}</span> : null}
    </div>
    {showRefs ? <small className="knowledge-step-refs">
      {event.actor.kind === "unknown" ? t("knowledgeActorUnknown") : evidenceLabel(event.actor.kind, t)}{"\n"}
      {event.source.id} · L{event.source.line} · {event.source.offset} · {event.id}
      {event.pair_id ? `\n${t("knowledgePair")}: ${event.pair_id}` : ""}
      {event.omissions?.length ? `\n${event.omissions.join(" · ")}` : ""}
    </small> : null}
  </li>;
}

export function EvidenceTimeline({ events, focusID, previewID, preview, ...reading }: ReadingProps & {
  events: TrajectoryEvent[];
  focusID: string;
  previewID?: string;
  preview?: string;
}) {
  const groups: { start: number; auxiliary: boolean; events: TrajectoryEvent[] }[] = [];
  for (const [index, event] of events.entries()) {
    // Only empty, non-hit unknown/usage records are folded. Source order and
    // every raw record remain reachable; text-bearing records stay visible.
    const auxiliary = event.id !== focusID && !event.text && !event.tool?.arguments && ["unknown", "usage"].includes(event.kind);
    const previous = groups[groups.length - 1];
    if (auxiliary && previous?.auxiliary) previous.events.push(event);
    else groups.push({ start: index, auxiliary, events: [event] });
  }
  const step = (event: TrajectoryEvent, index: number) => <EvidenceStep key={event.id} event={event} index={index} focus={event.id === focusID} preview={event.id === focusID && event.id === previewID && event.omissions?.includes("arguments_omitted") ? preview : undefined} {...reading} />;
  return <ol>{groups.map(group => group.auxiliary ? <li className="knowledge-other-records" key={group.events[0].id}>
    <details><summary>
      <span className="knowledge-step-range" aria-hidden="true">{String(group.start + 1).padStart(2, "0")}{group.events.length > 1 ? `–${String(group.start + group.events.length).padStart(2, "0")}` : ""}</span>
      <span>{formatCopy(reading.t("knowledgeOtherRecords"), { count: group.events.length })}</span><ChevronDown size={10} />
    </summary><ol>{group.events.map((event, index) => step(event, group.start + index))}</ol></details>
  </li> : step(group.events[0], group.start))}</ol>;
}
