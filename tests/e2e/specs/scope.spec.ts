import { test, expect } from '../fixtures';
import { profileId } from '../lib/ui';

const pages = ['/', '/checkins', '/accounts', '/transactions', '/loans', '/goals', '/reports', '/settings/profiles'];
const switcher = (page: any) => page.locator('[data-testid="scope-current"]');

// the Scope lives in a cookie the session carries; every test ends on Household
test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

test('X-05 the Scope switcher lists Household first, then profiles in the order they were created', async ({ page }) => {
  await page.goto('/');
  await switcher(page).click();
  await expect(page.locator('[data-testid="scope-menu"] a')).toHaveText(['Household', 'Shubham', 'Priya']);
});

test('X-05 Household → Shubham: every page follows, and the switcher keeps saying Shubham', async ({ page }) => {
  await page.goto('/accounts');
  const household = await page.locator('[data-testid="acct-row"]').count();
  await switcher(page).click();
  await page.locator('[data-testid="scope-menu"] a', { hasText: 'Shubham' }).click();
  await expect(switcher(page)).toContainText('Shubham');
  const mine = await page.locator('[data-testid="acct-row"]').count();
  expect(mine).toBeLessThan(household);
  await expect(page.locator('[data-testid="acct-row"]', { hasText: 'Priya' })).toHaveCount(0);

  for (const p of pages) {
    await page.goto(p);
    await expect(switcher(page), p).toContainText('Shubham');
  }
  await page.goto('/transactions');
  await expect(page.locator('[data-testid="tx-block"] .who', { hasText: 'Priya' })).toHaveCount(0);
  await expect(page.locator('[data-testid="tx-block"]').first()).toBeVisible();
  await page.goto('/loans');
  await expect(page.locator('[data-testid="loan-item"]').first()).toBeVisible();
  await expect(page.locator('[data-testid="loan-item"]', { hasText: 'Priya' })).toHaveCount(0); // Priya's car loan is out
  await expect(page.locator('[data-testid="loan-title"]')).toContainText('Home loan');
});

test('X-05 the dashboard numbers and charts reload for the chosen Scope', async ({ page }) => {
  await page.goto('/');
  const income = await page.locator('[data-testid="kpi-income"]').getAttribute('data-paise');
  await page.goto(`/scope?to=${profileId('Priya')}&next=/`);
  await expect(switcher(page)).toContainText('Priya');
  expect(await page.locator('[data-testid="kpi-income"]').getAttribute('data-paise')).not.toBe(income);
  await expect(page.locator('#sankey canvas')).toHaveCount(1);
});
