import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerOpen, htmxIdle } from '../lib/ui';

test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

// T-87.8 (D-136): pick from the list, or add what is missing; no typed Name for catalogue kinds.
test('T-87.8 a bank is picked, a missing one is added and then found by the next account', async ({ page }, info) => {
  const stamp = String(Date.now()).slice(-8);
  const bank = `Zeta${stamp} Bank`;
  const nick = `Zeta Salary ${info.project.name}`;
  const drawer = page.locator('#drawer');
  const open = async () => {
    await page.goto('/accounts');
    await page.locator('#add').click();
    await expectDrawerOpen(page);
    await htmxIdle(page);
  };

  await open();
  await expect(drawer.locator('input#name'), 'no Name field for a bank').toHaveCount(0);
  await drawer.locator('input[name=q]').fill('hdfc');
  await drawer.locator('#catres li[data-id]', { hasText: 'HDFC Bank' }).first().click();
  await expect(drawer.locator('#picked')).toContainText('✓ HDFC Bank');
  await drawer.locator('input[name=current]').fill('50,000');
  await drawer.locator('button[type=submit]').click();
  const row = page.locator('[data-testid="acct-row"]').filter({ has: page.locator('b', { hasText: /^HDFC Bank$/ }) }).first();
  await expect(row).toBeVisible();
  const id = await row.getAttribute('data-id');

  await open();
  await drawer.locator('input[name=q]').fill(bank);
  await drawer.locator('#catres button', { hasText: `+ Add "${bank}"` }).click();
  await expect(drawer.locator('#picked')).toContainText(`✓ ${bank}`);
  await drawer.locator('input[name=name]').fill(nick);
  await drawer.locator('input[name=current]').fill('8,000');
  await drawer.locator('button[type=submit]').click();
  await expect(page.locator('[data-testid="acct-row"]', { hasText: nick })).toBeVisible();

  await open();
  await drawer.locator('input[name=q]').fill(`zeta${stamp}`);
  await expect(drawer.locator('#catres li[data-id]')).toContainText(bank);

  await page.request.post(`/accounts/${id}/archive`); // "HDFC Bank" does not end with the cleanup suffix
});
