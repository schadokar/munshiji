import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// Navigation on a phone (D-128): runs only in the mobile-* projects.
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

test('T-75.1 Loans: a select lists every loan; choosing one opens it; stats 2 per row', async ({ page }) => {
  await page.goto('/loans');
  await expect(page.locator('.llist')).toBeHidden();
  const sel = page.locator('select[data-nav]');
  const opts = await sel.locator('option').allInnerTexts();
  expect(opts.length).toBeGreaterThanOrEqual(2);
  const first = await page.locator('[data-testid=loan-title]').innerText();
  await sel.selectOption({ index: (await sel.evaluate((s: HTMLSelectElement) => s.selectedIndex)) === 0 ? 1 : 0 });
  await expect(page.locator('[data-testid=loan-title]')).not.toHaveText(first);
  const xs = await page.locator('.stat').evaluateAll((a) => new Set(a.map((e) => Math.round(e.getBoundingClientRect().x))).size);
  expect(xs).toBe(2);
});

test('T-75.2 Reports: changing From or To reloads; Apply hidden; at 1440 Apply shown', async ({ page }) => {
  await page.goto('/reports?tab=summary&from=2026-01&to=2026-06');
  await expect(page.getByRole('button', { name: 'Apply' })).toBeHidden();
  const from = page.locator('input[name=from]'), to = page.locator('input[name=to]');
  const [a, b] = [(await from.boundingBox())!, (await to.boundingBox())!];
  expect(Math.abs(a.y - b.y)).toBeLessThan(2);
  await to.fill('2026-04');
  await to.dispatchEvent('change');
  await expect(page).toHaveURL(/to=2026-04/);
  await page.setViewportSize({ width: 1440, height: 900 });
  await expect(page.getByRole('button', { name: 'Apply' })).toBeVisible();
});

test('T-75.3 Settings: section list, then a section with back link; at 1440 unchanged', async ({ page }) => {
  await page.goto('/settings');
  await expect(page.locator('.setpanel')).toBeHidden();
  await expect(page.locator('.setnav a')).toHaveCount(8);
  await page.locator('.setnav a[data-key=profiles]').click();
  await expect(page).toHaveURL(/\/settings\/profiles$/);
  await expect(page.locator('.setnav')).toBeHidden();
  await expect(page.getByText('‹ Settings')).toBeVisible();
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/settings');
  await expect(page.locator('.setnav')).toBeVisible();
  await expect(page.locator('.setpanel')).toBeVisible();
  await expect(page.locator('.setback')).toBeHidden();
});

test('T-75.4 Whose snapshot?: full-width rows >=56px; a tap opens that profile', async ({ page }) => {
  await page.goto('/checkins/new');
  const rows = page.locator('.pickrow');
  expect(await rows.count()).toBeGreaterThanOrEqual(2);
  const vw = (await page.locator('[data-testid=pick-profile]').boundingBox())!.width;
  for (const r of await rows.all()) {
    const bb = (await r.boundingBox())!;
    expect(bb.height).toBeGreaterThanOrEqual(56);
    expect(bb.width).toBeGreaterThanOrEqual(vw - 3);
  }
  await expect(page.locator('.pickdesk')).toBeHidden();
  await rows.filter({ hasText: 'Shubham' }).click();
  await expect(page).toHaveURL(new RegExp(`profile=${profileId('Shubham')}`));
});
