// The notification bell: an unread count, and a list of the latest
// notifications. It checks for new ones every 30 seconds while the tab is
// open; opening an item marks it read and follows its link.

import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query';
import { Bell as BellIcon, CheckCheck, CircleAlert, CircleCheck, Info, TriangleAlert } from 'lucide-react';
import { useEffect, useId, useRef, useState } from 'react';

import { fetchNotifications, readNotifications, type NotificationItem } from './api';
import { locale, t } from './i18n';

const relative = new Intl.RelativeTimeFormat(locale, { numeric: 'auto' });

function ago(iso: string): string {
    // A notification is past, whatever the reader's clock says.
    const minutes = Math.min(0, Math.round((new Date(iso).getTime() - Date.now()) / 60000));
    if (Math.abs(minutes) < 60) return relative.format(minutes, 'minute');
    const hours = Math.round(minutes / 60);
    if (Math.abs(hours) < 24) return relative.format(hours, 'hour');
    return relative.format(Math.round(hours / 24), 'day');
}

const levelIcon = {
    info: <Info className="size-4 text-accent" />,
    success: <CircleCheck className="size-4 text-positive" />,
    warning: <TriangleAlert className="size-4 text-warning" />,
    danger: <CircleAlert className="size-4 text-danger" />,
};

export function Bell({ path, navigate, align = 'left' }: { path: string; navigate: (to: string) => void; align?: 'left' | 'right' }) {
    const [open, setOpen] = useState(false);
    const root = useRef<HTMLDivElement>(null);
    const listId = useId();
    const queries = useQueryClient();
    const feed = useQuery({ queryKey: ['notifications'], queryFn: () => fetchNotifications(path), refetchInterval: 30_000 });
    const read = useMutation({
        mutationFn: (body: { ids?: number[]; all?: boolean }) => readNotifications(path, body),
        onSuccess: () => queries.invalidateQueries({ queryKey: ['notifications'] }),
    });

    useEffect(() => {
        if (!open) return;
        const onDown = (e: MouseEvent) => !root.current?.contains(e.target as Node) && setOpen(false);
        const onKey = (e: KeyboardEvent) => e.key === 'Escape' && setOpen(false);
        document.addEventListener('mousedown', onDown);
        document.addEventListener('keydown', onKey);
        return () => {
            document.removeEventListener('mousedown', onDown);
            document.removeEventListener('keydown', onKey);
        };
    }, [open]);

    const unread = feed.data?.unread ?? 0;
    const openItem = (n: NotificationItem) => {
        if (!n.read_at) read.mutate({ ids: [n.id] });
        setOpen(false);
        if (!n.url) return;
        if (n.url.startsWith(path + '/') || n.url === (path || '/')) navigate(n.url);
        else window.location.assign(n.url);
    };

    return (
        <div ref={root} className="relative">
            <button
                type="button"
                aria-label={unread ? t.notificationsUnread(unread) : t.notifications}
                aria-expanded={open}
                aria-controls={listId}
                onClick={() => setOpen(!open)}
                className="relative grid size-8 place-items-center rounded-md text-ink-muted hover:bg-surface-sunken hover:text-ink"
            >
                <BellIcon className="size-[18px]" strokeWidth={1.75} />
                {unread > 0 && (
                    <span className="absolute -top-0.5 -right-0.5 grid h-4 min-w-4 place-items-center rounded-full bg-danger px-1 text-[10px] font-semibold text-on-danger tabular-nums">
                        {unread > 9 ? '9+' : unread}
                    </span>
                )}
            </button>
            {open && (
                <div
                    id={listId}
                    className={`absolute top-full z-40 mt-1.5 w-80 overflow-hidden rounded-lg border border-line bg-surface shadow-pop animate-pop max-sm:fixed max-sm:inset-x-3 max-sm:top-14 max-sm:w-auto ${align === 'right' ? 'right-0' : 'left-0'}`}
                >
                    <header className="flex items-center justify-between border-b border-line px-4 py-2.5">
                        <h2 className="text-sm font-semibold">{t.notifications}</h2>
                        {unread > 0 && (
                            <button type="button" onClick={() => read.mutate({ all: true })} className="inline-flex items-center gap-1 text-xs text-ink-muted hover:text-ink">
                                <CheckCheck className="size-3.5" />
                                {t.markAllRead}
                            </button>
                        )}
                    </header>
                    {feed.data && feed.data.data.length === 0 ? (
                        <p className="px-4 py-8 text-center text-sm text-ink-muted">{t.noNotifications}</p>
                    ) : (
                        <ul className="max-h-96 overflow-auto">
                            {feed.data?.data.map((n) => (
                                <li key={n.id} className="border-b border-line last:border-0">
                                    <button type="button" onClick={() => openItem(n)} className={`flex w-full gap-3 px-4 py-3 text-left hover:bg-surface-sunken ${n.read_at ? '' : 'bg-accent-soft/40'}`}>
                                        <span className="mt-0.5 shrink-0">{levelIcon[n.level] ?? levelIcon.info}</span>
                                        <span className="min-w-0 flex-1">
                                            <span className={`block text-sm ${n.read_at ? 'text-ink-muted' : 'font-medium text-ink'}`}>{n.title}</span>
                                            {n.body && <span className="mt-0.5 block text-[13px] text-ink-muted">{n.body}</span>}
                                            <span className="mt-1 block text-xs text-ink-faint">{ago(n.created_at)}</span>
                                        </span>
                                        {!n.read_at && <span aria-label={t.unread} className="mt-1.5 size-2 shrink-0 rounded-full bg-accent" />}
                                    </button>
                                </li>
                            ))}
                        </ul>
                    )}
                </div>
            )}
        </div>
    );
}
