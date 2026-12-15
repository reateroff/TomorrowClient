import { useEffect, useRef, useState } from "react";
import { Check, ChevronDown, Globe } from "lucide-react";
import type { Profile, Subscription } from "../types";
import FlagChip from "./FlagChip";

interface Props {
  active: Profile | null;
  profiles: Profile[];
  subscriptions: Subscription[];
  disabled: boolean;
  onSelect: (id: string) => Promise<void>;
  onManage: () => void;
}

function displayName(name: string) {
  return name.replace(/[\u{1F1E6}-\u{1F1FF}]{2}/gu, "").trim() || name;
}

export default function ProfilePicker({ active, profiles, subscriptions, disabled, onSelect, onManage }: Props) {
  const [open, setOpen] = useState(false);
  const container = useRef<HTMLDivElement>(null);
  const trigger = useRef<HTMLButtonElement>(null);
  const panel = useRef<HTMLDivElement>(null);

  useEffect(() => {
    if (!open) return;
    const first = panel.current?.querySelector<HTMLButtonElement>("button[aria-pressed=true]") ?? panel.current?.querySelector<HTMLButtonElement>("button");
    first?.focus();
    const outside = (event: PointerEvent) => {
      if (!container.current?.contains(event.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", outside);
    return () => document.removeEventListener("pointerdown", outside);
  }, [open]);

  const groups = new Map<string, { name: string; profiles: Profile[] }>();
  for (const sub of subscriptions) groups.set(sub.id, { name: sub.name, profiles: [] });
  for (const profile of profiles) {
    const key = profile.subId || "";
    const group = groups.get(key) ?? { name: key ? "Подписка" : "Без подписки", profiles: [] };
    groups.set(key, group);
    group.profiles.push(profile);
  }

  function close() {
    setOpen(false);
    trigger.current?.focus();
  }

  return (
    <div ref={container} className="relative z-20 ml-auto w-fit max-w-full" onBlur={event => {
      if (!event.currentTarget.contains(event.relatedTarget)) setOpen(false);
    }} onKeyDown={event => {
      if (event.key === "Escape" && open) { event.stopPropagation(); close(); }
    }}>
      <button ref={trigger} type="button" aria-expanded={open} aria-controls="quick-profiles" disabled={disabled}
        onClick={() => setOpen(value => !value)}
        className="no-drag flex h-9 max-w-64 items-center gap-2 rounded-lg border border-border bg-surface px-2.5 text-xs text-text transition hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent disabled:opacity-60"
      >
        <span className="grid h-3.5 w-5 shrink-0 place-items-center overflow-hidden rounded-sm">
          {active ? <FlagChip name={active.name} /> : <Globe size={14} className="text-text-faint" />}
        </span>
        <span className="truncate">{active ? displayName(active.name) : "Выбрать профиль"}</span>
        <ChevronDown size={13} className={`shrink-0 text-text-faint transition-transform ${open ? "rotate-180" : ""}`} aria-hidden />
      </button>
      {open && (
        <div ref={panel} id="quick-profiles" role="group" aria-label="Профили VPN"
          className="animate-pop absolute right-0 top-full mt-2 max-h-[min(20rem,55vh)] w-72 max-w-[calc(100vw-3rem)] overflow-y-auto rounded-lg border border-border bg-surface p-1.5 shadow-xl"
        >
          {[...groups].filter(([, group]) => group.profiles.length > 0).map(([id, group]) => (
            <div key={id} role="group" aria-label={group.name} className="border-b border-border-soft py-1 last:border-b-0">
              <div className="truncate px-2 py-1 text-[11px] text-text-muted" title={group.name}>{group.name}</div>
              {group.profiles.map(profile => (
                <button key={profile.id} type="button" aria-pressed={profile.id === active?.id} onClick={() => { close(); void onSelect(profile.id); }}
                  className="no-drag flex min-h-9 w-full items-center gap-2.5 rounded-md px-2 text-left text-xs text-text hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent aria-pressed:bg-surface-2"
                >
                  <span className="grid h-3.5 w-5 shrink-0 place-items-center overflow-hidden rounded-sm"><FlagChip name={profile.name} /></span>
                  <span className="min-w-0 flex-1 truncate" title={displayName(profile.name)}>{displayName(profile.name)}</span>
                  {profile.id === active?.id && <Check size={14} className="text-accent" aria-hidden />}
                </button>
              ))}
            </div>
          ))}
          {profiles.length === 0 && <button type="button" className="w-full rounded-md px-2.5 py-2 text-left text-xs text-accent hover:bg-surface-2" onClick={onManage}>Добавить подписку или ссылку</button>}
        </div>
      )}
    </div>
  );
}
