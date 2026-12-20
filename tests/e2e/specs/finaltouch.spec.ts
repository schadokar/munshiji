import { test, expect } from '../fixtures';
import { expectDrawerOpen, htmxIdle } from '../lib/ui';

// Phase 1 final touches: the top-bar "+ Add transaction" and the collapsible sidebar.
// phase 2 (D-121): no top-bar "+ Add transaction" while transactions are off
test.skip('Add transaction from the Dashboard saves and returns to the Dashboard with a flash', async ({ page }) => {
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

test('Reports columns have an (i): a click pins the formula open, a click elsewhere closes it', async ({ page }) => {
  await page.goto('/reports?from=2026-10&to=2026-11');
  const btn = page.locator('[data-testid=sum-head] button.info[aria-label="About Cash left"]');
  const tip = page.locator('#tip-rep-cash');
  await expect(tip).toBeHidden();
  await btn.click();
  await expect(tip).toBeVisible();
  await expect(tip).toContainText('Cash left = income + withdrawals');
  await page.screenshot({ path: 'test-results/report-info.png' });
  await page.locator('h1').click();
  await expect(tip).toBeHidden();
  await page.locator('[data-testid=sum-head] button.info[aria-label="About Expenses"]').click();
  await expect(page.locator('#tip-rep-expenses')).toContainText('credit card spends included');
  // no popover is clipped by the table card
  const card = (await page.locator('.tablecard').first().boundingBox())!;
  for (const b of await page.locator('[data-testid=sum-head] button.info').all()) {
    await b.click();
    const t = (await page.locator('#' + (await b.getAttribute('aria-describedby'))).boundingBox())!;
    expect(t.x, await b.getAttribute('aria-label')).toBeGreaterThanOrEqual(card.x);
    expect(t.x + t.width, await b.getAttribute('aria-label')).toBeLessThanOrEqual(card.x + card.width);
  }
});
