import { defineConfig, devices } from '@playwright/test';

// Demo export, docs screenshots and clips (D-105): Chromium only, run by `make demo-export` / `make docs-capture`.
export default defineConfig({
  testDir: '.',
  testMatch: /\.spec\.ts$/,
  timeout: 60_000,
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list']],
  globalSetup: './global-setup.ts',
  use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } },
});
