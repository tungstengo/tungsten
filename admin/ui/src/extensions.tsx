// The app's own React components. A script in Config.Scripts calls
//
//	Admin.register('field', 'stars', Stars)
//
// and a field, column or widget that names 'stars' with Component is drawn
// with it. Scripts share the panel's React (Admin.React, Admin.h), so they
// need no bundler and no copy of React of their own. A component that is
// missing or throws falls back to the built-in rendering, so one broken
// script never takes the panel down.

import * as React from 'react';
import { Component, createElement, useSyncExternalStore, type ComponentType, type ReactNode } from 'react';

export type Kind = 'field' | 'column' | 'widget';

const kinds: Kind[] = ['field', 'column', 'widget'];
const registry: Record<Kind, Map<string, ComponentType<never>>> = { field: new Map(), column: new Map(), widget: new Map() };
const listeners = new Set<() => void>();
let version = 0;

function register(kind: Kind, name: string, component: ComponentType<never>) {
    if (!kinds.includes(kind)) throw new Error(`Admin.register: kind must be one of ${kinds.join(', ')}, not ${String(kind)}`);
    if (typeof name !== 'string' || name === '') throw new Error('Admin.register: a component needs a name');
    if (typeof component !== 'function' && (typeof component !== 'object' || component === null)) {
        throw new Error(`Admin.register: ${kind} "${name}" is not a React component`);
    }
    registry[kind].set(name, component);
    version++;
    for (const l of listeners) l();
}

const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
};

// useExtension returns the component registered under name, and re-renders
// when a script registers one later.
export function useExtension<P>(kind: Kind, name: string | undefined): ComponentType<P> | undefined {
    useSyncExternalStore(subscribe, () => version);
    return name ? (registry[kind].get(name) as ComponentType<P> | undefined) : undefined;
}

const reported = new Set<string>();

// Boundary shows fallback when the app's component throws, and says which
// one in the console.
export class Boundary extends Component<{ name: string; fallback: ReactNode; children: ReactNode }, { failed: boolean }> {
    state = { failed: false };
    static getDerivedStateFromError() {
        return { failed: true };
    }
    componentDidCatch(error: unknown) {
        // Once per component, not once per row of a list...
        if (reported.has(this.props.name)) return;
        reported.add(this.props.name);
        console.error(`admin: component "${this.props.name}" failed; showing the built-in one instead`, error);
    }
    render() {
        return this.state.failed ? this.props.fallback : this.props.children;
    }
}

declare global {
    interface Window {
        Admin?: unknown;
    }
}

// installAdmin puts the API on window before the app's scripts run.
export function installAdmin(locale: string) {
    window.Admin = Object.freeze({ version: 1, React, h: createElement, locale, register });
}
