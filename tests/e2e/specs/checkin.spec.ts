import { test, expect } from '../fixtures';
import { htmxIdle, live, profileId, rupees } from '../lib/ui';

// a date no seeded check-in uses, so the form opens as a new check-in prefilled from the last one
const form = () => `/checkins/new?profile=${profileId('Shubham')}&date=2026-12-15`;

test('C-06 changing a balance updates the Live panel after ~300 ms', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const before = {
    assets: rupees(await live(page, 'assets').innerText()),
    networth: rupees(await live(page, 'networth').innerText()),
    spent: rupees(await live(page, 'spent').innerText()),
    untracked: rupees(await live(page, 'untracked').innerText()),
  };
  const hdfc = page.getByLabel('HDFC Savings', { exact: true });
  const current = rupees(await hdfc.inputValue());
  await hdfc.fill(String(current + 10000));

  await expect.poll(async () => rupees(await live(page, 'assets').innerText())).toBe(before.assets + 10000);
  expect(rupees(await live(page, 'networth').innerText())).toBe(before.networth + 10000);
  expect(rupees(await live(page, 'spent').innerText())).toBe(before.spent - 10000);
  expect(rupees(await live(page, 'untracked').innerText())).toBe(before.untracked - 10000);
});

test('C-06 section totals in the headers follow the panel', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const before = rupees(await page.locator('#sumA').innerText());
  await page.getByLabel('HDFC Savings', { exact: true }).fill('5,00,000');
  await expect.poll(async () => rupees(await page.locator('#sumA').innerText())).not.toBe(before);
});

test('C-14 "1,84,200", "184200" and "1 84 200" all read as 184200 and reformat on blur', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const field = page.getByLabel('HDFC Savings', { exact: true });
  await field.fill('184200');
  await field.blur();
  await expect.poll(async () => rupees(await live(page, 'assets').innerText())).toBeGreaterThan(0);
  await htmxIdle(page);
  const assets = rupees(await live(page, 'assets').innerText());
  for (const typed of ['1,84,200', '184200', '1 84 200']) {
    await field.fill(typed);
    await field.blur();
    await expect(field).toHaveValue('1,84,200');
    await htmxIdle(page);
    expect(rupees(await live(page, 'assets').innerText())).toBe(assets);
  }
});

test('C-24 sections collapse and expand; their totals stay visible', async ({ page }) => {
  await page.goto(form());
  const s1 = page.locator('#s1');
  await s1.locator('> header').click();
  await expect(s1).toHaveClass(/closed/);
  await expect(s1.locator('.body')).toBeHidden();
  await expect(page.locator('#sumA')).toBeVisible();
  await page.locator('#s3 > header').click();
  await page.locator('#expandAll').click();
  await expect(page.locator('.sec.closed')).toHaveCount(0);
  await expect(s1.locator('.body')).toBeVisible();
});

test('C-25 leaving with unsaved changes asks first', async ({ page }) => {
  test.fail(true, 'C-25: the form has no unsaved-changes prompt yet (no beforeunload handler)');
  await page.goto(form());
  await htmxIdle(page);
  await page.getByLabel('HDFC Savings', { exact: true }).fill('9,99,999');
  let asked = false;
  page.on('dialog', async (d) => {
    asked = d.type() === 'beforeunload';
    await d.dismiss();
  });
  await page.locator('a[href="/accounts"]').first().click({ timeout: 3000 }).catch(() => {});
  expect(asked).toBe(true);
});

test('C-12 a withdrawal row with accounts in the same currency needs one amount', async ({ page }) => {
  await page.goto(form());
  await page.locator('[data-tab="wd"]').click();
  await htmxIdle(page);
  await page.locator('#addw').click();
  const row = page.locator('#wd-rows .xrow').first();
  await expect(row).toBeVisible();
  await htmxIdle(page);
  await expect(row.locator('input[aria-label="Amount received"]')).toBeHidden();
});

test('adding and removing an expense row updates the panel', async ({ page }) => {
  await page.goto(form());
  await htmxIdle(page);
  const tracked = rupees(await live(page, 'tracked').innerText());
  await page.locator('#addx').click();
  const row = page.locator('#exp-rows .xrow').first();
  await expect(row).toBeVisible();
  await htmxIdle(page);
  await row.locator('input[aria-label="Expense amount"]').fill('5000');
  await expect.poll(async () => rupees(await live(page, 'tracked').innerText())).toBe(tracked + 5000);
  await row.locator('[data-testid="remove-row"]').click();
  await expect(page.locator('#exp-rows .xrow')).toHaveCount(0);
  await expect.poll(async () => rupees(await live(page, 'tracked').innerText())).toBe(tracked);
});
