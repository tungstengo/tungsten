// Lets the tests import the panel's own .ts modules as the bundler does:
// a relative import without an extension finds the .ts file, and the few
// browser globals the modules read at load time exist.
import { registerHooks } from 'node:module';

registerHooks({
    resolve(specifier, context, next) {
        if ((specifier.startsWith('./') || specifier.startsWith('../')) && !/\.[cm]?[jt]sx?$/.test(specifier)) {
            try {
                return next(specifier + '.ts', context);
            } catch {
                // Not a .ts module: resolve it as written.
            }
        }
        return next(specifier, context);
    },
    // Node takes the types out of .ts files only. A .tsx without JSX in it,
    // such as extensions.tsx, is the same to it once it is told so.
    load(url, context, next) {
        return next(url, url.endsWith('.tsx') ? { ...context, format: 'module-typescript' } : context);
    },
});

const store = new Map();
globalThis.document ??= { getElementById: () => null, querySelector: () => null };
globalThis.localStorage ??= {
    getItem: (k) => store.get(k) ?? null,
    setItem: (k, v) => store.set(k, String(v)),
    removeItem: (k) => store.delete(k),
};
