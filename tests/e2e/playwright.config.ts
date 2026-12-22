import { defineConfig, devices } from '@playwright/test';

// One real binary, one temp data dir, one seeded household (global-setup.ts). Browsers run one after
// another because the tests share that server's data.
export default defineConfig({
  testDir: './specs',
  timeout: 30_000,
  expect: { timeout: 5_000, toHaveScreenshot: { maxDiffPixelRatio: 0.02, animations: 'disabled' } },
  fullyParallel: false,
  workers: 1,
  retries: 0,
  reporter: [['list'], ['html', { open: 'never' }]],
  globalSetup: './global-setup.ts',
  use: { trace: 'retain-on-failure', screenshot: 'only-on-failure', viewport: { width: 1440, height: 900 } },
  // desktop projects skip mobile*.spec.ts; the phone projects run only those (D-128)
  // isMobile is off until step 72 removes the sideways overflow: with it, a wide page zooms the viewport out (D-128)
  projects: [
    { name: 'chromium', testIgnore: 'mobile*.spec.ts', use: { ...devices['Desktop Chrome'], viewport: { width: 1440, height: 900 } } },
    { name: 'firefox', testIgnore: 'mobile*.spec.ts', use: { ...devices['Desktop Firefox'], viewport: { width: 1440, height: 900 } } },
    { name: 'webkit', testIgnore: 'mobile*.spec.ts', use: { ...devices['Desktop Safari'], viewport: { width: 1440, height: 900 } } },
    { name: 'mobile-chromium', testMatch: 'mobile*.spec.ts', use: { ...devices['Pixel 7'], isMobile: false, viewport: { width: 390, height: 844 } } },
    { name: 'mobile-webkit', testMatch: 'mobile*.spec.ts', use: { ...devices['iPhone 14'], isMobile: false, viewport: { width: 390, height: 844 } } },
  ],
});
