import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

// Phone shell (D-128): runs only in the mobile-* projects, 390px wide.
const tabs = ['Dashboard', 'Snapshot', 'Reports', 'Goals', 'More'];
const pages = ['/', '/accounts', '/loans', '/goals', '/reports', '/commitments', '/settings'];
const tab = (page: any, name: string) => page.locator('.tabbar').getByText(name, { exact: true });

test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

test('T-70.1 tab bar on every page, no sidebar or burger, current tab marked', async ({ page }) => {
  const current: Record<string, string> = { '/': 'Dashboard', '/accounts': 'Snapshot', '/reports': 'Reports', '/goals': 'Goals', '/loans': 'More', '/commitments': 'More', '/settings': 'More' };
  for (const p of pages) {
    await page.goto(p);
    await expect(page.locator('.tabbar > a, .tabbar summary')).toHaveText(tabs);
    await expect(page.locator('.side')).toBeHidden();
    await expect(page.locator('[data-testid=nav-toggle]')).toBeHidden();
    await expect(page.locator('.tabbar [aria-current=page]'), p).toHaveText(current[p]);
  }
});

test('T-70.2 More sheet lists Loans, Commitments, Settings, Sign out, backup and version', async ({ page }) => {
  await page.goto('/');
  await page.locator('.more summary').click();
  const sheet = page.locator('.more .menu');
  for (const n of ['Loans', 'Commitments', 'Settings']) await expect(sheet.getByRole('link', { name: n })).toBeVisible();
  await expect(sheet.getByRole('button', { name: 'Sign out' })).toBeVisible();
  await expect(sheet.locator('[data-testid=more-backup]')).toContainText('Last backup');
  await expect(sheet.locator('[data-testid=more-version]')).not.toBeEmpty();
  await sheet.getByRole('link', { name: 'Loans' }).click();
  await expect(page).toHaveURL(/\/loans$/);
});

test('T-70.2 every sidebar page is reachable on a phone: a tab or a More item', async ({ page }) => {
  await page.goto('/');
  const side = await page.locator('.side .nav a').evaluateAll((as) => as.map((a) => a.getAttribute('href')));
  const phone = await page.locator('.tabbar > a, .more .menu a').evaluateAll((as) => as.map((a) => a.getAttribute('href')));
  for (const h of side) expect(phone, `${h} missing on phones`).toContain(h);
});

test('T-70.3 scope pill opens a bottom sheet; picking a profile keeps the page', async ({ page }) => {
  await page.goto('/goals');
  await page.locator('[data-testid=scope-current]').click();
  const menu = page.locator('[data-testid=scope-menu]');
  const box = (await menu.boundingBox())!;
  expect(box.y + box.height).toBeGreaterThan(844 - 2); // docked to the bottom edge
  expect(box.width).toBeGreaterThan(385);
  await menu.getByText('Shubham').click();
  await expect(page).toHaveURL(/\/goals$/);
  await expect(page.locator('[data-testid=scope-current]')).toContainText('Shubham');
  expect(profileId('Shubham')).toBeTruthy();
});

test('T-70.4 Take snapshot sits in the Dashboard header, not the top bar', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('.top [data-testid=checkin-btn]')).toBeHidden();
  const b = page.locator('.phead [data-testid=checkin-btn-m]');
  await expect(b).toBeVisible();
  const box = (await b.boundingBox())!;
  expect(box.width).toBeGreaterThan(390 - 2 * 24 - 2);
  expect(box.height).toBeGreaterThanOrEqual(44);
});

test('T-70.5 inputs and selects are at least 16px and 44px', async ({ page }) => {
  for (const p of pages) {
    await page.goto(p);
    const bad = await page.evaluate(() => [...document.querySelectorAll<HTMLElement>('input:not([type=checkbox]):not([type=radio]):not([type=hidden]),select')]
      .filter((e) => e.offsetParent !== null).map((e) => { const s = getComputedStyle(e); return { n: e.outerHTML.slice(0, 60), f: parseFloat(s.fontSize), h: e.getBoundingClientRect().height }; })
      .filter((x) => x.f < 16 || x.h < 44));
    expect(bad, p).toEqual([]);
  }
});

test('T-70.1 bottom padding: the last line of a page clears the tab bar', async ({ page }) => {
  await page.goto('/commitments');
  await page.evaluate(() => scrollTo(0, document.body.scrollHeight));
  const last = await page.evaluate(() => document.querySelector('.content')!.getBoundingClientRect().bottom);
  const bar = (await page.locator('.tabbar').boundingBox())!;
  expect(last).toBeLessThanOrEqual(bar.y);
});

test('T-84.2 scope sheet ticks the current scope', async ({ page }) => {
  await page.goto('/');
  await page.locator('[data-testid=scope-current]').click();
  const cur = page.locator('[data-testid=scope-menu] a[aria-current]');
  await expect(cur).toHaveCount(1);
  await expect(cur).toContainText('Household');
  await expect(cur.locator('.tick')).toHaveText('✓');
});
