import { CircleCheck, TriangleAlert } from 'lucide-react';
import { useState } from 'react';
import { t } from './i18n';

// ErrorBanner says at the top of a form that fields need fixing. Once shown
// it stays until the form is sent again, saying when every field is fixed:
// a banner that went with the last error would move the form, and the Save
// button at its foot, up under the pointer.
export function ErrorBanner({ errors, submits }: { errors: number; submits: number }) {
    const [seen, setSeen] = useState({ submits, shown: false });
    let shown = seen.submits === submits ? seen.shown : false;
    if (errors > 0) shown = true;
    if (seen.submits !== submits || seen.shown !== shown) setSeen({ submits, shown });
    if (!shown) return null;
    return errors > 0 ? (
        <p role="alert" className="rounded-t-[inherit] flex items-center gap-2 border-b border-line bg-danger-soft px-5 py-3 text-sm text-danger">
            <TriangleAlert className="size-4" />
            {t.fixErrors}
        </p>
    ) : (
        <p role="status" className="rounded-t-[inherit] flex items-center gap-2 border-b border-line bg-surface-sunken px-5 py-3 text-sm text-ink-muted">
            <CircleCheck className="size-4" />
            {t.errorsFixed}
        </p>
    );
}
