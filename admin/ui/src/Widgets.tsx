// Dashboard widgets: headline numbers and charts, drawn as plain SVG. One
// series is drawn in the accent hue; several take the series colours in a
// fixed order, with a legend. Hairline recessive axes, values in text
// colours, and a hover readout on every chart.

import { useQuery } from '@tanstack/react-query';
import { ArrowDownRight, ArrowUpRight } from 'lucide-react';
import { useId, useMemo, useRef, useState } from 'react';

import { fetchWidgets, type ChartData, type StatData, type WidgetData } from './api';
import { Boundary, useExtension } from './extensions';
import { locale, t } from './i18n';
import { formatMoney, minorDigits } from './money';
import { niceTicks } from './ticks';

const full = new Intl.NumberFormat(locale);
const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 });
const day = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' });

const cents = (n: number) => full.format(Math.round(n * 100) / 100);

// format writes numbers to the cent under 10,000 and compact past it.
const format = (n: number) => (Math.abs(n) < 10_000 ? cents(n) : compact.format(n));

// axisFormatterFor writes y-axis ticks: whole amounts ("€600", "€15K"),
// since a tick needs no cents.
function axisFormatterFor(currency?: string): (n: number) => string {
    if (!currency) return format;
    const digits = minorDigits(currency);
    const whole = new Intl.NumberFormat(locale, { style: 'currency', currency, maximumFractionDigits: 0 });
    const short = new Intl.NumberFormat(locale, { style: 'currency', currency, notation: 'compact', maximumFractionDigits: 1 });
    return (n) => (Math.abs(n / 10 ** digits) < 10_000 ? whole.format(n / 10 ** digits) : short.format(n / 10 ** digits));
}

// leftFor is the room the y-axis labels need, at about 6.5px a character.
const leftFor = (ticks: number[], axis: (n: number) => string) => Math.max(40, Math.ceil(Math.max(...ticks.map((v) => axis(v).length)) * 6.5) + 12);

// formatterFor is format, or for a widget in a currency the same for its
// amounts: minor units in, "€1,234.56" or "€12K" out.
function formatterFor(currency?: string): (n: number) => string {
    if (!currency) return format;
    const digits = minorDigits(currency);
    const short = new Intl.NumberFormat(locale, { style: 'currency', currency, notation: 'compact', maximumFractionDigits: 1 });
    return (n) => (Math.abs(n / 10 ** digits) < 10_000 ? formatMoney(n, currency) : short.format(n / 10 ** digits));
}
// A YYYY-MM-DD label reads as a short date; anything else as it is.
const labelText = (s: string) => (/^\d{4}-\d{2}-\d{2}$/.test(s) ? day.format(new Date(`${s}T00:00:00`)) : s);

export function Widgets({ path }: { path: string }) {
    const widgets = useQuery({ queryKey: ['dashboard', 'widgets'], queryFn: () => fetchWidgets(path) });
    if (widgets.isError) return <PartFailed onRetry={() => widgets.refetch()} />;
    return <WidgetGrid widgets={widgets.data?.widgets ?? []} className="mb-8" />;
}

// PartFailed stands where the numbers would be when they did not load, so
// that their absence does not pass for "nothing to show".
export function PartFailed({ onRetry }: { onRetry: () => void }) {
    return (
        <p role="alert" className="mb-8 flex flex-wrap items-center gap-3 rounded-lg border border-line bg-surface px-5 py-4 text-sm text-ink-muted">
            {t.blockFailed}
            <button type="button" onClick={onRetry} className="h-8 rounded-md border border-line-strong bg-surface px-3 font-medium text-ink hover:bg-surface-sunken">
                {t.retry}
            </button>
        </p>
    );
}

// WidgetGrid lays out stats in a row of tiles, then charts below them. One
// whose data failed keeps its place and says so: a number that went missing
// without a word looks like one the page never had.
export function WidgetGrid({ widgets, className = '' }: { widgets: WidgetData[]; className?: string }) {
    if (widgets.length === 0) return null;

    const stats = widgets.filter((w) => w.type === 'stat');
    const charts = widgets.filter((w) => w.type !== 'stat');
    return (
        <div className={`flex flex-col gap-5 ${className}`}>
            {stats.length > 0 && (
                <div className="grid gap-4 [grid-template-columns:repeat(auto-fit,minmax(13rem,1fr))]">
                    {stats.map((w, i) => (w.failed ? <FailedTile key={i} widget={w} /> : <StatTile key={i} widget={w} data={w.data as StatData} />))}
                </div>
            )}
            {charts.length > 0 && (
                <div className="grid grid-cols-1 gap-5 lg:grid-cols-2">
                    {charts.map((w, i) => (
                        // min-w-0 keeps a wide widget, such as an app's own
                        // component, inside its card: it scrolls there
                        // instead of pushing the page past a phone's screen.
                        <section key={i} className={`adm-card min-w-0 rounded-xl border border-line bg-surface shadow-card p-5 ${w.half ? '' : 'lg:col-span-2'}`}>
                            {w.label && <h2 className="text-[15px] font-semibold tracking-tight">{w.label}</h2>}
                            {w.description && <p className="mt-0.5 text-sm text-ink-muted">{w.description}</p>}
                            {/* A chart fits its width; an app's own component may not, and scrolls. */}
                            <div className={`mt-4 ${w.type === 'custom' ? 'overflow-x-auto' : ''}`}>
                                {w.failed ? <p className="text-sm text-ink-muted">{t.blockFailed}</p> : w.type === 'custom' ? <CustomWidget widget={w} /> : w.type === 'line' ? <LineChart data={w.data as ChartData} label={w.label} currency={w.currency} /> : <BarChart data={w.data as ChartData} label={w.label} currency={w.currency} />}
                            </div>
                        </section>
                    ))}
                </div>
            )}
        </div>
    );
}

// CustomWidget draws a widget with the app's registered component, given
// the widget's data; it says so when the component is missing or fails.
function CustomWidget({ widget }: { widget: WidgetData }) {
    const Custom = useExtension<{ data: unknown; widget: WidgetData }>('widget', widget.component);
    const missing = <p className="py-6 text-sm text-ink-muted">{t.blockFailed}</p>;
    if (!Custom) return missing;
    return (
        <Boundary name={widget.component!} fallback={missing}>
            <Custom data={widget.data} widget={widget} />
        </Boundary>
    );
}

function FailedTile({ widget }: { widget: WidgetData }) {
    return (
        <section className="adm-card rounded-xl border border-line bg-surface shadow-card p-5">
            <h2 className="text-sm text-ink-muted">{widget.label}</h2>
            <p className="mt-2 text-sm">{t.blockFailed}</p>
        </section>
    );
}

function StatTile({ widget, data }: { widget: WidgetData; data: StatData }) {
    const delta = data.delta;
    // A hint of its own stands beside the change, and the description under
    // them; the caption of a ready-made count makes way for a description.
    const beside = data.hint ?? widget.description ?? (delta !== undefined && widget.past_30 ? t.vsPrevious30 : undefined);
    const good = delta !== undefined && (widget.down_is_good ? delta <= 0 : delta >= 0);
    return (
        <section className="adm-card rounded-xl border border-line bg-surface shadow-card p-5">
            <h2 className="text-sm text-ink-muted">{widget.label}</h2>
            <div className="mt-1.5 flex items-end justify-between gap-3">
                <p className="text-[28px] leading-none font-semibold tracking-tight tabular-nums">{formatterFor(widget.currency)(data.value)}</p>
                {data.trend && data.trend.length > 1 && <Sparkline values={data.trend} />}
            </div>
            {(delta !== undefined || beside) && (
                <p className="mt-3 flex items-start gap-1.5 text-[13px] text-ink-muted">
                    {delta !== undefined && (
                        <span className={`inline-flex items-center gap-0.5 font-medium tabular-nums ${good ? 'text-positive' : 'text-danger'}`}>
                            {delta >= 0 ? <ArrowUpRight className="size-3.5" /> : <ArrowDownRight className="size-3.5" />}
                            <bdi>{`${delta >= 0 ? '+' : '−'}${full.format(Math.round(Math.abs(delta)))}%`}</bdi>
                        </span>
                    )}
                    <span className="min-w-0 wrap-anywhere">{beside}</span>
                </p>
            )}
            {data.hint && widget.description && <p className="mt-1 text-[13px] text-ink-muted">{widget.description}</p>}
        </section>
    );
}

// Sparkline: the trend in a de-emphasised ink, the latest point in accent.
function Sparkline({ values }: { values: number[] }) {
    const w = 88, h = 28, pad = 3;
    const max = Math.max(...values, 1);
    const x = (i: number) => pad + (i * (w - pad * 2)) / (values.length - 1);
    const y = (v: number) => h - pad - (v / max) * (h - pad * 2);
    const d = values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('');
    const last = values.length - 1;
    return (
        <svg width={w} height={h} aria-hidden="true" className="shrink-0 overflow-visible">
            <path d={d} fill="none" stroke="var(--color-ink-faint)" strokeWidth={1.5} strokeLinejoin="round" strokeLinecap="round" />
            <circle cx={x(last)} cy={y(values[last])} r={3} fill="var(--color-accent)" stroke="var(--color-surface)" strokeWidth={2} />
        </svg>
    );
}

const H = 220, LEFT = 40, BOTTOM = 24, TOP = 8;

function useWidth() {
    const ref = useRef<HTMLDivElement>(null);
    const [width, setWidth] = useState(600);
    const observer = useMemo(() => (typeof ResizeObserver === 'undefined' ? null : new ResizeObserver(([e]) => setWidth(e.contentRect.width))), []);
    const attach = (el: HTMLDivElement | null) => {
        if (ref.current) observer?.unobserve(ref.current);
        ref.current = el;
        if (el) {
            observer?.observe(el);
            setWidth(el.clientWidth || 600);
        }
    };
    return [attach, width] as const;
}

function Frame({ ticks, width, scaleY, fmt = format, left = LEFT }: { ticks: number[]; width: number; scaleY: (v: number) => number; fmt?: (n: number) => string; left?: number }) {
    return (
        <g>
            {ticks.map((v) => (
                <g key={v}>
                    <line x1={left} x2={width} y1={scaleY(v)} y2={scaleY(v)} stroke={v === 0 ? 'var(--color-line-strong)' : 'var(--color-line)'} strokeWidth={1} strokeDasharray={v === 0 ? undefined : '2 4'} />
                    <text x={left - 8} y={scaleY(v)} dy="0.32em" textAnchor="end" className="fill-ink-faint text-[11px] tabular-nums">{fmt(v)}</text>
                </g>
            ))}
        </g>
    );
}

// Run is one series as drawn: its name, values and colour.
interface Run {
    name: string;
    values: number[];
    color: string;
}

// runsOf is the chart's series: those it names, in the series colours, or
// its one run of values in the accent.
export function runsOf(data: ChartData, label: string): Run[] {
    if (data.series && data.series.length > 0) {
        return data.series.slice(0, 6).map((s, i) => ({ name: s.name, values: s.values, color: `var(--color-series-${i + 1})` }));
    }
    return [{ name: label, values: data.values ?? [], color: 'var(--color-accent)' }];
}

// Legend names the series, each beside its mark; one series needs none.
function Legend({ runs, mark }: { runs: Run[]; mark: 'line' | 'bar' }) {
    if (runs.length < 2) return null;
    return (
        <ul className="mb-3 flex flex-wrap gap-x-4 gap-y-1 text-[13px] text-ink-muted">
            {runs.map((r) => (
                <li key={r.name} className="flex items-center gap-1.5">
                    <span aria-hidden="true" className={mark === 'line' ? 'h-0.5 w-3.5 rounded-full' : 'size-2.5 rounded-[3px]'} style={{ background: r.color }} />
                    {r.name}
                </li>
            ))}
        </ul>
    );
}

// Tooltip reads out a label's values: the value alone for one series, each
// series' name, mark and value for several.
// One value stands above its point; several, a taller box, stand beside the
// hovered label inside the plot, on the side with more room.
function Tooltip({ x, y, width, title, runs, at, fmt = (n: number) => full.format(n) }: { x: number; y: number; width: number; title: string; runs: Run[]; at: number; fmt?: (n: number) => string }) {
    const one = runs.length === 1;
    const place = one
        ? { className: '-translate-x-1/2 -translate-y-full', style: { left: Math.min(Math.max(x, 80), width - 80), top: y - 10 } }
        : x > width / 2
          ? { className: '-translate-x-full', style: { left: x - 12, top: TOP } }
          : { className: '', style: { left: x + 12, top: TOP } };
    return (
        <div
            className={`pointer-events-none absolute z-10 rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs shadow-pop ${place.className}`}
            style={place.style}
        >
            <p className="text-ink-muted">{title}</p>
            {runs.length === 1 ? (
                <p className="font-semibold tabular-nums text-ink">{fmt(runs[0].values[at])}</p>
            ) : (
                <dl className="mt-0.5 grid grid-cols-[auto_auto] gap-x-3 gap-y-0.5">
                    {runs.map((r) => (
                        <div key={r.name} className="contents">
                            <dt className="flex items-center gap-1.5 whitespace-nowrap text-ink-muted">
                                <span aria-hidden="true" className="size-2 rounded-full" style={{ background: r.color }} />
                                {r.name}
                            </dt>
                            <dd className="text-end font-semibold tabular-nums text-ink">{fmt(r.values[at])}</dd>
                        </div>
                    ))}
                </dl>
            )}
        </div>
    );
}

// DataTable is the chart's values as text, for screen readers: exact, and
// a money value in its currency, not in minor units.
function DataTable({ labels, runs, label, currency }: { labels: string[]; runs: Run[]; label: string; currency?: string }) {
    const text = (v: number) => (currency ? formatMoney(v, currency) : cents(v));
    return (
        <table className="adm-table sr-only">
            <caption>{label}</caption>
            {runs.length > 1 && (
                <thead>
                    <tr><td />{runs.map((r) => <th key={r.name} scope="col">{r.name}</th>)}</tr>
                </thead>
            )}
            <tbody>
                {labels.map((l, i) => <tr key={i}><th scope="row">{labelText(l)}</th>{runs.map((r) => <td key={r.name}>{text(r.values[i])}</td>)}</tr>)}
            </tbody>
        </table>
    );
}

const highest = (runs: Run[]) => Math.max(0, ...runs.flatMap((r) => r.values));
// whole says every value is a whole number, as counts are.
const whole = (runs: Run[]) => runs.every((r) => r.values.every(Number.isInteger));

export function LineChart({ data, label, currency }: { data: ChartData; label: string; currency?: string }) {
    const fmt = formatterFor(currency);
    const [attach, width] = useWidth();
    const [hover, setHover] = useState<number>();
    const gradient = useId();
    const runs = runsOf(data, label);
    const n = data.labels.length;
    const ticks = niceTicks(highest(runs), whole(runs));
    const top = ticks[ticks.length - 1] || 1;
    const axis = axisFormatterFor(currency);
    const LEFT = leftFor(ticks, axis);
    const x = (i: number) => LEFT + 8 + (n <= 1 ? 0 : (i * (width - LEFT - 16)) / (n - 1));
    const y = (v: number) => TOP + (H - TOP - BOTTOM) * (1 - v / top);
    const lineOf = (values: number[]) => values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('');
    // Only one series is filled below: fills of several would cover each other.
    const area = runs.length === 1 && n > 0 ? `${lineOf(runs[0].values)}L${x(n - 1).toFixed(1)},${y(0)}L${x(0).toFixed(1)},${y(0)}Z` : '';
    // About six date labels fit; the first and the last always show. The
    // last stands right-aligned, so a label less than a step before it
    // would run into it, the longer in languages that write "21 de dez.".
    const every = Math.max(1, Math.ceil(n / Math.max(2, Math.floor(width / 90))));
    const shows = (i: number) => i === n - 1 || (i % every === 0 && (i === 0 || n - 1 - i >= every));

    const onMove = (e: React.MouseEvent<SVGRectElement>) => {
        const box = e.currentTarget.getBoundingClientRect();
        const i = Math.round(((e.clientX - box.left - 8) / (box.width - 16)) * (n - 1));
        setHover(Math.min(n - 1, Math.max(0, i)));
    };

    return (
        <div>
            <Legend runs={runs} mark="line" />
            <div ref={attach} className="relative">
                <svg width="100%" height={H} role="img" aria-label={label} direction="ltr">
                    <defs>
                        <linearGradient id={gradient} x1="0" x2="0" y1="0" y2="1">
                            <stop offset="0" stopColor="var(--color-accent)" stopOpacity={0.14} />
                            <stop offset="1" stopColor="var(--color-accent)" stopOpacity={0.02} />
                        </linearGradient>
                    </defs>
                    <Frame fmt={axis} left={LEFT} ticks={ticks} width={width} scaleY={y} />
                    {data.labels.map((l, i) =>
                        shows(i) ? (
                            <text key={i} x={x(i)} y={H - 6} textAnchor={i === 0 ? 'start' : i === n - 1 ? 'end' : 'middle'} className="fill-ink-faint text-[11px]">
                                {labelText(l)}
                            </text>
                        ) : null,
                    )}
                    {area && <path d={area} fill={`url(#${gradient})`} />}
                    {runs.map((r) => (
                        <path key={r.name} d={lineOf(r.values)} fill="none" stroke={r.color} strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                    ))}
                    {hover !== undefined && (
                        <g>
                            <line x1={x(hover)} x2={x(hover)} y1={TOP} y2={H - BOTTOM} stroke="var(--color-line-strong)" strokeWidth={1} />
                            {runs.map((r) => (
                                <circle key={r.name} cx={x(hover)} cy={y(r.values[hover])} r={4.5} fill={r.color} stroke="var(--color-surface)" strokeWidth={2} />
                            ))}
                        </g>
                    )}
                    <rect x={LEFT} y={0} width={Math.max(0, width - LEFT)} height={H - BOTTOM} fill="transparent" onMouseMove={onMove} onMouseLeave={() => setHover(undefined)} />
                </svg>
                {hover !== undefined && (
                    <Tooltip fmt={fmt} x={x(hover)} y={Math.min(...runs.map((r) => y(r.values[hover])))} width={width} title={labelText(data.labels[hover])} runs={runs} at={hover} />
                )}
            </div>
            <DataTable labels={data.labels} runs={runs} label={label} currency={currency} />
        </div>
    );
}

export function BarChart({ data, label, currency }: { data: ChartData; label: string; currency?: string }) {
    const fmt = formatterFor(currency);
    const [attach, width] = useWidth();
    const [hover, setHover] = useState<number>();
    const runs = runsOf(data, label);
    const n = data.labels.length;
    const ticks = niceTicks(highest(runs), whole(runs));
    const top = ticks[ticks.length - 1] || 1;
    const axis = axisFormatterFor(currency);
    const LEFT = leftFor(ticks, axis);
    const y = (v: number) => TOP + (H - TOP - BOTTOM) * (1 - v / top);
    const band = (width - LEFT - 8) / Math.max(n, 1);
    // A label's columns stand side by side, 2px apart, in at most 70% of
    // its band; one column alone is as before.
    const k = runs.length, gap = k > 1 ? 2 : 0;
    const bar = k === 1 ? Math.min(18, band * 0.5) : Math.max(2, Math.min(14, (band * 0.7 - gap * (k - 1)) / k));
    const group = bar * k + gap * (k - 1);
    const cx = (i: number) => LEFT + 8 + band * i + band / 2;
    const r = 4;
    // Names (cities, categories) that do not fit across their band are all
    // written aslant below it, none left out; dates and long runs are
    // thinned as on a line, about one in 48px, with the hovered one shown.
    const texts = data.labels.map(labelText);
    const longest = Math.max(0, ...texts.map((s) => Math.min(s.length, SLANT_MAX)));
    const slant = n <= 24 && !data.labels.some((l) => /^\d{4}-\d{2}-\d{2}$/.test(l)) && longest * 6.5 > band - 4;
    const every = slant ? 1 : Math.max(1, Math.ceil(48 / Math.max(band, 1)));
    const extra = slant ? Math.ceil(longest * 6.5 * Math.sin(Math.PI / 4)) - 8 : 0;
    // The last label shows unless it would touch the one before it.
    const shows = (i: number) => i % every === 0 || hover === i || (i === n - 1 && (n - 1) % every >= every / 2);

    // A column with a rounded top and a square base on the baseline.
    const column = (i: number, j: number) => {
        const x0 = cx(i) - group / 2 + j * (bar + gap), x1 = x0 + bar, base = y(0), topY = y(runs[j].values[i]);
        const rr = Math.min(r, (base - topY) / 2, bar / 2);
        if (base - topY <= 0) return '';
        return `M${x0},${base}V${topY + rr}Q${x0},${topY} ${x0 + rr},${topY}H${x1 - rr}Q${x1},${topY} ${x1},${topY + rr}V${base}Z`;
    };

    return (
        <div>
            <Legend runs={runs} mark="bar" />
            <div ref={attach} className="relative">
                <svg width="100%" height={H + extra} role="img" aria-label={label} direction="ltr">
                    <Frame fmt={axis} left={LEFT} ticks={ticks} width={width} scaleY={y} />
                    {data.labels.map((_, i) => (
                        <g key={i} onMouseEnter={() => setHover(i)} onMouseLeave={() => setHover(undefined)}>
                            {/* The hit area is the whole band, not just the thin columns. */}
                            <rect x={cx(i) - band / 2} y={TOP} width={band} height={H - TOP - BOTTOM} fill={hover === i ? 'var(--color-surface-sunken)' : 'transparent'} opacity={0.6} />
                            {runs.map((run, j) => (
                                <path key={run.name} d={column(i, j)} fill={run.color} opacity={hover === undefined || hover === i ? 0.9 : 0.4} className="transition-opacity duration-200" />
                            ))}
                            {slant ? (
                                <text x={cx(i) + 3} y={H - BOTTOM + 12} textAnchor="end" transform={`rotate(-45 ${cx(i) + 3} ${H - BOTTOM + 12})`} className={`text-[11px] ${hover === i ? 'fill-ink' : 'fill-ink-faint'}`}>
                                    {truncate(texts[i], SLANT_MAX)}
                                </text>
                            ) : shows(i) && (
                                <text x={cx(i)} y={H - 6} textAnchor="middle" className={`text-[11px] ${hover === i ? 'fill-ink' : 'fill-ink-faint'}`}>
                                    {truncate(texts[i], Math.max(4, Math.floor((band * every) / 7)))}
                                </text>
                            )}
                        </g>
                    ))}
                </svg>
                {hover !== undefined && <Tooltip fmt={fmt} x={cx(hover)} y={y(Math.max(...runs.map((r) => r.values[hover])))} width={width} title={labelText(data.labels[hover])} runs={runs} at={hover} />}
            </div>
            <DataTable labels={data.labels} runs={runs} label={label} currency={currency} />
        </div>
    );
}

// SLANT_MAX is the most characters of a name written aslant; the tooltip
// and the table under the chart have it whole.
const SLANT_MAX = 16;
const truncate = (s: string, max: number) => (s.length > max ? `${s.slice(0, max - 1)}…` : s);
