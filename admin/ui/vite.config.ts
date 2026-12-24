import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// The build lands in ../dist with fixed names (app.js, style.css): the Go
// package embeds that folder and serves it at {path}/_assets/, pre-compressed
// and with a content version in the URL (assets.go). Relative URLs keep the
// fonts working whatever the panel's path is.
//
// light-dark() stays as written (cssTarget; Tailwind's own optimizer would
// rewrite it whatever the target): a token then takes the light or the dark
// of the element that uses it, so color-scheme on one hook turns that part
// of the page. Rewritten, it is settled once, at the root.
export default defineConfig({
    base: './',
    plugins: [react(), tailwindcss({ optimize: false })],
    build: {
        cssTarget: ['chrome123', 'edge123', 'firefox128', 'safari17.5'],
        outDir: '../dist',
        emptyOutDir: true,
        cssCodeSplit: false,
        rolldownOptions: {
            input: 'src/main.tsx',
            output: {
                entryFileNames: 'app.js',
                assetFileNames: (asset) => (asset.names?.[0]?.endsWith('.css') ? 'style.css' : 'assets/[name]-[hash][extname]'),
                codeSplitting: false,
            },
        },
    },
});
