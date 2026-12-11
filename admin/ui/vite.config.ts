import tailwindcss from '@tailwindcss/vite';
import react from '@vitejs/plugin-react';
import { defineConfig } from 'vite';

// The build lands in ../dist with fixed names (app.js, style.css): the Go
// package embeds that folder and serves it at {path}/_assets/, pre-compressed
// and with a content version in the URL (assets.go). Relative URLs keep the
// fonts working whatever the panel's path is.
export default defineConfig({
    base: './',
    plugins: [react(), tailwindcss()],
    build: {
        outDir: '../dist',
        emptyOutDir: true,
        cssCodeSplit: false,
        rollupOptions: {
            input: 'src/main.tsx',
            output: {
                entryFileNames: 'app.js',
                assetFileNames: (asset) => (asset.names?.[0]?.endsWith('.css') ? 'style.css' : 'assets/[name]-[hash][extname]'),
                inlineDynamicImports: true,
            },
        },
    },
});
