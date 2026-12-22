import { test, expect } from '../fixtures';
import { htmxIdle, profileId } from '../lib/ui';

// T-76.1 phone baselines (D-128), one per page and per open sheet/drawer, compared against design/mobile/.
// Viewport-sized shots, not full page: the tab bar and the pinned check-in bar are part of the look.
// The More sheet carries the build version, and dates in the date pickers move, so both are masked.
const shot = (page: any, name: string) =>
  expect(page).toHaveScreenshot(name + '.png', { mask: [page.locator('[data-testid=more-version]'), page.locator('[data-pick=date]')], maxDiffPixelRatio: 0.03 });

async function ready(page: any, url: string) {
  await page.goto(url);
  await page.waitForLoadState('networkidle');
  await htmxIdle(page);
  await page.evaluate(() => document.fonts.ready);
}

const pages: [string, string][] = [
  ['dashboard', '/?month=2026-11'],
  ['snapshot', '/accounts'],
  ['history', '/accounts?tab=history'],
  ['reports', '/reports?from=2026-10&to=2026-11'],
  ['timeline', '/reports?tab=timeline'],
  ['loans', '/loans'],
  ['goals', '/goals'],
  ['commitments', '/commitments'],
  ['settings', '/settings'],
  ['settings-profiles', '/settings/profiles'],
  ['snapshot-picker', '/checkins/new'],
];

for (const [name, url] of pages) {
  test(`T-76.1 ${name}`, async ({ page }) => {
    await ready(page, url);
    await shot(page, `m-${name}`);
  });
}

test('T-76.1 check-in form', async ({ page }) => {
  await ready(page, '/checkins/new?profile=' + profileId('Shubham'));
  await shot(page, 'm-checkin');
});

test('T-76.1 More and scope sheets', async ({ page }) => {
  await ready(page, '/?month=2026-11');
  await page.locator('.more summary').click();
  await shot(page, 'm-more-sheet');
  await ready(page, '/?month=2026-11'); // the open sheet's backdrop covers the tab bar
  await page.locator('[data-testid=scope-current]').click();
  await shot(page, 'm-scope-sheet');
});

test('T-76.1 add account drawer', async ({ page }) => {
  await ready(page, '/accounts');
  await page.getByRole('button', { name: '+ Add account' }).click();
  await expect(page.locator('#drawer .dhead')).toBeVisible();
  await page.waitForTimeout(300); // slide-in
  await shot(page, 'm-drawer-account');
});
