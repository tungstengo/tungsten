// since writes how long ago (or how far ahead) date is from now: "3 days
// ago", "in 2 hours", "now".
export function since(date: Date, now: number, relative: Intl.RelativeTimeFormat): string {
    let seconds = Math.round((date.getTime() - now) / 1000);
    // A clock a few seconds behind the server's would show a record made
    // just now as "in 7 seconds": under a minute ahead is now.
    if (seconds > 0 && seconds < 60) seconds = 0;
    const steps: [Intl.RelativeTimeFormatUnit, number][] = [
        ['year', 31536000],
        ['month', 2592000],
        ['week', 604800],
        ['day', 86400],
        ['hour', 3600],
        ['minute', 60],
    ];
    for (const [unit, size] of steps) {
        if (Math.abs(seconds) >= size) {
            return relative.format(Math.round(seconds / size), unit);
        }
    }
    return relative.format(seconds, 'second');
}
