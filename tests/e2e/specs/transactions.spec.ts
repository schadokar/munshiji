import { test, expect } from '../fixtures';
import { expectDrawerOpen, htmxIdle, profileId } from '../lib/ui';

// phase 2 (D-121): transactions are switched off in phase 1B; flip transactionsEnabled and drop the skip to bring this back.
test.describe.skip('transactions', () => {
// D-083: transactions are dated rows of their own. The check-in's date rule is covered by the Go tests;
// the specs share one household, so the row added here is deleted again at the end.
test('T-45.8 "+ Add transaction" saves a dated expense that shows as Pending, and the next check-in form lists it', async ({ page }) => {
  await page.goto('/transactions');
  await page.locator('[data-testid=add-tx-btn]').click();
  await expectDrawerOpen(page);
  const today = new Date().toISOString().slice(0, 10);
  await expect(page.locator('#drawer input[name=on]')).toHaveValue(today);
  await page.locator('#drawer input[name=amount]').fill('1,200');
  await page.locator('#drawer input[name=note]').fill('T45 milk');
  await page.locator('#drawer .actions button[type=submit]').click();
  await expect(page).toHaveURL(/saved=tx/);
  await expect(page.locator('[data-testid=flash]')).toContainText('Transaction saved');

  const row = page.locator('[data-testid=tx-row]', { hasText: 'T45 milk' });
  try {
    await expect(row).toContainText('₹1,200');
    await expect(row.locator('[data-testid=pending]')).toHaveText('Pending');

    // a new check-in picks the pending row up, with its own date kept
    await page.goto(`/checkins/new?profile=${profileId('Shubham')}&date=${today}`);
    await htmxIdle(page);
    await expect(page.locator('#exp-rows .xrow')).toHaveCount(1);
    await expect(page.locator('#exp-rows input[name$=".note"]')).toHaveValue('T45 milk');
    await expect(page.locator('#exp-rows input[name$=".on"]')).toHaveValue(today);
  } finally {
    await page.goto('/transactions');
    await row.click();
    await expectDrawerOpen(page);
    await page.locator('#drawer button', { hasText: 'Delete transaction' }).click();
    await expect(page).toHaveURL(/saved=txdel/);
    await expect(row).toHaveCount(0);
  }
});
});
