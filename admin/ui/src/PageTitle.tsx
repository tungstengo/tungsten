import { useEffect, useRef } from 'react';

import { arrive } from './router';

const brand = document.title;

export const titleStyle = 'text-2xl font-semibold tracking-[-0.02em]';

// PageTitle is a page's heading. It names the browser tab after the page,
// and a move within the panel ends on it: a screen reader then says which
// page this is, and Tab goes on from its start, as after a page load.
export function PageTitle({ children, className = titleStyle }: { children: string; className?: string }) {
    const heading = useRef<HTMLHeadingElement>(null);
    useEffect(() => {
        document.title = children && children !== brand ? `${children} · ${brand}` : brand;
    }, [children]);
    useEffect(() => arrive(heading.current), []);
    return <h1 ref={heading} tabIndex={-1} className={className}>{children}</h1>;
}
