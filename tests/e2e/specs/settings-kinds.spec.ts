import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerOpen, rupees } from '../lib/ui';

const nw = (page: any) => page.locator('[data-testid="nw-value"]');
const row = (page: any, name: string) => page.locator('[data-testid="set-row"]', { hasText: name });

test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });
// the wallet's value opens this month's snapshot; without this, later check-in specs find "already has a check-in"
test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

// T-100.12: built-in badge, add a kind, use it, lock, archive; no sideways scroll (the mobile projects run the same steps).
test('T-100.12 Account kinds: add, use in an account, locked fields, archive', async ({ page }, info) => {
  const label = `Crypto wallet ${info.project.name}`;
  await page.goto('/settings/kinds');
  await expect(page.locator('[data-testid="set-row"] .pill', { hasText: 'Built-in' }).first()).toBeVisible();
  await expect(row(page, 'Savings account').getByRole('button')).toHaveCount(0);

  await page.getByRole('button', { name: '+ Add kind' }).click();
  await page.locator('#drawer input[name=name]').fill(label);
  await page.locator('#drawer select[name=class]').selectOption('investment');
  await page.locator('#drawer button[type=submit]').click();
  await expect(row(page, label)).toBeVisible();
  const sideways = await page.evaluate(() => document.documentElement.scrollWidth > innerWidth);
  expect(sideways, 'no sideways scroll').toBe(false);

  await page.goto('/accounts');
  const before = rupees(await nw(page).innerText());
  await page.locator('#add').click();
  await expectDrawerOpen(page); // htmx has wired the form
  await page.locator('#drawer select[name=kind]').selectOption({ label });
  await expect(page.locator('#drawer input[name=invested]')).toBeVisible(); // the form re-renders for an investment kind
  await page.locator('#drawer input[name=name]').fill(`Wallet ${info.project.name}`);
  await page.locator('#drawer input[name=invested]').fill('50,000');
  await page.locator('#drawer input[name=current]').fill('50,000');
  await page.locator('#drawer button[type=submit]').click();
  await expect(page.locator('[data-testid="acct-row"]', { hasText: `Wallet ${info.project.name}` })).toBeVisible();
  await page.goto('/accounts');
  expect(rupees(await nw(page).innerText())).toBe(before + 50000);

  await page.goto('/settings/kinds');
  await row(page, label).getByRole('button', { name: 'Edit' }).click();
  await expect(page.locator('#drawer select[aria-label=Nature]')).toBeDisabled();
  await expect(page.locator('#drawer select[aria-label=Class]')).toBeDisabled();
  await expect(page.locator('#drawer [data-testid=kind-locked]')).toBeVisible();
  await page.locator('#drawer [data-close]').first().click();
  await expect(row(page, label).getByRole('button', { name: 'Delete' })).toHaveCount(0);

  await row(page, label).getByRole('button', { name: 'Archive' }).click();
  await expect(row(page, label).locator('.pill', { hasText: 'archived' })).toBeVisible();
  await page.goto('/accounts');
  await page.locator('#add').click();
  await expect(page.locator('#drawer select[name=kind] option', { hasText: label })).toHaveCount(0);
});
