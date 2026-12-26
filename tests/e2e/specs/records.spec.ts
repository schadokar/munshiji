import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerOpen, htmxIdle, openDrawerBy } from '../lib/ui';

test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

// T-69.6 (D-127): a gold buy is kept, behind a section that starts collapsed.
test('T-69.6 a gold buy is saved under Additional details and survives a reload', async ({ page }, info) => {
  const name = `Coin gold ${info.project.name}`;
  await page.goto('/accounts');
  await page.locator('#add').click();
  await expectDrawerOpen(page);
  await page.locator('#drawer select[name=kind]').selectOption('gold');
  await htmxIdle(page);
  await expect(page.locator('#drawer [data-testid="extra"]'), 'no buy list on create').toHaveCount(0);
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=invested]').fill('4,000');
  await page.locator('#drawer input[name=current]').fill('5,000');
  await page.locator('#drawer button[type=submit]').click();
  const row = page.locator('[data-testid="acct-row"]', { hasText: name });
  await expect(row).toBeVisible();

  await openDrawerBy(page, row);
  const extra = page.locator('#drawer [data-testid="extra"]');
  await expect(extra).not.toHaveAttribute('open', '');
  await extra.locator('summary').click();
  const form = extra.locator('[data-testid="entry-form"]');
  await form.locator('input[name=date]').fill('2024-03-10');
  await form.locator('input[name=amount]').fill('60,000');
  await form.locator('input[name=qty]').fill('10');
  await form.locator('input[name=price]').fill('6,000');
  await form.locator('button[type=submit]').click();
  await expect(extra.locator('[data-testid="entry-row"]')).toHaveCount(1);
  await expect(extra.locator('summary')).toContainText('· 1 record');
  await expect(extra, 'stays open after the add').toHaveAttribute('open', '');

  await page.reload();
  await openDrawerBy(page, page.locator('[data-testid="acct-row"]', { hasText: name }));
  await expect(extra).not.toHaveAttribute('open', '');
  await expect(extra.locator('summary')).toContainText('· 1 record');
  await extra.locator('summary').click();
  await expect(extra.locator('[data-testid="entry-row"]')).toContainText('60k');
});
