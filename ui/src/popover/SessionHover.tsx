import React from "react";
import { Bot, Layers } from "lucide-react";
import { SessionHoverContent } from "../projects/SessionTree";

export type HoverDetailPayload =
  | { kind: "project"; id: string; title: string; detail: string; meta?: string }
  | { kind: "session"; id: string; title: string; metrics: Array<{ label: string; value: string }>; tokenParts: Array<{ label: string; value: string }>; meta: string };
type HoverDetailEvent = React.PointerEvent<HTMLElement> | React.FocusEvent<HTMLElement>;
export type HoverDetailSink = (detail: HoverDetailPayload | null, event?: HoverDetailEvent) => void;
export type HoverDetailState = { detail: HoverDetailPayload; visible: boolean };
export function PopoverHoverInspector({ t, detail, inspectorRef }: { t: (key: string) => string; detail: HoverDetailState | null; inspectorRef: React.RefObject<HTMLElement | null> }) {
  const payload = detail?.detail ?? null;
  return (
    <aside ref={inspectorRef as React.RefObject<HTMLElement>} className={`popover-hover-inspector ${payload ? `${detail?.visible ? "is-visible" : ""} ${payload.kind}` : ""}`} aria-hidden={payload ? "false" : "true"} aria-live="polite">
      {payload ? (
        <>
          <span className="hover-inspector-mark" aria-hidden="true">
            {payload.kind === "session" ? <Bot size={14} /> : <Layers size={14} />}
          </span>
          <span className="hover-inspector-body">
            {payload.kind === "session" ? (
              <SessionHoverContent t={t} title={payload.title} metrics={payload.metrics} tokenParts={payload.tokenParts} meta={payload.meta} />
            ) : (
              <>
                <strong>{payload.title}</strong>
                <em>{payload.detail}</em>
                {payload.meta ? <small>{payload.meta}</small> : null}
              </>
            )}
          </span>
        </>
      ) : null}
    </aside>
  );
}

export function hoverPointFromEvent(event?: HoverDetailEvent): { x: number; y: number } {
  if (event && "clientX" in event && Number.isFinite(event.clientX) && Number.isFinite(event.clientY)) {
    return { x: event.clientX, y: event.clientY };
  }
  const rect = event?.currentTarget.getBoundingClientRect();
  if (rect) {
    return {
      x: rect.left + Math.min(Math.max(rect.width * 0.66, 24), Math.max(rect.width - 18, 24)),
      y: rect.top + Math.min(Math.max(rect.height * 0.55, 14), Math.max(rect.height - 8, 14)),
    };
  }
  return { x: 24, y: 24 };
}

export function hoverInspectorPlacement(kind: HoverDetailPayload["kind"], x: number, y: number): { left: number; top: number; width: number } {
  const viewportWidth = typeof window === "undefined" ? 420 : window.innerWidth;
  const viewportHeight = typeof window === "undefined" ? 560 : window.innerHeight;
  const edge = 10;
  const width = kind === "session"
    ? Math.min(292, Math.max(218, viewportWidth - 192))
    : Math.min(268, Math.max(204, viewportWidth - 212));
  const height = kind === "session" && width < 250 ? 136 : kind === "session" ? 112 : 96;
  const gap = 9;
  const verticalNudge = kind === "session" ? 14 : 12;
  let left = x + gap;
  let top = y - verticalNudge;
  if (left + width > viewportWidth - edge) left = x - width - gap;
  if (top + height > viewportHeight - edge) top = viewportHeight - height - edge;
  left = Math.max(edge, Math.min(left, Math.max(edge, viewportWidth - width - edge)));
  top = Math.max(edge, Math.min(top, Math.max(edge, viewportHeight - height - edge)));
  return { left, top, width };
}
