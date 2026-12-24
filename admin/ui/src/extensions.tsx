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
import { request } from './api';
import { Component, createElement, useEffect, useSyncExternalStore, type ComponentType, type ReactNode } from 'react';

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
// when a script registers one later. A name nobody has registered a while
// after the page stands is said in the console, once: a slip in it would
// otherwise show nowhere.
export function useExtension<P>(kind: Kind, name: string | undefined): ComponentType<P> | undefined {
    useSyncExternalStore(subscribe, () => version);
    const found = name ? (registry[kind].get(name) as ComponentType<P> | undefined) : undefined;
    const missing = !!name && !found;
    useEffect(() => {
        if (!missing) return;
        const wait = setTimeout(() => {
            if (!once(`${kind} ${name}`)) return;
            console.warn(`admin: no ${kind} component is registered as "${name}"; ${kind === 'widget' ? 'the widget stays empty' : 'showing the built-in one instead'}`);
        }, 3000);
        return () => clearTimeout(wait);
    }, [missing, kind, name]);
    return found;
}

const reported = new Set<string>();

// once: whether this is the first word about it, for what every row of a
// list would otherwise repeat.
function once(what: string): boolean {
    if (reported.has(what)) return false;
    reported.add(what);
    return true;
}

// onCaughtError is React's own report of an error a boundary caught. This
// file's boundary writes its own line, once per component.
export function onCaughtError(error: unknown, info: { errorBoundary?: unknown }) {
    if (!(info.errorBoundary instanceof Boundary)) console.error(error);
}

// Boundary shows fallback when the app's component throws, and says which
// one in the console.
export class Boundary extends Component<{ name: string; fallback: ReactNode; children: ReactNode }, { failed: boolean }> {
    state = { failed: false };
    static getDerivedStateFromError() {
        return { failed: true };
    }
    componentDidCatch(error: unknown) {
        // Once per component, not once per row of a list.
        if (once(this.props.name)) console.error(`admin: component "${this.props.name}" failed; showing the built-in one instead`, error);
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

// host is what the running panel lends a plugin's script: moving to a page
// without reloading it, and the panel's own notice. Until the app is up, a
// page loads the usual way and a notice is dropped.
interface Host {
    navigate: (to: string) => void;
    notify: (message: string) => void;
}

let host: Host = {
    navigate: (to) => window.location.assign(to),
    notify: () => {},
};

export function setHost(h: Host) {
    host = h;
}

// installAdmin puts the API on window before the app's scripts run.
//
//	Admin.request('GET', `${Admin.path}/plugins/calendar/events?from=…`)
//
// request sends the session's CSRF token on a write and rejects with an
// error whose message is the panel's (an expired session says so).
export function installAdmin(locale: string, path: string) {
    window.Admin = Object.freeze({
        version: 2,
        React,
        h: createElement,
        locale,
        path,
        register,
        request: (method: string, url: string, body?: unknown) => request<unknown>(method, url, body),
        navigate: (to: string) => host.navigate(to),
        notify: (message: string) => host.notify(String(message)),
    });
}
