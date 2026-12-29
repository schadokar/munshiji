import { test, expect } from '../fixtures';

// T-102.2-T-102.4 (D-149). Desktop project only (1440 wide); other widths are set per test.
test('T-102.2 desktop: account block at the bottom of the sidebar; menu opens inside the viewport', async ({ page }) => {
  await page.setViewportSize({ width: 1440, height: 600 });
  await page.goto('/reports');
  await page.evaluate(() => window.scrollTo(0, document.documentElement.scrollHeight));
  await expect(page.locator('.top [data-testid="avatar"]')).toBeHidden();
  const block = page.locator('[data-testid="account-block"]');
  await expect(block).toBeInViewport();
  await block.locator('summary').click();
  const menu = block.locator('.menu');
  await expect(menu).toBeVisible();
  const m = await menu.boundingBox();
  const s = await block.locator('summary').boundingBox();
  expect(m!.y).toBeGreaterThanOrEqual(0);
  expect(m!.x).toBeGreaterThanOrEqual(0);
  expect(m!.y + m!.height).toBeLessThanOrEqual(s!.y + 1); // above the block
  await page.locator('.content').click({ position: { x: 5, y: 5 } });
  await expect(menu).toBeHidden();
  await block.locator('summary').click();
  await menu.getByRole('link', { name: 'My login' }).click();
  await expect(page).toHaveURL(/\/settings\/mylogin/);
});

test('T-102.2 Sign out from the account block returns to the sign-in page', async ({ browser, baseURL }) => {
  const ctx = await browser.newContext({ baseURL, storageState: undefined });
  const page = await ctx.newPage();
  await page.goto('/login');
  await page.fill('input[name=username]', 'shubham');
  await page.fill('input[name=password]', 'correct-horse-1');
  await page.locator('button[type=submit]').click();
  await page.locator('[data-testid="account-block"] summary').click();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login/);
  await ctx.close();
});

test('T-102.3 collapsed sidebar shows only the initials circle; the menu still opens', async ({ page }) => {
  await page.goto('/reports');
  await page.locator('[data-testid="nav-toggle"]').click();
  const block = page.locator('[data-testid="account-block"]');
  await expect(block.locator('.uname')).toBeHidden();
  await expect(block.locator('.avatar')).toBeVisible();
  expect(await page.locator('.side').evaluate((e) => e.scrollWidth <= e.clientWidth)).toBe(true);
  await block.locator('summary').click();
  await expect(block.getByRole('button', { name: 'Sign out' })).toBeVisible();
  await page.locator('[data-testid="nav-toggle"]').click(); // restore for later tests
});

for (const width of [800, 390]) {
  test(`T-102.4 ${width}px: account block hidden, top-bar avatar works, no sideways scroll`, async ({ page }) => {
    await page.setViewportSize({ width, height: 800 });
    await page.goto('/reports');
    await expect(page.locator('[data-testid="account-block"]')).toBeHidden();
    await expect(page.locator('.top [data-testid="avatar"]')).toBeVisible();
    expect(await page.evaluate(() => document.documentElement.scrollWidth <= window.innerWidth)).toBe(true);
    await page.locator('.top [data-testid="avatar"]').click();
    await expect(page.locator('.top .topav').getByRole('link', { name: 'My login' })).toBeVisible();
    await expect(page.locator('.top .topav').getByRole('button', { name: 'Sign out' })).toBeVisible();
  });
}
