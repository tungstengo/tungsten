// The activity log: the panel-wide feed page, and the history section on a
// record's detail page. Both read /api/activity.

import { keepPreviousData, useQuery } from '@tanstack/react-query';
import { ChevronLeft, ChevronRight, History, LoaderCircle } from 'lucide-react';
import { useState } from 'react';

import { Centered, ErrorState } from './App';
import { fetchActivity, type ActivityEntry, type FieldSpec, type ResourceSchema } from './api';
import { pairsOf, tagsOf } from './fields-extra';
import { filesOf, plainText } from './fields-rich';
import { repeaterItems } from './fields-repeater';
import { locale, t } from './i18n';
import { formatMoney } from './money';
import { PageTitle } from './PageTitle';

const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });
const stamp = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeStyle: 'short' });
const dayStamp = new Intl.DateTimeFormat(locale, { dateStyle: 'medium', timeZone: 'UTC' });

function ago(iso: string): string {
    // What was logged is past: a clock behind the server's must not make it "in 7 seconds".
    const s = Math.min(0, (new Date(iso).getTime() - Date.now()) / 1000);
    const steps: [Intl.RelativeTimeFormatUnit, number][] = [['second', 60], ['minute', 60], ['hour', 24], ['day', 30], ['month', 12], ['year', Infinity]];
    let v = s;
    for (const [unit, size] of steps) {
        if (Math.abs(v) < size) return relative.format(Math.round(v), unit);
        v /= size;
    }
    return '';
}

function verb(e: ActivityEntry, resource?: ResourceSchema): string {
    switch (e.action) {
        case 'created': return t.activityCreated;
        case 'updated': return t.activityUpdated;
        case 'deleted': return resource?.soft_deletes ? t.activityTrashed : t.activityDeleted;
        case 'restored': return t.activityRestored;
        case 'force_deleted': return t.activityForceDeleted;
        case 'settings': return resource ? t.activityRan(e.action) : t.activitySettings;
        case 'profile': return resource ? t.activityRan(e.action) : t.activityProfile;
        case 'two_factor_on': return resource ? t.activityRan(e.action) : t.activityTwoFactorOn;
        case 'two_factor_off': return resource ? t.activityRan(e.action) : t.activityTwoFactorOff;
        case 'recovery_codes': return resource ? t.activityRan(e.action) : t.activityRecoveryCodes;
        case 'roles': return resource ? t.activityRan(e.action) : t.activityRoles;
        default: {
            const label = resource?.actions.find((a) => a.name === e.action)?.label ?? e.action;
            return t.activityRan(label);
        }
    }
}

const show = (v: unknown, f?: FieldSpec): string => {
    if (v === null || v === undefined || v === '') return '—';
    if (typeof v === 'boolean') return v ? t.on : t.off;
    if (f?.type === 'rich_text') v = plainText(String(v));
    if (f?.type === 'file' && f.multiple) return t.imageCount(filesOf(v).length);
    if (f?.type === 'key_value') v = pairsOf(v).map((p) => `${p.key}: ${p.value}`).join('; ');
    if (f?.type === 'repeater') return t.itemCount(repeaterItems(v).length);
    if (f?.type === 'money') return formatMoney(v, f.currency);
    if (f?.translatable && typeof v === 'string' && v.startsWith('{')) {
        try {
            const all = JSON.parse(v) as Record<string, string>;
            v = Object.entries(all).map(([l, s]) => `${l.toUpperCase()}: ${s}`).join(' · ');
        } catch {
            // shown as it is
        }
    }
    if (f?.type === 'checkbox_list' || f?.type === 'tags') return tagsOf(v).map((x) => f.options?.find((o) => String(o.value) === x)?.label ?? x).join(', ');
    if (f?.type === 'select' || f?.type === 'radio') return f.options?.find((o) => String(o.value) === String(v))?.label ?? String(v);
    if (typeof v === 'string' && /^\d{4}-\d{2}-\d{2}T/.test(v)) return (f?.type === 'date' ? dayStamp : stamp).format(new Date(v));
    const s = String(v);
    return s.length > 80 ? `${s.slice(0, 79)}…` : s;
};

// Changes shows an update's fields as old → new; a create lists nothing,
// the record page already shows its values.
function Changes({ entry, resource }: { entry: ActivityEntry; resource?: ResourceSchema }) {
    if (!entry.changes) return null;
    // A custom action that asked for input logs the values it was given.
    const custom = resource?.actions.find((a) => a.name === entry.action);
    if (custom?.form?.length) {
        return (
            <ul className="mt-1.5 flex flex-col gap-1 text-[13px]">
                {Object.entries(entry.changes as Record<string, unknown>).map(([name, v]) => {
                    const f = custom.form!.find((x) => x.name === name);
                    return (
                        <li key={name} className="flex flex-wrap items-baseline gap-x-1.5">
                            <span className="text-ink-muted">{f?.label ?? name}:</span>
                            <span className="text-ink">{show(v, f)}</span>
                        </li>
                    );
                })}
            </ul>
        );
    }
    if (entry.action !== 'updated') return null;
    const rows = Object.entries(entry.changes as Record<string, { from: unknown; to: unknown }>);
    return (
        <ul className="mt-1.5 flex flex-col gap-1 text-[13px]">
            {rows.map(([name, c]) => {
                const f = resource?.form.find((x) => x.name === name);
                return (
                    <li key={name} className="flex flex-wrap items-baseline gap-x-1.5">
                        <span className="text-ink-muted">{f?.label ?? name}:</span>
                        {f?.type === 'password' ? (
                            <span>{t.activityChangedSecret}</span>
                        ) : (
                            <>
                                <span className="text-ink-faint line-through decoration-ink-faint/50">{show(c.from, f)}</span>
                                <span className="text-ink-faint">→</span>
                                <span className="text-ink">{show(c.to, f)}</span>
                            </>
                        )}
                    </li>
                );
            })}
        </ul>
    );
}

function Entry({ entry, resources, path, go, showRecord }: {
    entry: ActivityEntry;
    resources: ResourceSchema[];
    path: string;
    go: (to: string) => (e: React.MouseEvent) => void;
    showRecord: boolean;
}) {
    const resource = resources.find((r) => r.slug === entry.resource);
    const whole = !entry.record_id;
    // "roles" is how entries were written before alpha.36.
    const matrix = entry.resource === '@roles' || (entry.resource === 'roles' && !resource);
    const settings = entry.resource === '@settings';
    // A user's change to their own account has no page the reader could open.
    const account = entry.resource === '@account';
    const href = settings ? `${path}/settings` : matrix ? `${path}/roles` : whole ? `${path}/r/${entry.resource}` : `${path}/r/${entry.resource}/${entry.record_id}`;
    const name = settings ? t.settings : matrix ? t.roles : whole ? resource?.label ?? entry.resource : entry.title || `#${entry.record_id}`;
    return (
        <li className="relative flex gap-3 pb-5 last:pb-0">
            <span aria-hidden="true" className="relative z-10 mt-1 size-2.5 shrink-0 rounded-full border-2 border-surface bg-line-strong ring-1 ring-line-strong" />
            <div className="min-w-0 flex-1">
                <p className="text-sm">
                    <span className="font-medium">{entry.user_name ?? t.activitySomeone}</span>
                    {entry.yours && <span className="text-ink-faint"> ({t.activityYou})</span>}{' '}
                    <span className="text-ink-muted">{verb(entry, resource)}</span>
                    {showRecord && !account && (
                        <>
                            <span className="text-ink-faint"> · </span>
                            {entry.action === 'force_deleted' ? (
                                <span className="font-medium">{name}</span>
                            ) : (
                                <a href={href} onClick={go(href)} className="font-medium hover:underline">{name}</a>
                            )}
                            {resource && !whole && <span className="text-ink-faint"> · {resource.label}</span>}
                        </>
                    )}
                </p>
                <Changes entry={entry} resource={resource} />
                <p className="mt-1 text-xs text-ink-faint" title={stamp.format(new Date(entry.created_at))}>{ago(entry.created_at)}</p>
            </div>
        </li>
    );
}

function Timeline({ entries, ...rest }: { entries: ActivityEntry[]; resources: ResourceSchema[]; path: string; go: (to: string) => (e: React.MouseEvent) => void; showRecord: boolean }) {
    return (
        <ol className="relative before:absolute before:top-2 before:bottom-2 before:start-[4.5px] before:w-px before:bg-line">
            {entries.map((e) => <Entry key={e.id} entry={e} {...rest} />)}
        </ol>
    );
}

export function ActivityPage({ path, resources, go }: { path: string; resources: ResourceSchema[]; go: (to: string) => (e: React.MouseEvent) => void }) {
    // Where each page opened so far starts, the newest entries first: the log
    // is walked from one page to the next, as nobody is told how long it is.
    const [starts, setStarts] = useState<(number | undefined)[]>([undefined]);
    const before = starts[starts.length - 1];
    const feed = useQuery({ queryKey: ['activity', 'all', before ?? 0], queryFn: () => fetchActivity(path, { before }), placeholderData: keepPreviousData });

    if (feed.isPending) return <Centered><LoaderCircle className="size-5 animate-spin text-ink-faint" /></Centered>;
    if (feed.isError) return <ErrorState error={feed.error} onRetry={() => feed.refetch()} />;
    const data = feed.data;

    return (
        <div className="relative min-h-0 flex-1 overflow-auto">
            <div className="mx-auto max-w-3xl px-8 pt-8 pb-16 max-md:px-4 max-md:pt-5">
                <PageTitle>{t.activity}</PageTitle>
                <p className="mt-0.5 mb-6 text-sm text-ink-muted">{t.activityIntro}</p>
                <section className="adm-card rounded-xl border border-line bg-surface shadow-card p-5">
                    {data.data.length === 0 ? (
                        <p className="py-8 text-center text-sm text-ink-muted">{t.activityEmpty}</p>
                    ) : (
                        <Timeline entries={data.data} resources={resources} path={path} go={go} showRecord />
                    )}
                </section>
                {(starts.length > 1 || data.next) && (
                    <div className="mt-4 flex items-center justify-end gap-2 text-sm text-ink-muted">
                        <button type="button" aria-label={t.previous} disabled={starts.length === 1} onClick={() => setStarts(starts.slice(0, -1))} className="grid size-8 place-items-center rounded-md border border-line-strong bg-surface hover:bg-surface-sunken disabled:opacity-40">
                            <ChevronLeft className="size-4 rtl:-scale-x-100" />
                        </button>
                        <button type="button" aria-label={t.next} disabled={!data.next || feed.isPlaceholderData} onClick={() => data.next && setStarts([...starts, data.next])} className="grid size-8 place-items-center rounded-md border border-line-strong bg-surface hover:bg-surface-sunken disabled:opacity-40">
                            <ChevronRight className="size-4 rtl:-scale-x-100" />
                        </button>
                    </div>
                )}
            </div>
        </div>
    );
}

// RecordHistory is the detail page's history: the last changes to one record.
export function RecordHistory({ path, resources, resource, id, go }: {
    path: string;
    resources: ResourceSchema[];
    resource: ResourceSchema;
    id: string;
    go: (to: string) => (e: React.MouseEvent) => void;
}) {
    const feed = useQuery({ queryKey: ['activity', resource.slug, id], queryFn: () => fetchActivity(path, { resource: resource.slug, record: id }) });
    if (!feed.data || feed.data.data.length === 0) return null;
    return (
        <section className="mt-10">
            <h2 className="mb-3 flex items-center gap-2 text-base font-semibold">
                <History className="size-4 text-ink-faint" />
                {t.history}
            </h2>
            <div className="adm-card rounded-xl border border-line bg-surface shadow-card p-5">
                <Timeline entries={feed.data.data.slice(0, 10)} resources={resources} path={path} go={go} showRecord={false} />
            </div>
        </section>
    );
}
