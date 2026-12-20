import { useEffect, type KeyboardEvent, type RefObject } from 'react';

// useMenuKeys gives a role="menu" the keyboard of the WAI-ARIA menu button
// pattern: opening it focuses its first item, the arrow keys, Home and End
// move between its items, Escape closes it and focuses its button again, and
// Tab closes it and moves on. Items are what has role menuitem,
// menuitemradio or menuitemcheckbox. It returns the menu's onKeyDown.
export function useMenuKeys(open: boolean, close: () => void, menu: RefObject<HTMLElement | null>, button: RefObject<HTMLElement | null>) {
    useEffect(() => {
        if (!open) return;
        const id = requestAnimationFrame(() => menuItems(menu.current)[0]?.focus());
        return () => cancelAnimationFrame(id);
    }, [open, menu]);

    return (e: KeyboardEvent) => {
        const items = menuItems(menu.current);
        const at = items.indexOf(document.activeElement as HTMLElement);
        const to = nextItem(e.key, at, items.length);
        if (to !== undefined) {
            e.preventDefault();
            items[to]?.focus();
        } else if (e.key === 'Escape') {
            e.preventDefault();
            e.stopPropagation();
            close();
            button.current?.focus();
        } else if (e.key === 'Tab') {
            close();
        }
    };
}

export function menuItems(menu: HTMLElement | null): HTMLElement[] {
    if (!menu) return [];
    return Array.from(menu.querySelectorAll<HTMLElement>('[role="menuitem"], [role="menuitemradio"], [role="menuitemcheckbox"]')).filter(
        (el) => !el.hasAttribute('disabled') && el.getAttribute('aria-disabled') !== 'true',
    );
}

// nextItem is the index a key moves to from at among count items, wrapping
// at the ends, or undefined for a key that moves nothing.
export function nextItem(key: string, at: number, count: number): number | undefined {
    if (count === 0) return undefined;
    switch (key) {
        case 'ArrowDown':
            return at < 0 ? 0 : (at + 1) % count;
        case 'ArrowUp':
            return at < 0 ? count - 1 : (at - 1 + count) % count;
        case 'Home':
            return 0;
        case 'End':
            return count - 1;
    }
    return undefined;
}
