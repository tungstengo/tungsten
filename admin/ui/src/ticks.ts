// niceTicks picks 3–5 round y-axis steps from 0 to at least max. With
// whole numbers only (counts), a step is never below 1: no "0.5 orders".
export function niceTicks(max: number, whole = false): number[] {
    if (max <= 0) return [0, 1];
    const raw = max / 4;
    const mag = 10 ** Math.floor(Math.log10(raw));
    let step = [1, 2, 5, 10].map((m) => m * mag).find((s) => s >= raw) ?? raw;
    if (whole) step = Math.max(1, step);
    const ticks: number[] = [];
    for (let v = 0; v <= max + step * 0.001; v += step) ticks.push(v);
    if (ticks[ticks.length - 1] < max) ticks.push(ticks[ticks.length - 1] + step);
    return ticks;
}
