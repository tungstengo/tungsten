import { LoaderCircle } from 'lucide-react';
import { useState } from 'react';

import { type Banner, pressBanner } from './api';

// BannerBar is a plugin's line above the page, such as "You are signed in
// as Ada", with its button when it has one.
export function BannerBar({ banner, notify }: { banner: Banner; notify: (message: string, failed?: boolean) => void }) {
    const [busy, setBusy] = useState(false);
    const press = async () => {
        if (!banner.post) return;
        setBusy(true);
        try {
            const res = await pressBanner(banner.post);
            if (res.redirect) window.location.assign(res.redirect);
            else window.location.reload();
        } catch (err) {
            setBusy(false);
            notify(err instanceof Error ? err.message : String(err), true);
        }
    };
    return (
        <div role="status" className="flex flex-wrap items-center justify-between gap-x-4 gap-y-2 border-b border-warning/40 bg-warning-soft px-4 py-2 text-sm text-ink sm:px-6">
            <span>{banner.text}</span>
            {banner.button && banner.post && (
                <button type="button" onClick={press} disabled={busy} className="inline-flex h-8 items-center gap-2 rounded-md border border-line-strong bg-surface px-3 text-sm font-medium text-ink hover:bg-surface-sunken disabled:opacity-60">
                    {busy && <LoaderCircle className="size-4 animate-spin" />}
                    {banner.button}
                </button>
            )}
        </div>
    );
}
