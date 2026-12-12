import { Languages, Moon, Sun, X } from "lucide-react";
import { type Lang } from "../i18n";
import { postHostAction } from "../lib/host";
import { type Theme } from "../types/app";
import { focusKey } from "../shared/Elements";

export function TopbarControls({ t, lang, setLang, theme, setTheme, compact }: { t: (key: string) => string; lang: Lang; setLang: (lang: Lang) => void; theme: Theme; setTheme: (theme: Theme) => void; compact: boolean }) {
  return (
    <>
      <LanguageControl t={t} lang={lang} setLang={setLang} compact={compact} />
      <button className="icon-btn" type="button" data-focus-key={focusKey("topbar-theme")} onClick={() => setTheme(theme === "light" ? "dark" : "light")} title={t("toggleTheme")} aria-label={t("toggleTheme")}>
        {theme === "light" ? <Moon size={16} /> : <Sun size={16} />}
      </button>
      {compact ? (
        <button className="icon-btn" type="button" data-focus-key={focusKey("topbar-close")} onClick={() => postHostAction("close")} title={t("close")} aria-label={t("close")}>
          <X size={16} />
        </button>
      ) : null}
    </>
  );
}

function LanguageControl({ t, lang, setLang, compact = false }: { t: (key: string) => string; lang: Lang; setLang: (lang: Lang) => void; compact?: boolean }) {
  const nextLang: Record<Lang, Lang> = { en: "zh", zh: "ja", ja: "en" };
  if (compact) {
    return (
      <button
        className="icon-btn lang-cycle-btn"
        type="button"
        data-focus-key={focusKey("language", "cycle")}
        onClick={() => setLang(nextLang[lang])}
        title={`${t("language")}: ${languageDisplayName(lang)}`}
        aria-label={`${t("language")}: ${languageDisplayName(lang)}`}
      >
        <span style={{ fontSize: "11px", fontWeight: 750, letterSpacing: "0.02em" }}>{lang.toUpperCase()}</span>
      </button>
    );
  }
  return (
    <div className="lang-control" aria-label={t("language")}>
      <Languages size={14} />
      {(["en", "zh", "ja"] as Lang[]).map((item) => {
        const label = languageDisplayName(item);
        return (
          <button
            key={item}
            className={lang === item ? "is-active" : ""}
            type="button"
            aria-pressed={lang === item}
            aria-label={t("languageOption").replace("{label}", label)}
            data-focus-key={focusKey("language", item)}
            onClick={() => setLang(item)}
          >
            {item.toUpperCase()}
          </button>
        );
      })}
    </div>
  );
}

export function initialLang(): Lang {
  const requested = normalizeLang(new URLSearchParams(window.location.search).get("lang"));
  if (requested) return requested;
  const stored = normalizeLang(window.localStorage.getItem("agentload.lang"));
  if (stored) return stored;
  return normalizeLang(window.navigator.language) ?? "en";
}

function normalizeLang(value?: string | null): Lang | null {
  const key = String(value || "").trim().toLowerCase();
  if (key === "zh" || key === "zh-cn" || key === "zh-hans") return "zh";
  if (key === "ja" || key === "ja-jp") return "ja";
  if (key === "en" || key === "en-us" || key === "en-gb") return "en";
  return null;
}

export function htmlLang(lang: Lang): string {
  if (lang === "zh") return "zh-CN";
  if (lang === "ja") return "ja";
  return "en";
}

function languageDisplayName(lang: Lang): string {
  if (lang === "zh") return "中文";
  if (lang === "ja") return "日本語";
  return "English";
}

export function initialTheme(): Theme {
  return window.localStorage.getItem("agentload.theme") === "light" ? "light" : "dark";
}
