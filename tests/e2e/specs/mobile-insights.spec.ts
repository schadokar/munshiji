import { test, expect } from '../fixtures';

// T-81.5 phone (390px): cards stack 2x2, nothing scrolls sideways, Insights is reachable from the More sheet.
test('T-81.5 cards 2x2, no horizontal overflow, reachable from More', async ({ page }) => {
  await page.goto('/goals');
  await page.locator('.more summary').click();
  await page.locator('.more .menu').getByRole('link', { name: 'Insights' }).click();
  await expect(page).toHaveURL(/\/insights$/);
  const boxes = await page.locator('[data-testid=insight-ratio]').evaluateAll((els) => els.map((e) => { const r = e.getBoundingClientRect(); return [Math.round(r.left), Math.round(r.top)]; }));
  expect(boxes.length).toBe(4);
  expect(new Set(boxes.map((b) => b[1])).size).toBe(2); // two rows
  expect(new Set(boxes.map((b) => b[0])).size).toBe(2); // two columns
  await expect(page.locator('#insight-chart canvas')).toBeVisible();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.locator('[data-testid=insight-assumptions] summary').click();
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
  await page.setViewportSize({ width: 360, height: 800 });
  expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
});
