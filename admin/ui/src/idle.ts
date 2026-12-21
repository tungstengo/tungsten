// With Config.IdleTimeout, the server signs a user out after that long
// without using the panel. watchIdle keeps the page in step:
// - while the user types or clicks in a page that sends nothing, such as a
//   long form, it tells the server once a minute that they are at work;
// - once they have been away the whole time, it reloads the page, which
//   the server answers with the sign-in page saying why, so what the page
//   showed does not stay on an unattended screen. A page with unsaved work
//   stays: its save then says the session ended.

export const aliveEvery = 60_000;

// idleState decides, from the times in milliseconds, what the page does now.
export function idleState(now: number, lastInput: number, lastSent: number, timeoutMs: number): 'reload' | 'ping' | 'wait' {
    // A few seconds more than the server's limit, so its clock has passed it.
    if (now - lastInput >= timeoutMs + 5_000) return 'reload';
    if (lastInput > lastSent && now - lastSent >= aliveEvery) return 'ping';
    return 'wait';
}

export function watchIdle(seconds: number, unsaved: () => boolean, ping: () => Promise<unknown>) {
    let lastInput = Date.now();
    let lastSent = Date.now();
    const seen = () => {
        lastInput = Date.now();
    };
    for (const kind of ['pointerdown', 'keydown', 'wheel', 'touchstart']) {
        window.addEventListener(kind, seen, { passive: true, capture: true });
    }
    window.setInterval(() => {
        switch (idleState(Date.now(), lastInput, lastSent, seconds * 1000)) {
            case 'reload':
                if (!unsaved()) window.location.reload();
                break;
            case 'ping':
                lastSent = Date.now();
                ping().catch(() => {
                    // A failed ping is told by the next real request.
                });
                break;
        }
    }, 15_000);
}
