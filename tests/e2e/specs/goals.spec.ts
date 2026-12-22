import { test, expect, ownerAuth } from '../fixtures';
import { request } from '@playwright/test';
import { expectDrawerOpen, htmxIdle, openDrawerBy, profileId } from '../lib/ui';

// The goals made here are archived at the end so the next browser starts from the same household.
test.describe.configure({ mode: 'serial' });

const row = (page: any, account: string) => page.locator('[data-testid="alloc-row"]').filter({ hasText: account });

// the dropdown holds accounts not yet in the goal; picking one adds its row
async function addAccount(page: any, account: string) {
  const sel = page.locator('#drawer select[name=add]');
  const opt = sel.locator('option', { hasText: account }).first();
  await sel.selectOption({ value: await opt.getAttribute('value') });
  await expect(row(page, account)).toHaveCount(1);
  await htmxIdle(page);
}

async function newGoal(page: any, name: string, target: string, members: string[], alloc: Record<string, string>) {
  await page.goto('/goals');
  await page.locator('#new').click();
  await expectDrawerOpen(page);
  await htmxIdle(page);
  await page.locator('#drawer input[name=name]').fill(name);
  await page.locator('#drawer input[name=target]').fill(target);
  for (const m of members) {
    const box = page.locator('#drawer .members label', { hasText: m }).locator('input');
    if (!(await box.isChecked())) {
      await box.check();
      await htmxIdle(page);
    }
  }
  for (const [acct, pct] of Object.entries(alloc)) {
    await addAccount(page, acct);
    await row(page, acct).locator('input.pct').fill(pct);
  }
  await htmxIdle(page);
  await page.locator('#drawer #save').click();
  await expect(page.locator('[data-testid="goal-card"]', { hasText: name })).toBeVisible();
}

const names: string[] = [];

test.afterAll(async ({ baseURL }) => {
  const ctx = await request.newContext({ baseURL, storageState: ownerAuth });
  const html = await (await ctx.get('/goals')).text();
  for (const m of html.matchAll(/data-testid="goal-card" data-id="([^"]+)"/g)) await ctx.post(`/goals/${m[1]}/archive`);
  await ctx.dispose();
});

test('G-06 + New goal: the first-created profile is ticked by default', async ({ page }) => {
  await page.goto('/goals');
  await page.locator('#new').click();
  await expectDrawerOpen(page);
  await expect(page.locator('#drawer input[name=member]:checked')).toHaveCount(1);
  await expect(page.locator('#drawer .members label', { hasText: 'Shubham' }).locator('input')).toBeChecked();
});

test('G-06 + New goal: name, target, date, and only the members\' cash and investment accounts', async ({ page }) => {
  await page.goto('/goals');
  await page.locator('#new').click();
  await expectDrawerOpen(page);
  await htmxIdle(page);
  for (const f of ['name', 'target', 'date']) await expect(page.locator(`#drawer input[name=${f}]`)).toBeVisible();
  await expect(page.locator('#drawer input[name=member]:checked')).toHaveCount(1);
  await page.locator('#drawer .members label', { hasText: 'Priya' }).locator('input').uncheck();
  await htmxIdle(page);
  await page.locator('#drawer .members label', { hasText: 'Shubham' }).locator('input').check();
  await htmxIdle(page);
  await expect(page.locator('[data-testid="alloc-row"]')).toHaveCount(0);
  const opts = page.locator('#drawer select[name=add] option');
  for (const ok of ['HDFC Savings', 'Axis Bluechip Fund', 'PPF', 'SBI FD']) await expect(opts.filter({ hasText: ok })).toHaveCount(1);
  for (const never of ['Home loan', 'ICICI Card', 'Lent to Ramesh', 'Kotak Savings', 'Car loan', 'Zerodha Coin']) await expect(opts.filter({ hasText: never })).toHaveCount(0);
  await addAccount(page, 'PPF');
  await expect(opts.filter({ hasText: 'PPF' })).toHaveCount(0); // it left the dropdown
  await row(page, 'PPF').getByRole('button', { name: 'Remove PPF' }).click();
  await expect(row(page, 'PPF')).toHaveCount(0);
  await expect(opts.filter({ hasText: 'PPF' })).toHaveCount(1); // and is back
});

test('G-08 over 100% on an account: field red, warning names it, Save disabled. G-09 lower it: cleared', async ({ page }, info) => {
  const europe = `Europe ${info.project.name}`, home = `Home DP ${info.project.name}`;
  names.push(europe, home);
  await newGoal(page, europe, '5,00,000', ['Shubham'], { 'Axis Bluechip Fund': '20' });
  await newGoal(page, home, '30,00,000', ['Shubham', 'Priya'], { 'Axis Bluechip Fund': '50', 'Parag Parikh Flexi Cap': '100' });

  await page.goto('/goals');
  await openDrawerBy(page, page.locator('[data-testid="goal-card"]', { hasText: home }).locator('[data-testid=goal-edit]'));
  const axis = row(page, 'Axis Bluechip Fund');
  await expect(axis).toContainText('20% other');
  await axis.locator('input.pct').fill('90');
  await expect(axis.locator('input.pct')).not.toHaveCSS('background-color', 'rgb(255, 255, 255)'); // red, live
  await expect(page.locator('[data-testid="over"]')).toContainText('Axis Bluechip Fund');
  await expect(page.locator('#drawer #save')).toBeDisabled();

  await axis.locator('input.pct').fill('80');
  await expect(page.locator('[data-testid="over"]')).toHaveCount(0);
  await expect(axis.locator('input.pct')).toHaveCSS('background-color', 'rgb(255, 255, 255)');
  await expect(page.locator('#drawer #save')).toBeEnabled();
});

test('G-10 unticking a member removes their accounts from the drawer, with a notice', async ({ page }, info) => {
  const home = `Home DP ${info.project.name}`;
  await page.goto('/goals');
  await openDrawerBy(page, page.locator('[data-testid="goal-card"]', { hasText: home }).locator('[data-testid=goal-edit]'));
  await expect(row(page, 'Parag Parikh Flexi Cap')).toHaveCount(1);
  await page.locator('#drawer .members label', { hasText: 'Priya' }).locator('input').uncheck();
  await expect(row(page, 'Parag Parikh Flexi Cap')).toHaveCount(0);
  await expect(row(page, 'Kotak Savings')).toHaveCount(0);
  await expect(page.locator('[data-testid="dropped"]')).toContainText('Priya');
});

test('G-77 summary card: four cells in one row at 1440px; switching Scope changes the figures', async ({ page }, info) => {
  await page.setViewportSize({ width: 1440, height: 900 });
  await page.goto('/goals');
  const cells = ['sum-funded', 'sum-monthly', 'sum-goals', 'sum-unalloc'].map((id) => page.locator(`[data-testid=goal-summary] [data-testid=${id}]`));
  const tops = await Promise.all(cells.map(async (c) => (await c.boundingBox())!.y));
  expect(new Set(tops).size).toBe(1);
  await expect(cells[2].locator('.big')).toHaveText('2');
  await page.goto(`/scope?to=${profileId('Priya')}&next=/goals`);
  await expect(cells[2].locator('.big')).toHaveText('1'); // only the shared goal
  await page.goto('/scope?to=household&next=/goals');
});
