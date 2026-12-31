import { test, expect } from '../fixtures';

// T-101.5: the desktop side menu stays in the viewport on a long page (D-148). Desktop projects only (1440 wide).
test('T-101.5 side menu is fixed to the viewport while the page scrolls', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 600 }); // short enough that any page scrolls
  await page.goto('/reports');
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  const vh = await page.evaluate(() => window.innerHeight);
  const side = await page.locator('.side').evaluate((e) => e.getBoundingClientRect().toJSON());
  expect(Math.abs(side.y)).toBeLessThanOrEqual(1);
  expect(Math.abs(side.height - vh)).toBeLessThanOrEqual(1);
  await expect(page.locator('.nav a.on')).toBeInViewport();
  await expect(page.locator('[data-testid=backup]')).toBeInViewport();
});

test('T-101.5 below 1024px the side menu is not sticky and nothing scrolls sideways', async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 600 });
  await page.goto('/reports');
  expect(await page.locator('.side').evaluate((e) => getComputedStyle(e).position)).toBe('static');
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
});

// T-105.1 (D-152): deep indigo side menu; its text stays readable and the account menu stays light.
test('T-105.1 side menu is deep indigo with readable text; the account menu stays light', async ({ page }) => {
  await page.goto('/reports');
  const css = (sel: string, prop: string) => page.locator(sel).first().evaluate((e, p) => getComputedStyle(e).getPropertyValue(p), prop);
  expect(await css('.side', 'background-color')).toBe('rgb(30, 27, 75)');
  expect(await css('.side .brand .name', 'color')).toBe('rgb(255, 255, 255)');
  expect(await css('.nav a.on', 'background-color')).toBe('rgb(67, 56, 202)');
  expect(await css('.nav a.on', 'color')).toBe('rgb(255, 255, 255)');
  for (const sel of ['.nav a:not(.on)', '.side .brand .muted', '.side .foot']) expect(await css(sel, 'color'), sel).toBe('rgb(199, 210, 254)');
  await page.locator('[data-testid="account-block"] summary').click();
  expect(await css('.acct .menu', 'background-color')).toBe('rgb(255, 255, 255)');
  expect(await css('.acct .menu a', 'color')).toBe('rgb(24, 24, 27)');
});
