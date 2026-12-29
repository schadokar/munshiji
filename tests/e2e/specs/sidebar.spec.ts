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
