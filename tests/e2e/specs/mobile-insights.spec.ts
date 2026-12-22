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

// Every tip opens inside the viewport at 360px.
test('tips open without horizontal overflow at 360px', async ({ page }) => {
  await page.setViewportSize({ width: 360, height: 800 });
  await page.goto('/insights');
  const btns = page.locator('.inscard .info, .inssec .info');
  const n = await btns.count();
  expect(n).toBe(9);
  for (let i = 0; i < n; i++) {
    await btns.nth(i).evaluate((el) => el.scrollIntoView({ block: 'center' })); // clear of the fixed tab bar
    await btns.nth(i).click();
    const b = await page.locator('.tip:visible').boundingBox();
    expect(b!.x).toBeGreaterThanOrEqual(0);
    expect(b!.x + b!.width).toBeLessThanOrEqual(360);
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= innerWidth)).toBe(true);
    await page.keyboard.press('Escape'); // a tip left open would cover the next icon
  }
});
