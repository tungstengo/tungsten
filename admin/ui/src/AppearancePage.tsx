// The Appearance page: the user's theme, mode and density, applied at once
// and kept in this browser. Each theme's card is a small panel drawn with
// that theme's own tokens and hooks (data-theme on the card), not a
// picture, so what the card shows is what the panel becomes.

import { Check, Monitor, Moon, Sun } from 'lucide-react';
import { useState } from 'react';

import type { ThemeSpec } from './api';
import { t } from './i18n';
import { PageTitle } from './PageTitle';
import { saveAppearance, storedAppearance, type Appearance, type Density, type Mode } from './theme';

export function AppearancePage({ themes }: { themes: ThemeSpec[] }) {
    const [look, setLook] = useState<Appearance>(storedAppearance);
    const change = (next: Partial<Appearance>) => {
        const a = { ...look, ...next };
        setLook(a);
        saveAppearance(a);
    };

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-5xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <PageTitle>{t.appearance}</PageTitle>
                <p className="mt-0.5 text-sm text-ink-muted">{t.appearanceIntro}</p>

                <h2 id="theme-heading" className="mt-8 mb-3 text-[15px] font-semibold tracking-tight">{t.themeHeading}</h2>
                <div role="radiogroup" aria-labelledby="theme-heading" className="grid gap-4 sm:grid-cols-2 xl:grid-cols-3">
                    {themes.map((th) => (
                        <ThemeCard key={th.name} theme={th} picked={look.theme === th.name} onPick={() => change({ theme: th.name })} />
                    ))}
                </div>

                <div className="mt-10 grid gap-8 md:grid-cols-2">
                    <section aria-labelledby="mode-heading">
                        <h2 id="mode-heading" className="mb-3 text-[15px] font-semibold tracking-tight">{t.modeHeading}</h2>
                        <Choices
                            label={t.modeHeading}
                            value={look.mode}
                            onChange={(mode: Mode) => change({ mode })}
                            options={[
                                { value: 'system', label: t.themeSystem, icon: <Monitor className="size-4" aria-hidden /> },
                                { value: 'light', label: t.themeLight, icon: <Sun className="size-4" aria-hidden /> },
                                { value: 'dark', label: t.themeDark, icon: <Moon className="size-4" aria-hidden /> },
                            ]}
                        />
                    </section>
                    <section aria-labelledby="density-heading">
                        <h2 id="density-heading" className="mb-3 text-[15px] font-semibold tracking-tight">{t.densityHeading}</h2>
                        <Choices
                            label={t.densityHeading}
                            value={look.density}
                            onChange={(density: Density) => change({ density })}
                            options={[
                                { value: 'comfortable', label: t.comfortable, icon: <Rows gap={3} /> },
                                { value: 'compact', label: t.compact, icon: <Rows gap={1.5} /> },
                            ]}
                        />
                        <p className="mt-2 text-sm text-ink-muted">{t.densityHelp}</p>
                    </section>
                </div>
                <p className="mt-10 text-sm text-ink-faint">{t.keptInBrowser}</p>
            </div>
        </div>
    );
}

function ThemeCard({ theme, picked, onPick }: { theme: ThemeSpec; picked: boolean; onPick: () => void }) {
    return (
        <button
            type="button"
            role="radio"
            aria-checked={picked}
            onClick={onPick}
            className={`group flex flex-col overflow-hidden rounded-xl border bg-surface text-start transition-[border-color,box-shadow] focus-visible:outline-offset-4 ${
                picked ? 'border-accent shadow-lift ring-1 ring-accent' : 'border-line hover:border-line-strong'
            }`}
        >
            <Miniature theme={theme.name} />
            <span className="flex items-start gap-3 border-t border-line p-4">
                <span className="min-w-0 flex-1">
                    <span className="flex items-center gap-2">
                        <span className="text-sm font-semibold">{theme.label}</span>
                        {theme.pack && <span className="rounded-full border border-line px-1.5 py-px text-[11px] font-medium text-ink-muted">{theme.pack}</span>}
                    </span>
                    {theme.description && <span className="mt-0.5 block text-[13px] leading-snug text-ink-muted">{theme.description}</span>}
                </span>
                <span
                    aria-hidden
                    className={`mt-0.5 grid size-5 shrink-0 place-items-center rounded-full border transition-colors ${picked ? 'border-accent bg-accent text-on-accent' : 'border-line-strong text-transparent'}`}
                >
                    <Check className="size-3" strokeWidth={3} />
                </span>
            </span>
        </button>
    );
}

// Miniature is the panel in small: the menu, a heading, badges, a table and
// a button, in the theme's tokens, hooks and fonts.
function Miniature({ theme }: { theme: string }) {
    return (
        <span data-theme={theme} aria-hidden className="pointer-events-none flex h-40 overflow-hidden bg-canvas font-sans text-ink select-none">
            <span className="adm-sidebar flex w-[4.5rem] shrink-0 flex-col gap-1.5 border-e border-line bg-sidebar p-2">
                <span className="mb-1 flex items-center gap-1">
                    <span className="size-2.5 rounded-[3px] bg-ink" />
                    <span className="h-1.5 w-7 rounded-full bg-ink/70" />
                </span>
                <span className="flex h-3.5 items-center gap-1 rounded-md bg-surface px-1 shadow-lift">
                    <span className="size-1.5 rounded-full bg-accent" />
                    <span className="h-1 w-8 rounded-full bg-ink/80" />
                </span>
                {[9, 7, 8, 6].map((w, i) => (
                    <span key={i} className="flex h-3.5 items-center gap-1 px-1">
                        <span className="size-1.5 rounded-full bg-ink-faint" />
                        <span className="h-1 rounded-full bg-ink-muted/60" style={{ width: `${w * 4}px` }} />
                    </span>
                ))}
            </span>
            <span className="adm-main flex min-w-0 flex-1 flex-col gap-2 p-3">
                <span className="flex items-center justify-between">
                    <span className="text-[13px] leading-none font-semibold tracking-tight" style={{ fontFamily: 'var(--font-heading)' }}>{t.themeSample.orders}</span>
                    <span className="rounded-md bg-accent px-1.5 py-1 text-[8px] leading-none font-medium text-on-accent">{t.themeSample.new}</span>
                </span>
                <span className="adm-card flex flex-1 flex-col overflow-hidden rounded-xl border border-line bg-surface shadow-card">
                    <span className="adm-table flex flex-col text-[8px]">
                        {[
                            ['SO-2124', 'positive', '€62.07'],
                            ['SO-2125', 'warning', '€148.50'],
                            ['SO-2122', 'neutral', '€39.60'],
                        ].map(([id, tone, sum], i) => (
                            <span key={id} className={`grid grid-cols-[1fr_auto_auto] items-center gap-2 px-2 py-1.5 ${i ? 'border-t border-line' : ''}`}>
                                <span className="font-medium tabular-nums">{id}</span>
                                <span
                                    className={`rounded-full px-1.5 py-px leading-tight ${
                                        tone === 'positive' ? 'bg-positive-soft text-positive' : tone === 'warning' ? 'bg-warning-soft text-warning' : 'bg-surface-sunken text-ink-muted'
                                    }`}
                                >
                                    {tone === 'positive' ? t.themeSample.paid : tone === 'warning' ? t.themeSample.pending : t.themeSample.draft}
                                </span>
                                <span className="text-ink-muted tabular-nums">{sum}</span>
                            </span>
                        ))}
                    </span>
                </span>
            </span>
        </span>
    );
}

function Choices<V extends string>({ label, value, onChange, options }: {
    label: string;
    value: V;
    onChange: (v: V) => void;
    options: { value: V; label: string; icon: React.ReactNode }[];
}) {
    return (
        <div role="radiogroup" aria-label={label} className="flex flex-wrap gap-2">
            {options.map((o) => {
                const on = o.value === value;
                return (
                    <button
                        key={o.value}
                        type="button"
                        role="radio"
                        aria-checked={on}
                        onClick={() => onChange(o.value)}
                        className={`inline-flex h-10 items-center gap-2 rounded-md border px-3.5 text-sm transition-colors ${
                            on ? 'border-accent bg-accent-soft font-medium text-ink' : 'border-line-strong text-ink-muted hover:bg-surface-sunken hover:text-ink'
                        }`}
                    >
                        <span className={on ? 'text-accent' : 'text-ink-faint'}>{o.icon}</span>
                        {o.label}
                    </button>
                );
            })}
        </div>
    );
}

// Rows draws a density as three lines, close or apart.
function Rows({ gap }: { gap: number }) {
    return (
        <svg viewBox="0 0 16 16" className="size-4" aria-hidden>
            {[0, 1, 2].map((i) => (
                <rect key={i} x="1" y={2 + i * (2 + gap)} width="14" height="2" rx="1" fill="currentColor" />
            ))}
        </svg>
    );
}
