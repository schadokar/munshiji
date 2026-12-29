import { test, expect } from '../fixtures';
import { rupees, profileId } from '../lib/ui';

const nw = (page: any) => page.locator('[data-testid="nw-value"]');
const row = (page: any, name: string) => page.locator('[data-testid="set-row"]', { hasText: name });

test.afterEach(async ({ page }) => { await page.goto('/scope?to=household&next=/'); });

test('T-93.8 Exclude from Household drops the Household net worth by that profile, Include restores it', async ({ page }) => {
  await page.goto('/scope?to=household&next=/accounts');
  const before = rupees(await nw(page).innerText());
  await page.goto(`/scope?to=${profileId('Priya')}&next=/accounts`);
  const hers = rupees(await nw(page).innerText());
  await page.goto('/scope?to=household&next=/settings/profiles');

  await row(page, 'Priya').getByRole('button', { name: 'Exclude from Household' }).click();
  await expect(row(page, 'Priya').locator('.pill')).toHaveText('excluded');
  await page.goto('/accounts');
  expect(rupees(await nw(page).innerText())).toBe(before - hers);

  await page.goto('/settings/profiles');
  await row(page, 'Priya').getByRole('button', { name: 'Include in Household' }).click();
  await expect(row(page, 'Priya').locator('.pill')).toHaveCount(0);
  await page.goto('/accounts');
  expect(rupees(await nw(page).innerText())).toBe(before);
});
