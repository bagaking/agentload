import React, { useMemo, useState } from "react";
import { Bot, ChevronDown, Copy, FolderGit2, GitBranch, Terminal } from "lucide-react";
import { buildToolSessionGroups, confidenceLabel, freshnessLabel, groupSessionsByWorktree, hiddenToolSessionCount, mappingMethodLabel, normalizedRole, roleLabel, sessionEvidenceItems, sessionIdentity, tokenUsageProvenanceLabel, toolDisplayName } from "../lib/activityModel";
import { countLabel, formatAge, formatCPU, formatMemory, formatTokenCount, shortID, tokenUsageParts, tokenUsageTotal } from "../lib/format";
import { sessionHasRecentMovement, sessionNeedsHumanReview, sessionProcessPressure } from "../lib/metricSemantics";
import { LineageSummary } from "../lineage/LineageSummary";
import { type Selection } from "../types/app";
import { type LiveSession } from "../types/snapshot";
import { type HoverDetailPayload, type HoverDetailSink } from "../popover/SessionHover";
import { sessionProcessResourceText } from "../processes/ProcessLedger";
import { ToolIcon, HostAppButton, HostAppEmpty, copyText, focusKey } from "../shared/Elements";

export const SessionTree = React.memo(function SessionTree({
  t,
  sessions,
  selection,
  setSelection,
  compact,
  setHoverDetail,
}: {
  t: (key: string) => string;
  sessions: LiveSession[];
  selection: Selection;
  setSelection: (value: Selection) => void;
  compact: boolean;
  setHoverDetail?: HoverDetailSink;
}) {
  // Worktrees belong to the project body but are still separate checkouts, so
  // they nest one level under it instead of splitting into their own projects.
  const worktreeGroups = useMemo(() => groupSessionsByWorktree(sessions), [sessions]);
  if (!sessions.length) {
    return <div className="session-tree empty">{t("empty")}</div>;
  }
  if (worktreeGroups.length > 1) {
    return (
      <div className="session-tree">
        {worktreeGroups.map((group) => (
          <section className={`session-worktree-block${group.worktree ? "" : " is-main"}`} key={group.worktree || "__main__"}>
            <div className="session-worktree-head">
              <span>
                {group.worktree ? <GitBranch size={11} aria-hidden="true" /> : <FolderGit2 size={11} aria-hidden="true" />}
                {group.worktree || t("mainCheckout")}
              </span>
              <strong>{group.activeCount}/{group.sessions.length}</strong>
            </div>
            <SessionToolTree t={t} sessions={group.sessions} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
          </section>
        ))}
      </div>
    );
  }
  return (
    <div className="session-tree">
      <SessionToolTree t={t} sessions={sessions} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
    </div>
  );
});

const SessionToolTree = React.memo(function SessionToolTree({
  t,
  sessions,
  selection,
  setSelection,
  compact,
  setHoverDetail,
}: {
  t: (key: string) => string;
  sessions: LiveSession[];
  selection: Selection;
  setSelection: (value: Selection) => void;
  compact: boolean;
  setHoverDetail?: HoverDetailSink;
}) {
  const groups = useMemo(() => buildToolSessionGroups(sessions), [sessions]);
  const groupLimit = compact ? 2 : 4;
  const linkedLimit = compact ? 2 : 3;
  const childLimit = 3;
  const unlinkedLimit = compact ? 3 : 4;
  const [showOverflow, setShowOverflow] = useState(false);
  const collapsedGroups = groups.slice(0, groupLimit);
  const hiddenGroups = groups.slice(groupLimit).reduce((total, group) => total + group.sessions.length, 0);
  const hiddenTotal = hiddenGroups + collapsedGroups.reduce((total, group) => total + hiddenToolSessionCount(group, linkedLimit, childLimit, unlinkedLimit), 0);
  const visibleGroups = showOverflow ? groups : collapsedGroups;
  const overflowLabel = countLabel(t, showOverflow ? "lessCount" : "moreCount", hiddenTotal);
  return (
    <>
      <LineageSummary t={t} groups={groups} sessions={sessions} />
      {visibleGroups.map((group) => {
        const visibleLinked = showOverflow ? group.linked : group.linked.slice(0, linkedLimit);
        const visibleUnlinked = showOverflow ? group.unlinked : group.unlinked.slice(0, unlinkedLimit);
        const visibleUnknown = showOverflow ? group.unknown : group.unknown.slice(0, Math.max(1, unlinkedLimit - visibleUnlinked.length));
        return (
          <section className="session-tool-block" key={group.tool}>
            <div className="session-tool-head">
              <span><ToolIcon t={t} tool={group.tool} />{toolDisplayName(group.tool)}</span>
              <strong>{group.activeCount}/{group.sessions.length}</strong>
            </div>
            {visibleLinked.map((branch) => (
              <section className="session-branch" key={sessionIdentity(branch.parent)}>
                {!compact ? (
                  <div className="session-group-head">
                    <span>{branch.parent.agent_nickname || shortID(branch.parent.session_id) || t("main")}</span>
                    <strong>{branch.children.length}</strong>
                  </div>
                ) : null}
                <SessionLine t={t} session={branch.parent} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
                {(showOverflow ? branch.children : branch.children.slice(0, childLimit)).map((session) => (
                  <SessionLine key={sessionIdentity(session)} t={t} session={session} selection={selection} setSelection={setSelection} compact={compact} child setHoverDetail={setHoverDetail} />
                ))}
              </section>
            ))}
            {visibleUnlinked.length ? (
              <section className="session-branch unlinked">
                <div className="session-group-head">
                  <span><GitBranch size={14} />{t("unlinkedSubagents")}</span>
                  <strong>{group.unlinked.length}</strong>
                </div>
                {visibleUnlinked.map((session) => (
                  <SessionLine key={sessionIdentity(session)} t={t} session={session} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
                ))}
              </section>
            ) : null}
            {visibleUnknown.length ? (
              <section className="session-branch unknown">
                <div className="session-group-head">
                  <span><GitBranch size={14} />{t("unknown")}</span>
                  <strong>{group.unknown.length}</strong>
                </div>
                {visibleUnknown.map((session) => (
                  <SessionLine key={sessionIdentity(session)} t={t} session={session} selection={selection} setSelection={setSelection} compact={compact} setHoverDetail={setHoverDetail} />
                ))}
              </section>
            ) : null}
          </section>
        );
      })}
      {hiddenTotal ? (
        <button className={`session-tree-more ${showOverflow ? "is-expanded" : ""}`} type="button" onClick={() => setShowOverflow((value) => !value)} aria-expanded={showOverflow} aria-label={overflowLabel} title={overflowLabel}>
          <ChevronDown size={12} aria-hidden="true" />
          <span>{overflowLabel}</span>
        </button>
      ) : null}
    </>
  );
});

const SessionLine = React.memo(function SessionLine({
  t,
  session,
  selection,
  setSelection,
  compact,
  child = false,
  setHoverDetail,
}: {
  t: (key: string) => string;
  session: LiveSession;
  selection: Selection;
  setSelection: (value: Selection) => void;
  compact: boolean;
  child?: boolean;
  setHoverDetail?: HoverDetailSink;
}) {
  const role = normalizedRole(session.session_role);
  const sid = session.session_id || "";
  const identity = sessionIdentity(session);
  const host = session.host_apps?.[0];
  const evidenceItems = sessionEvidenceItems(t, session, compact);
  const processPressure = sessionProcessPressure(session);
  const processText = compact ? `${processPressure}p` : `${processPressure} ${t("pid")}`;
  const resourceText = sessionProcessResourceText(t, session);
  const selected = selection.type === "session" && identity === selection.id;
  const title = session.agent_nickname || shortID(sid) || "session";
  const meta = `${formatAge(session.last_event_age_seconds, t)} · ${processText} · ${resourceText} · ${confidenceLabel(t, session.confidence)}`;
  const rowTokens = tokenUsageTotal(session.token_usage);
  const rowTokenText = rowTokens === undefined ? t("unavailable") : formatTokenCount(rowTokens);
  const hostName = host?.name || t("hostUnknown");
  const sessionHoverTitle = `${title} · ${roleLabel(t, role)}`;
  const hasRecentMovement = sessionHasRecentMovement(session);
  const needsReview = sessionNeedsHumanReview(session);
  const sessionHoverMeta = `${t("mappingMethod")}: ${mappingMethodLabel(t, session.mapping_method)} · ${t("freshness")}: ${freshnessLabel(t, session.freshness || (hasRecentMovement ? "active" : "idle"))}`;
  const sessionHoverMetrics = [
    { label: t("reviewStatus"), value: needsReview ? t("attentionAgent") : t("notNeeded") },
    { label: t("tool"), value: toolDisplayName(session.tool) },
    { label: t("host"), value: hostName },
    { label: t("age"), value: formatAge(session.last_event_age_seconds, t) },
    { label: t("processCount"), value: processText },
    { label: t("processCPU"), value: formatCPU(session.process_cpu_percent) },
    { label: t("processMemory"), value: formatMemory(session.process_memory_bytes, t) },
    { label: t("tokenSource"), value: tokenUsageProvenanceLabel(t, session.token_usage_source, session.token_usage_confidence) },
  ];
  const tokenParts = tokenUsageParts(session.token_usage, t);
  if (rowTokens === undefined) tokenParts.unshift({ label: t("tokenTotal"), value: t("unavailable") });
  const sessionHoverPayload: HoverDetailPayload = { kind: "session", id: identity, title: sessionHoverTitle, metrics: sessionHoverMetrics, tokenParts, meta: sessionHoverMeta };
  const showSessionHover = (event: React.PointerEvent<HTMLElement> | React.FocusEvent<HTMLElement>) => setHoverDetail?.(sessionHoverPayload, event);
  const clearSessionHover = () => setHoverDetail?.(null);
  const clearSessionFocusHover = (event: React.FocusEvent<HTMLElement>) => {
    if (event.currentTarget.contains(event.relatedTarget as Node | null)) return;
    clearSessionHover();
  };
  const visibleEvidenceItems = processPressure > 0
    ? [{ label: t("resources"), value: resourceText, tone: "resource" }, ...evidenceItems]
    : evidenceItems;
  if (compact) {
    return (
      <div className={`session-line role-${role} ${hasRecentMovement ? "is-active" : ""} ${needsReview ? "needs-review" : ""} ${selected ? "is-selected" : ""} ${child ? "is-child" : ""}`} onPointerEnter={showSessionHover} onPointerLeave={clearSessionHover} onFocus={showSessionHover} onBlur={clearSessionFocusHover}>
        <span className="session-role-slot">
          <RoleGlyph t={t} role={role} />
        </span>
        <span className="session-tool-pair">
          <ToolIcon t={t} tool={session.tool || "unknown"} />
          {host ? <HostAppButton t={t} host={host} /> : <HostAppEmpty t={t} />}
        </span>
        <span className="session-title">
          <SessionIdControl t={t} sid={sid} identity={identity} title={title} selected={selected} setSelection={setSelection} />
          {session.branch ? (
            <span className="session-branch-tag" title={session.branch}>
              <GitBranch size={9} aria-hidden="true" />
              {session.branch}
            </span>
          ) : session.worktree ? (
            <span className="session-branch-tag" title={session.worktree}>
              <GitBranch size={9} aria-hidden="true" />
              {session.worktree}
            </span>
          ) : null}
          <button className="session-meta-button" type="button" data-focus-key={focusKey("session-meta", identity)} onClick={() => setSelection({ type: "session", id: identity })}>
            <small>{confidenceLabel(t, session.confidence)}</small>
          </button>
        </span>
        <span className="session-row-metrics" aria-label={meta}>
          <em>{formatAge(session.last_event_age_seconds, t)}</em>
          <em>{processText}</em>
          <em className={rowTokens !== undefined ? "has-token" : ""}>{rowTokenText}</em>
        </span>
        <div className="session-evidence-strip" aria-label={t("evidence")}>
          {visibleEvidenceItems.map((item) => (
            <span className={`session-evidence-chip ${item.tone ?? ""}`} key={item.label}>
              <b>{item.label}</b>
              <em>{item.value}</em>
            </span>
          ))}
        </div>
        {setHoverDetail ? null : <SessionHoverDetail t={t} title={sessionHoverTitle} metrics={sessionHoverMetrics} tokenParts={tokenParts} meta={sessionHoverMeta} />}
      </div>
    );
  }
  return (
    <div className={`session-line role-${role} ${hasRecentMovement ? "is-active" : ""} ${needsReview ? "needs-review" : ""} ${selected ? "is-selected" : ""} ${child ? "is-child" : ""}`} onPointerEnter={showSessionHover} onPointerLeave={clearSessionHover} onFocus={showSessionHover} onBlur={clearSessionFocusHover}>
      <span className="session-main">
        <RoleGlyph t={t} role={role} />
        <span className="session-title">
          <SessionIdControl t={t} sid={sid} identity={identity} title={title} selected={selected} setSelection={setSelection} />
          <button className="session-meta-button" type="button" data-focus-key={focusKey("session-meta", identity)} onClick={() => setSelection({ type: "session", id: identity })}>
            <small>{meta}</small>
          </button>
        </span>
      </span>
      <span className="session-tool-pair">
        <ToolIcon t={t} tool={session.tool || "unknown"} />
        {host ? <HostAppButton t={t} host={host} /> : <HostAppEmpty t={t} label={!compact} />}
      </span>
      <div className="session-evidence-strip" aria-label={t("evidence")}>
        {evidenceItems.map((item) => (
          <span className={`session-evidence-chip ${item.tone ?? ""}`} key={item.label}>
            <b>{item.label}</b>
            <em>{item.value}</em>
          </span>
        ))}
      </div>
      {setHoverDetail ? null : <SessionHoverDetail t={t} title={sessionHoverTitle} metrics={sessionHoverMetrics} tokenParts={tokenParts} meta={sessionHoverMeta} />}
    </div>
  );
});

function SessionIdControl({
  t,
  sid,
  identity,
  title,
  selected,
  setSelection,
}: {
  t: (key: string) => string;
  sid: string;
  identity: string;
  title: string;
  selected: boolean;
  setSelection: (value: Selection) => void;
}) {
  return (
    <span className="session-id-control" aria-label={sid || title}>
      <button className="session-id-button" type="button" data-focus-key={focusKey("session", identity)} aria-current={selected ? "true" : undefined} onClick={() => setSelection({ type: "session", id: identity })}>
        <strong>{title}</strong>
      </button>
      <button
        className="session-copy-inline"
        type="button"
        aria-label={t("copySession")}
        data-focus-key={focusKey("session-copy", identity)}
        disabled={!sid}
        onClick={(event) => {
          event.stopPropagation();
          copyText(sid);
        }}
      >
        <Copy size={10} />
      </button>
    </span>
  );
}

function SessionHoverDetail({
  t,
  title,
  metrics,
  tokenParts,
  meta,
}: {
  t: (key: string) => string;
  title: string;
  metrics: Array<{ label: string; value: string }>;
  tokenParts: Array<{ label: string; value: string }>;
  meta: string;
}) {
  return (
    <span className="row-hover-detail session-hover-detail" aria-hidden="true">
      <SessionHoverContent t={t} title={title} metrics={metrics} tokenParts={tokenParts} meta={meta} />
    </span>
  );
}

export function SessionHoverContent({
  t,
  title,
  metrics,
  tokenParts,
  meta,
}: {
  t: (key: string) => string;
  title: string;
  metrics: Array<{ label: string; value: string }>;
  tokenParts: Array<{ label: string; value: string }>;
  meta: string;
}) {
  return (
    <>
      <strong>{title}</strong>
      <span className="session-hover-grid">
        {metrics.map((item) => (
          <span key={item.label}>
            <b>{item.label}</b>
            <em>{item.value}</em>
          </span>
        ))}
      </span>
      <span className="session-hover-tokens">
        <b>{t("tokenUsage")}</b>
        <span>
          {tokenParts.map((item) => (
            <em key={item.label}><i>{item.label}</i>{item.value}</em>
          ))}
        </span>
      </span>
      <small>{meta}</small>
    </>
  );
}

function RoleGlyph({ t, role }: { t: (key: string) => string; role: "main" | "subagent" | "unknown" }) {
  const label = roleLabel(t, role);
  const icon = role === "main" ? <Terminal size={12} /> : role === "subagent" ? <Bot size={12} /> : <GitBranch size={12} />;
  return (
    <span className="role-glyph" aria-label={label}>
      {icon}
    </span>
  );
}
