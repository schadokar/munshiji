import { test, expect } from '../fixtures';
import { expectDrawerOpen, htmxIdle, profileId } from '../lib/ui';

// T-28.3 to T-28.6: the own date and month picker (D-066). Run in all three browsers by the config.
const checkin = (page: any) => page.goto(`/checkins/new?profile=${profileId('Shubham')}&date=2026-12-15`).then(() => htmxIdle(page));
const popup = (page: any) => page.locator('.datepick[role=dialog]');

test('T-28.3 check-in date: clicking opens the popup, picking a day writes the date and refreshes the Live panel', async ({ page }) => {
  await checkin(page);
  const date = page.locator('input[name=date]');
  await expect(popup(page)).toHaveCount(0);
  await date.click();
  await expect(popup(page)).toBeVisible();
  await expect(popup(page)).toContainText('Dec 2026');
  const preview = page.waitForRequest((r: any) => r.url().endsWith('/checkins/preview'));
  await popup(page).getByRole('button', { name: '20 December 2026' }).click();
  await expect(date).toHaveValue('2026-12-20');
  await preview;
  await expect(popup(page)).toHaveCount(0);
  await expect(date).toBeFocused();
});

test('T-28.3 outside click closes it; typing still works', async ({ page }) => {
  await checkin(page);
  const date = page.locator('input[name=date]');
  await date.click();
  await expect(popup(page)).toBeVisible();
  await page.locator('h2').first().click();
  await expect(popup(page)).toHaveCount(0);
  await date.fill('2026-12-18');
  await expect(date).toHaveValue('2026-12-18');
  await date.click();
  await expect(popup(page).locator('[aria-selected]')).toHaveAttribute('aria-label', '18 December 2026');
});

test('T-28.4 goal month: month grid, year nav, pick writes YYYY-MM', async ({ page }) => {
  await page.goto('/goals');
  await page.locator('#new').click();
  await expectDrawerOpen(page);
  await htmxIdle(page);
  const month = page.locator('#drawer input[name=date]');
  await month.click();
  await expect(popup(page).getByRole('button', { name: /^[A-Z][a-z]+ \d{4}$/ })).toHaveCount(12);
  const year = (await popup(page).locator('.dp-title').innerText()).trim();
  await popup(page).getByRole('button', { name: 'Next year' }).click();
  await expect(popup(page).locator('.dp-title')).toHaveText(String(+year + 1));
  await popup(page).getByRole('button', { name: `March ${+year + 1}` }).click();
  await expect(month).toHaveValue(`${+year + 1}-03`);
  await expect(popup(page)).toHaveCount(0);
  await expect(page.locator('body')).toHaveClass(/\bopen\b/); // picking inside a drawer leaves the drawer open
});

test('T-28.5 keyboard: ArrowDown opens, arrows move, Enter picks, Esc closes without change', async ({ page }) => {
  await checkin(page);
  const date = page.locator('input[name=date]');
  await date.focus();
  await page.keyboard.press('ArrowDown');
  await expect(popup(page)).toBeVisible();
  await expect(page.locator('.datepick button:focus')).toHaveAttribute('aria-label', '15 December 2026');
  await page.keyboard.press('ArrowRight');
  await page.keyboard.press('ArrowDown'); // a week on
  await expect(page.locator('.datepick button:focus')).toHaveAttribute('aria-label', '23 December 2026');
  await page.keyboard.press('PageDown');
  await expect(popup(page)).toContainText('Jan 2027');
  await page.keyboard.press('PageUp');
  await page.keyboard.press('Enter');
  await expect(date).toHaveValue('2026-12-23');
  await expect(popup(page)).toHaveCount(0);
  await page.keyboard.press('ArrowDown');
  await page.keyboard.press('ArrowLeft');
  await page.keyboard.press('Escape');
  await expect(popup(page)).toHaveCount(0);
  await expect(date).toHaveValue('2026-12-23');
  await expect(date).toBeFocused();
});

test('T-28.5 month keyboard: arrows move across the grid, PageDown moves a year, Tab closes', async ({ page }) => {
  await page.goto('/reports?from=2026-10&to=2026-11');
  const from = page.locator('input[name=from]');
  await from.focus();
  await page.keyboard.press('ArrowDown');
  await expect(page.locator('.datepick button:focus')).toHaveAttribute('aria-label', 'October 2026');
  await page.keyboard.press('ArrowDown'); // a row down = three months on
  await page.keyboard.press('ArrowRight');
  await expect(page.locator('.datepick button:focus')).toHaveAttribute('aria-label', 'February 2027');
  await page.keyboard.press('PageDown');
  await expect(popup(page)).toContainText('2028');
  await page.keyboard.press('Tab');
  await expect(popup(page)).toHaveCount(0);
  await expect(from).toHaveValue('2026-10');
});
