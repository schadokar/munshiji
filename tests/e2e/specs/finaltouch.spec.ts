import { test, expect } from '../fixtures';
import { expectDrawerOpen, htmxIdle } from '../lib/ui';

// Phase 1 final touches: the top-bar "+ Add transaction" and the collapsible sidebar.
test('Add transaction from the Dashboard saves and returns to the Dashboard with a flash', async ({ page }) => {
  await page.goto('/');
  await page.locator('[data-testid=add-tx-btn]').click();
  await expectDrawerOpen(page);
  await htmxIdle(page);
  await page.locator('#drawer input[name=amount]').fill('1,200');
  await page.locator('#drawer input[name=note]').fill('FT milk');
  await page.locator('#drawer .actions button[type=submit]').click();
  await expect(page).toHaveURL(/\/\?saved=tx/);
  await expect(page.locator('[data-testid=flash]')).toContainText('Transaction saved');
  // the specs share one household: delete the row again
  await page.goto('/transactions');
  await page.locator('[data-testid=tx-row]', { hasText: 'FT milk' }).click();
  await expectDrawerOpen(page);
  await page.locator('#drawer button', { hasText: 'Delete transaction' }).click();
  await expect(page).toHaveURL(/saved=txdel/);
});

test('the burger collapses the sidebar to a 56px rail and the choice survives a reload', async ({ page }) => {
  await page.goto('/accounts');
  const side = page.locator('aside.side');
  expect((await side.boundingBox())!.width).toBeGreaterThan(200);
  await page.locator('[data-testid=nav-toggle]').click();
  await expect.poll(async () => (await side.boundingBox())!.width).toBe(56);
  await page.reload();
  expect((await side.boundingBox())!.width).toBe(56);
  await page.locator('[data-testid=nav-toggle]').click();
  await expect.poll(async () => (await side.boundingBox())!.width).toBeGreaterThan(200);
});

test('Check-in button is on the Dashboard only', async ({ page }) => {
  await page.goto('/');
  await expect(page.locator('[data-testid=checkin-btn]')).toBeVisible();
  await page.goto('/accounts');
  await expect(page.locator('[data-testid=checkin-btn]')).toHaveCount(0);
});
