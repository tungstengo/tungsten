// The chart, drawn with the panel's own React. See timeline.go for what it
// is given. It changes nothing itself: a dragged bar and a chosen stretch
// of days go to actions of the panel's resources.
const { React, h, locale, register } = window.Admin;
const { useCallback, useEffect, useLayoutEffect, useMemo, useRef, useState } = React;

if (!document.querySelector('link[data-timeline]')) {
    const link = document.createElement('link');
    Object.assign(link, { rel: 'stylesheet', href: new URL('timeline.css', import.meta.url).href });
    link.dataset.timeline = '';
    document.head.append(link);
}

const words = (locale || 'en').startsWith('tr')
    ? { today: 'Bugün', back: 'Önceki günler', on: 'Sonraki günler', weeks: (n) => `${n} hafta`, add: (n) => `${n} gün için yeni kayıt`, moved: (b, r) => `${b}, ${r} satırına taşındı.`, lost: 'Sunucuya ulaşılamadı. Tekrar deneyin.', empty: 'Gösterilecek satır yok.' }
    : { today: 'Today', back: 'Earlier days', on: 'Later days', weeks: (n) => `${n} weeks`, add: (n) => `New booking, ${n} ${n === 1 ? 'night' : 'nights'}`, moved: (b, r) => `${b} moved to ${r}.`, lost: 'The server could not be reached. Try again.', empty: 'There is nothing to show here.' };

// Days are counted in UTC, so that no summer time makes one 23 hours.
const DAY = 86400000;
const num = (iso) => Date.parse(`${iso}T00:00:00Z`) / DAY;
const iso = (n) => new Date(n * DAY).toISOString().slice(0, 10);
const weekday = new Intl.DateTimeFormat(locale, { weekday: 'short', timeZone: 'UTC' });
const month = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'long', timeZone: 'UTC' });
const at = (n) => new Date(n * DAY);

const csrf = () => document.querySelector('meta[name="csrf-token"]')?.content ?? '';

function Timeline({ data: given }) {
    const [data, setData] = useState(given);
    const [busy, setBusy] = useState(null); // the bar on its way to another row
    const [say, setSay] = useState(null);
    const [pick, setPick] = useState(null); // { row, a, b }: days chosen in an empty stretch
    const [held, setHeld] = useState(null); // { bar, dy, onto }
    const [room, setRoom] = useState(0);
    const scroll = useRef(null);
    const rowsAt = useRef(new Map());
    const asked = useRef(0);

    const from = num(data.from);
    const today = num(data.today);
    const n = data.days;

    const load = useCallback(async (start, days) => {
        const mine = ++asked.current;
        try {
            const answer = await fetch(`${given.source}?from=${start}&days=${days}`, { headers: { Accept: 'application/json' } });
            if (answer.status === 401) return location.reload();
            if (!answer.ok) throw new Error(answer.status);
            const next = await answer.json();
            if (mine === asked.current) setData(next);
        } catch {
            if (mine === asked.current) setSay({ bad: true, text: words.lost });
        }
    }, [given.source]);

    // What others do shows within the minute, while someone looks and is
    // not in the middle of something.
    const still = !held && !pick && !busy;
    useEffect(() => {
        if (!still) return undefined;
        const timer = setInterval(() => document.visibilityState === 'visible' && load(data.from, n), 60000);
        return () => clearInterval(timer);
    }, [still, data.from, n, load]);

    useLayoutEffect(() => {
        const measure = () => setRoom(scroll.current?.clientWidth ?? 0);
        measure();
        const watch = new ResizeObserver(measure);
        if (scroll.current) watch.observe(scroll.current);
        return () => watch.disconnect();
    }, []);

    const head = room && room < 600 ? 88 : 120;
    const w = Math.max(n > 35 ? 26 : 38, room ? (room - head) / n : 44);
    const half = data.overnight ? 0.5 : 0;
    const go = (start, days = n) => { setPick(null); setSay(null); load(iso(start), days); };

    const byRow = useMemo(() => {
        const map = new Map();
        for (const b of data.bars) map.get(b.row)?.push(b) ?? map.set(b.row, [b]);
        return map;
    }, [data.bars]);

    const run = async (bar, row) => {
        setBusy(bar.id);
        setSay(null);
        try {
            const answer = await fetch(`${data.path}/api/r/${data.move.resource}/actions/${data.move.action}`, {
                method: 'POST', headers: { 'Content-Type': 'application/json', Accept: 'application/json', 'X-CSRF-TOKEN': csrf() },
                body: JSON.stringify({ ids: [bar.id], values: { [data.move.field]: String(row.id) } }),
            });
            const body = await answer.json().catch(() => ({}));
            const refused = Object.values(body.errors ?? {})[0]?.[0];
            setSay(answer.ok ? { text: body.message || words.moved(bar.label, row.title) } : { bad: true, text: refused?.rule === 'message' ? refused.value : body.message || words.lost });
        } catch {
            setSay({ bad: true, text: words.lost });
        }
        await load(data.from, n);
        setBusy(null);
    };

    // rowUnder is the row a point of the screen is over.
    const rowUnder = (y) => {
        for (const row of data.rows) {
            const box = rowsAt.current.get(row.id)?.getBoundingClientRect();
            if (box && y >= box.top && y < box.bottom) return row;
        }
        return null;
    };

    // Dragging is for a mouse or a pen: a finger scrolls, and taps the bar
    // to its record, whose own menu moves it.
    const grab = (bar) => (e) => {
        if (!data.move || bar.fixed || e.pointerType === 'touch' || e.button !== 0 || busy) return;
        const el = e.currentTarget;
        const start = { x: e.clientX, y: e.clientY };
        let going = false;
        let onto = null;
        const moved = (ev) => {
            if (!going && Math.hypot(ev.clientX - start.x, ev.clientY - start.y) < 5) return;
            if (!going) {
                going = true;
                setPick(null);
                el.setPointerCapture(e.pointerId);
            }
            onto = rowUnder(ev.clientY);
            setHeld({ bar, dy: ev.clientY - start.y, onto: onto?.id });
        };
        const stop = (drop) => {
            el.removeEventListener('pointermove', moved);
            el.removeEventListener('pointerup', up);
            el.removeEventListener('pointercancel', off);
            removeEventListener('keydown', key);
            setHeld(null);
            if (!going) return;
            // The click that ends a drag is not one on the link.
            const still = (ev) => ev.preventDefault();
            el.addEventListener('click', still, { once: true, capture: true });
            setTimeout(() => el.removeEventListener('click', still, { capture: true }), 0);
            if (drop && onto && onto.id !== bar.row) run(bar, onto);
        };
        const up = () => stop(true);
        const off = () => stop(false);
        const key = (ev) => ev.key === 'Escape' && stop(false);
        el.addEventListener('pointermove', moved);
        el.addEventListener('pointerup', up);
        el.addEventListener('pointercancel', off);
        addEventListener('keydown', key);
    };

    // choose marks empty days, from where the pointer goes down to where it
    // comes up, and never over a booking.
    const choose = (row) => (e) => {
        if (!data.add || e.target !== e.currentTarget || e.button !== 0) return;
        const lane = e.currentTarget;
        const dayAt = (x) => Math.floor((x - lane.getBoundingClientRect().left) / w - half + (half ? 0.5 : 0));
        const first = dayAt(e.clientX);
        if (from + first < today || row.tone === 'danger') return setPick(null);
        const taken = (byRow.get(row.id) ?? []).map((b) => [num(b.from) - from, num(b.to) - from]);
        const free = (d) => !taken.some(([a, b]) => d >= a && d < b);
        if (!free(first)) return setPick(null);
        let last = first;
        const reach = (d) => { let x = first; while (x < d && x + 1 < n && free(x + 1)) x++; return x; };
        const show = () => setPick({ row: row.id, a: first, b: last });
        const moved = (ev) => { last = reach(dayAt(ev.clientX)); show(); };
        const up = () => {
            removeEventListener('pointermove', moved);
            removeEventListener('pointerup', up);
            removeEventListener('pointercancel', up);
        };
        show();
        if (e.pointerType !== 'touch') addEventListener('pointermove', moved);
        addEventListener('pointerup', up);
        addEventListener('pointercancel', up);
    };
    useEffect(() => {
        if (!pick) return undefined;
        const key = (e) => e.key === 'Escape' && setPick(null);
        addEventListener('keydown', key);
        return () => removeEventListener('keydown', key);
    }, [pick]);

    const addURL = (row) => {
        const q = new URLSearchParams({ action: data.add.action });
        const last = from + pick.b + (data.overnight ? 1 : 0);
        for (const [name, value] of Object.entries({ ...row.adds, [data.add.from]: iso(from + pick.a), [data.add.to]: iso(last) })) q.set(`action.${name}`, value);
        return `${data.path}/r/${data.add.resource}?${q}`;
    };

    const days = Array.from({ length: n }, (_, i) => from + i);
    const weekend = (d) => [0, 6].includes(at(d).getUTCDay());
    const lane = (row) => {
        const bars = (byRow.get(row.id) ?? []).map((b) => {
            const a = num(b.from) - from + half;
            const z = num(b.to) - from + half + (data.overnight ? 0 : 1);
            const left = Math.max(a, 0);
            const right = Math.min(z, n);
            if (right <= left) return null;
            const mine = held?.bar.id === b.id && held.bar.from === b.from;
            return h('a', {
                key: `${b.id}-${b.from}`, href: b.url, title: [b.label, `${month.format(at(num(b.from)))} – ${month.format(at(num(b.to)))}`, b.title].filter(Boolean).join('\n'),
                className: ['tl-b1', b.tone, a < 0 && 'cut-l', z > n && 'cut-r', mine && 'held', busy === b.id && 'busy'].filter(Boolean).join(' '),
                style: { left: left * w + 1, width: (right - left) * w - 2, transform: mine ? `translateY(${held.dy}px)` : undefined },
                draggable: false, onPointerDown: grab(b),
            }, fit(b.label, (right - left) * w - 18));
        });
        const shown = pick?.row === row.id && h('div', { key: 'pick', className: 'tl-pick', style: { left: (pick.a + half) * w + 1, width: (pick.b - pick.a + 1) * w - 2 } },
            h('a', { href: addURL(row) }, words.add(pick.b - pick.a + 1)));
        return h('div', { className: `tl-lane${data.add ? ' can' : ''}${row.tone === 'danger' ? ' shut' : ''}`, style: { width: n * w }, onPointerDown: choose(row) },
            days.map((d, i) => weekend(d) && h('i', { key: d, className: 'we', style: { left: i * w } })),
            today >= from && today < from + n && h('i', { key: 'now', className: 'now', style: { left: (today - from + half) * w - 1 } }),
            bars, shown);
    };

    let group;
    return h('div', { className: 'tl', style: { '--w': `${w}px` } },
        h('div', { className: 'tl-bar-top' },
            h('h2', null, `${month.format(at(from))} – ${month.format(at(from + n - 1))}`),
            h('button', { type: 'button', className: 'tl-b tl-sq', 'aria-label': words.back, onClick: () => go(from - 7) }, '‹'),
            h('button', { type: 'button', className: 'tl-b', onClick: () => go(today - 2) }, words.today),
            h('button', { type: 'button', className: 'tl-b tl-sq', 'aria-label': words.on, onClick: () => go(from + 7) }, '›'),
            [14, 21, 42].map((d) => h('button', { key: d, type: 'button', className: 'tl-b', 'aria-pressed': d === n, onClick: () => go(from, d) }, words.weeks(d / 7)))),
        data.legend?.length > 0 && h('ul', { className: 'tl-key' }, data.legend.map((k) => h('li', { key: k.tone }, h('i', { className: `tl-b1 ${k.tone}`, 'aria-hidden': true }), k.label))),
        data.rows.length === 0 ? h('p', null, words.empty) : h('div', { className: 'tl-scroll', ref: scroll, tabIndex: 0, role: 'group', 'aria-label': month.format(at(from)) },
            h('div', { className: 'tl-grid' },
                h('div', { className: 'tl-days' }, h('div', { className: 'tl-name' }),
                    days.map((d) => h('div', { key: d, className: `tl-day${weekend(d) ? ' we' : ''}${d === today ? ' now' : ''}` }, weekday.format(at(d)), h('b', null, at(d).getUTCDate())))),
                data.rows.map((row) => {
                    const first = row.group && row.group !== group;
                    group = row.group;
                    return h(React.Fragment, { key: row.id },
                        first && h('div', { className: 'tl-group' }, row.group),
                        h('div', { className: `tl-row${held?.onto === row.id && held.bar.row !== row.id ? ' onto' : ''}`, ref: (el) => (el ? rowsAt.current.set(row.id, el) : rowsAt.current.delete(row.id)) },
                            h('div', { className: 'tl-name' }, h('b', null, row.title), row.note && h('span', { className: `tl-note ${row.tone ?? ''}` }, row.note)),
                            lane(row)));
                }))),
        h('p', { className: `tl-say${say?.bad ? ' bad' : ''}`, role: 'status' }, say?.text));
}

// fit shortens a name to the room a bar has: the whole name, else the last
// word of it ("Jensen"), else its initials ("MJ"). The hover says it all.
function fit(label, px) {
    const room = Math.floor(px / 7);
    if (label.length <= room) return label;
    const words = label.trim().split(/\s+/);
    const last = words[words.length - 1];
    if (words.length > 1 && last.length <= room) return last;
    return words.map((x) => x[0]).join('').slice(0, Math.max(1, room));
}

register('widget', 'timeline', Timeline);
