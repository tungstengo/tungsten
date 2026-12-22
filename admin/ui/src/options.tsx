// The lines of a picker's list, and the keyboard's way through them.

import { useEffect, useRef, useState, type KeyboardEvent, type ReactNode } from 'react';

// Option is one line. The focus stays where it was, in the search box or on
// the list, and that element names the line the keyboard is on with
// aria-activedescendant.
export function Option({ id, selected, active, onHover, onPick, className = '', children }: {
    id: string;
    selected: boolean;
    active: boolean;
    onHover: () => void;
    onPick: () => void;
    className?: string;
    children: ReactNode;
}) {
    const ref = useRef<HTMLLIElement>(null);
    // The line the keyboard is on stays in view as it moves.
    useEffect(() => {
        if (active) ref.current?.scrollIntoView({ block: 'nearest' });
    }, [active]);
    return (
        <li
            ref={ref}
            id={id}
            role="option"
            aria-selected={selected}
            // Not mouseenter: a list that scrolls under a still pointer would
            // take the keyboard's place.
            onMouseMove={onHover}
            onMouseDown={(e) => e.preventDefault()}
            onClick={onPick}
            className={`flex cursor-pointer items-center px-3 py-1.5 text-start text-sm ${active ? 'bg-surface-sunken' : ''} ${className}`}
        >
            {children}
        </li>
    );
}

// useActive is the line the keyboard is on: the arrows move it, Enter picks.
export function useActive(count: number, pick: (index: number) => void, start = 0) {
    const [active, setActive] = useState(start);
    const onKeyDown = (e: KeyboardEvent) => {
        if (e.key === 'ArrowDown') setActive((a) => Math.max(0, Math.min(a + 1, count - 1)));
        else if (e.key === 'ArrowUp') setActive((a) => Math.max(a - 1, 0));
        else if (e.key === 'Enter') {
            if (active < count) pick(active);
        } else return;
        e.preventDefault();
    };
    return { active, setActive, onKeyDown };
}
