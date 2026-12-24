// The calendar plugin's page: records by month, by week or as a list.
// It uses the panel's React (window.Admin), so it needs no build step, and
// the panel's colours, so it follows the user's theme and mode. Each record
// links to its own page; a day links to a new record on that day for a
// user who may create one.
(function () {
    'use strict';
    var Admin = window.Admin;
    if (!Admin || !Admin.register) return;
    // Admin.request and Admin.navigate came with the panel's API version 2.
    if (!(Admin.version >= 2)) {
        Admin.register('widget', 'tungsten-calendar', function () {
            return Admin.h('p', null, 'The calendar needs a newer admin panel: go get github.com/tungstengo/tungsten/admin@latest');
        });
        return;
    }
    var R = Admin.React;
    var h = Admin.h;
    var lang = String(Admin.locale || 'en');
    var tr = lang.toLowerCase().indexOf('tr') === 0;
    // Dates follow the panel's language; English ones read as in Britain,
    // with the week starting on Monday.
    var locale = tr ? 'tr-TR' : lang === 'en' ? 'en-GB' : lang;

    // The calendar's own words, in the panel's language; English for one
    // it does not have.
    var dictionaries = {
        en: { today: 'Today', previous: 'Previous', next: 'Next', month: 'Month', week: 'Week', list: 'List', view: 'View', more: function (n) { return '+' + n + ' more'; }, none: 'Nothing in this period.', loading: 'Loading…', failed: 'The calendar could not load.', retry: 'Try again', truncated: 'There are too many records; the first 1000 are shown.', add: function (d) { return 'New record on ' + d; }, addTo: 'New record:', nothing: 'Nothing on this calendar is yours to see.' },
        tr: { today: 'Bugün', previous: 'Önceki', next: 'Sonraki', month: 'Ay', week: 'Hafta', list: 'Liste', view: 'Görünüm', more: function (n) { return '+' + n + ' daha'; }, none: 'Bu dönemde kayıt yok.', loading: 'Yükleniyor…', failed: 'Takvim yüklenemedi.', retry: 'Tekrar dene', truncated: 'Çok fazla kayıt var; ilk 1000’i gösteriliyor.', add: function (d) { return d + ' için yeni kayıt'; }, addTo: 'Yeni kayıt:', nothing: 'Bu takvimde görebileceğiniz bir şey yok.' },
        de: { today: 'Heute', previous: 'Zurück', next: 'Weiter', month: 'Monat', week: 'Woche', list: 'Liste', view: 'Ansicht', more: function (n) { return '+' + n + ' weitere'; }, none: 'In diesem Zeitraum gibt es nichts.', loading: 'Wird geladen…', failed: 'Der Kalender konnte nicht geladen werden.', retry: 'Erneut versuchen', truncated: 'Es gibt zu viele Datensätze; die ersten 1000 werden angezeigt.', add: function (d) { return 'Neuer Datensatz am ' + d; }, addTo: 'Neuer Datensatz:', nothing: 'In diesem Kalender gibt es nichts, das Sie sehen dürfen.' },
        es: { today: 'Hoy', previous: 'Anterior', next: 'Siguiente', month: 'Mes', week: 'Semana', list: 'Lista', view: 'Vista', more: function (n) { return '+' + n + ' más'; }, none: 'No hay nada en este periodo.', loading: 'Cargando…', failed: 'No se pudo cargar el calendario.', retry: 'Reintentar', truncated: 'Hay demasiados registros; se muestran los primeros 1000.', add: function (d) { return 'Nuevo registro el ' + d; }, addTo: 'Nuevo registro:', nothing: 'No hay nada en este calendario que pueda ver.' },
        fr: { today: 'Aujourd’hui', previous: 'Précédent', next: 'Suivant', month: 'Mois', week: 'Semaine', list: 'Liste', view: 'Affichage', more: function (n) { return '+' + n + ' de plus'; }, none: 'Rien sur cette période.', loading: 'Chargement…', failed: 'Le calendrier n’a pas pu être chargé.', retry: 'Réessayer', truncated: 'Il y a trop d’enregistrements\u00a0; les 1000 premiers sont affichés.', add: function (d) { return 'Nouvel enregistrement le ' + d; }, addTo: 'Nouvel enregistrement\u00a0:', nothing: 'Rien dans ce calendrier ne vous est visible.' },
        pt: { today: 'Hoje', previous: 'Anterior', next: 'Próximo', month: 'Mês', week: 'Semana', list: 'Lista', view: 'Visualização', more: function (n) { return '+' + n + ' mais'; }, none: 'Nada neste período.', loading: 'Carregando…', failed: 'Não foi possível carregar o calendário.', retry: 'Tentar novamente', truncated: 'Há registros demais; os primeiros 1000 são exibidos.', add: function (d) { return 'Novo registro em ' + d; }, addTo: 'Novo registro:', nothing: 'Não há nada neste calendário que você possa ver.' },
        ar: { today: 'اليوم', previous: 'السابق', next: 'التالي', month: 'شهر', week: 'أسبوع', list: 'قائمة', view: 'العرض', more: function (n) { return '+' + n + ' أخرى'; }, none: 'لا شيء في هذه الفترة.', loading: 'جارٍ التحميل…', failed: 'تعذّر تحميل التقويم.', retry: 'إعادة المحاولة', truncated: 'السجلات كثيرة جدًا؛ تُعرض أول 1000 منها.', add: function (d) { return 'سجل جديد في ' + d; }, addTo: 'سجل جديد:', nothing: 'لا يوجد في هذا التقويم ما يمكنك رؤيته.' },
    };
    var words = dictionaries[lang.toLowerCase().split('-')[0]] || dictionaries.en;

    var rtlPage = document.documentElement.dir === 'rtl';
    // rtlText tells a text whose first letter is Arabic or Hebrew.
    var rtlText = function (s) { var m = /[A-Za-z\u00c0-\u024f\u0370-\u03ff\u0400-\u04ff]|[\u0590-\u08ff\ufb1d-\ufdff\ufe70-\ufeff]/.exec(String(s)); return !!m && !/[A-Za-z\u00c0-\u024f\u0370-\u03ff\u0400-\u04ff]/.test(m[0]); };

    // Days are local calendar days, written 2006-01-02.
    var pad = function (n) { return (n < 10 ? '0' : '') + n; };
    var iso = function (d) { return d.getFullYear() + '-' + pad(d.getMonth() + 1) + '-' + pad(d.getDate()); };
    var fromISO = function (s) { var p = s.split('-'); return new Date(+p[0], +p[1] - 1, +p[2]); };
    var addDays = function (d, n) { return new Date(d.getFullYear(), d.getMonth(), d.getDate() + n); };
    // The week starts on Monday, as in Turkey and most of Europe, except
    // where the browser's own locale says Sunday (en-US).
    var firstDay = (function () {
        try {
            var info = new Intl.Locale(navigator.language).weekInfo || new Intl.Locale(navigator.language).getWeekInfo();
            if (!tr && info && info.firstDay === 7) return 0;
        } catch (e) { /* older browsers: Monday */ }
        return 1;
    })();
    var startOfWeek = function (d) { return addDays(d, -((d.getDay() - firstDay + 7) % 7)); };

    // An event's first and last day; a time is on its local day.
    var dayOf = function (s) { return s.length === 10 ? s : iso(new Date(s)); };
    var timeOf = function (s) { return s.length === 10 ? '' : new Date(s).toLocaleTimeString(locale, { hour: '2-digit', minute: '2-digit' }); };

    var tones = {
        accent: ['var(--color-accent-soft)', 'var(--color-accent)'],
        positive: ['var(--color-positive-soft)', 'var(--color-positive)'],
        warning: ['var(--color-warning-soft)', 'var(--color-warning)'],
        danger: ['var(--color-danger-soft)', 'var(--color-danger)'],
        neutral: ['var(--color-surface-sunken)', 'var(--color-ink-muted)'],
    };

    var css = {
        bar: { display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '8px', marginBottom: '12px' },
        title: { fontSize: '1.0625rem', fontWeight: 600, margin: '0 auto 0 8px', textTransform: 'capitalize' },
        button: { height: '34px', padding: '0 12px', borderRadius: '6px', border: '1px solid var(--color-line-strong)', background: 'var(--color-surface)', color: 'var(--color-ink)', font: 'inherit', fontSize: '0.875rem', fontWeight: 500, cursor: 'pointer' },
        group: { display: 'inline-flex', border: '1px solid var(--color-line-strong)', borderRadius: '6px', overflow: 'hidden' },
        seg: function (on) { return { height: '32px', padding: '0 12px', border: 0, background: on ? 'var(--color-ink)' : 'var(--color-surface)', color: on ? 'var(--color-canvas)' : 'var(--color-ink)', font: 'inherit', fontSize: '0.875rem', fontWeight: 500, cursor: 'pointer' }; },
        table: { width: '100%', borderCollapse: 'collapse', tableLayout: 'fixed' },
        th: { padding: '6px 8px', fontSize: '0.75rem', fontWeight: 600, color: 'var(--color-ink-muted)', textAlign: 'start', borderBottom: '1px solid var(--color-line)' },
        cell: function (out, today) { return { verticalAlign: 'top', height: '7.5rem', padding: '4px', border: '1px solid var(--color-line)', background: out ? 'var(--color-surface-sunken)' : 'var(--color-surface)', boxShadow: today ? 'inset 0 2px 0 var(--color-accent)' : 'none' }; },
        dayHead: { display: 'flex', alignItems: 'center', justifyContent: 'space-between', marginBottom: '2px' },
        num: function (today, out) { return { fontSize: '0.8125rem', fontWeight: today ? 700 : 500, color: today ? 'var(--color-accent)' : out ? 'var(--color-ink-faint)' : 'var(--color-ink)' }; },
        add: { width: '24px', height: '24px', lineHeight: '22px', padding: 0, border: '1px solid transparent', borderRadius: '4px', background: 'transparent', color: 'var(--color-ink-muted)', cursor: 'pointer', fontSize: '1rem' },
        // A chip reads in its title's direction, so a long title loses its
        // end, not its start; its marks follow the page's: the bar on the
        // side the event starts, square edges where it goes on.
        chip: function (tone, open, close) { var t = tones[tone] || tones.accent; var start = rtlPage ? 'Right' : 'Left', end = rtlPage ? 'Left' : 'Right'; var style = { display: 'block', margin: '2px 0', padding: '2px 6px', fontSize: '0.75rem', lineHeight: '20px', background: t[0], color: t[1], whiteSpace: 'nowrap', overflow: 'hidden', textOverflow: 'ellipsis', textDecoration: 'none', fontWeight: 500 }; style['border' + start] = open ? '3px solid ' + t[1] : '3px solid transparent'; style['borderTop' + start + 'Radius'] = style['borderBottom' + start + 'Radius'] = open ? '4px' : 0; style['borderTop' + end + 'Radius'] = style['borderBottom' + end + 'Radius'] = close ? '4px' : 0; return style; },
        more: { display: 'block', padding: '0 6px', font: 'inherit', fontSize: '0.75rem', lineHeight: '24px', color: 'var(--color-ink-muted)', background: 'none', border: 0, cursor: 'pointer' },
        note: { padding: '24px', textAlign: 'center', color: 'var(--color-ink-muted)' },
        warn: { margin: '0 0 8px', fontSize: '0.8125rem', color: 'var(--color-warning)' },
        agendaDay: { padding: '10px 0', borderTop: '1px solid var(--color-line)' },
        agendaHead: { fontSize: '0.8125rem', fontWeight: 600, color: 'var(--color-ink-muted)', marginBottom: '4px', textTransform: 'capitalize' },
        menu: { position: 'absolute', zIndex: 5, marginTop: '2px', minWidth: '12rem', padding: '4px 0', listStyle: 'none', background: 'var(--color-surface)', border: '1px solid var(--color-line-strong)', borderRadius: '6px', boxShadow: '0 8px 24px -8px rgb(0 0 0 / 0.3)' },
        menuItem: { display: 'block', width: '100%', padding: '6px 12px', textAlign: 'start', border: 0, background: 'none', color: 'var(--color-ink)', font: 'inherit', fontSize: '0.875rem', cursor: 'pointer' },
    };

    // go follows a link inside the panel without reloading it; a click with
    // a modifier key opens it the browser's way.
    var go = function (url) {
        return function (e) {
            if (e.button !== 0 || e.metaKey || e.ctrlKey || e.shiftKey || e.altKey) return;
            e.preventDefault();
            Admin.navigate(url);
        };
    };

    function Chip(props) {
        var e = props.event;
        var time = props.showTime ? timeOf(e.start) : '';
        return h('a', {
            href: e.url,
            onClick: go(e.url),
            title: e.title,
            style: css.chip(e.tone, props.open, props.close),
            'data-event': e.source + ':' + e.id,
            dir: rtlText(e.title) ? 'rtl' : 'ltr',
        }, time && h('bdi', null, time), time ? ' ' : '', props.open ? e.title : '↳ ' + e.title);
    }

    // AddButton opens a new record on day, of the one source that may be
    // created, or offers a choice of them.
    function AddButton(props) {
        var creatable = props.sources.filter(function (s) { return s.create; });
        var st = R.useState(false), open = st[0], setOpen = st[1];
        if (creatable.length === 0) return null;
        var label = words.add(props.label);
        var url = function (s) { return s.create + '?' + encodeURIComponent(s.start) + '=' + props.day; };
        if (creatable.length === 1) {
            return h('a', { href: url(creatable[0]), onClick: go(url(creatable[0])), 'aria-label': label, title: label, style: Object.assign({}, css.add, { display: 'inline-block', textAlign: 'center', textDecoration: 'none' }) }, '+');
        }
        return h('span', { style: { position: 'relative' } },
            h('button', { type: 'button', 'aria-label': label, title: label, 'aria-expanded': open, onClick: function () { setOpen(!open); }, onKeyDown: function (e) { if (e.key === 'Escape') setOpen(false); }, style: css.add }, '+'),
            open && h('ul', { style: Object.assign({}, css.menu, { insetInlineEnd: 0 }), role: 'menu', 'aria-label': words.addTo },
                creatable.map(function (s) {
                    return h('li', { key: s.slug, role: 'none' },
                        h('a', { role: 'menuitem', href: url(s), onClick: go(url(s)), style: Object.assign({}, css.menuItem, { textDecoration: 'none' }) }, s.label));
                })));
    }

    // onScreen are the events with a day from "from" up to, not including,
    // "to": the server, which does not know this browser's time zone, sends
    // those of a day more on each side.
    function onScreen(events, from, to) {
        return events.filter(function (e) {
            var first = dayOf(e.start), last = e.end ? dayOf(e.end) : first;
            return first < to && (last < first ? first : last) >= from;
        });
    }

    // byDay files each event under every day from its first to its last.
    function byDay(events, from, to) {
        var out = {};
        events.forEach(function (e) {
            var first = dayOf(e.start), last = e.end ? dayOf(e.end) : first;
            if (last < first) last = first;
            for (var d = fromISO(first > from ? first : from); iso(d) <= last && iso(d) < to; d = addDays(d, 1)) {
                var key = iso(d);
                (out[key] = out[key] || []).push({ event: e, open: key === first, close: key === last });
            }
        });
        // On each day, what starts that day first, then what goes on.
        Object.keys(out).forEach(function (key) {
            out[key].sort(function (a, b) { return (b.open ? 1 : 0) - (a.open ? 1 : 0); });
        });
        return out;
    }

    function Grid(props) {
        var days = props.days, perRow = 7, rows = [];
        var today = iso(new Date());
        var limit = props.limit;
        for (var i = 0; i < days.length; i += perRow) rows.push(days.slice(i, i + perRow));
        var weekday = new Intl.DateTimeFormat(locale, { weekday: 'short' });
        var long = new Intl.DateTimeFormat(locale, { weekday: 'long', day: 'numeric', month: 'long' });
        return h('table', { style: css.table, 'aria-label': props.label },
            h('thead', null, h('tr', null, rows[0].map(function (d) {
                return h('th', { key: iso(d), scope: 'col', style: css.th }, weekday.format(d));
            }))),
            h('tbody', null, rows.map(function (row, r) {
                return h('tr', { key: r }, row.map(function (d) {
                    var key = iso(d), items = props.byDay[key] || [];
                    var out = props.month !== undefined && d.getMonth() !== props.month;
                    var shown = limit ? items.slice(0, limit) : items;
                    return h('td', { key: key, style: Object.assign(css.cell(out, key === today), props.tall ? { height: '16rem' } : {}), 'aria-label': long.format(d) + (items.length ? ', ' + items.length : '') },
                        h('div', { style: css.dayHead },
                            h('span', { style: css.num(key === today, out), 'aria-current': key === today ? 'date' : undefined }, d.getDate()),
                            h(AddButton, { sources: props.sources, day: key, label: long.format(d) })),
                        shown.map(function (it) {
                            return h(Chip, { key: it.event.source + it.event.id, event: it.event, open: it.open, close: it.close, showTime: it.open });
                        }),
                        items.length > shown.length && h('button', { type: 'button', style: css.more, onClick: function () { props.onDay(d); } }, words.more(items.length - shown.length)));
                }));
            })));
    }

    // Agenda lists each record once, under the first of its days on
    // screen, with the days it spans.
    function Agenda(props) {
        var filed = {};
        props.events.forEach(function (e) {
            var first = dayOf(e.start);
            var key = first > props.from ? first : props.from;
            (filed[key] = filed[key] || []).push(e);
        });
        var keys = Object.keys(filed).sort();
        if (keys.length === 0) return h('p', { style: css.note }, words.none);
        var fmt = new Intl.DateTimeFormat(locale, { weekday: 'long', day: 'numeric', month: 'long' });
        var short = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' });
        return h('div', null, keys.map(function (key) {
            return h('section', { key: key, style: css.agendaDay, 'aria-label': fmt.format(fromISO(key)) },
                h('h3', { style: css.agendaHead }, fmt.format(fromISO(key))),
                filed[key].map(function (e) {
                    var first = dayOf(e.start), last = e.end ? dayOf(e.end) : first;
                    var span = last > first ? short.format(fromISO(first)) + ' – ' + short.format(fromISO(last)) : timeOf(e.start);
                    return h('div', { key: e.source + e.id, style: { display: 'flex', alignItems: 'center', gap: '8px' } },
                        h('div', { style: { flex: '1 1 auto', minWidth: 0 } }, h(Chip, { event: e, open: true, close: true, showTime: false })),
                        span && h('span', { style: { flex: 'none', fontSize: '0.75rem', color: 'var(--color-ink-muted)' } }, span));
                }));
        }));
    }

    var stored = function () { try { return localStorage.getItem('tungsten.calendar.view'); } catch (e) { return null; } };

    function Calendar(props) {
        var setup = props.data || {};
        var sources = setup.sources || [];
        var narrow = window.matchMedia && window.matchMedia('(max-width: 40rem)').matches;
        var sv = R.useState(stored() || (narrow ? 'list' : 'month')), view = sv[0], setView = sv[1];
        var sa = R.useState(function () { return new Date(); }), anchor = sa[0], setAnchor = sa[1];
        var sd = R.useState({ loading: true }), state = sd[0], setState = sd[1];
        var sr = R.useState(0), tries = sr[0], setTries = sr[1];

        // The days on screen: the weeks of the month, one week, or the
        // month for the list.
        var span = R.useMemo(function () {
            if (view === 'week') { var w = startOfWeek(anchor); return { from: w, to: addDays(w, 7) }; }
            var first = new Date(anchor.getFullYear(), anchor.getMonth(), 1);
            var next = new Date(anchor.getFullYear(), anchor.getMonth() + 1, 1);
            if (view === 'list') return { from: first, to: next };
            var start = startOfWeek(first);
            return { from: start, to: addDays(start, 42) };
        }, [view, anchor]);
        var from = iso(span.from), to = iso(span.to);

        R.useEffect(function () {
            var live = true;
            setState(function (s) { return { loading: true, events: s.events }; });
            Admin.request('GET', setup.events + '?from=' + from + '&to=' + to).then(
                function (res) { if (live) setState({ events: onScreen(res.events || [], from, to), truncated: !!res.truncated }); },
                function (err) { if (live) setState({ error: (err && err.message) || words.failed }); });
            return function () { live = false; };
        }, [setup.events, from, to, tries]);

        var pick = function (v) { setView(v); try { localStorage.setItem('tungsten.calendar.view', v); } catch (e) { /* private mode */ } };
        var move = function (n) {
            if (view === 'week') setAnchor(addDays(anchor, 7 * n));
            else setAnchor(new Date(anchor.getFullYear(), anchor.getMonth() + n, 1));
        };
        var title = view === 'week'
            ? new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' }).format(span.from) + ' – ' + new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short', year: 'numeric' }).format(addDays(span.to, -1))
            : new Intl.DateTimeFormat(locale, { month: 'long', year: 'numeric' }).format(anchor);

        if (sources.length === 0) return h('p', { style: css.note }, words.nothing);

        var days = [];
        for (var d = span.from; d < span.to; d = addDays(d, 1)) days.push(d);
        var filed = byDay(state.events || [], from, to);

        var body;
        if (state.error) {
            body = h('div', { style: css.note, role: 'alert' }, h('p', null, state.error),
                h('button', { type: 'button', style: Object.assign({}, css.button, { marginTop: '8px' }), onClick: function () { setTries(tries + 1); } }, words.retry));
        } else if (!state.events) {
            body = h('p', { style: css.note, 'aria-busy': 'true' }, words.loading);
        } else if (view === 'list') {
            body = h(Agenda, { events: state.events, from: from });
        } else {
            body = h('div', { style: { overflowX: 'auto' } }, h(Grid, {
                days: days, byDay: filed, sources: sources, label: title,
                month: view === 'month' ? anchor.getMonth() : undefined,
                limit: view === 'month' ? 3 : 0, tall: view === 'week',
                onDay: function (day) { setAnchor(day); pick('week'); },
            }));
        }

        return h('div', { 'aria-busy': state.loading ? 'true' : undefined },
            h('div', { style: css.bar },
                h('button', { type: 'button', style: css.button, onClick: function () { setAnchor(new Date()); } }, words.today),
                h('button', { type: 'button', style: css.button, onClick: function () { move(-1); }, 'aria-label': words.previous }, '‹'),
                h('button', { type: 'button', style: css.button, onClick: function () { move(1); }, 'aria-label': words.next }, '›'),
                h('h2', { style: css.title, 'aria-live': 'polite' }, title),
                h('div', { style: css.group, role: 'group', 'aria-label': words.view },
                    [['month', words.month], ['week', words.week], ['list', words.list]].map(function (v) {
                        return h('button', { key: v[0], type: 'button', 'aria-pressed': view === v[0], style: css.seg(view === v[0]), onClick: function () { pick(v[0]); } }, v[1]);
                    }))),
            state.truncated && h('p', { style: css.warn, role: 'status' }, words.truncated),
            body);
    }

    Admin.register('widget', 'tungsten-calendar', Calendar);
})();
