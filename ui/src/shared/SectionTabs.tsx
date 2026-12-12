import { useEffect, type ReactNode } from "react";
import type { LucideIcon } from "lucide-react";

export type Section<T extends string> = {
  id: T;
  label: string;
  short?: string;
  icon: LucideIcon;
};

type Props<T extends string> = {
  sections: readonly Section<T>[];
  current: T;
  onSelect: (id: T) => void;
  onWarm?: (id: T) => void;
  badge?: (id: T) => ReactNode;
  t: (key: string) => string;
  label: string;
  className: string;
  prefix: string;
  panel: (id: T) => string;
};

export function SectionTabs<T extends string>({
  sections, current, onSelect, onWarm, badge, t, label, className, prefix, panel,
}: Props<T>) {
  useEffect(() => {
    const shortcut = (event: KeyboardEvent) => {
      if (event.defaultPrevented || event.isComposing || event.metaKey || event.ctrlKey || event.altKey) return;
      if (event.target instanceof Element && event.target.closest('input, textarea, select, [contenteditable], [role="menu"], [role="dialog"]')) return;
      const section = sections[Number(event.key) - 1];
      if (!section) return;
      event.preventDefault();
      onSelect(section.id);
      document.getElementById(prefix + section.id)?.focus({ preventScroll: true });
    };
    document.addEventListener("keydown", shortcut);
    return () => document.removeEventListener("keydown", shortcut);
  }, [onSelect, sections, prefix]);

  return (
    <nav className={className} role="tablist" aria-label={label} onKeyDown={event => {
      const index = sections.findIndex(section => section.id === current);
      const last = sections.length - 1;
      const keys: Record<string, number> = {
        Home: 0, End: last, ArrowLeft: index === 0 ? last : index - 1, ArrowRight: index === last ? 0 : index + 1,
      };
      const next = sections[keys[event.key]];
      if (!next) return;
      event.preventDefault();
      onSelect(next.id);
      document.getElementById(prefix + next.id)?.focus({ preventScroll: true });
    }}>
      {sections.map(({ id, label, short, icon: Icon }, index) => (
        <button type="button" role="tab" key={id} id={prefix + id} data-focus-key={prefix + id}
          aria-selected={current === id} aria-controls={current === id ? panel(id) : undefined} tabIndex={current === id ? 0 : -1}
          className={current === id ? "is-active" : undefined}
          aria-label={t(label)} title={t(label) + " · " + (index + 1)} aria-keyshortcuts={String(index + 1)}
          onClick={() => onSelect(id)} onPointerEnter={() => onWarm?.(id)} onFocus={() => onWarm?.(id)}>
          <Icon size={14} aria-hidden="true" />
          <span className="view-switch-label">{t(short ?? label)}</span>
          {badge?.(id)}
        </button>
      ))}
    </nav>
  );
}
