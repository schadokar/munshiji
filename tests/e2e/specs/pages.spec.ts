import { test, expect } from '../fixtures';
import { request } from '@playwright/test';
import { htmxIdle } from '../lib/ui';

test('N-01 Loans: the list shows each loan, the first is selected, a click selects another', async ({ page }) => {
  await page.goto('/loans');
  const items = page.locator('[data-testid="loan-item"]');
  expect(await items.count()).toBeGreaterThanOrEqual(2); // the seed has two; earlier specs may add loans
  await expect(items.first()).toHaveClass(/\bon\b/);
  await expect(items.first()).toContainText('left');
  await expect(items.first()).toContainText('of principal repaid');
  const first = await page.locator('[data-testid="loan-title"]').innerText();
  await items.nth(1).click();
  await expect(page.locator('[data-testid="loan-title"]')).not.toHaveText(first);
  await expect(page.locator('[data-testid="loan-item"].on')).toHaveCount(1);
});

test('T-04 Transactions: the Withdrawals switch shows only withdrawals', async ({ page }) => {
  await page.goto('/transactions');
  await expect(page.locator('[data-testid="tx-row"]', { hasText: 'Rent' }).first()).toBeVisible();
  await page.locator('button[name=kind][value=withdrawals]').click();
  await expect(page).toHaveURL(/kind=withdrawals/);
  const rows = page.locator('[data-testid="tx-row"]');
  await expect(rows).toHaveCount(1);
  await expect(rows.first()).toContainText('Withdrawal');
  await expect(rows.first()).toContainText('₹1,50,000');
  await expect(page.locator('[data-testid="tx-row"]', { hasText: 'Rent' })).toHaveCount(0);
});

test('R-10 Reports: the account picker is grouped as on Accounts', async ({ page }) => {
  await page.goto('/reports?tab=timeline');
  const labels = await page.locator('select[name=account] optgroup').evaluateAll((els) => els.map((e) => (e as HTMLOptGroupElement).label));
  expect(labels).toEqual(['Cash & bank', 'Brokerages', 'Investments', 'Money lent', 'Credit cards', 'Loans']);
  await page.selectOption('select[name=account]', { label: 'Home loan · Shubham' });
  await expect(page).toHaveURL(/account=/);
  await expect(page.locator('[data-testid="tl-head"]')).toContainText('EMI paid');
});

test('D-03 the funnel labels each band with its amount and its share of income', async ({ page }) => {
  await page.goto('/');
  const labels = await page.evaluate(() => {
    const chart = (window as any).echarts.getInstanceByDom(document.getElementById('sankey'));
    return chart.getOption().series[0].data.map((n: any) => n.label.formatter as string);
  });
  expect(labels.length).toBeGreaterThan(5);
  expect(labels.filter((l: string) => /₹.*· \d+%/.test(l)).length, 'sink labels with amount and %').toBeGreaterThan(3);
});

test('X-13 keyboard only: Tab goes through the sign-in form with a visible focus, Enter signs in', async ({ browser, baseURL, browserName }) => {
  const ctx = await browser.newContext({ baseURL, storageState: undefined });
  const page = await ctx.newPage();
  await page.goto('/login');
  const seen: string[] = [];
  const stops = browserName === 'webkit' ? 2 : 3; // Safari's Tab skips buttons unless Full Keyboard Access is on
  for (let i = 0; i < stops; i++) {
    await page.keyboard.press('Tab');
    seen.push(await page.evaluate(() => (document.activeElement as HTMLElement).getAttribute('name') ?? document.activeElement!.tagName.toLowerCase()));
    const outline = await page.evaluate(() => getComputedStyle(document.activeElement!).outlineStyle);
    expect(outline, `focus visible on ${seen[i]}`).not.toBe('none');
    if (seen[i] === 'username') await page.keyboard.type('shubham');
    if (seen[i] === 'password') await page.keyboard.type('correct-horse-1');
  }
  expect(seen).toEqual(['username', 'password', 'button'].slice(0, stops));
  if (stops === 3) await page.keyboard.press('Shift+Tab');
  await page.keyboard.press('Enter'); // Enter in the password field submits
  await expect(page).toHaveURL(/\/$/);
  await ctx.close();
});

test('X-13 keyboard only: open the Add account drawer with Enter and save it with Enter', async ({ page }, info) => {
  await page.goto('/accounts');
  await page.locator('#add').focus();
  await page.keyboard.press('Enter');
  await expect(page.locator('body')).toHaveClass(/\bopen\b/);
  await htmxIdle(page);
  const name = `Keyboard ${info.project.name}`;
  await expect(page.locator('#drawer input[name=name]'), 'focus lands in the first field').toBeFocused();
  await page.keyboard.type(name);
  await page.keyboard.press('Enter');
  await expect(page.locator('[data-testid="acct-row"]', { hasText: name })).toBeVisible();
});

test('L-09 signing out ends the session; the Back button shows no data', async ({ browser, baseURL, browserName }) => {
  test.fail(browserName !== 'webkit', 'L-09: signed-in pages are served without Cache-Control: no-store, so Back shows the cached page after sign-out');
  const ctx = await browser.newContext({ baseURL, storageState: undefined }); // its own session: the shared one stays valid
  const page = await ctx.newPage();
  await page.goto('/login');
  await page.fill('input[name=username]', 'shubham');
  await page.fill('input[name=password]', 'correct-horse-1');
  await page.locator('button[type=submit]').click();
  await expect(page.locator('[data-testid="kpi-income"]')).toBeVisible();
  await page.locator('[data-testid="avatar"]').click();
  await page.getByRole('button', { name: 'Sign out' }).click();
  await expect(page).toHaveURL(/\/login/);
  await page.goBack();
  await page.waitForLoadState('networkidle');
  await expect(page.locator('[data-testid="kpi-income"]')).toHaveCount(0);
  await expect(page.locator('input[name=password]')).toBeVisible();
  await ctx.close();
});
