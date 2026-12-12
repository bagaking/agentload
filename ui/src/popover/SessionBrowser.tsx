import { ChevronRight } from "lucide-react";
import { compareSessionsByFreshness, freshnessLabel, roleLabel, normalizedRole, sessionEvidenceItems, sessionIdentity, toolDisplayName } from "../lib/activityModel";
import { formatAge, shortID, type Translate } from "../lib/format";
import { sessionHasRecentMovement, sessionNeedsHumanReview } from "../lib/metricSemantics";
import { ProjectAtlas } from "../projects/ProjectAtlas";
import { HostAppButton, ToolIcon } from "../shared/Elements";
import type { Selection, SessionScope } from "../types/app";
import type { LiveSession, LiveTokenRateSample, Snapshot } from "../types/snapshot";
import type { HoverDetailSink } from "./SessionHover";
import "./session-browser.css";

const scopes = [
  ["projects", "projects"], ["sessions", "sessions"], ["movement", "scopeMoving"], ["review", "scopeReview"],
] as const;

type Props = {
  t: Translate;
  snapshot: Snapshot;
  liveTokenRate?: LiveTokenRateSample;
  selection: Selection;
  setSelection: (selection: Selection) => void;
  scope: SessionScope;
  setScope: (scope: SessionScope) => void;
  setHoverDetail: HoverDetailSink;
};

export function SessionBrowser({ scope, setScope, ...props }: Props) {
  const { t, snapshot } = props;
  return (
    <section className="popover-project-table">
      <div className="session-scopes" role="group" aria-label={t("projectSessionTree")}>
        {scopes.map(([key, label]) => (
          <button key={key} type="button" aria-pressed={scope === key} onClick={() => setScope(key)}>{t(label)}</button>
        ))}
      </div>
      {scope === "projects"
        ? <ProjectAtlas {...props} compact />
        : <SessionList t={t} sessions={snapshot.live_sessions ?? []} scope={scope} />}
    </section>
  );
}

function SessionList({ sessions, scope, t }: { sessions: LiveSession[]; scope: SessionScope; t: Translate }) {
  const matches = sessions.filter(session => {
    if (scope === "movement") return sessionHasRecentMovement(session);
    if (scope === "review") return sessionNeedsHumanReview(session);
    return true;
  }).sort(compareSessionsByFreshness);
  if (!matches.length) return <p className="scope-empty" role="status">{t("scopeEmpty")}</p>;
  return (
    <div className="scoped-sessions">
      {matches.map(session => {
        const id = session.session_id;
        const host = session.host_apps?.[0];
        const review = sessionNeedsHumanReview(session);
        return (
          <details key={sessionIdentity(session)}>
            <summary>
              <ChevronRight size={13} aria-hidden="true" />
              <ToolIcon t={t} tool={session.tool} />
              <span className="scope-identity">
                <strong>{session.project || t("unassigned")}</strong>
                <small>{toolDisplayName(session.tool)} · {session.agent_nickname || shortID(id) || t("session")}</small>
              </span>
              <span className={review ? "review" : sessionHasRecentMovement(session) ? "moving" : ""}>
                {review ? t("scopeReview") : freshnessLabel(t, session.freshness)}
              </span>
              <time>{formatAge(session.last_event_age_seconds, t)}</time>
            </summary>
            <div className="scope-evidence">
              <strong>{roleLabel(t, normalizedRole(session.session_role))}</strong>
              {host && <HostAppButton t={t} host={host} />}
              {id && <code>{id}</code>}
              <dl>{sessionEvidenceItems(t, session, false).map(item => (
                <div key={item.label}><dt>{item.label}</dt><dd>{item.value}</dd></div>
              ))}</dl>
            </div>
          </details>
        );
      })}
    </div>
  );
}
