// Dashboard widgets: headline numbers and single-series charts, drawn as
// plain SVG. One accent hue for the data, hairline recessive axes, values
// in text colours, and a hover readout on every chart.

import { useQuery } from '@tanstack/react-query';
import { ArrowDownRight, ArrowUpRight } from 'lucide-react';
import { useId, useMemo, useRef, useState } from 'react';

import { fetchWidgets, type ChartData, type StatData, type WidgetData } from './api';
import { Boundary, useExtension } from './extensions';
import { locale, t } from './i18n';
import { formatMoney, minorDigits } from './money';

const full = new Intl.NumberFormat(locale);
const compact = new Intl.NumberFormat(locale, { notation: 'compact', maximumFractionDigits: 1 });
const day = new Intl.DateTimeFormat(locale, { day: 'numeric', month: 'short' });

// format keeps numbers whole under 10,000 and compact past it.
const format = (n: number) => (Math.abs(n) < 10_000 ? full.format(Math.round(n * 10) / 10) : compact.format(n));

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
    return <WidgetGrid widgets={widgets.data?.widgets ?? []} className="mb-8" />;
}

// WidgetGrid lays out stats in a row of tiles, then charts below them.
export function WidgetGrid({ widgets, className = '' }: { widgets: WidgetData[]; className?: string }) {
    const list = widgets.filter((w) => !w.failed);
    if (list.length === 0) return null;

    const stats = list.filter((w) => w.type === 'stat');
    const charts = list.filter((w) => w.type !== 'stat');
    return (
        <div className={`flex flex-col gap-5 ${className}`}>
            {stats.length > 0 && (
                <div className="grid gap-4 [grid-template-columns:repeat(auto-fit,minmax(13rem,1fr))]">
                    {stats.map((w, i) => <StatTile key={i} widget={w} data={w.data as StatData} />)}
                </div>
            )}
            {charts.length > 0 && (
                <div className="grid gap-5 lg:grid-cols-2">
                    {charts.map((w, i) => (
                        <section key={i} className={`adm-card rounded-xl border border-line bg-surface shadow-card p-5 ${w.half ? '' : 'lg:col-span-2'}`}>
                            <h2 className="text-[15px] font-semibold tracking-tight">{w.label}</h2>
                            {w.description && <p className="mt-0.5 text-sm text-ink-muted">{w.description}</p>}
                            <div className="mt-4">
                                {w.type === 'custom' ? <CustomWidget widget={w} /> : w.type === 'line' ? <LineChart data={w.data as ChartData} label={w.label} currency={w.currency} /> : <BarChart data={w.data as ChartData} label={w.label} currency={w.currency} />}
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

function StatTile({ widget, data }: { widget: WidgetData; data: StatData }) {
    const delta = data.delta;
    const good = delta !== undefined && (widget.down_is_good ? delta <= 0 : delta >= 0);
    return (
        <section className="adm-card rounded-xl border border-line bg-surface shadow-card p-5">
            <h2 className="text-sm text-ink-muted">{widget.label}</h2>
            <div className="mt-1.5 flex items-end justify-between gap-3">
                <p className="text-[28px] leading-none font-semibold tracking-tight tabular-nums">{formatterFor(widget.currency)(data.value)}</p>
                {data.trend && data.trend.length > 1 && <Sparkline values={data.trend} />}
            </div>
            {(delta !== undefined || data.hint || widget.description) && (
                <p className="mt-3 flex items-center gap-1.5 text-[13px] text-ink-muted">
                    {delta !== undefined && (
                        <span className={`inline-flex items-center gap-0.5 font-medium tabular-nums ${good ? 'text-positive' : 'text-danger'}`}>
                            {delta >= 0 ? <ArrowUpRight className="size-3.5" /> : <ArrowDownRight className="size-3.5" />}
                            {`${delta >= 0 ? '+' : '−'}${full.format(Math.round(Math.abs(delta)))}%`}
                        </span>
                    )}
                    <span className="truncate">{widget.description ?? data.hint ?? (delta !== undefined ? t.vsPrevious30 : '')}</span>
                </p>
            )}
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

// niceTicks picks 3–5 round y-axis steps from 0 to at least max.
function niceTicks(max: number): number[] {
    if (max <= 0) return [0, 1];
    const raw = max / 4;
    const mag = 10 ** Math.floor(Math.log10(raw));
    const step = [1, 2, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw;
    const ticks: number[] = [];
    for (let v = 0; v <= max + step * 0.001; v += step) ticks.push(v);
    if (ticks[ticks.length - 1] < max) ticks.push(ticks[ticks.length - 1] + step);
    return ticks;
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

function Tooltip({ x, y, width, title, value, fmt = (n: number) => full.format(n) }: { x: number; y: number; width: number; title: string; value: number; fmt?: (n: number) => string }) {
    const left = Math.min(Math.max(x, 70), width - 70);
    return (
        <div
            className="pointer-events-none absolute z-10 -translate-x-1/2 -translate-y-full rounded-md border border-line bg-surface px-2.5 py-1.5 text-xs shadow-pop"
            style={{ left, top: y - 10 }}
        >
            <p className="text-ink-muted">{title}</p>
            <p className="font-semibold tabular-nums text-ink">{fmt(value)}</p>
        </div>
    );
}

// DataTable is the chart's values as text, for screen readers: exact, and
// a money value in its currency, not in minor units.
function DataTable({ data, label, currency }: { data: ChartData; label: string; currency?: string }) {
    const text = (v: number) => (currency ? formatMoney(v, currency) : full.format(Math.round(v * 10) / 10));
    return (
        <table className="adm-table sr-only">
            <caption>{label}</caption>
            <tbody>
                {data.labels.map((l, i) => <tr key={i}><th scope="row">{labelText(l)}</th><td>{text(data.values[i])}</td></tr>)}
            </tbody>
        </table>
    );
}

export function LineChart({ data, label, currency }: { data: ChartData; label: string; currency?: string }) {
    const fmt = formatterFor(currency);
    const [attach, width] = useWidth();
    const [hover, setHover] = useState<number>();
    const gradient = useId();
    const n = data.values.length;
    const ticks = niceTicks(Math.max(...data.values, 0));
    const top = ticks[ticks.length - 1] || 1;
    const axis = axisFormatterFor(currency);
    const LEFT = leftFor(ticks, axis);
    const x = (i: number) => LEFT + 8 + (n <= 1 ? 0 : (i * (width - LEFT - 16)) / (n - 1));
    const y = (v: number) => TOP + (H - TOP - BOTTOM) * (1 - v / top);
    const line = data.values.map((v, i) => `${i ? 'L' : 'M'}${x(i).toFixed(1)},${y(v).toFixed(1)}`).join('');
    const area = `${line}L${x(n - 1).toFixed(1)},${y(0)}L${x(0).toFixed(1)},${y(0)}Z`;
    // About six date labels fit; always show the first and the last.
    const every = Math.max(1, Math.ceil(n / Math.max(2, Math.floor(width / 90))));

    const onMove = (e: React.MouseEvent<SVGRectElement>) => {
        const box = e.currentTarget.getBoundingClientRect();
        const i = Math.round(((e.clientX - box.left - 8) / (box.width - 16)) * (n - 1));
        setHover(Math.min(n - 1, Math.max(0, i)));
    };

    return (
        <div ref={attach} className="relative">
            <svg width="100%" height={H} role="img" aria-label={label}>
                <defs>
                    <linearGradient id={gradient} x1="0" x2="0" y1="0" y2="1">
                        <stop offset="0" stopColor="var(--color-accent)" stopOpacity={0.14} />
                        <stop offset="1" stopColor="var(--color-accent)" stopOpacity={0.02} />
                    </linearGradient>
                </defs>
                <Frame fmt={axis} left={LEFT} ticks={ticks} width={width} scaleY={y} />
                {data.labels.map((l, i) =>
                    i % every === 0 || i === n - 1 ? (
                        <text key={i} x={x(i)} y={H - 6} textAnchor={i === 0 ? 'start' : i === n - 1 ? 'end' : 'middle'} className="fill-ink-faint text-[11px]">
                            {labelText(l)}
                        </text>
                    ) : null,
                )}
                <path d={area} fill={`url(#${gradient})`} />
                <path d={line} fill="none" stroke="var(--color-accent)" strokeWidth={2} strokeLinejoin="round" strokeLinecap="round" />
                {hover !== undefined && (
                    <g>
                        <line x1={x(hover)} x2={x(hover)} y1={TOP} y2={H - BOTTOM} stroke="var(--color-line-strong)" strokeWidth={1} />
                        <circle cx={x(hover)} cy={y(data.values[hover])} r={4.5} fill="var(--color-accent)" stroke="var(--color-surface)" strokeWidth={2} />
                    </g>
                )}
                <rect x={LEFT} y={0} width={Math.max(0, width - LEFT)} height={H - BOTTOM} fill="transparent" onMouseMove={onMove} onMouseLeave={() => setHover(undefined)} />
            </svg>
            {hover !== undefined && <Tooltip fmt={fmt} x={x(hover)} y={y(data.values[hover])} width={width} title={labelText(data.labels[hover])} value={data.values[hover]} />}
            <DataTable data={data} label={label} currency={currency} />
        </div>
    );
}

export function BarChart({ data, label, currency }: { data: ChartData; label: string; currency?: string }) {
    const fmt = formatterFor(currency);
    const [attach, width] = useWidth();
    const [hover, setHover] = useState<number>();
    const n = data.values.length;
    const ticks = niceTicks(Math.max(...data.values, 0));
    const top = ticks[ticks.length - 1] || 1;
    const axis = axisFormatterFor(currency);
    const LEFT = leftFor(ticks, axis);
    const y = (v: number) => TOP + (H - TOP - BOTTOM) * (1 - v / top);
    const band = (width - LEFT - 8) / Math.max(n, 1);
    const bar = Math.min(18, band * 0.5);
    const cx = (i: number) => LEFT + 8 + band * i + band / 2;
    const r = 4;
    // Labels that would touch are thinned, as on a line: about one in 48px,
    // with the last and the hovered one always shown.
    const every = Math.max(1, Math.ceil(48 / Math.max(band, 1)));

    // A column with a rounded top and a square base on the baseline.
    const column = (i: number) => {
        const x0 = cx(i) - bar / 2, x1 = cx(i) + bar / 2, base = y(0), topY = y(data.values[i]);
        const rr = Math.min(r, (base - topY) / 2, bar / 2);
        if (base - topY <= 0) return '';
        return `M${x0},${base}V${topY + rr}Q${x0},${topY} ${x0 + rr},${topY}H${x1 - rr}Q${x1},${topY} ${x1},${topY + rr}V${base}Z`;
    };

    return (
        <div ref={attach} className="relative">
            <svg width="100%" height={H} role="img" aria-label={label}>
                <Frame fmt={axis} left={LEFT} ticks={ticks} width={width} scaleY={y} />
                {data.values.map((_, i) => (
                    <g key={i} onMouseEnter={() => setHover(i)} onMouseLeave={() => setHover(undefined)}>
                        {/* The hit area is the whole band, not just the thin column. */}
                        <rect x={cx(i) - band / 2} y={TOP} width={band} height={H - TOP - BOTTOM} fill={hover === i ? 'var(--color-surface-sunken)' : 'transparent'} opacity={0.6} />
                        <path d={column(i)} fill="var(--color-accent)" opacity={hover === undefined || hover === i ? 0.9 : 0.4} className="transition-opacity duration-200" />
                        {(i % every === 0 || i === n - 1 || hover === i) && (
                            <text x={cx(i)} y={H - 6} textAnchor="middle" className={`text-[11px] ${hover === i ? 'fill-ink' : 'fill-ink-faint'}`}>
                                {truncate(labelText(data.labels[i]), Math.max(4, Math.floor((band * every) / 7)))}
                            </text>
                        )}
                    </g>
                ))}
            </svg>
            {hover !== undefined && <Tooltip fmt={fmt} x={cx(hover)} y={y(data.values[hover])} width={width} title={labelText(data.labels[hover])} value={data.values[hover]} />}
            <DataTable data={data} label={label} currency={currency} />
        </div>
    );
}

const truncate = (s: string, max: number) => (s.length > max ? `${s.slice(0, max - 1)}…` : s);
