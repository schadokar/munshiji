import { test, expect } from '../fixtures';
import { checkinDate, htmxIdle, live, profileId } from '../lib/ui';

// T-103.1, T-103.2, T-103.4 (D-150). Desktop projects (1440 wide); other widths are set per test.
const toBottom = (page: any) => page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
const noSideScroll = (page: any) => page.evaluate(() => document.documentElement.scrollWidth <= document.documentElement.clientWidth);

test('T-103.1 top bar stays at the top after scrolling; scope and account menus open in view', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 600 });
  await page.goto('/reports');
  await toBottom(page);
  expect(await page.evaluate(() => window.scrollY)).toBeGreaterThan(0);
  const top = page.locator('.top');
  expect(Math.abs((await top.boundingBox())!.y)).toBeLessThanOrEqual(1);
  await page.locator('[data-testid=scope-current]').click();
  const menu = page.locator('[data-testid=scope-menu]');
  await expect(menu).toBeVisible();
  const m = (await menu.boundingBox())!;
  expect(m.y).toBeGreaterThanOrEqual(0);
  expect(m.y + m.height).toBeLessThanOrEqual(600);
  await page.keyboard.press('Escape');
  await page.locator('[data-testid=scope-current]').click(); // close
  const block = page.locator('[data-testid="account-block"]');
  await block.locator('summary').click();
  await expect(block.getByRole('button', { name: 'Sign out' })).toBeInViewport();
});

test('T-103.2 check-in Live panel stays below the top bar and in view', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 600 });
  await page.goto(`/checkins/new?profile=${profileId('Shubham')}&date=${checkinDate()}`);
  await htmxIdle(page);
  await page.evaluate(() => window.scrollTo(0, 400));
  const panel = page.locator('.live');
  const t = (await panel.boundingBox())!.y;
  const bar = (await page.locator('.top').boundingBox())!;
  expect(t).toBeGreaterThanOrEqual(bar.y + bar.height - 1);
  await expect(live(page, 'assets')).toBeInViewport();
});

test('T-103.4 at 800 the sidebar bar scrolls away, then the top bar sticks; no sideways scroll', async ({ page }) => {
  await page.setViewportSize({ width: 800, height: 600 });
  await page.goto('/reports');
  const top = page.locator('.top');
  const side = page.locator('.side');
  expect((await top.boundingBox())!.y).toBeGreaterThan(0); // below the sidebar bar at first
  await toBottom(page);
  expect((await side.boundingBox())!.y).toBeLessThan(0);
  expect(Math.abs((await top.boundingBox())!.y)).toBeLessThanOrEqual(1);
  for (const w of [1440, 800, 390]) {
    await page.setViewportSize({ width: w, height: 600 });
    await expect.poll(() => noSideScroll(page), { message: `width ${w}` }).toBe(true);
  }
});
