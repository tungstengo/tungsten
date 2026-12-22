import { useMutation, useQuery } from '@tanstack/react-query';
import { Check, ChevronLeft, ChevronRight, ChevronsUpDown, Keyboard, Languages, LogOut, Palette, ShieldCheck, UserRound, Monitor, Moon, Sun } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { fetchMe, logout, type UserInfo } from './api';
import { languages, locale, setLocale, t } from './i18n';
import { menuItems, useMenuKeys } from './menu';
import { PanelVersion } from './PanelVersion';
import { saveAppearance, storedAppearance, type Mode } from './theme';

// UserMenu sits at the foot of the sidebar: who is signed in, and the way out.
export function UserMenu({ path, compact = false, onShortcuts, onAppearance, onProfile, onSecurity }: { path: string; compact?: boolean; onShortcuts?: () => void; onAppearance?: () => void; onProfile?: () => void; onSecurity?: () => void }) {
    const [mode, setMode] = useState<Mode>(() => storedAppearance().mode);
    const me = useQuery({ queryKey: ['me'], queryFn: () => fetchMe(path) });
    const id = useId();
    const [open, setOpen] = useState(false);
    // picking: the menu shows the panel's languages in place of its items.
    const [picking, setPicking] = useState(false);
    const root = useRef<HTMLDivElement>(null);
    const button = useRef<HTMLButtonElement>(null);
    const menu = useRef<HTMLDivElement>(null);
    const menuKeys = useMenuKeys(open, () => setOpen(false), menu, button);
    const out = useMutation({ mutationFn: () => logout(path), onSuccess: (res) => window.location.assign(res.redirect) });

    // Switching between the items and the languages keeps the keyboard
    // inside the menu.
    const view = (list: boolean) => {
        setPicking(list);
        requestAnimationFrame(() => menuItems(menu.current)[0]?.focus());
    };
    useEffect(() => {
        if (!open) setPicking(false);
    }, [open]);

    useEffect(() => {
        if (!open) return;
        const close = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false);
        const esc = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', close);
        document.addEventListener('keydown', esc);
        return () => {
            document.removeEventListener('mousedown', close);
            document.removeEventListener('keydown', esc);
        };
    }, [open]);

    if (!me.data) return null;
    const user = me.data;
    const current = languages.find((l) => l.code === locale)?.name;

    return (
        <div ref={root} className="relative">
            <button
                ref={button}
                type="button"
                aria-haspopup="menu"
                aria-expanded={open}
                id={id}
                aria-label={t.account}
                aria-labelledby={compact ? undefined : `${id}-user ${id}`}
                onClick={() => setOpen(!open)}
                className={`flex w-full items-center gap-2.5 rounded-md text-start hover:bg-surface-sunken ${compact ? 'p-1' : 'px-2 py-2'}`}
            >
                <Avatar user={user} />
                {!compact && (
                    <>
                        <span id={`${id}-user`} className="min-w-0 flex-1">
                            <span className="block truncate text-sm font-medium">{user.name}</span>
                            {user.email && <span className="block truncate text-xs text-ink-muted">{user.email}</span>}
                        </span>
                        <ChevronsUpDown className="size-4 shrink-0 text-ink-faint" />
                    </>
                )}
            </button>
            {open && (
                <div ref={menu} role="menu" aria-label={t.account} onKeyDown={menuKeys} className={`absolute z-30 min-w-52 overflow-hidden rounded-lg border border-line bg-surface py-1 shadow-pop animate-pop ${compact ? 'top-full end-0 mt-1' : 'bottom-full start-0 mb-1 w-full'}`}>
                    {picking ? (
                        <>
                            <button role="menuitem" type="button" onClick={() => view(false)} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm font-medium hover:bg-surface-sunken">
                                <ChevronLeft className="size-4 text-ink-faint rtl:-scale-x-100" />
                                {t.language}
                            </button>
                            <div role="separator" className="my-1 border-t border-line" />
                            {languages.map((l) => (
                                <button
                                    key={l.code}
                                    role="menuitemradio"
                                    type="button"
                                    lang={l.code}
                                    aria-checked={l.code === locale}
                                    onClick={() => (l.code === locale ? setOpen(false) : setLocale(l.code))}
                                    className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken"
                                >
                                    <Check className={`size-4 text-accent ${l.code === locale ? '' : 'invisible'}`} />
                                    {l.name}
                                </button>
                            ))}
                        </>
                    ) : (
                    <>
                    {compact && (
                        <div role="none" className="border-b border-line px-3 py-2">
                            <p className="truncate text-sm font-medium">{user.name}</p>
                            {user.email && <p className="truncate text-xs text-ink-muted">{user.email}</p>}
                        </div>
                    )}
                    <div role="none" className="flex items-center justify-between gap-3 px-3 py-1.5">
                        <span aria-hidden="true" className="text-sm text-ink-muted">{t.theme}</span>
                        <Segmented
                            label={t.theme}
                            value={mode}
                            onChange={(v) => {
                                setMode(v);
                                saveAppearance({ ...storedAppearance(), mode: v });
                            }}
                            options={[
                                { value: 'system', label: t.themeSystem, icon: <Monitor className="size-3.5" /> },
                                { value: 'light', label: t.themeLight, icon: <Sun className="size-3.5" /> },
                                { value: 'dark', label: t.themeDark, icon: <Moon className="size-3.5" /> },
                            ]}
                        />
                    </div>
                    <button role="menuitem" type="button" aria-haspopup="menu" onClick={() => view(true)} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                        <Languages className="size-4 text-ink-faint" />
                        {t.language}
                        <span className="ms-auto text-xs text-ink-faint">{current}</span>
                        <ChevronRight className="size-3.5 text-ink-faint rtl:-scale-x-100" />
                    </button>
                    {onAppearance && (
                        <button role="menuitem" type="button" onClick={() => { setOpen(false); onAppearance(); }} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                            <Palette className="size-4 text-ink-faint" />
                            {t.appearance}
                        </button>
                    )}
                    {onProfile && (
                        <button role="menuitem" type="button" onClick={() => { setOpen(false); onProfile(); }} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                            <UserRound className="size-4 text-ink-faint" />
                            {t.profile}
                        </button>
                    )}
                    {onSecurity && (
                        <button role="menuitem" type="button" onClick={() => { setOpen(false); onSecurity(); }} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                            <ShieldCheck className="size-4 text-ink-faint" />
                            {t.security}
                        </button>
                    )}
                    {onShortcuts && (
                        <button role="menuitem" type="button" onClick={() => { setOpen(false); onShortcuts(); }} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                            <Keyboard className="size-4 text-ink-faint" />
                            {t.shortcuts}
                            <kbd className="ms-auto rounded border border-line px-1.5 text-[11px] text-ink-faint">?</kbd>
                        </button>
                    )}
                    <div role="separator" className="my-1 border-t border-line" />
                    <button role="menuitem" type="button" onClick={() => out.mutate()} disabled={out.isPending} className="flex w-full items-center gap-2 px-3 py-2 text-start text-sm hover:bg-surface-sunken">
                        <LogOut className="size-4 text-ink-faint" />
                        {t.logout}
                    </button>
                    <PanelVersion role="menuitem" className="block border-t border-line px-3 pt-2 pb-1.5 mt-1 hover:underline" />
                    </>
                    )}
                </div>
            )}
        </div>
    );
}

function Segmented<V extends string>({ label, value, onChange, options }: {
    label: string;
    value: V;
    onChange: (v: V) => void;
    options: { value: V; label: string; icon?: React.ReactNode; text?: string }[];
}) {
    return (
        // In the menu, a group of radio items: the arrow keys reach each.
        <div role="group" aria-label={label} className="flex rounded-md bg-surface-sunken p-0.5">
            {options.map((o) => (
                <button
                    key={o.value}
                    type="button"
                    role="menuitemradio"
                    aria-checked={o.value === value}
                    aria-label={o.label}
                    title={o.label}
                    onClick={() => onChange(o.value)}
                    className={`grid h-6 min-w-7 place-items-center rounded px-1.5 text-[11px] font-medium ${o.value === value ? 'bg-surface text-ink shadow-sm' : 'text-ink-faint hover:text-ink'}`}
                >
                    {o.icon ?? o.text}
                </button>
            ))}
        </div>
    );
}

function Avatar({ user }: { user: UserInfo }) {
    if (user.avatar) {
        return <img src={user.avatar} alt="" className="size-8 shrink-0 rounded-full object-cover" />;
    }
    const initials = user.name
        .split(/\s+/)
        .filter(Boolean)
        .slice(0, 2)
        .map((w) => w[0]?.toLocaleUpperCase())
        .join('');
    return (
        <span aria-hidden="true" className="grid size-8 shrink-0 place-items-center rounded-full bg-accent-soft text-xs font-semibold text-accent">
            {initials || '?'}
        </span>
    );
}
