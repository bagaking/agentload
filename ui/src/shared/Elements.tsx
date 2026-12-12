import React, { useId, useState } from "react";
import { createPortal } from "react-dom";
import { ExternalLink, Terminal } from "lucide-react";
import { toolBadgeLabel, toolDisplayName, toolIconName } from "../lib/activityModel";
import { formatCopy } from "../lib/format";
import { type HostApp } from "../types/snapshot";

export function Readout({ label, value, tip }: { label: string; value?: string; tip?: string }) {
  return (
    <span className="readout">
      <b>{tip ? <TermLabel label={label} tip={tip} /> : label}</b>
      <strong>{value || ""}</strong>
    </span>
  );
}

export function ToolIcon({ t, tool, title }: { t: (key: string) => string; tool?: string; title?: string }) {
  const iconName = toolIconName(tool);
  const [unavailableIcon, setUnavailableIcon] = useState("");
  const label = title || formatCopy(t("codingAgentTooltip"), { tool: toolDisplayName(tool) });
  if (!iconName || unavailableIcon === iconName) return <span className="tool-fallback" aria-label={label}>{toolBadgeLabel(tool)}</span>;
  return (
    <span className="tool-icon" aria-label={label}>
      <img src={`/api/tool-icon/${encodeURIComponent(iconName)}`} alt="" loading="lazy" decoding="async" onError={() => setUnavailableIcon(iconName)} />
    </span>
  );
}

export function HostAppButton({ t, host }: { t: (key: string) => string; host: HostApp }) {
  const title = hostAppTitle(t, host);
  return (
    <button className="host-app" type="button" data-focus-key={focusKey("host-app", host.pid ?? host.bundle_path ?? host.name ?? "")} aria-label={title} onClick={() => openHostApp(host)}>
      <span className="host-icon">
        <img src={`/api/host-app-icon/${encodeURIComponent(String(host.pid ?? ""))}`} alt="" loading="lazy" decoding="async" />
      </span>
      <ExternalLink size={12} />
    </button>
  );
}

export function HostAppEmpty({ t, label = false }: { t: (key: string) => string; label?: boolean }) {
  const title = t("hostAppUnknown");
  return <span className="host-empty" aria-label={title}>{label ? t("host") : ""}</span>;
}

export function ProcessHostInline({ t, host, fallback }: { t: (key: string) => string; host?: HostApp; fallback: string }) {
  const title = host ? hostAppTitle(t, host) : t("hostAppUnknown");
  return (
    <span className={`popover-process-host ${host ? "" : "is-empty"}`} title={title} aria-label={title}>
      <span className="host-icon" aria-hidden="true">
        {host?.pid ? <img src={`/api/host-app-icon/${encodeURIComponent(String(host.pid))}`} alt="" loading="lazy" decoding="async" /> : <Terminal size={12} />}
      </span>
      <em>{fallback}</em>
    </span>
  );
}

function hostAppTitle(t: (key: string) => string, host: HostApp): string {
  const app = host.name || String(host.pid ?? t("unavailable"));
  return formatCopy(t(host.pid ? "hostAppOpenTooltip" : "hostAppObservedTooltip"), { app });
}

export const TermLabel = React.memo(function TermLabel({ label, tip }: { label: string; tip: string }) {
  const tipId = useId();
  const [open, setOpen] = useState(false);
  const [locked, setLocked] = useState(false);
  const [position, setPosition] = useState<{ left: number; top: number; width: number; above: boolean }>({ left: 0, top: 0, width: 260, above: false });
  const place = (target: HTMLElement) => {
    const rect = target.getBoundingClientRect();
    const viewportWidth = window.innerWidth;
    const viewportHeight = window.innerHeight;
    const width = Math.min(292, Math.max(220, viewportWidth - 20));
    const left = Math.max(10, Math.min(rect.left, viewportWidth - width - 10));
    const belowTop = rect.bottom + 8;
    const above = belowTop + 96 > viewportHeight && rect.top > 112;
    setPosition({
      left,
      top: above ? rect.top - 8 : belowTop,
      width,
      above,
    });
  };
  const show = (event: React.PointerEvent<HTMLElement> | React.FocusEvent<HTMLElement>) => {
    place(event.currentTarget);
    setOpen(true);
  };
  const hide = () => {
    if (!locked) setOpen(false);
  };
  const toggle = (event: React.MouseEvent<HTMLElement> | React.KeyboardEvent<HTMLElement>) => {
    event.preventDefault();
    place(event.currentTarget);
    setOpen(!locked);
    setLocked(!locked);
  };
  const handleKeyDown = (event: React.KeyboardEvent<HTMLElement>) => {
    if (event.key === "Escape") {
      setLocked(false);
      setOpen(false);
      return;
    }
    if (event.key === "Enter" || event.key === " ") toggle(event);
  };
  const tooltip = open ? (
    <span
      id={tipId}
      className={`term-tooltip ${position.above ? "is-above" : "is-below"}`}
      role="tooltip"
      style={{
        left: position.left,
        top: position.top,
        width: position.width,
      }}
    >
      <b>{label}</b>
      <em>{tip}</em>
    </span>
  ) : null;
  return (
    <span
      className={`term-label ${open ? "is-open" : ""}`}
      tabIndex={0}
      role="button"
      data-focus-key={focusKey("term", label)}
      aria-label={`${label}: ${tip}`}
      aria-describedby={open ? tipId : undefined}
      aria-expanded={open}
      data-tip={tip}
      onPointerEnter={show}
      onPointerLeave={hide}
      onFocus={show}
      onBlur={() => {
        setLocked(false);
        setOpen(false);
      }}
      onClick={toggle}
      onKeyDown={handleKeyDown}
    >
      <span className="term-label-text">{label}</span>
      {tooltip && createPortal(tooltip, document.body)}
    </span>
  );
});

export function RowHoverDetail({ title, detail, meta }: { title: string; detail: string; meta?: string }) {
  return (
    <span className="row-hover-detail" aria-hidden="true">
      <strong>{title}</strong>
      <em>{detail}</em>
      {meta ? <small>{meta}</small> : null}
    </span>
  );
}

async function openHostApp(host: HostApp) {
  if (!host.pid) return;
  await fetch(`/api/open-host-app/${encodeURIComponent(String(host.pid))}`, { method: "POST" }).catch(() => undefined);
}

export function copyText(value: string) {
  if (!value) return;
  void navigator.clipboard?.writeText(value).catch(() => undefined);
}

export function focusKey(...parts: Array<string | number | boolean | null | undefined>): string {
  return parts.map((part) => encodeURIComponent(String(part ?? ""))).join(":");
}
