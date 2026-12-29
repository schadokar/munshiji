import { test, expect } from '../fixtures';

// T-103.3 (D-150): phone projects, 390 wide.
test('T-103.3 phone: top bar stays; scope sheet above the tab bar; drawer covers the top bar', async ({ page }) => {
  await page.goto('/reports');
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  const vh = page.viewportSize()!.height;
  expect(Math.abs((await page.locator('.top').boundingBox())!.y)).toBeLessThanOrEqual(1);
  await page.locator('[data-testid=scope-current]').click();
  const sheet = (await page.locator('[data-testid=scope-menu]').boundingBox())!;
  expect(sheet.y + sheet.height).toBeGreaterThanOrEqual(vh - 1); // sheet sits at the very bottom...
  // ...and covers the tab bar: the topmost element at the tab bar's centre is not the tab bar
  const covered = await page.evaluate(() => {
    const r = document.querySelector('.tabbar')!.getBoundingClientRect();
    const el = document.elementFromPoint(r.left + 5, r.top + r.height / 2)!;
    return !el.closest('.tabbar');
  });
  expect(covered).toBe(true);
  await page.evaluate(() => ((document.querySelector('.top details') as HTMLDetailsElement).open = false)); // the scrim covers the summary
  await page.waitForFunction(() => (window as any).htmx);
  await page.evaluate(() => (window as any).htmx.ajax('GET', '/accounts/drawer', '#drawer-body'));
  await page.waitForFunction(() => document.getElementById('drawer')!.getBoundingClientRect().x === 0);
  const hit = await page.evaluate(() => {
    const r = document.querySelector('.top')!.getBoundingClientRect();
    return !!document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2)!.closest('#drawer');
  });
  expect(hit).toBe(true);
});
