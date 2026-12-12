import { GitBranch } from "lucide-react";
import { formatTokenCount, tokenUsageTotal, type Translate } from "../lib/format";
import { normalizedRole } from "../lib/metricSemantics";
import type { ToolSessionGroup } from "../types/app";
import type { LiveSession } from "../types/snapshot";

export function LineageSummary({
  t,
  groups,
  sessions,
}: {
  t: Translate;
  groups: ToolSessionGroup[];
  sessions: LiveSession[];
}) {
  if (!sessions.length) return null;
  const roles = { main: 0, subagent: 0, unknown: 0 };
  let measured = 0;
  let tokens = 0;
  for (const session of sessions) {
    roles[normalizedRole(session.session_role)]++;
    if (session.token_usage_source !== "transcript_usage" || session.token_usage_confidence !== "measured") continue;
    const total = tokenUsageTotal(session.token_usage);
    if (total === undefined) continue;
    measured++;
    tokens += total;
  }

  // Use the tree's own matches within this checkout, including collapsed rows.
  const unlinked = groups.reduce((count, group) => count + group.unlinked.length, 0);
  return (
    <section className="lineage-summary" aria-label={t("sessionLineageSummary")}>
      <dl>
        <div><dt>{t("mainShort")}</dt><dd>{roles.main}</dd></div>
        <div><dt>{t("subagentShort")}</dt><dd>{roles.subagent}</dd></div>
        <div><dt>{t("unknown")}</dt><dd>{roles.unknown}</dd></div>
        {roles.subagent > 0 && (
          <div className="lineage-links">
            <dt><GitBranch size={12} aria-hidden="true" />{t("linkedUnlinkedSplit")}</dt>
            <dd>{roles.subagent - unlinked} / {unlinked}</dd>
          </div>
        )}
      </dl>
      <dl>
        <div><dt>{t("measuredTokenSessions")}</dt><dd>{measured} / {sessions.length}</dd></div>
        <div className="lineage-tokens">
          <dt>{t("tokenUsage")}</dt>
          <dd>{measured ? formatTokenCount(tokens) : "—"}</dd>
        </div>
      </dl>
    </section>
  );
}
