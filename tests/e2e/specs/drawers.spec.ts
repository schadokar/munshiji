import { test, expect } from '../fixtures';
import { archiveAccounts } from '../lib/cleanup';
import { expectDrawerClosed, expectDrawerOpen, htmxIdle, openDrawerBy } from '../lib/ui';

test.afterAll(async ({ baseURL }, info) => archiveAccounts(baseURL!, info.project.name));

test.describe('X-11 a drawer closes without saving', () => {
  for (const [how, close] of [
    ['Esc', async (page: any) => page.keyboard.press('Escape')],
    ['the × button', async (page: any) => page.locator('#drawer button.x').click()],
    ['Cancel', async (page: any) => page.locator('#drawer button[data-close]').filter({ hasText: 'Cancel' }).click()],
    ['a click outside', async (page: any) => page.mouse.click(8, 300)],
  ] as const) {
    test(`on Accounts, ${how}`, async ({ page }) => {
      await page.goto('/accounts');
      const rows = await page.locator('[data-testid="acct-row"]').count();
      await page.locator('#add').click();
      await expectDrawerOpen(page);
      await page.locator('#drawer input[name=name]').fill('Not saved');
      await close(page);
      await expectDrawerClosed(page);
      await expect(page.locator('[data-testid="acct-row"]')).toHaveCount(rows);
      await expect(page.locator('body')).not.toContainText('Not saved');
      await expect(page.locator('#add'), 'focus goes back to the button that opened the drawer').toBeFocused();
    });
  }

  test('on Goals and Settings too', async ({ page }) => {
    await page.goto('/goals');
    await page.locator('#new').click();
    await expectDrawerOpen(page);
    await page.keyboard.press('Escape');
    await expectDrawerClosed(page);
    await page.goto('/settings/profiles');
    await page.getByRole('button', { name: '+ Add profile' }).click();
    await expectDrawerOpen(page);
    await page.locator('#drawer button.x').click();
    await expectDrawerClosed(page);
  });

  test('Tab stays inside an open drawer', async ({ page }) => {
    await page.goto('/accounts');
    await page.locator('#add').click();
    await expectDrawerOpen(page);
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press('Tab');
      expect(await page.evaluate(() => !!document.activeElement?.closest('#drawer')), `Tab ${i + 1} left the drawer`).toBe(true);
    }
    for (let i = 0; i < 25; i++) {
      await page.keyboard.press('Shift+Tab');
      expect(await page.evaluate(() => !!document.activeElement?.closest('#drawer'))).toBe(true);
    }
  });
});

test('A-05 + Add account opens with Savings, INR and no loan terms', async ({ page }) => {
  await page.goto('/accounts');
  await page.locator('#add').click();
  await expectDrawerOpen(page);
  await expect(page.locator('#drawer select[name=kind]')).toHaveValue('savings');
  await expect(page.locator('#drawer select[name=currency]')).toHaveValue('INR');
  await expect(page.locator('[data-testid="loan-terms"]')).toHaveCount(0);
});

test('A-05b + New on Cash & bank opens the drawer with Savings selected', async ({ page }, info) => {
  await page.goto('/accounts');
  const sheet = page.locator('[data-testid="sheet"]').first();
  await openDrawerBy(page, sheet.locator('[data-testid="grp-new"]').first());
  await expect(page.locator('#drawer select[name=kind]')).toHaveValue('savings');
  const name = `Test Bank ${info.project.name}`;
  await page.locator('#drawer input[name=q]').fill('hdfc');
  await page.locator('#drawer #catres li[data-id]').first().click();
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=current]').fill('5,000');
  await page.locator('#drawer button[type=submit]').click();
  await expect(sheet.locator('[data-testid="acct-row"]', { hasText: name })).toBeVisible(); // under Cash & bank
});

test('A-06 a loan kind shows the loan terms, A-07 switching back hides and drops them', async ({ page }, info) => {
  await page.goto('/accounts');
  await page.locator('#add').click();
  await expectDrawerOpen(page); // htmx has wired the new fields once the drawer is open
  await page.locator('#drawer select[name=kind]').selectOption('home_loan');
  const terms = page.locator('[data-testid="loan-terms"]');
  await expect(terms).toBeVisible();
  await htmxIdle(page);
  for (const f of ['principal', 'rate', 'tenure', 'start', 'emi']) await expect(terms.locator(`input[name=${f}]`)).toBeVisible();

  await terms.locator('input[name=principal]').fill('5,00,000');
  await page.locator('#drawer select[name=kind]').selectOption('savings');
  await expect(terms).toHaveCount(0);
  await htmxIdle(page);

  const name = `Plain savings ${info.project.name}`;
  await page.locator('#drawer input[name=q]').fill('hdfc');
  await page.locator('#drawer #catres li[data-id]').first().click();
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=current]').fill('5,000');
  await page.locator('#drawer button[type=submit]').click();
  await expect(page.locator('[data-testid="acct-row"]', { hasText: name })).toBeVisible();
  await page.goto('/loans');
  await expect(page.locator('body')).not.toContainText(name); // not saved as a loan
  await page.goto('/accounts');
  await openDrawerBy(page, page.locator('[data-testid="acct-row"]', { hasText: name }));
  await expect(page.locator('[data-testid="loan-terms"]')).toHaveCount(0);
});

test('T-94.2 + New Loan on the Loans page adds a loan and shows it', async ({ page }, info) => {
  const name = `Bike loan ${Date.now()} ${info.project.name}`;
  await page.goto('/loans');
  await page.locator('[data-testid="loan-new"]').click();
  await expectDrawerOpen(page);
  await page.locator('#drawer select[name=kind]').selectOption('car_loan'); // the swapped drawer still returns to Loans
  await htmxIdle(page);
  await page.locator('#drawer input[name=name]').fill(name);
  for (const [k, v] of Object.entries({ principal: '1,20,000', rate: '9', tenure: '24', start: '2026-06-05', current: '1,00,000' }))
    await page.locator(`#drawer input[name=${k}]`).fill(v);
  await expect(page.locator('#emi')).not.toHaveValue('');
  await htmxIdle(page);
  await page.locator('#drawer button[type=submit]').click();
  await expect(page).toHaveURL(/\/loans\?loan=/);
  await expect(page.locator('[data-testid="loan-title"]')).toHaveText(name);
  await expect(page.locator('[data-testid="stat-outstanding"] .v')).toHaveText('₹1,00,000'); // the amount owed, not the principal
});

test('A-08 the EMI is prefilled from the formula and the bank figure is kept', async ({ page }, info) => {
  await page.goto('/accounts');
  await page.locator('#add').click();
  await expectDrawerOpen(page);
  await page.locator('#drawer select[name=kind]').selectOption('car_loan');
  const terms = page.locator('[data-testid="loan-terms"]');
  await expect(terms).toBeVisible();
  await htmxIdle(page);
  await terms.locator('input[name=principal]').fill('6,50,000');
  await terms.locator('input[name=rate]').fill('8.75');
  await terms.locator('input[name=tenure]').fill('60');
  await expect(page.locator('#emi')).toHaveValue(/13,41[34]/);
  await expect(page.locator('#emihint')).toContainText('Formula gives');

  await page.locator('#emi').fill('13,500'); // the bank's figure
  await terms.locator('input[name=principal]').fill('6,60,000');
  await page.waitForTimeout(700); // longer than the 250 ms debounce
  await expect(page.locator('#emi')).toHaveValue('13,500');

  const name = `Car loan ${info.project.name}`;
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=current]').fill('5,000');
  await terms.locator('input[name=start]').fill('2026-12-01');
  await page.locator('#drawer button[type=submit]').click();
  const row = page.locator('[data-testid="acct-row"]', { hasText: name });
  await expect(row).toBeVisible();
  await openDrawerBy(page, row);
  await expect(page.locator('#emi')).toHaveValue('13,500');
});

test('A-12 a row opens the edit drawer: kind read-only, history link', async ({ page }) => {
  await page.goto('/accounts');
  await openDrawerBy(page, page.locator('[data-testid="acct-row"]').first());
  await expect(page.locator('#drawer select[name=kind]')).toBeDisabled();
  await expect(page.locator('[data-testid="history"]')).toContainText('View history in Reports');
  await page.locator('[data-testid="history"]').click();
  await expect(page).toHaveURL(/\/reports\?.*tab=timeline/);
});
