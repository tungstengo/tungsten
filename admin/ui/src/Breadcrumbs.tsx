import { ChevronRight } from 'lucide-react';

export interface Crumb {
    label: string;
    href?: string;
}

// Breadcrumbs show where a page sits: resource › record › action. The last
// crumb is the current page and is not a link.
export function Breadcrumbs({ items, go }: { items: Crumb[]; go: (to: string) => (e: React.MouseEvent) => void }) {
    return (
        <nav aria-label="Breadcrumb">
            <ol className="flex flex-wrap items-center gap-1 text-sm text-ink-muted">
                {items.map((c, i) => (
                    <li key={i} className="flex items-center gap-1">
                        {i > 0 && <ChevronRight className="size-3.5 text-ink-faint rtl:-scale-x-100" aria-hidden="true" />}
                        {c.href && i < items.length - 1 ? (
                            <a href={c.href} onClick={go(c.href)} className="hover:text-ink hover:underline">{c.label}</a>
                        ) : (
                            <span aria-current={i === items.length - 1 ? 'page' : undefined} className="max-w-64 truncate text-ink">{c.label}</span>
                        )}
                    </li>
                ))}
            </ol>
        </nav>
    );
}
