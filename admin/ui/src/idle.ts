// With Config.IdleTimeout, the server signs a user out after that long
// without using the panel. watchIdle keeps the page in step:
// - while the user types or clicks in a page that sends nothing, such as a
//   long form, it tells the server they are at work;
// - once they have been away the whole time, it reloads the page, which
//   the server answers with the sign-in page saying why, so what the page
//   showed does not stay on an unattended screen. A page with unsaved work
//   stays: its save then says the session ended.

// aliveEvery is how often, at most, the page tells the server the user is
// at work: once a minute, or often enough to fit a short timeout.
export const aliveEvery = (timeoutMs: number) => Math.min(60_000, timeoutMs / 4);

// idleClock decides what the page does as time passes (tick) and as the
// user does something (input). An input tells the server at once when the
// last word to it is old enough: waiting for the next tick could come after
// the timeout, and sign out someone at work. now is in milliseconds.
export function idleClock(timeoutMs: number, now: () => number, ping: () => void, reload: () => void) {
    let lastInput = now();
    let lastSent = now();
    const tick = () => {
        const t = now();
        // A few seconds more than the server's limit, so its clock has passed it.
        if (t - lastInput >= timeoutMs + 5_000) {
            reload();
            return false;
        }
        if (lastInput > lastSent && t - lastSent >= aliveEvery(timeoutMs)) {
            lastSent = t;
            ping();
        }
        return true;
    };
    return {
        tick,
        input() {
            // Back after the timeout, as when a laptop wakes up: too late to count.
            if (now() - lastInput >= timeoutMs + 5_000) return reload();
            lastInput = now();
            tick();
        },
    };
}

// watchIdle runs the clock on the page. refused hears of a ping the server
// did not take, a session that ended meanwhile above all.
export function watchIdle(seconds: number, unsaved: () => boolean, ping: () => Promise<unknown>, refused: (error: Error) => void) {
    const clock = idleClock(
        seconds * 1000,
        Date.now,
        () => void ping().catch(refused),
        () => {
            if (!unsaved()) window.location.reload();
        },
    );
    for (const kind of ['pointerdown', 'keydown', 'wheel', 'touchstart']) {
        window.addEventListener(kind, clock.input, { passive: true, capture: true });
    }
    // Browsers slow a hidden tab's timers down: look again when it shows.
    document.addEventListener('visibilitychange', clock.tick);
    window.setInterval(clock.tick, Math.min(15_000, aliveEvery(seconds * 1000)));
}
