import { defineConfig } from '@playwright/test';

// End-to-end tests of the panel in a real browser, against the demo app
// (scripts/admin-demo.ps1 -Fresh, or the CI job that starts it) with the
// owner's account seeded as e2e/panel.ts says. Locally
// E2E_CHANNEL=msedge uses the installed Edge, so no browser download is
// needed; CI installs Chromium.
//
//   npx playwright test            # E2E_URL defaults to http://127.0.0.1:8000/admin
export default defineConfig({
    testDir: './e2e',
    timeout: 60_000,
    expect: { timeout: 10_000 }, // a save can take seconds on a busy machine
    retries: process.env.CI ? 1 : 0,
    workers: 1, // the tests share one seeded database
    reporter: process.env.CI ? 'github' : 'list',
    use: {
        baseURL: (process.env.E2E_URL ?? 'http://127.0.0.1:8000/admin') + '/',
        channel: process.env.E2E_CHANNEL,
        locale: 'en-US',
        trace: 'retain-on-failure',
    },
});
