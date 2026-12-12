import { lazy, Suspense, useEffect, type ReactNode } from "react";
import { Activity, BookOpen, LoaderCircle, LockKeyhole, Route as RouteIcon } from "lucide-react";
import { heroStatus, PorterArt } from "../brand/PopoverHero";
import { porterReading } from "../brand/porterState";
import { FAILURE_KEYS } from "../knowledge/trajectoryApi";
import type { Snapshot } from "../types/snapshot";
import { useWorkbenchRoute, type WorkbenchTab } from "./route";
import { SectionTabs } from "../shared/SectionTabs";
import { useTrajectoryAccess } from "./useTrajectoryAccess";
import "../knowledge/knowledge.css";
import "./workbench.css";

const TraceExplorer = lazy(async () => ({ default: (await import("./TraceExplorer")).TraceExplorer }));
const KnowledgeLibrary = lazy(async () => ({ default: (await import("./KnowledgeLibrary")).KnowledgeLibrary }));

type Translator = (key: string) => string;
const TABS: { id: WorkbenchTab; label: string; icon: typeof Activity }[] = [
  { id: "traces", label: "wbTabTraces", icon: RouteIcon },
  { id: "knowledge", label: "wbTabKnowledge", icon: BookOpen },
  { id: "live", label: "wbTabLive", icon: Activity },
];

export function Workbench({ t, snapshot, pending, error, controls, live }: { t: Translator; snapshot: Snapshot | null; pending: boolean; error: string | null; controls: ReactNode; live: ReactNode }) {
  const { route, navigate, selectTab } = useWorkbenchRoute();
  const reading = porterReading(snapshot, pending, error);
  const active = TABS.find(tab => tab.id === route.tab) ?? TABS[0];

  useEffect(() => { document.title = `${t(active.label)} · Agent Load`; }, [active.label, t]);
  return <div className={`workbench is-${route.tab}`}>
    <header className={`wb-masthead is-${reading.state}`}>
      <div className="wb-brand">
        <PorterArt state={reading.state} />
        <div className="wb-brand-copy">
          <span className="wb-wordmark" aria-label="Agent Load"><span>AGENT</span><b>LOAD</b></span>
          <span className="wb-brand-sub">{t("wbSubtitle")}</span>
        </div>
      </div>
      <SectionTabs sections={TABS} current={route.tab} onSelect={selectTab}
        t={t} label={t("wbSections")} className="wb-nav" prefix="wb-tab-" panel={() => "wb-main"} />
      <div className="wb-mast-end">
        <span className={`wb-status${reading.stale ? " is-stale" : ""}`} role="status"><i aria-hidden="true" />{heroStatus(t, reading, snapshot)}</span>
        <span className="wb-local"><LockKeyhole size={11} aria-hidden="true" />{t("loopback")}</span>
        <div className="wb-controls">{controls}</div>
      </div>
    </header>
    <div className="wb-main" id="wb-main" role="tabpanel" aria-labelledby={`wb-tab-${route.tab}`}>
      {route.tab === "live" ? live : <AccessGate t={t} onLive={() => selectTab("live")}>
        <Suspense fallback={<p className="wb-loading" role="status"><LoaderCircle size={15} className="wb-spin" />{t("wbLoading")}</p>}>
          {route.tab === "traces" ? <TraceExplorer route={route} navigate={navigate} t={t} /> : <KnowledgeLibrary route={route} navigate={navigate} t={t} />}
        </Suspense>
      </AccessGate>}
    </div>
  </div>;
}

function AccessGate({ t, onLive, children }: { onLive: () => void; t: Translator; children: ReactNode }) {
  const access = useTrajectoryAccess();
  if (access.ready) return children;
  const state = access.access;
  return <div className="wb-gate">
    <LockKeyhole size={22} aria-hidden="true" />
    {!state && access.pending ? <strong role="status">{t("knowledgeCheckingAccess")}</strong>
      : !state ? null : !state.authorized ? <><strong>{t("knowledgeOpenFromAppTitle")}</strong><p>{t("knowledgeOpenFromApp")}</p></>
      : <><strong>{t("knowledgeEnableTitle")}</strong><p>{t("knowledgeEnableDetail")}</p><button type="button" className="wb-primary" disabled={access.pending} onClick={access.enable}>{t("knowledgeEnable")}</button></>}
    {access.error && <div className="wb-error" role="alert">
      {t(FAILURE_KEYS[access.error] ?? "knowledgeReadError")}
      <button type="button" className="wb-chip-button" onClick={access.retry}>{t("knowledgeRetry")}</button>
    </div>}
    <button className="wb-live-link" type="button" onClick={onLive}><Activity size={14} />{t("goLive")}</button>
  </div>;
}
